package biz

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/clienthook"
	"momoko/pkg/clientpack"
	"momoko/pkg/response"
)

var ErrClientHookAdminNotFound = response.BadRequest("这个游戏、平台还没有 Hook 包")

// ClientHookAdminUsecase 管理后台的客户端 Hook：上传明文包替换一个游戏、平台的 Hook 包，或删掉它。
type ClientHookAdminUsecase struct {
	repo  ClientHookRepo
	files *FileUsecase
	users UserRepo
	root  string
	log   *log.Helper
}

func NewClientHookAdminUsecase(repo ClientHookRepo, files *FileUsecase, users UserRepo, logger log.Logger) *ClientHookAdminUsecase {
	return &ClientHookAdminUsecase{
		repo:  repo,
		files: files,
		users: users,
		root:  clientHookRoot(),
		log:   log.NewHelper(log.With(logger, "module", "biz/client_hook_admin")),
	}
}

// List 每个能用客户端启动的游戏的每个平台，各自现在的 Hook 包。
func (uc *ClientHookAdminUsecase) List(ctx context.Context) (*v1.ListClientHooksResponse, error) {
	rows, err := uc.repo.Hooks(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	byKey := map[string]*gen.ClientHook{}
	for _, h := range rows {
		byKey[h.Game+"/"+string(h.Platform)] = h
	}
	names := map[string]string{}
	out := &v1.ListClientHooksResponse{}
	for _, a := range GameAdapters() {
		if !a.ClientLaunch() {
			continue
		}
		for _, p := range []clienthook.Platform{clienthook.PlatformWindows, clienthook.PlatformAndroid} {
			slot := &v1.ClientHookSlot{Game: a.ID, Platform: string(p)}
			if h := byKey[a.ID+"/"+string(p)]; h != nil {
				slot.Hook = uc.toClientHook(ctx, h, names)
			}
			out.Slots = append(out.Slots, slot)
		}
	}
	return out, nil
}

// CreateUpload 申请上传一个明文包：传进自己的暂存目录。
func (uc *ClientHookAdminUsecase) CreateUpload(ctx context.Context, userID string, req *v1.CreateClientHookUploadRequest) (*v1.UploadInfo, error) {
	return uc.files.StageUpload(ctx, userID, req.FileName, req.FileSize, req.Hash, clientpack.MaxPackage)
}

// Save 用传完的明文包替换包里写明的游戏、平台现在的 Hook 包：生成这个版本的密钥与 RSA 密钥对，加密后保存，
// 原来的文件与密钥一起删掉。
func (uc *ClientHookAdminUsecase) Save(ctx context.Context, userID string, req *v1.SaveClientHookRequest) (*v1.ClientHook, error) {
	staged, err := uc.files.TakeUpload(ctx, userID, req.UploadId, filepath.Join(uc.root, "tmp"), clientpack.MaxPackage)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(filepath.Dir(staged))
	plain, err := os.ReadFile(staged)
	if err != nil {
		return nil, ErrSystem(err)
	}
	m, err := clientpack.Read(plain)
	if err != nil {
		return nil, response.BadRequest("Hook 包没有通过检查：" + err.Error())
	}
	if a, ok := GameAdapterByID(m.Game); !ok || !a.ClientLaunch() {
		return nil, response.BadRequest("包里的游戏 " + m.Game + " 不能用客户端启动")
	}

	key, err := clientpack.NewKey()
	if err != nil {
		return nil, ErrSystem(err)
	}
	sealed, err := clientpack.Seal(key, plain)
	if err != nil {
		return nil, ErrSystem(err)
	}
	priv, pub, err := clientpack.NewKeyPair()
	if err != nil {
		return nil, ErrSystem(err)
	}
	box := clientHookBox()
	contentKey, err := box.Encrypt(base64.StdEncoding.EncodeToString(key))
	if err != nil {
		return nil, ErrSystem(err)
	}
	privateKey, err := box.Encrypt(priv)
	if err != nil {
		return nil, ErrSystem(err)
	}

	sum := sha256.Sum256(sealed)
	h := &gen.ClientHook{
		ID:         uuid.NewString(),
		Game:       m.Game,
		Platform:   clienthook.Platform(m.Platform),
		Client:     m.Client,
		Version:    m.Version,
		Sha256:     hex.EncodeToString(sum[:]),
		Size:       int64(len(sealed)),
		ContentKey: contentKey,
		PrivateKey: privateKey,
		PublicKey:  pub,
		UploadedBy: userID,
	}
	file := clientHookFile(uc.root, h.ID)
	if err := os.WriteFile(file, sealed, 0o600); err != nil {
		return nil, ErrSystem(err)
	}
	old, err := uc.repo.ReplaceHook(ctx, h)
	if err != nil {
		_ = os.Remove(file)
		return nil, ErrSystem(err)
	}
	if old != nil {
		uc.removeFile(old.ID)
	}
	saved, err := uc.repo.Hook(ctx, h.Game, h.Platform)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return uc.toClientHook(ctx, saved, map[string]string{}), nil
}

// Delete 删掉一个游戏、平台的 Hook 包和它的文件。
func (uc *ClientHookAdminUsecase) Delete(ctx context.Context, req *v1.DeleteClientHookRequest) error {
	p, err := clientHookPlatform(req.Platform)
	if err != nil {
		return response.BadRequest("平台只能是 windows 或 android")
	}
	h, err := uc.repo.DeleteHook(ctx, req.Game, p)
	if gen.IsNotFound(err) {
		return ErrClientHookAdminNotFound
	}
	if err != nil {
		return ErrSystem(err)
	}
	uc.removeFile(h.ID)
	return nil
}

func (uc *ClientHookAdminUsecase) removeFile(id string) {
	if err := os.Remove(clientHookFile(uc.root, id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		uc.log.Warnf("remove client hook file %s: %v", id, err)
	}
}

// toClientHook names 缓存这次已经查过的上传人名字。
func (uc *ClientHookAdminUsecase) toClientHook(ctx context.Context, h *gen.ClientHook, names map[string]string) *v1.ClientHook {
	name, ok := names[h.UploadedBy]
	if !ok {
		if u, err := uc.users.FindByID(ctx, h.UploadedBy); err == nil {
			name = u.Username
		}
		names[h.UploadedBy] = name
	}
	return &v1.ClientHook{
		Game:       h.Game,
		Platform:   string(h.Platform),
		Client:     h.Client,
		Version:    h.Version,
		Size:       h.Size,
		Uploader:   name,
		UploadTime: timestamppb.New(h.CreateTime),
	}
}
