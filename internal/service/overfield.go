package service

import (
	"context"
	"strings"

	of "momoko/api/gen/v1/overfield"
	"momoko/internal/biz"
	"momoko/pkg/mgp/overfield"
)

// 开放空间 的管理端数据查询（OverfieldGMService，主 server，权限 game:gm）。每个查询直接调用 pkg/mgp/overfield；
// 改动数据的 GM 操作走 GameGMService.RunGmOperation。玩家的游戏空间见 overfield_passport.go。

type OverfieldGMService struct {
	of.UnimplementedOverfieldGMServiceServer

	gm *biz.GmUsecase
}

func NewOverfieldGMService(gm *biz.GmUsecase) *OverfieldGMService {
	return &OverfieldGMService{gm: gm}
}

// client 一台开放空间服务器的客户端。
func (s *OverfieldGMService) client(ctx context.Context, serverID string) (*overfield.Client, error) {
	_, c, err := s.gm.ServerClient(ctx, serverID, overfield.ID)
	if err != nil {
		return nil, err
	}
	return overfield.New(c), nil
}

func (s *OverfieldGMService) GetManifest(ctx context.Context, req *of.ServerRequest) (*of.Manifest, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Manifest(ctx))
}

func (s *OverfieldGMService) GetStatus(ctx context.Context, req *of.ServerRequest) (*of.Status, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Status(ctx))
}

func (s *OverfieldGMService) SearchItems(ctx context.Context, req *of.SearchItemsRequest) (*of.ItemPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Items(ctx, overfield.ItemFilter{Q: req.Q, IDs: req.Ids, Types: req.Types}, req.Cursor, req.Limit))
}

// ListPlayers 玩家列表与本页玩家属于的通行证。
func (s *OverfieldGMService) ListPlayers(ctx context.Context, req *of.ListPlayersRequest) (*of.ListPlayersResponse, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	page, err := g.Players(ctx, overfield.PlayerFilter{
		Q:           strings.TrimSpace(req.Q),
		Filter:      req.Filter,
		PIDs:        req.Pids,
		ExcludePIDs: req.ExcludePids,
	}, req.Cursor, req.Limit)
	if err != nil {
		return nil, biz.GameMGPError(err)
	}
	refs := make([]biz.GmPlayerRef, 0, len(page.GetItems()))
	for _, p := range page.GetItems() {
		refs = append(refs, biz.GmPlayerRef{PID: p.GetPid(), PassportUID: p.GetPassportUid()})
	}
	passports, err := s.gm.Passports(ctx, req.ServerId, refs)
	if err != nil {
		return nil, err
	}
	return &of.ListPlayersResponse{
		Items:      page.GetItems(),
		NextCursor: page.GetNextCursor(),
		Total:      page.GetTotal(),
		Summary:    page.GetSummary(),
		Passports:  passports,
	}, nil
}

// GetPlayer 玩家条目、概览、限制，以及属于的通行证与 GM 记录数。
func (s *OverfieldGMService) GetPlayer(ctx context.Context, req *of.PlayerRequest) (*of.GetPlayerResponse, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	p, err := g.Player(ctx, req.Pid)
	if err != nil {
		return nil, biz.GameMGPError(err)
	}
	out := &of.GetPlayerResponse{Player: p.GetPlayer(), Overview: p.GetOverview(), Forbiddens: p.GetForbiddens()}
	passports, err := s.gm.Passports(ctx, req.ServerId, []biz.GmPlayerRef{{PID: req.Pid, PassportUID: p.GetPlayer().GetPassportUid()}})
	if err != nil {
		return nil, err
	}
	if len(passports) > 0 {
		out.Passport = passports[0]
	}
	if out.GmExecutions, err = s.gm.CountExecutions(ctx, req.ServerId, req.Pid); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *OverfieldGMService) ListPlayerPayOrders(ctx context.Context, req *of.PlayerPageRequest) (*of.PayOrderPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.PlayerPayOrders(ctx, req.Pid, req.Limit))
}

func (s *OverfieldGMService) ListMails(ctx context.Context, req *of.PageRequest) (*of.GlobalMailPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.GlobalMails(ctx, req.Cursor, req.Limit))
}

func (s *OverfieldGMService) ListCodes(ctx context.Context, req *of.ListCodesRequest) (*of.CodePage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Codes(ctx, req.Q, req.Cursor, req.Limit))
}

func (s *OverfieldGMService) ListCodeUses(ctx context.Context, req *of.CodeRequest) (*of.CodeUsePage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.CodeUses(ctx, req.Code, req.Limit))
}

func (s *OverfieldGMService) ListRollNotices(ctx context.Context, req *of.ServerRequest) (*of.RollNoticePage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.RollNotices(ctx))
}

func (s *OverfieldGMService) ListRecommendChannels(ctx context.Context, req *of.ServerRequest) (*of.RecommendChannelPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.RecommendChannels(ctx))
}

func (s *OverfieldGMService) ListClosedModules(ctx context.Context, req *of.ServerRequest) (*of.ClosedModulePage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.ClosedModules(ctx))
}

func (s *OverfieldGMService) ListQuestionnaires(ctx context.Context, req *of.ServerRequest) (*of.QuestionnairePage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Questionnaires(ctx))
}

func (s *OverfieldGMService) ListReports(ctx context.Context, req *of.PageRequest) (*of.ReportPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Reports(ctx, req.Cursor, req.Limit))
}

func (s *OverfieldGMService) ListExpressOrders(ctx context.Context, req *of.ListExpressOrdersRequest) (*of.ExpressOrderPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.ExpressOrders(ctx, int64(req.Since)))
}

func (s *OverfieldGMService) GetPayOrder(ctx context.Context, req *of.PayOrderRequest) (*of.PayOrder, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.PayOrder(ctx, req.OrderId))
}
