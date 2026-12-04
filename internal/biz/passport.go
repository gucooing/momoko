package biz

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	"google.golang.org/protobuf/encoding/protojson"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/pkg/cache"
	"momoko/pkg/common"
	"momoko/pkg/mgp"
	"momoko/pkg/response"
)

// 通行证的固定规则。
const (
	// PassportDeletionGrace 申请注销后可以撤销的时长。
	PassportDeletionGrace = 7 * 24 * time.Hour
	// PassportAccessTTL 访问令牌有效期。
	PassportAccessTTL = time.Hour
	// passportShortSession 不保持登录时的会话有效期。
	passportShortSession = 24 * time.Hour
	// passportMfaTTL 两步验证的登录挑战有效期。
	passportMfaTTL = 5 * time.Minute
	// passportLockThreshold / passportLockWindow 登录失败锁定：窗口内失败这么多次后锁定到窗口结束。
	passportLockThreshold = 5
	passportLockWindow    = 15 * time.Minute
	// passportRecoveryCodes 恢复码个数。
	passportRecoveryCodes = 10
)

// 注册方式。
const (
	PassportRegisterOpen       = "open"
	PassportRegisterInviteOnly = "invite_only"
	PassportRegisterClosed     = "closed"
)

// 登录方式（passport_sessions.login_method、passport_login_logs.method）。
const (
	PassportLoginPassword  = "password"
	PassportLoginEmailCode = "email_code"
	PassportLoginRegister  = "register"
	// PassportLoginClient 客户端（启动器、APK）经浏览器授权取得的会话
	PassportLoginClient = "client"
)

// 消息种类（前端本地化）。
const (
	PassportMsgLoginNewDevice    = "login_new_device"
	PassportMsgPasswordChanged   = "password_changed"
	PassportMsgPasswordReset     = "password_reset"
	PassportMsgEmailChanged      = "email_changed"
	PassportMsgTotpEnabled       = "totp_enabled"
	PassportMsgTotpDisabled      = "totp_disabled"
	PassportMsgRequestApproved   = "request_approved"
	PassportMsgRequestRejected   = "request_rejected"
	PassportMsgDeletionScheduled = "deletion_scheduled"
	PassportMsgDeletionCancelled = "deletion_cancelled"
	PassportMsgAccountEnabled    = "account_enabled"
)

// passportErr 通行证接口的错误：message 是错误代码，前端本地化（后端不返回给玩家看的成句文案）。
func passportErr(code string) error { return response.BadRequest(code) }

// passportUnauthorized 通行证凭证失效（401）。
func passportUnauthorized(code string) error { return response.Unauthorized(code) }

