package service

import (
	"context"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/internal/conf"
	"momoko/pkg/passporttoken"
)

// PassportService 用户通行证玩家端（只注册在 passport server 上）。
type PassportService struct {
	v1.UnimplementedPassportServiceServer

	uc   *biz.PassportUsecase
	conf *conf.Passport
}

func NewPassportService(uc *biz.PassportUsecase, c *conf.Passport) *PassportService {
	return &PassportService{uc: uc, conf: c}
}

// Usecase 通行证用例（passport server 的鉴权过滤器用）。
func (s *PassportService) Usecase() *biz.PassportUsecase { return s.uc }

// me 当前登录的通行证身份（鉴权过滤器放进上下文）。
func me(ctx context.Context) (*passporttoken.Claims, error) {
	c, ok := passporttoken.FromContext(ctx)
	if !ok {
		return nil, biz.ErrPassportUnauthorized
	}
	return c, nil
}

// ---------------- 公开 ----------------

func (s *PassportService) GetPassportConfig(ctx context.Context, _ *v1.GetPassportConfigRequest) (*v1.GetPassportConfigResponse, error) {
	return s.uc.PublicConfig(ctx), nil
}

func (s *PassportService) SendPassportRegisterCode(ctx context.Context, req *v1.SendPassportEmailCodeRequest) (*v1.SendPassportEmailCodeResponse, error) {
	return s.uc.SendRegisterCode(ctx, req.Email)
}

func (s *PassportService) PassportRegister(ctx context.Context, req *v1.PassportRegisterRequest) (*v1.PassportLoginResponse, error) {
	return s.uc.Register(ctx, req)
}

func (s *PassportService) SendPassportLoginCode(ctx context.Context, req *v1.SendPassportEmailCodeRequest) (*v1.SendPassportEmailCodeResponse, error) {
	return s.uc.SendLoginCode(ctx, req.Email)
}

func (s *PassportService) PassportLogin(ctx context.Context, req *v1.PassportLoginRequest) (*v1.PassportLoginResponse, error) {
	return s.uc.Login(ctx, req)
}

func (s *PassportService) PassportLoginMfa(ctx context.Context, req *v1.PassportLoginMfaRequest) (*v1.PassportLoginResponse, error) {
	return s.uc.LoginMfa(ctx, req)
}

func (s *PassportService) PassportRefresh(ctx context.Context, req *v1.PassportRefreshRequest) (*v1.PassportLoginResponse, error) {
	return s.uc.Refresh(ctx, req.RefreshToken)
}

func (s *PassportService) SendPassportResetCode(ctx context.Context, req *v1.SendPassportEmailCodeRequest) (*v1.SendPassportEmailCodeResponse, error) {
	return s.uc.SendResetCode(ctx, req.Email)
}

func (s *PassportService) PassportResetPassword(ctx context.Context, req *v1.PassportResetPasswordRequest) (*v1.PassportEmpty, error) {
	if err := s.uc.ResetPassword(ctx, req); err != nil {
		return nil, err
	}
	return &v1.PassportEmpty{}, nil
}

// ---------------- 客户端浏览器授权 ----------------

func (s *PassportService) StartPassportClientAuth(ctx context.Context, req *v1.StartPassportClientAuthRequest) (*v1.StartPassportClientAuthResponse, error) {
	return s.uc.StartClientAuth(ctx, req)
}

func (s *PassportService) ClaimPassportClientAuth(ctx context.Context, req *v1.ClaimPassportClientAuthRequest) (*v1.PassportClientToken, error) {
	return s.uc.ClaimClientAuth(ctx, req.DeviceCode)
}

func (s *PassportService) GetPassportClientAuth(ctx context.Context, req *v1.PassportClientAuthCodeRequest) (*v1.PassportClientAuth, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.GetClientAuth(ctx, c.UserID, req.UserCode)
}

func (s *PassportService) ApprovePassportClientAuth(ctx context.Context, req *v1.PassportClientAuthCodeRequest) (*v1.PassportEmpty, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.ApproveClientAuth(ctx, c.UserID, req.UserCode, req.ServerId); err != nil {
		return nil, err
	}
	return &v1.PassportEmpty{}, nil
}

func (s *PassportService) DenyPassportClientAuth(ctx context.Context, req *v1.PassportClientAuthCodeRequest) (*v1.PassportEmpty, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.DenyClientAuth(ctx, c.UserID, req.UserCode); err != nil {
		return nil, err
	}
	return &v1.PassportEmpty{}, nil
}

// ---------------- 账号 ----------------

func (s *PassportService) PassportLogout(ctx context.Context, _ *v1.PassportEmpty) (*v1.PassportEmpty, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.Logout(ctx, c); err != nil {
		return nil, err
	}
	return &v1.PassportEmpty{}, nil
}

