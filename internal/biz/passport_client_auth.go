package biz

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/passportuser"
)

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
	g, err := grantOf(ctx, uc.repo, userID, s.ID)
	if err != nil {
		return "", err
	}
	switch {
	case s.Game != a.Game:
		return "", ErrPassportServerNotFound
	case passportAccessOf(s, g) != passportAccessOK:
		return "", ErrPassportLaunchNoAccess
	case !launchReady(s):
		return "", ErrPassportGameUnavailable
	}
	return s.ID, nil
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
