package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	gk "momoko/api/gen/v1/gakumas"
	"momoko/internal/biz"
	"momoko/pkg/mgp"
	"momoko/pkg/mgp/gakumas"
)

// 学マス 的全部接口：管理端的数据查询、邮件补偿与兑换码（GakumasGMService，主 server，权限 game:gm）与玩家的游戏空间
// （GakumasPassportService，只注册在通行证 server 上）。每个查询直接调用 pkg/mgp/gakumas；
// 改动数据的 GM 操作与玩家自助走 GameGMService.RunGmOperation / PassportService.RunPassportSelfService。

// gameResult 游戏服务端接口的回复；游戏服务端的错误转为接口错误。
func gameResult[T any](v *T, err error) (*T, error) {
	if err != nil {
		return nil, biz.GameMGPError(err)
	}
	return v, nil
}

// ---------------- 管理端 ----------------

type GakumasGMService struct {
	gk.UnimplementedGakumasGMServiceServer

	gm      *biz.GmUsecase
	gakumas *biz.GakumasUsecase
}

func NewGakumasGMService(gm *biz.GmUsecase, gakumas *biz.GakumasUsecase) *GakumasGMService {
	return &GakumasGMService{gm: gm, gakumas: gakumas}
}

// client 一台学マス 服务器的客户端。
func (s *GakumasGMService) client(ctx context.Context, serverID string) (*gakumas.Client, error) {
	_, c, err := s.gm.ServerClient(ctx, serverID, gakumas.ID)
	if err != nil {
		return nil, err
	}
	return gakumas.New(c), nil
}

func (s *GakumasGMService) GetManifest(ctx context.Context, req *gk.ServerRequest) (*gk.Manifest, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Manifest(ctx))
}

func (s *GakumasGMService) GetStatus(ctx context.Context, req *gk.ServerRequest) (*gk.Status, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Status(ctx))
}

func (s *GakumasGMService) GetDashboard(ctx context.Context, req *gk.GetDashboardRequest) (*gk.Dashboard, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Dashboard(ctx, req.Days))
}

// ListPlayers 玩家列表与玩家属于的通行证（游戏在玩家条目里给出 passportUid）；
// 第一页的关键字搜索补上通行证用户名或昵称匹配的玩家（游玩记录里缓存的 pid）。
func (s *GakumasGMService) ListPlayers(ctx context.Context, req *gk.ListPlayersRequest) (*gk.ListPlayersResponse, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	limit := req.Limit
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	page, err := g.Players(ctx, gakumas.PlayerFilter{Q: req.Q, Filter: req.Filter}, req.Cursor, limit)
	if err != nil {
		return nil, biz.GameMGPError(err)
	}
	out := &gk.ListPlayersResponse{Items: page.Items, NextCursor: page.NextCursor, Total: page.Total, Summary: page.Summary}
	if req.Q != "" && req.Cursor == "" && (req.Filter == "" || req.Filter == "all") {
		missing, err := s.gm.MissingPassportPIDs(ctx, req.ServerId, req.Q, pidsOf(out.Items, func(p *gk.Player) string { return p.Pid }))
		if err != nil {
			return nil, err
		}
		if len(missing) > 0 {
			extra, err := g.Players(ctx, gakumas.PlayerFilter{PIDs: missing}, "", int32(len(missing)))
			if err != nil {
				return nil, biz.GameMGPError(err)
			}
			out.Items = append(extra.Items, out.Items...)
			out.Total += int32(len(extra.Items))
		}
	}
	refs := make([]biz.GmPlayerRef, 0, len(out.Items))
	for _, p := range out.Items {
		refs = append(refs, biz.GmPlayerRef{PID: p.Pid, PassportUID: p.PassportUid})
	}
	if out.Passports, err = s.gm.Passports(ctx, refs); err != nil {
		return nil, err
	}
	return out, nil
}

