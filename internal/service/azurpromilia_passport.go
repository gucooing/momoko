package service

import (
	"context"

	az "momoko/api/gen/v1/azurpromilia"
	"momoko/internal/biz"
	"momoko/pkg/mgp/azurpromilia"
)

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
