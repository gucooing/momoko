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
