package biz

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	entgameserver "momoko/internal/data/ent/gen/gameserver"
	"momoko/pkg/auth"
	authpkg "momoko/pkg/auth"
	"momoko/pkg/mgp"
	"momoko/pkg/mgpauth"
	"momoko/pkg/response"
	"momoko/pkg/secretbox"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var (
	ErrGameServerNotFound   = response.BadRequest("游戏服务器不存在")
	ErrGameServerNoMGP      = response.BadRequest("这台服务器没有接入 MGP")
	ErrGameServerInvalid    = response.BadRequest("游戏服务器参数无效")
	ErrGameAdapterNotFound  = response.BadRequest("不支持的游戏")
	ErrGameAdapterModeLimit = response.BadRequest("这款游戏不支持该接入方式")
	ErrGameClientLaunchOff  = response.BadRequest("这款游戏不支持用通行证启动客户端")
	ErrGameClientAppMissing = response.BadRequest("还没有生成客户端应用凭据")
)

// GameMGPError 把 MGP 错误映射为业务错误（400，信息为「错误码: 信息」）；MGP 签名失败也是 400，
// 不能让前端当成 Momoko 登录失效。
func GameMGPError(err error) error {
	var e *mgp.Error
	if !errors.As(err, &e) {
		return ErrSystem(err)
	}
	return response.BadRequest(e.Code + ": " + e.Message)
}

// result 返回游戏服务端接口的内容；游戏服务端的错误转为接口错误。
func result[T any](v *T, err error) (*T, error) {
	if err != nil {
		return nil, GameMGPError(err)
	}
	return v, nil
}

// 游戏服务器运行状态。
const (
	GameStateRunning     = "running"
	GameStateStopped     = "stopped"
	GameStateUnreachable = "unreachable"
	GameStateMaintenance = "maintenance"
	GameStateUnknown     = "unknown"
)

// GameProbe 一次 MGP 探测结果。
type GameProbe struct {
	OK        bool
	LatencyMs int
	Error     string
	Status    string
	At        time.Time
}

// GameServerRepo 游戏服务器的持久化。
type GameServerRepo interface {
	Get(ctx context.Context, id string) (*gen.GameServer, error)
	List(ctx context.Context) ([]*gen.GameServer, error)
	// ListByKeyID MGP key_id 为 keyID 的服务器。
	ListByKeyID(ctx context.Context, keyID string) ([]*gen.GameServer, error)
	// GetByClientAppID 客户端应用 ID 为 appID 的服务器。
	GetByClientAppID(ctx context.Context, appID string) (*gen.GameServer, error)
	// SetClientApp 写入服务器的客户端应用 ID 与加密后的应用密钥（应用 ID 与其他服务器重复时返回唯一约束错误）。
	SetClientApp(ctx context.Context, id, appID, secret string) (*gen.GameServer, error)
	Create(ctx context.Context, s *gen.GameServer) (*gen.GameServer, error)
	// Update 写回可修改字段（名称、标签、封面、备注、接入方式、MGP 地址与密钥、托管信息、通行证可见性、客户端地址、时区）。
	Update(ctx context.Context, s *gen.GameServer) (*gen.GameServer, error)
	// Delete 删除服务器及 Momoko 侧的关联数据（使用权限、游玩记录、邀请、自助设置、配置草稿、邮件、兑换码、客户端日志）；GM 记录保留。
	Delete(ctx context.Context, id string) error
	SaveManifest(ctx context.Context, id, manifest string, at time.Time) error
	SaveProbe(ctx context.Context, id string, p GameProbe) error
	AddHistory(ctx context.Context, h *gen.GameServerHistory) error
	// FinishHistory 写回一条记录的结果（进行中 → 成功 / 失败 / 已回滚）。
	FinishHistory(ctx context.Context, id, result, message string, params map[string]string) error
	// ListHistory 按时间倒序分页列出记录（kind 为空表示全部）。
	ListHistory(ctx context.Context, serverID, kind string, offset, limit int) ([]*gen.GameServerHistory, int, error)
	// LastHistory 最近一条匹配的记录（result 为空表示不限）。
	LastHistory(ctx context.Context, serverID, kind, action, result string) (*gen.GameServerHistory, error)
	// FailInterrupted 把重启前仍在进行中的记录与备份标记为失败。
	FailInterrupted(ctx context.Context, message string) error
	// GetInstance 按 id 读取应用实例（不按用户过滤；托管进程由游戏服务器管理权限控制）。
	GetInstance(ctx context.Context, id string) (*gen.Instance, error)
	// ListHostedInstances 工作目录是 dir 的托管进程（Momoko 托管时创建、标签为 game 的应用实例）。
	ListHostedInstances(ctx context.Context, dir string) ([]*gen.Instance, error)
	CreateBackup(ctx context.Context, b *gen.GameServerBackup) (*gen.GameServerBackup, error)
	UpdateBackup(ctx context.Context, b *gen.GameServerBackup) error
	GetBackup(ctx context.Context, id string) (*gen.GameServerBackup, error)
	// ListBackups 按时间倒序分页列出备份（limit <= 0 表示全部）。
	ListBackups(ctx context.Context, serverID string, offset, limit int) ([]*gen.GameServerBackup, int, error)
	DeleteBackup(ctx context.Context, id string) error
}

// GameServerUsecase 游戏服务器：接入信息、MGP 客户端、manifest / status 缓存与定时探测。
// GM 运营、通行证、邮件与兑换码都经它拿到服务器与 MGP 客户端。
type GameServerUsecase struct {
	repo     GameServerRepo
	configUc *ConfigUsecase // 储存（应用图标与背景）
	log      *log.Helper
	// hostedSync 托管服务器按服务端配置刷新接入信息（GameHostingUsecase 注册）
	hostedSync func(ctx context.Context, s *gen.GameServer)
	// passportAccessChanged 通行证使用权限改了之后调用（PassportAdminUsecase 注册：公开改成仅邀请时踢掉不能再用的人）
	passportAccessChanged func(ctx context.Context, old string, s *gen.GameServer)

	mu        sync.Mutex
	clients   map[string]*gameClient
	manifests map[string]*cachedManifest
	statuses  map[string]*cachedStatus
}