var (
	ErrPassportUnauthorized        = passportUnauthorized("PASSPORT_UNAUTHORIZED")
	ErrPassportInvalidArgument     = passportErr("PASSPORT_INVALID_ARGUMENT")
	ErrPassportRegisterClosed      = passportErr("PASSPORT_REGISTER_CLOSED")
	ErrPassportInviteRequired      = passportErr("PASSPORT_INVITE_REQUIRED")
	ErrPassportInviteInvalid       = passportErr("PASSPORT_INVITE_INVALID")
	ErrPassportUsernameInvalid     = passportErr("PASSPORT_USERNAME_INVALID")
	ErrPassportUsernameTaken       = passportErr("PASSPORT_USERNAME_TAKEN")
	ErrPassportEmailRequired       = passportErr("PASSPORT_EMAIL_REQUIRED")
	ErrPassportEmailInvalid        = passportErr("PASSPORT_EMAIL_INVALID")
	ErrPassportEmailTaken          = passportErr("PASSPORT_EMAIL_TAKEN")
	ErrPassportEmailUnavailable    = passportErr("PASSPORT_EMAIL_UNAVAILABLE")
	ErrPassportEmailLoginOff       = passportErr("PASSPORT_EMAIL_LOGIN_DISABLED")
	ErrPassportPasswordEmpty       = passportErr("PASSPORT_PASSWORD_EMPTY")
	ErrPassportPasswordInvalid     = passportErr("PASSPORT_PASSWORD_INVALID")
	ErrPassportCodeInvalid         = passportErr("PASSPORT_CODE_INVALID")
	ErrPassportCodeTooFrequent     = passportErr("PASSPORT_CODE_TOO_FREQUENT")
	ErrPassportCredentials         = passportErr("PASSPORT_CREDENTIALS_INVALID")
	ErrPassportLocked              = passportErr("PASSPORT_LOCKED")
	ErrPassportDisabled            = passportErr("PASSPORT_ACCOUNT_DISABLED")
	ErrPassportMfaInvalid          = passportErr("PASSPORT_MFA_INVALID")
	ErrPassportMfaExpired          = passportErr("PASSPORT_MFA_EXPIRED")
	ErrPassportTotpNotSetup        = passportErr("PASSPORT_TOTP_NOT_SETUP")
	ErrPassportTotpEnabled         = passportErr("PASSPORT_TOTP_ALREADY_ENABLED")
	ErrPassportTotpDisabled        = passportErr("PASSPORT_TOTP_NOT_ENABLED")
	ErrPassportTotpRequired        = passportErr("PASSPORT_TOTP_REQUIRED")
	ErrPassportUserNotFound        = passportErr("PASSPORT_USER_NOT_FOUND")
	ErrPassportSessionNotFound     = passportErr("PASSPORT_SESSION_NOT_FOUND")
	ErrPassportAppNotFound         = passportErr("PASSPORT_APP_NOT_FOUND")
	ErrPassportAppNoAccess         = passportErr("PASSPORT_APP_NO_ACCESS")
	ErrPassportGameNotFound        = passportErr("PASSPORT_GAME_NOT_FOUND")
	ErrPassportGameNoAccess        = passportErr("PASSPORT_GAME_NO_ACCESS")
	ErrPassportGameAccountRequired = passportErr("PASSPORT_GAME_ACCOUNT_REQUIRED")
	ErrPassportSelfServiceClosed   = passportErr("PASSPORT_SELF_SERVICE_CLOSED")
	ErrPassportSelfServiceLimit    = passportErr("PASSPORT_SELF_SERVICE_LIMIT")
	ErrPassportSelfServicePending  = passportErr("PASSPORT_SELF_SERVICE_PENDING")
	ErrPassportGameUnavailable     = passportErr("PASSPORT_GAME_UNAVAILABLE")
	ErrPassportAvatarAsset         = passportErr("PASSPORT_AVATAR_ASSET_INVALID")
	ErrPassportNameTooLong         = passportErr("PASSPORT_NAME_TOO_LONG")
	ErrPassportBioTooLong          = passportErr("PASSPORT_BIO_TOO_LONG")
	ErrPassportTimezoneInvalid     = passportErr("PASSPORT_TIMEZONE_INVALID")
	ErrPassportInviteNotFound      = passportErr("PASSPORT_INVITE_NOT_FOUND")
	ErrPassportInviteNotForYou     = passportErr("PASSPORT_INVITE_NOT_FOR_YOU")
	ErrPassportInviteCodeTaken     = passportErr("PASSPORT_INVITE_CODE_TAKEN")
	ErrPassportInviteEmailFailed   = passportErr("PASSPORT_INVITE_EMAIL_FAILED")
	ErrPassportSettingsInvalid     = passportErr("PASSPORT_SETTINGS_INVALID")
	ErrPassportTooManyRequests     = passportErr("PASSPORT_TOO_MANY_REQUESTS")
	ErrPassportPublicURLUnset      = passportErr("PASSPORT_PUBLIC_URL_UNSET")
	// 管理员把人加进 / 移出一台服务器：服务器是公开的（所有人都能玩）、已经加入了、没有加入
	ErrPassportServerPublic    = passportErr("PASSPORT_SERVER_PUBLIC")
	ErrPassportServerJoined    = passportErr("PASSPORT_SERVER_JOINED")
	ErrPassportServerNotJoined = passportErr("PASSPORT_SERVER_NOT_JOINED")
	ErrPassportAuthNotFound        = passportErr("PASSPORT_AUTH_NOT_FOUND")
	ErrPassportAuthPending         = passportErr("PASSPORT_AUTH_PENDING")
	ErrPassportAuthSlowDown        = passportErr("PASSPORT_AUTH_SLOW_DOWN")
	ErrPassportAuthDenied          = passportErr("PASSPORT_AUTH_DENIED")
	ErrPassportAuthExpired         = passportErr("PASSPORT_AUTH_EXPIRED")
)

