package biz

import (
	"context"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
)

// 赞助：通行证赞助页上的赞助渠道（玩家点开去赞助的地址）和每月成本。管理后台在「支付 → 赞助」配置（sponsor_admin.go），
// 通行证玩家在赞助页查看（这里）。两样都按 sort 从小到大排，一样的先建的在前；金额以分计，人民币。

type SponsorRepo interface {
	// Channels 全部赞助渠道，按排序
	Channels(ctx context.Context) ([]*gen.SponsorChannel, error)
	CreateChannel(ctx context.Context, c *gen.SponsorChannel) (*gen.SponsorChannel, error)
	// UpdateChannel 改 c.ID 的名称、说明、地址与排序；没有为 NotFound
	UpdateChannel(ctx context.Context, c *gen.SponsorChannel) (*gen.SponsorChannel, error)
	// DeleteChannel 没有为 NotFound
	DeleteChannel(ctx context.Context, id string) error

	// Costs 全部成本，按排序
	Costs(ctx context.Context) ([]*gen.SponsorCost, error)
	CreateCost(ctx context.Context, c *gen.SponsorCost) (*gen.SponsorCost, error)
	// UpdateCost 改 c.ID 的名称、说明、金额与排序；没有为 NotFound
	UpdateCost(ctx context.Context, c *gen.SponsorCost) (*gen.SponsorCost, error)
	// DeleteCost 没有为 NotFound
	DeleteCost(ctx context.Context, id string) error
}

// sponsorTotal 每月合计（分）。
func sponsorTotal(costs []*gen.SponsorCost) int64 {
	var total int64
	for _, c := range costs {
		total += c.Amount
	}
	return total
}

// SponsorUsecase 用户端的赞助页：给通行证玩家看赞助渠道和每月成本。
type SponsorUsecase struct {
	repo SponsorRepo
}

func NewSponsorUsecase(repo SponsorRepo) *SponsorUsecase {
	return &SponsorUsecase{repo: repo}
}

// Page 赞助页：赞助渠道、每月成本与合计。
func (uc *SponsorUsecase) Page(ctx context.Context) (*v1.SponsorPage, error) {
	channels, err := uc.repo.Channels(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	costs, err := uc.repo.Costs(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.SponsorPage{
		Channels: make([]*v1.SponsorPageChannel, 0, len(channels)),
		Costs:    make([]*v1.SponsorPageCost, 0, len(costs)),
		Total:    sponsorTotal(costs),
	}
	for _, c := range channels {
		out.Channels = append(out.Channels, &v1.SponsorPageChannel{Name: c.Name, Description: c.Description, Url: c.URL})
	}
	for _, c := range costs {
		out.Costs = append(out.Costs, &v1.SponsorPageCost{Name: c.Name, Description: c.Description, Amount: c.Amount})
	}
	return out, nil
}
