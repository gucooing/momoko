package biz

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	entmerchant "momoko/internal/data/ent/gen/paymerchant"
	entorder "momoko/internal/data/ent/gen/payorder"
	enttx "momoko/internal/data/ent/gen/wallettransaction"
	"momoko/pkg/paysign"
	"momoko/pkg/response"
	"momoko/pkg/task"
)

const (
	// payWatchTick 订单自己的循环看一次订单的间隔。
	payWatchTick = time.Second
	// paySweepInterval 定时任务扫描到期未关闭与通知未送达订单的间隔。
	paySweepInterval = 5 * time.Minute
	paySweepType     = "pay.sweep"
	payNotifyTimeout = 10 * time.Second
)

var (
	ErrPayOrderNotFound       = response.BadRequest("PAY_ORDER_NOT_FOUND")
	ErrPayOrderNotPayable     = response.BadRequest("PAY_ORDER_NOT_PAYABLE")
	ErrPayOrderExpired        = response.BadRequest("PAY_ORDER_EXPIRED")
	ErrPayBalanceInsufficient = response.BadRequest("PAY_BALANCE_INSUFFICIENT")

	ErrPayMerchantUnauthorized = response.Unauthorized("PAY_SIGNATURE_INVALID")
	ErrPayMerchantDisabled     = response.BadRequest("PAY_MERCHANT_DISABLED")
	ErrPayMerchantInvalid      = response.BadRequest("PAY_INVALID_ARGUMENT")
	ErrPayMerchantUser         = response.BadRequest("PAY_USER_NOT_FOUND")
	ErrPayMerchantConflict     = response.BadRequest("PAY_ORDER_CONFLICT")
	ErrPayMerchantNotOpen      = response.BadRequest("PAY_ORDER_NOT_OPEN")
)

var (
	ErrPayRepoConflict     = errors.New("pay: conflict")
	ErrPayRepoInsufficient = errors.New("pay: insufficient balance")
	ErrPayRepoUser         = errors.New("pay: user not found")
)

type PayTxFilter struct {
	UserID string
	Type   enttx.Type
	Offset int
	Limit  int
}

type PayWalletFilter struct {
	Q      string
	Offset int
	Limit  int
}

// PayWalletSelection 要调整余额的用户：勾选的 UserIDs，或 All 时符合 Q 的全部用户（Q 为空即全部）。
type PayWalletSelection struct {
	UserIDs []string
	All     bool
	Q       string
}

type PayMerchantFilter struct {
	Q      string
	Type   entmerchant.Type
	Offset int
	Limit  int
}

type PayOrderFilter struct {
	MerchantID string
	UserID     string
	Status     entorder.Status
	Q          string
	Offset     int
	Limit      int
}

