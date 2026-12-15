package service

import (
	"context"

	of "momoko/api/gen/v1/overfield"
	"momoko/internal/biz"
	"momoko/pkg/mgp/overfield"
)

// OverfieldPassportService 开放空间 用户通行证的游戏空间：玩家只能查看自己在这台服务器上的号，只注册在通行证 server 上。
type OverfieldPassportService struct {
	of.UnimplementedOverfieldPassportServiceServer

	passport *biz.PassportUsecase
}

func NewOverfieldPassportService(passport *biz.PassportUsecase) *OverfieldPassportService {
	return &OverfieldPassportService{passport: passport}
}

// mine 当前用户在这台开放空间服务器上的号。
func (s *OverfieldPassportService) mine(ctx context.Context, serverID string) (*overfield.Client, string, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, "", err
	}
	a, err := s.passport.MyAccount(ctx, c.UserID, serverID, overfield.ID)
	if err != nil {
		return nil, "", err
	}
	return overfield.New(a.Client), a.PID, nil
}

func (s *OverfieldPassportService) GetMyPlayer(ctx context.Context, req *of.MyRequest) (*of.PlayerDetail, error) {
	g, pid, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Player(ctx, pid))
}

func (s *OverfieldPassportService) ListMyPayOrders(ctx context.Context, req *of.MyPageRequest) (*of.PayOrderPage, error) {
	g, pid, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.PlayerPayOrders(ctx, pid, req.Limit))
}

// ListItems 物品名称与种类（游戏配置，不涉及玩家数据），仍只给在这台服务器上有号的玩家。
func (s *OverfieldPassportService) ListItems(ctx context.Context, req *of.MyItemsRequest) (*of.ItemPage, error) {
	g, _, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Items(ctx, overfield.ItemFilter{Q: req.Q, IDs: req.Ids, Types: req.Types}, req.Cursor, req.Limit))
}
