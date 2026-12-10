package biz

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/clienthook"
	"momoko/internal/data/ent/gen/clienthookaccess"
	"momoko/pkg/clientpack"
	"momoko/pkg/response"
)

var ErrClientHookAdminNotFound = response.BadRequest("这个游戏、平台还没有 Hook 包")

// ClientHookAdminUsecase 管理后台的客户端 Hook：上传明文包替换一个游戏、平台的 Hook 包，或删掉它；查看玩家下载与申请密钥的记录。
type ClientHookAdminUsecase struct {
	repo    ClientHookRepo
	files   *FileUsecase
	users   UserRepo
	servers *GameServerUsecase
	root    string
	log     *log.Helper
}

func NewClientHookAdminUsecase(repo ClientHookRepo, files *FileUsecase, users UserRepo, servers *GameServerUsecase, logger log.Logger) *ClientHookAdminUsecase {
	return &ClientHookAdminUsecase{
		repo:    repo,
		files:   files,
		users:   users,
		servers: servers,
		root:    clientHookRoot(),
		log:     log.NewHelper(log.With(logger, "module", "biz/client_hook_admin")),
	}
}

// List 已上传的 Hook 包：按游戏（适配器的顺序）、平台排列，没有上传的游戏、平台不出现。
func (uc *ClientHookAdminUsecase) List(ctx context.Context) (*v1.ListClientHooksResponse, error) {
	rows, err := uc.repo.Hooks(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	order := map[string]int{}
	for i, a := range GameAdapters() {
		order[a.ID] = i
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Game != rows[j].Game {
			return order[rows[i].Game] < order[rows[j].Game]
		}
		return rows[i].Platform < rows[j].Platform
	})
	names := map[string]string{}
	out := &v1.ListClientHooksResponse{Hooks: make([]*v1.ClientHook, 0, len(rows))}
	for _, h := range rows {
		out.Hooks = append(out.Hooks, uc.toClientHook(ctx, h, names))
	}
	return out, nil
}

// ListAccesses 玩家下载 Hook 包、申请版本密钥的记录（从新到旧，分页），带通行证账号与服务器。
func (uc *ClientHookAdminUsecase) ListAccesses(ctx context.Context, req *v1.ListClientHookAccessesRequest) (*v1.ListClientHookAccessesResponse, error) {
	page, size := pageOf(req.Page, req.PageSize, 20)
	f := ClientHookAccessFilter{
		Game:     strings.TrimSpace(req.Game),
		Platform: strings.TrimSpace(req.Platform),
		Kind:     strings.TrimSpace(req.Kind),
		UserID:   strings.TrimSpace(req.UserId),
		ServerID: strings.TrimSpace(req.ServerId),
		Offset:   (page - 1) * size,
		Limit:    size,
	}
	switch f.Kind {
	case "", string(clienthookaccess.KindDownload), string(clienthookaccess.KindKey):
	default:
		return nil, response.BadRequest("类型只能是 download 或 key")
	}
	switch req.Result {
	case "":
	case "ok", "fail":
		ok := req.Result == "ok"
		f.Success = &ok
	default:
		return nil, response.BadRequest("结果只能是 ok 或 fail")
	}
	list, total, err := uc.repo.Accesses(ctx, f)
	if err != nil {
		return nil, ErrSystem(err)
	}
	ids := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, a := range list {
		if !seen[a.UserID] {
			seen[a.UserID] = true
			ids = append(ids, a.UserID)
		}
	}
	users, err := uc.repo.PassportUsers(ctx, ids)
	if err != nil {
		return nil, ErrSystem(err)
	}
	servers := passportServerMap(ctx, uc.servers)
	out := &v1.ListClientHookAccessesResponse{Items: make([]*v1.ClientHookAccess, 0, len(list)), Total: int32(total)}
	for _, a := range list {
		item := &v1.ClientHookAccess{
			Id:        a.ID,
			Kind:      string(a.Kind),
			User:      &v1.ClientHookAccessUser{Id: a.UserID},
			Game:      a.Game,
			Platform:  a.Platform,
			HookId:    a.HookID,
			Version:   a.Version,
			Success:   a.Success,
			ErrorCode: a.ErrorCode,
			Ip:        a.IP,
			UserAgent: a.UserAgent,
			CreatedAt: timestamppb.New(a.CreateTime),
		}
		if u, ok := users[a.UserID]; ok {
			item.User.Username, item.User.Name = u.Username, u.Name
		}
		if a.ServerID != "" {
			if s, ok := servers[a.ServerID]; ok {
				item.Server = uc.servers.Brief(ctx, s)
			} else {
				item.Server = &v1.GameServerBrief{Id: a.ServerID, Tags: []string{}, Online: -1, Registered: -1}
			}
		}
		out.Items = append(out.Items, item)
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
		Id:         h.ID,
		Game:       h.Game,
		Platform:   string(h.Platform),
		Client:     h.Client,
		Version:    h.Version,
		Size:       h.Size,
		Uploader:   name,
		UploadTime: timestamppb.New(h.CreateTime),
	}
}