type PayRepo interface {
	CreateMerchant(ctx context.Context, m *gen.PayMerchant) error
	Merchant(ctx context.Context, id string) (*gen.PayMerchant, error)
	Merchants(ctx context.Context, f PayMerchantFilter) ([]*gen.PayMerchant, int, error)
	MerchantsByIDs(ctx context.Context, ids []string) ([]*gen.PayMerchant, error)
	UpdateMerchant(ctx context.Context, id, name, notifyURL string, enabled bool) error
	SetMerchantKeys(ctx context.Context, id, publicKey, platformPrivateKey, notifyURL string) error
	GameServers(ctx context.Context, ids []string) ([]*gen.GameServer, error)
	GameServerByAppID(ctx context.Context, appID string) (*gen.GameServer, error)

	CreateOrder(ctx context.Context, o *gen.PayOrder) (*gen.PayOrder, error)
	Order(ctx context.Context, orderNo string) (*gen.PayOrder, error)
	OrderByMerchant(ctx context.Context, merchantID, merchantOrderNo string) (*gen.PayOrder, error)
	OrdersByNos(ctx context.Context, orderNos []string) ([]*gen.PayOrder, error)
	ListOrders(ctx context.Context, f PayOrderFilter) ([]*gen.PayOrder, int, error)
	// UserOrders 一个用户的订单（全部状态），新的在前
	UserOrders(ctx context.Context, userID string, offset, limit int) ([]*gen.PayOrder, int, error)
	PayOrder(ctx context.Context, orderNo, userID string, now time.Time) (*gen.PayOrder, error)
	CloseOrder(ctx context.Context, orderNo string, now time.Time) (*gen.PayOrder, error)
	// MarkOrderPaid 把待支付的订单标记为已支付（不扣余额，记操作人）；不是待支付时为 ErrPayRepoConflict
	MarkOrderPaid(ctx context.Context, orderNo, operator string, now time.Time) error
	// ExpireOrder 把过了截止时间还没支付的一笔订单标为已超时；ExpireOverdue 处理全部这样的订单
	ExpireOrder(ctx context.Context, orderNo string, now time.Time) error
	ExpireOverdue(ctx context.Context, now time.Time) (int, error)
	RefundOrder(ctx context.Context, orderNo, reason, operator string, now time.Time) error
	RequestNotify(ctx context.Context, orderNo string) error
	UndeliveredOrders(ctx context.Context, merchantID string) ([]*gen.PayOrder, error)
	SaveNotifyResult(ctx context.Context, orderNo string, status entorder.Status, notifyError string, now time.Time) error

	// AdjustBalances 在一个事务里调整选中用户的余额并各记一条流水，回调整的用户数；勾选的用户有不存在的为 ErrPayRepoUser，
	// 有不够扣（或加后溢出）的为 ErrPayRepoInsufficient，都不调整。
	AdjustBalances(ctx context.Context, sel PayWalletSelection, amount int64, note, operator string, now time.Time) (int, error)
	ListTransactions(ctx context.Context, f PayTxFilter) ([]*gen.WalletTransaction, int, error)
	Users(ctx context.Context, ids []string) ([]*gen.PassportUser, error)
	Wallets(ctx context.Context, f PayWalletFilter) ([]*gen.PassportUser, int, error)
}

// PayUsecase 用户端的支付：商户下单与查单、玩家的钱包与付款，以及把结果通知商户。
type PayUsecase struct {
	repo     PayRepo
	config   ConfigRepo
	verifier *paysign.Verifier
	client   *http.Client
	log      *log.Helper

	mu       sync.Mutex
	watching map[string]bool
	sending  map[string]bool
}

func NewPayUsecase(repo PayRepo, config ConfigRepo, tasks *task.Manager, logger log.Logger) *PayUsecase {
	uc := &PayUsecase{
		repo:     repo,
		config:   config,
		verifier: paysign.NewVerifier(),
		client: &http.Client{
			Timeout: payNotifyTimeout,
		},
		log:      log.NewHelper(log.With(logger, "module", "biz/pay")),
		watching: map[string]bool{},
		sending:  map[string]bool{},
	}
	_ = tasks.EnsureSingleton(context.Background(), &paySweepTask{uc: uc})
	return uc
}

// PayMerchantIdentity 认出的商户：商户记录与它对外的商户号。
type PayMerchantIdentity struct {
	Merchant *gen.PayMerchant
	No       string
}

type payMerchantKey struct{}

func WithPayMerchant(ctx context.Context, m *PayMerchantIdentity) context.Context {
	return context.WithValue(ctx, payMerchantKey{}, m)
}

func payMerchantFrom(ctx context.Context) (*PayMerchantIdentity, error) {
	m, ok := ctx.Value(payMerchantKey{}).(*PayMerchantIdentity)
	if !ok {
		return nil, ErrPayMerchantUnauthorized
	}
	return m, nil
}