// GetPlayer 玩家条目、概览、登录次数，以及属于的通行证与 GM 记录数。
func (s *GakumasGMService) GetPlayer(ctx context.Context, req *gk.PlayerRequest) (*gk.GetPlayerResponse, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	p, err := g.Player(ctx, req.Pid)
	if err != nil {
		return nil, biz.GameMGPError(err)
	}
	out := &gk.GetPlayerResponse{Player: p.Player, Overview: p.Overview, Logins: p.Logins}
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

func (s *GakumasGMService) ListPlayerSessions(ctx context.Context, req *gk.PageRequest) (*gk.SessionPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Sessions(ctx, req.Pid, req.Cursor, req.Limit))
}

func (s *GakumasGMService) ListPlayerIdolCards(ctx context.Context, req *gk.ListIdolCardsRequest) (*gk.IdolCardPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.IdolCards(ctx, req.Pid, gakumas.IdolCardFilter{Q: req.Q, CharacterID: req.CharacterId, Rarity: req.Rarity, IDs: req.IdolCardIds}, req.Cursor, req.Limit))
}

func (s *GakumasGMService) ListPlayerSupportCards(ctx context.Context, req *gk.ListSupportCardsRequest) (*gk.SupportCardPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.SupportCards(ctx, req.Pid, gakumas.SupportCardFilter{Q: req.Q, Rarity: req.Rarity, IDs: req.SupportCardIds}, req.Cursor, req.Limit))
}

func (s *GakumasGMService) ListPlayerItems(ctx context.Context, req *gk.ListItemsRequest) (*gk.ItemPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Items(ctx, req.Pid, req.Type, req.ItemIds, req.Cursor, req.Limit))
}

func (s *GakumasGMService) ListPlayerGifts(ctx context.Context, req *gk.ListGiftsRequest) (*gk.GiftPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Gifts(ctx, req.Pid, gakumas.GiftFilter{State: req.State, ResourceIDs: req.ResourceIds, Source: req.Source, Expiring: req.Expiring}, req.Cursor, req.Limit))
}

func (s *GakumasGMService) ListPlayerGashaDraws(ctx context.Context, req *gk.ListGashaDrawsRequest) (*gk.GashaDrawPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.GashaDraws(ctx, req.Pid, req.GashaIds, req.CardIds, req.Cursor, req.Limit))
}

func (s *GakumasGMService) ListPlayerMemories(ctx context.Context, req *gk.ListMemoriesRequest) (*gk.MemoryPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Memories(ctx, req.Pid, gakumas.MemoryFilter{
		Produced:    req.Produced,
		Q:           req.Q,
		CharacterID: req.CharacterId,
		Rarity:      req.Rarity,
		Grades:      req.Grades,
		IdolCardIDs: req.IdolCardIds,
	}, req.Cursor, req.Limit))
}

func (s *GakumasGMService) GetPlayerMemory(ctx context.Context, req *gk.PlayerMemoryRequest) (*gk.MemoryDetail, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Memory(ctx, req.Pid, req.MemoryId))
}

func (s *GakumasGMService) GetMemoryPhoto(ctx context.Context, req *gk.MemoryPhotoRequest) (*gk.MemoryPhoto, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.MemoryPhoto(ctx, req.Path))
}

func (s *GakumasGMService) GetPlayerMeishiImage(ctx context.Context, req *gk.PlayerRequest) (*gk.MeishiImage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.MeishiImage(ctx, req.Pid))
}

func (s *GakumasGMService) GetPlayerPvp(ctx context.Context, req *gk.PlayerRequest) (*gk.PlayerPvp, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.PlayerPvp(ctx, req.Pid))
}

func (s *GakumasGMService) GetPlayerSeminar(ctx context.Context, req *gk.PlayerRequest) (*gk.PlayerSeminar, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.PlayerSeminar(ctx, req.Pid))
}

func (s *GakumasGMService) ListPlayerBackups(ctx context.Context, req *gk.PlayerRequest) (*gk.BackupList, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Backups(ctx, req.Pid))
}