type gameClient struct {
	fingerprint string
	client      *mgp.Client
}

type cachedManifest struct {
	at       time.Time
	manifest *mgp.Manifest
}

type cachedStatus struct {
	at     time.Time
	status *mgp.Status
	err    error
}

const (
	gameManifestTTL = 10 * time.Minute
	gameStatusTTL   = 5 * time.Second
	gameProbeEvery  = 30 * time.Second
)

func NewGameServerUsecase(repo GameServerRepo, configUc *ConfigUsecase, logger log.Logger) *GameServerUsecase {
	uc := &GameServerUsecase{
		repo:      repo,
		configUc:  configUc,
		log:       log.NewHelper(log.With(logger, "module", "biz/game")),
		clients:   map[string]*gameClient{},
		manifests: map[string]*cachedManifest{},
		statuses:  map[string]*cachedStatus{},
	}
	go uc.probeLoop()
	return uc
}

func gameBox() *secretbox.Box { return secretbox.New(authpkg.AuthSecretKey) }

// EncryptGameSecret 加密 MGP 密钥后再落库。
func EncryptGameSecret(secret string) (string, error) { return gameBox().Encrypt(secret) }

// SetHostedSync 托管用例注册：读取托管服务器时按服务端配置文件刷新接入信息（配置文件是唯一的依据）。
func (uc *GameServerUsecase) SetHostedSync(fn func(ctx context.Context, s *gen.GameServer)) {
	uc.hostedSync = fn
}

func (uc *GameServerUsecase) syncHosted(ctx context.Context, s *gen.GameServer) {
	if uc.hostedSync != nil && s.Mode == entgameserver.ModeHosted {
		uc.hostedSync(ctx, s)
	}
}