// PassportUserFilter 后台通行证列表的筛选。
type PassportUserFilter struct {
	// Status all / active / disabled / deleting
	Status string
	Q      string
	Offset int
	Limit  int
}

// PassportInviteFilter 后台邀请列表的筛选。
type PassportInviteFilter struct {
	ServerID string
	// Kind open / personal（空为全部）
	Kind string
	// State active / used_up / expired / revoked（空为全部；按 Now 判断）
	State string
	// Q 邀请码、邮箱、备注
	Q      string
	Now    time.Time
	Offset int
	Limit  int
}

// PassportExecFilter 玩家自己的 GM 记录（玩家自助）。
type PassportExecFilter struct {
	UserID   string
	ServerID string
	// Reviewable 只要需要审批的（待审批，或已被批准 / 驳回的）
	Reviewable bool
	Offset     int
	Limit      int
}

// PassportRepo 用户通行证的持久化：passport_users / sessions / login_logs / messages / invites / grants / plays，
// 以及通行证用户在 gm_execution、gift_code_redeem 里的记录。
type PassportRepo interface {
	// ---- 用户 ----
	CreateUser(ctx context.Context, u *gen.PassportUser) (*gen.PassportUser, error)
	GetUser(ctx context.Context, id string) (*gen.PassportUser, error)
	FindUserByUsername(ctx context.Context, username string) (*gen.PassportUser, error)
	FindUserByEmail(ctx context.Context, email string) (*gen.PassportUser, error)
	// SaveUser 写回全部可修改字段。
	SaveUser(ctx context.Context, u *gen.PassportUser) (*gen.PassportUser, error)
	ListUsers(ctx context.Context, f PassportUserFilter) ([]*gen.PassportUser, int, error)
	// UserCounts 各状态 chip 的数量（忽略 f.Status）。
	UserCounts(ctx context.Context, f PassportUserFilter) (map[string]int32, error)
	// DeleteUserCascade 删除用户与其会话、消息、登录记录、访问关系、游玩记录（游戏里的数据不动）。
	DeleteUserCascade(ctx context.Context, id string) error
	DueDeletions(ctx context.Context, now time.Time) ([]*gen.PassportUser, error)

	// ---- 会话 ----
	// CreateSession 同一用户同一设备只保留一行（旧的被替换）。
	CreateSession(ctx context.Context, s *gen.PassportSession) (*gen.PassportSession, error)
	GetSession(ctx context.Context, id string) (*gen.PassportSession, error)
	RotateSession(ctx context.Context, id, accessNoise, refreshNoise string, expiresAt time.Time) (*gen.PassportSession, error)
	ListSessions(ctx context.Context, userID string) ([]*gen.PassportSession, error)
	CountSessions(ctx context.Context, userID string) (int, error)
	// SessionCounts 这些用户登录中的设备数（没有的不在 map 里）。
	SessionCounts(ctx context.Context, userIDs []string) (map[string]int, error)
	DeleteSession(ctx context.Context, userID, sessionID string) error
	// DeleteSessions 删除用户的全部会话（except 非空时保留这一个）。
	DeleteSessions(ctx context.Context, userID, except string) error
	// TouchSession 记录最近活跃（实现方节流）。
	TouchSession(ctx context.Context, sessionID, ip string)

	// ---- 登录记录 ----
	AddLoginLog(ctx context.Context, l *gen.PassportLoginLog) error
	// ListLoginLogs 最近成功的登录。
	ListLoginLogs(ctx context.Context, userID string, limit int) ([]*gen.PassportLoginLog, error)
	// LoginLogPage 全部登录记录（含失败），从新到旧分页。
	LoginLogPage(ctx context.Context, userID string, offset, limit int) ([]*gen.PassportLoginLog, int, error)
	// LoginHistory 此前是否成功登录过，以及是否在这台设备上成功登录过。
	LoginHistory(ctx context.Context, userID, deviceID string) (any, same bool, err error)

	// ---- 消息 ----
	AddMessages(ctx context.Context, msgs []*gen.PassportMessage) error
	ListMessages(ctx context.Context, userID string, unreadOnly bool, offset, limit int) ([]*gen.PassportMessage, int, error)
	CountUnread(ctx context.Context, userID string) (int, error)
	ReadMessages(ctx context.Context, userID string, ids []string, all bool) error

	// ---- 邀请 ----
	CreateInvites(ctx context.Context, list []*gen.PassportInvite) ([]*gen.PassportInvite, error)
	GetInvite(ctx context.Context, id string) (*gen.PassportInvite, error)
	// GetInviteByCode 不区分大小写。
	GetInviteByCode(ctx context.Context, code string) (*gen.PassportInvite, error)
	ListInvites(ctx context.Context, f PassportInviteFilter) ([]*gen.PassportInvite, int, error)
	RevokeInvite(ctx context.Context, id string) (*gen.PassportInvite, error)
	MarkInviteEmailed(ctx context.Context, id string, at time.Time) error
	// ConsumeInvite 原子地占用一次邀请（已作废、过期或用完时返回 false）。
	ConsumeInvite(ctx context.Context, id string, now time.Time) (bool, error)
	// AcceptInvite 在一个事务里占用一次邀请并写入使用权限；邀请不可用时返回 false。
	// 已经有使用权限时返回唯一约束错误（gen.IsConstraintError），调用方先判断过这种情况。
	AcceptInvite(ctx context.Context, inv *gen.PassportInvite, g *gen.PassportGrant, now time.Time) (bool, error)

	// ---- 使用权限（接受邀请得到） ----
	// GrantOf 用户在服务器上的使用权限；没有时为 gen.NotFoundError。
	GrantOf(ctx context.Context, userID, serverID string) (*gen.PassportGrant, error)
	GrantsOfUser(ctx context.Context, userID string) ([]*gen.PassportGrant, error)
	GrantsOfInvite(ctx context.Context, inviteID string) ([]*gen.PassportGrant, error)
	// AddGrant 写入一条使用权限（注册时带了邀请码、管理员添加）。
	AddGrant(ctx context.Context, g *gen.PassportGrant) error
	// ServerGrants 加入了服务器的人（新的在前，分页）；userIDs 不为 nil 时只看这些人。
	ServerGrants(ctx context.Context, serverID string, userIDs []string, offset, limit int) ([]*gen.PassportGrant, int, error)
	// SearchUserIDs 用户名、昵称或邮箱匹配 q 的用户 id（最多 limit 个）。
	SearchUserIDs(ctx context.Context, q string, limit int) ([]string, error)
	// RemoveGrant 删掉用户在服务器上的使用权限；没有时返回 false。
	RemoveGrant(ctx context.Context, userID, serverID string) (bool, error)
	// GrantedUsers 在服务器上有使用权限的用户 id。
	GrantedUsers(ctx context.Context, serverID string) (map[string]struct{}, error)

	// ---- 游玩记录 ----
	// PlayOf 用户在服务器上的游玩记录；没有时为 gen.NotFoundError。
	PlayOf(ctx context.Context, userID, serverID string) (*gen.PassportPlay, error)
	// PlaysOfUser 按 seen_at 倒序。
	PlaysOfUser(ctx context.Context, userID string) ([]*gen.PassportPlay, error)
	// PlaysOnServer 服务器上全部游玩记录（换成仅邀请时踢人用）。
	PlaysOnServer(ctx context.Context, serverID string) ([]*gen.PassportPlay, error)
	// RecordLaunch 记一次启动：没有记录时新建（第一次启动时间），更新最近启动时间与 seen_at。
	RecordLaunch(ctx context.Context, userID, serverID, game string, at time.Time) error
	// SaveAccountSnapshot 写入从游戏读到的账号摘要（没有记录时新建）。
	SaveAccountSnapshot(ctx context.Context, userID, serverID, game string, p *mgp.Player, at time.Time) error
	// TouchPlay 记录在通行证里使用了这台服务器（进入游戏空间）。
	TouchPlay(ctx context.Context, userID, serverID string, at time.Time) error
	// SelfServiceCounts 每台服务器开放给玩家的自助指令数。
	SelfServiceCounts(ctx context.Context) (map[string]int, error)

	// ---- 玩家自己的 GM 记录与兑换 ----
	ListPlayerExecutions(ctx context.Context, f PassportExecFilter) ([]*gen.GmExecution, int, error)
	// ReviewedSince 被审批（批准或驳回）时间晚于 since 的玩家申请。
	ReviewedSince(ctx context.Context, userID string, since time.Time) ([]*gen.GmExecution, error)
	ListRedeems(ctx context.Context, userID, serverID string, offset, limit int) ([]*gen.GiftCodeRedeem, int, error)
}