func (s *GakumasGMService) ListPayPrices(ctx context.Context, req *gk.ServerRequest) (*gk.PayPricePage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.PayPrices(ctx))
}

func (s *GakumasGMService) GetGashaStats(ctx context.Context, req *gk.ServerRequest) (*gk.GashaStatList, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.GashaStats(ctx))
}

func (s *GakumasGMService) ListProduces(ctx context.Context, req *gk.ListProducesRequest) (*gk.ProducePage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Produces(ctx, gakumas.ProduceFilter{
		ProduceGroupID: req.ProduceGroupId,
		ProduceID:      req.ProduceId,
		CharacterID:    req.CharacterId,
		Since:          int64(req.Since),
		Until:          int64(req.Until),
		Q:              req.Q,
	}, req.Cursor, req.Limit))
}

func (s *GakumasGMService) GetPvpRanking(ctx context.Context, req *gk.RankingRequest) (*gk.PvpRankingPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.PvpRanking(ctx, req.Q, req.Cursor, req.Limit))
}

func (s *GakumasGMService) GetSeminarStats(ctx context.Context, req *gk.ServerRequest) (*gk.SeminarStatList, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.SeminarStats(ctx))
}

func (s *GakumasGMService) GetTowerRanking(ctx context.Context, req *gk.TowerRankingRequest) (*gk.TowerRankingPage, error) {
	g, err := s.client(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.TowerRanking(ctx, req.TowerId, req.Q, req.Cursor, req.Limit))
}

// ---------------- 邮件补偿 ----------------

func (s *GakumasGMService) ListMails(ctx context.Context, req *gk.ListMailsRequest) (*gk.ListMailsResponse, error) {
	return s.gakumas.ListMails(ctx, req)
}

func (s *GakumasGMService) GetMail(ctx context.Context, req *gk.GetMailRequest) (*gk.Mail, error) {
	return s.gakumas.GetMail(ctx, req.ServerId, req.Id)
}

func (s *GakumasGMService) SaveMail(ctx context.Context, req *gk.SaveMailRequest) (*gk.Mail, error) {
	actor, err := gmAdmin(ctx, s.gm)
	if err != nil {
		return nil, err
	}
	return s.gakumas.SaveMail(ctx, actor, req)
}

func (s *GakumasGMService) DeleteMail(ctx context.Context, req *gk.DeleteMailRequest) (*gk.DeleteMailResponse, error) {
	actor, err := gmAdmin(ctx, s.gm)
	if err != nil {
		return nil, err
	}
	if err := s.gakumas.DeleteMail(ctx, actor, req.ServerId, req.Id); err != nil {
		return nil, err
	}
	return &gk.DeleteMailResponse{}, nil
}

func (s *GakumasGMService) DryRunMail(ctx context.Context, req *gk.DryRunMailRequest) (*gk.DryRunMailResponse, error) {
	actor, err := gmAdmin(ctx, s.gm)
	if err != nil {
		return nil, err
	}
	return s.gakumas.DryRunMail(ctx, actor, req.ServerId, req.Id)
}

func (s *GakumasGMService) SendMail(ctx context.Context, req *gk.SendMailRequest) (*gk.Mail, error) {
	actor, err := gmAdmin(ctx, s.gm)
	if err != nil {
		return nil, err
	}
	return s.gakumas.SendMail(ctx, actor, req)
}

func (s *GakumasGMService) CancelMail(ctx context.Context, req *gk.CancelMailRequest) (*gk.Mail, error) {
	actor, err := gmAdmin(ctx, s.gm)
	if err != nil {
		return nil, err
	}
	return s.gakumas.CancelMail(ctx, actor, req.ServerId, req.Id)
}

func (s *GakumasGMService) RevokeMail(ctx context.Context, req *gk.RevokeMailRequest) (*gk.Mail, error) {
	actor, err := gmAdmin(ctx, s.gm)
	if err != nil {
		return nil, err
	}
	return s.gakumas.RevokeMail(ctx, actor, req)
}

// ---------------- 兑换码 ----------------

