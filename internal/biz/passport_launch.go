package biz

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
)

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

// launchView 一个启动目标：我能不能用、能不能启动、最近启动，以及我在游戏里的号（refresh 时向游戏查询，否则用游玩记录里的缓存；
// 缓存里还没有 pid 时也去查一次）。
func (uc *PassportUsecase) launchView(ctx context.Context, userID string, s *gen.GameServer, g *gen.PassportGrant, p *gen.PassportPlay, refresh bool) *v1.PassportLaunchServer {
	out := &v1.PassportLaunchServer{
		Server: uc.Servers().Brief(ctx, s),
		Endpoints: &v1.PassportLaunchEndpoints{
			Sdk:      clientURL(s, ClientEndpointSDK),
			Game:     clientURL(s, ClientEndpointGame),
			Resource: clientURL(s, ClientEndpointResource),
		},
		Access:       passportAccessOf(s, g),
		Ready:        launchReady(s),
		LastLaunchAt: launchTime(p),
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

// LaunchServers 我能玩的服务器（和「我的游戏」一样按权限，游戏要支持客户端启动）：玩过的在前（按最近使用倒序），其余按服务器名称。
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
	var list []*gen.GameServer
	for _, s := range all {
		if passportServerUsable(s) && clientLaunchSupported(s) && passportAccessOf(s, grants[s.ID]) == passportAccessOK {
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
		out.Servers = append(out.Servers, uc.launchView(ctx, userID, s, grants[s.ID], plays[s.ID], false))
	}
	return out, nil
}

// LaunchServer 一台服务器（单服务器客户端）：不能用时照常返回，access 为 no_access。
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
	p, err := uc.repo.PlayOf(ctx, userID, s.ID)
	if err != nil && !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}
	if err != nil {
		p = nil
	}
	return uc.launchView(ctx, userID, s, g, p, true), nil
}

// IssueLaunchTicket 为能用这台服务器的用户签发启动票据（v2，不带游戏账号；游戏服务端按通行证用户 id 找到或新建），并记一次启动。
func (uc *PassportUsecase) IssueLaunchTicket(ctx context.Context, userID, serverID string) (*v1.PassportLaunchTicket, error) {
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
	if passportAccessOf(s, g) != passportAccessOK {
		return nil, ErrPassportLaunchNoAccess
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
