package biz

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/gameserver"
	"momoko/pkg/mgp"
	"momoko/pkg/mgp/games"
)

// 通行证与游戏之间只有使用权限（见 design/game/PASSPORT.md）：
//   - 服务器的使用权限 passport_access：public 公开（所有通行证用户都能用）/ invite 仅邀请；
//   - 仅邀请的服务器，加入了的人能用（passport_grants：接受邀请或管理员添加；管理员可以把人移出）；
//   - 不让某人玩就在游戏里封禁，通行证这边不另做一套。
// 游戏账号由游戏按通行证用户 id 管：玩家用启动票据登录时游戏找到或新建他的号；Momoko 要用时经 MGP 问游戏
// （GET /passport/users/{uid}），读到的账号摘要缓存在游玩记录 passport_plays 里。

// 服务器的使用权限（game_servers.passport_access）。
const (
	PassportAccessPublic = "public"
	PassportAccessInvite = "invite"
)

// 用户能不能用一台服务器。
const (
	passportAccessOK   = "ok"
	passportAccessNone = "no_access"
)

// passportAccessOf 用户能不能用服务器（g 为他在这台服务器上的使用权限，没有为 nil）。
func passportAccessOf(s *gen.GameServer, g *gen.PassportGrant) string {
	if s.PassportAccess == gameserver.PassportAccessPublic || g != nil {
		return passportAccessOK
	}
	return passportAccessNone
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

// requireGame 用户能用的服务器与他的使用权限：不存在为 ErrPassportGameNotFound，不能用为 ErrPassportGameNoAccess。
func (uc *PassportUsecase) requireGame(ctx context.Context, userID, serverID string) (*gen.GameServer, *gen.PassportGrant, error) {
	s, err := uc.usableServer(ctx, serverID)
	if err != nil {
		return nil, nil, err
	}
	g, err := grantOf(ctx, uc.repo, userID, s.ID)
	if err != nil {
		return nil, nil, err
	}
	if passportAccessOf(s, g) != passportAccessOK {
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
func (uc *PassportUsecase) gameProto(ctx context.Context, s *gen.GameServer, g *gen.PassportGrant, p *gen.PassportPlay, selfService map[string]int) *v1.PassportGame {
	out := &v1.PassportGame{
		Server:      uc.servers.Brief(ctx, s),
		Account:     playAccount(p),
		Access:      passportAccessSource(g),
		SelfService: int32(selfService[s.ID]),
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

// Games 我现在能用的服务器：玩过的在前（按最近使用倒序），其余按名称；q 搜索名称、标签、游戏，game 只看这款游戏，
// played 只看玩过的。账号摘要用游玩记录里的缓存（进游戏空间或首页卡片时刷新）。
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
	kinds := map[string]*v1.PassportGameKind{}
	var matched []*gen.GameServer
	for _, s := range all {
		if !passportServerUsable(s) || passportAccessOf(s, grants[s.ID]) != passportAccessOK {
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
		out.Items = append(out.Items, uc.gameProto(ctx, s, grants[s.ID], plays[s.ID], ss))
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
	out.Game = uc.gameProto(ctx, s, g, play, ss)
	if err == nil {
		out.Game.Account = gameAccountProto(p)
	}
	if !full {
		return out, nil
	}
	if play != nil {
		if err := uc.repo.TouchPlay(ctx, userID, s.ID, time.Now()); err != nil {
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
		if !ok || other.ServerID == s.ID || !passportServerUsable(os) || passportAccessOf(os, grants[os.ID]) != passportAccessOK {
			continue
		}
		out.Others = append(out.Others, uc.gameProto(ctx, os, grants[os.ID], other, ss))
	}
	return out, nil
}

// ---------------- 不能再用时踢下线 ----------------

// passportKick 把通行证用户在服务器上的游戏会话踢下线（向游戏查他的号；查不到、游戏连不上就算了，只记日志）。
func passportKick(ctx context.Context, servers *GameServerUsecase, repo PassportRepo, logger interface{ Warnf(string, ...any) }, s *gen.GameServer, userID, operator string) {
	driver, ok := games.Of(s.Game)
	if !ok {
		return
	}
	ctx = context.WithoutCancel(ctx)
	p, err := passportLookupAccount(ctx, servers, repo, userID, s)
	if err != nil || p == nil {
		if err != nil {
			logger.Warnf("kick passport user %s on server %s: look up account: %v", userID, s.ID, err)
		}
		return
	}
	client, err := servers.Client(s)
	if err != nil {
		return
	}
	err = driver.Kick(ctx, client, p.PID, mgp.OperationOptions{Operator: operator, IdempotencyKey: "passport-kick-" + uuid.NewString()})
	if err != nil && mgp.CodeOf(err) != "NOT_ONLINE" {
		logger.Warnf("kick passport user %s (pid %s) on server %s: %v", userID, p.PID, s.ID, err)
	}
}

// launchTime 游玩记录的启动时间（没有为 nil）。
func launchTime(p *gen.PassportPlay) *timestamppb.Timestamp {
	if p == nil {
		return nil
	}
	return tsOrNil(p.LastLaunchAt)
}
