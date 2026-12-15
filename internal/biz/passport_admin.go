package biz

import (
	"context"
	"crypto/rand"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/conf"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/gameserver"
	"momoko/internal/data/ent/gen/passportinvite"
	"momoko/internal/data/ent/gen/passportplay"
	"momoko/internal/data/ent/gen/passportuser"
	auth2 "momoko/pkg/auth"
	"momoko/pkg/common"
)

// PassportAdminUsecase 用户通行证后台（PassportAdminService，主 server，权限 game:passport）。
// 通行证是玩家的账号：这里管账号本身（资料、邮箱、密码、两步验证、登录设备、登录记录、停用、注销）、游戏邀请与设置；
// 玩家在游戏里的事（封禁等）在 GM 里做，这里只列出他在用哪些服务器。每个方法对应一个接口。
type PassportAdminUsecase struct {
	servers  *GameServerUsecase
	repo     PassportRepo
	users    UserRepo
	config   ConfigRepo
	configUc *ConfigUsecase
	system   *SystemUsecase
	// 配置文件里的通行证 server
	serverEnabled bool
	listenAddr    string
	log           *log.Helper
}

func NewPassportAdminUsecase(servers *GameServerUsecase, repo PassportRepo, users UserRepo, config ConfigRepo, configUc *ConfigUsecase,
	system *SystemUsecase, c *conf.Passport, logger log.Logger) *PassportAdminUsecase {
	uc := &PassportAdminUsecase{
		servers:       servers,
		repo:          repo,
		users:         users,
		config:        config,
		configUc:      configUc,
		system:        system,
		serverEnabled: c == nil || c.Enabled == nil || *c.Enabled,
		listenAddr:    "0.0.0.0:22634",
		log:           log.NewHelper(log.With(logger, "module", "biz/passport_admin")),
	}
	if c != nil {
		if c.Addr != "" {
			uc.listenAddr = c.Addr
		}
	}
	servers.OnPassportAccessChanged(uc.accessChanged)
	return uc
}

// adminName 管理员的显示名称（停用、建邀请时记下来）。
func (uc *PassportAdminUsecase) adminName(ctx context.Context, adminID string) string {
	u, err := uc.users.FindByID(ctx, adminID)
	if err != nil {
		return ""
	}
	return passportFirst(u.Name, u.Username)
}

// passportSiteName 通行证显示名称：设置里的名称，空时用 Momoko 站点名称。
func passportSiteName(ctx context.Context, config ConfigRepo, s *v1.PassportSettings) string {
	if s.SiteName != "" {
		return s.SiteName
	}
	if site, err := config.SiteConfig(ctx); err == nil {
		return site.SiteName
	}
	return ""
}

// ---------------- 账号 ----------------