func (s *GakumasGMService) ListGiftCodeBatches(ctx context.Context, req *gk.ListGiftCodeBatchesRequest) (*gk.ListGiftCodeBatchesResponse, error) {
	return s.gakumas.ListBatches(ctx, req)
}

func (s *GakumasGMService) GetGiftCodeBatch(ctx context.Context, req *gk.GetGiftCodeBatchRequest) (*gk.GetGiftCodeBatchResponse, error) {
	return s.gakumas.GetBatch(ctx, req.ServerId, req.Id)
}

func (s *GakumasGMService) CreateGiftCodeBatch(ctx context.Context, req *gk.CreateGiftCodeBatchRequest) (*gk.GiftCodeBatch, error) {
	actor, err := gmAdmin(ctx, s.gm)
	if err != nil {
		return nil, err
	}
	return s.gakumas.CreateBatch(ctx, actor, req)
}

func (s *GakumasGMService) UpdateGiftCodeBatch(ctx context.Context, req *gk.UpdateGiftCodeBatchRequest) (*gk.GiftCodeBatch, error) {
	return s.gakumas.UpdateBatch(ctx, req)
}

func (s *GakumasGMService) DisableGiftCodeBatch(ctx context.Context, req *gk.DisableGiftCodeBatchRequest) (*gk.GiftCodeBatch, error) {
	actor, err := gmAdmin(ctx, s.gm)
	if err != nil {
		return nil, err
	}
	return s.gakumas.DisableBatch(ctx, actor, req.ServerId, req.Id)
}

func (s *GakumasGMService) ListGiftCodes(ctx context.Context, req *gk.ListGiftCodesRequest) (*gk.ListGiftCodesResponse, error) {
	return s.gakumas.ListCodes(ctx, req)
}

func (s *GakumasGMService) ListGiftCodeRedeems(ctx context.Context, req *gk.ListGiftCodeRedeemsRequest) (*gk.ListGiftCodeRedeemsResponse, error) {
	return s.gakumas.ListRedeems(ctx, req)
}

// ---------------- 玩家的游戏空间 ----------------

type GakumasPassportService struct {
	gk.UnimplementedGakumasPassportServiceServer

	passport *biz.PassportUsecase
}

func NewGakumasPassportService(passport *biz.PassportUsecase) *GakumasPassportService {
	return &GakumasPassportService{passport: passport}
}

// mine 当前用户在这台学マス 服务器上的号。
func (s *GakumasPassportService) mine(ctx context.Context, serverID string) (*gakumas.Client, *biz.MyAccount, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, nil, err
	}
	a, err := s.passport.MyAccount(ctx, c.UserID, serverID, gakumas.ID)
	if err != nil {
		return nil, nil, err
	}
	return gakumas.New(a.Client), a, nil
}

// GetGame 游戏与已配置的玩法（玩家看不到服务端与资源版本）。
func (s *GakumasPassportService) GetGame(ctx context.Context, req *gk.MyRequest) (*gk.PlayerGame, error) {
	g, _, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	m, err := g.Manifest(ctx)
	if err != nil {
		return nil, biz.GameMGPError(err)
	}
	return &gk.PlayerGame{Game: m.Game, Modes: m.Modes}, nil
}

func (s *GakumasPassportService) GetMyPlayer(ctx context.Context, req *gk.MyRequest) (*gk.PlayerDetail, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Player(ctx, a.PID))
}

func (s *GakumasPassportService) ListMyIdolCards(ctx context.Context, req *gk.MyIdolCardsRequest) (*gk.IdolCardPage, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.IdolCards(ctx, a.PID, gakumas.IdolCardFilter{Q: req.Q, CharacterID: req.CharacterId, Rarity: req.Rarity, IDs: req.IdolCardIds}, req.Cursor, req.Limit))
}

func (s *GakumasPassportService) ListMySupportCards(ctx context.Context, req *gk.MySupportCardsRequest) (*gk.SupportCardPage, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.SupportCards(ctx, a.PID, gakumas.SupportCardFilter{Q: req.Q, Rarity: req.Rarity, IDs: req.SupportCardIds}, req.Cursor, req.Limit))
}

