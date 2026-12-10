package biz

import (
	"context"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/sponsorchannel"
	"momoko/pkg/response"
)

// 赞助的名称、说明的字数上限与一项成本的金额上限（分，1 亿元）。
const (
	sponsorNameMax        = 32
	sponsorDescriptionMax = 200
	sponsorAmountMax      = 100_000_000_00
)

var (
	ErrSponsorChannelNotFound = response.BadRequest("赞助渠道不存在")
	ErrSponsorCostNotFound    = response.BadRequest("这项成本不存在")
	ErrSponsorName            = response.BadRequest("名称不能为空，最多 32 个字")
	ErrSponsorDescription     = response.BadRequest("说明最多 200 个字")
	ErrSponsorURL             = response.BadRequest("赞助地址要填完整的 http 或 https 地址")
	ErrSponsorAmount          = response.BadRequest("金额不能为负数，也不能超过 1 亿元")
)

// SponsorAdminUsecase 管理后台的赞助：增删改通行证赞助页上的赞助渠道和每月成本。
type SponsorAdminUsecase struct {
	repo SponsorRepo
}

func NewSponsorAdminUsecase(repo SponsorRepo) *SponsorAdminUsecase {
	return &SponsorAdminUsecase{repo: repo}
}

// sponsorText 去掉首尾空白后的名称与说明；名称必填。
func sponsorText(name, description string) (string, string, error) {
	name, description = strings.TrimSpace(name), strings.TrimSpace(description)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > sponsorNameMax {
		return "", "", ErrSponsorName
	}
	if !utf8.ValidString(description) || utf8.RuneCountInString(description) > sponsorDescriptionMax {
		return "", "", ErrSponsorDescription
	}
	return name, description, nil
}

// sponsorURL 赞助地址：完整的 http(s) 地址，不带账号密码。
func sponsorURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || sponsorchannel.URLValidator(s) != nil {
		return "", ErrSponsorURL
	}
	return s, nil
}

func toSponsorChannel(c *gen.SponsorChannel) *v1.SponsorChannel {
	return &v1.SponsorChannel{
		Id:          c.ID,
		Name:        c.Name,
		Description: c.Description,
		Url:         c.URL,
		Sort:        int32(c.Sort),
		CreateTime:  timestamppb.New(c.CreateTime),
		UpdateTime:  timestamppb.New(c.UpdateTime),
	}
}

func toSponsorCost(c *gen.SponsorCost) *v1.SponsorCost {
	return &v1.SponsorCost{
		Id:          c.ID,
		Name:        c.Name,
		Description: c.Description,
		Amount:      c.Amount,
		Sort:        int32(c.Sort),
		CreateTime:  timestamppb.New(c.CreateTime),
		UpdateTime:  timestamppb.New(c.UpdateTime),
	}
}

// ListChannels 全部赞助渠道，按排序。
func (uc *SponsorAdminUsecase) ListChannels(ctx context.Context) (*v1.ListSponsorChannelsResponse, error) {
	rows, err := uc.repo.Channels(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListSponsorChannelsResponse{Items: make([]*v1.SponsorChannel, 0, len(rows))}
	for _, c := range rows {
		out.Items = append(out.Items, toSponsorChannel(c))
	}
	return out, nil
}

// channelOf 检查后的赞助渠道（id 为空，由调用方设）。
func channelOf(name, description, rawURL string, sort int32) (*gen.SponsorChannel, error) {
	name, description, err := sponsorText(name, description)
	if err != nil {
		return nil, err
	}
	u, err := sponsorURL(rawURL)
	if err != nil {
		return nil, err
	}
	return &gen.SponsorChannel{Name: name, Description: description, URL: u, Sort: int(sort)}, nil
}

func (uc *SponsorAdminUsecase) CreateChannel(ctx context.Context, req *v1.CreateSponsorChannelRequest) (*v1.SponsorChannel, error) {
	c, err := channelOf(req.Name, req.Description, req.Url, req.Sort)
	if err != nil {
		return nil, err
	}
	c.ID = uuid.NewString()
	saved, err := uc.repo.CreateChannel(ctx, c)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return toSponsorChannel(saved), nil
}

func (uc *SponsorAdminUsecase) UpdateChannel(ctx context.Context, req *v1.UpdateSponsorChannelRequest) (*v1.SponsorChannel, error) {
	c, err := channelOf(req.Name, req.Description, req.Url, req.Sort)
	if err != nil {
		return nil, err
	}
	c.ID = req.Id
	saved, err := uc.repo.UpdateChannel(ctx, c)
	if gen.IsNotFound(err) {
		return nil, ErrSponsorChannelNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return toSponsorChannel(saved), nil
}

func (uc *SponsorAdminUsecase) DeleteChannel(ctx context.Context, id string) error {
	err := uc.repo.DeleteChannel(ctx, id)
	if gen.IsNotFound(err) {
		return ErrSponsorChannelNotFound
	}
	if err != nil {
		return ErrSystem(err)
	}
	return nil
}

// ListCosts 全部成本，按排序，带每月合计。
func (uc *SponsorAdminUsecase) ListCosts(ctx context.Context) (*v1.ListSponsorCostsResponse, error) {
	rows, err := uc.repo.Costs(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListSponsorCostsResponse{Items: make([]*v1.SponsorCost, 0, len(rows)), Total: sponsorTotal(rows)}
	for _, c := range rows {
		out.Items = append(out.Items, toSponsorCost(c))
	}
	return out, nil
}

// costOf 检查后的成本（id 为空，由调用方设）。
func costOf(name, description string, amount int64, sort int32) (*gen.SponsorCost, error) {
	name, description, err := sponsorText(name, description)
	if err != nil {
		return nil, err
	}
	if amount < 0 || amount > sponsorAmountMax {
		return nil, ErrSponsorAmount
	}
	return &gen.SponsorCost{Name: name, Description: description, Amount: amount, Sort: int(sort)}, nil
}

func (uc *SponsorAdminUsecase) CreateCost(ctx context.Context, req *v1.CreateSponsorCostRequest) (*v1.SponsorCost, error) {
	c, err := costOf(req.Name, req.Description, req.Amount, req.Sort)
	if err != nil {
		return nil, err
	}
	c.ID = uuid.NewString()
	saved, err := uc.repo.CreateCost(ctx, c)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return toSponsorCost(saved), nil
}

func (uc *SponsorAdminUsecase) UpdateCost(ctx context.Context, req *v1.UpdateSponsorCostRequest) (*v1.SponsorCost, error) {
	c, err := costOf(req.Name, req.Description, req.Amount, req.Sort)
	if err != nil {
		return nil, err
	}
	c.ID = req.Id
	saved, err := uc.repo.UpdateCost(ctx, c)
	if gen.IsNotFound(err) {
		return nil, ErrSponsorCostNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return toSponsorCost(saved), nil
}

func (uc *SponsorAdminUsecase) DeleteCost(ctx context.Context, id string) error {
	err := uc.repo.DeleteCost(ctx, id)
	if gen.IsNotFound(err) {
		return ErrSponsorCostNotFound
	}
	if err != nil {
		return ErrSystem(err)
	}
	return nil
}
