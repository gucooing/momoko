package service

import (
	"context"

	"google.golang.org/genproto/googleapis/api/httpbody"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
)

// ClientHookService 通行证端口上的客户端 Hook：能玩一台服务器的玩家取它所属游戏现在的 Hook 包，并申请这个版本的密钥。
type ClientHookService struct {
	v1.UnimplementedClientHookServiceServer

	uc *biz.ClientHookUsecase
}

func NewClientHookService(uc *biz.ClientHookUsecase) *ClientHookService {
	return &ClientHookService{
		uc: uc,
	}
}

func (s *ClientHookService) GetLaunchHook(ctx context.Context, req *v1.GetLaunchHookRequest) (*v1.LaunchHook, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.LaunchHook(ctx, c.UserID, req)
}

func (s *ClientHookService) DownloadLaunchHook(ctx context.Context, req *v1.LaunchHookRequest) (*httpbody.HttpBody, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.DownloadLaunchHook(ctx, c.UserID, req)
}

func (s *ClientHookService) RequestLaunchHookKey(ctx context.Context, req *v1.RequestLaunchHookKeyRequest) (*v1.LaunchHookKey, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.RequestKey(ctx, c.UserID, req)
}