func (s *GakumasPassportService) ListMyGifts(ctx context.Context, req *gk.MyGiftsRequest) (*gk.GiftPage, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Gifts(ctx, a.PID, gakumas.GiftFilter{State: req.State, Source: req.Source, Expiring: req.Expiring}, req.Cursor, req.Limit))
}

func (s *GakumasPassportService) ListMyGashaDraws(ctx context.Context, req *gk.MyGashaDrawsRequest) (*gk.GashaDrawPage, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.GashaDraws(ctx, a.PID, req.GashaIds, req.CardIds, req.Cursor, req.Limit))
}

func (s *GakumasPassportService) ListMyMemories(ctx context.Context, req *gk.MyMemoriesRequest) (*gk.MemoryPage, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Memories(ctx, a.PID, gakumas.MemoryFilter{
		Produced:    req.Produced,
		Q:           req.Q,
		Rarity:      req.Rarity,
		Grades:      req.Grades,
		IdolCardIDs: req.IdolCardIds,
	}, req.Cursor, req.Limit))
}

func (s *GakumasPassportService) GetMyMemory(ctx context.Context, req *gk.MyMemoryRequest) (*gk.MemoryDetail, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.Memory(ctx, a.PID, req.MemoryId))
}

// GetMemoryPhoto 记忆照片（与游戏里一样，能用这台服务器的玩家都能看）。
func (s *GakumasPassportService) GetMemoryPhoto(ctx context.Context, req *gk.MyMemoryPhotoRequest) (*gk.MemoryPhoto, error) {
	g, _, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.MemoryPhoto(ctx, req.Path))
}

// settingOptions 玩家对自己数据的设置（援助，与游戏内相同）：执行者为当前用户的通行证显示名，每次请求一个新的幂等键。
func settingOptions(a *biz.MyAccount) mgp.OperationOptions {
	return mgp.OperationOptions{Operator: a.Operator, IdempotencyKey: "passport-" + uuid.NewString()}
}

// SetMyRentalMemory 设为援助（资料展示并出借）的记忆，与游戏内 Profile/UpdateMemory 相同。
func (s *GakumasPassportService) SetMyRentalMemory(ctx context.Context, req *gk.MyRentalMemoryRequest) (*gk.RentalChange, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.SetRentalMemory(ctx, a.PID, req.MemoryId, settingOptions(a)))
}

// SetMyRentalSupportCard 设为援助（资料展示并出借）的支援卡，与游戏内 Profile/UpdateSupportCard 相同。
func (s *GakumasPassportService) SetMyRentalSupportCard(ctx context.Context, req *gk.MyRentalSupportCardRequest) (*gk.RentalChange, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.SetRentalSupportCard(ctx, a.PID, req.SupportCardId, settingOptions(a)))
}

func (s *GakumasPassportService) GetMyMeishiImage(ctx context.Context, req *gk.MyRequest) (*gk.MeishiImage, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.MeishiImage(ctx, a.PID))
}

func (s *GakumasPassportService) GetMyPvp(ctx context.Context, req *gk.MyRequest) (*gk.PlayerPvp, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.PlayerPvp(ctx, a.PID))
}

func (s *GakumasPassportService) GetMySeminar(ctx context.Context, req *gk.MyRequest) (*gk.PlayerSeminar, error) {
	g, a, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	return gameResult(g.PlayerSeminar(ctx, a.PID))
}

// ListOngoingGashas 现在开放的卡池。
func (s *GakumasPassportService) ListOngoingGashas(ctx context.Context, req *gk.MyRequest) (*gk.GashaEntryPage, error) {
	g, _, err := s.mine(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	items, err := g.OpenGashas(ctx, time.Now())
	if err != nil {
		return nil, biz.GameMGPError(err)
	}
	return &gk.GashaEntryPage{Items: items, Total: int32(len(items))}, nil
}
