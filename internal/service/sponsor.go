package service

import (
	"context"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
)

// SponsorService 通行证的赞助页：赞助渠道和每月成本。
type SponsorService struct {
	v1.UnimplementedSponsorServiceServer

	uc *biz.SponsorUsecase
}

func NewSponsorService(uc *biz.SponsorUsecase) *SponsorService {
	return &SponsorService{uc: uc}
}

func (s *SponsorService) GetSponsorPage(ctx context.Context, _ *v1.SponsorPageRequest) (*v1.SponsorPage, error) {
	return s.uc.Page(ctx)
}