// PassportUsecase 用户通行证（玩家端）：独立于 Momoko 管理后台用户的玩家账号体系（自己的账号、会话与令牌），
// 游戏的使用权限与邀请、游戏空间、玩家自助操作与兑换码，以及游戏客户端的启动（按客户端应用 ID 查询启动目标、签发启动票据）。
// 通行证与游戏之间只有使用权限；游戏账号由游戏按通行证用户 id 管（见 design/game/PASSPORT.md）。只服务注册在独立 passport server 上的玩家接口；
// 后台管理（PassportAdminService）由 PassportAdminUsecase 负责，两边互不调用。
// 自助操作与兑换码写进管理端也读写的表（GM 记录、玩家自助规则、兑换码），经 records / codes 访问。
type PassportUsecase struct {
	servers    *GameServerUsecase
	records    GmRepo
	codes      GiftCodeRepo
	clientLogs GameClientLogRepo
	repo       PassportRepo
	config     ConfigRepo
	configUc   *ConfigUsecase
	system     *SystemUsecase
	log        *log.Helper

	// 邮箱验证码：用途+邮箱 → 验证码；最近一次发送时间（重发节流）。
	emailCodes    *cache.Cache[string, expiring[string]]
	emailCodeSent *cache.Cache[string, time.Time]
	// 登录失败计数（账号）。
	loginFails *cache.Cache[string, failCount]
	// 邀请页按邀请码查询的限流（按 IP）。
	inviteRate *slidingLimit
	// 两步验证：登录挑战、设置中的密钥、已用过的时间步（拒绝重放）。
	mfaChallenges *cache.Cache[string, expiring[mfaChallenge]]
	totpPending   *cache.Cache[string, expiring[string]]
	totpUsed      *cache.Cache[string, int64]
	// 客户端日志上传：每个游戏账号（服务器+pid）每小时的上传次数。
	clientLogRate *slidingLimit
	// 客户端浏览器授权：待授权的请求（键为 device_code 的 SHA-256）、user_code → 请求、发起的限流（按 IP）、
	// 授权页输错 user_code 的次数（按用户）；状态变化都在 clientAuthMu 下进行。
	clientAuths      *cache.Cache[string, *clientAuth]
	clientAuthCodes  *cache.Cache[string, string]
	clientAuthRate   *slidingLimit
	clientAuthMisses *cache.Cache[string, failCount]
	clientAuthMu     sync.Mutex

	// selfServiceLocks 串行化同一玩家同一自助操作，避免并发绕过次数限制。
	selfServiceLocks sync.Map
	// redeemLocks 串行化同一玩家、同一批次的兑换。
	redeemLocks sync.Map
}

