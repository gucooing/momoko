package service

import (
	"context"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/pkg/auth"
)

// PayAdminService 管理后台的支付：流水、订单、商户与余额调整。
type PayAdminService struct {
	v1.UnimplementedPayAdminServiceServer

	uc *biz.PayAdminUsecase
}

func NewPayAdminService(uc *biz.PayAdminUsecase) *PayAdminService {
	return &PayAdminService{
		uc: uc,
	}
}

func payAdminID(ctx context.Context) (string, error) {
	a, ok := auth.FromContext(ctx)
	if !ok {
		return "", biz.ErrTokenInvalid
	}
	return a.UserID, nil
}

func payDone(err error) (*v1.PayEmpty, error) {
	if err != nil {
		return nil, err
	}
	return &v1.PayEmpty{}, nil
}

func (s *PayAdminService) AdjustPayWallets(ctx context.Context, req *v1.AdjustPayWalletsRequest) (*v1.AdjustPayWalletsResponse, error) {
	admin, err := payAdminID(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.AdjustWallets(ctx, admin, req)
}

func (s *PayAdminService) ListPayWallets(ctx context.Context, req *v1.ListPayWalletsRequest) (*v1.ListPayWalletsResponse, error) {
	return s.uc.ListWallets(ctx, req)
}

func (s *PayAdminService) GetPayWallet(ctx context.Context, req *v1.PayWalletRequest) (*v1.PayWallet, error) {
	return s.uc.Wallet(ctx, req.UserId)
}

func (s *PayAdminService) ListPayTransactions(ctx context.Context, req *v1.ListPayTransactionsRequest) (*v1.ListPayTransactionsResponse, error) {
	return s.uc.ListTransactions(ctx, req)
}

func (s *PayAdminService) ListPayOrders(ctx context.Context, req *v1.ListPayOrdersRequest) (*v1.ListPayOrdersResponse, error) {
	return s.uc.ListOrders(ctx, req)
}

func (s *PayAdminService) RefundPayOrder(ctx context.Context, req *v1.RefundPayOrderRequest) (*v1.PayEmpty, error) {
	admin, err := payAdminID(ctx)
	if err != nil {
		return nil, err
	}
	return payDone(s.uc.RefundOrder(ctx, admin, req))
}

func (s *PayAdminService) ClosePayOrder(ctx context.Context, req *v1.PayOrderNoRequest) (*v1.PayEmpty, error) {
	return payDone(s.uc.CloseOrder(ctx, req.OrderNo))
}

func (s *PayAdminService) MarkPayOrderPaid(ctx context.Context, req *v1.PayOrderNoRequest) (*v1.PayEmpty, error) {
	admin, err := payAdminID(ctx)
	if err != nil {
		return nil, err
	}
	return payDone(s.uc.MarkOrderPaid(ctx, admin, req.OrderNo))
}

func (s *PayAdminService) NotifyPayOrder(ctx context.Context, req *v1.PayOrderNoRequest) (*v1.PayEmpty, error) {
	return payDone(s.uc.NotifyOrder(ctx, req.OrderNo))
}

func (s *PayAdminService) NotifyUndeliveredPayOrders(ctx context.Context, req *v1.NotifyUndeliveredPayOrdersRequest) (*v1.NotifyUndeliveredPayOrdersResponse, error) {
	return s.uc.NotifyUndelivered(ctx, req)
}

func (s *PayAdminService) SearchPayServers(ctx context.Context, req *v1.SearchGameServersRequest) (*v1.SearchGameServersResponse, error) {
	return s.uc.SearchServers(ctx, req)
}

func (s *PayAdminService) GetPayMerchant(ctx context.Context, req *v1.PayMerchantIdRequest) (*v1.GetPayMerchantResponse, error) {
	return s.uc.GetMerchant(ctx, req.Id)
}

func (s *PayAdminService) ListPayMerchants(ctx context.Context, req *v1.ListPayMerchantsRequest) (*v1.ListPayMerchantsResponse, error) {
	return s.uc.ListMerchants(ctx, req)
}

func (s *PayAdminService) CreatePayMerchant(ctx context.Context, req *v1.CreatePayMerchantRequest) (*v1.PayMerchantKey, error) {
	return s.uc.CreateMerchant(ctx, req)
}

func (s *PayAdminService) UpdatePayMerchant(ctx context.Context, req *v1.UpdatePayMerchantRequest) (*v1.PayEmpty, error) {
	return payDone(s.uc.UpdateMerchant(ctx, req))
}

func (s *PayAdminService) ResetPayMerchantKey(ctx context.Context, req *v1.PayMerchantIdRequest) (*v1.PayMerchantKey, error) {
	return s.uc.ResetMerchantKey(ctx, req.Id)
}
