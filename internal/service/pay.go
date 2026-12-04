package service

import (
	"context"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
)

// PayUserService 通行证端口上的钱包与付款页：只处理登录玩家自己的余额、收支与订单。
type PayUserService struct {
	v1.UnimplementedPayUserServiceServer

	uc *biz.PayUsecase
}

func NewPayUserService(uc *biz.PayUsecase) *PayUserService {
	return &PayUserService{
		uc: uc,
	}
}

func (s *PayUserService) ListWalletTransactions(ctx context.Context, req *v1.ListWalletTransactionsRequest) (*v1.ListWalletTransactionsResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.WalletTransactions(ctx, c.UserID, req)
}

func (s *PayUserService) ListMyPayOrders(ctx context.Context, req *v1.ListMyPayOrdersRequest) (*v1.ListMyPayOrdersResponse, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.MyOrders(ctx, c.UserID, req)
}

func (s *PayUserService) GetCashierOrder(ctx context.Context, req *v1.PayOrderNoRequest) (*v1.CashierOrder, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.CashierOrder(ctx, c.UserID, req.OrderNo)
}

func (s *PayUserService) PayCashierOrder(ctx context.Context, req *v1.PayOrderNoRequest) (*v1.CashierOrder, error) {
	c, err := me(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Pay(ctx, c.UserID, req.OrderNo)
}

// PayMerchantService 通行证端口上的商户接口：调用方已由通行证端口的鉴权按商户签名认出。
type PayMerchantService struct {
	v1.UnimplementedPayMerchantServiceServer

	uc *biz.PayUsecase
}

func NewPayMerchantService(uc *biz.PayUsecase) *PayMerchantService {
	return &PayMerchantService{
		uc: uc,
	}
}

func (s *PayMerchantService) CreateMerchantPayOrder(ctx context.Context, req *v1.CreateMerchantPayOrderRequest) (*v1.MerchantPayOrder, error) {
	return s.uc.CreateOrder(ctx, req)
}

func (s *PayMerchantService) GetMerchantPayOrder(ctx context.Context, req *v1.MerchantPayOrderRequest) (*v1.MerchantPayOrder, error) {
	return s.uc.MerchantOrder(ctx, req.MerchantOrderNo)
}

func (s *PayMerchantService) CloseMerchantPayOrder(ctx context.Context, req *v1.MerchantPayOrderRequest) (*v1.MerchantPayOrder, error) {
	return s.uc.CloseMerchantOrder(ctx, req.MerchantOrderNo)
}