// expiring 带过期时间的缓存值（pkg/cache 只做滑动清理，这里自己判断过期）。
type expiring[T any] struct {
	V   T
	Exp time.Time
}

func (e expiring[T]) alive() bool { return time.Now().Before(e.Exp) }

type failCount struct {
	N     int
	First time.Time
}

// slidingLimit 按键限流：滑动窗口内最多 limit 次，被拒的不计数。
type slidingLimit struct {
	mu     sync.Mutex
	hits   *cache.Cache[string, []time.Time]
	limit  int
	window time.Duration
}

func newSlidingLimit(limit int, window time.Duration) *slidingLimit {
	return &slidingLimit{hits: cache.New[string, []time.Time](window), limit: limit, window: window}
}

// allow 记一次；窗口内已满时拒绝。
func (l *slidingLimit) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	recent, _ := l.hits.Get(key)
	kept := make([]time.Time, 0, len(recent)+1)
	for _, at := range recent {
		if now.Sub(at) < l.window {
			kept = append(kept, at)
		}
	}
	if len(kept) >= l.limit {
		l.hits.Set(key, kept)
		return false
	}
	l.hits.Set(key, append(kept, now))
	return true
}

func NewPassportUsecase(servers *GameServerUsecase, records GmRepo, codes GiftCodeRepo, clientLogs GameClientLogRepo, repo PassportRepo, config ConfigRepo, configUc *ConfigUsecase, system *SystemUsecase, logger log.Logger) *PassportUsecase {
	uc := &PassportUsecase{
		servers:       servers,
		records:       records,
		codes:         codes,
		clientLogs:    clientLogs,
		repo:          repo,
		config:        config,
		configUc:      configUc,
		system:        system,
		log:           log.NewHelper(log.With(logger, "module", "biz/passport")),
		emailCodes:    cache.New[string, expiring[string]](EmailCodeTTL),
		emailCodeSent: cache.New[string, time.Time](EmailCodeResendInterval),
		loginFails:    cache.New[string, failCount](passportLockWindow),
		inviteRate:    newSlidingLimit(inviteRateLimit, inviteRateWindow),
		mfaChallenges: cache.New[string, expiring[mfaChallenge]](passportMfaTTL),
		totpPending:   cache.New[string, expiring[string]](15 * time.Minute),
		totpUsed:      cache.New[string, int64](5 * time.Minute),
		clientLogRate: newSlidingLimit(clientLogRateLimit, clientLogRateWindow),

		clientAuths:      cache.New[string, *clientAuth](clientAuthTTL),
		clientAuthCodes:  cache.New[string, string](clientAuthTTL),
		clientAuthRate:   newSlidingLimit(clientAuthRateLimit, clientAuthRateWindow),
		clientAuthMisses: cache.New[string, failCount](passportLockWindow),
	}
	go uc.deletionLoop()
	return uc
}

