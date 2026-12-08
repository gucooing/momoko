package service

import (
	"context"

	"momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/pkg/auth"
)

type SystemService struct {
	v1.UnimplementedSystemServer

	uc           *biz.SystemUsecase
	config       *biz.ConfigUsecase
	operationLog *biz.OperationLogUsecase
}

func NewSystemService(uc *biz.SystemUsecase, config *biz.ConfigUsecase, operationLog *biz.OperationLogUsecase) *SystemService {
	return &SystemService{
		uc:           uc,
		config:       config,
		operationLog: operationLog,
	}
}

func (s *SystemService) MePermissions(ctx context.Context, req *v1.MePermissionsRequest) (*v1.MePermissionsResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	menus, permissions, err := s.uc.GetMenusByUserID(ctx, authCtx.UserID)
	if err != nil {
		return nil, err
	}

	return &v1.MePermissionsResponse{
		Permissions:    permissions,
		Menus:          menus,
		CurrentVersion: s.uc.CurrentVersion(),
	}, nil
}

// CheckUpdate 检查更新（需 system:update 权限，鉴权在中间件完成）。
func (s *SystemService) CheckUpdate(ctx context.Context, req *v1.CheckUpdateRequest) (*v1.CheckUpdateResponse, error) {
	return s.uc.CheckUpdate(ctx)
}

