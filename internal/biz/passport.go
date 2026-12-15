package biz

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/gameserver"
	entbatch "momoko/internal/data/ent/gen/giftcodebatch"
	entredeem "momoko/internal/data/ent/gen/giftcoderedeem"
	"momoko/internal/data/ent/gen/gmexecution"
	entgmexecution "momoko/internal/data/ent/gen/gmexecution"
	"momoko/internal/data/ent/gen/passportinvite"
	"momoko/internal/data/ent/gen/passportplay"
	"momoko/internal/data/ent/gen/passportuser"
	entschema "momoko/internal/data/ent/schema"
	auth2 "momoko/pkg/auth"
	"momoko/pkg/cache"
	"momoko/pkg/common"
	"momoko/pkg/emailcode"
	"momoko/pkg/mgp"
	"momoko/pkg/mgp/gakumas"
	"momoko/pkg/mgp/games"
	"momoko/pkg/passporttoken"
	"momoko/pkg/response"
	"momoko/pkg/totp"
	"momoko/pkg/utils"
	"net/mail"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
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
	ErrPassportServerNotFound      = passportErr("PASSPORT_SERVER_NOT_FOUND")
	ErrPassportLaunchNoAccess      = passportErr("PASSPORT_LAUNCH_NO_ACCESS")
	ErrPassportLaunchBanned        = passportErr("PASSPORT_LAUNCH_BANNED")
	ErrPassportGameNotFound        = passportErr("PASSPORT_GAME_NOT_FOUND")
	ErrPassportGameNoAccess        = passportErr("PASSPORT_GAME_NO_ACCESS")
	ErrPassportGameBanned          = passportErr("PASSPORT_GAME_BANNED")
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
	// 管理员把人加进 / 移出一台服务器：服务器是公开的（所有人都能玩）、已经加入了、没有加入
	ErrPassportServerPublic    = passportErr("PASSPORT_SERVER_PUBLIC")
	ErrPassportServerJoined    = passportErr("PASSPORT_SERVER_JOINED")
	ErrPassportServerNotJoined = passportErr("PASSPORT_SERVER_NOT_JOINED")
	// 管理员封禁、解封：截止时间不晚于现在或原因太长、没有在封禁
	ErrPassportBanInvalid   = passportErr("PASSPORT_BAN_INVALID")
	ErrPassportNotBanned    = passportErr("PASSPORT_NOT_BANNED")
	ErrPassportAuthNotFound = passportErr("PASSPORT_AUTH_NOT_FOUND")
	ErrPassportAuthPending  = passportErr("PASSPORT_AUTH_PENDING")
	ErrPassportAuthSlowDown = passportErr("PASSPORT_AUTH_SLOW_DOWN")
	ErrPassportAuthDenied   = passportErr("PASSPORT_AUTH_DENIED")
	ErrPassportAuthExpired  = passportErr("PASSPORT_AUTH_EXPIRED")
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

