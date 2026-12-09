package biz

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"

	"github.com/go-kratos/kratos/v2/log"
	"google.golang.org/genproto/googleapis/api/httpbody"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/clienthook"
	"momoko/pkg/auth"
	"momoko/pkg/clientpack"
	"momoko/pkg/secretbox"
)

// 客户端 Hook：启动器与安卓客户端用的 Hook 包（格式与加密见 pkg/clientpack）。每个游戏、每个平台只有一个包：
// 管理员上传明文包（client_hook_admin.go），Momoko 为这个版本生成密钥与 RSA 密钥对、加密后保存，替换掉原来的；
// 能玩一台服务器的通行证玩家取这台服务器所属游戏现在的加密包（包里的信息解密后才看得到），每次启动再用 RSA 加密的
// 请求申请这个版本的密钥（这里）。
// 加密后的文件在主控本机 data/client-hooks/<版本 id>.mhook，密钥与私钥用 secretbox 加密后落库。

const clientHookDataDir = "data/client-hooks"

var (
	ErrClientHookNotFound   = passportErr("CLIENT_HOOK_NOT_FOUND")
	ErrClientHookPlatform   = passportErr("CLIENT_HOOK_PLATFORM_INVALID")
	ErrClientHookKeyRequest = passportErr("CLIENT_HOOK_KEY_REQUEST_INVALID")
)

type ClientHookRepo interface {
	// Hook 一个游戏、平台现在的包；没有为 NotFound
	Hook(ctx context.Context, game string, platform clienthook.Platform) (*gen.ClientHook, error)
	Hooks(ctx context.Context) ([]*gen.ClientHook, error)
	// ReplaceHook 在一个事务里换掉 h 的游戏、平台原来的包，回原来的（没有为 nil）
	ReplaceHook(ctx context.Context, h *gen.ClientHook) (*gen.ClientHook, error)
	// DeleteHook 删掉一个游戏、平台的包，回删掉的；没有为 NotFound
	DeleteHook(ctx context.Context, game string, platform clienthook.Platform) (*gen.ClientHook, error)
}

// ClientHookUsecase 用户端的客户端 Hook：给能玩服务器的玩家现在的 Hook 包和这个版本的密钥。
type ClientHookUsecase struct {
	repo     ClientHookRepo
	passport *PassportUsecase
	root     string
	log      *log.Helper
}

func NewClientHookUsecase(repo ClientHookRepo, passport *PassportUsecase, logger log.Logger) *ClientHookUsecase {
	return &ClientHookUsecase{
		repo:     repo,
		passport: passport,
		root:     clientHookRoot(),
		log:      log.NewHelper(log.With(logger, "module", "biz/client_hook")),
	}
}

func clientHookBox() *secretbox.Box { return secretbox.New(auth.AuthSecretKey) }

// clientHookRoot Hook 包目录的绝对路径。
func clientHookRoot() string {
	root, err := filepath.Abs(clientHookDataDir)
	if err != nil {
		return clientHookDataDir
	}
	return root
}

// clientHookFile 一个版本加密后的包。
func clientHookFile(root, id string) string {
	return filepath.Join(root, id+".mhook")
}

// clientHookPlatform 认平台：windows / android。
func clientHookPlatform(p string) (clienthook.Platform, error) {
	platform := clienthook.Platform(p)
	if clienthook.PlatformValidator(platform) != nil {
		return "", ErrClientHookPlatform
	}
	return platform, nil
}

// LaunchHook 这台服务器所属游戏、这个平台现在的 Hook 包是哪个版本；包里的信息不给，客户端解密后自己看。
func (uc *ClientHookUsecase) LaunchHook(ctx context.Context, userID string, req *v1.GetLaunchHookRequest) (*v1.LaunchHook, error) {
	h, err := uc.current(ctx, userID, req.ServerId, req.Platform)
	if err != nil {
		return nil, err
	}
	return &v1.LaunchHook{Id: h.ID, Sha256: h.Sha256, Size: h.Size, PublicKey: h.PublicKey}, nil
}

// DownloadLaunchHook 下载加密后的 Hook 包。
func (uc *ClientHookUsecase) DownloadLaunchHook(ctx context.Context, userID string, req *v1.LaunchHookRequest) (*httpbody.HttpBody, error) {
	h, err := uc.version(ctx, userID, req.ServerId, req.Platform, req.Id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(clientHookFile(uc.root, h.ID))
	if err != nil {
		uc.log.Errorf("read client hook %s: %v", h.ID, err)
		return nil, ErrSystem(err)
	}
	return &httpbody.HttpBody{ContentType: "application/octet-stream", Data: data}, nil
}

// RequestKey 用这个版本的 RSA 私钥解开客户端的会话密钥，回用会话密钥加密的版本密钥。
func (uc *ClientHookUsecase) RequestKey(ctx context.Context, userID string, req *v1.RequestLaunchHookKeyRequest) (*v1.LaunchHookKey, error) {
	h, err := uc.version(ctx, userID, req.ServerId, req.Platform, req.Id)
	if err != nil {
		return nil, err
	}
	request, err := base64.StdEncoding.DecodeString(req.Request)
	if err != nil {
		return nil, ErrClientHookKeyRequest
	}
	box := clientHookBox()
	priv, err := box.Decrypt(h.PrivateKey)
	if err != nil {
		return nil, ErrSystem(err)
	}
	session, err := clientpack.OpenKeyRequest(priv, request)
	if err != nil {
		return nil, ErrClientHookKeyRequest
	}
	content, err := box.Decrypt(h.ContentKey)
	if err != nil {
		return nil, ErrSystem(err)
	}
	key, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return nil, ErrSystem(err)
	}
	sealed, err := clientpack.SealKey(session, key, h.ID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.LaunchHookKey{Key: base64.StdEncoding.EncodeToString(sealed)}, nil
}

// current 玩家能玩这台服务器时，它所属游戏、这个平台现在的 Hook 包。
func (uc *ClientHookUsecase) current(ctx context.Context, userID, serverID, platform string) (*gen.ClientHook, error) {
	p, err := clientHookPlatform(platform)
	if err != nil {
		return nil, err
	}
	game, err := uc.passport.LaunchGame(ctx, userID, serverID)
	if err != nil {
		return nil, err
	}
	h, err := uc.repo.Hook(ctx, game, p)
	if gen.IsNotFound(err) {
		return nil, ErrClientHookNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return h, nil
}

// version 现在的 Hook 包，且正是 id 这个版本（已经被替换时为 ErrClientHookNotFound）。
func (uc *ClientHookUsecase) version(ctx context.Context, userID, serverID, platform, id string) (*gen.ClientHook, error) {
	h, err := uc.current(ctx, userID, serverID, platform)
	if err != nil {
		return nil, err
	}
	if h.ID != id {
		return nil, ErrClientHookNotFound
	}
	return h, nil
}