// Servers 游戏服务器用例。
func (uc *PassportUsecase) Servers() *GameServerUsecase { return uc.servers }

// ---------------- 设置 ----------------

func defaultPassportSettings() *v1.PassportSettings {
	return &v1.PassportSettings{
		RegisterMode:              PassportRegisterOpen,
		RegisterEmailVerification: false,
		EmailLoginEnabled:         true,
		SessionDays:               30,
	}
}

// Settings 读取通行证设置（没保存过时为默认值）。
func (uc *PassportUsecase) Settings(ctx context.Context) *v1.PassportSettings {
	return passportSettings(ctx, uc.config, uc.log)
}

// passportSettings 读取通行证设置（没保存过时为默认值；玩家端按它运行，后台编辑它）。
func passportSettings(ctx context.Context, config ConfigRepo, logger *log.Helper) *v1.PassportSettings {
	out := defaultPassportSettings()
	raw, err := config.Get(ctx, common.ConfigPassportSettings)
	if err != nil || strings.TrimSpace(raw) == "" {
		return out
	}
	saved := &v1.PassportSettings{}
	if err := protojson.Unmarshal([]byte(raw), saved); err != nil {
		logger.Warnf("parse passport settings: %v", err)
		return out
	}
	normalizePassportSettings(saved)
	return saved
}

