package service

import (
	"context"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
)

// SponsorAdminService 管理后台的赞助：增删改通行证赞助页上的赞助渠道和每月成本。
type SponsorAdminService struct {
	v1.UnimplementedSponsorAdminServiceServer

	uc *biz.SponsorAdminUsecase
}

func NewSponsorAdminService(uc *biz.SponsorAdminUsecase) *SponsorAdminService {
	return &SponsorAdminService{uc: uc}
}

func (s *SponsorAdminService) ListSponsorChannels(ctx context.Context, _ *v1.SponsorAdminEmpty) (*v1.ListSponsorChannelsResponse, error) {
	return s.uc.ListChannels(ctx)
}

func (s *SponsorAdminService) CreateSponsorChannel(ctx context.Context, req *v1.CreateSponsorChannelRequest) (*v1.SponsorChannel, error) {
	return s.uc.CreateChannel(ctx, req)
}

func (s *SponsorAdminService) UpdateSponsorChannel(ctx context.Context, req *v1.UpdateSponsorChannelRequest) (*v1.SponsorChannel, error) {
	return s.uc.UpdateChannel(ctx, req)
}

func (s *SponsorAdminService) DeleteSponsorChannel(ctx context.Context, req *v1.DeleteSponsorChannelRequest) (*v1.SponsorAdminEmpty, error) {
	if err := s.uc.DeleteChannel(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.SponsorAdminEmpty{}, nil
}

func (s *SponsorAdminService) ListSponsorCosts(ctx context.Context, _ *v1.SponsorAdminEmpty) (*v1.ListSponsorCostsResponse, error) {
	return s.uc.ListCosts(ctx)
}

func (s *SponsorAdminService) CreateSponsorCost(ctx context.Context, req *v1.CreateSponsorCostRequest) (*v1.SponsorCost, error) {
	return s.uc.CreateCost(ctx, req)
}

func (s *SponsorAdminService) UpdateSponsorCost(ctx context.Context, req *v1.UpdateSponsorCostRequest) (*v1.SponsorCost, error) {
	return s.uc.UpdateCost(ctx, req)
}

func (s *SponsorAdminService) DeleteSponsorCost(ctx context.Context, req *v1.DeleteSponsorCostRequest) (*v1.SponsorAdminEmpty, error) {
	if err := s.uc.DeleteCost(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.SponsorAdminEmpty{}, nil
}