func (s *PassportService) GetPassportMe(ctx context.Context, _ *v1.PassportEmpty) (*v1.PassportMe, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Me(ctx, c.UserID)
}

func (s *PassportService) UpdatePassportProfile(ctx context.Context, req *v1.UpdatePassportProfileRequest) (*v1.PassportMe, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.UpdateProfile(ctx, c.UserID, req)
}

func (s *PassportService) PresignPassportAvatar(ctx context.Context, req *v1.PresignPassportAvatarRequest) (*v1.PresignPassportAvatarResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.PresignAvatar(ctx, c.UserID, req.ContentType, req.Size)
}

func (s *PassportService) CompletePassportAvatar(ctx context.Context, req *v1.CompletePassportAvatarRequest) (*v1.PassportMe, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.CompleteAvatar(ctx, c.UserID, req.Token)
}

func (s *PassportService) ChangePassportPassword(ctx context.Context, req *v1.ChangePassportPasswordRequest) (*v1.PassportEmpty, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.ChangePassword(ctx, c, req.OldPassword, req.NewPassword); err != nil {
		return nil, err
	}
	return &v1.PassportEmpty{}, nil
}

func (s *PassportService) SendPassportEmailChangeCode(ctx context.Context, req *v1.SendPassportEmailCodeRequest) (*v1.SendPassportEmailCodeResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.SendEmailChangeCode(ctx, c.UserID, req.Email)
}

func (s *PassportService) ChangePassportEmail(ctx context.Context, req *v1.ChangePassportEmailRequest) (*v1.PassportMe, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.ChangeEmail(ctx, c.UserID, req)
}

func (s *PassportService) SetPassportEmailLogin(ctx context.Context, req *v1.SetPassportEmailLoginRequest) (*v1.PassportMe, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.SetEmailLogin(ctx, c.UserID, req.Enabled)
}

func (s *PassportService) SetupPassportTotp(ctx context.Context, _ *v1.PassportEmpty) (*v1.SetupPassportTotpResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.SetupTotp(ctx, c.UserID)
}

func (s *PassportService) EnablePassportTotp(ctx context.Context, req *v1.EnablePassportTotpRequest) (*v1.PassportRecoveryCodes, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.EnableTotp(ctx, c.UserID, req.Password, req.Code)
}

func (s *PassportService) DisablePassportTotp(ctx context.Context, req *v1.DisablePassportTotpRequest) (*v1.PassportMe, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.DisableTotp(ctx, c.UserID, req.Password, req.Code)
}

func (s *PassportService) RegeneratePassportRecoveryCodes(ctx context.Context, req *v1.PassportTotpCodeRequest) (*v1.PassportRecoveryCodes, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.RegenerateRecoveryCodes(ctx, c.UserID, req.Code)
}

func (s *PassportService) ListPassportDevices(ctx context.Context, _ *v1.PassportEmpty) (*v1.ListPassportDevicesResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Devices(ctx, c)
}

func (s *PassportService) RevokePassportDevice(ctx context.Context, req *v1.RevokePassportDeviceRequest) (*v1.PassportEmpty, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.RevokeDevice(ctx, c.UserID, req.SessionId); err != nil {
		return nil, err
	}
	return &v1.PassportEmpty{}, nil
}

func (s *PassportService) LogoutPassportOthers(ctx context.Context, _ *v1.PassportEmpty) (*v1.PassportEmpty, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.LogoutOthers(ctx, c); err != nil {
		return nil, err
	}
	return &v1.PassportEmpty{}, nil
}

func (s *PassportService) RequestPassportDeletion(ctx context.Context, req *v1.RequestPassportDeletionRequest) (*v1.PassportMe, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.RequestDeletion(ctx, c.UserID, req.Password)
}

func (s *PassportService) CancelPassportDeletion(ctx context.Context, _ *v1.PassportEmpty) (*v1.PassportMe, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.CancelDeletion(ctx, c.UserID)
}

func (s *PassportService) ListPassportMessages(ctx context.Context, req *v1.ListPassportMessagesRequest) (*v1.ListPassportMessagesResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Messages(ctx, c.UserID, req)
}

func (s *PassportService) ReadPassportMessages(ctx context.Context, req *v1.ReadPassportMessagesRequest) (*v1.ReadPassportMessagesResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.ReadMessages(ctx, c.UserID, req.Ids, req.All)
}

func (s *PassportService) ListPassportActivity(ctx context.Context, req *v1.ListPassportActivityRequest) (*v1.ListPassportActivityResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Activity(ctx, c.UserID, int(req.Limit))
}

// ---------------- 游戏与邀请 ----------------

func (s *PassportService) ListPassportGames(ctx context.Context, req *v1.ListPassportGamesRequest) (*v1.ListPassportGamesResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Games(ctx, c.UserID, req)
}

