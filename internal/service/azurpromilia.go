package service

import (
	"context"
	"strings"

	az "momoko/api/gen/v1/azurpromilia"
	"momoko/internal/biz"
	"momoko/pkg/mgp/azurpromilia"
)

// 蓝色星原 的全部接口：管理端的数据查询（AzurPromiliaGMService，主 server，权限 game:gm）与玩家的游戏空间
// （AzurPromiliaPassportService，只注册在通行证 server 上）。每个查询直接调用 pkg/mgp/azurpromilia；
// 改动数据的 GM 操作与玩家自助走 GameGMService.RunGmOperation / PassportService.RunPassportSelfService。

// ---------------- 管理端 ----------------

type AzurPromiliaGMService struct {
	az.UnimplementedAzurPromiliaGMServiceServer

	gm *biz.GmUsecase
}

func NewAzurPromiliaGMService(gm *biz.GmUsecase) *AzurPromiliaGMService {
	return &AzurPromiliaGMService{gm: gm}
}

// client 一台蓝色星原服务器的客户端。
func (s *AzurPromiliaGMService) client(ctx context.Context, serverID string) (*azurpromilia.Client, error) {
	_, c, err := s.gm.ServerClient(ctx, serverID, azurpromilia.ID)
	if err != nil {
		return nil, err
	}
	return azurpromilia.New(c), nil
}

func (s *AzurPromiliaGMService) GetManifest(ctx context.Context, req *az.ServerRequest) (*az.Manifest, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Manifest(ctx))
}

func (s *AzurPromiliaGMService) ListPayPrices(ctx context.Context, req *az.ServerRequest) (*az.PayPricePage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.PayPrices(ctx))
}

func (s *AzurPromiliaGMService) GetStatus(ctx context.Context, req *az.ServerRequest) (*az.Status, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Status(ctx))
}

func (s *AzurPromiliaGMService) GetDailyStats(ctx context.Context, req *az.DailyStatsRequest) (*az.DailyStats, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.DailyStats(ctx, req.Days))
}

// ListPlayers 玩家列表与本页玩家属于的通行证。
func (s *AzurPromiliaGMService) ListPlayers(ctx context.Context, req *az.ListPlayersRequest) (*az.ListPlayersResponse, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	page, err := g.Players(ctx, azurpromilia.PlayerFilter{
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
	passports, err := s.gm.Passports(ctx, refs)
	if err != nil {
		return nil, err
	}
	return &az.ListPlayersResponse{
		Items:      page.GetItems(),
		NextCursor: page.GetNextCursor(),
		Total:      page.GetTotal(),
		Summary:    page.GetSummary(),
		Passports:  passports,
	}, nil
}

// GetPlayer 玩家条目、概览，以及属于的通行证与 GM 记录数。
func (s *AzurPromiliaGMService) GetPlayer(ctx context.Context, req *az.PlayerRequest) (*az.GetPlayerResponse, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	p, err := g.Player(ctx, req.Pid)
	if err != nil {
		return nil, biz.GameMGPError(err)
	}
	out := &az.GetPlayerResponse{Player: p.GetPlayer(), Overview: p.GetOverview()}
	passports, err := s.gm.Passports(ctx, []biz.GmPlayerRef{{PID: req.Pid, PassportUID: p.GetPlayer().GetPassportUid()}})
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

func (s *AzurPromiliaGMService) ListPlayerLogins(ctx context.Context, req *az.PageRequest) (*az.LoginPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Logins(ctx, req.Pid, req.Cursor, req.Limit))
}

func (s *AzurPromiliaGMService) ListPlayerItems(ctx context.Context, req *az.ListByIDsRequest) (*az.ItemPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Items(ctx, req.Pid, req.Ids, req.Cursor, req.Limit))
}

func (s *AzurPromiliaGMService) ListPlayerCurrencies(ctx context.Context, req *az.PlayerRequest) (*az.ItemPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Currencies(ctx, req.Pid))
}

func (s *AzurPromiliaGMService) ListPlayerHeroes(ctx context.Context, req *az.ListByIDsRequest) (*az.HeroPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Heroes(ctx, req.Pid, req.Ids, req.Cursor, req.Limit))
}