// merchantByNo 按商户号找商户：通用商户的商户号是它的记录 id，游戏服务器商户的商户号是服务器的客户端应用 ID。
func (uc *PayUsecase) merchantByNo(ctx context.Context, no string) (*PayMerchantIdentity, error) {
	m, err := uc.repo.Merchant(ctx, no)
	if err == nil && m.Type == entmerchant.TypeGeneral {
		return &PayMerchantIdentity{
			Merchant: m,
			No:       no,
		}, nil
	}
	if err != nil && !gen.IsNotFound(err) {
		return nil, err
	}
	s, err := uc.repo.GameServerByAppID(ctx, no)
	if err != nil {
		return nil, err
	}
	m, err = uc.repo.Merchant(ctx, s.ID)
	if err != nil {
		return nil, err
	}
	return &PayMerchantIdentity{
		Merchant: m,
		No:       no,
	}, nil
}

// AuthenticateMerchant 认出商户请求：签名能用商户公钥验过、没有重放，且商户已启用。
func (uc *PayUsecase) AuthenticateMerchant(ctx context.Context, h http.Header, method, uri string, body []byte) (*PayMerchantIdentity, error) {
	var id *PayMerchantIdentity
	_, err := uc.verifier.Verify(h, method, uri, body, func(no string) (*rsa.PublicKey, error) {
		found, err := uc.merchantByNo(ctx, no)
		if err != nil {
			return nil, err
		}
		id = found
		return paysign.ParsePublicKey(found.Merchant.PublicKey)
	})
	if err != nil {
		if !errors.Is(err, paysign.ErrSignature) && !gen.IsNotFound(err) {
			uc.log.Errorf("pay: authenticate merchant: %v", err)
		}
		return nil, ErrPayMerchantUnauthorized
	}
	if !id.Merchant.Enabled {
		return nil, ErrPayMerchantDisabled
	}
	return id, nil
}

func newPayOrderNo(now time.Time) (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10_000_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("P%s%010d", now.UTC().Format("20060102150405"), n.Int64()), nil
}

func samePayOrder(o *gen.PayOrder, req *v1.CreateMerchantPayOrderRequest) bool {
	return o.UserID == req.UserId && o.Amount == req.Amount && o.Subject == req.Subject && o.Attach == req.Attach
}