// GetPassportInvite 邀请页（不用登录：鉴权过滤器放行 GET /api/v1/invites/{code}）。
func (s *PassportService) GetPassportInvite(ctx context.Context, req *v1.PassportInviteCodeRequest) (*v1.PassportInviteInfo, error) {
	return s.uc.Invite(ctx, req.Code)
}

func (s *PassportService) CheckPassportInvite(ctx context.Context, req *v1.PassportInviteCodeRequest) (*v1.PassportInviteInfo, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.CheckInvite(ctx, c.UserID, req.Code)
}

func (s *PassportService) AcceptPassportInvite(ctx context.Context, req *v1.PassportInviteCodeRequest) (*v1.PassportInviteInfo, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.AcceptInvite(ctx, c.UserID, req.Code)
}

// ---------------- 游戏空间 ----------------

func (s *PassportService) GetPassportGame(ctx context.Context, req *v1.PassportGameRequest) (*v1.PassportGameResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Game(ctx, c.UserID, req.ServerId, true)
}

func (s *PassportService) GetPassportGameBrief(ctx context.Context, req *v1.PassportGameRequest) (*v1.PassportGameResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Game(ctx, c.UserID, req.ServerId, false)
}

// ListPassportSelfService 我在这台服务器上能做的自助操作与规则、使用情况。
func (s *PassportService) ListPassportSelfService(ctx context.Context, req *v1.PassportGameRequest) (*v1.ListPassportSelfServiceResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.SelfService(ctx, c.UserID, req.ServerId)
}

// RunPassportSelfService 对我在这台服务器上的号执行一个自助操作（参数由各游戏定义，与管理端相同）。
func (s *PassportService) RunPassportSelfService(ctx context.Context, req *v1.RunPassportSelfServiceRequest) (*v1.RunPassportSelfServiceResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	params, err := req.GetParams().MarshalJSON()
	if err != nil {
		return nil, biz.ErrGmParams
	}
	e, data, err := s.uc.RunSelfService(ctx, c.UserID, req.ServerId, req.Command, params, req.Reason, req.TotpCode)
	if err != nil {
		return nil, err
	}
	out := &v1.RunPassportSelfServiceResponse{
		RecordId:     e.ID,
		Status:       string(e.Status),
		ErrorCode:    e.ErrorCode,
		ErrorMessage: e.ErrorMessage,
	}
	if data != nil {
		b, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(data)
		if err != nil {
			return nil, err
		}
		out.Data = string(b)
	}
	return out, nil
}

func (s *PassportService) ListPassportGameRequests(ctx context.Context, req *v1.ListPassportGameRecordsRequest) (*v1.ListPassportGameRecordsResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Requests(ctx, c.UserID, req)
}

func (s *PassportService) ListPassportGameRecords(ctx context.Context, req *v1.ListPassportGameRecordsRequest) (*v1.ListPassportGameRecordsResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Records(ctx, c.UserID, req)
}

func (s *PassportService) RedeemPassportGiftCode(ctx context.Context, req *v1.RedeemPassportGiftCodeRequest) (*v1.RedeemPassportGiftCodeResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Redeem(ctx, c.UserID, req.ServerId, req.Code)
}

// ---------------- 启动器 ----------------

func (s *PassportService) ListPassportLaunchServers(ctx context.Context, _ *v1.PassportEmpty) (*v1.ListPassportLaunchServersResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.LaunchServers(ctx, c.UserID)
}

func (s *PassportService) GetPassportLaunchServer(ctx context.Context, req *v1.PassportLaunchServerRequest) (*v1.PassportLaunchServer, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.LaunchServer(ctx, c.UserID, req.ServerId)
}

func (s *PassportService) IssuePassportLaunchTicket(ctx context.Context, req *v1.PassportLaunchServerRequest) (*v1.PassportLaunchTicket, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.IssueLaunchTicket(ctx, c.UserID, req.ServerId)
}

// ---------------- 客户端日志上传 ----------------

func (s *PassportService) UploadPassportClientLog(ctx context.Context, req *v1.UploadPassportClientLogRequest) (*v1.PassportClientLogReceipt, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	saved, err := s.uc.UploadClientLog(ctx, c.UserID, biz.ClientLogUpload{
		Game:          req.Game,
		ServerID:      req.ServerId,
		Reason:        req.Reason,
		Summary:       req.Summary,
		Note:          req.Note,
		Device:        req.Device,
		ClientVersion: req.ClientVersion,
		OccurredAt:    req.OccurredAt,
		Content:       req.Content,
	})
	if err != nil {
		return nil, err
	}
	return &v1.PassportClientLogReceipt{Id: saved.ID, CreatedAt: timestamppb.New(saved.CreatedAt)}, nil
}

// ---------------- 后台（主 server，权限 game:passport） ----------------
