package biz

import (
	"context"
	"crypto/subtle"
	"fmt"
	"momoko/internal/data/ent/gen/user"
	"momoko/pkg/utils"
	"net/mail"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	"momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	auth2 "momoko/pkg/auth"
	"momoko/pkg/cache"
	"momoko/pkg/response"
)

const emailCodeLength = 6

// 最近登录方式（users.last_login_method）。
const (
	LoginMethodPassword  = "password"
	LoginMethodEmailCode = "email_code"
)

// EmailCodeTTL 邮箱验证码有效期。
const EmailCodeTTL = 5 * time.Minute

// EmailCodeResendInterval 同一邮箱同一用途的验证码最短重发间隔。
const EmailCodeResendInterval = 60 * time.Second

// EmailCodeMaxAttempts 一个验证码最多能输错几次，错满就作废，要重新发。
// 6 位数字只有一百万种，不限次数的话几十分钟就能穷举完。
const EmailCodeMaxAttempts = 5

// emailCode 发出去的一个验证码。到期时间在发出时定死：pkg/cache 每次读取都会续期，不能靠它判断过期，
// 否则不停地猜就能让验证码一直有效。
type emailCode struct {
	code    string
	expires time.Time
	fails   int
}

// NonPersistentSessionTTL 登录时未勾选「保持登录」的会话有效期：超过该时长不活动即需重新登录。
const NonPersistentSessionTTL = 24 * time.Hour