// CreateOrder 商户下单；同一商户订单号只建一次，内容相同的重复下单返回原订单。新订单起自己的循环。
func (uc *PayUsecase) CreateOrder(ctx context.Context, req *v1.CreateMerchantPayOrderRequest) (*v1.MerchantPayOrder, error) {
	m, err := payMerchantFrom(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if req.UserId == "" || req.ExpireTime == nil || !req.ExpireTime.AsTime().After(now) ||
		entorder.MerchantOrderNoValidator(req.MerchantOrderNo) != nil || entorder.SubjectValidator(req.Subject) != nil ||
		entorder.AmountValidator(req.Amount) != nil || entorder.AttachValidator(req.Attach) != nil {
		return nil, ErrPayMerchantInvalid
	}
	if o, err := uc.repo.OrderByMerchant(ctx, m.Merchant.ID, req.MerchantOrderNo); err == nil {
		if !samePayOrder(o, req) {
			return nil, ErrPayMerchantConflict
		}
		return uc.merchantView(ctx, o, m.No)
	} else if !gen.IsNotFound(err) {
		return nil, ErrSystem(err)
	}
	users, err := uc.repo.Users(ctx, []string{req.UserId})
	if err != nil {
		return nil, ErrSystem(err)
	}
	if len(users) == 0 {
		return nil, ErrPayMerchantUser
	}
	no, err := newPayOrderNo(now)
	if err != nil {
		return nil, ErrSystem(err)
	}
	o, err := uc.repo.CreateOrder(ctx, &gen.PayOrder{
		ID:              no,
		MerchantID:      m.Merchant.ID,
		MerchantOrderNo: req.MerchantOrderNo,
		UserID:          req.UserId,
		Subject:         req.Subject,
		Amount:          req.Amount,
		Attach:          req.Attach,
		// SQLite 按文本比较时间：截止时间与其他时间一样存本地时区
		ExpireTime: req.ExpireTime.AsTime().Local(),
	})
	if errors.Is(err, ErrPayRepoConflict) {
		if o, err := uc.repo.OrderByMerchant(ctx, m.Merchant.ID, req.MerchantOrderNo); err == nil && samePayOrder(o, req) {
			return uc.merchantView(ctx, o, m.No)
		}
		return nil, ErrPayMerchantConflict
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	uc.log.Infof("pay: order %s created by merchant %s for user %s: %s %d", o.ID, m.No, o.UserID, o.Subject, o.Amount)
	uc.watch(o.ID)
	return uc.merchantView(ctx, o, m.No)
}

func (uc *PayUsecase) merchantOrder(ctx context.Context, m *PayMerchantIdentity, merchantOrderNo string) (*gen.PayOrder, error) {
	o, err := uc.repo.OrderByMerchant(ctx, m.Merchant.ID, merchantOrderNo)
	if gen.IsNotFound(err) {
		return nil, ErrPayOrderNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return o, nil
}

func (uc *PayUsecase) MerchantOrder(ctx context.Context, merchantOrderNo string) (*v1.MerchantPayOrder, error) {
	m, err := payMerchantFrom(ctx)
	if err != nil {
		return nil, err
	}
	o, err := uc.merchantOrder(ctx, m, merchantOrderNo)
	if err != nil {
		return nil, err
	}
	return uc.merchantView(ctx, o, m.No)
}

func (uc *PayUsecase) CloseMerchantOrder(ctx context.Context, merchantOrderNo string) (*v1.MerchantPayOrder, error) {
	m, err := payMerchantFrom(ctx)
	if err != nil {
		return nil, err
	}
	o, err := uc.merchantOrder(ctx, m, merchantOrderNo)
	if err != nil {
		return nil, err
	}
	if o.Status == entorder.StatusClosed || o.Status == entorder.StatusExpired {
		return uc.merchantView(ctx, o, m.No)
	}
	c, err := uc.repo.CloseOrder(ctx, o.ID, time.Now())
	if errors.Is(err, ErrPayRepoConflict) {
		return nil, ErrPayMerchantNotOpen
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return uc.merchantView(ctx, c, m.No)
}

// merchantView 商户接口回给商户的订单，带付款页地址（用户端对外地址下的 /pay/{订单号}）。
func (uc *PayUsecase) merchantView(ctx context.Context, o *gen.PayOrder, merchantNo string) (*v1.MerchantPayOrder, error) {
	site, err := PassportURL(ctx, uc.config)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if site == "" {
		return nil, ErrPassportURLUnset
	}
	out := payMerchantOrder(o, merchantNo)
	out.PayUrl = site + "/pay/" + url.PathEscape(o.ID)
	return out, nil
}

func payMerchantOrder(o *gen.PayOrder, merchantNo string) *v1.MerchantPayOrder {
	return &v1.MerchantPayOrder{
		OrderNo:         o.ID,
		MerchantId:      merchantNo,
		MerchantOrderNo: o.MerchantOrderNo,
		UserId:          o.UserID,
		Amount:          o.Amount,
		Subject:         o.Subject,
		Attach:          o.Attach,
		Status:          string(o.Status),
		CreateTime:      timestamppb.New(o.CreateTime),
		ExpireTime:      timestamppb.New(o.ExpireTime),
		PaidTime:        tsOrNil(o.PaidTime),
		ClosedTime:      tsOrNil(o.ClosedTime),
		RefundedTime:    tsOrNil(o.RefundedTime),
	}
}

// payMerchantView 商户对外的商户号与名称：通用商户取它自己的，游戏服务器商户取绑定的服务器（客户端应用 ID 与服务器名称）。
type payMerchantView struct {
	No   string
	Name string
}

func payMerchantViews(ctx context.Context, repo PayRepo, ids []string) (map[string]payMerchantView, error) {
	out := map[string]payMerchantView{}
	seen := map[string]bool{}
	uniq := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	if len(uniq) == 0 {
		return out, nil
	}
	list, err := repo.MerchantsByIDs(ctx, uniq)
	if err != nil {
		return nil, ErrSystem(err)
	}
	var servers []string
	for _, m := range list {
		if m.Type == entmerchant.TypeGeneral {
			out[m.ID] = payMerchantView{
				No:   m.ID,
				Name: m.Name,
			}
			continue
		}
		servers = append(servers, m.ID)
	}
	if len(servers) == 0 {
		return out, nil
	}
	found, err := repo.GameServers(ctx, servers)
	if err != nil {
		return nil, ErrSystem(err)
	}
	for _, g := range found {
		v := payMerchantView{
			Name: g.Name,
		}
		if g.ClientAppID != nil {
			v.No = *g.ClientAppID
		}
		out[g.ID] = v
	}
	return out, nil
}

func payOrderMerchantViews(ctx context.Context, repo PayRepo, orders []*gen.PayOrder) (map[string]payMerchantView, error) {
	ids := make([]string, 0, len(orders))
	for _, o := range orders {
		ids = append(ids, o.MerchantID)
	}
	return payMerchantViews(ctx, repo, ids)
}

func payOrderSubjects(ctx context.Context, repo PayRepo, list []*gen.WalletTransaction) (map[string]string, error) {
	var nos []string
	for _, t := range list {
		if t.OrderNo != "" {
			nos = append(nos, t.OrderNo)
		}
	}
	out := map[string]string{}
	if len(nos) == 0 {
		return out, nil
	}
	orders, err := repo.OrdersByNos(ctx, nos)
	if err != nil {
		return nil, ErrSystem(err)
	}
	for _, o := range orders {
		out[o.ID] = o.Subject
	}
	return out, nil
}

func cashierOrder(o *gen.PayOrder, merchant string) *v1.CashierOrder {
	return &v1.CashierOrder{
		OrderNo:      o.ID,
		MerchantName: merchant,
		Subject:      o.Subject,
		Amount:       o.Amount,
		Status:       string(o.Status),
		CreateTime:   timestamppb.New(o.CreateTime),
		ExpireTime:   timestamppb.New(o.ExpireTime),
		PaidTime:     tsOrNil(o.PaidTime),
		MarkedPaid:   o.PaidBy != "",
	}
}

func (uc *PayUsecase) WalletTransactions(ctx context.Context, userID string, req *v1.ListWalletTransactionsRequest) (*v1.ListWalletTransactionsResponse, error) {
	page, size := pageOf(req.Page, req.PageSize, 20)
	list, total, err := uc.repo.ListTransactions(ctx, PayTxFilter{
		UserID: userID,
		Offset: (page - 1) * size,
		Limit:  size,
	})
	if err != nil {
		return nil, ErrSystem(err)
	}
	subjects, err := payOrderSubjects(ctx, uc.repo, list)
	if err != nil {
		return nil, err
	}
	out := &v1.ListWalletTransactionsResponse{
		Items: make([]*v1.WalletTransaction, 0, len(list)),
		Total: int32(total),
	}
	for _, t := range list {
		out.Items = append(out.Items, &v1.WalletTransaction{
			Id:           t.ID,
			Type:         string(t.Type),
			Amount:       t.Amount,
			BalanceAfter: t.BalanceAfter,
			OrderNo:      t.OrderNo,
			Subject:      subjects[t.OrderNo],
			Note:         t.Note,
			CreateTime:   timestamppb.New(t.CreateTime),
		})
	}
	return out, nil
}

// MyOrders 玩家自己的订单（全部状态），新的在前。
func (uc *PayUsecase) MyOrders(ctx context.Context, userID string, req *v1.ListMyPayOrdersRequest) (*v1.ListMyPayOrdersResponse, error) {
	page, size := pageOf(req.Page, req.PageSize, 20)
	list, total, err := uc.repo.UserOrders(ctx, userID, (page-1)*size, size)
	if err != nil {
		return nil, ErrSystem(err)
	}
	views, err := payOrderMerchantViews(ctx, uc.repo, list)
	if err != nil {
		return nil, err
	}
	out := &v1.ListMyPayOrdersResponse{
		Items: make([]*v1.CashierOrder, 0, len(list)),
		Total: int32(total),
	}
	for _, o := range list {
		out.Items = append(out.Items, cashierOrder(o, views[o.MerchantID].Name))
	}
	return out, nil
}

func (uc *PayUsecase) ownOrder(ctx context.Context, userID, orderNo string) (*gen.PayOrder, error) {
	o, err := uc.repo.Order(ctx, orderNo)
	if gen.IsNotFound(err) || err == nil && o.UserID != userID {
		return nil, ErrPayOrderNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return o, nil
}

func (uc *PayUsecase) cashierView(ctx context.Context, o *gen.PayOrder) (*v1.CashierOrder, error) {
	views, err := payOrderMerchantViews(ctx, uc.repo, []*gen.PayOrder{o})
	if err != nil {
		return nil, err
	}
	return cashierOrder(o, views[o.MerchantID].Name), nil
}

func (uc *PayUsecase) CashierOrder(ctx context.Context, userID, orderNo string) (*v1.CashierOrder, error) {
	o, err := uc.ownOrder(ctx, userID, orderNo)
	if err != nil {
		return nil, err
	}
	return uc.cashierView(ctx, o)
}

// Pay 玩家用余额付自己的订单：订单转为已支付、扣款、记流水在同一事务里完成。
func (uc *PayUsecase) Pay(ctx context.Context, userID, orderNo string) (*v1.CashierOrder, error) {
	o, err := uc.ownOrder(ctx, userID, orderNo)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if o.Status == entorder.StatusExpired || (o.Status == entorder.StatusCreated && !now.Before(o.ExpireTime)) {
		return nil, ErrPayOrderExpired
	}
	if o.Status != entorder.StatusCreated {
		return nil, ErrPayOrderNotPayable
	}
	paid, err := uc.repo.PayOrder(ctx, o.ID, userID, now)
	switch {
	case errors.Is(err, ErrPayRepoInsufficient):
		return nil, ErrPayBalanceInsufficient
	case errors.Is(err, ErrPayRepoConflict):
		return nil, ErrPayOrderNotPayable
	case err != nil:
		return nil, ErrSystem(err)
	}
	uc.log.Infof("pay: order %s paid by user %s: %d", paid.ID, userID, paid.Amount)
	return uc.cashierView(ctx, paid)
}

func (uc *PayUsecase) claim(set map[string]bool, orderNo string) bool {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	if set[orderNo] {
		return false
	}
	set[orderNo] = true
	return true
}

func (uc *PayUsecase) release(set map[string]bool, orderNo string) {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	delete(set, orderNo)
}

// watch 订单自己的循环：每秒看一次订单，通知待送达就通知商户；付款后通知送达即停，到截止时间仍未付款就关闭订单并停止。
func (uc *PayUsecase) watch(orderNo string) {
	if !uc.claim(uc.watching, orderNo) {
		return
	}
	go func() {
		defer uc.release(uc.watching, orderNo)
		ticker := time.NewTicker(payWatchTick)
		defer ticker.Stop()
		for range ticker.C {
			ctx := context.Background()
			o, err := uc.repo.Order(ctx, orderNo)
			if err != nil {
				uc.log.Errorf("pay: watch order %s: %v", orderNo, err)
				return
			}
			if o.NotifyState == entorder.NotifyStatePending {
				uc.notify(ctx, o)
				continue
			}
			if o.Status != entorder.StatusCreated {
				return
			}
			now := time.Now()
			if now.Before(o.ExpireTime) {
				continue
			}
			if err := uc.repo.ExpireOrder(ctx, o.ID, now); err != nil {
				uc.log.Errorf("pay: expire order %s: %v", o.ID, err)
			}
			return
		}
	}()
}

// NotifyNow 马上把订单的结果通知商户一次（管理端重新通知与退款后用）。
func (uc *PayUsecase) NotifyNow(o *gen.PayOrder) {
	go uc.notify(context.Background(), o)
}

// notify 把订单的当前结果通知商户一次并记下结果；同一订单同时只发一次。
func (uc *PayUsecase) notify(ctx context.Context, o *gen.PayOrder) {
	if !uc.claim(uc.sending, o.ID) {
		return
	}
	defer uc.release(uc.sending, o.ID)
	msg := ""
	if err := uc.send(ctx, o); err != nil {
		msg = err.Error()
		uc.log.Warnf("pay: notify order %s (%s): %v", o.ID, o.Status, err)
	}
	if err := uc.repo.SaveNotifyResult(ctx, o.ID, o.Status, msg, time.Now()); err != nil {
		uc.log.Errorf("pay: save notify result of %s: %v", o.ID, err)
	}
}

func (uc *PayUsecase) send(ctx context.Context, o *gen.PayOrder) error {
	m, err := uc.repo.Merchant(ctx, o.MerchantID)
	if err != nil {
		return fmt.Errorf("商户 %s: %w", o.MerchantID, err)
	}
	views, err := payOrderMerchantViews(ctx, uc.repo, []*gen.PayOrder{o})
	if err != nil {
		return err
	}
	no := views[o.MerchantID].No
	if no == "" {
		return fmt.Errorf("商户 %s 没有商户号", o.MerchantID)
	}
	raw, err := gameBox().Decrypt(m.PlatformPrivateKey)
	if err != nil {
		return fmt.Errorf("商户的平台私钥不可用: %w", err)
	}
	key, err := paysign.ParsePrivateKey(raw)
	if err != nil {
		return fmt.Errorf("商户的平台私钥不可用: %w", err)
	}
	body, err := protojson.Marshal(payMerchantOrder(o, no))
	if err != nil {
		return err
	}
	target, err := uc.notifyTarget(ctx, m)
	if err != nil {
		return err
	}
	return paysign.Post(ctx, uc.client, target, no, key, body)
}

// notifyTarget 通知发往的地址：通用商户为它填的通知地址；游戏服务器商户为它填的游戏服务端根地址加上这款游戏的支付通知路径。
func (uc *PayUsecase) notifyTarget(ctx context.Context, m *gen.PayMerchant) (string, error) {
	if m.Type != entmerchant.TypeGameServer {
		return m.NotifyURL, nil
	}
	servers, err := uc.repo.GameServers(ctx, []string{m.ID})
	if err != nil {
		return "", err
	}
	if len(servers) == 0 {
		return "", fmt.Errorf("商户 %s 的游戏服务器已不存在", m.ID)
	}
	a, ok := GameAdapterByID(servers[0].Game)
	if !ok || a.PayNotifyPath == "" {
		return "", fmt.Errorf("游戏 %s 不接入支付", servers[0].Game)
	}
	return m.NotifyURL + a.PayNotifyPath, nil
}

// sweep 定时任务的低频扫描：关闭过了截止时间仍未付款的订单，并把通知还没送达的订单各通知一次。
func (uc *PayUsecase) sweep(ctx context.Context) error {
	if n, err := uc.repo.ExpireOverdue(ctx, time.Now()); err != nil {
		return err
	} else if n > 0 {
		uc.log.Infof("pay: %d overdue orders expired", n)
	}
	list, err := uc.repo.UndeliveredOrders(ctx, "")
	if err != nil {
		return err
	}
	for _, o := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		uc.notify(ctx, o)
	}
	return nil
}

type paySweepTask struct {
	uc *PayUsecase
}

func (t *paySweepTask) Meta() task.Meta {
	return task.Meta{
		ID:       paySweepType,
		Type:     paySweepType,
		Kind:     task.KindScheduled,
		Resume:   task.ResumeAlways,
		Interval: paySweepInterval,
		Title:    "支付订单到期关闭与通知补发",
	}
}

func (t *paySweepTask) Payload() any { return nil }

func (t *paySweepTask) Run(ctx context.Context, _ task.Reporter) error {
	return t.uc.sweep(ctx)
}
