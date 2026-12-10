package biz

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/api/httpbody"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/clienthook"
	"momoko/internal/data/ent/gen/clienthookaccess"
	"momoko/pkg/auth"
	"momoko/pkg/clientpack"
	"momoko/pkg/response"
	"momoko/pkg/secretbox"
)

// 客户端 Hook：启动器与安卓客户端用的 Hook 包（格式与加密见 pkg/clientpack）。每个游戏、每个平台只有一个包：
// 管理员上传明文包（client_hook_admin.go），Momoko 为这个版本生成密钥与 RSA 密钥对、加密后保存，替换掉原来的；
// 能玩一台服务器的通行证玩家取这台服务器所属游戏现在的加密包（包里的信息解密后才看得到），每次启动再用 RSA 加密的
// 请求申请这个版本的密钥（这里）。
// 加密后的文件在主控本机 data/client-hooks/<版本 id>.mhook，密钥与私钥用 secretbox 加密后落库。
// 每次下载加密包、申请版本密钥都记一条访问记录（成功与失败都记，保留 clientHookAccessKeep），管理端在客户端 Hook 页查看。

const clientHookDataDir = "data/client-hooks"

// clientHookAccessKeep 访问记录保留的时长；clientHookAccessPrune 两次清理之间至少隔多久。
const (
	clientHookAccessKeep  = 180 * 24 * time.Hour
	clientHookAccessPrune = time.Hour
)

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

	// AddAccess 记一条下载或申请密钥
	AddAccess(ctx context.Context, a *gen.ClientHookAccess) error
	// Accesses 按筛选分页列出访问记录，从新到旧；同时返回总数
	Accesses(ctx context.Context, f ClientHookAccessFilter) ([]*gen.ClientHookAccess, int, error)
	// PruneAccesses 删掉 before 之前的访问记录
	PruneAccesses(ctx context.Context, before time.Time) error
	// PassportUsers 通行证用户 id → 用户（已注销的不在结果里）
	PassportUsers(ctx context.Context, ids []string) (map[string]*gen.PassportUser, error)
}

// ClientHookAccessFilter 访问记录的筛选（空值不限）。
type ClientHookAccessFilter struct {
	Game     string
	Platform string
	// Kind download / key
	Kind     string
	UserID   string
	ServerID string
	Success  *bool
	Offset   int
	Limit    int
}

// ClientHookUsecase 用户端的客户端 Hook：给能玩服务器的玩家现在的 Hook 包和这个版本的密钥。
type ClientHookUsecase struct {
	repo     ClientHookRepo
	passport *PassportUsecase
	root     string
	log      *log.Helper
	// pruned 上次清理访问记录的时间（Unix 秒）
	pruned atomic.Int64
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

// DownloadLaunchHook 下载加密后的 Hook 包；记一条访问记录。
func (uc *ClientHookUsecase) DownloadLaunchHook(ctx context.Context, userID string, req *v1.LaunchHookRequest) (out *httpbody.HttpBody, err error) {
	var h *gen.ClientHook
	defer func() {
		uc.audit(ctx, clienthookaccess.KindDownload, userID, req.ServerId, req.Platform, req.Id, h, err)
	}()
	if h, err = uc.version(ctx, userID, req.ServerId, req.Platform, req.Id); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(clientHookFile(uc.root, h.ID))
	if err != nil {
		uc.log.Errorf("read client hook %s: %v", h.ID, err)
		return nil, ErrSystem(err)
	}
	return &httpbody.HttpBody{ContentType: "application/octet-stream", Data: data}, nil
}

// RequestKey 用这个版本的 RSA 私钥解开客户端的会话密钥，回用会话密钥加密的版本密钥；记一条访问记录。
func (uc *ClientHookUsecase) RequestKey(ctx context.Context, userID string, req *v1.RequestLaunchHookKeyRequest) (out *v1.LaunchHookKey, err error) {
	var h *gen.ClientHook
	defer func() {
		uc.audit(ctx, clienthookaccess.KindKey, userID, req.ServerId, req.Platform, req.Id, h, err)
	}()
	if h, err = uc.version(ctx, userID, req.ServerId, req.Platform, req.Id); err != nil {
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

// audit 记一次下载或申请密钥：游戏与版本号取自请求到的版本，请求被拒绝时游戏取自请求的服务器。记录失败只写日志，不影响这次请求；
// 顺带清理过期的记录（最多每 clientHookAccessPrune 一次）。
func (uc *ClientHookUsecase) audit(ctx context.Context, kind clienthookaccess.Kind, userID, serverID, platform, hookID string, h *gen.ClientHook, err error) {
	ctx = context.WithoutCancel(ctx)
	client := PassportClientOf(ctx)
	a := &gen.ClientHookAccess{
		ID:        uuid.NewString(),
		Kind:      kind,
		UserID:    userID,
		ServerID:  clip(serverID, 64),
		Platform:  clip(platform, 16),
		HookID:    clip(hookID, 64),
		Success:   err == nil,
		IP:        clip(client.IP, 64),
		UserAgent: clip(client.UserAgent, 512),
	}
	if h != nil {
		a.Game, a.Version = h.Game, h.Version
	} else if s, gerr := uc.passport.Servers().Get(ctx, serverID); gerr == nil {
		a.Game = s.Game
	}
	if err != nil {
		a.ErrorCode = clip(clientHookErrorCode(err), 64)
	}
	if aerr := uc.repo.AddAccess(ctx, a); aerr != nil {
		uc.log.Errorf("record client hook access: %v", aerr)
	}
	now := time.Now()
	last := uc.pruned.Load()
	if now.Unix()-last >= int64(clientHookAccessPrune/time.Second) && uc.pruned.CompareAndSwap(last, now.Unix()) {
		if perr := uc.repo.PruneAccesses(ctx, now.Add(-clientHookAccessKeep)); perr != nil {
			uc.log.Errorf("prune client hook accesses: %v", perr)
		}
	}
}

// clientHookErrorCode 访问记录里的失败原因：业务错误为它的代码，内部错误为 SYSTEM_ERROR。
func clientHookErrorCode(err error) string {
	var e response.Error
	if errors.As(err, &e) && e.Code < 500 {
		return e.Message
	}
	return "SYSTEM_ERROR"
}

// clip 截到最多 n 个字节（按 UTF-8 字符边界）。
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