func (s *AzurPromiliaGMService) ListPlayerPets(ctx context.Context, req *az.ListByIDsRequest) (*az.PetPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Pets(ctx, req.Pid, req.Ids, req.Cursor, req.Limit))
}

func (s *AzurPromiliaGMService) ListPlayerMails(ctx context.Context, req *az.PageRequest) (*az.MailPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Mails(ctx, req.Pid, req.Cursor, req.Limit))
}

// ListMails 发过的全服 / 指定玩家补偿邮件。
func (s *AzurPromiliaGMService) ListMails(ctx context.Context, req *az.ListPageRequest) (*az.GmMailPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.GmMails(ctx, strings.TrimSpace(req.Q), req.Cursor, req.Limit))
}

func (s *AzurPromiliaGMService) GetMail(ctx context.Context, req *az.IDRequest) (*az.GmMail, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.GmMail(ctx, req.Id))
}

func (s *AzurPromiliaGMService) ListCodeBatches(ctx context.Context, req *az.ListPageRequest) (*az.CodeBatchPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.CodeBatches(ctx, strings.TrimSpace(req.Q), req.Cursor, req.Limit))
}

func (s *AzurPromiliaGMService) GetCodeBatch(ctx context.Context, req *az.IDRequest) (*az.CodeBatch, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.CodeBatch(ctx, req.Id))
}

func (s *AzurPromiliaGMService) ListBatchCodes(ctx context.Context, req *az.IDPageRequest) (*az.CodePage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.BatchCodes(ctx, req.Id, req.Cursor, req.Limit))
}

func (s *AzurPromiliaGMService) ListBatchRedemptions(ctx context.Context, req *az.IDPageRequest) (*az.RedemptionPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.BatchRedemptions(ctx, req.Id, req.Cursor, req.Limit))
}

// ---------------- 玩家的游戏空间 ----------------

type AzurPromiliaPassportService struct {
	az.UnimplementedAzurPromiliaPassportServiceServer

	passport *biz.PassportUsecase
}

func NewAzurPromiliaPassportService(passport *biz.PassportUsecase) *AzurPromiliaPassportService {
	return &AzurPromiliaPassportService{passport: passport}
}

// mine 当前用户在这台蓝色星原服务器上的号。
func (s *AzurPromiliaPassportService) mine(ctx context.Context, serverID string) (*azurpromilia.Client, string, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, "", err
	}
	a, err := s.passport.MyAccount(ctx, c.UserID, serverID, azurpromilia.ID)
	if err != nil {
		return nil, "", err
	}
	return azurpromilia.New(a.Client), a.PID, nil
}

func (s *AzurPromiliaPassportService) GetMyPlayer(ctx context.Context, req *az.MyRequest) (*az.PlayerDetail, error) {
	g, pid, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Player(ctx, pid))
}

func (s *AzurPromiliaPassportService) ListMyLogins(ctx context.Context, req *az.MyPageRequest) (*az.LoginPage, error) {
	g, pid, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Logins(ctx, pid, req.Cursor, req.Limit))
}

func (s *AzurPromiliaPassportService) ListMyItems(ctx context.Context, req *az.MyListRequest) (*az.ItemPage, error) {
	g, pid, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Items(ctx, pid, req.Ids, req.Cursor, req.Limit))
}

func (s *AzurPromiliaPassportService) ListMyCurrencies(ctx context.Context, req *az.MyRequest) (*az.ItemPage, error) {
	g, pid, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Currencies(ctx, pid))
}

func (s *AzurPromiliaPassportService) ListMyHeroes(ctx context.Context, req *az.MyListRequest) (*az.HeroPage, error) {
	g, pid, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Heroes(ctx, pid, req.Ids, req.Cursor, req.Limit))
}

func (s *AzurPromiliaPassportService) ListMyPets(ctx context.Context, req *az.MyListRequest) (*az.PetPage, error) {
	g, pid, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Pets(ctx, pid, req.Ids, req.Cursor, req.Limit))
}

func (s *AzurPromiliaPassportService) ListMyMails(ctx context.Context, req *az.MyPageRequest) (*az.MailPage, error) {
	g, pid, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Mails(ctx, pid, req.Cursor, req.Limit))
}