func (uc *PassportAdminUsecase) getUser(ctx context.Context, id string) (*gen.PassportUser, error) {
	u, err := uc.repo.GetUser(ctx, id)
	if gen.IsNotFound(err) {
		return nil, ErrPassportUserNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return u, nil
}

// updateUser 只写补丁里给出的字段。
func (uc *PassportAdminUsecase) updateUser(ctx context.Context, id string, p PassportUserPatch) error {
	if _, err := uc.repo.UpdateUser(ctx, id, p); err != nil {
		return ErrSystem(err)
	}
	return nil
}

func (uc *PassportAdminUsecase) signOutAll(ctx context.Context, userID string) error {
	if err := uc.repo.DeleteSessions(ctx, userID, ""); err != nil {
		return ErrSystem(err)
	}
	return nil
}

func adminUserProto(u *gen.PassportUser, sessions int) *v1.PassportAdminUser {
	return &v1.PassportAdminUser{
		Id:                  u.ID,
		Username:            u.Username,
		Name:                u.Name,
		Avatar:              u.Avatar,
		AvatarAsset:         u.AvatarAsset,
		EmailMasked:         maskEmail(u.Email),
		EmailVerified:       u.EmailVerified,
		TotpEnabled:         u.TotpSecret != "" && u.TotpEnabledAt != nil,
		Status:              string(u.Status),
		DeletionScheduledAt: tsOrNil(u.DeletionScheduledAt),
		SessionCount:        int32(sessions),
		CreateTime:          timestamppb.New(u.CreateTime),
		LastLoginAt:         tsOrNil(u.LastLoginAt),
		Balance:             u.Balance,
	}
}

func passportUserBrief(u *gen.PassportUser) *v1.PassportUserBrief {
	if u == nil {
		return nil
	}
	return &v1.PassportUserBrief{Id: u.ID, Username: u.Username, Name: u.Name, Avatar: u.Avatar, AvatarAsset: u.AvatarAsset}
}

// ListUsers 账号列表。
func (uc *PassportAdminUsecase) ListUsers(ctx context.Context, req *v1.ListPassportUsersRequest) (*v1.ListPassportUsersResponse, error) {
	page, size := pageOf(req.Page, req.PageSize, 20)
	f := PassportUserFilter{Status: req.Status, Q: strings.TrimSpace(req.Q), Offset: (page - 1) * size, Limit: size}
	users, total, err := uc.repo.ListUsers(ctx, f)
	if err != nil {
		return nil, ErrSystem(err)
	}
	counts, err := uc.repo.UserCounts(ctx, f)
	if err != nil {
		return nil, ErrSystem(err)
	}
	ids := make([]string, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	sessions, err := uc.repo.SessionCounts(ctx, ids)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListPassportUsersResponse{Items: []*v1.PassportAdminUser{}, Total: int32(total), Counts: counts}
	for _, u := range users {
		out.Items = append(out.Items, adminUserProto(u, sessions[u.ID]))
	}
	return out, nil
}

// GetUser 账号详情。
func (uc *PassportAdminUsecase) GetUser(ctx context.Context, id string) (*v1.PassportUserDetail, error) {
	u, err := uc.getUser(ctx, id)
	if err != nil {
		return nil, err
	}
	sessions, err := uc.repo.CountSessions(ctx, u.ID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.PassportUserDetail{
		User:              adminUserProto(u, sessions),
		Email:             u.Email,
		Bio:               u.Bio,
		Language:          u.Language,
		Timezone:          u.Timezone,
		PasswordUpdatedAt: tsOrNil(u.PasswordUpdatedAt),
		TotpEnabledAt:     tsOrNil(u.TotpEnabledAt),
		RecoveryCodesLeft: int32(len(u.RecoveryCodes)),
		EmailCodeLogin:    u.EmailCodeLogin,
		RegisterIp:        u.RegisterIP,
		LastLoginIp:       u.LastLoginIP,
		LastLoginDevice:   u.LastLoginDevice,
		DisabledAt:        tsOrNil(u.DisabledAt),
		DisabledByName:    u.DisabledByName,
	}
	if u.InviteID != "" {
		if inv, err := uc.repo.GetInvite(ctx, u.InviteID); err == nil {
			out.RegisterInviteCode = inv.Code
			if s, err := uc.servers.Get(ctx, inv.ServerID); err == nil {
				out.RegisterInviteServer = uc.servers.Brief(ctx, s)
			}
		}
	}
	return out, nil
}

// DisableUser 停用：不能再登录，全部设备下线。
func (uc *PassportAdminUsecase) DisableUser(ctx context.Context, adminID, id string) error {
	u, err := uc.getUser(ctx, id)
	if err != nil {
		return err
	}
	if u.Status == passportuser.StatusDisabled {
		return nil
	}
	now := time.Now()
	if err := uc.updateUser(ctx, u.ID, PassportUserPatch{
		Status:         ChangeTo(passportuser.StatusDisabled),
		DisabledAt:     ChangeTo(&now),
		DisabledByName: ChangeTo(uc.adminName(ctx, adminID)),
	}); err != nil {
		return err
	}
	if err := uc.signOutAll(ctx, u.ID); err != nil {
		return err
	}
	go passportKickAll(context.WithoutCancel(ctx), uc.servers, uc.repo, uc.log, u.ID, "通行证")
	return nil
}

// EnableUser 启用。
func (uc *PassportAdminUsecase) EnableUser(ctx context.Context, id string) error {
	u, err := uc.getUser(ctx, id)
	if err != nil {
		return err
	}
	if u.Status != passportuser.StatusDisabled {
		return nil
	}
	if err := uc.updateUser(ctx, u.ID, PassportUserPatch{
		Status:         ChangeTo(passportuser.StatusActive),
		DisabledAt:     ChangeTo[*time.Time](nil),
		DisabledByName: ChangeTo(""),
	}); err != nil {
		return err
	}
	passportNotify(ctx, uc.repo, uc.log, u.ID, PassportMsgAccountEnabled, "", nil)
	return nil
}

// 管理员重置时生成的临时密码。
const (
	tempPasswordAlphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	tempPasswordLen      = 12
)

func newTempPassword() (string, error) {
	var b strings.Builder
	n := big.NewInt(int64(len(tempPasswordAlphabet)))
	for i := 0; i < tempPasswordLen; i++ {
		k, err := rand.Int(rand.Reader, n)
		if err != nil {
			return "", err
		}
		b.WriteByte(tempPasswordAlphabet[k.Int64()])
	}
	return b.String(), nil
}

// ResetPassword 重置密码：生成临时密码（只返回这一次），全部设备下线。
func (uc *PassportAdminUsecase) ResetPassword(ctx context.Context, id string) (*v1.ResetPassportUserPasswordResponse, error) {
	u, err := uc.getUser(ctx, id)
	if err != nil {
		return nil, err
	}
	password, err := newTempPassword()
	if err != nil {
		return nil, ErrSystem(err)
	}
	hash, err := auth2.HashPassword(password)
	if err != nil {
		return nil, ErrSystem(err)
	}
	now := time.Now()
	if err := uc.updateUser(ctx, u.ID, PassportUserPatch{Password: ChangeTo(hash), PasswordUpdatedAt: ChangeTo(&now)}); err != nil {
		return nil, err
	}
	if err := uc.signOutAll(ctx, u.ID); err != nil {
		return nil, err
	}
	passportNotify(ctx, uc.repo, uc.log, u.ID, PassportMsgPasswordReset, "", map[string]string{"by": "admin"})
	return &v1.ResetPassportUserPasswordResponse{Password: password}, nil
}

// SetEmail 修改邮箱（空为清除；不能与别的账号重复），verified 时直接标为已验证。
func (uc *PassportAdminUsecase) SetEmail(ctx context.Context, req *v1.SetPassportUserEmailRequest) error {
	u, err := uc.getUser(ctx, req.Id)
	if err != nil {
		return err
	}
	email := strings.TrimSpace(req.Email)
	if email != "" {
		if email, err = normalizeEmail(email); err != nil {
			return err
		}
		if other, err := uc.repo.FindUserByEmail(ctx, email); err == nil && other.ID != u.ID {
			return ErrPassportEmailTaken
		} else if err != nil && !gen.IsNotFound(err) {
			return ErrSystem(err)
		}
	}
	old := u.Email
	if err := uc.updateUser(ctx, u.ID, PassportUserPatch{Email: ChangeTo(email), EmailVerified: ChangeTo(email != "" && req.Verified)}); err != nil {
		return err
	}
	if !strings.EqualFold(old, email) {
		passportNotify(ctx, uc.repo, uc.log, u.ID, PassportMsgEmailChanged, "", map[string]string{"old": maskEmail(old), "new": maskEmail(email), "by": "admin"})
	}
	return nil
}

// DisableTotp 关闭两步验证（恢复码一起作废）。
func (uc *PassportAdminUsecase) DisableTotp(ctx context.Context, id string) error {
	u, err := uc.getUser(ctx, id)
	if err != nil {
		return err
	}
	if u.TotpSecret == "" && u.TotpEnabledAt == nil {
		return ErrPassportTotpDisabled
	}
	if err := uc.updateUser(ctx, u.ID, PassportUserPatch{
		TotpSecret:    ChangeTo(""),
		TotpEnabledAt: ChangeTo[*time.Time](nil),
		RecoveryCodes: ChangeTo[[]string](nil),
	}); err != nil {
		return err
	}
	passportNotify(ctx, uc.repo, uc.log, u.ID, PassportMsgTotpDisabled, "", map[string]string{"by": "admin"})
	return nil
}

// CancelDeletion 撤销玩家申请的注销。
func (uc *PassportAdminUsecase) CancelDeletion(ctx context.Context, id string) error {
	u, err := uc.getUser(ctx, id)
	if err != nil {
		return err
	}
	if u.DeletionScheduledAt == nil {
		return nil
	}
	if err := uc.updateUser(ctx, u.ID, PassportUserPatch{DeletionScheduledAt: ChangeTo[*time.Time](nil)}); err != nil {
		return err
	}
	passportNotify(ctx, uc.repo, uc.log, u.ID, PassportMsgDeletionCancelled, "", map[string]string{"by": "admin"})
	return nil
}

// DeleteUser 立即删除账号（游戏里的数据不动）。
func (uc *PassportAdminUsecase) DeleteUser(ctx context.Context, id string) error {
	u, err := uc.getUser(ctx, id)
	if err != nil {
		return err
	}
	passportKickAll(ctx, uc.servers, uc.repo, uc.log, u.ID, "通行证")
	if err := uc.repo.DeleteUserCascade(ctx, u.ID); err != nil {
		return ErrSystem(err)
	}
	uc.configUc.deleteMedia(ctx, u.AvatarKey)
	return nil
}

// ---------------- 登录设备 ----------------

// ListSessions 登录中的设备（最近登录的在前）。
func (uc *PassportAdminUsecase) ListSessions(ctx context.Context, id string) (*v1.ListPassportUserSessionsResponse, error) {
	u, err := uc.getUser(ctx, id)
	if err != nil {
		return nil, err
	}
	list, err := uc.repo.ListSessions(ctx, u.ID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	now := time.Now()
	out := &v1.ListPassportUserSessionsResponse{Items: []*v1.PassportAdminSession{}}
	for _, s := range list {
		if !s.ExpiresAt.After(now) {
			continue
		}
		out.Items = append(out.Items, &v1.PassportAdminSession{
			Id:             s.ID,
			Device:         s.Device,
			DeviceType:     DeviceType(s.UserAgent, s.Device),
			Ip:             s.IP,
			LastIp:         s.LastIP,
			LoginMethod:    s.LoginMethod,
			CreateTime:     timestamppb.New(s.CreateTime),
			LastActiveTime: tsOrNil(s.LastActiveAt),
		})
	}
	return out, nil
}

// RevokeSessions 全部下线。
func (uc *PassportAdminUsecase) RevokeSessions(ctx context.Context, id string) error {
	u, err := uc.getUser(ctx, id)
	if err != nil {
		return err
	}
	return uc.signOutAll(ctx, u.ID)
}

// RevokeSession 一台设备下线。
func (uc *PassportAdminUsecase) RevokeSession(ctx context.Context, id, sessionID string) error {
	u, err := uc.getUser(ctx, id)
	if err != nil {
		return err
	}
	if err := uc.repo.DeleteSession(ctx, u.ID, sessionID); gen.IsNotFound(err) {
		return ErrPassportSessionNotFound
	} else if err != nil {
		return ErrSystem(err)
	}
	return nil
}

// ---------------- 登录记录 ----------------

// ListLoginLogs 登录记录（含失败），从新到旧分页。
func (uc *PassportAdminUsecase) ListLoginLogs(ctx context.Context, req *v1.ListPassportUserLoginLogsRequest) (*v1.ListPassportUserLoginLogsResponse, error) {
	u, err := uc.getUser(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	page, size := pageOf(req.Page, req.PageSize, 20)
	list, total, err := uc.repo.LoginLogPage(ctx, u.ID, (page-1)*size, size)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListPassportUserLoginLogsResponse{Items: []*v1.PassportAdminLoginLog{}, Total: int32(total)}
	for _, l := range list {
		out.Items = append(out.Items, &v1.PassportAdminLoginLog{
			Id:         l.ID,
			Method:     l.Method,
			Success:    l.Success,
			Reason:     l.ErrorCode,
			Ip:         l.IP,
			Device:     l.Device,
			DeviceType: DeviceType(l.UserAgent, l.Device),
			Time:       timestamppb.New(l.CreateTime),
		})
	}
	return out, nil
}

// ---------------- 他能玩的服务器 ----------------

// adminGameAccount 记录里缓存的游戏账号（还没查到过为 nil）。
func adminGameAccount(p *gen.PassportPlay) *v1.PassportAdminGameAccount {
	if p == nil || p.PlayerID == "" {
		return nil
	}
	return &v1.PassportAdminGameAccount{
		PlayerId:    p.PlayerID,
		DisplayId:   p.DisplayID,
		Nickname:    p.Nickname,
		Level:       int32(p.Level),
		AvatarAsset: p.AvatarAsset,
	}
}

// adminBanProto 记录上的封禁（没有封禁为 nil；过了截止时间的 active 为 false）。
func adminBanProto(p *gen.PassportPlay, now time.Time) *v1.PassportGameBan {
	if p == nil || p.Status != passportplay.StatusBanned {
		return nil
	}
	return &v1.PassportGameBan{
		Until:    tsOrNil(p.BanUntil),
		Reason:   p.BanReason,
		Operator: p.BannedBy,
		BannedAt: tsOrNil(p.BannedAt),
		Active:   passportBanned(p, now),
	}
}

// inviteCodes 邀请 id 对应的邀请码（管理员添加的、邀请已删除的为空），同一次请求里缓存。
func (uc *PassportAdminUsecase) inviteCodes(ctx context.Context) func(string) string {
	codes := map[string]string{}
	return func(inviteID string) string {
		if inviteID == "" {
			return ""
		}
		if code, ok := codes[inviteID]; ok {
			return code
		}
		code := ""
		if inv, err := uc.repo.GetInvite(ctx, inviteID); err == nil {
			code = inv.Code
		}
		codes[inviteID] = code
		return code
	}
}

// ListUserGames 加入过（接受邀请或管理员添加）或用过的服务器：他在每台上的状态、封禁、游戏里的号；用过的在前（按最近使用），
// 其余按加入的时间（新的在前）。
func (uc *PassportAdminUsecase) ListUserGames(ctx context.Context, id string) (*v1.ListPassportUserGamesResponse, error) {
	u, err := uc.getUser(ctx, id)
	if err != nil {
		return nil, err
	}
	plays, err := uc.repo.PlaysOfUser(ctx, u.ID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	grants, err := uc.repo.GrantsOfUser(ctx, u.ID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	servers := passportServerMap(ctx, uc.servers)
	grantOn := make(map[string]*gen.PassportGrant, len(grants))
	for _, g := range grants {
		grantOn[g.ServerID] = g
	}
	inviteCode := uc.inviteCodes(ctx)
	now := time.Now()
	game := func(serverID string, p *gen.PassportPlay) *v1.PassportUserGame {
		g := grantOn[serverID]
		out := &v1.PassportUserGame{
			LastLaunchAt: launchTime(p),
			Account:      adminGameAccount(p),
			Ban:          adminBanProto(p, now),
		}
		if s, ok := servers[serverID]; ok {
			out.Server = uc.servers.Brief(ctx, s)
			out.ServerAccess = string(s.PassportAccess)
			out.State = passportAccessOf(s, g, p, now)
		} else {
			out.Server = &v1.GameServerBrief{Id: serverID, Tags: []string{}, Online: -1, Registered: -1}
		}
		if g != nil {
			out.JoinedAt, out.InviteCode = timestamppb.New(g.CreateTime), inviteCode(g.InviteID)
		}
		return out
	}
	out := &v1.ListPassportUserGamesResponse{Items: make([]*v1.PassportUserGame, 0, len(plays)+len(grants))}
	played := make(map[string]bool, len(plays))
	for _, p := range plays {
		out.Items = append(out.Items, game(p.ServerID, p))
		played[p.ServerID] = true
	}
	for _, g := range grants {
		if !played[g.ServerID] {
			out.Items = append(out.Items, game(g.ServerID, nil))
		}
	}
	return out, nil
}

// ListServerUsers 用过一台服务器的通行证用户（他在这台服务器上有记录）与各自的状态，最近使用的在前；
// q 按用户名、昵称、邮箱、id 筛选，state 为空是全部，ok / banned / no_access 按状态。
func (uc *PassportAdminUsecase) ListServerUsers(ctx context.Context, req *v1.ListPassportServerUsersRequest) (*v1.ListPassportServerUsersResponse, error) {
	s, err := uc.servers.Get(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	switch req.State {
	case "", passportAccessOK, passportAccessBanned, passportAccessNone:
	default:
		return nil, ErrPassportInvalidArgument
	}
	page, size := pageOf(req.Page, req.PageSize, 20)
	f := PassportServerUserFilter{
		ServerID:   s.ID,
		InviteOnly: s.PassportAccess == gameserver.PassportAccessInvite,
		State:      req.State,
		Now:        time.Now(),
		Offset:     (page - 1) * size,
		Limit:      size,
	}
	if q := strings.TrimSpace(req.Q); q != "" {
		if f.UserIDs, err = uc.repo.SearchUserIDs(ctx, q, 1000); err != nil {
			return nil, ErrSystem(err)
		}
	}
	counts, err := uc.repo.ServerPlayCounts(ctx, f)
	if err != nil {
		return nil, ErrSystem(err)
	}
	plays, total, err := uc.repo.ServerPlays(ctx, f)
	if err != nil {
		return nil, ErrSystem(err)
	}
	ids := make([]string, 0, len(plays))
	for _, p := range plays {
		ids = append(ids, p.UserID)
	}
	users, err := uc.repo.UsersByID(ctx, ids)
	if err != nil {
		return nil, ErrSystem(err)
	}
	userOf := make(map[string]*gen.PassportUser, len(users))
	for _, u := range users {
		userOf[u.ID] = u
	}
	sessions, err := uc.repo.SessionCounts(ctx, ids)
	if err != nil {
		return nil, ErrSystem(err)
	}
	grants, err := uc.repo.GrantsOn(ctx, s.ID, ids)
	if err != nil {
		return nil, ErrSystem(err)
	}
	grantOf := make(map[string]*gen.PassportGrant, len(grants))
	for _, g := range grants {
		grantOf[g.UserID] = g
	}
	inviteCode := uc.inviteCodes(ctx)
	out := &v1.ListPassportServerUsersResponse{Items: make([]*v1.PassportServerUser, 0, len(plays)), Total: int32(total), Counts: counts}
	for _, p := range plays {
		u := userOf[p.UserID]
		if u == nil {
			continue
		}
		g := grantOf[p.UserID]
		item := &v1.PassportServerUser{
			User:         adminUserProto(u, sessions[u.ID]),
			State:        passportAccessOf(s, g, p, f.Now),
			Ban:          adminBanProto(p, f.Now),
			LastLaunchAt: launchTime(p),
			Account:      adminGameAccount(p),
		}
		if g != nil {
			item.JoinedAt, item.InviteCode = timestamppb.New(g.CreateTime), inviteCode(g.InviteID)
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// BanUserGame 封禁：禁止用户使用一台服务器到 until（不填为永久），记在他在这台服务器上的记录里（没有记录时新建；已经封禁的改成这次的）。
// 之后申请启动票据、Hook 包、游戏空间、自助、兑换码都被拒绝；正在玩的踢下线（后台进行）。游戏里的号和数据不动。
func (uc *PassportAdminUsecase) BanUserGame(ctx context.Context, adminID string, req *v1.BanPassportUserGameRequest) error {
	u, err := uc.getUser(ctx, req.UserId)
	if err != nil {
		return err
	}
	s, err := uc.servers.Get(ctx, req.ServerId)
	if err != nil {
		return err
	}
	if !passportServerUsable(s) {
		return ErrPassportGameUnavailable
	}
	now := time.Now()
	var until *time.Time
	if req.Until != nil {
		t := req.Until.AsTime()
		until = &t
	}
	reason := strings.TrimSpace(req.Reason)
	if !passportBanValid(until, reason, now) {
		return ErrPassportBanInvalid
	}
	return passportBan(ctx, uc.servers, uc.repo, uc.log, s, u.ID, until, reason, uc.adminName(ctx, adminID), now)
}

// UnbanUserGame 解除用户在一台服务器上的封禁；没有在封禁（含已经到期）时 ErrPassportNotBanned。
func (uc *PassportAdminUsecase) UnbanUserGame(ctx context.Context, userID, serverID string) error {
	u, err := uc.getUser(ctx, userID)
	if err != nil {
		return err
	}
	s, err := uc.servers.Get(ctx, serverID)
	if err != nil {
		return err
	}
	p, err := playOf(ctx, uc.repo, u.ID, s.ID)
	if err != nil {
		return err
	}
	if !passportBanned(p, time.Now()) {
		return ErrPassportNotBanned
	}
	if _, err := uc.repo.UnbanPlay(ctx, u.ID, s.ID); err != nil {
		return ErrSystem(err)
	}
	return nil
}

// inviteOnlyServer 管理员把人加进 / 移出的服务器：要能用通行证玩，并且是仅邀请的（公开的服务器所有人都能玩）。
func (uc *PassportAdminUsecase) inviteOnlyServer(ctx context.Context, serverID string) (*gen.GameServer, error) {
	s, err := uc.servers.Get(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if !passportServerUsable(s) {
		return nil, ErrPassportGameUnavailable
	}
	if s.PassportAccess != gameserver.PassportAccessInvite {
		return nil, ErrPassportServerPublic
	}
	return s, nil
}

// AddUserGame 把用户加进一台仅邀请的服务器（不用邀请码）。
func (uc *PassportAdminUsecase) AddUserGame(ctx context.Context, userID, serverID string) error {
	u, err := uc.getUser(ctx, userID)
	if err != nil {
		return err
	}
	s, err := uc.inviteOnlyServer(ctx, serverID)
	if err != nil {
		return err
	}
	if g, err := grantOf(ctx, uc.repo, u.ID, s.ID); err != nil {
		return err
	} else if g != nil {
		return ErrPassportServerJoined
	}
	if err := uc.repo.AddGrant(ctx, &gen.PassportGrant{ID: uuid.NewString(), UserID: u.ID, ServerID: s.ID}); err != nil {
		if gen.IsConstraintError(err) {
			return ErrPassportServerJoined
		}
		return ErrSystem(err)
	}
	return nil
}

// RemoveUserGame 把用户移出一台仅邀请的服务器：之后打不开这台服务器，正在玩的话踢下线（后台进行）；游戏里的号和数据不动。
func (uc *PassportAdminUsecase) RemoveUserGame(ctx context.Context, userID, serverID string) error {
	u, err := uc.getUser(ctx, userID)
	if err != nil {
		return err
	}
	s, err := uc.servers.Get(ctx, serverID)
	if err != nil {
		return err
	}
	removed, err := uc.repo.RemoveGrant(ctx, u.ID, s.ID)
	if err != nil {
		return ErrSystem(err)
	}
	if !removed {
		return ErrPassportServerNotJoined
	}
	if s.PassportAccess == gameserver.PassportAccessInvite {
		go passportKick(context.WithoutCancel(ctx), uc.servers, uc.repo, uc.log, s, u.ID, "通行证")
	}
	return nil
}

// ---------------- 邀请 ----------------

// inviteEmailURL 邀请邮件里的邀请链接（发邮件前已确认用户端对外地址设置过）。
func (uc *PassportAdminUsecase) inviteEmailURL(ctx context.Context, code string) (string, error) {
	site, err := PassportURL(ctx, uc.config)
	if err != nil {
		return "", err
	}
	return site + "/invite/" + code, nil
}

func (uc *PassportAdminUsecase) inviteProto(ctx context.Context, i *gen.PassportInvite, servers map[string]*gen.GameServer) *v1.PassportInvite {
	out := &v1.PassportInvite{
		Id:            i.ID,
		Code:          i.Code,
		Kind:          string(i.Kind),
		Email:         i.Email,
		MaxUses:       int32(i.MaxUses),
		Used:          int32(i.Used),
		ExpiresAt:     tsOrNil(i.ExpiresAt),
		Note:          i.Note,
		State:         inviteState(i, time.Now()),
		CreatedByName: i.CreatedByName,
		CreateTime:    timestamppb.New(i.CreateTime),
		EmailedAt:     tsOrNil(i.EmailedAt),
	}
	if s, ok := servers[i.ServerID]; ok {
		out.Server = uc.servers.Brief(ctx, s)
	} else {
		out.Server = &v1.GameServerBrief{Id: i.ServerID, Tags: []string{}, Online: -1, Registered: -1}
	}
	if i.UserID != "" {
		if u, err := uc.repo.GetUser(ctx, i.UserID); err == nil {
			out.User = passportUserBrief(u)
		}
	}
	return out
}

func (uc *PassportAdminUsecase) getInvite(ctx context.Context, id string) (*gen.PassportInvite, error) {
	inv, err := uc.repo.GetInvite(ctx, id)
	if gen.IsNotFound(err) {
		return nil, ErrPassportInviteNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return inv, nil
}

// ListInvites 邀请列表。
func (uc *PassportAdminUsecase) ListInvites(ctx context.Context, req *v1.ListPassportInvitesRequest) (*v1.ListPassportInvitesResponse, error) {
	page, size := pageOf(req.Page, req.PageSize, 20)
	list, total, err := uc.repo.ListInvites(ctx, PassportInviteFilter{
		ServerID: strings.TrimSpace(req.ServerId),
		Kind:     req.Kind,
		State:    req.State,
		Q:        strings.TrimSpace(req.Q),
		Now:      time.Now(),
		Offset:   (page - 1) * size,
		Limit:    size,
	})
	if err != nil {
		return nil, ErrSystem(err)
	}
	servers := passportServerMap(ctx, uc.servers)
	out := &v1.ListPassportInvitesResponse{Items: []*v1.PassportInvite{}, Total: int32(total)}
	for _, i := range list {
		out.Items = append(out.Items, uc.inviteProto(ctx, i, servers))
	}
	return out, nil
}

// GetInvite 一个邀请。
func (uc *PassportAdminUsecase) GetInvite(ctx context.Context, id string) (*v1.PassportInvite, error) {
	inv, err := uc.getInvite(ctx, id)
	if err != nil {
		return nil, err
	}
	return uc.inviteProto(ctx, inv, passportServerMap(ctx, uc.servers)), nil
}

// ListInviteUses 接受了这个邀请的人（新的在前）。
func (uc *PassportAdminUsecase) ListInviteUses(ctx context.Context, id string) (*v1.ListPassportInviteUsesResponse, error) {
	inv, err := uc.getInvite(ctx, id)
	if err != nil {
		return nil, err
	}
	grants, err := uc.repo.GrantsOfInvite(ctx, inv.ID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListPassportInviteUsesResponse{Items: []*v1.PassportInviteUse{}}
	for _, g := range grants {
		use := &v1.PassportInviteUse{Time: timestamppb.New(g.CreateTime)}
		if u, err := uc.repo.GetUser(ctx, g.UserID); err == nil {
			use.User = passportUserBrief(u)
		}
		out.Items = append(out.Items, use)
	}
	return out, nil
}

// customInviteCode 自定义邀请码：4–32 位字母、数字、- 或 _（保存为大写）。
var customInviteCode = regexp.MustCompile(`^[A-Z0-9_-]{4,32}$`)

// maxInviteTargets 一次最多给多少人建指定人邀请。
const maxInviteTargets = 200

// inviteTarget 指定人邀请的一个人：已有账号（邮箱为他的邮箱，可空）或一个邮箱。
type inviteTarget struct {
	User  *gen.PassportUser
	Email string
}

// CreateInvites 新建邀请：多人邀请一个；指定人邀请每人一个，send_email 时给有邮箱的人发邀请邮件
// （发不出去的记在 email_errors 里，邀请照样建好）。
func (uc *PassportAdminUsecase) CreateInvites(ctx context.Context, adminID string, req *v1.CreatePassportInvitesRequest) (*v1.CreatePassportInvitesResponse, error) {
	s, err := uc.servers.Get(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	note := strings.TrimSpace(req.Note)
	if req.ExpiresDays < 0 || req.ExpiresDays > 3650 || len([]rune(note)) > 200 {
		return nil, ErrPassportInvalidArgument
	}
	var expires *time.Time
	if req.ExpiresDays > 0 {
		at := time.Now().Add(time.Duration(req.ExpiresDays) * 24 * time.Hour)
		expires = &at
	}
	creatorName := uc.adminName(ctx, adminID)
	newInvite := func(code string) *gen.PassportInvite {
		return &gen.PassportInvite{
			ID:            uuid.NewString(),
			Code:          code,
			ServerID:      s.ID,
			ExpiresAt:     expires,
			Note:          note,
			CreatedBy:     adminID,
			CreatedByName: creatorName,
		}
	}
	var list []*gen.PassportInvite
	var targets []inviteTarget
	switch req.Kind {
	case string(passportinvite.KindOpen):
		if req.MaxUses < 0 || req.MaxUses > 1000000 {
			return nil, ErrPassportInvalidArgument
		}
		code, err := uc.openInviteCode(ctx, req.Code)
		if err != nil {
			return nil, err
		}
		inv := newInvite(code)
		inv.Kind, inv.MaxUses = passportinvite.KindOpen, int(req.MaxUses)
		list = append(list, inv)
	case string(passportinvite.KindPersonal):
		if targets, err = uc.inviteTargets(ctx, req.UserIds, req.Emails); err != nil {
			return nil, err
		}
		if req.SendEmail {
			if err := uc.canSendInviteEmail(ctx); err != nil {
				return nil, err
			}
		}
		for _, t := range targets {
			code, err := uc.freeInviteCode(ctx)
			if err != nil {
				return nil, err
			}
			inv := newInvite(code)
			inv.Kind, inv.MaxUses, inv.Email = passportinvite.KindPersonal, 1, t.Email
			if t.User != nil {
				inv.UserID = t.User.ID
			}
			list = append(list, inv)
		}
	default:
		return nil, ErrPassportInvalidArgument
	}
	created, err := uc.repo.CreateInvites(ctx, list)
	if gen.IsConstraintError(err) {
		return nil, ErrPassportInviteCodeTaken
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.CreatePassportInvitesResponse{Items: []*v1.PassportInvite{}, EmailErrors: map[string]string{}}
	if req.SendEmail && req.Kind == string(passportinvite.KindPersonal) {
		for i, inv := range created {
			if inv.Email == "" {
				continue
			}
			if err := uc.sendInviteEmail(ctx, inv, s, targets[i].User); err != nil {
				out.EmailErrors[inv.Email] = err.Error()
				continue
			}
			now := time.Now()
			inv.EmailedAt = &now
		}
	}
	servers := map[string]*gen.GameServer{s.ID: s}
	for _, inv := range created {
		out.Items = append(out.Items, uc.inviteProto(ctx, inv, servers))
	}
	return out, nil
}

// openInviteCode 多人邀请的邀请码：填了就检查格式与重复，没填自动生成。
func (uc *PassportAdminUsecase) openInviteCode(ctx context.Context, custom string) (string, error) {
	code := normalizeInviteCode(custom)
	if code == "" {
		return uc.freeInviteCode(ctx)
	}
	if !customInviteCode.MatchString(code) {
		return "", ErrPassportInvalidArgument
	}
	if _, err := uc.repo.GetInviteByCode(ctx, code); err == nil {
		return "", ErrPassportInviteCodeTaken
	} else if !gen.IsNotFound(err) {
		return "", ErrSystem(err)
	}
	return code, nil
}

// inviteTargets 指定人邀请的人：已有账号在前，与某个已有账号邮箱相同（不区分大小写）的邮箱不再另算。
func (uc *PassportAdminUsecase) inviteTargets(ctx context.Context, userIDs, emails []string) ([]inviteTarget, error) {
	var out []inviteTarget
	seenUser, seenEmail := map[string]bool{}, map[string]bool{}
	for _, id := range userIDs {
		id = strings.TrimSpace(id)
		if id == "" || seenUser[id] {
			continue
		}
		u, err := uc.getUser(ctx, id)
		if err != nil {
			return nil, err
		}
		seenUser[id] = true
		if u.Email != "" {
			seenEmail[strings.ToLower(u.Email)] = true
		}
		out = append(out, inviteTarget{User: u, Email: u.Email})
	}
	for _, e := range emails {
		if e = strings.TrimSpace(e); e == "" {
			continue
		}
		email, err := normalizeEmail(e)
		if err != nil {
			return nil, err
		}
		if seenEmail[strings.ToLower(email)] {
			continue
		}
		seenEmail[strings.ToLower(email)] = true
		out = append(out, inviteTarget{Email: email})
	}
	if len(out) == 0 || len(out) > maxInviteTargets {
		return nil, ErrPassportInvalidArgument
	}
	return out, nil
}

// freeInviteCode 生成一个还没被用过的邀请码。
func (uc *PassportAdminUsecase) freeInviteCode(ctx context.Context) (string, error) {
	for i := 0; i < 5; i++ {
		code, err := newInviteCode()
		if err != nil {
			return "", ErrSystem(err)
		}
		if _, err := uc.repo.GetInviteByCode(ctx, code); gen.IsNotFound(err) {
			return code, nil
		} else if err != nil {
			return "", ErrSystem(err)
		}
	}
	return "", ErrPassportInviteCodeTaken
}

// canSendInviteEmail 发邀请邮件要配置了邮件和用户端对外地址（邮件里放邀请链接）。
func (uc *PassportAdminUsecase) canSendInviteEmail(ctx context.Context) error {
	if !passportEmailEnabled(ctx, uc.config) {
		return ErrPassportEmailUnavailable
	}
	if site, err := PassportURL(ctx, uc.config); err != nil || site == "" {
		return ErrPassportURLUnset
	}
	return nil
}

// sendInviteEmail 发邀请邮件（模板「通行证 · 游戏邀请」），发出后记下时间。
func (uc *PassportAdminUsecase) sendInviteEmail(ctx context.Context, inv *gen.PassportInvite, s *gen.GameServer, u *gen.PassportUser) error {
	settings := passportSettings(ctx, uc.config, uc.log)
	game := gameNameOf(s)
	expires := "长期有效"
	if inv.ExpiresAt != nil {
		expires = inv.ExpiresAt.In(uc.servers.Location(s)).Format("2006-01-02 15:04") + " 前有效"
	}
	name := ""
	if u != nil {
		name = displayName(u)
	}
	link, err := uc.inviteEmailURL(ctx, inv.Code)
	if err != nil {
		return err
	}
	data := map[string]string{
		"site":    passportSiteName(ctx, uc.config, settings),
		"email":   inv.Email,
		"name":    name,
		"server":  s.Name,
		"game":    passportFirst(game, s.Game),
		"code":    inv.Code,
		"url":     link,
		"expires": expires,
	}
	if err := uc.system.SendEmail(ctx, v1.EmailTemplateType_EmailTemplateType_PassportGameInvite, inv.Email, data); err != nil {
		uc.log.Warnf("send passport invite %s to %s: %v", inv.ID, inv.Email, err)
		return err
	}
	if err := uc.repo.MarkInviteEmailed(ctx, inv.ID, time.Now()); err != nil {
		uc.log.Warnf("mark passport invite %s emailed: %v", inv.ID, err)
	}
	return nil
}

// RevokeInvite 作废邀请（已经接受了的人照样能用）。
func (uc *PassportAdminUsecase) RevokeInvite(ctx context.Context, id string) error {
	if _, err := uc.repo.RevokeInvite(ctx, id); gen.IsNotFound(err) {
		return ErrPassportInviteNotFound
	} else if err != nil {
		return ErrSystem(err)
	}
	return nil
}

// SendInvite 发邀请邮件：指定人邀请、有邮箱、还可用时。
func (uc *PassportAdminUsecase) SendInvite(ctx context.Context, id string) error {
	inv, err := uc.getInvite(ctx, id)
	if err != nil {
		return err
	}
	if inv.Kind != passportinvite.KindPersonal || inv.Email == "" || inviteState(inv, time.Now()) != inviteActive {
		return ErrPassportInvalidArgument
	}
	if err := uc.canSendInviteEmail(ctx); err != nil {
		return err
	}
	s, err := uc.servers.Get(ctx, inv.ServerID)
	if err != nil {
		return err
	}
	var u *gen.PassportUser
	if inv.UserID != "" {
		u, _ = uc.repo.GetUser(ctx, inv.UserID)
	}
	if err := uc.sendInviteEmail(ctx, inv, s, u); err != nil {
		return ErrPassportInviteEmailFailed
	}
	return nil
}

// ---------------- 选服务器 ----------------

// SearchServers 搜索服务器（建邀请、筛选邀请用）。
func (uc *PassportAdminUsecase) SearchServers(ctx context.Context, req *v1.SearchGameServersRequest) (*v1.SearchGameServersResponse, error) {
	return uc.servers.Search(ctx, req.Q, req.Game, int(req.Limit), nil)
}

// ---------------- 设置 ----------------

// GetSettings 通行证设置与配置文件里的通行证 server 信息。
func (uc *PassportAdminUsecase) GetSettings(ctx context.Context) *v1.GetPassportSettingsResponse {
	site, _ := PassportURL(ctx, uc.config)
	return &v1.GetPassportSettingsResponse{
		Settings:            passportSettings(ctx, uc.config, uc.log),
		ServerEnabled:       uc.serverEnabled,
		ListenAddr:          uc.listenAddr,
		PassportUrl:         site,
		EmailConfigured:     passportEmailEnabled(ctx, uc.config),
		AvatarUploadEnabled: uc.configUc.AvatarUploadEnabled(ctx),
	}
}

// SaveSettings 保存通行证设置。
func (uc *PassportAdminUsecase) SaveSettings(ctx context.Context, s *v1.PassportSettings) error {
	switch s.RegisterMode {
	case PassportRegisterOpen, PassportRegisterInviteOnly, PassportRegisterClosed:
	default:
		return ErrPassportSettingsInvalid
	}
	if s.SessionDays < 1 || s.SessionDays > 365 || len([]rune(strings.TrimSpace(s.SiteName))) > 40 {
		return ErrPassportSettingsInvalid
	}
	normalizePassportSettings(s)
	raw, err := protojson.Marshal(s)
	if err != nil {
		return ErrSystem(err)
	}
	if err := uc.config.BatchUpdate(ctx, map[common.ConfigKey]string{common.ConfigPassportSettings: string(raw)}); err != nil {
		return ErrSystem(err)
	}
	return nil
}

// ---------------- 服务器改成仅邀请 ----------------

// accessChanged 服务器的使用权限改了（GameServerUsecase 保存后调用）：公开改成仅邀请时，玩过这台服务器、
// 又没有接受过邀请的人不能再用，把他们踢下线（后台逐个进行；游戏数据不动）。
func (uc *PassportAdminUsecase) accessChanged(ctx context.Context, old string, s *gen.GameServer) {
	if old != PassportAccessPublic || s.PassportAccess != gameserver.PassportAccessInvite {
		return
	}
	ctx = context.WithoutCancel(ctx)
	go func() {
		plays, err := uc.repo.PlaysOnServer(ctx, s.ID)
		if err != nil {
			uc.log.Warnf("plays of server %s: %v", s.ID, err)
			return
		}
		invited, err := uc.repo.GrantedUsers(ctx, s.ID)
		if err != nil {
			uc.log.Warnf("invited users of server %s: %v", s.ID, err)
			return
		}
		for _, p := range plays {
			if _, ok := invited[p.UserID]; !ok {
				passportKick(ctx, uc.servers, uc.repo, uc.log, s, p.UserID, "通行证")
			}
		}
	}()
}