// PassportServerUserFilter 后台一台服务器的用户（他在这台服务器上的记录）：UserIDs 不为 nil 时只看这些人；
// State 为空是全部，ok 能玩 / banned 封禁中 / no_access 没加入（InviteOnly 为服务器是仅邀请的）；Now 判断封禁是否生效。
type PassportServerUserFilter struct {
	ServerID   string
	InviteOnly bool
	UserIDs    []string
	State      string
	Now        time.Time
	Offset     int
	Limit      int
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

// Change 补丁里的一个字段：Set 为 false 表示不动它。
type Change[T any] struct {
	Set   bool
	Value T
}

// ChangeTo 把字段改成 v。
func ChangeTo[T any](v T) Change[T] { return Change[T]{Set: true, Value: v} }

// PassportUserPatch 一次更新要写的通行证用户字段，没给出的不动：并发的请求各写各的字段，
// 不会把别处刚改过的状态、密码、两步验证写回旧值。时间字段给 nil 表示清空，恢复码给空表示清空。
type PassportUserPatch struct {
	Name        Change[string]
	Bio         Change[string]
	Language    Change[string]
	Timezone    Change[string]
	Avatar      Change[string]
	AvatarKey   Change[string]
	AvatarAsset Change[string]

	Email          Change[string]
	EmailVerified  Change[bool]
	EmailCodeLogin Change[bool]

	Password          Change[string]
	PasswordUpdatedAt Change[*time.Time]

	TotpSecret    Change[string]
	TotpEnabledAt Change[*time.Time]
	RecoveryCodes Change[[]string]

	Status         Change[passportuser.Status]
	DisabledAt     Change[*time.Time]
	DisabledByName Change[string]

	DeletionScheduledAt Change[*time.Time]
	ReviewsSyncedAt     Change[*time.Time]

	LastLoginAt     Change[*time.Time]
	LastLoginIP     Change[string]
	LastLoginDevice Change[string]
}

// PassportRepo 用户通行证的持久化：passport_users / sessions / login_logs / messages / invites / grants / plays，
// 以及通行证用户在 gm_execution、gift_code_redeem 里的记录。
type PassportRepo interface {
	// ---- 用户 ----
	CreateUser(ctx context.Context, u *gen.PassportUser) (*gen.PassportUser, error)
	GetUser(ctx context.Context, id string) (*gen.PassportUser, error)
	// UsersByID 这些 id 的用户（已删除的不在其中）。
	UsersByID(ctx context.Context, ids []string) ([]*gen.PassportUser, error)
	FindUserByUsername(ctx context.Context, username string) (*gen.PassportUser, error)
	FindUserByEmail(ctx context.Context, email string) (*gen.PassportUser, error)
	// UpdateUser 只写补丁里给出的字段，返回更新后的用户。
	UpdateUser(ctx context.Context, id string, p PassportUserPatch) (*gen.PassportUser, error)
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
	// GrantsOn 这些用户在服务器上的使用权限。
	GrantsOn(ctx context.Context, serverID string, userIDs []string) ([]*gen.PassportGrant, error)
	// SearchUserIDs 用户名、昵称或邮箱匹配 q 的用户 id（最多 limit 个）。
	SearchUserIDs(ctx context.Context, q string, limit int) ([]string, error)
	// RemoveGrant 删掉用户在服务器上的使用权限；没有时返回 false。
	RemoveGrant(ctx context.Context, userID, serverID string) (bool, error)
	// GrantedUsers 在服务器上有使用权限的用户 id。
	GrantedUsers(ctx context.Context, serverID string) (map[string]struct{}, error)

	// ---- 用户在服务器上的记录（游玩与封禁） ----
	// PlayOf 用户在服务器上的记录；没有时为 gen.NotFoundError。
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
	// ServerPlays 服务器上的记录（按 f 筛选，最近使用的在前，分页）与总数。
	ServerPlays(ctx context.Context, f PassportServerUserFilter) ([]*gen.PassportPlay, int, error)
	// ServerPlayCounts 服务器上各状态的记录数（all / ok / banned / no_access；只受 f.UserIDs 影响）。
	ServerPlayCounts(ctx context.Context, f PassportServerUserFilter) (map[string]int32, error)
	// BanPlay 把用户在服务器上的记录设为封禁到 until（nil 为永久），没有记录时新建。
	BanPlay(ctx context.Context, userID, serverID, game string, until *time.Time, reason, operator string, at time.Time) error
	// UnbanPlay 把用户在服务器上的记录恢复为正常、清掉封禁；记录不是封禁状态时返回 false。
	UnbanPlay(ctx context.Context, userID, serverID string) (bool, error)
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
	clientLogs PassportClientLogRepo
	repo       PassportRepo
	config     ConfigRepo
	configUc   *ConfigUsecase
	system     *SystemUsecase
	log        *log.Helper

	// 邮箱验证码（键为 用途:邮箱）：同一键 60 秒内只发一次，输错 5 次作废。
	emailCodes *emailcode.Store
	// 登录失败计数（账号）。
	loginFails *cache.Cache[string, failCount]
	// 邀请页按邀请码查询的限流（按 IP）。
	inviteRate *slidingLimit
	// 两步验证：登录挑战、设置中的密钥、已用过的时间步（拒绝重放）。
	mfaChallenges *cache.Cache[string, expiring[mfaChallenge]]
	totpPending   *cache.Cache[string, expiring[string]]
	totpUsed      *cache.Cache[string, int64]
	// mfaFails 两步验证输错次数（按账号）：窗口内错满就锁到窗口结束，重新登录不清零。
	mfaFails *cache.Cache[string, failCount]
	// mfaLocks 串行化同一账号的两步验证校验：并发请求不能多试，同一个恢复码只能用一次。
	mfaLocks sync.Map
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

func NewPassportUsecase(servers *GameServerUsecase, records GmRepo, codes GiftCodeRepo, clientLogs PassportClientLogRepo, repo PassportRepo, config ConfigRepo, configUc *ConfigUsecase, system *SystemUsecase, logger log.Logger) *PassportUsecase {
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
		emailCodes:    emailcode.New(emailCodePolicy),
		loginFails:    cache.New[string, failCount](passportLockWindow),
		inviteRate:    newSlidingLimit(inviteRateLimit, inviteRateWindow),
		mfaChallenges: cache.New[string, expiring[mfaChallenge]](passportMfaTTL),
		totpPending:   cache.New[string, expiring[string]](15 * time.Minute),
		totpUsed:      cache.New[string, int64](5 * time.Minute),
		mfaFails:      cache.New[string, failCount](passportLockWindow),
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
		passportKickAll(ctx, uc.servers, uc.repo, uc.log, u.ID, "通行证")
		if err := uc.repo.DeleteUserCascade(ctx, u.ID); err != nil {
			uc.log.Errorf("delete passport user %s: %v", u.ID, err)
			continue
		}
		uc.configUc.deleteMedia(ctx, u.AvatarKey)
		uc.log.Infof("passport user %s deleted after the grace period", u.ID)
	}
}

// 通行证与游戏之间只有使用权限（见 design/game/PASSPORT.md）：
//   - 服务器的使用权限 passport_access：public 公开（所有通行证用户都能用）/ invite 仅邀请；
//   - 仅邀请的服务器，加入了的人能用（passport_grants：接受邀请或管理员添加；管理员可以把人移出）；
//   - 不让某人玩就封禁：记在他在这台服务器上的记录 passport_plays 里（status、截止时间、原因）。游戏服务端没有账号封禁；
//     封禁、移出、停用、删除通行证时经 MGP 踢下线（游戏作废他的登录凭据），之后申请启动票据时由这里拒绝。
// 游戏账号由游戏按通行证用户 id 管：玩家用启动票据登录时游戏找到或新建他的号；Momoko 要用时经 MGP 问游戏
// （GET /passport/users/{uid}），读到的账号摘要缓存在游玩记录 passport_plays 里。

// 服务器的使用权限（game_servers.passport_access）。
const (
	PassportAccessPublic = "public"
	PassportAccessInvite = "invite"
)

// 用户能不能用一台服务器。
const (
	passportAccessOK     = "ok"
	passportAccessNone   = "no_access"
	passportAccessBanned = "banned"
)

// passportBanned 用户在服务器上的记录处于封禁中（p 没有时为 nil）。
func passportBanned(p *gen.PassportPlay, now time.Time) bool {
	return p != nil && p.Status == passportplay.StatusBanned && (p.BanUntil == nil || p.BanUntil.After(now))
}

// passportAccessOf 用户能不能用服务器（g、p 为他在这台服务器上的使用权限与记录，没有为 nil）：封禁中为 banned，
// 仅邀请且没加入为 no_access，否则 ok。
func passportAccessOf(s *gen.GameServer, g *gen.PassportGrant, p *gen.PassportPlay, now time.Time) string {
	switch {
	case passportBanned(p, now):
		return passportAccessBanned
	case s.PassportAccess == gameserver.PassportAccessPublic || g != nil:
		return passportAccessOK
	}
	return passportAccessNone
}

// passportBanProto 给玩家看的封禁（不在封禁中为 nil）。
func passportBanProto(p *gen.PassportPlay, now time.Time) *v1.PassportBan {
	if !passportBanned(p, now) {
		return nil
	}
	return &v1.PassportBan{Until: tsOrNil(p.BanUntil), Reason: p.BanReason}
}

// passportAccessSource 怎么能用的：接受过邀请为 invite，否则 public（只在能用时有意义）。
func passportAccessSource(g *gen.PassportGrant) string {
	if g != nil {
		return PassportAccessInvite
	}
	return PassportAccessPublic
}

// passportServerUsable 通行证里能用的服务器：游戏有通行证驱动、接入了 MGP（否则游戏空间与启动都用不了，不对玩家列出）。
func passportServerUsable(s *gen.GameServer) bool {
	_, ok := games.Of(s.Game)
	return ok && MGPConfigured(s)
}

// gameNameOf 服务器所属游戏的名称（manifest 缓存里的；没有时为空）。
func gameNameOf(s *gen.GameServer) string {
	if m := cachedManifestOf(s); m != nil {
		return m.Game.Name
	}
	return ""
}

// grantOf 用户在服务器上的使用权限（没有为 nil）。
func grantOf(ctx context.Context, repo PassportRepo, userID, serverID string) (*gen.PassportGrant, error) {
	g, err := repo.GrantOf(ctx, userID, serverID)
	if gen.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return g, nil
}

// grantMap 用户的全部使用权限，按服务器。
func (uc *PassportUsecase) grantMap(ctx context.Context, userID string) (map[string]*gen.PassportGrant, error) {
	list, err := uc.repo.GrantsOfUser(ctx, userID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := make(map[string]*gen.PassportGrant, len(list))
	for _, g := range list {
		out[g.ServerID] = g
	}
	return out, nil
}

// playOf 用户在服务器上的记录（没有为 nil）。
func playOf(ctx context.Context, repo PassportRepo, userID, serverID string) (*gen.PassportPlay, error) {
	p, err := repo.PlayOf(ctx, userID, serverID)
	if gen.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return p, nil
}

// playMap 用户的全部游玩记录，按服务器。
func (uc *PassportUsecase) playMap(ctx context.Context, userID string) (map[string]*gen.PassportPlay, []*gen.PassportPlay, error) {
	list, err := uc.repo.PlaysOfUser(ctx, userID)
	if err != nil {
		return nil, nil, ErrSystem(err)
	}
	out := make(map[string]*gen.PassportPlay, len(list))
	for _, p := range list {
		out[p.ServerID] = p
	}
	return out, list, nil
}

// usableServer 通行证里的一台服务器：不存在或不能在通行证里用时为 ErrPassportGameNotFound。
func (uc *PassportUsecase) usableServer(ctx context.Context, serverID string) (*gen.GameServer, error) {
	s, err := uc.servers.Get(ctx, serverID)
	if errors.Is(err, ErrGameServerNotFound) {
		return nil, ErrPassportGameNotFound
	}
	if err != nil {
		return nil, err
	}
	if !passportServerUsable(s) {
		return nil, ErrPassportGameNotFound
	}
	return s, nil
}

// requireGame 用户能用的服务器与他的使用权限：不存在为 ErrPassportGameNotFound，封禁中为 ErrPassportGameBanned，
// 没加入为 ErrPassportGameNoAccess。
func (uc *PassportUsecase) requireGame(ctx context.Context, userID, serverID string) (*gen.GameServer, *gen.PassportGrant, error) {
	s, err := uc.usableServer(ctx, serverID)
	if err != nil {
		return nil, nil, err
	}
	g, err := grantOf(ctx, uc.repo, userID, s.ID)
	if err != nil {
		return nil, nil, err
	}
	p, err := playOf(ctx, uc.repo, userID, s.ID)
	if err != nil {
		return nil, nil, err
	}
	switch passportAccessOf(s, g, p, time.Now()) {
	case passportAccessBanned:
		return nil, nil, ErrPassportGameBanned
	case passportAccessNone:
		return nil, nil, ErrPassportGameNoAccess
	}
	return s, g, nil
}

// lookupAccount 向游戏查询通行证用户在服务器上的号（MGP GET /passport/users/{uid}），查到时刷新游玩记录里的摘要。
// 还没进过游戏时返回 (nil, nil)；连不上或游戏出错时返回错误（MGP 错误原样）。
func (uc *PassportUsecase) lookupAccount(ctx context.Context, userID string, s *gen.GameServer) (*mgp.Player, error) {
	return passportLookupAccount(ctx, uc.servers, uc.repo, userID, s)
}

// passportLookupAccount 见 lookupAccount（玩家端与后台共用）。
func passportLookupAccount(ctx context.Context, servers *GameServerUsecase, repo PassportRepo, userID string, s *gen.GameServer) (*mgp.Player, error) {
	driver, ok := games.Of(s.Game)
	if !ok {
		return nil, ErrGmGameUnsupported
	}
	client, err := servers.Client(s)
	if err != nil {
		return nil, err
	}
	p, err := driver.PlayerByPassport(ctx, client, userID)
	if mgp.CodeOf(err) == mgp.CodePlayerNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if p.PID == "" {
		return nil, nil
	}
	if err := repo.SaveAccountSnapshot(context.WithoutCancel(ctx), userID, s.ID, s.Game, p, time.Now()); err != nil {
		return nil, ErrSystem(err)
	}
	return p, nil
}

// playAccount 游玩记录里缓存的账号摘要（还没查到过为 nil）。
func playAccount(p *gen.PassportPlay) *v1.PassportGameAccount {
	if p == nil || p.PlayerID == "" {
		return nil
	}
	return &v1.PassportGameAccount{
		PlayerId:    p.PlayerID,
		DisplayId:   p.DisplayID,
		Account:     p.Account,
		Nickname:    p.Nickname,
		Level:       int32(p.Level),
		AvatarAsset: p.AvatarAsset,
	}
}

// gameAccountProto 从游戏读到的号。
func gameAccountProto(p *mgp.Player) *v1.PassportGameAccount {
	if p == nil {
		return nil
	}
	return &v1.PassportGameAccount{
		PlayerId:    p.PID,
		DisplayId:   p.DisplayID,
		Account:     p.Account,
		Nickname:    p.Name,
		Level:       int32(p.Level),
		AvatarAsset: p.Avatar,
	}
}

// gameProto 一台我能用的服务器（play 为游玩记录，没有为 nil）。
func (uc *PassportUsecase) gameProto(ctx context.Context, s *gen.GameServer, g *gen.PassportGrant, p *gen.PassportPlay, selfService map[string]int, now time.Time) *v1.PassportGame {
	out := &v1.PassportGame{
		Server:      uc.servers.Brief(ctx, s),
		Account:     playAccount(p),
		Access:      passportAccessSource(g),
		SelfService: int32(selfService[s.ID]),
		Ban:         passportBanProto(p, now),
	}
	if p != nil {
		out.FirstLaunchAt, out.LastLaunchAt = tsOrNil(p.FirstLaunchAt), tsOrNil(p.LastLaunchAt)
	}
	return out
}

// playerOf 用户在服务器上的号（自助操作、兑换码的目标）：要能用这台服务器；先用游玩记录里缓存的 pid，没有时问游戏；
// 还没进过游戏为 ErrPassportGameAccountRequired。返回 pid 与昵称。
func (uc *PassportUsecase) playerOf(ctx context.Context, userID, serverID string) (*gen.GameServer, string, string, error) {
	s, _, err := uc.requireGame(ctx, userID, serverID)
	if err != nil {
		return nil, "", "", err
	}
	if p, err := uc.repo.PlayOf(ctx, userID, s.ID); err == nil && p.PlayerID != "" {
		return s, p.PlayerID, p.Nickname, nil
	} else if err != nil && !gen.IsNotFound(err) {
		return nil, "", "", ErrSystem(err)
	}
	p, err := uc.lookupAccount(ctx, userID, s)
	if err != nil {
		if mgp.IsUnreachable(err) {
			return nil, "", "", ErrPassportGameUnavailable
		}
		return nil, "", "", passportGameError(err)
	}
	if p == nil {
		return nil, "", "", ErrPassportGameAccountRequired
	}
	return s, p.PID, p.Name, nil
}

// passportGameError 游戏出错时回给玩家的错误：已经是 Momoko 的错误原样返回，MGP 错误转成 GameMGPError。
func passportGameError(err error) error {
	if mgp.CodeOf(err) == "" {
		return err
	}
	return GameMGPError(err)
}

// MyAccount 当前用户在一台服务器上的号（各游戏游戏空间的接口用）：服务器必须运行 game 这款游戏、当前用户能用它、进过游戏。
// 返回服务器的 MGP 客户端、他的 pid 与他的通行证显示名（玩家自己改设置时作为执行者）。
type MyAccount struct {
	Client   *mgp.Client
	PID      string
	Operator string
}

func (uc *PassportUsecase) MyAccount(ctx context.Context, userID, serverID, game string) (*MyAccount, error) {
	s, pid, _, err := uc.playerOf(ctx, userID, serverID)
	if err != nil {
		return nil, err
	}
	if s.Game != game {
		return nil, ErrGmGameUnsupported
	}
	c, err := uc.servers.Client(s)
	if err != nil {
		return nil, err
	}
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &MyAccount{Client: c, PID: pid, Operator: displayName(u)}, nil
}

func (uc *PassportUsecase) selfServiceCounts(ctx context.Context) map[string]int {
	counts, err := uc.repo.SelfServiceCounts(ctx)
	if err != nil {
		return map[string]int{}
	}
	return counts
}

// ---------------- 我能用的游戏 ----------------

// Games 我能用的服务器与我被封禁的服务器（ban 不为空，打不开）：玩过的在前（按最近使用倒序），其余按名称；q 搜索名称、标签、游戏，
// game 只看这款游戏，played 只看玩过的。账号摘要用游玩记录里的缓存（进游戏空间或首页卡片时刷新）。
func (uc *PassportUsecase) Games(ctx context.Context, userID string, req *v1.ListPassportGamesRequest) (*v1.ListPassportGamesResponse, error) {
	if _, err := uc.user(ctx, userID); err != nil {
		return nil, err
	}
	all, err := uc.servers.List(ctx)
	if err != nil {
		return nil, err
	}
	grants, err := uc.grantMap(ctx, userID)
	if err != nil {
		return nil, err
	}
	plays, _, err := uc.playMap(ctx, userID)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(req.Q))
	now := time.Now()
	kinds := map[string]*v1.PassportGameKind{}
	var matched []*gen.GameServer
	for _, s := range all {
		if !passportServerUsable(s) || passportAccessOf(s, grants[s.ID], plays[s.ID], now) == passportAccessNone {
			continue
		}
		k := kinds[s.Game]
		if k == nil {
			k = &v1.PassportGameKind{Id: s.Game, Name: gameNameOf(s)}
			kinds[s.Game] = k
		}
		k.Servers++
		if req.Game != "" && s.Game != req.Game {
			continue
		}
		if req.Played && plays[s.ID] == nil {
			continue
		}
		if q != "" && !gameServerMatches(s, q) {
			continue
		}
		matched = append(matched, s)
	}
	sort.SliceStable(matched, func(i, j int) bool {
		pi, pj := plays[matched[i].ID], plays[matched[j].ID]
		if (pi != nil) != (pj != nil) {
			return pi != nil
		}
		if pi != nil && !pi.SeenAt.Equal(pj.SeenAt) {
			return pi.SeenAt.After(pj.SeenAt)
		}
		return matched[i].Name < matched[j].Name
	})
	page, size := pageOf(req.Page, req.PageSize, 20)
	out := &v1.ListPassportGamesResponse{Total: int32(len(matched)), Items: []*v1.PassportGame{}, Games: []*v1.PassportGameKind{}}
	ss := uc.selfServiceCounts(ctx)
	for i := (page - 1) * size; i < len(matched) && i < page*size; i++ {
		s := matched[i]
		out.Items = append(out.Items, uc.gameProto(ctx, s, grants[s.ID], plays[s.ID], ss, now))
	}
	for _, k := range kinds {
		out.Games = append(out.Games, k)
	}
	sort.SliceStable(out.Games, func(i, j int) bool { return out.Games[i].Id < out.Games[j].Id })
	return out, nil
}

// Game 游戏空间：要能用这台服务器；向游戏读我的号（读不到时用缓存并给出 player_error，还没进过游戏时 account 为空）。
// full 时记录 seen_at 并带上我玩过的其他服务器（切换用）；否则是首页卡片的摘要。
func (uc *PassportUsecase) Game(ctx context.Context, userID, serverID string, full bool) (*v1.PassportGameResponse, error) {
	s, g, err := uc.requireGame(ctx, userID, serverID)
	if err != nil {
		return nil, err
	}
	out := &v1.PassportGameResponse{Timezone: uc.servers.Location(s).String()}
	ss := uc.selfServiceCounts(ctx)
	p, err := uc.lookupAccount(ctx, userID, s)
	if err != nil {
		out.PlayerError = passportFirst(mgp.CodeOf(err), "PASSPORT_GAME_UNAVAILABLE")
	}
	play, perr := uc.repo.PlayOf(ctx, userID, s.ID)
	if perr != nil && !gen.IsNotFound(perr) {
		return nil, ErrSystem(perr)
	}
	if perr != nil {
		play = nil
	}
	now := time.Now()
	out.Game = uc.gameProto(ctx, s, g, play, ss, now)
	if err == nil {
		out.Game.Account = gameAccountProto(p)
	}
	if !full {
		return out, nil
	}
	if play != nil {
		if err := uc.repo.TouchPlay(ctx, userID, s.ID, now); err != nil {
			uc.log.Warnf("touch play: %v", err)
		}
	}
	grants, err := uc.grantMap(ctx, userID)
	if err != nil {
		return nil, err
	}
	_, plays, err := uc.playMap(ctx, userID)
	if err != nil {
		return nil, err
	}
	servers := uc.serverMap(ctx)
	for _, other := range plays {
		os, ok := servers[other.ServerID]
		if !ok || other.ServerID == s.ID || !passportServerUsable(os) || passportAccessOf(os, grants[os.ID], other, now) != passportAccessOK {
			continue
		}
		out.Others = append(out.Others, uc.gameProto(ctx, os, grants[os.ID], other, ss, now))
	}
	return out, nil
}

// ---------------- 不能再用时踢下线 ----------------

// passportKick 结束通行证用户在服务器上的游戏会话（MGP player.kick：游戏作废他的登录凭据，在线的下线；之后要重新申请启动票据）。
// 他的号先用记录里缓存的 pid，没有时向游戏查；还没进过游戏、游戏连不上就算了，只记日志。封禁、移出、停用、删除通行证时调用。
func passportKick(ctx context.Context, servers *GameServerUsecase, repo PassportRepo, logger interface{ Warnf(string, ...any) }, s *gen.GameServer, userID, operator string) {
	driver, ok := games.Of(s.Game)
	if !ok {
		return
	}
	ctx = context.WithoutCancel(ctx)
	client, err := servers.Client(s)
	if err != nil {
		return
	}
	pid := ""
	if p, err := repo.PlayOf(ctx, userID, s.ID); err == nil {
		pid = p.PlayerID
	} else if !gen.IsNotFound(err) {
		logger.Warnf("kick passport user %s on server %s: read record: %v", userID, s.ID, err)
		return
	}
	if pid == "" {
		p, err := driver.PlayerByPassport(ctx, client, userID)
		if mgp.CodeOf(err) == mgp.CodePlayerNotFound {
			return
		}
		if err != nil {
			logger.Warnf("kick passport user %s on server %s: look up account: %v", userID, s.ID, err)
			return
		}
		pid = p.PID
	}
	if pid == "" {
		return
	}
	if err := driver.Kick(ctx, client, pid, mgp.OperationOptions{Operator: operator, IdempotencyKey: "passport-kick-" + uuid.NewString()}); err != nil {
		logger.Warnf("kick passport user %s (pid %s) on server %s: %v", userID, pid, s.ID, err)
	}
}

// passportBanReasonMax 封禁原因最多多少字。
const passportBanReasonMax = 200

// passportBanValid 封禁参数是否可用：截止时间为空（永久）或晚于 now，原因不超过 passportBanReasonMax 字。
func passportBanValid(until *time.Time, reason string, now time.Time) bool {
	return (until == nil || until.After(now)) && utf8.RuneCountInString(reason) <= passportBanReasonMax
}

// passportBan 封禁（通行证页面与 GM 共用）：把用户在服务器上的记录设为封禁到 until（nil 为永久），再在后台踢下线。
func passportBan(ctx context.Context, servers *GameServerUsecase, repo PassportRepo, logger interface{ Warnf(string, ...any) }, s *gen.GameServer, userID string, until *time.Time, reason, operator string, now time.Time) error {
	if err := repo.BanPlay(ctx, userID, s.ID, s.Game, until, reason, operator, now); err != nil {
		return ErrSystem(err)
	}
	go passportKick(context.WithoutCancel(ctx), servers, repo, logger, s, userID, "通行证")
	return nil
}

// passportKickAll 在他用过的全部服务器上结束游戏会话（停用、删除通行证时）。
func passportKickAll(ctx context.Context, servers *GameServerUsecase, repo PassportRepo, logger interface{ Warnf(string, ...any) }, userID, operator string) {
	plays, err := repo.PlaysOfUser(ctx, userID)
	if err != nil {
		logger.Warnf("kick passport user %s: plays: %v", userID, err)
		return
	}
	all := passportServerMap(ctx, servers)
	for _, p := range plays {
		if s, ok := all[p.ServerID]; ok && passportServerUsable(s) {
			passportKick(ctx, servers, repo, logger, s, userID, operator)
		}
	}
}

// launchTime 游玩记录的启动时间（没有为 nil）。
func launchTime(p *gen.PassportPlay) *timestamppb.Timestamp {
	if p == nil {
		return nil
	}
	return tsOrNil(p.LastLaunchAt)
}

// avatarAssetPattern 游戏素材头像：<game>/<素材 key>，例如 gakumas/chara/hski。
var avatarAssetPattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}/[a-z0-9_-]+(?:/[a-z0-9_.-]+){1,4}$`)

func tsOrNil(t *time.Time) *timestamppb.Timestamp {
	if t == nil || t.IsZero() {
		return nil
	}
	return timestamppb.New(*t)
}

// user 读取当前用户（不存在视为登录失效）。
func (uc *PassportUsecase) user(ctx context.Context, userID string) (*gen.PassportUser, error) {
	u, err := uc.repo.GetUser(ctx, userID)
	if gen.IsNotFound(err) {
		return nil, ErrPassportUnauthorized
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return u, nil
}

// Me 当前账号：资料、安全状态与计数。
func (uc *PassportUsecase) Me(ctx context.Context, userID string) (*v1.PassportMe, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	return uc.meOf(ctx, u), nil
}

func (uc *PassportUsecase) meOf(ctx context.Context, u *gen.PassportUser) *v1.PassportMe {
	uc.syncReviews(ctx, u)
	out := &v1.PassportMe{
		Id:                  u.ID,
		Username:            u.Username,
		Name:                u.Name,
		Email:               u.Email,
		EmailVerified:       u.EmailVerified,
		Bio:                 u.Bio,
		Avatar:              u.Avatar,
		AvatarAsset:         u.AvatarAsset,
		Language:            u.Language,
		Timezone:            u.Timezone,
		EmailCodeLogin:      u.EmailCodeLogin,
		TotpEnabled:         u.TotpSecret != "" && u.TotpEnabledAt != nil,
		RecoveryCodesLeft:   int32(len(u.RecoveryCodes)),
		PasswordUpdatedAt:   tsOrNil(u.PasswordUpdatedAt),
		CreateTime:          timestamppb.New(u.CreateTime),
		DeletionScheduledAt: tsOrNil(u.DeletionScheduledAt),
		AvatarUploadEnabled: uc.configUc.AvatarUploadEnabled(ctx),
		AvatarMaxSize:       AvatarMaxSize,
		Balance:             u.Balance,
	}
	if n, err := uc.repo.CountSessions(ctx, u.ID); err == nil {
		out.DeviceCount = int32(n)
	}
	if n, err := uc.playedGameCount(ctx, u.ID); err == nil {
		out.GameCount = int32(n)
	}
	if n, err := uc.repo.CountUnread(ctx, u.ID); err == nil {
		out.UnreadMessages = int32(n)
	}
	return out
}

// UpdateProfile 修改资料。
func (uc *PassportUsecase) UpdateProfile(ctx context.Context, userID string, req *v1.UpdatePassportProfileRequest) (*v1.PassportMe, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = u.Username
	}
	if len([]rune(name)) > 32 {
		return nil, ErrPassportNameTooLong
	}
	bio := strings.TrimSpace(req.Bio)
	if len([]rune(bio)) > 100 {
		return nil, ErrPassportBioTooLong
	}
	tz := strings.TrimSpace(req.Timezone)
	if tz != "" {
		if _, err := time.LoadLocation(tz); err != nil {
			return nil, ErrPassportTimezoneInvalid
		}
	}
	asset := strings.TrimSpace(req.AvatarAsset)
	if asset != "" {
		game := asset[:max(strings.Index(asset, "/"), 0)]
		if _, ok := GameAdapterByID(game); !ok || !avatarAssetPattern.MatchString(asset) {
			return nil, ErrPassportAvatarAsset
		}
	}
	patch := PassportUserPatch{
		Name:        ChangeTo(name),
		Bio:         ChangeTo(bio),
		Language:    ChangeTo(normalizeLanguage(req.Language)),
		Timezone:    ChangeTo(tz),
		AvatarAsset: ChangeTo(asset),
	}
	oldKey := ""
	if asset != "" || req.ClearAvatar {
		oldKey = u.AvatarKey
		patch.Avatar, patch.AvatarKey = ChangeTo(""), ChangeTo("")
	}
	if u, err = uc.repo.UpdateUser(ctx, u.ID, patch); err != nil {
		return nil, ErrSystem(err)
	}
	uc.configUc.deleteMedia(ctx, oldKey)
	return uc.meOf(ctx, u), nil
}

// avatarOwner 头像上传凭证的申请人（加前缀，与管理后台用户的凭证不能互换）。
func avatarOwner(userID string) string { return "passport:" + userID }

// PresignAvatar 申请头像直传地址。
func (uc *PassportUsecase) PresignAvatar(ctx context.Context, userID, contentType string, size int64) (*v1.PresignPassportAvatarResponse, error) {
	if _, err := uc.user(ctx, userID); err != nil {
		return nil, err
	}
	put, token, err := uc.configUc.presignAvatar(ctx, avatarOwner(userID), contentType, size)
	if err != nil {
		return nil, err
	}
	return &v1.PresignPassportAvatarResponse{UploadUrl: put.URL, Token: token, UploadHeaders: put.Headers}, nil
}

// CompleteAvatar 确认直传的头像（替换素材头像与旧头像）。
func (uc *PassportUsecase) CompleteAvatar(ctx context.Context, userID, token string) (*v1.PassportMe, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	link, key, err := uc.configUc.completeAvatar(ctx, avatarOwner(userID), token)
	if err != nil {
		return nil, err
	}
	oldKey := u.AvatarKey
	if u, err = uc.repo.UpdateUser(ctx, u.ID, PassportUserPatch{
		Avatar:      ChangeTo(link),
		AvatarKey:   ChangeTo(key),
		AvatarAsset: ChangeTo(""),
	}); err != nil {
		return nil, ErrSystem(err)
	}
	if oldKey != key {
		uc.configUc.deleteMedia(ctx, oldKey)
	}
	return uc.meOf(ctx, u), nil
}

// ChangePassword 修改密码，其他设备下线。
func (uc *PassportUsecase) ChangePassword(ctx context.Context, c *passporttoken.Claims, oldPassword, newPassword string) error {
	u, err := uc.user(ctx, c.UserID)
	if err != nil {
		return err
	}
	if !auth2.VerifyPassword(oldPassword, u.Password) {
		return ErrPassportPasswordInvalid
	}
	if err := validPassportPassword(newPassword); err != nil {
		return err
	}
	hash, err := auth2.HashPassword(newPassword)
	if err != nil {
		return ErrSystem(err)
	}
	now := time.Now()
	if _, err := uc.repo.UpdateUser(ctx, u.ID, PassportUserPatch{Password: ChangeTo(hash), PasswordUpdatedAt: ChangeTo(&now)}); err != nil {
		return ErrSystem(err)
	}
	if err := uc.repo.DeleteSessions(ctx, u.ID, c.SessionID); err != nil {
		return ErrSystem(err)
	}
	client := PassportClientOf(ctx)
	uc.notify(ctx, u.ID, PassportMsgPasswordChanged, "", map[string]string{"ip": client.IP, "ip_scope": IPScope(client.IP)})
	return nil
}

// SendEmailChangeCode 发送更换邮箱的验证码到新邮箱。
func (uc *PassportUsecase) SendEmailChangeCode(ctx context.Context, userID, email string) (*v1.SendPassportEmailCodeResponse, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	email, err = normalizeEmail(email)
	if err != nil {
		return nil, err
	}
	other, err := uc.repo.FindUserByEmail(ctx, email)
	if err != nil && !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}
	// 新邮箱已被别人占用时不发信，但回复一样：任何人注册个号就能调这个接口，不能拿来试探邮箱
	deliver := err != nil || other.ID == u.ID
	return uc.sendCode(ctx, passportCodeChange+":"+u.ID, email, deliver, v1.EmailTemplateType_EmailTemplateType_PassportChangeEmail, map[string]string{"name": displayName(u)})
}

// ChangeEmail 用新邮箱收到的验证码与当前密码更换邮箱。
func (uc *PassportUsecase) ChangeEmail(ctx context.Context, userID string, req *v1.ChangePassportEmailRequest) (*v1.PassportMe, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !auth2.VerifyPassword(req.Password, u.Password) {
		return nil, ErrPassportPasswordInvalid
	}
	email, err := normalizeEmail(req.Email)
	if err != nil {
		return nil, err
	}
	// 先校验验证码：被别人占用的邮箱收不到验证码，不能拿随便填的验证码来试探
	if err := uc.verifyCode(passportCodeChange+":"+u.ID, email, req.Code); err != nil {
		return nil, err
	}
	if other, err := uc.repo.FindUserByEmail(ctx, email); err == nil && other.ID != u.ID {
		return nil, ErrPassportEmailTaken
	} else if err != nil && !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}
	old := u.Email
	if u, err = uc.repo.UpdateUser(ctx, u.ID, PassportUserPatch{Email: ChangeTo(email), EmailVerified: ChangeTo(true)}); err != nil {
		return nil, ErrSystem(err)
	}
	uc.notify(ctx, u.ID, PassportMsgEmailChanged, "", map[string]string{"old": maskEmail(old), "new": maskEmail(email)})
	return uc.meOf(ctx, u), nil
}

// SetEmailLogin 开关邮箱验证码登录。
func (uc *PassportUsecase) SetEmailLogin(ctx context.Context, userID string, enabled bool) (*v1.PassportMe, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u, err = uc.repo.UpdateUser(ctx, u.ID, PassportUserPatch{EmailCodeLogin: ChangeTo(enabled)}); err != nil {
		return nil, ErrSystem(err)
	}
	return uc.meOf(ctx, u), nil
}

// ---------------- 两步验证 ----------------

// SetupTotp 生成新密钥（确认前不生效）。
func (uc *PassportUsecase) SetupTotp(ctx context.Context, userID string) (*v1.SetupPassportTotpResponse, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.TotpSecret != "" && u.TotpEnabledAt != nil {
		return nil, ErrPassportTotpEnabled
	}
	secret, err := totp.GenerateSecret()
	if err != nil {
		return nil, ErrSystem(err)
	}
	uc.totpPending.Set(u.ID, expiring[string]{V: secret, Exp: time.Now().Add(15 * time.Minute)})
	issuer := uc.SiteName(ctx, uc.Settings(ctx))
	if issuer == "" {
		issuer = "Momoko"
	}
	uri := totp.URI(issuer, u.Username, secret)
	png, err := totp.QRCodePNG(uri)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.SetupPassportTotpResponse{
		Secret: secret,
		Uri:    uri,
		QrCode: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
	}, nil
}

func (uc *PassportUsecase) newRecoveryCodes() ([]string, []string, error) {
	codes, err := totp.GenerateRecoveryCodes(passportRecoveryCodes)
	if err != nil {
		return nil, nil, err
	}
	hashes := make([]string, 0, len(codes))
	for _, c := range codes {
		h, err := auth2.HashPassword(c)
		if err != nil {
			return nil, nil, err
		}
		hashes = append(hashes, h)
	}
	return codes, hashes, nil
}

// EnableTotp 用当前密码和验证码确认开启，返回恢复码。要密码：只拿到会话的人不能替主人开启、把主人锁在外面。
func (uc *PassportUsecase) EnableTotp(ctx context.Context, userID, password, code string) (*v1.PassportRecoveryCodes, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.TotpSecret != "" && u.TotpEnabledAt != nil {
		return nil, ErrPassportTotpEnabled
	}
	if !auth2.VerifyPassword(password, u.Password) {
		return nil, ErrPassportPasswordInvalid
	}
	pending, ok := uc.totpPending.Get(u.ID)
	if !ok || !pending.alive() {
		return nil, ErrPassportTotpNotSetup
	}
	step, ok := totp.Verify(pending.V, code, time.Now(), 1)
	if !ok {
		return nil, ErrPassportMfaInvalid
	}
	enc, err := gameBox().Encrypt(pending.V)
	if err != nil {
		return nil, ErrSystem(err)
	}
	codes, hashes, err := uc.newRecoveryCodes()
	if err != nil {
		return nil, ErrSystem(err)
	}
	now := time.Now()
	if _, err := uc.repo.UpdateUser(ctx, u.ID, PassportUserPatch{
		TotpSecret:    ChangeTo(enc),
		TotpEnabledAt: ChangeTo(&now),
		RecoveryCodes: ChangeTo(hashes),
	}); err != nil {
		return nil, ErrSystem(err)
	}
	uc.totpPending.Del(u.ID)
	uc.totpUsed.Set(u.ID, step)
	uc.notify(ctx, u.ID, PassportMsgTotpEnabled, "", nil)
	return &v1.PassportRecoveryCodes{Codes: codes}, nil
}

// DisableTotp 关闭两步验证（密码 + 验证码或恢复码）。
func (uc *PassportUsecase) DisableTotp(ctx context.Context, userID, password, code string) (*v1.PassportMe, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.TotpSecret == "" || u.TotpEnabledAt == nil {
		return nil, ErrPassportTotpDisabled
	}
	if !auth2.VerifyPassword(password, u.Password) {
		return nil, ErrPassportPasswordInvalid
	}
	unlock := uc.lockSecondFactor(userID)
	defer unlock()
	totpCode, recovery := splitSecondFactor(code)
	if _, err := uc.verifySecondFactorLocked(ctx, userID, totpCode, recovery); err != nil {
		return nil, err
	}
	if u, err = uc.repo.UpdateUser(ctx, userID, PassportUserPatch{
		TotpSecret:    ChangeTo(""),
		TotpEnabledAt: ChangeTo[*time.Time](nil),
		RecoveryCodes: ChangeTo[[]string](nil),
	}); err != nil {
		return nil, ErrSystem(err)
	}
	uc.notify(ctx, u.ID, PassportMsgTotpDisabled, "", nil)
	return uc.meOf(ctx, u), nil
}

// splitSecondFactor 一个输入框里填的是 6 位验证码还是恢复码。
func splitSecondFactor(code string) (totpCode, recovery string) {
	code = strings.TrimSpace(code)
	if len(code) == 6 && strings.Trim(code, "0123456789") == "" {
		return code, ""
	}
	return "", code
}

// RegenerateRecoveryCodes 重新生成恢复码（需要验证码；旧恢复码作废）。
func (uc *PassportUsecase) RegenerateRecoveryCodes(ctx context.Context, userID, code string) (*v1.PassportRecoveryCodes, error) {
	unlock := uc.lockSecondFactor(userID)
	defer unlock()
	if _, err := uc.verifySecondFactorLocked(ctx, userID, code, ""); err != nil {
		return nil, err
	}
	codes, hashes, err := uc.newRecoveryCodes()
	if err != nil {
		return nil, ErrSystem(err)
	}
	if _, err := uc.repo.UpdateUser(ctx, userID, PassportUserPatch{RecoveryCodes: ChangeTo(hashes)}); err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.PassportRecoveryCodes{Codes: codes}, nil
}

// ---------------- 登录设备 ----------------

// Devices 登录设备（最近活跃的在前）。
func (uc *PassportUsecase) Devices(ctx context.Context, c *passporttoken.Claims) (*v1.ListPassportDevicesResponse, error) {
	list, err := uc.repo.ListSessions(ctx, c.UserID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListPassportDevicesResponse{}
	for _, s := range list {
		if time.Now().After(s.ExpiresAt) {
			continue
		}
		lastIP := passportFirst(s.LastIP, s.IP)
		last := s.CreateTime
		if s.LastActiveAt != nil && s.LastActiveAt.After(last) {
			last = *s.LastActiveAt
		}
		out.Items = append(out.Items, &v1.PassportDevice{
			SessionId:      s.ID,
			Device:         s.Device,
			DeviceType:     DeviceType(s.UserAgent, s.Device),
			UserAgent:      s.UserAgent,
			Ip:             s.IP,
			LastIp:         lastIP,
			IpScope:        IPScope(lastIP),
			LoginMethod:    s.LoginMethod,
			CreateTime:     timestamppb.New(s.CreateTime),
			LastActiveTime: timestamppb.New(last),
			ExpireTime:     timestamppb.New(s.ExpiresAt),
			Current:        s.ID == c.SessionID,
		})
	}
	sort.SliceStable(out.Items, func(i, j int) bool {
		if out.Items[i].Current != out.Items[j].Current {
			return out.Items[i].Current
		}
		return out.Items[i].LastActiveTime.AsTime().After(out.Items[j].LastActiveTime.AsTime())
	})
	return out, nil
}

// RevokeDevice 让一台设备下线。
func (uc *PassportUsecase) RevokeDevice(ctx context.Context, userID, sessionID string) error {
	err := uc.repo.DeleteSession(ctx, userID, sessionID)
	if gen.IsNotFound(err) {
		return ErrPassportSessionNotFound
	}
	if err != nil {
		return ErrSystem(err)
	}
	return nil
}

// LogoutOthers 退出其他所有设备。
func (uc *PassportUsecase) LogoutOthers(ctx context.Context, c *passporttoken.Claims) error {
	if err := uc.repo.DeleteSessions(ctx, c.UserID, c.SessionID); err != nil {
		return ErrSystem(err)
	}
	return nil
}

// ---------------- 注销 ----------------

// RequestDeletion 申请注销（7 天后删除）。
func (uc *PassportUsecase) RequestDeletion(ctx context.Context, userID, password string) (*v1.PassportMe, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !auth2.VerifyPassword(password, u.Password) {
		return nil, ErrPassportPasswordInvalid
	}
	if u.DeletionScheduledAt == nil {
		at := time.Now().Add(PassportDeletionGrace)
		if u, err = uc.repo.UpdateUser(ctx, u.ID, PassportUserPatch{DeletionScheduledAt: ChangeTo(&at)}); err != nil {
			return nil, ErrSystem(err)
		}
		uc.notify(ctx, u.ID, PassportMsgDeletionScheduled, "", map[string]string{"at": at.UTC().Format(time.RFC3339)})
	}
	return uc.meOf(ctx, u), nil
}

// CancelDeletion 撤销注销申请。
func (uc *PassportUsecase) CancelDeletion(ctx context.Context, userID string) (*v1.PassportMe, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.DeletionScheduledAt != nil {
		if u, err = uc.repo.UpdateUser(ctx, u.ID, PassportUserPatch{DeletionScheduledAt: ChangeTo[*time.Time](nil)}); err != nil {
			return nil, ErrSystem(err)
		}
		uc.notify(ctx, u.ID, PassportMsgDeletionCancelled, "", nil)
	}
	return uc.meOf(ctx, u), nil
}

// ---------------- 消息 ----------------

// syncReviews 为被管理员处理过的自助申请生成消息（审批在 GM 运营里完成，这里按审批时间增量同步）。
func (uc *PassportUsecase) syncReviews(ctx context.Context, u *gen.PassportUser) {
	since := u.CreateTime
	if u.ReviewsSyncedAt != nil {
		since = *u.ReviewsSyncedAt
	}
	list, err := uc.repo.ReviewedSince(ctx, u.ID, since)
	if err != nil || len(list) == 0 {
		return
	}
	latest := since
	msgs := make([]*gen.PassportMessage, 0, len(list))
	for _, e := range list {
		if e.ReviewedAt == nil {
			continue
		}
		if e.ReviewedAt.After(latest) {
			latest = *e.ReviewedAt
		}
		kind := PassportMsgRequestApproved
		if e.Status == gmexecution.StatusRejected {
			kind = PassportMsgRequestRejected
		}
		msgs = append(msgs, &gen.PassportMessage{
			ID:       NewMessageID(),
			UserID:   u.ID,
			Kind:     kind,
			ServerID: e.ServerID,
			Params: map[string]string{
				"command": e.Command,
				"title":   e.CommandTitle,
				"status":  string(e.Status),
				"note":    e.ReviewNote,
			},
		})
	}
	if len(msgs) > 0 {
		if err := uc.repo.AddMessages(ctx, msgs); err != nil {
			uc.log.Warnf("sync passport review messages: %v", err)
			return
		}
	}
	if saved, err := uc.repo.UpdateUser(ctx, u.ID, PassportUserPatch{ReviewsSyncedAt: ChangeTo(&latest)}); err == nil {
		*u = *saved
	}
}

// Messages 消息列表。
func (uc *PassportUsecase) Messages(ctx context.Context, userID string, req *v1.ListPassportMessagesRequest) (*v1.ListPassportMessagesResponse, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	uc.syncReviews(ctx, u)
	page, size := int(req.Page), int(req.PageSize)
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	list, total, err := uc.repo.ListMessages(ctx, userID, req.UnreadOnly, (page-1)*size, size)
	if err != nil {
		return nil, ErrSystem(err)
	}
	servers := uc.serverMap(ctx)
	out := &v1.ListPassportMessagesResponse{Total: int32(total)}
	for _, m := range list {
		params := m.Params
		if params == nil {
			params = map[string]string{}
		}
		item := &v1.PassportMessage{
			Id:         m.ID,
			Kind:       m.Kind,
			Params:     params,
			Read:       m.ReadAt != nil,
			CreateTime: timestamppb.New(m.CreateTime),
		}
		if s, ok := servers[m.ServerID]; ok {
			item.Server = uc.Servers().Brief(ctx, s)
		}
		out.Items = append(out.Items, item)
	}
	if n, err := uc.repo.CountUnread(ctx, userID); err == nil {
		out.Unread = int32(n)
	}
	return out, nil
}

// ReadMessages 标记已读。
func (uc *PassportUsecase) ReadMessages(ctx context.Context, userID string, ids []string, all bool) (*v1.ReadPassportMessagesResponse, error) {
	if all || len(ids) > 0 {
		if err := uc.repo.ReadMessages(ctx, userID, ids, all); err != nil {
			return nil, ErrSystem(err)
		}
	}
	n, err := uc.repo.CountUnread(ctx, userID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.ReadPassportMessagesResponse{Unread: int32(n)}, nil
}

// serverMap 全部服务器（几百台以内）。
func (uc *PassportUsecase) serverMap(ctx context.Context) map[string]*gen.GameServer {
	return passportServerMap(ctx, uc.servers)
}

// passportServerMap 全部服务器（几百台以内），按 id。
func passportServerMap(ctx context.Context, gs *GameServerUsecase) map[string]*gen.GameServer {
	out := map[string]*gen.GameServer{}
	if list, err := gs.List(ctx); err == nil {
		for _, s := range list {
			out[s.ID] = s
		}
	}
	return out
}

// playedGameCount 玩过、现在能用的服务器数。
func (uc *PassportUsecase) playedGameCount(ctx context.Context, userID string) (int, error) {
	_, plays, err := uc.playMap(ctx, userID)
	if err != nil {
		return 0, err
	}
	grants, err := uc.grantMap(ctx, userID)
	if err != nil {
		return 0, err
	}
	servers := uc.serverMap(ctx)
	now := time.Now()
	n := 0
	for _, p := range plays {
		if s, ok := servers[p.ServerID]; ok && passportServerUsable(s) && passportAccessOf(s, grants[s.ID], p, now) == passportAccessOK {
			n++
		}
	}
	return n, nil
}

// ---------------- 最近活动 ----------------

// Activity 最近活动：登录、接受邀请、自助操作、兑换码，按时间从新到旧。
func (uc *PassportUsecase) Activity(ctx context.Context, userID string, limit int) (*v1.ListPassportActivityResponse, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	servers := uc.serverMap(ctx)
	var items []*v1.PassportActivity
	add := func(kind string, at time.Time, serverID string, params map[string]string) {
		a := &v1.PassportActivity{Kind: kind, Time: timestamppb.New(at), Params: params}
		if s, ok := servers[serverID]; ok {
			a.Server = uc.Servers().Brief(ctx, s)
		}
		items = append(items, a)
	}
	if logs, err := uc.repo.ListLoginLogs(ctx, userID, limit); err == nil {
		for _, l := range logs {
			add("login", l.CreateTime, "", map[string]string{
				"method":      l.Method,
				"device":      l.Device,
				"device_type": DeviceType(l.UserAgent, l.Device),
				"platform":    Platform(l.UserAgent),
				"ip":          l.IP,
			})
		}
	}
	if grants, err := uc.repo.GrantsOfUser(ctx, userID); err == nil {
		for _, g := range grants {
			if g.InviteID == "" {
				continue
			}
			params := map[string]string{}
			if inv, err := uc.repo.GetInvite(ctx, g.InviteID); err == nil {
				params["code"] = inv.Code
			}
			add("invite", g.CreateTime, g.ServerID, params)
		}
	}
	if execs, _, err := uc.repo.ListPlayerExecutions(ctx, PassportExecFilter{UserID: userID, Limit: limit}); err == nil {
		for _, e := range execs {
			add("self_service", e.CreateTime, e.ServerID, map[string]string{"command": e.Command, "title": e.CommandTitle, "status": string(e.Status)})
		}
	}
	if redeems, _, err := uc.repo.ListRedeems(ctx, userID, "", 0, limit); err == nil {
		for _, r := range redeems {
			add("redeem", r.CreateTime, r.ServerID, map[string]string{"code": r.Code, "result": string(r.Result)})
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Time.AsTime().After(items[j].Time.AsTime()) })
	if len(items) > limit {
		items = items[:limit]
	}
	return &v1.ListPassportActivityResponse{Items: items}, nil
}

// 邮箱验证码用途。
const (
	passportCodeRegister = "register"
	passportCodeLogin    = "login"
	passportCodeReset    = "reset"
	passportCodeChange   = "change"
)

// PassportClient 发起请求的客户端信息（IP、User-Agent）。
type PassportClient struct {
	IP        string
	UserAgent string
}

// PassportClientOf 从请求上下文读出客户端信息。
func PassportClientOf(ctx context.Context) PassportClient {
	return PassportClient{IP: utils.ClientIPFromContext(ctx), UserAgent: userAgentFromContext(ctx)}
}

type mfaChallenge struct {
	UserID     string
	DeviceID   string
	Device     string
	Method     string
	Persistent bool
}

// ---------------- 邮箱验证码 ----------------

func passportCodeKey(purpose, email string) string {
	return purpose + ":" + strings.ToLower(strings.TrimSpace(email))
}

// sendCode 生成验证码并记一次发送（同一邮箱同一用途 60 秒内只能发一次，对所有邮箱一样）。
// deliver 为 false 时不发信（邮箱没注册、没验证、已停用，或注册时邮箱已被占用），但回复和真的发了一样；
// 发信失败也只记日志。这几个接口不用登录就能调，不能让人从回复里推断出有哪些账号。
func (uc *PassportUsecase) sendCode(ctx context.Context, purpose, email string, deliver bool, tmpl v1.EmailTemplateType, data map[string]string) (*v1.SendPassportEmailCodeResponse, error) {
	if !uc.EmailEnabled(ctx) {
		return nil, ErrPassportEmailUnavailable
	}
	code, wait, err := uc.emailCodes.Issue(passportCodeKey(purpose, email))
	if wait > 0 {
		return nil, ErrPassportCodeTooFrequent
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	if deliver {
		data["code"] = code
		data["email"] = email
		// 通行证邮件用通行证自己的显示名称，也不带后台地址（{{.url}} 默认是后台的对外地址）
		data["site"] = uc.SiteName(ctx, uc.Settings(ctx))
		data["url"] = ""
		if err := uc.system.SendEmail(ctx, tmpl, email, data); err != nil {
			uc.log.Warnf("send passport %s code: %v", purpose, err)
		}
	}
	return &v1.SendPassportEmailCodeResponse{
		ExpiresInSeconds:   int64(EmailCodeTTL.Seconds()),
		ResendAfterSeconds: int64(EmailCodeResendInterval.Seconds()),
	}, nil
}

// verifyCode 校验并消费验证码：过期、或者输错满 5 次都作废，要重新发。
func (uc *PassportUsecase) verifyCode(purpose, email, code string) error {
	if !uc.emailCodes.Verify(passportCodeKey(purpose, email), code) {
		return ErrPassportCodeInvalid
	}
	return nil
}

func normalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return "", ErrPassportEmailRequired
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email, "@") {
		return "", ErrPassportEmailInvalid
	}
	return email, nil
}

// SendRegisterCode 发送注册验证码（邮箱已被使用时拒绝）。
func (uc *PassportUsecase) SendRegisterCode(ctx context.Context, email string) (*v1.SendPassportEmailCodeResponse, error) {
	s := uc.Settings(ctx)
	if s.RegisterMode == PassportRegisterClosed {
		return nil, ErrPassportRegisterClosed
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return nil, err
	}
	_, err = uc.repo.FindUserByEmail(ctx, email)
	if err != nil && !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}
	// 邮箱已被占用时不发，但回复一样
	return uc.sendCode(ctx, passportCodeRegister, email, gen.IsNotFound(err), v1.EmailTemplateType_EmailTemplateType_PassportRegister, map[string]string{})
}

// SendLoginCode 发送登录验证码。为了不暴露邮箱是否注册，找不到账号时也一样回复（但不发送）。
func (uc *PassportUsecase) SendLoginCode(ctx context.Context, email string) (*v1.SendPassportEmailCodeResponse, error) {
	if !uc.Settings(ctx).EmailLoginEnabled {
		return nil, ErrPassportEmailLoginOff
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return nil, err
	}
	u, err := uc.repo.FindUserByEmail(ctx, email)
	if err != nil && !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}
	deliver := err == nil && u.EmailVerified && u.EmailCodeLogin && u.Status == passportuser.StatusActive
	data := map[string]string{}
	if deliver {
		data["name"] = displayName(u)
	}
	return uc.sendCode(ctx, passportCodeLogin, email, deliver, v1.EmailTemplateType_EmailTemplateType_PassportLogin, data)
}

// SendResetCode 发送找回密码验证码（同样不暴露邮箱是否注册）。
func (uc *PassportUsecase) SendResetCode(ctx context.Context, email string) (*v1.SendPassportEmailCodeResponse, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return nil, err
	}
	u, err := uc.repo.FindUserByEmail(ctx, email)
	if err != nil && !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}
	deliver := err == nil && u.EmailVerified && u.Status == passportuser.StatusActive
	data := map[string]string{}
	if deliver {
		data["name"] = displayName(u)
	}
	return uc.sendCode(ctx, passportCodeReset, email, deliver, v1.EmailTemplateType_EmailTemplateType_PassportResetPassword, data)
}

// ---------------- 注册 ----------------

// validPassportPassword 只要求非空，不限制长度和字符组成。
func validPassportPassword(p string) error {
	if p == "" {
		return ErrPassportPasswordEmpty
	}
	return nil
}

// Register 注册并直接登录。
func (uc *PassportUsecase) Register(ctx context.Context, req *v1.PassportRegisterRequest) (*v1.PassportLoginResponse, error) {
	s := uc.Settings(ctx)
	if s.RegisterMode == PassportRegisterClosed {
		return nil, ErrPassportRegisterClosed
	}
	username := strings.TrimSpace(req.Username)
	if !registerUsernamePattern.MatchString(username) {
		return nil, ErrPassportUsernameInvalid
	}
	if err := validPassportPassword(req.Password); err != nil {
		return nil, err
	}
	needCode := s.RegisterEmailVerification && uc.EmailEnabled(ctx)
	email := strings.TrimSpace(req.Email)
	if email != "" || needCode {
		var err error
		if email, err = normalizeEmail(email); err != nil {
			return nil, err
		}
	}
	// 游戏邀请：注册方式为「仅邀请」时必填；注册成功即接受这个邀请
	var invite *gen.PassportInvite
	if code := strings.TrimSpace(req.InviteCode); code != "" || s.RegisterMode == PassportRegisterInviteOnly {
		if code == "" {
			return nil, ErrPassportInviteRequired
		}
		var err error
		if invite, err = uc.registerInvite(ctx, code, email); err != nil {
			return nil, err
		}
	}
	if _, err := uc.repo.FindUserByUsername(ctx, username); err == nil {
		return nil, ErrPassportUsernameTaken
	} else if !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}
	// 要验证邮箱时先校验验证码再查邮箱有没有被占用：被占用的邮箱收不到注册验证码，
	// 不能拿随便填的验证码来试探某个邮箱有没有注册
	if needCode {
		if err := uc.verifyCode(passportCodeRegister, email, req.Code); err != nil {
			return nil, err
		}
	}
	if email != "" {
		if _, err := uc.repo.FindUserByEmail(ctx, email); err == nil {
			return nil, ErrPassportEmailTaken
		} else if !gen.IsNotFound(err) {
			return nil, ErrSystem(err)
		}
	}
	if invite != nil {
		ok, err := uc.repo.ConsumeInvite(ctx, invite.ID, time.Now())
		if err != nil {
			return nil, ErrSystem(err)
		}
		if !ok {
			return nil, ErrPassportInviteInvalid
		}
	}
	hash, err := auth2.HashPassword(req.Password)
	if err != nil {
		return nil, ErrSystem(err)
	}
	now := time.Now()
	client := PassportClientOf(ctx)
	u := &gen.PassportUser{
		ID:                "pp_" + uuid.NewString(),
		Username:          username,
		Email:             email,
		EmailVerified:     needCode,
		Password:          hash,
		PasswordUpdatedAt: &now,
		Name:              username,
		Language:          normalizeLanguage(req.Language),
		EmailCodeLogin:    true,
		Status:            passportuser.StatusActive,
		RegisterIP:        client.IP,
	}
	if invite != nil {
		u.InviteID = invite.ID
	}
	created, err := uc.repo.CreateUser(ctx, u)
	if err != nil {
		if gen.IsConstraintError(err) {
			return nil, ErrPassportUsernameTaken
		}
		return nil, ErrSystem(err)
	}
	if invite != nil {
		if err := uc.repo.AddGrant(ctx, newInviteGrant(created.ID, invite)); err != nil {
			uc.log.Errorf("register: grant server %s to passport user %s by invite %s: %v", invite.ServerID, created.ID, invite.ID, err)
		}
	}
	return uc.issue(ctx, created, req.DeviceId, req.Device, PassportLoginRegister, true)
}

func normalizeLanguage(lang string) string {
	switch lang {
	case "zh-CN", "zh-HK", "en-US":
		return lang
	default:
		return ""
	}
}

// ---------------- 登录 ----------------

// lockedOut 账号是否处于失败锁定中。
func (uc *PassportUsecase) lockedOut(key string) bool {
	f, ok := uc.loginFails.Get(key)
	return ok && f.N >= passportLockThreshold && time.Since(f.First) < passportLockWindow
}

func bumpFail(c interface {
	Get(string) (failCount, bool)
	Set(string, failCount) bool
}, key string) int {
	f, ok := c.Get(key)
	if !ok || time.Since(f.First) >= passportLockWindow {
		f = failCount{First: time.Now()}
	}
	f.N++
	c.Set(key, f)
	return f.N
}

func (uc *PassportUsecase) recordLogin(ctx context.Context, userID, deviceID, device, method string, success bool, code string) {
	client := PassportClientOf(ctx)
	_ = uc.repo.AddLoginLog(context.WithoutCancel(ctx), &gen.PassportLoginLog{
		ID:        uuid.NewString(),
		UserID:    userID,
		Method:    method,
		Success:   success,
		ErrorCode: code,
		IP:        client.IP,
		DeviceID:  deviceID,
		Device:    device,
		UserAgent: client.UserAgent,
	})
}

// Login 用户名 / 邮箱 + 密码，或邮箱 + 验证码。开启两步验证时返回 mfa_token。
func (uc *PassportUsecase) Login(ctx context.Context, req *v1.PassportLoginRequest) (*v1.PassportLoginResponse, error) {
	if strings.TrimSpace(req.DeviceId) == "" {
		return nil, ErrPassportInvalidArgument
	}
	var (
		u      *gen.PassportUser
		err    error
		method string
	)
	if strings.TrimSpace(req.Code) != "" {
		method = PassportLoginEmailCode
		if !uc.Settings(ctx).EmailLoginEnabled || !uc.EmailEnabled(ctx) {
			return nil, ErrPassportEmailLoginOff
		}
		email := strings.TrimSpace(req.Email)
		if uc.lockedOut("email:" + strings.ToLower(email)) {
			return nil, ErrPassportLocked
		}
		u, err = uc.repo.FindUserByEmail(ctx, email)
		if err != nil || !u.EmailVerified || !u.EmailCodeLogin {
			if err != nil && !gen.IsNotFound(err) {
				return nil, ErrSystem(err)
			}
			bumpFail(uc.loginFails, "email:"+strings.ToLower(email))
			return nil, ErrPassportCodeInvalid
		}
		if err := uc.verifyCode(passportCodeLogin, email, req.Code); err != nil {
			bumpFail(uc.loginFails, "email:"+strings.ToLower(email))
			uc.recordLogin(ctx, u.ID, req.DeviceId, req.Device, method, false, "code_invalid")
			return nil, err
		}
	} else {
		method = PassportLoginPassword
		account := strings.TrimSpace(req.Account)
		if account == "" || req.Password == "" {
			return nil, ErrPassportCredentials
		}
		key := "account:" + strings.ToLower(account)
		if uc.lockedOut(key) {
			return nil, ErrPassportLocked
		}
		u, err = uc.repo.FindUserByUsername(ctx, account)
		if gen.IsNotFound(err) && strings.Contains(account, "@") {
			u, err = uc.repo.FindUserByEmail(ctx, account)
		}
		if err != nil {
			if !gen.IsNotFound(err) {
				return nil, ErrSystem(err)
			}
			bumpFail(uc.loginFails, key)
			return nil, ErrPassportCredentials
		}
		if !auth2.VerifyPassword(req.Password, u.Password) {
			bumpFail(uc.loginFails, key)
			uc.recordLogin(ctx, u.ID, req.DeviceId, req.Device, method, false, "password_invalid")
			return nil, ErrPassportCredentials
		}
		uc.loginFails.Del(key)
	}
	if u.Status != passportuser.StatusActive {
		return nil, ErrPassportDisabled
	}
	if u.TotpSecret != "" && u.TotpEnabledAt != nil {
		token, err := randomToken(32)
		if err != nil {
			return nil, ErrSystem(err)
		}
		uc.mfaChallenges.Set(token, expiring[mfaChallenge]{
			V:   mfaChallenge{UserID: u.ID, DeviceID: req.DeviceId, Device: req.Device, Method: method, Persistent: req.Remember},
			Exp: time.Now().Add(passportMfaTTL),
		})
		return &v1.PassportLoginResponse{MfaRequired: true, MfaToken: token}, nil
	}
	return uc.issue(ctx, u, req.DeviceId, req.Device, method, req.Remember)
}

// LoginMfa 两步验证：验证码或恢复码。输错次数按账号计（见 verifySecondFactorLocked），挑战本身在有效期内可以重试。
func (uc *PassportUsecase) LoginMfa(ctx context.Context, req *v1.PassportLoginMfaRequest) (*v1.PassportLoginResponse, error) {
	ch, ok := uc.mfaChallenges.Get(req.MfaToken)
	if !ok || !ch.alive() {
		return nil, ErrPassportMfaExpired
	}
	u, err := uc.repo.GetUser(ctx, ch.V.UserID)
	if err != nil {
		return nil, ErrPassportMfaExpired
	}
	if u.Status != passportuser.StatusActive {
		return nil, ErrPassportDisabled
	}
	if u, err = uc.checkSecondFactor(ctx, u.ID, req.Code, req.RecoveryCode); err != nil {
		if err == ErrPassportMfaInvalid {
			uc.recordLogin(ctx, ch.V.UserID, ch.V.DeviceID, ch.V.Device, ch.V.Method, false, "mfa_invalid")
		}
		return nil, err
	}
	uc.mfaChallenges.Del(req.MfaToken)
	return uc.issue(ctx, u, ch.V.DeviceID, ch.V.Device, ch.V.Method, ch.V.Persistent)
}

// lockSecondFactor 取得账号的两步验证锁，返回解锁函数。
func (uc *PassportUsecase) lockSecondFactor(userID string) func() {
	v, _ := uc.mfaLocks.LoadOrStore(userID, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// checkSecondFactor 在账号的两步验证锁里校验验证码或恢复码，返回校验后的用户。
func (uc *PassportUsecase) checkSecondFactor(ctx context.Context, userID, code, recovery string) (*gen.PassportUser, error) {
	unlock := uc.lockSecondFactor(userID)
	defer unlock()
	return uc.verifySecondFactorLocked(ctx, userID, code, recovery)
}

// verifySecondFactorLocked 校验身份验证器验证码（拒绝重放）或恢复码（用过即删），调用方已持有账号的两步验证锁。
// 读最新的用户记录；passportLockWindow 内输错满 passportLockThreshold 次就锁到窗口结束，登录、关闭两步验证、
// 重新生成恢复码、高风险自助操作共用这一个计数。
func (uc *PassportUsecase) verifySecondFactorLocked(ctx context.Context, userID, code, recovery string) (*gen.PassportUser, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.TotpSecret == "" || u.TotpEnabledAt == nil {
		return nil, ErrPassportTotpDisabled
	}
	if f, ok := uc.mfaFails.Get(userID); ok && f.N >= passportLockThreshold && time.Since(f.First) < passportLockWindow {
		return nil, ErrPassportLocked
	}
	ok, err := uc.matchSecondFactor(ctx, u, code, recovery)
	if err != nil {
		return nil, err
	}
	if !ok {
		bumpFail(uc.mfaFails, userID)
		return nil, ErrPassportMfaInvalid
	}
	uc.mfaFails.Del(userID)
	return u, nil
}

// matchSecondFactor 验证码或恢复码对不对；对的恢复码当场删掉（u 随之更新）。err 只表示系统错误。
func (uc *PassportUsecase) matchSecondFactor(ctx context.Context, u *gen.PassportUser, code, recovery string) (bool, error) {
	if strings.TrimSpace(code) != "" {
		secret, err := gameBox().Decrypt(u.TotpSecret)
		if err != nil {
			return false, ErrSystem(err)
		}
		step, ok := totp.Verify(secret, code, time.Now(), 1)
		if !ok {
			return false, nil
		}
		if last, used := uc.totpUsed.Get(u.ID); used && step <= last {
			return false, nil
		}
		uc.totpUsed.Set(u.ID, step)
		return true, nil
	}
	recovery = totp.NormalizeRecoveryCode(recovery)
	if recovery == "" {
		return false, nil
	}
	for i, hash := range u.RecoveryCodes {
		if !auth2.VerifyPassword(recovery, hash) {
			continue
		}
		left := append(append([]string{}, u.RecoveryCodes[:i]...), u.RecoveryCodes[i+1:]...)
		saved, err := uc.repo.UpdateUser(ctx, u.ID, PassportUserPatch{RecoveryCodes: ChangeTo(left)})
		if err != nil {
			return false, ErrSystem(err)
		}
		*u = *saved
		return true, nil
	}
	return false, nil
}

func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// sessionTTL 会话有效期：保持登录按设置的天数，否则 1 天。
func (uc *PassportUsecase) sessionTTL(ctx context.Context, persistent bool) time.Duration {
	if !persistent {
		return passportShortSession
	}
	return time.Duration(uc.Settings(ctx).SessionDays) * 24 * time.Hour
}

// issue 创建会话并签发令牌；记录登录、新设备提醒。
func (uc *PassportUsecase) issue(ctx context.Context, u *gen.PassportUser, deviceID, device, method string, persistent bool) (*v1.PassportLoginResponse, error) {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		deviceID = uuid.NewString()
	}
	device = strings.TrimSpace(device)
	if len([]rune(device)) > 120 {
		device = string([]rune(device)[:120])
	}
	accessNoise, err := passporttoken.NewNoise()
	if err != nil {
		return nil, ErrSystem(err)
	}
	refreshNoise, err := passporttoken.NewNoise()
	if err != nil {
		return nil, ErrSystem(err)
	}
	client := PassportClientOf(ctx)
	anyLogin, sameDevice, historyErr := uc.repo.LoginHistory(ctx, u.ID, deviceID)
	now := time.Now()
	sess, err := uc.repo.CreateSession(ctx, &gen.PassportSession{
		ID:           uuid.NewString(),
		UserID:       u.ID,
		DeviceID:     deviceID,
		Device:       device,
		UserAgent:    client.UserAgent,
		LoginMethod:  method,
		IP:           client.IP,
		LastIP:       client.IP,
		LastActiveAt: &now,
		AccessNoise:  accessNoise,
		RefreshNoise: refreshNoise,
		Persistent:   persistent,
		ExpiresAt:    now.Add(uc.sessionTTL(ctx, persistent)),
	})
	if err != nil {
		return nil, ErrSystem(err)
	}
	uc.recordLogin(ctx, u.ID, deviceID, device, method, true, "")
	if historyErr == nil && anyLogin && !sameDevice {
		uc.notify(ctx, u.ID, PassportMsgLoginNewDevice, "", map[string]string{
			"device":      device,
			"device_type": DeviceType(client.UserAgent, device),
			"platform":    Platform(client.UserAgent),
			"ip":          client.IP,
			"ip_scope":    IPScope(client.IP),
			"method":      method,
		})
	}
	if _, err := uc.repo.UpdateUser(ctx, u.ID, PassportUserPatch{
		LastLoginAt:     ChangeTo(&now),
		LastLoginIP:     ChangeTo(client.IP),
		LastLoginDevice: ChangeTo(passportFirst(device, Platform(client.UserAgent))),
	}); err != nil {
		uc.log.Warnf("touch passport last login: %v", err)
	}
	return uc.tokens(sess)
}

func passportFirst(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (uc *PassportUsecase) tokens(sess *gen.PassportSession) (*v1.PassportLoginResponse, error) {
	access, err := passporttoken.Sign(auth2.AuthSecretKey, sess.UserID, sess.ID, sess.DeviceID, passporttoken.KindAccess, sess.AccessNoise, PassportAccessTTL)
	if err != nil {
		return nil, ErrSystem(err)
	}
	refreshTTL := time.Until(sess.ExpiresAt)
	if refreshTTL <= 0 {
		return nil, ErrPassportUnauthorized
	}
	refresh, err := passporttoken.Sign(auth2.AuthSecretKey, sess.UserID, sess.ID, sess.DeviceID, passporttoken.KindRefresh, sess.RefreshNoise, refreshTTL)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.PassportLoginResponse{AccessToken: access, RefreshToken: refresh, ExpiresIn: int64(PassportAccessTTL.Seconds())}, nil
}

// Refresh 用刷新令牌续期同一会话（两份噪声都换新，旧令牌立即失效）。
func (uc *PassportUsecase) Refresh(ctx context.Context, token string) (*v1.PassportLoginResponse, error) {
	claims, err := passporttoken.Parse(auth2.AuthSecretKey, strings.TrimSpace(token))
	if err != nil || claims.Kind != passporttoken.KindRefresh {
		return nil, ErrPassportUnauthorized
	}
	sess, err := uc.repo.GetSession(ctx, claims.SessionID)
	if err != nil || sess.UserID != claims.UserID || sess.DeviceID != claims.DeviceID ||
		sess.RefreshNoise == "" || sess.RefreshNoise != claims.Noise || time.Now().After(sess.ExpiresAt) {
		return nil, ErrPassportUnauthorized
	}
	u, err := uc.repo.GetUser(ctx, sess.UserID)
	if err != nil || u.Status != passportuser.StatusActive {
		return nil, ErrPassportUnauthorized
	}
	accessNoise, err := passporttoken.NewNoise()
	if err != nil {
		return nil, ErrSystem(err)
	}
	refreshNoise, err := passporttoken.NewNoise()
	if err != nil {
		return nil, ErrSystem(err)
	}
	sess, err = uc.repo.RotateSession(ctx, sess.ID, accessNoise, refreshNoise, time.Now().Add(uc.sessionTTL(ctx, sess.Persistent)))
	if err != nil {
		return nil, ErrSystem(err)
	}
	return uc.tokens(sess)
}

// Authenticate 校验访问令牌：签名与声明、会话噪声、账号状态（通行证 server 的鉴权过滤器调用）。
func (uc *PassportUsecase) Authenticate(ctx context.Context, token string) (*passporttoken.Claims, error) {
	claims, err := passporttoken.Parse(auth2.AuthSecretKey, token)
	if err != nil || claims.Kind != passporttoken.KindAccess {
		return nil, ErrPassportUnauthorized
	}
	sess, err := uc.repo.GetSession(ctx, claims.SessionID)
	if err != nil || sess.UserID != claims.UserID || sess.DeviceID != claims.DeviceID ||
		sess.AccessNoise == "" || sess.AccessNoise != claims.Noise || time.Now().After(sess.ExpiresAt) {
		return nil, ErrPassportUnauthorized
	}
	u, err := uc.repo.GetUser(ctx, claims.UserID)
	if err != nil || u.Status != passportuser.StatusActive {
		return nil, ErrPassportUnauthorized
	}
	uc.repo.TouchSession(ctx, sess.ID, PassportClientOf(ctx).IP)
	return claims, nil
}

// Logout 退出当前会话。
func (uc *PassportUsecase) Logout(ctx context.Context, c *passporttoken.Claims) error {
	if err := uc.repo.DeleteSession(ctx, c.UserID, c.SessionID); err != nil && !gen.IsNotFound(err) {
		return ErrSystem(err)
	}
	return nil
}

// ResetPassword 用邮箱验证码重设密码，全部设备下线。
func (uc *PassportUsecase) ResetPassword(ctx context.Context, req *v1.PassportResetPasswordRequest) error {
	email, err := normalizeEmail(req.Email)
	if err != nil {
		return err
	}
	if err := validPassportPassword(req.Password); err != nil {
		return err
	}
	// 先校验验证码：邮箱没注册、没验证、已停用时和验证码不对回一样的错（这样的邮箱收不到验证码）
	u, err := uc.repo.FindUserByEmail(ctx, email)
	if err != nil && !gen.IsNotFound(err) {
		return ErrSystem(err)
	}
	if err := uc.verifyCode(passportCodeReset, email, req.Code); err != nil || u == nil || !u.EmailVerified {
		return ErrPassportCodeInvalid
	}
	if u.Status != passportuser.StatusActive {
		return ErrPassportDisabled
	}
	hash, err := auth2.HashPassword(req.Password)
	if err != nil {
		return ErrSystem(err)
	}
	now := time.Now()
	if _, err := uc.repo.UpdateUser(ctx, u.ID, PassportUserPatch{Password: ChangeTo(hash), PasswordUpdatedAt: ChangeTo(&now)}); err != nil {
		return ErrSystem(err)
	}
	if err := uc.repo.DeleteSessions(ctx, u.ID, ""); err != nil {
		return ErrSystem(err)
	}
	client := PassportClientOf(ctx)
	uc.notify(ctx, u.ID, PassportMsgPasswordReset, "", map[string]string{"ip": client.IP, "ip_scope": IPScope(client.IP)})
	return nil
}

// notify 写一条消息；失败只记日志。
func (uc *PassportUsecase) notify(ctx context.Context, userID, kind, serverID string, params map[string]string) {
	passportNotify(ctx, uc.repo, uc.log, userID, kind, serverID, params)
}

// passportNotify 给通行证用户写一条消息（玩家端与后台的操作都会通知玩家）；失败只记日志。
func passportNotify(ctx context.Context, repo PassportRepo, logger *log.Helper, userID, kind, serverID string, params map[string]string) {
	if userID == "" {
		return
	}
	if params == nil {
		params = map[string]string{}
	}
	if err := repo.AddMessages(context.WithoutCancel(ctx), []*gen.PassportMessage{{
		ID:       NewMessageID(),
		UserID:   userID,
		Kind:     kind,
		ServerID: serverID,
		Params:   params,
	}}); err != nil {
		logger.Warnf("add passport message: %v", err)
	}
}

// 客户端浏览器授权：客户端不接触通行证的账号、密码或任何登录方式，只经浏览器取得通行证会话。
//
//  1. 客户端 POST /api/v1/auth/client 发起（不用登录），声明所属的游戏（Momoko 启动器本身为空）、已选好的服务器与是否请玩家核对
//     user_code，拿到 device_code（只给客户端）与 user_code（XXXX-XXXX）；
//  2. 玩家在浏览器里登录通行证网页，在授权页（/authorize?code=）授权或拒绝；声明了游戏而没选服务器时，玩家在这里从自己能玩的
//     这款游戏的服务器里选一台；
//  3. 客户端每 interval 秒用 device_code 领取（POST /api/v1/auth/client/token）：授权后为授权的用户建立这台设备的会话，
//     与登录相同的会话、令牌与登录记录（登录方式 client），并回授权的服务器；device_code 随即作废。
//
// 待授权的请求与登录挑战、邮箱验证码一样只放在进程内存里，600 秒后失效；device_code 只存 SHA-256。

const (
	clientAuthTTL      = 10 * time.Minute
	clientAuthInterval = 2 * time.Second
	// clientAuthSlowStep 轮询过快时间隔增加的秒数（客户端收到 SLOW_DOWN 后同样加 2 秒）。
	clientAuthSlowStep = 2 * time.Second
	// clientAuthPollSlack 判断轮询过快时容忍的网络抖动。
	clientAuthPollSlack = 500 * time.Millisecond
	// clientAuthRateLimit / clientAuthRateWindow 同一 IP 发起授权的上限。
	clientAuthRateLimit  = 30
	clientAuthRateWindow = 10 * time.Minute
	// clientAuthMissLimit 授权页输错 user_code 的次数上限（窗口同登录失败锁定）。
	clientAuthMissLimit = 10

	userCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ"
	userCodeLen      = 8
)

// 授权请求的状态。
const (
	clientAuthPending  = "pending"
	clientAuthApproved = "approved"
	clientAuthDenied   = "denied"
)

// clientAuth 一个待领取的客户端授权请求。
type clientAuth struct {
	// Game 客户端所属的游戏（Momoko 启动器为空）；ServerID 客户端选好或玩家授权时选的服务器
	Game       string
	ServerID   string
	VerifyCode bool
	DeviceID   string
	Device     string
	UserCode   string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	// Interval 当前要求的轮询间隔；LastPoll 上一次领取的时间
	Interval time.Duration
	LastPoll time.Time
	State    string
	// UserID 授权的通行证用户
	UserID string
}

func clientAuthKey(deviceCode string) string {
	sum := sha256.Sum256([]byte(deviceCode))
	return hex.EncodeToString(sum[:])
}

// newUserCode 8 个字符，字母表 BCDFGHJKLMNPQRSTVWXZ（拒绝采样，均匀分布）。
func newUserCode() (string, error) {
	out := make([]byte, 0, userCodeLen)
	buf := make([]byte, 16)
	limit := byte(256 - 256%len(userCodeAlphabet))
	for len(out) < userCodeLen {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if b < limit && len(out) < userCodeLen {
				out = append(out, userCodeAlphabet[int(b)%len(userCodeAlphabet)])
			}
		}
	}
	return string(out), nil
}

// formatUserCode XXXXXXXX → XXXX-XXXX。
func formatUserCode(code string) string {
	return code[:4] + "-" + code[4:]
}

// normalizeUserCode 玩家输入的 user_code：不区分大小写，去掉横线与空白；格式不对时为空串。
func normalizeUserCode(input string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(input) {
		if r == '-' || r == ' ' || r == '\t' {
			continue
		}
		if !strings.ContainsRune(userCodeAlphabet, r) {
			return ""
		}
		b.WriteRune(r)
	}
	if b.Len() != userCodeLen {
		return ""
	}
	return b.String()
}

// StartClientAuth 客户端发起浏览器授权：回给客户端领取用的 device_code 与玩家在授权页核对的 user_code。
func (uc *PassportUsecase) StartClientAuth(ctx context.Context, req *v1.StartPassportClientAuthRequest) (*v1.StartPassportClientAuthResponse, error) {
	game := strings.TrimSpace(req.Game)
	serverID := strings.TrimSpace(req.ServerId)
	deviceID := strings.TrimSpace(req.DeviceId)
	device := strings.TrimSpace(req.Device)
	if deviceID == "" || len(deviceID) > 128 {
		return nil, ErrPassportInvalidArgument
	}
	if game == "" && serverID != "" {
		return nil, ErrPassportInvalidArgument
	}
	if game != "" {
		if a, ok := GameAdapterByID(game); !ok || !a.ClientLaunch() {
			return nil, ErrPassportInvalidArgument
		}
	}
	if serverID != "" {
		s, err := uc.launchServer(ctx, serverID)
		if err != nil {
			return nil, err
		}
		if s.Game != game {
			return nil, ErrPassportInvalidArgument
		}
	}
	if len([]rune(device)) > 120 {
		device = string([]rune(device)[:120])
	}
	now := time.Now()
	if !uc.clientAuthRate.allow(PassportClientOf(ctx).IP, now) {
		return nil, ErrPassportTooManyRequests
	}
	deviceCode, err := randomToken(32)
	if err != nil {
		return nil, ErrSystem(err)
	}
	key := clientAuthKey(deviceCode)

	uc.clientAuthMu.Lock()
	defer uc.clientAuthMu.Unlock()
	code := ""
	for attempt := 0; attempt < 5 && code == ""; attempt++ {
		next, err := newUserCode()
		if err != nil {
			return nil, ErrSystem(err)
		}
		if _, taken := uc.pendingClientAuthLocked(next, now); !taken {
			code = next
		}
	}
	if code == "" {
		return nil, ErrPassportTooManyRequests
	}
	uc.clientAuths.Set(key, &clientAuth{
		Game:       game,
		ServerID:   serverID,
		VerifyCode: req.VerifyCode,
		DeviceID:   deviceID,
		Device:     device,
		UserCode:   code,
		CreatedAt:  now,
		ExpiresAt:  now.Add(clientAuthTTL),
		Interval:   clientAuthInterval,
		State:      clientAuthPending,
	})
	uc.clientAuthCodes.Set(code, key)
	return &v1.StartPassportClientAuthResponse{
		DeviceCode: deviceCode,
		UserCode:   formatUserCode(code),
		Interval:   int32(clientAuthInterval / time.Second),
		ExpiresIn:  int32(clientAuthTTL / time.Second),
	}, nil
}

// pendingClientAuthLocked 还在等待授权的请求（调用方持有 clientAuthMu）。
func (uc *PassportUsecase) pendingClientAuthLocked(code string, now time.Time) (*clientAuth, bool) {
	key, ok := uc.clientAuthCodes.Get(code)
	if !ok {
		return nil, false
	}
	a, ok := uc.clientAuths.Get(key)
	if !ok || a.State != clientAuthPending || !now.Before(a.ExpiresAt) {
		return nil, false
	}
	return a, true
}

// findClientAuthLocked 授权页按玩家输入的 user_code 找待授权的请求；输错的次数按用户计，太多时 429（调用方持有 clientAuthMu）。
func (uc *PassportUsecase) findClientAuthLocked(userID, input string, now time.Time) (*clientAuth, error) {
	if f, ok := uc.clientAuthMisses.Get(userID); ok && f.N >= clientAuthMissLimit && time.Since(f.First) < passportLockWindow {
		return nil, ErrPassportTooManyRequests
	}
	if code := normalizeUserCode(input); code != "" {
		if a, ok := uc.pendingClientAuthLocked(code, now); ok {
			return a, nil
		}
	}
	bumpFail(uc.clientAuthMisses, userID)
	return nil, ErrPassportAuthNotFound
}

// GetClientAuth 授权页显示的请求信息：客户端选好的服务器，或要玩家选时这款游戏里玩家能玩的服务器。
func (uc *PassportUsecase) GetClientAuth(ctx context.Context, userID, userCode string) (*v1.PassportClientAuth, error) {
	uc.clientAuthMu.Lock()
	a, err := uc.findClientAuthLocked(userID, userCode, time.Now())
	var view clientAuth
	if err == nil {
		view = *a
	}
	uc.clientAuthMu.Unlock()
	if err != nil {
		return nil, err
	}
	out := &v1.PassportClientAuth{
		Game:       view.Game,
		Device:     view.Device,
		UserCode:   formatUserCode(view.UserCode),
		CreateTime: timestamppb.New(view.CreatedAt),
		ExpireTime: timestamppb.New(view.ExpiresAt),
		VerifyCode: view.VerifyCode,
	}
	switch {
	case view.ServerID != "":
		s, err := uc.launchServer(ctx, view.ServerID)
		if err != nil {
			return nil, err
		}
		out.Server = uc.Servers().Brief(ctx, s)
	case view.Game != "":
		all, err := uc.LaunchServers(ctx, userID)
		if err != nil {
			return nil, err
		}
		for _, s := range all.Servers {
			if s.Server.GetGame() == view.Game {
				out.Choices = append(out.Choices, s)
			}
		}
	}
	return out, nil
}

// clientAuthServer 授权时玩家选的服务器：这个请求要玩家选时，须是这款游戏里玩家能用、能启动的服务器；不用选时为空串。
func (uc *PassportUsecase) clientAuthServer(ctx context.Context, userID string, a *clientAuth, serverID string) (string, error) {
	if a.Game == "" || a.ServerID != "" {
		return "", nil
	}
	s, err := uc.launchServer(ctx, serverID)
	if err != nil {
		return "", err
	}
	if s.Game != a.Game {
		return "", ErrPassportServerNotFound
	}
	if err := uc.requireLaunch(ctx, userID, s); err != nil {
		return "", err
	}
	if !launchReady(s) {
		return "", ErrPassportGameUnavailable
	}
	return s.ID, nil
}

// requireLaunch 用户能用这台服务器启动：封禁中为 ErrPassportLaunchBanned，没加入为 ErrPassportLaunchNoAccess。
func (uc *PassportUsecase) requireLaunch(ctx context.Context, userID string, s *gen.GameServer) error {
	g, err := grantOf(ctx, uc.repo, userID, s.ID)
	if err != nil {
		return err
	}
	p, err := playOf(ctx, uc.repo, userID, s.ID)
	if err != nil {
		return err
	}
	switch passportAccessOf(s, g, p, time.Now()) {
	case passportAccessBanned:
		return ErrPassportLaunchBanned
	case passportAccessNone:
		return ErrPassportLaunchNoAccess
	}
	return nil
}

// ApproveClientAuth 当前登录的用户授权这个客户端：停用的账号、登录失败锁定中的账号不能授权；要玩家选服务器时 serverID 是选的服务器。
func (uc *PassportUsecase) ApproveClientAuth(ctx context.Context, userID, userCode, serverID string) error {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return err
	}
	if u.Status != passportuser.StatusActive {
		return ErrPassportDisabled
	}
	if uc.lockedOut("account:"+strings.ToLower(u.Username)) || (u.Email != "" && uc.lockedOut("email:"+strings.ToLower(u.Email))) {
		return ErrPassportLocked
	}
	uc.clientAuthMu.Lock()
	a, err := uc.findClientAuthLocked(userID, userCode, time.Now())
	var pending clientAuth
	if err == nil {
		pending = *a
	}
	uc.clientAuthMu.Unlock()
	if err != nil {
		return err
	}
	chosen, err := uc.clientAuthServer(ctx, userID, &pending, strings.TrimSpace(serverID))
	if err != nil {
		return err
	}
	uc.clientAuthMu.Lock()
	defer uc.clientAuthMu.Unlock()
	a, err = uc.findClientAuthLocked(userID, userCode, time.Now())
	if err != nil {
		return err
	}
	if chosen != "" {
		a.ServerID = chosen
	}
	a.State, a.UserID = clientAuthApproved, userID
	return nil
}

// DenyClientAuth 当前登录的用户拒绝这个客户端。
func (uc *PassportUsecase) DenyClientAuth(ctx context.Context, userID, userCode string) error {
	uc.clientAuthMu.Lock()
	defer uc.clientAuthMu.Unlock()
	a, err := uc.findClientAuthLocked(userID, userCode, time.Now())
	if err != nil {
		return err
	}
	a.State = clientAuthDenied
	return nil
}

// dropClientAuthLocked 作废一个请求（调用方持有 clientAuthMu）。
func (uc *PassportUsecase) dropClientAuthLocked(key string, a *clientAuth) {
	uc.clientAuths.Del(key)
	if current, ok := uc.clientAuthCodes.Get(a.UserCode); ok && current == key {
		uc.clientAuthCodes.Del(a.UserCode)
	}
}

// ClaimClientAuth 客户端领取会话：还没授权 PENDING、轮询过快 SLOW_DOWN（间隔加 2 秒）、拒绝 DENIED（随即作废）、
// 过期 / 已领取 / 不存在 EXPIRED；授权后为授权的用户建立这台设备的会话（与登录相同），只能领取一次。
func (uc *PassportUsecase) ClaimClientAuth(ctx context.Context, deviceCode string) (*v1.PassportClientToken, error) {
	deviceCode = strings.TrimSpace(deviceCode)
	if deviceCode == "" {
		return nil, ErrPassportAuthExpired
	}
	key := clientAuthKey(deviceCode)
	now := time.Now()

	uc.clientAuthMu.Lock()
	a, ok := uc.clientAuths.Get(key)
	if !ok || !now.Before(a.ExpiresAt) {
		if ok {
			uc.dropClientAuthLocked(key, a)
		}
		uc.clientAuthMu.Unlock()
		return nil, ErrPassportAuthExpired
	}
	switch a.State {
	case clientAuthDenied:
		uc.dropClientAuthLocked(key, a)
		uc.clientAuthMu.Unlock()
		return nil, ErrPassportAuthDenied
	case clientAuthPending:
		tooFast := !a.LastPoll.IsZero() && now.Sub(a.LastPoll) < a.Interval-clientAuthPollSlack
		a.LastPoll = now
		if tooFast {
			a.Interval += clientAuthSlowStep
			uc.clientAuthMu.Unlock()
			return nil, ErrPassportAuthSlowDown
		}
		uc.clientAuthMu.Unlock()
		return nil, ErrPassportAuthPending
	}
	claimed := *a
	uc.dropClientAuthLocked(key, a)
	uc.clientAuthMu.Unlock()

	u, err := uc.repo.GetUser(ctx, claimed.UserID)
	if err != nil && !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}
	if err != nil || u.Status != passportuser.StatusActive {
		return nil, ErrPassportAuthDenied
	}
	tokens, err := uc.issue(ctx, u, claimed.DeviceID, claimed.Device, PassportLoginClient, true)
	if err != nil {
		return nil, err
	}
	return &v1.PassportClientToken{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresIn:    tokens.ExpiresIn,
		ServerId:     claimed.ServerID,
	}, nil
}

// 客户端日志上传（用户端）：玩家的客户端（启动器、安卓 Hook）凭通行证访问令牌把运行日志传到通行证
// （PassportService.UploadPassportClientLog），日志属于上传它的通行证用户，与游戏服务器无关。
const (
	// ClientLogKeep 每个通行证用户在每个游戏保留的日志份数。
	ClientLogKeep = 5
	// ClientLogMaxContent 日志原文的大小上限。
	ClientLogMaxContent = 32 << 20

	clientLogRateLimit  = 30
	clientLogRateWindow = time.Hour

	clientLogMaxSummary       = 512
	clientLogMaxNote          = 500
	clientLogMaxDevice        = 200
	clientLogMaxClientVersion = 64
)

// clientLogReasons 上传原因：exception 异常、crash 崩溃、fatal 初始化失败由客户端自动上传，manual 是玩家手动上传。
var clientLogReasons = map[string]bool{
	"exception": true,
	"crash":     true,
	"fatal":     true,
	"manual":    true,
}

var (
	ErrClientLogInvalid     = passportErr("PASSPORT_CLIENT_LOG_INVALID")
	ErrClientLogTooLarge    = passportErr("PASSPORT_CLIENT_LOG_TOO_LARGE")
	ErrClientLogRateLimited = passportErr("PASSPORT_CLIENT_LOG_RATE_LIMITED")
)

// PassportClientLogRepo 用户端写入客户端日志。
type PassportClientLogRepo interface {
	// Create 写入一份日志，并只保留这个通行证用户在这个游戏最新的 keep 份（更早的在同一事务里删除）。
	Create(ctx context.Context, l *gen.ClientLog, keep int) (*gen.ClientLog, error)
}

// ClientLogUpload 一份上传的日志（请求体解压、解码后的内容）。
type ClientLogUpload struct {
	Game          string
	ServerID      string
	Reason        string
	Summary       string
	Note          string
	Device        string
	ClientVersion string
	// OccurredAt 客户端记录日志的时间（Unix 毫秒；0 为上传时间）
	OccurredAt int64
	Content    string
}

// UploadClientLog 保存通行证用户上传的一份日志：游戏须是已有的游戏，服务器（选了时）须是这个游戏的服务器；
// 每个通行证用户每小时最多 30 份，每个游戏只保留最新 5 份。
func (uc *PassportUsecase) UploadClientLog(ctx context.Context, userID string, in ClientLogUpload) (*gen.ClientLog, error) {
	game := strings.TrimSpace(in.Game)
	serverID := strings.TrimSpace(in.ServerID)
	if _, ok := GameAdapterByID(game); !ok {
		return nil, ErrClientLogInvalid
	}
	if serverID != "" {
		s, err := uc.servers.Get(ctx, serverID)
		if err == ErrGameServerNotFound {
			return nil, ErrClientLogInvalid
		}
		if err != nil {
			return nil, err
		}
		if s.Game != game {
			return nil, ErrClientLogInvalid
		}
	}
	reason := strings.TrimSpace(in.Reason)
	summary, ok1 := clientLogText(in.Summary, clientLogMaxSummary)
	note, ok2 := clientLogText(in.Note, clientLogMaxNote)
	device, ok3 := clientLogText(in.Device, clientLogMaxDevice)
	version, ok4 := clientLogText(in.ClientVersion, clientLogMaxClientVersion)
	if !clientLogReasons[reason] || !ok1 || !ok2 || !ok3 || !ok4 || in.OccurredAt < 0 || strings.TrimSpace(in.Content) == "" {
		return nil, ErrClientLogInvalid
	}
	if len(in.Content) > ClientLogMaxContent {
		return nil, ErrClientLogTooLarge
	}
	now := time.Now()
	if !uc.clientLogRate.allow(userID, now) {
		return nil, ErrClientLogRateLimited
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(in.Content)); err != nil {
		return nil, ErrSystem(err)
	}
	if err := zw.Close(); err != nil {
		return nil, ErrSystem(err)
	}
	occurred := now
	if in.OccurredAt > 0 {
		occurred = time.UnixMilli(in.OccurredAt)
	}
	saved, err := uc.clientLogs.Create(ctx, &gen.ClientLog{
		ID:            uuid.NewString(),
		UserID:        userID,
		Game:          game,
		ServerID:      serverID,
		Reason:        reason,
		Summary:       summary,
		Note:          note,
		Device:        device,
		ClientVersion: version,
		Size:          len(in.Content),
		Content:       buf.Bytes(),
		OccurredAt:    occurred,
		CreatedAt:     now,
	}, ClientLogKeep)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return saved, nil
}

// clientLogText 去掉首尾空白并检查长度（按字符数）。
func clientLogText(v string, max int) (string, bool) {
	v = strings.TrimSpace(v)
	return v, utf8.RuneCountInString(v) <= max
}

func riskNeedsTotp(risk string) bool { return risk == mgp.RiskHigh || risk == mgp.RiskDanger }

// selfServiceOps 服务器所属游戏可以开放给玩家自助的操作（目标是玩家自己的号）。
func selfServiceOps(s *gen.GameServer) ([]mgp.Operation, mgp.Game, error) {
	g, ok := games.Of(s.Game)
	if !ok {
		return nil, nil, ErrGmGameUnsupported
	}
	var out []mgp.Operation
	for _, op := range g.Operations() {
		if op.SelfService {
			op.Target = mgp.TargetPlayer
			out = append(out, op)
		}
	}
	return out, g, nil
}

// SelfService 已开放的自助操作（游戏允许、管理员开放了的）与我的使用情况。
func (uc *PassportUsecase) SelfService(ctx context.Context, userID, serverID string) (*v1.ListPassportSelfServiceResponse, error) {
	s, _, err := uc.requireGame(ctx, userID, serverID)
	if err != nil {
		return nil, err
	}
	ops, _, err := selfServiceOps(s)
	if err != nil {
		return nil, err
	}
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows, err := uc.records.ListSelfService(ctx, serverID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	policies := map[string]*gen.GmSelfService{}
	for _, r := range rows {
		policies[r.Command] = r
	}
	totpOn := u.TotpSecret != "" && u.TotpEnabledAt != nil
	now := time.Now()
	out := &v1.ListPassportSelfServiceResponse{}
	for _, op := range ops {
		p, ok := policies[op.ID]
		if !ok || !p.Enabled {
			continue
		}
		item := &v1.PassportSelfService{
			Command:      op.ID,
			Title:        op.Title,
			Group:        op.Group,
			Risk:         op.Risk,
			Target:       op.Target,
			Limit:        int32(p.UseLimit),
			PeriodDays:   int32(p.PeriodDays),
			NeedApproval: p.NeedApproval,
			PlayerNote:   p.PlayerNote,
			Remaining:    -1,
			NeedTotp:     totpOn && riskNeedsTotp(op.Risk),
		}
		start, resets := uc.servers.PeriodWindow(s, p.PeriodDays, now)
		if n, err := uc.records.CountUses(ctx, serverID, userID, op.ID, start); err == nil {
			item.Used = int32(n)
			if p.UseLimit > 0 {
				item.Remaining = int32(max(p.UseLimit-n, 0))
				if resets != nil {
					item.ResetsAt = timestamppb.New(*resets)
				}
			}
		}
		if last, err := uc.records.LastUse(ctx, serverID, userID, op.ID); err == nil && last != nil {
			item.LastUsedAt = timestamppb.New(last.CreateTime)
			item.LastStatus = string(last.Status)
			item.HasPending = last.Status == "pending"
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// passportActor 执行操作的玩家（写进 GM 记录）。
type passportActor struct {
	UserID   string
	Name     string
	IP       string
	Platform string
}

// selfTarget 自助操作的目标：当前用户在服务器上的号。
type selfTarget struct {
	Server   *gen.GameServer
	PID      string
	Nickname string
}

// selfServiceActor 当前用户与他在服务器上的号（要能用这台服务器、进过游戏）；高风险操作在开启了两步验证时校验验证码。
func (uc *PassportUsecase) selfServiceActor(ctx context.Context, userID, serverID, risk, totpCode string) (passportActor, selfTarget, error) {
	s, pid, nickname, err := uc.playerOf(ctx, userID, serverID)
	if err != nil {
		return passportActor{}, selfTarget{}, err
	}
	u, err := uc.user(ctx, userID)
	if err != nil {
		return passportActor{}, selfTarget{}, err
	}
	if riskNeedsTotp(risk) && u.TotpSecret != "" && u.TotpEnabledAt != nil {
		if strings.TrimSpace(totpCode) == "" {
			return passportActor{}, selfTarget{}, ErrPassportTotpRequired
		}
		if _, err := uc.checkSecondFactor(ctx, u.ID, totpCode, ""); err != nil {
			return passportActor{}, selfTarget{}, err
		}
	}
	client := PassportClientOf(ctx)
	return passportActor{
		UserID:   u.ID,
		Name:     displayName(u),
		IP:       client.IP,
		Platform: Platform(client.UserAgent),
	}, selfTarget{Server: s, PID: pid, Nickname: nickname}, nil
}

// selfServiceReason 玩家写给管理员的申请理由（最多 200 字）。
func selfServiceReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if r := []rune(reason); len(r) > 200 {
		reason = string(r[:200])
	}
	return reason
}

// RunSelfService 玩家执行开放给自己的操作（目标为自己在这台服务器上的号；参数与管理端相同，审批时按它重放）：
// 检查开放状态、本周期的次数（每 N 天，服务器时区 0 点刷新；或永久不刷新）与待审批；需要审批时只写一条待审批的 GM 记录
// （返回的内容为空），否则写记录并调用游戏服务端。
func (uc *PassportUsecase) RunSelfService(ctx context.Context, userID, serverID, command string, params json.RawMessage, reason, totpCode string) (*gen.GmExecution, proto.Message, error) {
	s, err := uc.usableServer(ctx, serverID)
	if err != nil {
		return nil, nil, err
	}
	ops, g, err := selfServiceOps(s)
	if err != nil {
		return nil, nil, err
	}
	op, ok := mgp.FindOperation(ops, command)
	if !ok {
		return nil, nil, ErrPassportSelfServiceClosed
	}
	actor, target, err := uc.selfServiceActor(ctx, userID, serverID, op.Risk, totpCode)
	if err != nil {
		return nil, nil, err
	}
	client, err := uc.servers.Client(s)
	if err != nil {
		return nil, nil, err
	}
	call, err := g.Prepare(client, command, params)
	if err != nil {
		return nil, nil, ErrPassportInvalidArgument
	}
	lock, _ := uc.selfServiceLocks.LoadOrStore(s.ID+"\x00"+actor.UserID+"\x00"+op.ID, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	policy, err := uc.records.GetSelfService(ctx, s.ID, op.ID)
	if err != nil || policy == nil || !policy.Enabled {
		return nil, nil, ErrPassportSelfServiceClosed
	}
	now := time.Now()
	if policy.UseLimit > 0 {
		start, _ := uc.servers.PeriodWindow(s, policy.PeriodDays, now)
		n, err := uc.records.CountUses(ctx, s.ID, actor.UserID, op.ID, start)
		if err != nil {
			return nil, nil, ErrSystem(err)
		}
		if n >= policy.UseLimit {
			return nil, nil, ErrPassportSelfServiceLimit
		}
	}
	if last, err := uc.records.LastUse(ctx, s.ID, actor.UserID, op.ID); err == nil && last != nil && last.Status == "pending" {
		return nil, nil, ErrPassportSelfServicePending
	}
	e := newPlayerRecord(s, op, actor, target.PID, target.Nickname, params, selfServiceReason(reason), nil, "self-service")
	if policy.NeedApproval {
		e.Status = "pending"
		if e, err = uc.records.CreateExecution(ctx, e); err != nil {
			return nil, nil, ErrSystem(err)
		}
		return e, nil, nil
	}
	e.Status = "running"
	if e, err = uc.records.CreateExecution(ctx, e); err != nil {
		return nil, nil, ErrSystem(err)
	}
	e, result := uc.runPlayerRecord(ctx, e, target.Nickname, call)
	return e, result, nil
}

// newPlayerRecord 玩家执行的一条 GM 记录（目标为 pid；记录格式与管理端执行的相同，管理员在 GM 记录里查看与审批）。
func newPlayerRecord(s *gen.GameServer, op mgp.Operation, actor passportActor, pid, name string, params json.RawMessage, reason string, summary map[string]string, source string) *gen.GmExecution {
	if len(params) == 0 {
		params = json.RawMessage("{}")
	}
	return &gen.GmExecution{
		ID:           uuid.NewString(),
		ServerID:     s.ID,
		Command:      op.ID,
		CommandTitle: op.Title,
		CommandGroup: op.Group,
		Risk:         op.Risk,
		TargetKind:   op.Target,
		ActorID:      actor.UserID,
		ActorName:    actor.Name,
		ActorKind:    entgmexecution.ActorKindPlayer,
		Channel:      entgmexecution.ChannelPassport,
		ClientIP:     actor.IP,
		Platform:     actor.Platform,
		Targets:      []entschema.GmTarget{{PID: pid, Name: name}},
		TargetPids:   []string{pid},
		Params:       string(params),
		Summary:      summary,
		Reason:       reason,
		RequestID:    "momoko-" + uuid.NewString(),
		Source:       source,
	}
}

// runPlayerRecord 调用游戏服务端并把结果写回记录。幂等键为记录的 requestId 加上 pid，网络重试不会重复执行。
func (uc *PassportUsecase) runPlayerRecord(ctx context.Context, e *gen.GmExecution, name string, call mgp.OperationCall) (*gen.GmExecution, proto.Message) {
	pid := e.TargetPids[0]
	start := time.Now()
	o := entschema.GmOutcome{PID: pid, Name: name, Status: "success"}
	result, err := call(ctx, pid, mgp.OperationOptions{Operator: e.ActorName, IdempotencyKey: e.RequestID + ":" + pid})
	if err == nil {
		o.Data, err = protojson.Marshal(result)
	}
	if err != nil {
		result, o.Status, o.Data = nil, "failed", nil
		var me *mgp.Error
		if errors.As(err, &me) {
			o.Code, o.Message = me.Code, me.Message
		} else {
			o.Code, o.Message = "INTERNAL", err.Error()
		}
	}
	now := time.Now()
	e.DurationMs, e.FinishedAt = int(now.Sub(start).Milliseconds()), &now
	if o.Status == "success" {
		e.Status, e.SuccessCount, e.FailedCount = "success", 1, 0
	} else {
		e.Status, e.SuccessCount, e.FailedCount = "failed", 0, 1
		e.ErrorCode, e.ErrorMessage = o.Code, o.Message
	}
	raw, _ := json.Marshal([]entschema.GmOutcome{o})
	e.Result = string(raw)
	saved, err := uc.records.SaveExecution(context.WithoutCancel(ctx), e)
	if err != nil {
		uc.log.Errorf("save gm execution %s: %v", e.ID, err)
		saved = e
	}
	return saved, result
}

// outcomeData 记录中某个玩家的结果（JSON 文本）。
func outcomeData(e *gen.GmExecution, pid string) string {
	for _, o := range entschema.ParseGmOutcomes(e.Result) {
		if o.PID == pid {
			return string(o.Data)
		}
	}
	return ""
}

func (uc *PassportUsecase) recordOf(e *gen.GmExecution) *v1.PassportGameRecord {
	pid := ""
	if len(e.TargetPids) > 0 {
		pid = e.TargetPids[0]
	}
	return &v1.PassportGameRecord{
		Id:           e.ID,
		Kind:         "self_service",
		Command:      e.Command,
		CommandTitle: e.CommandTitle,
		Status:       string(e.Status),
		Reason:       e.Reason,
		ReviewNote:   e.ReviewNote,
		ReviewedAt:   tsOrNil(e.ReviewedAt),
		CreateTime:   timestamppb.New(e.CreateTime),
		FinishedAt:   tsOrNil(e.FinishedAt),
		Data:         outcomeData(e, pid),
		ErrorCode:    e.ErrorCode,
	}
}

func pageOf(page, size int32, def int) (int, int) {
	p, s := int(page), int(size)
	if p <= 0 {
		p = 1
	}
	if s <= 0 || s > 100 {
		s = def
	}
	return p, s
}

// Requests 我的申请（需要审批的自助操作）。
func (uc *PassportUsecase) Requests(ctx context.Context, userID string, req *v1.ListPassportGameRecordsRequest) (*v1.ListPassportGameRecordsResponse, error) {
	if _, _, err := uc.requireGame(ctx, userID, req.ServerId); err != nil {
		return nil, err
	}
	page, size := pageOf(req.Page, req.PageSize, 10)
	list, total, err := uc.repo.ListPlayerExecutions(ctx, PassportExecFilter{UserID: userID, ServerID: req.ServerId, Reviewable: true, Offset: (page - 1) * size, Limit: size})
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListPassportGameRecordsResponse{Total: int32(total)}
	for _, e := range list {
		out.Items = append(out.Items, uc.recordOf(e))
	}
	return out, nil
}

// Records 操作记录：我在这台服务器上的自助操作与兑换码，从新到旧。
func (uc *PassportUsecase) Records(ctx context.Context, userID string, req *v1.ListPassportGameRecordsRequest) (*v1.ListPassportGameRecordsResponse, error) {
	if _, _, err := uc.requireGame(ctx, userID, req.ServerId); err != nil {
		return nil, err
	}
	page, size := pageOf(req.Page, req.PageSize, 10)
	need := page * size
	execs, execTotal, err := uc.repo.ListPlayerExecutions(ctx, PassportExecFilter{UserID: userID, ServerID: req.ServerId, Limit: need})
	if err != nil {
		return nil, ErrSystem(err)
	}
	redeems, redeemTotal, err := uc.repo.ListRedeems(ctx, userID, req.ServerId, 0, need)
	if err != nil {
		return nil, ErrSystem(err)
	}
	var items []*v1.PassportGameRecord
	for _, e := range execs {
		items = append(items, uc.recordOf(e))
	}
	for _, r := range redeems {
		items = append(items, &v1.PassportGameRecord{
			Id:         r.ID,
			Kind:       "redeem",
			Status:     string(r.Result),
			CreateTime: timestamppb.New(r.CreateTime),
			Code:       r.Code,
		})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].CreateTime.AsTime().After(items[j].CreateTime.AsTime()) })
	out := &v1.ListPassportGameRecordsResponse{Total: int32(execTotal + redeemTotal)}
	from := (page - 1) * size
	for i := from; i < len(items) && i < from+size; i++ {
		out.Items = append(out.Items, items[i])
	}
	return out, nil
}

// 游戏邀请（见 design/game/PASSPORT.md 第 2 节）：一个邀请只对应一台服务器，接受后得到这台服务器的使用权限。
// open 多人邀请拿到就能用（次数上限 0 不限）；personal 指定人邀请只给一个人用一次（指定已有用户，或邮箱相同的通行证）。

const (
	// inviteCodeAlphabet / inviteCodeLen 生成的邀请码：10 位，去掉容易看错的字符。
	inviteCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ23456789"
	inviteCodeLen      = 10
	// inviteRateLimit / inviteRateWindow 邀请页按邀请码查询的限流（按 IP）。
	inviteRateLimit  = 60
	inviteRateWindow = 10 * time.Minute
)

// 邀请的状态。
const (
	inviteActive  = "active"
	inviteUsedUp  = "used_up"
	inviteExpired = "expired"
	inviteRevoked = "revoked"
)

// 邀请页上「我的情况」。
const (
	inviteCanAccept = "can_accept"
	inviteHasAccess = "has_access"
	inviteNotForYou = "not_for_you"
	inviteInvalid   = "invalid"
)

// normalizeInviteCode 邀请码比较时不区分大小写，保存与查询都用大写。
func normalizeInviteCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// newInviteCode 生成一个邀请码（均匀分布）。
func newInviteCode() (string, error) {
	var b strings.Builder
	n := big.NewInt(int64(len(inviteCodeAlphabet)))
	for i := 0; i < inviteCodeLen; i++ {
		k, err := rand.Int(rand.Reader, n)
		if err != nil {
			return "", err
		}
		b.WriteByte(inviteCodeAlphabet[k.Int64()])
	}
	return b.String(), nil
}

// inviteState 邀请现在的状态。
func inviteState(i *gen.PassportInvite, now time.Time) string {
	switch {
	case i.Revoked:
		return inviteRevoked
	case i.ExpiresAt != nil && !now.Before(*i.ExpiresAt):
		return inviteExpired
	case i.MaxUses > 0 && i.Used >= i.MaxUses:
		return inviteUsedUp
	default:
		return inviteActive
	}
}

// inviteFor 邀请是不是给这个用户的：多人邀请谁都行；指定人邀请只给指定的用户，或邮箱相同（不区分大小写）的通行证。
func inviteFor(i *gen.PassportInvite, u *gen.PassportUser) bool {
	if i.Kind == passportinvite.KindOpen {
		return true
	}
	if i.UserID != "" {
		return i.UserID == u.ID
	}
	return i.Email != "" && strings.EqualFold(i.Email, u.Email)
}

// inviteByCode 按邀请码找邀请与它的服务器（不存在、服务器已删除时为 ErrPassportInviteInvalid）。
func (uc *PassportUsecase) inviteByCode(ctx context.Context, code string) (*gen.PassportInvite, *gen.GameServer, error) {
	code = normalizeInviteCode(code)
	if code == "" || len(code) > 64 {
		return nil, nil, ErrPassportInviteInvalid
	}
	inv, err := uc.repo.GetInviteByCode(ctx, code)
	if gen.IsNotFound(err) {
		return nil, nil, ErrPassportInviteInvalid
	}
	if err != nil {
		return nil, nil, ErrSystem(err)
	}
	s, err := uc.servers.Get(ctx, inv.ServerID)
	if errors.Is(err, ErrGameServerNotFound) {
		return nil, nil, ErrPassportInviteInvalid
	}
	if err != nil {
		return nil, nil, err
	}
	return inv, s, nil
}

func (uc *PassportUsecase) inviteInfo(ctx context.Context, inv *gen.PassportInvite, s *gen.GameServer) *v1.PassportInviteInfo {
	return &v1.PassportInviteInfo{
		Code:      inv.Code,
		Server:    uc.servers.Brief(ctx, s),
		Kind:      string(inv.Kind),
		State:     inviteState(inv, time.Now()),
		ExpiresAt: tsOrNil(inv.ExpiresAt),
		Email:     inv.Email,
	}
}

// inviteStatus 用户能不能接受这个邀请（g 为他在这台服务器上的使用权限，没有为 nil）。
func inviteStatus(inv *gen.PassportInvite, u *gen.PassportUser, g *gen.PassportGrant, now time.Time) string {
	switch {
	case g != nil:
		return inviteHasAccess
	case inviteState(inv, now) != inviteActive:
		return inviteInvalid
	case !inviteFor(inv, u):
		return inviteNotForYou
	default:
		return inviteCanAccept
	}
}

// Invite 邀请页（不用登录）：邀请的服务器与状态。按 IP 限流，防止穷举邀请码。
func (uc *PassportUsecase) Invite(ctx context.Context, code string) (*v1.PassportInviteInfo, error) {
	if !uc.inviteRate.allow(PassportClientOf(ctx).IP, time.Now()) {
		return nil, ErrPassportTooManyRequests
	}
	inv, s, err := uc.inviteByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	return uc.inviteInfo(ctx, inv, s), nil
}

// CheckInvite 邀请页（已登录）：同上，并带上我能不能接受。
func (uc *PassportUsecase) CheckInvite(ctx context.Context, userID, code string) (*v1.PassportInviteInfo, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !uc.inviteRate.allow(PassportClientOf(ctx).IP, time.Now()) {
		return nil, ErrPassportTooManyRequests
	}
	inv, s, err := uc.inviteByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	g, err := grantOf(ctx, uc.repo, u.ID, s.ID)
	if err != nil {
		return nil, err
	}
	out := uc.inviteInfo(ctx, inv, s)
	out.Status = inviteStatus(inv, u, g, time.Now())
	return out, nil
}

// AcceptInvite 接受邀请：占用一次并写入使用权限。已经有使用权限时直接成功、不占次数；
// 邀请不可用时 ErrPassportInviteInvalid；不是给我的 ErrPassportInviteNotForYou。
func (uc *PassportUsecase) AcceptInvite(ctx context.Context, userID, code string) (*v1.PassportInviteInfo, error) {
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	inv, s, err := uc.inviteByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	g, err := grantOf(ctx, uc.repo, u.ID, s.ID)
	if err != nil {
		return nil, err
	}
	switch inviteStatus(inv, u, g, now) {
	case inviteInvalid:
		return nil, ErrPassportInviteInvalid
	case inviteNotForYou:
		return nil, ErrPassportInviteNotForYou
	case inviteCanAccept:
		ok, err := uc.repo.AcceptInvite(ctx, inv, newInviteGrant(u.ID, inv), now)
		switch {
		case err != nil && gen.IsConstraintError(err):
			// 同时接受了两次：另一次已经写进去了
		case err != nil:
			return nil, ErrSystem(err)
		case !ok:
			return nil, ErrPassportInviteInvalid
		}
		if inv, err = uc.repo.GetInvite(ctx, inv.ID); err != nil {
			return nil, ErrSystem(err)
		}
	}
	out := uc.inviteInfo(ctx, inv, s)
	out.Status = inviteHasAccess
	return out, nil
}

// newInviteGrant 接受邀请得到的使用权限。
func newInviteGrant(userID string, inv *gen.PassportInvite) *gen.PassportGrant {
	return &gen.PassportGrant{
		ID:       uuid.NewString(),
		UserID:   userID,
		ServerID: inv.ServerID,
		InviteID: inv.ID,
	}
}

// registerInvite 注册时用的邀请：要可用；指定已有用户的邀请不能用来注册，指定邮箱的要用那个邮箱注册。
func (uc *PassportUsecase) registerInvite(ctx context.Context, code, email string) (*gen.PassportInvite, error) {
	inv, _, err := uc.inviteByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if inviteState(inv, time.Now()) != inviteActive {
		return nil, ErrPassportInviteInvalid
	}
	if inv.Kind == passportinvite.KindPersonal && (inv.UserID != "" || !strings.EqualFold(inv.Email, strings.TrimSpace(email))) {
		return nil, ErrPassportInviteNotForYou
	}
	return inv, nil
}

// 启动器：游戏客户端（PC 启动器、Android APK、游戏内登录）用通行证进入游戏，按服务器 id 指明目标服务器。
// 启动票据用这台服务器的客户端应用凭据签名：应用 ID（game_servers.client_app_id）与应用密钥（加密保存，只配置在游戏服务端：
// momoko.app_id、momoko.app_secret），游戏服务端用它们验票。
// 客户端先经浏览器授权拿到通行证会话，再查询启动目标（GET /api/v1/launch/servers 列出我能玩的，GET /api/v1/launch/servers/{serverId}
// 查一个，不能用时照常返回），最后申请启动票据（POST /api/v1/launch/servers/{serverId}/ticket），交给那台服务器的 SDK
// （POST /passport/ticket-login）换取游戏会话。游戏服务端按票据里的通行证用户 id 找到或新建游戏账号（见 design/game/PASSPORT.md）。
//
// 启动票据（v2）用这台服务器的应用密钥签名（密钥字符串的 UTF-8 字节；MGP 密钥不参与）：
//
//	"lt2." + b64url(payload) + "." + b64url(HMAC-SHA256(app secret, "momoko-launch-ticket.v2." + b64url(payload)))
//
// payload 为紧凑 JSON，字段依次为 {"aid": 应用 ID, "sid": 服务器 id, "uid": 通行证用户 id,
// "jti": 16 字节随机数的 b64url, "iat": 签发时间, "exp": iat+120}（时间为 Unix 秒），b64url 为无填充的 base64url。
// 游戏服务端校验 aid、签名与有效期，并保证同一个 jti 只能用一次。

const (
	launchTicketPrefix  = "lt2."
	launchTicketContext = "momoko-launch-ticket.v2."
	// LaunchTicketTTL 启动票据的有效期。
	LaunchTicketTTL = 120 * time.Second
)

// launchTicketPayload 启动票据的内容；字段顺序即 JSON 里的顺序。
type launchTicketPayload struct {
	Aid string `json:"aid"`
	Sid string `json:"sid"`
	Uid string `json:"uid"`
	Jti string `json:"jti"`
	Iat int64  `json:"iat"`
	Exp int64  `json:"exp"`
}

// clientLaunchSupported 服务器的游戏支持客户端启动且接入了 MGP。
func clientLaunchSupported(s *gen.GameServer) bool {
	a, ok := GameAdapterByID(s.Game)
	return ok && a.ClientLaunch() && MGPConfigured(s)
}

// launchReady 服务器已准备好让客户端启动：生成了客户端应用凭据、填写了这款游戏客户端必需的地址
// （学マス：SDK 与游戏服务端，资源服务器可以不填；蓝色星原：SDK）。没准备好时照样列出，只是不能启动。
func launchReady(s *gen.GameServer) bool {
	if derefString(s.ClientAppID) == "" || s.ClientAppSecret == "" {
		return false
	}
	a, _ := GameAdapterByID(s.Game)
	for _, e := range a.ClientEndpoints {
		if e.Required && clientURL(s, e.Key) == "" {
			return false
		}
	}
	return true
}

// launchServer 客户端能启动的游戏的服务器；不存在或游戏不支持客户端启动时为 ErrPassportServerNotFound。
func (uc *PassportUsecase) launchServer(ctx context.Context, serverID string) (*gen.GameServer, error) {
	s, err := uc.Servers().Get(ctx, strings.TrimSpace(serverID))
	if errors.Is(err, ErrGameServerNotFound) {
		return nil, ErrPassportServerNotFound
	}
	if err != nil {
		return nil, err
	}
	if !clientLaunchSupported(s) {
		return nil, ErrPassportServerNotFound
	}
	return s, nil
}

// launchView 一个启动目标：我能不能用（封禁中带上封禁）、能不能启动、最近启动，以及我在游戏里的号（refresh 时向游戏查询，
// 否则用游玩记录里的缓存；缓存里还没有 pid 时也去查一次）。
func (uc *PassportUsecase) launchView(ctx context.Context, userID string, s *gen.GameServer, g *gen.PassportGrant, p *gen.PassportPlay, refresh bool, now time.Time) *v1.PassportLaunchServer {
	out := &v1.PassportLaunchServer{
		Server: uc.Servers().Brief(ctx, s),
		Endpoints: &v1.PassportLaunchEndpoints{
			Sdk:      clientURL(s, ClientEndpointSDK),
			Game:     clientURL(s, ClientEndpointGame),
			Resource: clientURL(s, ClientEndpointResource),
		},
		Access:       passportAccessOf(s, g, p, now),
		Ready:        launchReady(s),
		LastLaunchAt: launchTime(p),
		Ban:          passportBanProto(p, now),
	}
	if out.Access != passportAccessOK {
		return out
	}
	if refresh || (p != nil && p.PlayerID == "") {
		if acc, err := uc.lookupAccount(ctx, userID, s); err == nil {
			out.Account = gameAccountProto(acc)
			return out
		}
	}
	out.Account = playAccount(p)
	return out
}

// LaunchServers 我能玩的与我被封禁的服务器（和「我的游戏」一样，游戏要支持客户端启动）：玩过的在前（按最近使用倒序），其余按服务器名称。
func (uc *PassportUsecase) LaunchServers(ctx context.Context, userID string) (*v1.ListPassportLaunchServersResponse, error) {
	if _, err := uc.user(ctx, userID); err != nil {
		return nil, err
	}
	all, err := uc.Servers().List(ctx)
	if err != nil {
		return nil, err
	}
	grants, err := uc.grantMap(ctx, userID)
	if err != nil {
		return nil, err
	}
	plays, _, err := uc.playMap(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var list []*gen.GameServer
	for _, s := range all {
		if passportServerUsable(s) && clientLaunchSupported(s) && passportAccessOf(s, grants[s.ID], plays[s.ID], now) != passportAccessNone {
			list = append(list, s)
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		pi, pj := plays[list[i].ID], plays[list[j].ID]
		if (pi != nil) != (pj != nil) {
			return pi != nil
		}
		if pi != nil && !pi.SeenAt.Equal(pj.SeenAt) {
			return pi.SeenAt.After(pj.SeenAt)
		}
		return list[i].Name < list[j].Name
	})
	out := &v1.ListPassportLaunchServersResponse{Servers: []*v1.PassportLaunchServer{}}
	for _, s := range list {
		out.Servers = append(out.Servers, uc.launchView(ctx, userID, s, grants[s.ID], plays[s.ID], false, now))
	}
	return out, nil
}

// LaunchServer 一台服务器（单服务器客户端）：不能用时照常返回，access 为 no_access 或 banned。
func (uc *PassportUsecase) LaunchServer(ctx context.Context, userID, serverID string) (*v1.PassportLaunchServer, error) {
	if _, err := uc.user(ctx, userID); err != nil {
		return nil, err
	}
	s, err := uc.launchServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	g, err := grantOf(ctx, uc.repo, userID, s.ID)
	if err != nil {
		return nil, err
	}
	p, err := playOf(ctx, uc.repo, userID, s.ID)
	if err != nil {
		return nil, err
	}
	return uc.launchView(ctx, userID, s, g, p, true, time.Now()), nil
}

// launchable 用户能用的一台可以用客户端进入的服务器；封禁中为 ErrPassportLaunchBanned，没加入为 ErrPassportLaunchNoAccess。
func (uc *PassportUsecase) launchable(ctx context.Context, userID, serverID string) (*gen.GameServer, error) {
	if _, err := uc.user(ctx, userID); err != nil {
		return nil, err
	}
	s, err := uc.launchServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if err := uc.requireLaunch(ctx, userID, s); err != nil {
		return nil, err
	}
	return s, nil
}

// LaunchGame 用户能用这台服务器时回它所属的游戏，判断与签发启动票据相同（客户端 Hook 按它决定给不给 Hook 包）。
func (uc *PassportUsecase) LaunchGame(ctx context.Context, userID, serverID string) (string, error) {
	s, err := uc.launchable(ctx, userID, serverID)
	if err != nil {
		return "", err
	}
	return s.Game, nil
}

// IssueLaunchTicket 为能用这台服务器的用户签发启动票据（v2，不带游戏账号；游戏服务端按通行证用户 id 找到或新建），并记一次启动。
func (uc *PassportUsecase) IssueLaunchTicket(ctx context.Context, userID, serverID string) (*v1.PassportLaunchTicket, error) {
	s, err := uc.launchable(ctx, userID, serverID)
	if err != nil {
		return nil, err
	}
	if !launchReady(s) {
		return nil, ErrPassportGameUnavailable
	}
	secret, err := gameBox().Decrypt(s.ClientAppSecret)
	if err != nil {
		uc.log.Errorf("launch: decrypt client app secret of server %s: %v", s.ID, err)
		return nil, ErrPassportGameUnavailable
	}
	jti := make([]byte, 16)
	if _, err := rand.Read(jti); err != nil {
		return nil, ErrSystem(err)
	}
	now := time.Now()
	ticket, err := signLaunchTicket(secret, launchTicketPayload{
		Aid: derefString(s.ClientAppID),
		Sid: s.ID,
		Uid: userID,
		Jti: base64.RawURLEncoding.EncodeToString(jti),
		Iat: now.Unix(),
		Exp: now.Add(LaunchTicketTTL).Unix(),
	})
	if err != nil {
		return nil, ErrSystem(err)
	}
	if err := uc.repo.RecordLaunch(ctx, userID, s.ID, s.Game, now); err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.PassportLaunchTicket{
		Ticket:    ticket,
		ExpiresIn: int64(LaunchTicketTTL / time.Second),
	}, nil
}

// signLaunchTicket 用应用密钥（UTF-8 字节）签名启动票据。
func signLaunchTicket(secret string, p launchTicketPayload) (string, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(launchTicketContext + body))
	return launchTicketPrefix + body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// 兑换频率限制：每个通行证用户每分钟最多尝试的次数（被限流的尝试不计）。
const (
	redeemRateLimit  = 10
	redeemRateWindow = time.Minute
)

// 兑换结果（gift_code_redeem.result）。
const (
	RedeemSuccess         = "success"
	RedeemAlreadyRedeemed = "already_redeemed"
	RedeemExpired         = "expired"
	RedeemNotStarted      = "not_started"
	RedeemExhausted       = "exhausted"
	RedeemDisabled        = "disabled"
	RedeemNotEligible     = "not_eligible"
	RedeemRateLimited     = "rate_limited"
	RedeemNotFound        = "not_found"
	RedeemCodeUsed        = "code_used"
	RedeemChannelClosed   = "channel_closed"
	RedeemFailed          = "failed"
)

// redeemGift 兑换成功时发放奖励的操作（学マス 的「发送到礼物箱」，记入 GM 记录，source = code:<批次 id>）。
var redeemGift, _ = mgp.FindOperation(gakumas.Game{}.Operations(), gakumas.OpGiftSend)

// redeemLock 串行化同一通行证用户、同一批次的兑换，避免并发超发或绕过频率限制。
func (uc *PassportUsecase) redeemLock(key string) func() {
	l, _ := uc.redeemLocks.LoadOrStore(key, &sync.Mutex{})
	mu := l.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// Redeem 兑换码（奖励进礼物箱）：目标为当前用户在这台服务器上的号（要能用这台服务器、进过游戏），每次尝试都写一条 gift_code_redeem。
// 校验顺序：频率 → 码 → 停用 / 未开始 / 过期 / 用完 → 兑换入口 → 一次性码是否已用 → 每人次数 → 封禁 → 适用玩家；
// 通过后先占用次数（与一次性码），再发放（gift.send，sourceKind=code、sourceId=批次 id），失败时释放占用。
// 兑换没有成功（码不存在、过期、次数用完、发放失败……）时返回对应的 result；只有参数或系统错误才返回 error。
func (uc *PassportUsecase) Redeem(ctx context.Context, userID, serverID, code string) (*v1.RedeemPassportGiftCodeResponse, error) {
	_, pid, nickname, err := uc.playerOf(ctx, userID, serverID)
	if err != nil {
		return nil, err
	}
	u, err := uc.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	code = NormalizeGiftCode(code)
	if code == "" {
		return nil, ErrPassportInvalidArgument
	}
	if len(code) > 64 {
		code = code[:64]
	}
	ctx = context.WithoutCancel(ctx)
	s, client, err := uc.servers.ClientOf(ctx, serverID)
	if err != nil {
		return nil, err
	}
	conn := PassportClientOf(ctx)
	actor := passportActor{
		UserID:   u.ID,
		Name:     displayName(u),
		IP:       conn.IP,
		Platform: Platform(conn.UserAgent),
	}
	rec := &gen.GiftCodeRedeem{
		ServerID:       s.ID,
		Code:           code,
		PlayerID:       pid,
		Nickname:       nickname,
		PassportUserID: u.ID,
		Channel:        entredeem.Channel(GiftChannelPassport),
		Platform:       actor.Platform,
	}
	out := &v1.RedeemPassportGiftCodeResponse{}
	finish := func(result, message string) (*v1.RedeemPassportGiftCodeResponse, error) {
		rec.Result, rec.ErrorMessage = entredeem.Result(result), message
		if _, err := uc.codes.CreateRedeem(ctx, rec); err != nil {
			return nil, ErrSystem(err)
		}
		out.Result, out.ExecutionId = result, rec.ExecutionID
		return out, nil
	}

	unlockUser := uc.redeemLock("user:" + u.ID)
	defer unlockUser()
	now := time.Now()
	attempts, err := uc.codes.CountAttempts(ctx, u.ID, now.Add(-redeemRateWindow))
	if err != nil {
		return nil, ErrSystem(err)
	}
	if attempts >= redeemRateLimit {
		return finish(RedeemRateLimited, "")
	}

	found, gc, err := uc.codes.FindCode(ctx, s.ID, code)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if found == nil {
		return finish(RedeemNotFound, "")
	}
	rec.BatchID = found.ID
	unlockBatch := uc.redeemLock("batch:" + found.ID)
	defer unlockBatch()
	// 拿到锁之后重新读取，保证次数与状态是最新的。
	b, err := uc.codes.GetBatch(ctx, found.ID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	now = time.Now()
	switch GiftBatchStatus(b, now) {
	case "disabled":
		return finish(RedeemDisabled, "")
	case "not_started":
		return finish(RedeemNotStarted, "")
	case "expired":
		return finish(RedeemExpired, "")
	case "exhausted":
		return finish(RedeemExhausted, "")
	}
	if !slices.Contains(b.Channels, GiftChannelPassport) {
		return finish(RedeemChannelClosed, "")
	}
	if gc != nil {
		if gc, err = uc.codes.GetCode(ctx, gc.ID); err != nil {
			return nil, ErrSystem(err)
		}
		if gc.UsedByPlayer != "" {
			if gc.UsedByPlayer == pid {
				return finish(RedeemAlreadyRedeemed, "")
			}
			return finish(RedeemCodeUsed, "")
		}
	}
	used, err := uc.codes.CountPlayerRedeems(ctx, s.ID, b.ID, pid)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if used >= max(b.PerPlayerLimit, 1) {
		return finish(RedeemAlreadyRedeemed, "")
	}
	if s.Game != gakumas.ID {
		return nil, ErrGmGameUnsupported
	}
	g := gakumas.New(client)
	detail, err := g.Player(ctx, pid)
	if err != nil {
		return finish(RedeemFailed, errText(GameMGPError(err)))
	}
	player := detail.GetPlayer()
	if player.GetName() != "" {
		rec.Nickname = player.Name
	}
	if b.Eligibility == entbatch.EligibilityCondition && b.RegisteredWithinDays > 0 {
		since := now.AddDate(0, 0, -b.RegisteredWithinDays).UnixMilli()
		if created := int64(player.GetCreatedAt()); created <= 0 || created < since {
			return finish(RedeemNotEligible, "")
		}
	}

	// 占用次数与一次性码，再发放；发放失败时释放。
	ok, err := uc.codes.ReserveUse(ctx, b.ID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if !ok {
		return finish(RedeemExhausted, "")
	}
	release := func() {
		if err := uc.codes.ReleaseUse(ctx, b.ID); err != nil {
			uc.log.Errorf("release gift batch %s: %v", b.ID, err)
		}
		if gc != nil {
			if err := uc.codes.ReleaseCode(ctx, gc.ID); err != nil {
				uc.log.Errorf("release gift code %s: %v", gc.ID, err)
			}
		}
	}
	if gc != nil {
		ok, err := uc.codes.ClaimCode(ctx, gc.ID, pid, rec.Nickname, now)
		if err != nil || !ok {
			if err := uc.codes.ReleaseUse(ctx, b.ID); err != nil {
				uc.log.Errorf("release gift batch %s: %v", b.ID, err)
			}
			if err != nil {
				return nil, ErrSystem(err)
			}
			return finish(RedeemCodeUsed, "")
		}
	}
	gift := gakumas.GiftSend{
		Rewards:    make([]gakumas.Reward, 0, len(b.Rewards)),
		Message:    b.Message,
		SourceKind: "code",
		SourceID:   b.ID,
	}
	for _, r := range b.Rewards {
		gift.Rewards = append(gift.Rewards, gakumas.Reward{
			ResourceType: r.ResourceType,
			ResourceID:   r.ResourceID,
			Quantity:     r.Quantity,
		})
	}
	params, _ := json.Marshal(gift)
	summary := map[string]string{"batchId": b.ID, "batch": b.Name, "code": code, "rewards": itoa(len(b.Rewards))}
	e := newPlayerRecord(s, redeemGift, actor, pid, rec.Nickname, params, "", summary, "code:"+b.ID)
	e.Status = "running"
	if e, err = uc.records.CreateExecution(ctx, e); err != nil {
		release()
		return nil, ErrSystem(err)
	}
	e, _ = uc.runPlayerRecord(ctx, e, rec.Nickname, func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
		return g.SendGift(ctx, pid, gift, opt)
	})
	rec.ExecutionID = e.ID
	if e.Status != "success" {
		release()
		msg := e.ErrorMessage
		if e.ErrorCode != "" {
			msg = e.ErrorCode + ": " + msg
		}
		return finish(RedeemFailed, msg)
	}
	for _, r := range b.Rewards {
		out.Rewards = append(out.Rewards, &v1.GameReward{ResourceType: r.ResourceType, ResourceId: r.ResourceID, Quantity: r.Quantity})
	}
	return finish(RedeemSuccess, "")
}