// Get 读取服务器（托管的按服务端配置文件刷新接入信息）。
func (uc *GameServerUsecase) Get(ctx context.Context, id string) (*gen.GameServer, error) {
	s, err := uc.repo.Get(ctx, id)
	if gen.IsNotFound(err) {
		return nil, ErrGameServerNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	uc.syncHosted(ctx, s)
	return s, nil
}

// List 读取全部服务器（几百台以内，内存筛选；托管的按服务端配置文件刷新接入信息）。
func (uc *GameServerUsecase) List(ctx context.Context) ([]*gen.GameServer, error) {
	list, err := uc.repo.List(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	for _, s := range list {
		uc.syncHosted(ctx, s)
	}
	return list, nil
}

// ByKeyID MGP key_id 为 keyID 且接入了 MGP 的服务器（托管的按服务端配置文件刷新接入信息后再核对）。
func (uc *GameServerUsecase) ByKeyID(ctx context.Context, keyID string) ([]*gen.GameServer, error) {
	list, err := uc.repo.ListByKeyID(ctx, keyID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := make([]*gen.GameServer, 0, len(list))
	for _, s := range list {
		uc.syncHosted(ctx, s)
		if s.KeyID == keyID && MGPConfigured(s) {
			out = append(out, s)
		}
	}
	return out, nil
}

// ByClientAppID 读取客户端应用 ID 为 appID 的服务器（托管的按服务端配置文件刷新接入信息）。
func (uc *GameServerUsecase) ByClientAppID(ctx context.Context, appID string) (*gen.GameServer, error) {
	if appID == "" {
		return nil, ErrGameServerNotFound
	}
	s, err := uc.repo.GetByClientAppID(ctx, appID)
	if gen.IsNotFound(err) {
		return nil, ErrGameServerNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	uc.syncHosted(ctx, s)
	return s, nil
}

// newClientAppID 生成客户端应用 ID：app_ 加 10 字节随机数的 base32（RFC 4648 字母表转小写，无填充，16 个字符）。
func newClientAppID() (string, error) {
	buf := make([]byte, 10)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "app_" + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf)), nil
}

// derefString 可空字符串的值（nil 为空串）。
func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// newClientAppSecret 生成客户端应用密钥：32 字节随机数的无填充 base64url（43 个字符）。
func newClientAppSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// clientAppServer 读取支持客户端启动的服务器。
func (uc *GameServerUsecase) clientAppServer(ctx context.Context, id string) (*gen.GameServer, error) {
	s, err := uc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if a, ok := GameAdapterByID(s.Game); !ok || !a.ClientLaunch() {
		return nil, ErrGameClientLaunchOff
	}
	return s, nil
}

// prepareClientApp 生成新的客户端应用凭据：secretOnly 时沿用当前应用 ID（还没有生成时报错），
// 否则换一个没被其他服务器占用的应用 ID。返回应用 ID 与应用密钥明文。
func (uc *GameServerUsecase) prepareClientApp(ctx context.Context, s *gen.GameServer, secretOnly bool) (string, string, error) {
	appID := ""
	if secretOnly {
		if appID = derefString(s.ClientAppID); appID == "" {
			return "", "", ErrGameClientAppMissing
		}
	}
	for attempt := 0; appID == ""; attempt++ {
		if attempt == 3 {
			return "", "", ErrSystem(errors.New("client app id collides with existing servers"))
		}
		next, err := newClientAppID()
		if err != nil {
			return "", "", ErrSystem(err)
		}
		if _, err := uc.repo.GetByClientAppID(ctx, next); gen.IsNotFound(err) {
			appID = next
		} else if err != nil {
			return "", "", ErrSystem(err)
		}
	}
	secret, err := newClientAppSecret()
	if err != nil {
		return "", "", ErrSystem(err)
	}
	return appID, secret, nil
}

// saveClientApp 保存客户端应用凭据：应用密钥与 MGP 密钥一样加密后落库；旧凭据随之失效。
func (uc *GameServerUsecase) saveClientApp(ctx context.Context, s *gen.GameServer, appID, secret string) (*gen.GameServer, error) {
	enc, err := EncryptGameSecret(secret)
	if err != nil {
		return nil, ErrSystem(err)
	}
	updated, err := uc.repo.SetClientApp(ctx, s.ID, appID, enc)
	if gen.IsNotFound(err) {
		return nil, ErrGameServerNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return updated, nil
}

// Repo 暴露持久化（托管、更新与备份等同属游戏服务器管理的用例使用）。
func (uc *GameServerUsecase) Repo() GameServerRepo { return uc.repo }

// MGPConfigured 判断服务器是否接入了 MGP。
func MGPConfigured(s *gen.GameServer) bool {
	return s.MgpEndpoint != "" && s.KeyID != "" && s.Secret != ""
}

// Client 返回服务器的 MGP 客户端（按接入信息缓存）。
func (uc *GameServerUsecase) Client(s *gen.GameServer) (*mgp.Client, error) {
	if !MGPConfigured(s) {
		return nil, ErrGameServerNoMGP
	}
	fp := s.MgpEndpoint + "\x00" + s.KeyID + "\x00" + s.Secret
	uc.mu.Lock()
	defer uc.mu.Unlock()
	if c, ok := uc.clients[s.ID]; ok && c.fingerprint == fp {
		return c.client, nil
	}
	secret, err := gameBox().Decrypt(s.Secret)
	if err != nil {
		return nil, response.BadRequest("MGP 密钥无法解密（主密钥变更或数据损坏），请重新填写密钥")
	}
	client, err := mgp.NewClient(mgp.Credentials{Endpoint: s.MgpEndpoint, KeyID: s.KeyID, Secret: secret})
	if err != nil {
		return nil, response.BadRequest(err.Error())
	}
	uc.clients[s.ID] = &gameClient{fingerprint: fp, client: client}
	return client, nil
}

// ClientOf 读取服务器并返回其 MGP 客户端。
func (uc *GameServerUsecase) ClientOf(ctx context.Context, id string) (*gen.GameServer, *mgp.Client, error) {
	s, err := uc.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	c, err := uc.Client(s)
	if err != nil {
		return nil, nil, err
	}
	return s, c, nil
}

func (uc *GameServerUsecase) forget(id string) {
	uc.mu.Lock()
	delete(uc.clients, id)
	delete(uc.manifests, id)
	delete(uc.statuses, id)
	uc.mu.Unlock()
}

// Manifest 返回服务器的 manifest：内存缓存 10 分钟，其次读库里的缓存，都没有时现拉。
func (uc *GameServerUsecase) Manifest(ctx context.Context, s *gen.GameServer) (*mgp.Manifest, error) {
	uc.mu.Lock()
	if c, ok := uc.manifests[s.ID]; ok && time.Since(c.at) < gameManifestTTL {
		uc.mu.Unlock()
		return c.manifest, nil
	}
	uc.mu.Unlock()
	if m, err := uc.FetchManifest(ctx, s); err == nil {
		return m, nil
	} else if s.Manifest == "" {
		return nil, err
	}
	// 服务端暂时不可达：用库里最近一次的缓存。
	m, err := mgp.ParseManifest(json.RawMessage(s.Manifest))
	if err != nil {
		return nil, ErrSystem(err)
	}
	return m, nil
}

// FetchManifest 现拉 manifest 并写入缓存与库。
func (uc *GameServerUsecase) FetchManifest(ctx context.Context, s *gen.GameServer) (*mgp.Manifest, error) {
	c, err := uc.Client(s)
	if err != nil {
		return nil, err
	}
	m, err := c.Manifest(ctx)
	if err != nil {
		var me *mgp.Error
		if errors.As(err, &me) {
			return nil, GameMGPError(err)
		}
		return nil, response.BadRequest("manifest 无法解析：" + err.Error())
	}
	raw := m.Raw
	now := time.Now()
	uc.mu.Lock()
	uc.manifests[s.ID] = &cachedManifest{at: now, manifest: m}
	uc.mu.Unlock()
	if string(raw) != s.Manifest {
		if err := uc.repo.SaveManifest(ctx, s.ID, string(raw), now); err != nil {
			uc.log.Warnf("save manifest of %s: %v", s.ID, err)
		}
		s.Manifest = string(raw)
	}
	return m, nil
}

// Status 返回实时 status（5 秒内复用），并记录探测结果。
func (uc *GameServerUsecase) Status(ctx context.Context, s *gen.GameServer) (*mgp.Status, error) {
	uc.mu.Lock()
	if c, ok := uc.statuses[s.ID]; ok && time.Since(c.at) < gameStatusTTL {
		uc.mu.Unlock()
		return c.status, c.err
	}
	uc.mu.Unlock()
	st, err := uc.probe(ctx, s)
	return st, err
}

func (uc *GameServerUsecase) probe(ctx context.Context, s *gen.GameServer) (*mgp.Status, error) {
	c, err := uc.Client(s)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	st, err := c.Status(ctx)
	p := GameProbe{At: time.Now(), LatencyMs: int(time.Since(start).Milliseconds())}
	if err == nil {
		p.OK = true
		p.Status = string(st.Raw)
	}
	if err != nil {
		p.Error = err.Error()
		if code := mgp.CodeOf(err); code != "" {
			p.Error = code
		}
		err = GameMGPError(err)
	}
	uc.mu.Lock()
	uc.statuses[s.ID] = &cachedStatus{at: time.Now(), status: st, err: err}
	uc.mu.Unlock()
	if saveErr := uc.repo.SaveProbe(context.WithoutCancel(ctx), s.ID, p); saveErr != nil {
		uc.log.Warnf("save probe of %s: %v", s.ID, saveErr)
	}
	s.ProbeOk, s.ProbeLatencyMs, s.ProbeError, s.ProbeAt = p.OK, p.LatencyMs, p.Error, &p.At
	if p.OK {
		s.Status, s.StatusAt, s.LastOnlineAt = p.Status, &p.At, &p.At
	}
	return st, err
}

// probeLoop 定时探测全部接入了 MGP 的服务器（status 与延迟；manifest 过期时顺带刷新）。
func (uc *GameServerUsecase) probeLoop() {
	time.Sleep(5 * time.Second)
	ticker := time.NewTicker(gameProbeEvery)
	defer ticker.Stop()
	for {
		uc.probeAll()
		<-ticker.C
	}
}

func (uc *GameServerUsecase) probeAll() {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	list, err := uc.List(ctx)
	if err != nil {
		return
	}
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, s := range list {
		if !MGPConfigured(s) {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(s *gen.GameServer) {
			defer wg.Done()
			defer func() { <-sem }()
			if _, err := uc.probe(ctx, s); err != nil {
				return
			}
			if s.ManifestAt == nil || time.Since(*s.ManifestAt) > gameManifestTTL {
				_, _ = uc.FetchManifest(ctx, s)
			}
		}(s)
	}
	wg.Wait()
}

// Location 返回服务器的时区（「今天」与每日次数按它的自然日计算）。
func (uc *GameServerUsecase) Location(s *gen.GameServer) *time.Location {
	if s.Timezone != "" {
		if loc, err := time.LoadLocation(s.Timezone); err == nil {
			return loc
		}
	}
	return time.Local
}

// DayStart 返回服务器时区下 t 所在自然日的开始。
func (uc *GameServerUsecase) DayStart(s *gen.GameServer, t time.Time) time.Time {
	t = t.In(uc.Location(s))
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// periodAnchor 多天刷新周期的起点（2024-01-01，周一）：每 7 天的周期在周一 0 点刷新。
var periodAnchor = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

// PeriodWindow 服务器时区下 t 所在「每 days 天」刷新周期的开始与下次刷新时间（都在 0 点）；
// 周期从 2024-01-01 起按 days 天切分。days <= 0（永久不刷新）返回零值开始时间（统计全部）与 nil。
func (uc *GameServerUsecase) PeriodWindow(s *gen.GameServer, days int, t time.Time) (time.Time, *time.Time) {
	if days <= 0 {
		return time.Time{}, nil
	}
	day := uc.DayStart(s, t)
	// 按日历日计算距起点的天数（不受夏令时影响）
	n := int(time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC).Sub(periodAnchor).Hours() / 24)
	offset := n % days
	if offset < 0 {
		offset += days
	}
	start := day.AddDate(0, 0, -offset)
	next := start.AddDate(0, 0, days)
	return start, &next
}

// cachedStatusOf 解析库里的 status 缓存。
func cachedStatusOf(s *gen.GameServer) *mgp.Status {
	if s.Status == "" {
		return nil
	}
	st, err := mgp.ParseStatus(json.RawMessage(s.Status))
	if err != nil {
		return nil
	}
	return st
}

// cachedManifestOf 解析库里的 manifest 缓存。
func cachedManifestOf(s *gen.GameServer) *mgp.Manifest {
	if s.Manifest == "" {
		return nil
	}
	m, err := mgp.ParseManifest(json.RawMessage(s.Manifest))
	if err != nil {
		return nil
	}
	return m
}

// gameProbeFresh 探测结果在 2 个探测周期内视为有效。
func gameProbeFresh(s *gen.GameServer) bool {
	return s.ProbeAt != nil && time.Since(*s.ProbeAt) < 3*gameProbeEvery
}

// StateOf 推断运行状态：仅 GM 以 MGP 可达为准；托管服务器的进程状态由托管用例补充（见 HostedState）。
func (uc *GameServerUsecase) StateOf(s *gen.GameServer) string {
	if !MGPConfigured(s) {
		return GameStateUnknown
	}
	if !gameProbeFresh(s) {
		return GameStateUnknown
	}
	if !s.ProbeOk {
		return GameStateUnreachable
	}
	if st := cachedStatusOf(s); st != nil && st.Maintenance.Enabled {
		return GameStateMaintenance
	}
	return GameStateRunning
}

// Brief 生成服务器摘要。
func (uc *GameServerUsecase) Brief(ctx context.Context, s *gen.GameServer) *v1.GameServerBrief {
	b := &v1.GameServerBrief{
		Id:             s.ID,
		Game:           s.Game,
		Name:           s.Name,
		Mode:           string(s.Mode),
		Tags:           s.Tags,
		State:          uc.StateOf(s),
		Online:         -1,
		Registered:     -1,
		MgpOk:          s.ProbeOk && gameProbeFresh(s),
		MgpLatencyMs:   int32(s.ProbeLatencyMs),
		MgpConfigured:  MGPConfigured(s),
		NodeId:         s.NodeID,
		AppIcon:        s.AppIcon,
		AppBackground:  s.AppBackground,
		PassportAccess: string(s.PassportAccess),
	}
	if b.Tags == nil {
		b.Tags = []string{}
	}
	if a, ok := GameAdapterByID(s.Game); ok && s.Mode == "hosted" && a.Hosting != nil {
		if state := a.Hosting.State(ctx, s); state != "" && !(state == GameStateRunning && b.State == GameStateMaintenance) {
			b.State = state
		}
	}
	if m := cachedManifestOf(s); m != nil {
		b.GameName, b.Theme = m.Game.Name, m.Game.Theme
	}
	if st := cachedStatusOf(s); st != nil && b.MgpOk {
		b.Online, b.Registered = int32(st.Online), int32(st.Registered)
	}
	return b
}

// Search 搜索服务器（名称、标签、游戏），最多 limit 条。
func (uc *GameServerUsecase) Search(ctx context.Context, q, game string, limit int, filter func(*gen.GameServer) bool) (*v1.SearchGameServersResponse, error) {
	if limit <= 0 || limit > 20 {
		limit = 20
	}
	list, err := uc.List(ctx)
	if err != nil {
		return nil, err
	}
	q = strings.ToLower(strings.TrimSpace(q))
	out := &v1.SearchGameServersResponse{}
	var matched []*gen.GameServer
	for _, s := range list {
		if filter != nil && !filter(s) {
			continue
		}
		out.Total++
		if game != "" && s.Game != game {
			continue
		}
		if q != "" && !gameServerMatches(s, q) {
			continue
		}
		matched = append(matched, s)
	}
	sort.SliceStable(matched, func(i, j int) bool { return matched[i].Name < matched[j].Name })
	for i, s := range matched {
		if i >= limit {
			break
		}
		out.Items = append(out.Items, uc.Brief(ctx, s))
	}
	return out, nil
}

func gameServerMatches(s *gen.GameServer, q string) bool {
	if s.ID == q || strings.Contains(strings.ToLower(s.Name), q) || strings.Contains(strings.ToLower(s.Game), q) ||
		strings.Contains(strings.ToLower(s.MgpEndpoint), q) {
		return true
	}
	for _, t := range s.Tags {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	if m := cachedManifestOf(s); m != nil && strings.Contains(strings.ToLower(m.Game.Name), q) {
		return true
	}
	return false
}

// JSONValue 把原始 JSON 转为 protobuf Value（透传给前端）。
func JSONValue(raw json.RawMessage) *structpb.Value {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	pv, err := structpb.NewValue(v)
	if err != nil {
		return nil
	}
	return pv
}

// Info 生成服务器详情。
func (uc *GameServerUsecase) Info(ctx context.Context, s *gen.GameServer) *v1.GameServerInfo {
	info := &v1.GameServerInfo{
		Brief:             uc.Brief(ctx, s),
		MgpEndpoint:       s.MgpEndpoint,
		KeyId:             s.KeyID,
		ProbeError:        s.ProbeError,
		InstallDir:        s.InstallDir,
		PassportAccess:    string(s.PassportAccess),
		ClientSdkUrl:      clientURL(s, ClientEndpointSDK),
		ClientGameUrl:     clientURL(s, ClientEndpointGame),
		ClientResourceUrl: clientURL(s, ClientEndpointResource),
		ClientAppId:       derefString(s.ClientAppID),
		Timezone:          s.Timezone,
		Remark:            s.Remark,
		Status:            JSONValue(json.RawMessage(s.Status)),
		CreateTime:        timestamppb.New(s.CreateTime),
		UpdateTime:        timestamppb.New(s.UpdateTime),
	}
	if s.KeyRotatedAt != nil {
		info.KeyRotatedAt = timestamppb.New(*s.KeyRotatedAt)
	}
	if s.ProbeAt != nil {
		info.ProbeAt = timestamppb.New(*s.ProbeAt)
	}
	if s.LastOnlineAt != nil {
		info.LastOnlineAt = timestamppb.New(*s.LastOnlineAt)
	}
	if s.StatusAt != nil {
		info.StatusAt = timestamppb.New(*s.StatusAt)
	}
	if m := cachedManifestOf(s); m != nil {
		info.Protocol = int32(m.Protocol)
		info.ServerVersion = m.Server.Version
	}
	if a, ok := GameAdapterByID(s.Game); ok {
		info.Capabilities = a.ServerCapabilities(s)
		if s.Mode == entgameserver.ModeHosted && a.Hosting != nil {
			a.Hosting.Describe(ctx, s, info)
		}
	}
	if len(info.Processes) == 0 {
		for _, p := range s.Processes {
			info.Processes = append(info.Processes, &v1.GameServerProcessInfo{Role: p.Role, InstanceId: p.InstanceID, State: GameStateUnknown})
		}
	}
	return info
}

// ListServers 服务器列表：筛选、计数、标签与顶部统计。
func (uc *GameServerUsecase) ListServers(ctx context.Context, req *v1.ListGameServersRequest) (*v1.ListGameServersResponse, error) {
	list, err := uc.List(ctx)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(req.Q))
	type row struct {
		s     *gen.GameServer
		brief *v1.GameServerBrief
	}
	rows := make([]row, 0, len(list))
	out := &v1.ListGameServersResponse{Counts: map[string]int32{}, Summary: &v1.GameServersSummary{}}
	games := map[string]struct{}{}
	tags := map[string]int32{}
	for _, s := range list {
		b := uc.Brief(ctx, s)
		rows = append(rows, row{s: s, brief: b})
		out.Summary.Total++
		games[s.Game] = struct{}{}
		if b.State == GameStateRunning || b.State == GameStateMaintenance {
			out.Summary.Running++
		}
		if b.Online > 0 {
			out.Summary.Online += b.Online
		}
	}
	out.Summary.Games = int32(len(games))
	match := func(r row, skip string) bool {
		if q != "" && !gameServerMatches(r.s, q) && !strings.Contains(strings.ToLower(r.s.NodeID), q) {
			return false
		}
		if skip != "game" && req.Game != "" && r.s.Game != req.Game {
			return false
		}
		if skip != "mode" && req.Mode != "" && string(r.s.Mode) != req.Mode {
			return false
		}
		if skip != "state" && req.State != "" && r.brief.State != req.State {
			return false
		}
		if skip != "tag" && req.Tag != "" {
			found := false
			for _, t := range r.s.Tags {
				if t == req.Tag {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	var filtered []row
	for _, r := range rows {
		if match(r, "mode") {
			out.Counts["mode:all"]++
			out.Counts["mode:"+string(r.s.Mode)]++
		}
		if match(r, "game") {
			out.Counts["game:all"]++
			out.Counts["game:"+r.s.Game]++
		}
		if match(r, "state") {
			out.Counts["state:all"]++
			out.Counts["state:"+r.brief.State]++
		}
		if match(r, "tag") {
			for _, t := range r.s.Tags {
				tags[t]++
			}
		}
		if match(r, "") {
			filtered = append(filtered, r)
		}
	}
	for t, n := range tags {
		out.Tags = append(out.Tags, &v1.GameServerTagCount{Tag: t, Count: n})
	}
	sort.Slice(out.Tags, func(i, j int) bool {
		if out.Tags[i].Count != out.Tags[j].Count {
			return out.Tags[i].Count > out.Tags[j].Count
		}
		return out.Tags[i].Tag < out.Tags[j].Tag
	})
	sort.SliceStable(filtered, func(i, j int) bool { return filtered[i].s.CreateTime.Before(filtered[j].s.CreateTime) })
	out.Total = int32(len(filtered))
	page, size := int(req.Page), int(req.PageSize)
	if size <= 0 || size > 200 {
		size = 24
	}
	if page <= 0 {
		page = 1
	}
	for i := (page - 1) * size; i < len(filtered) && i < page*size; i++ {
		out.Items = append(out.Items, uc.Info(ctx, filtered[i].s))
	}
	return out, nil
}

// normalizeTags 去空白、去重，最多 20 个。
func normalizeTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := map[string]struct{}{}
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" || len([]rune(t)) > 32 {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
		if len(out) == 20 {
			break
		}
	}
	return out
}

// CreateServer 接入服务器（仅 GM 方式在这里完成；托管方式由托管用例在此基础上安装与创建进程）。
func (uc *GameServerUsecase) CreateServer(ctx context.Context, req *v1.CreateGameServerRequest) (*gen.GameServer, error) {
	adapter, ok := GameAdapterByID(req.Game)
	if !ok || len(adapter.Modes()) == 0 {
		return nil, ErrGameAdapterNotFound
	}
	mode := req.Mode
	if mode == "" {
		mode = "remote"
	}
	// 托管接入由托管用例完成（安装、写配置、创建进程），这里只处理仅 GM。
	if mode != "remote" || !adapter.SupportsMode(mode) {
		return nil, ErrGameAdapterModeLimit
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, response.BadRequest("名称不能为空")
	}
	s := &gen.GameServer{
		ID:     uuid.NewString(),
		Game:   req.Game,
		Name:   name,
		Tags:   normalizeTags(req.Tags),
		Mode:   gameServerMode(mode),
		Remark: req.Remark,
	}
	if req.MgpEndpoint != "" || req.KeyId != "" || req.Secret != "" {
		if err := uc.applyMGP(s, req.MgpEndpoint, req.KeyId, req.Secret); err != nil {
			return nil, err
		}
	} else if mode == "remote" {
		return nil, response.BadRequest("请填写 MGP 地址、Key ID 与密钥")
	}
	created, err := uc.repo.Create(ctx, s)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if MGPConfigured(created) {
		_, _ = uc.FetchManifest(ctx, created)
		_, _ = uc.probe(ctx, created)
	}
	return created, nil
}

func (uc *GameServerUsecase) applyMGP(s *gen.GameServer, endpoint, keyID, secret string) error {
	if strings.TrimSpace(endpoint) == "" {
		s.MgpEndpoint, s.KeyID, s.Secret = "", "", ""
		return nil
	}
	normalized, err := mgp.NormalizeEndpoint(endpoint)
	if err != nil {
		return response.BadRequest(err.Error())
	}
	keyID = strings.TrimSpace(keyID)
	if keyID == "" {
		return response.BadRequest("Key ID 不能为空")
	}
	if secret != "" {
		// 新密钥（前端生成或手动填写）：校验格式后加密保存。
		if keyID, secret, err = ValidateMGPKey(keyID, secret); err != nil {
			return err
		}
	}
	s.MgpEndpoint, s.KeyID = normalized, keyID
	if secret != "" {
		enc, err := EncryptGameSecret(secret)
		if err != nil {
			return ErrSystem(err)
		}
		s.Secret = enc
	}
	if s.Secret == "" {
		return response.BadRequest("密钥不能为空")
	}
	return nil
}

// UpdateServer 修改服务器的可编辑字段。
func (uc *GameServerUsecase) UpdateServer(ctx context.Context, req *v1.UpdateGameServerRequest) (*gen.GameServer, error) {
	s, err := uc.Get(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if name := strings.TrimSpace(req.Name); name != "" {
		s.Name = name
	}
	s.Tags = normalizeTags(req.Tags)
	s.Remark = req.Remark
	// 托管服务器的 MGP 地址与密钥由服务端配置决定（轮换密钥 / 专用设置），这里不改。
	if s.Mode != entgameserver.ModeHosted {
		if err := uc.applyMGP(s, req.MgpEndpoint, req.KeyId, req.Secret); err != nil {
			return nil, err
		}
	}
	oldAccess := string(s.PassportAccess)
	switch req.PassportAccess {
	case PassportAccessPublic:
		s.PassportAccess = entgameserver.PassportAccessPublic
	case PassportAccessInvite:
		s.PassportAccess = entgameserver.PassportAccessInvite
	case "":
	default:
		return nil, ErrGameServerInvalid
	}
	if req.Timezone != "" {
		if _, err := time.LoadLocation(req.Timezone); err != nil {
			return nil, response.BadRequest("时区无效")
		}
	}
	s.Timezone = req.Timezone
	if err := applyClientURLs(s, req); err != nil {
		return nil, err
	}
	updated, err := uc.repo.Update(ctx, s)
	if err != nil {
		return nil, ErrSystem(err)
	}
	uc.forget(s.ID)
	if MGPConfigured(updated) {
		_, _ = uc.FetchManifest(ctx, updated)
		_, _ = uc.probe(ctx, updated)
	}
	if oldAccess != string(updated.PassportAccess) && uc.passportAccessChanged != nil {
		uc.passportAccessChanged(ctx, oldAccess, updated)
	}
	return updated, nil
}

// OnPassportAccessChanged 注册通行证使用权限改了之后的回调（PassportAdminUsecase）。
func (uc *GameServerUsecase) OnPassportAccessChanged(fn func(ctx context.Context, old string, s *gen.GameServer)) {
	uc.passportAccessChanged = fn
}

// applyClientURLs 保存游戏客户端连接用的地址：只保存这款游戏的客户端用到的（校验并归一化），用不到的清空。
func applyClientURLs(s *gen.GameServer, req *v1.UpdateGameServerRequest) error {
	a, _ := GameAdapterByID(s.Game)
	for _, f := range []struct {
		key, label, raw string
		dst             *string
	}{
		{ClientEndpointSDK, "SDK", req.ClientSdkUrl, &s.ClientSdkURL},
		{ClientEndpointGame, "游戏服务端", req.ClientGameUrl, &s.ClientGameURL},
		{ClientEndpointResource, "资源服务器", req.ClientResourceUrl, &s.ClientResourceURL},
	} {
		if a == nil {
			*f.dst = ""
			continue
		}
		if _, used := a.ClientEndpoint(f.key); !used {
			*f.dst = ""
			continue
		}
		v, err := clientOrigin(f.label, f.raw)
		if err != nil {
			return err
		}
		*f.dst = v
	}
	return nil
}

// clientURL 服务器保存的某种客户端地址。
func clientURL(s *gen.GameServer, key string) string {
	switch key {
	case ClientEndpointSDK:
		return s.ClientSdkURL
	case ClientEndpointGame:
		return s.ClientGameURL
	case ClientEndpointResource:
		return s.ClientResourceURL
	}
	return ""
}

// clientOrigin 校验并归一化游戏客户端连接用的地址：空串表示不填写；否则必须是 http(s) origin
// （不带用户信息、路径、查询与片段），scheme 与主机名转为小写，结果为 scheme://host[:port]。
func clientOrigin(label, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	invalid := response.BadRequest(label + " 地址必须是不带路径的 http(s) 地址，例如 https://example.com:8443")
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Hostname() == "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", invalid
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", invalid
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port := u.Port(); port != "" {
		host += ":" + port
	}
	return scheme + "://" + host, nil
}

// DeleteServer 删除服务器的接入记录与 Momoko 侧数据。
func (uc *GameServerUsecase) DeleteServer(ctx context.Context, id string) error {
	s, err := uc.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return ErrSystem(err)
	}
	uc.forget(id)
	uc.configUc.deleteMedia(ctx, s.AppIconKey, s.AppBackgroundKey)
	return nil
}

// TestServer 测试 MGP 连接：连接、签名、manifest、status。
func (uc *GameServerUsecase) TestServer(ctx context.Context, req *v1.TestGameServerRequest) (*v1.TestGameServerResponse, error) {
	endpoint, keyID, secret := req.MgpEndpoint, req.KeyId, req.Secret
	if req.Id != "" {
		s, err := uc.Get(ctx, req.Id)
		if err != nil {
			return nil, err
		}
		if endpoint == "" {
			endpoint = s.MgpEndpoint
		}
		if keyID == "" {
			keyID = s.KeyID
		}
		if secret == "" && s.Secret != "" {
			secret, _ = gameBox().Decrypt(s.Secret)
		}
	}
	out := &v1.TestGameServerResponse{}
	add := func(key, state string, params map[string]string, err error) {
		c := &v1.GameServerCheck{Key: key, State: state, Params: params}
		if err != nil {
			c.ErrorCode = mgp.CodeOf(err)
			c.ErrorMessage = err.Error()
		}
		out.Checks = append(out.Checks, c)
	}
	client, err := mgp.NewClient(mgp.Credentials{Endpoint: endpoint, KeyID: keyID, Secret: secret})
	if err != nil {
		add("connect", "fail", map[string]string{"endpoint": endpoint}, err)
		add("signature", "pending", nil, nil)
		add("manifest", "pending", nil, nil)
		add("status", "pending", nil, nil)
		return out, nil
	}
	normalized, _ := mgp.NormalizeEndpoint(endpoint)
	start := time.Now()
	st, err := client.Status(ctx)
	latency := time.Since(start)
	switch {
	case err != nil && mgp.IsUnreachable(err):
		add("connect", "fail", map[string]string{"endpoint": normalized}, err)
		add("signature", "pending", nil, nil)
		add("manifest", "pending", nil, nil)
		add("status", "pending", nil, nil)
		return out, nil
	case err != nil && (mgp.CodeOf(err) == "SIGNATURE_INVALID" || mgp.CodeOf(err) == "SIGNATURE_MISSING" || mgp.CodeOf(err) == "CLOCK_SKEW" || mgp.CodeOf(err) == "REPLAY"):
		add("connect", "ok", map[string]string{"endpoint": normalized, "latencyMs": itoa(int(latency.Milliseconds()))}, nil)
		add("signature", "fail", map[string]string{"keyId": keyID}, err)
		add("manifest", "pending", nil, nil)
		add("status", "pending", nil, nil)
		return out, nil
	case err != nil:
		add("connect", "fail", map[string]string{"endpoint": normalized}, err)
		return out, nil
	}
	add("connect", "ok", map[string]string{"endpoint": normalized, "latencyMs": itoa(int(latency.Milliseconds()))}, nil)
	skew := ""
	if st != nil && st.Now > 0 {
		d := time.Since(time.UnixMilli(st.Now)) - latency/2
		if d < 0 {
			d = -d
		}
		skew = strconvFormatSeconds(d)
	}
	add("signature", "ok", map[string]string{"keyId": keyID, "skewSeconds": skew}, nil)
	if m, err := client.Manifest(ctx); err != nil {
		add("manifest", "fail", nil, err)
	} else {
		add("manifest", "ok", map[string]string{
			"game":     m.Game.ID,
			"gameName": m.Game.Name,
			"protocol": itoa(m.Protocol),
			"version":  m.Server.Version,
		}, nil)
	}
	if st != nil {
		add("status", "ok", map[string]string{
			"online":     itoa(st.Online),
			"registered": itoa(int(st.Registered)),
			"version":    st.Version,
		}, nil)
	}
	out.Ok = true
	for _, c := range out.Checks {
		if c.State == "fail" {
			out.Ok = false
		}
	}
	return out, nil
}

// RefreshServer 重新拉取 manifest 与 status。
func (uc *GameServerUsecase) RefreshServer(ctx context.Context, id string) (*gen.GameServer, error) {
	s, err := uc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !MGPConfigured(s) {
		return s, nil
	}
	uc.forget(id)
	if _, err := uc.FetchManifest(ctx, s); err != nil {
		uc.log.Warnf("refresh manifest of %s: %v", id, err)
	}
	_, _ = uc.probe(ctx, s)
	return uc.Get(ctx, id)
}

// ValidateMGPKey 校验 MGP Key ID 与密钥（前端生成或手动填写），返回去掉首尾空白后的值。
func ValidateMGPKey(keyID, secret string) (string, string, error) {
	keyID, secret = strings.TrimSpace(keyID), strings.TrimSpace(secret)
	if err := mgpauth.ValidateKey(keyID, secret); err != nil {
		return "", "", response.BadRequest(err.Error())
	}
	return keyID, secret, nil
}

// 服务器的应用图标与应用背景：管理员在服务器「接入设置」里上传，是服务器图标与背景唯一的来源——管理端、通行证与启动器
// 都只显示这两个链接（GameServerBrief.app_icon / app_background），没有上传时显示空白占位。文件由浏览器直传到储存
// （系统设置 · 储存选用的对象存储来源，放在 app/ 下），Momoko 只保存公开链接与对象 key，换文件或删除时删掉旧文件。

const (
	AppMediaIcon       = "icon"
	AppMediaBackground = "background"

	appMediaPresignTTL = 30 * time.Minute
)

var (
	ErrAppMediaStorage = response.BadRequest("还没有设置储存（系统设置 · 储存）")
	ErrAppMediaKind    = response.BadRequest("只能上传应用图标或应用背景")
	ErrAppMediaSize    = response.BadRequest("文件是空的")
	ErrAppMediaTicket  = response.BadRequest("上传凭证无效或已过期，请重新上传")
	ErrAppMediaMissing = response.BadRequest("文件还没有上传到储存，请重新上传")
)

// appMediaTicket 一次直传的上传凭证（加密后交给前端，完成上传时原样带回）。
type appMediaTicket struct {
	Server string `json:"sv"`
	Kind   string `json:"kd"`
	Key    string `json:"k"`
	Size   int64  `json:"s"`
	Exp    int64  `json:"e"`
}

func validAppMediaKind(kind string) bool { return kind == AppMediaIcon || kind == AppMediaBackground }

// appMediaExt 对象扩展名：原文件名的扩展名（只留小写字母和数字），没有时为 bin。
func appMediaExt(fileName string) string {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(strings.TrimSpace(fileName)), "."))
	if ext == "" || len(ext) > 16 {
		return "bin"
	}
	for _, c := range ext {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return "bin"
		}
	}
	return ext
}

// PresignAppMedia 签发一次图标 / 背景的直传地址与上传凭证。不限文件类型与大小；对象 key 为 app/<uuid>.<原扩展名>，
// Content-Type 用浏览器给出的类型（没有时为 application/octet-stream）。
func (uc *GameServerUsecase) PresignAppMedia(ctx context.Context, req *v1.PresignGameServerAppMediaRequest) (*v1.PresignGameServerAppMediaResponse, error) {
	if _, err := uc.Get(ctx, req.Id); err != nil {
		return nil, err
	}
	if !validAppMediaKind(req.Kind) {
		return nil, ErrAppMediaKind
	}
	if req.Size <= 0 {
		return nil, ErrAppMediaSize
	}
	contentType := strings.TrimSpace(req.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	store, err := uc.configUc.mediaStore(ctx)
	if err != nil {
		return nil, err
	}
	if store == nil {
		return nil, ErrAppMediaStorage
	}
	uploadURL, key, err := presignMedia(ctx, store, AppMediaDir, appMediaExt(req.FileName), contentType, req.Size, appMediaPresignTTL)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(appMediaTicket{Server: req.Id, Kind: req.Kind, Key: key, Size: req.Size, Exp: time.Now().Add(appMediaPresignTTL).Unix()})
	if err != nil {
		return nil, ErrSystem(err)
	}
	token, err := secretbox.New(auth.AuthSecretKey).Encrypt(string(raw))
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.PresignGameServerAppMediaResponse{UploadUrl: uploadURL, Token: token}, nil
}

// CompleteAppMedia 校验上传凭证（这台服务器、未过期）与文件（已上传、大小一致）后换上新文件。
func (uc *GameServerUsecase) CompleteAppMedia(ctx context.Context, id, token string) (*gen.GameServer, error) {
	plain, err := secretbox.New(auth.AuthSecretKey).Decrypt(strings.TrimSpace(token))
	if err != nil {
		return nil, ErrAppMediaTicket
	}
	var ticket appMediaTicket
	if err := json.Unmarshal([]byte(plain), &ticket); err != nil || ticket.Server != id || ticket.Key == "" || !validAppMediaKind(ticket.Kind) {
		return nil, ErrAppMediaTicket
	}
	// 直传地址过期后对象已无法再写入；多留一会儿给慢速上传收尾。
	if time.Now().Unix() > ticket.Exp+int64(appMediaPresignTTL/time.Second) {
		return nil, ErrAppMediaTicket
	}
	store, err := uc.configUc.mediaStore(ctx)
	if err != nil {
		return nil, err
	}
	if store == nil {
		return nil, ErrAppMediaStorage
	}
	if !uploaded(ctx, store, ticket.Key, ticket.Size) {
		return nil, ErrAppMediaMissing
	}
	s, err := uc.setAppMedia(ctx, id, ticket.Kind, store.PublicURL(ticket.Key), ticket.Key)
	if err != nil {
		uc.configUc.deleteMedia(ctx, ticket.Key)
		return nil, err
	}
	return s, nil
}

// DeleteAppMedia 清除图标或背景，并删掉储存里的文件。
func (uc *GameServerUsecase) DeleteAppMedia(ctx context.Context, id, kind string) (*gen.GameServer, error) {
	if !validAppMediaKind(kind) {
		return nil, ErrAppMediaKind
	}
	return uc.setAppMedia(ctx, id, kind, "", "")
}

// setAppMedia 换上（link 为空时清除）一台服务器的图标或背景，成功后删掉被替换的旧文件。
func (uc *GameServerUsecase) setAppMedia(ctx context.Context, id, kind, link, key string) (*gen.GameServer, error) {
	s, err := uc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	var old string
	if kind == AppMediaIcon {
		old = s.AppIconKey
		s.AppIcon, s.AppIconKey = link, key
	} else {
		old = s.AppBackgroundKey
		s.AppBackground, s.AppBackgroundKey = link, key
	}
	updated, err := uc.repo.Update(ctx, s)
	if err != nil {
		return nil, ErrSystem(err)
	}
	uc.forget(id)
	if old != "" && old != key {
		uc.configUc.deleteMedia(ctx, old)
	}
	return updated, nil
}