// registerUsernamePattern 自助注册的用户名：3–20 位字母、数字或下划线。
var registerUsernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,20}$`)

var (
	ErrUsernameInvalid      = response.BadRequest("用户名需为 3–20 位字母、数字或下划线")
	ErrEmailCodeTooFrequent = func(wait time.Duration) error {
		return response.BadRequest(fmt.Sprintf("验证码发送太频繁，请 %d 秒后再试", int(wait.Seconds()+0.999)))
	}
)

// ValidateNewPassword 校验新设置的密码：只要求非空，不限制长度和字符组成。
func ValidateNewPassword(password string) error {
	if password == "" {
		return ErrPasswordEmpty
	}
	return nil
}

// SessionTTL 会话（刷新令牌）有效期：保持登录时按系统配置的刷新令牌有效期，否则不超过 NonPersistentSessionTTL。
func SessionTTL(persistent bool) time.Duration {
	ttl := auth2.RefreshTokenTTL()
	if !persistent && NonPersistentSessionTTL < ttl {
		return NonPersistentSessionTTL
	}
	return ttl
}

// Auth 创建/轮换会话时的输入。
type Auth struct {
	UserID       string
	DeviceID     string
	Device       string
	SessionID    string
	IP           string
	UserAgent    string
	LoginMethod  string
	AccessNoise  string
	RefreshNoise string
	// Persistent 保持登录（见 SessionTTL）
	Persistent bool
}

type EmailCodeType string

const (
	EmailCodeTypeRegister EmailCodeType = "register"
	EmailCodeTypeLogin    EmailCodeType = "login"
	EmailCodeTypeReset    EmailCodeType = "reset"
)

type AuthRepo interface {
	CreateAuth(context.Context, *Auth) (*gen.Session, error)
	Refresh(ctx context.Context, sessionID, accessNoise, refreshNoise string) (*gen.Session, error)
	ListAuth(ctx context.Context, userId string) ([]*gen.Session, error)
	GetAuth(ctx context.Context, sessionID string) (*gen.Session, error)
	DeleteAuth(ctx context.Context, userID string, sessionID *string) error
	// TouchSession 记录会话最近活跃时间与 IP（实现方自行节流）。
	TouchSession(ctx context.Context, sessionID, ip string)
	// LoginHistory 返回该用户此前是否有过成功登录，以及是否在该设备上成功登录过。
	LoginHistory(ctx context.Context, userID, deviceID string) (anyLogin bool, sameDevice bool, err error)

	MessageRepo
}

type AuthUsecase struct {
	auth       AuthRepo
	user       UserRepo
	emailCodes *cache.Cache[string, *emailCode]
	// emailCodeMu 串行化验证码的签发和校验（计错次数不能被并发请求绕过）。
	emailCodeMu sync.Mutex
	// emailCodeSent 验证码最近一次发送时间（重发节流）。
	emailCodeSent *cache.Cache[string, time.Time]
	// failNotified 登录失败提醒节流：同一用户 10 分钟内只发一条。
	failNotified *cache.Cache[string, time.Time]
}

func NewAuthUsecase(auth AuthRepo, user UserRepo) *AuthUsecase {
	return &AuthUsecase{
		auth:          auth,
		user:          user,
		emailCodes:    cache.New[string, *emailCode](EmailCodeTTL),
		emailCodeSent: cache.New[string, time.Time](EmailCodeResendInterval),
		failNotified:  cache.New[string, time.Time](loginFailNotifyInterval),
	}
}

// LoginByUsername 账号密码登录：账号可以是用户名，也可以是注册邮箱。
func (a *AuthUsecase) LoginByUsername(ctx context.Context, username, password string) (*gen.User, error) {
	username = strings.TrimSpace(username)
	userInfo, err := a.user.FindByName(ctx, username)
	if gen.IsNotFound(err) && strings.Contains(username, "@") {
		userInfo, err = a.user.FindByEmail(ctx, username)
	}
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, ErrAdminNotFound
		}
		return nil, ErrSystem(err)
	}
	MarkLoginTrace(ctx, userInfo.ID)
	if !auth2.VerifyPassword(password, userInfo.Password) {
		a.notifyLoginFailed(ctx, userInfo.ID, LoginMethodPassword)
		return nil, ErrInvalidPassword
	}
	if userInfo.Status != user.StatusActive {
		return nil, ErrUserInactive
	}
	return userInfo, nil
}

// KnownLoginDevice 这次登录用的设备以前有没有在这个账号上成功登录过。账号被按账号锁定时只放行这样的设备。
func (a *AuthUsecase) KnownLoginDevice(ctx context.Context, req *v1.LoginRequest) bool {
	deviceID := strings.TrimSpace(req.GetDeviceId())
	if deviceID == "" {
		return false
	}
	var (
		userInfo *gen.User
		err      error
	)
	switch id := req.Identity.(type) {
	case *v1.LoginRequest_Username:
		name := strings.TrimSpace(id.Username)
		userInfo, err = a.user.FindByName(ctx, name)
		if gen.IsNotFound(err) && strings.Contains(name, "@") {
			userInfo, err = a.user.FindByEmail(ctx, name)
		}
	case *v1.LoginRequest_Email:
		userInfo, err = a.user.FindByEmail(ctx, strings.TrimSpace(id.Email))
	default:
		return false
	}
	if err != nil || userInfo == nil {
		return false
	}
	_, sameDevice, err := a.auth.LoginHistory(ctx, userInfo.ID, deviceID)
	return err == nil && sameDevice
}

// LoginByEmail 邮箱验证码登录。先校验验证码：邮箱没注册、账号停用时和验证码不对回一样的错，
// 不能拿来试探有哪些账号（这样的邮箱本来就收不到验证码）。
func (a *AuthUsecase) LoginByEmail(ctx context.Context, email, code string) (*gen.User, error) {
	userInfo, err := a.user.FindByEmail(ctx, email)
	if err != nil && !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}
	if err != nil {
		userInfo = nil
	}
	if userInfo != nil {
		MarkLoginTrace(ctx, userInfo.ID)
	}
	if err = a.VerifyEmailCode(email, code, EmailCodeTypeLogin); err != nil || userInfo == nil {
		if userInfo != nil {
			a.notifyLoginFailed(ctx, userInfo.ID, LoginMethodEmailCode)
		}
		return nil, ErrEmailCodeInvalid
	}
	if userInfo.Status != user.StatusActive {
		return nil, ErrUserInactive
	}
	return userInfo, nil
}

func (a *AuthUsecase) Register(ctx context.Context, req *v1.RegisterRequest, registerEmailVerificationRequired bool) (*gen.User, error) {
	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(req.Email)
	if req.Username == "" {
		return nil, ErrUsernameEmpty
	}
	if !registerUsernamePattern.MatchString(req.Username) {
		return nil, ErrUsernameInvalid
	}
	if err := ValidateNewPassword(req.Password); err != nil {
		return nil, err
	}
	if req.Email == "" {
		return nil, ErrEmailEmpty
	}
	if _, err := mail.ParseAddress(req.GetEmail()); err != nil {
		return nil, ErrEmailInvalid
	}

	if _, err := a.user.FindByName(ctx, req.Username); err == nil {
		return nil, ErrUsernameRegistered
	} else if !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}
	// 要验证邮箱时先校验验证码再查邮箱有没有注册过：已注册的邮箱收不到注册验证码，
	// 不能拿随便填的验证码来试探某个邮箱有没有注册
	if registerEmailVerificationRequired {
		if err := a.VerifyEmailCode(req.Email, req.Code, EmailCodeTypeRegister); err != nil {
			return nil, err
		}
	}
	if _, err := a.user.FindByEmail(ctx, req.Email); err == nil {
		return nil, ErrEmailRegistered
	} else if !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}

	passwordHash, err := auth2.HashPassword(req.Password)
	if err != nil {
		return nil, ErrSystem(err)
	}
	userInfo, err := a.user.CreateUser(ctx, &gen.User{
		ID:       fmt.Sprintf("user_z:%06d_%s", time.Now().Unix()%1000000, uuid.NewString()[:8]),
		Username: req.Username,
		Password: passwordHash,
		Email:    req.Email,
		Status:   user.StatusActive,
		Name:     req.Username,
	}, nil)
	if err != nil {
		if gen.IsConstraintError(err) {
			return nil, ErrUsernameEmailRegistered
		}
		return nil, ErrSystem(err)
	}
	return userInfo, nil
}

// IssueEmailCode 生成验证码并通过 send 发出；同一邮箱同一用途 EmailCodeResendInterval 内只能发一次，发送失败不计入节流。
func (a *AuthUsecase) IssueEmailCode(email string, codeType EmailCodeType, send func(code string) error) error {
	key := emailCodeCacheKey(codeType, email)
	if sentAt, ok := a.emailCodeSent.Get(key); ok {
		if wait := EmailCodeResendInterval - time.Since(sentAt); wait > 0 {
			return ErrEmailCodeTooFrequent(wait)
		}
	}

	code, err := utils.GenerateEmailCode(emailCodeLength)
	if err != nil {
		return ErrSystem(err)
	}
	a.emailCodeMu.Lock()
	a.emailCodes.Set(key, &emailCode{code: code, expires: time.Now().Add(EmailCodeTTL)})
	a.emailCodeMu.Unlock()
	a.emailCodeSent.Set(key, time.Now())
	if err := send(code); err != nil {
		a.emailCodes.Del(key)
		a.emailCodeSent.Del(key)
		return err
	}
	return nil
}

// VerifyEmailCode 校验并消费验证码：过期、或者输错满 EmailCodeMaxAttempts 次都作废。
func (a *AuthUsecase) VerifyEmailCode(email string, code string, codeType EmailCodeType) error {
	key := emailCodeCacheKey(codeType, email)
	a.emailCodeMu.Lock()
	defer a.emailCodeMu.Unlock()
	entry, ok := a.emailCodes.Get(key)
	if !ok || entry == nil {
		return ErrEmailCodeInvalid
	}
	if !time.Now().Before(entry.expires) {
		a.emailCodes.Del(key)
		return ErrEmailCodeInvalid
	}
	if subtle.ConstantTimeCompare([]byte(entry.code), []byte(strings.TrimSpace(code))) != 1 {
		entry.fails++
		if entry.fails >= EmailCodeMaxAttempts {
			a.emailCodes.Del(key)
		}
		return ErrEmailCodeInvalid
	}
	a.emailCodes.Del(key)
	return nil
}

// NewSession 为设备创建/覆盖一行登录会话（含两份随机噪声）。
func (a *AuthUsecase) NewSession(ctx context.Context, userId string, req *v1.LoginRequest) (*gen.Session, error) {
	accessNoise, err := auth2.NewNoise()
	if err != nil {
		return nil, ErrSystem(err)
	}
	refreshNoise, err := auth2.NewNoise()
	if err != nil {
		return nil, ErrSystem(err)
	}
	device := strings.TrimSpace(req.Device)
	if device == "" {
		device = "unknown"
	}
	method := LoginMethodPassword
	if _, ok := req.GetIdentity().(*v1.LoginRequest_Email); ok {
		method = LoginMethodEmailCode
	}
	info := &Auth{
		UserID:       userId,
		DeviceID:     req.DeviceId,
		IP:           utils.ClientIPFromContext(ctx),
		UserAgent:    userAgentFromContext(ctx),
		LoginMethod:  method,
		Device:       device,
		SessionID:    uuid.NewString(),
		AccessNoise:  accessNoise,
		RefreshNoise: refreshNoise,
		Persistent:   req.GetRemember(),
	}
	// 新设备提醒：此前登录过、但从未在这台设备上成功登录。查询失败不影响登录。
	anyLogin, sameDevice, historyErr := a.auth.LoginHistory(ctx, userId, req.DeviceId)
	ea, err := a.auth.CreateAuth(ctx, info)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if historyErr == nil && anyLogin && !sameDevice {
		a.notify(ctx, userId, MessageCategorySecurity, MessageKindLoginNewDevice, map[string]string{
			"device":      info.Device,
			"device_type": DeviceType(info.UserAgent, info.Device),
			"ip":          info.IP,
			"ip_scope":    IPScope(info.IP),
			"method":      method,
		})
	}
	// 最近登录时间仅作展示，写失败不影响登录。
	_ = a.user.TouchLastLogin(ctx, userId, info.IP, method)
	return ea, nil
}

// ResetPassword 通过邮箱验证码重置密码，并让该用户的全部登录会话失效。
func (a *AuthUsecase) ResetPassword(ctx context.Context, email, code, newPassword string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return ErrEmailEmpty
	}
	if err := ValidateNewPassword(newPassword); err != nil {
		return err
	}
	// 先校验验证码：邮箱没注册、账号停用时和验证码不对回一样的错（这样的邮箱收不到验证码）
	userInfo, err := a.user.FindByEmail(ctx, email)
	if err != nil && !gen.IsNotFound(err) {
		return ErrSystem(err)
	}
	if err = a.VerifyEmailCode(email, code, EmailCodeTypeReset); err != nil || userInfo == nil {
		return ErrEmailCodeInvalid
	}
	if userInfo.Status != user.StatusActive {
		return ErrUserInactive
	}
	passwordHash, err := auth2.HashPassword(newPassword)
	if err != nil {
		return ErrSystem(err)
	}
	if _, err = a.user.UpdatePassword(ctx, userInfo.ID, passwordHash); err != nil {
		return ErrSystem(err)
	}
	if err = a.auth.DeleteAuth(ctx, userInfo.ID, nil); err != nil {
		return ErrSystem(err)
	}
	ip := utils.ClientIPFromContext(ctx)
	a.notify(ctx, userInfo.ID, MessageCategorySecurity, MessageKindPasswordReset, map[string]string{
		"ip":       ip,
		"ip_scope": IPScope(ip),
	})
	return nil
}

// LogoutOthers 下线该用户除 keepSessionID 外的全部会话。
func (a *AuthUsecase) LogoutOthers(ctx context.Context, userID, keepSessionID string) error {
	sessions, err := a.auth.ListAuth(ctx, userID)
	if err != nil {
		return ErrSystem(err)
	}
	for _, sess := range sessions {
		if sess.ID == keepSessionID {
			continue
		}
		id := sess.ID
		if err := a.auth.DeleteAuth(ctx, userID, &id); err != nil {
			return ErrSystem(err)
		}
	}
	return nil
}

// VerifyToken 校验 JWT claims 与库内会话一致，并匹配对应 kind 的噪声。
func (a *AuthUsecase) VerifyToken(ctx context.Context, claims *auth2.Auth, kind auth2.TokenKind) bool {
	if claims == nil || claims.Kind != kind {
		return false
	}
	info, err := a.auth.GetAuth(ctx, claims.SessionID)
	if err != nil {
		return false
	}
	if info.DeviceID != claims.DeviceId ||
		info.UserID != claims.UserID ||
		info.ID != claims.SessionID {
		return false
	}
	switch kind {
	case auth2.TokenKindAccess:
		return info.AccessNoise != "" && info.AccessNoise == claims.Noise
	case auth2.TokenKindRefresh:
		if info.ExpiresAt.Before(time.Now()) {
			return false
		}
		return info.RefreshNoise != "" && info.RefreshNoise == claims.Noise
	default:
		return false
	}
}

// RefreshToken 续签同一会话：固定 expires_at = now+有效期，更新两份 noise，不换 session_id。
// 旧 token/rt 因 noise 变更立即失效；随后用同一 session 重新签发 access + refresh。
func (a *AuthUsecase) RefreshToken(ctx context.Context, sessionID string) (*gen.Session, error) {
	accessNoise, err := auth2.NewNoise()
	if err != nil {
		return nil, ErrSystem(err)
	}
	refreshNoise, err := auth2.NewNoise()
	if err != nil {
		return nil, ErrSystem(err)
	}
	session, err := a.auth.Refresh(ctx, sessionID, accessNoise, refreshNoise)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return session, nil
}

func (a *AuthUsecase) ListLoginDevice(ctx context.Context, userId string) ([]*v1.LoginDevice, error) {
	auths, err := a.auth.ListAuth(ctx, userId)
	if err != nil {
		return nil, ErrSystem(err)
	}
	list := make([]*v1.LoginDevice, 0, len(auths))
	for _, authInfo := range auths {
		lastIP := authInfo.LastIP
		if lastIP == "" {
			lastIP = authInfo.IP
		}
		lastActive := authInfo.CreateTime
		if authInfo.LastActiveAt != nil && authInfo.LastActiveAt.After(lastActive) {
			lastActive = *authInfo.LastActiveAt
		}
		list = append(list, &v1.LoginDevice{
			LoginTime:      timestamppb.New(authInfo.CreateTime),
			Device:         authInfo.Device,
			Ip:             authInfo.IP,
			DeviceId:       authInfo.DeviceID,
			SessionId:      authInfo.ID,
			UpdateTime:     timestamppb.New(authInfo.UpdateTime),
			UserAgent:      authInfo.UserAgent,
			DeviceType:     DeviceType(authInfo.UserAgent, authInfo.Device),
			IpScope:        IPScope(lastIP),
			LastActiveTime: timestamppb.New(lastActive),
			LastIp:         lastIP,
			LoginMethod:    authInfo.LoginMethod,
			ExpireTime:     timestamppb.New(authInfo.ExpiresAt),
		})
	}
	// 最近活跃的排前面。
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].LastActiveTime.AsTime().After(list[j].LastActiveTime.AsTime())
	})
	return list, nil
}

func (a *AuthUsecase) Logout(ctx context.Context, userID string, sessionID *string) error {
	err := a.auth.DeleteAuth(ctx, userID, sessionID)
	if err != nil {
		return ErrSystem(err)
	}
	return nil
}

func emailCodeCacheKey(codeType EmailCodeType, email string) string {
	return fmt.Sprintf("%s:%s", codeType, strings.ToLower(email))
}