func normalizePassportSettings(s *v1.PassportSettings) {
	switch s.RegisterMode {
	case PassportRegisterOpen, PassportRegisterInviteOnly, PassportRegisterClosed:
	default:
		s.RegisterMode = PassportRegisterOpen
	}
	if s.SessionDays <= 0 {
		s.SessionDays = 30
	}
	if s.SessionDays > 365 {
		s.SessionDays = 365
	}
	s.SiteName = strings.TrimSpace(s.SiteName)
}

// EmailEnabled 是否配置并开启了邮件。
func (uc *PassportUsecase) EmailEnabled(ctx context.Context) bool {
	return passportEmailEnabled(ctx, uc.config)
}

func passportEmailEnabled(ctx context.Context, config ConfigRepo) bool {
	cfg, err := config.EmailConfig(ctx)
	return err == nil && cfg.Enabled
}

// SiteName 通行证显示名称：通行证设置里的名称，空时用 Momoko 站点名称。
func (uc *PassportUsecase) SiteName(ctx context.Context, s *v1.PassportSettings) string {
	return passportSiteName(ctx, uc.config, s)
}

// PublicConfig 公开配置（登录页、注册页用）。
func (uc *PassportUsecase) PublicConfig(ctx context.Context) *v1.GetPassportConfigResponse {
	s := uc.Settings(ctx)
	email := uc.EmailEnabled(ctx)
	return &v1.GetPassportConfigResponse{
		SiteName:                  uc.SiteName(ctx, s),
		RegisterMode:              s.RegisterMode,
		EmailLoginEnabled:         email && s.EmailLoginEnabled,
		RegisterEmailVerification: email && s.RegisterEmailVerification,
		EmailEnabled:              email,
		DeletionGraceDays:         int32(PassportDeletionGrace / (24 * time.Hour)),
		GameAssetUrl:              gameAssetURL(ctx, uc.config),
		SiteTheme:                 uc.siteTheme(ctx),
	}
}

// siteTheme 全站默认外观主题；没设置过或读不到时为 nil（通行证用默认配色）。
func (uc *PassportUsecase) siteTheme(ctx context.Context) *v1.SiteTheme {
	t, err := uc.config.SiteTheme(ctx)
	if err != nil {
		return nil
	}
	return t
}

// ---------------- 小工具 ----------------

// maskEmail 只显示邮箱的一部分（后台列表）：a***@example.com。
func maskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at <= 0 {
		if email == "" {
			return ""
		}
		return "***"
	}
	name := []rune(email[:at])
	return string(name[0]) + "***" + email[at:]
}

// displayName 通行证的显示名称（昵称为空时用用户名）。
func displayName(u *gen.PassportUser) string {
	if u.Name != "" {
		return u.Name
	}
	return u.Username
}

// deletionLoop 定时删除注销期满的通行证。
func (uc *PassportUsecase) deletionLoop() {
	time.Sleep(20 * time.Second)
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()
	for {
		uc.purgeDeleted()
		<-ticker.C
	}
}

func (uc *PassportUsecase) purgeDeleted() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	users, err := uc.repo.DueDeletions(ctx, time.Now())
	if err != nil {
		uc.log.Warnf("list due passport deletions: %v", err)
		return
	}
	for _, u := range users {
		if err := uc.repo.DeleteUserCascade(ctx, u.ID); err != nil {
			uc.log.Errorf("delete passport user %s: %v", u.ID, err)
			continue
		}
		uc.configUc.deleteMedia(ctx, u.AvatarKey)
		uc.log.Infof("passport user %s deleted after the grace period", u.ID)
	}
}