func (s *SystemService) AdminPermissions(ctx context.Context, req *v1.AdminPermissionsRequest) (*v1.AdminPermissionsResponse, error) {
	menus, _, err := s.uc.GetAllMenus(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.AdminPermissionsResponse{Menus: menus}, nil
}

func (s *SystemService) AdminPermissionsInfo(ctx context.Context, req *v1.AdminPermissionsInfoRequest) (*v1.AdminPermissionsInfoResponse, error) {
	menu, err := s.uc.GetMenu(ctx, req.MenuId)
	if err != nil {
		return nil, err
	}
	return &v1.AdminPermissionsInfoResponse{Menu: menu}, nil
}

func (s *SystemService) AdminAddPermissions(ctx context.Context, req *v1.AdminAddPermissionsRequest) (*v1.AdminAddPermissionsResponse, error) {
	err := s.uc.AddMenu(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.AdminAddPermissionsResponse{}, nil
}

func (s *SystemService) AdminEditPermissions(ctx context.Context, req *v1.AdminEditPermissionsRequest) (*v1.AdminEditPermissionsResponse, error) {
	err := s.uc.UpdateMenu(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.AdminEditPermissionsResponse{}, nil
}

func (s *SystemService) AdminDeletePermissions(ctx context.Context, req *v1.AdminDeletePermissionsRequest) (*v1.AdminDeletePermissionsResponse, error) {
	err := s.uc.DeleteMenu(ctx, req.MenuId)
	if err != nil {
		return nil, err
	}
	return &v1.AdminDeletePermissionsResponse{}, nil
}

func (s *SystemService) AdminRoles(ctx context.Context, req *v1.AdminRolesRequest) (*v1.AdminRolesResponse, error) {
	roles, total, err := s.uc.GetAllRoles(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.AdminRolesResponse{
		Roles:    roles,
		Page:     req.Page,
		PageSize: req.PageSize,
		Total:    total,
	}, nil
}

func (s *SystemService) AdminRole(ctx context.Context, req *v1.AdminRoleRequest) (*v1.AdminRoleResponse, error) {
	roleInfo, err := s.uc.GetRole(ctx, req.RoleId)
	if err != nil {
		return nil, err
	}
	return &v1.AdminRoleResponse{Role: roleInfo}, nil
}

func (s *SystemService) AdminAddRole(ctx context.Context, req *v1.AdminAddRoleRequest) (*v1.AdminAddRoleResponse, error) {
	roleInfo, err := s.uc.AddRole(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.AdminAddRoleResponse{Role: roleInfo}, nil
}

func (s *SystemService) AdminEditRole(ctx context.Context, req *v1.AdminEditRoleRequest) (*v1.AdminEditRoleResponse, error) {
	roleInfo, err := s.uc.UpdateRole(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.AdminEditRoleResponse{Role: roleInfo}, nil
}

func (s *SystemService) AdminDeleteRole(ctx context.Context, req *v1.AdminDeleteRoleRequest) (*v1.AdminDeleteRoleResponse, error) {
	err := s.uc.DeleteRole(ctx, req.RoleIds)
	if err != nil {
		return nil, err
	}
	return &v1.AdminDeleteRoleResponse{}, nil
}

func (s *SystemService) LoginConfig(ctx context.Context, req *v1.LoginConfigRequest) (*v1.LoginConfigResponse, error) {
	config, err := s.config.LoginConfig(ctx)
	if err != nil {
		return nil, err
	}
	resp := &v1.LoginConfigResponse{Config: config}
	if site, err := s.config.SiteConfig(ctx); err == nil {
		resp.SiteName = site.SiteName
		resp.DefaultLanguage = site.DefaultLanguage
		resp.ExternalUrl = site.ExternalUrl
	}
	if mail, err := s.config.EmailConfig(ctx); err == nil {
		resp.MailEnabled = mail.GetEnabled()
	}
	resp.GameAssetUrl = s.config.GameAssetURL(ctx)
	return resp, nil
}

func (s *SystemService) UpdateLoginConfig(ctx context.Context, req *v1.UpdateLoginConfigRequest) (*v1.UpdateLoginConfigResponse, error) {
	config, err := s.config.UpdateLoginConfig(ctx, req)
	if err != nil {
		return nil, err
	}
	s.uc.TouchSettings(ctx)
	return &v1.UpdateLoginConfigResponse{Config: config}, nil
}

func (s *SystemService) SiteConfig(ctx context.Context, req *v1.SiteConfigRequest) (*v1.SiteConfigResponse, error) {
	config, err := s.config.SiteConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.SiteConfigResponse{Config: config}, nil
}

func (s *SystemService) UpdateSiteConfig(ctx context.Context, req *v1.UpdateSiteConfigRequest) (*v1.UpdateSiteConfigResponse, error) {
	if _, err := s.config.UpdateSiteConfig(ctx, req); err != nil {
		return nil, err
	}
	s.uc.TouchSettings(ctx)
	config, err := s.config.SiteConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateSiteConfigResponse{Config: config}, nil
}

func (s *SystemService) EmailConfig(ctx context.Context, req *v1.EmailConfigRequest) (*v1.EmailConfigResponse, error) {
	config, err := s.config.EmailConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.EmailConfigResponse{Config: config}, nil
}

func (s *SystemService) UpdateEmailConfig(ctx context.Context, req *v1.UpdateEmailConfigRequest) (*v1.UpdateEmailConfigResponse, error) {
	config, err := s.config.UpdateEmailConfig(ctx, req)
	if err != nil {
		return nil, err
	}
	s.uc.NewEmailClient(ctx)
	s.uc.TouchSettings(ctx)
	return &v1.UpdateEmailConfigResponse{Config: config}, nil
}

func (s *SystemService) StorageConfig(ctx context.Context, _ *v1.StorageConfigRequest) (*v1.StorageConfigResponse, error) {
	config, err := s.config.StorageConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.StorageConfigResponse{Config: config}, nil
}

func (s *SystemService) UpdateStorageConfig(ctx context.Context, req *v1.UpdateStorageConfigRequest) (*v1.UpdateStorageConfigResponse, error) {
	config, err := s.config.UpdateStorageConfig(ctx, req)
	if err != nil {
		return nil, err
	}
	s.uc.TouchSettings(ctx)
	return &v1.UpdateStorageConfigResponse{Config: config}, nil
}

func (s *SystemService) UpdateEmailTemplate(ctx context.Context, req *v1.UpdateEmailTemplateRequest) (*v1.UpdateEmailTemplateResponse, error) {
	template, err := s.config.UpdateEmailTemplate(ctx, req)
	if err != nil {
		return nil, err
	}
	s.uc.TouchSettings(ctx)
	return &v1.UpdateEmailTemplateResponse{Template: template}, nil
}

func (s *SystemService) EmailTemplate(ctx context.Context, req *v1.EmailTemplateRequest) (*v1.EmailTemplateResponse, error) {
	template, err := s.config.EmailTemplate(ctx, req.Type)
	if err != nil {
		return nil, err
	}
	return &v1.EmailTemplateResponse{Template: template}, nil
}

func (s *SystemService) TestEmailConfig(ctx context.Context, req *v1.TestEmailConfigRequest) (*v1.TestEmailConfigResponse, error) {
	if err := s.uc.TestEmailConfig(ctx, req); err != nil {
		return nil, err
	}
	return &v1.TestEmailConfigResponse{}, nil
}

func (s *SystemService) SystemOverview(ctx context.Context, req *v1.SystemOverviewRequest) (*v1.SystemOverviewResponse, error) {
	return s.uc.SystemOverview(ctx)
}

func (s *SystemService) SystemStatus(ctx context.Context, req *v1.SystemStatusRequest) (*v1.SystemStatusResponse, error) {
	return s.uc.SystemStatus(ctx, req)
}

func (s *SystemService) ListOperationLogs(ctx context.Context, req *v1.ListOperationLogsRequest) (*v1.ListOperationLogsResponse, error) {
	return s.operationLog.ListOperationLogs(ctx, req)
}

func (s *SystemService) ListEmailTemplates(ctx context.Context, req *v1.ListEmailTemplatesRequest) (*v1.ListEmailTemplatesResponse, error) {
	templates, err := s.config.ListEmailTemplates(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ListEmailTemplatesResponse{Templates: templates}, nil
}

func (s *SystemService) OperationLogStats(ctx context.Context, req *v1.OperationLogStatsRequest) (*v1.OperationLogStatsResponse, error) {
	return s.operationLog.OperationLogStats(ctx)
}

func (s *SystemService) UpdateOperationLogRetention(ctx context.Context, req *v1.UpdateOperationLogRetentionRequest) (*v1.UpdateOperationLogRetentionResponse, error) {
	return s.operationLog.UpdateRetention(ctx, req.GetRetentionDays())
}
