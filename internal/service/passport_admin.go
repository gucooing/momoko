package service

import (
	"context"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/pkg/auth"
)

// PassportAdminService 用户通行证后台（主 server，权限 game:passport）：每个接口对应 PassportAdminUsecase 的一个方法。
type PassportAdminService struct {
	v1.UnimplementedPassportAdminServiceServer

	uc *biz.PassportAdminUsecase
}

func NewPassportAdminService(uc *biz.PassportAdminUsecase) *PassportAdminService {
	return &PassportAdminService{uc: uc}
}

var passportAdminEmpty = &v1.PassportAdminEmpty{}

// passportAdminDone 改动类接口：成功时回空。
func passportAdminDone(err error) (*v1.PassportAdminEmpty, error) {
	if err != nil {
		return nil, err
	}
	return passportAdminEmpty, nil
}

// ---------------- 账号 ----------------

func (s *PassportAdminService) ListPassportUsers(ctx context.Context, req *v1.ListPassportUsersRequest) (*v1.ListPassportUsersResponse, error) {
	return s.uc.ListUsers(ctx, req)
}

func (s *PassportAdminService) GetPassportUser(ctx context.Context, req *v1.PassportUserId) (*v1.PassportUserDetail, error) {
	return s.uc.GetUser(ctx, req.Id)
}

func (s *PassportAdminService) DisablePassportUser(ctx context.Context, req *v1.PassportUserId) (*v1.PassportAdminEmpty, error) {
	a, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return passportAdminDone(s.uc.DisableUser(ctx, a.UserID, req.Id))
}

func (s *PassportAdminService) EnablePassportUser(ctx context.Context, req *v1.PassportUserId) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.EnableUser(ctx, req.Id))
}

func (s *PassportAdminService) ResetPassportUserPassword(ctx context.Context, req *v1.PassportUserId) (*v1.ResetPassportUserPasswordResponse, error) {
	return s.uc.ResetPassword(ctx, req.Id)
}

func (s *PassportAdminService) SetPassportUserEmail(ctx context.Context, req *v1.SetPassportUserEmailRequest) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.SetEmail(ctx, req))
}

func (s *PassportAdminService) DisablePassportUserTotp(ctx context.Context, req *v1.PassportUserId) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.DisableTotp(ctx, req.Id))
}

func (s *PassportAdminService) CancelPassportUserDeletion(ctx context.Context, req *v1.PassportUserId) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.CancelDeletion(ctx, req.Id))
}

func (s *PassportAdminService) DeletePassportUser(ctx context.Context, req *v1.PassportUserId) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.DeleteUser(ctx, req.Id))
}

// ---------------- 登录设备 ----------------

func (s *PassportAdminService) ListPassportUserSessions(ctx context.Context, req *v1.PassportUserId) (*v1.ListPassportUserSessionsResponse, error) {
	return s.uc.ListSessions(ctx, req.Id)
}

func (s *PassportAdminService) RevokePassportUserSessions(ctx context.Context, req *v1.PassportUserId) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.RevokeSessions(ctx, req.Id))
}

func (s *PassportAdminService) RevokePassportUserSession(ctx context.Context, req *v1.PassportUserSessionId) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.RevokeSession(ctx, req.Id, req.SessionId))
}

// ---------------- 登录记录 ----------------

func (s *PassportAdminService) ListPassportUserLoginLogs(ctx context.Context, req *v1.ListPassportUserLoginLogsRequest) (*v1.ListPassportUserLoginLogsResponse, error) {
	return s.uc.ListLoginLogs(ctx, req)
}

// ---------------- 他在用的服务器 ----------------

func (s *PassportAdminService) ListPassportUserGames(ctx context.Context, req *v1.PassportUserId) (*v1.ListPassportUserGamesResponse, error) {
	return s.uc.ListUserGames(ctx, req.Id)
}

func (s *PassportAdminService) ListPassportServerUsers(ctx context.Context, req *v1.ListPassportServerUsersRequest) (*v1.ListPassportServerUsersResponse, error) {
	return s.uc.ListServerUsers(ctx, req)
}

func (s *PassportAdminService) AddPassportUserGame(ctx context.Context, req *v1.PassportUserGameRequest) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.AddUserGame(ctx, req.UserId, req.ServerId))
}

func (s *PassportAdminService) RemovePassportUserGame(ctx context.Context, req *v1.PassportUserGameRequest) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.RemoveUserGame(ctx, req.UserId, req.ServerId))
}

func (s *PassportAdminService) BanPassportUserGame(ctx context.Context, req *v1.BanPassportUserGameRequest) (*v1.PassportAdminEmpty, error) {
	a, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return passportAdminDone(s.uc.BanUserGame(ctx, a.UserID, req))
}

func (s *PassportAdminService) UnbanPassportUserGame(ctx context.Context, req *v1.PassportUserGameRequest) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.UnbanUserGame(ctx, req.UserId, req.ServerId))
}

// ---------------- 邀请 ----------------

func (s *PassportAdminService) ListPassportInvites(ctx context.Context, req *v1.ListPassportInvitesRequest) (*v1.ListPassportInvitesResponse, error) {
	return s.uc.ListInvites(ctx, req)
}

func (s *PassportAdminService) GetPassportInvite(ctx context.Context, req *v1.PassportInviteId) (*v1.PassportInvite, error) {
	return s.uc.GetInvite(ctx, req.Id)
}

func (s *PassportAdminService) ListPassportInviteUses(ctx context.Context, req *v1.PassportInviteId) (*v1.ListPassportInviteUsesResponse, error) {
	return s.uc.ListInviteUses(ctx, req.Id)
}

func (s *PassportAdminService) CreatePassportInvites(ctx context.Context, req *v1.CreatePassportInvitesRequest) (*v1.CreatePassportInvitesResponse, error) {
	a, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return s.uc.CreateInvites(ctx, a.UserID, req)
}

func (s *PassportAdminService) RevokePassportInvite(ctx context.Context, req *v1.PassportInviteId) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.RevokeInvite(ctx, req.Id))
}

func (s *PassportAdminService) SendPassportInvite(ctx context.Context, req *v1.PassportInviteId) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.SendInvite(ctx, req.Id))
}

// ---------------- 选服务器 ----------------

func (s *PassportAdminService) SearchPassportServers(ctx context.Context, req *v1.SearchGameServersRequest) (*v1.SearchGameServersResponse, error) {
	return s.uc.SearchServers(ctx, req)
}

// ---------------- 设置 ----------------

func (s *PassportAdminService) GetPassportSettings(ctx context.Context, _ *v1.PassportAdminEmpty) (*v1.GetPassportSettingsResponse, error) {
	return s.uc.GetSettings(ctx), nil
}

func (s *PassportAdminService) UpdatePassportSettings(ctx context.Context, req *v1.PassportSettings) (*v1.PassportAdminEmpty, error) {
	return passportAdminDone(s.uc.SaveSettings(ctx, req))
}
