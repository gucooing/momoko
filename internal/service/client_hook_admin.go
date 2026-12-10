package service

import (
	"context"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/pkg/auth"
)

// ClientHookAdminService 管理后台的客户端 Hook：上传明文包替换一个游戏、平台的 Hook 包，或删掉它；查看玩家下载与申请密钥的记录。
type ClientHookAdminService struct {
	v1.UnimplementedClientHookAdminServiceServer

	uc *biz.ClientHookAdminUsecase
}

func NewClientHookAdminService(uc *biz.ClientHookAdminUsecase) *ClientHookAdminService {
	return &ClientHookAdminService{
		uc: uc,
	}
}

func clientHookAdminID(ctx context.Context) (string, error) {
	a, ok := auth.FromContext(ctx)
	if !ok {
		return "", biz.ErrTokenInvalid
	}
	return a.UserID, nil
}

func (s *ClientHookAdminService) ListClientHooks(ctx context.Context, _ *v1.ClientHookEmpty) (*v1.ListClientHooksResponse, error) {
	return s.uc.List(ctx)
}

func (s *ClientHookAdminService) ListClientHookAccesses(ctx context.Context, req *v1.ListClientHookAccessesRequest) (*v1.ListClientHookAccessesResponse, error) {
	return s.uc.ListAccesses(ctx, req)
}

func (s *ClientHookAdminService) CreateClientHookUpload(ctx context.Context, req *v1.CreateClientHookUploadRequest) (*v1.UploadInfo, error) {
	admin, err := clientHookAdminID(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.CreateUpload(ctx, admin, req)
}

func (s *ClientHookAdminService) SaveClientHook(ctx context.Context, req *v1.SaveClientHookRequest) (*v1.ClientHook, error) {
	admin, err := clientHookAdminID(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Save(ctx, admin, req)
}

func (s *ClientHookAdminService) DeleteClientHook(ctx context.Context, req *v1.DeleteClientHookRequest) (*v1.ClientHookEmpty, error) {
	if err := s.uc.Delete(ctx, req); err != nil {
		return nil, err
	}
	return &v1.ClientHookEmpty{}, nil
}
