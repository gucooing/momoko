package biz

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	entmerchant "momoko/internal/data/ent/gen/paymerchant"
	entorder "momoko/internal/data/ent/gen/payorder"
	enttx "momoko/internal/data/ent/gen/wallettransaction"
	"momoko/pkg/paysign"
	"momoko/pkg/response"
)

var (
	ErrPayAdminOrderNotFound    = response.BadRequest("支付订单不存在")
	ErrPayAdminNotPaid          = response.BadRequest("只有已支付的订单可以退款")
	ErrPayAdminNotOpen          = response.BadRequest("只有待支付的订单可以关闭")
	ErrPayAdminNotPayable       = response.BadRequest("只有待支付的订单可以标记为已支付")
	ErrPayAdminNoNotify         = response.BadRequest("只有已支付或已退款的订单需要通知商户")
	ErrPayAdminAmount           = response.BadRequest("调整金额不能为 0")
	ErrPayAdminInsufficient     = response.BadRequest("有用户余额不足，不能扣减这么多；没有调整任何用户")
	ErrPayAdminSelection        = response.BadRequest("请选择要调整的用户（一次最多勾选 500 个）")
	ErrPayAdminNoMatch          = response.BadRequest("没有符合条件的用户")
	ErrPayAdminRefundBalance    = response.BadRequest("付款人的通行证账号已不存在，不能退款")
	ErrPayAdminNote             = response.BadRequest("说明太长")
	ErrPayAdminUser             = response.BadRequest("通行证账号不存在")
	ErrPayAdminMerchantNotFound = response.BadRequest("商户不存在")
	ErrPayAdminMerchantName     = response.BadRequest("商户名称不能为空，也不能太长")
	ErrPayAdminNotifyURL        = response.BadRequest("通知地址须是 http:// 或 https:// 开头的完整地址")
	ErrPayAdminServerNotifyURL  = response.BadRequest("游戏服务器商户的通知地址填游戏服务端的根地址（http(s)://主机[:端口]，不带路径），Momoko 按游戏补上接收通知的路径")
	ErrPayAdminGamePay          = response.BadRequest("这款游戏不接入支付")
	ErrPayAdminMerchantType     = response.BadRequest("商户类型不正确")
	ErrPayAdminMerchantExists   = response.BadRequest("这台游戏服务器已经是商户了")
	ErrPayAdminNoClientApp      = response.BadRequest("这台游戏服务器还没有客户端应用，请先在它的「接入设置 → 客户端」生成")
	ErrPayAdminTxType           = response.BadRequest("流水类型不正确")
	ErrPayAdminStatus           = response.BadRequest("订单状态不正确")
)

// PayAdminUsecase 支付的管理端：商户、流水、订单与余额调整。
type PayAdminUsecase struct {
	repo    PayRepo
	users   UserRepo
	servers *GameServerUsecase
	pay     *PayUsecase
	log     *log.Helper
}

func NewPayAdminUsecase(repo PayRepo, users UserRepo, servers *GameServerUsecase, pay *PayUsecase, logger log.Logger) *PayAdminUsecase {
	return &PayAdminUsecase{
		repo:    repo,
		users:   users,
		servers: servers,
		pay:     pay,
		log:     log.NewHelper(log.With(logger, "module", "biz/pay-admin")),
	}
}

func newPayMerchantID() (string, error) {
	buf := make([]byte, 10)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "mch_" + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf)), nil
}

// validPayNotifyURL 通用商户的通知地址：完整的 http(s) 地址。
func validPayNotifyURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && entmerchant.NotifyURLValidator(s) == nil
}

// payServerOrigin 游戏服务器商户填的游戏服务端根地址：不带路径、查询与片段的 http(s) 地址（去掉尾斜杠）；
// 通知发到它加上这款游戏的支付通知路径。
func payServerOrigin(raw string) (string, bool) {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(s, "?#") || entmerchant.NotifyURLValidator(s) != nil {
		return "", false
	}
	return s, true
}

// PayMerchantDraft 待保存的商户与它的两对新密钥：接入时先写好对方的配置，成功后才保存，失败不留下商户。
type PayMerchantDraft struct {
	Merchant           *gen.PayMerchant
	No                 string
	MerchantPrivateKey string
	PlatformPublicKey  string
	exists             bool
}

// draftKeys 生成两对新密钥放进商户：商户密钥对（Momoko 只存公钥，验商户的请求）与这个商户专用的平台密钥对
// （Momoko 存加密后的私钥，签发给它的通知）。
func draftKeys(d *PayMerchantDraft) error {
	merchantPriv, merchantPub, err := paysign.GenerateKey()
	if err != nil {
		return ErrSystem(err)
	}
	platformPriv, platformPub, err := paysign.GenerateKey()
	if err != nil {
		return ErrSystem(err)
	}
	enc, err := EncryptGameSecret(platformPriv)
	if err != nil {
		return ErrSystem(err)
	}
	d.Merchant.PublicKey = merchantPub
	d.Merchant.PlatformPrivateKey = enc
	d.MerchantPrivateKey = merchantPriv
	d.PlatformPublicKey = platformPub
	return nil
}

// DraftGeneralMerchant 准备新的通用商户。
func (uc *PayAdminUsecase) DraftGeneralMerchant(name, notifyURL string) (*PayMerchantDraft, error) {
	name = strings.TrimSpace(name)
	if name == "" || entmerchant.NameValidator(name) != nil {
		return nil, ErrPayAdminMerchantName
	}
	if !validPayNotifyURL(notifyURL) {
		return nil, ErrPayAdminNotifyURL
	}
	id, err := newPayMerchantID()
	if err != nil {
		return nil, ErrSystem(err)
	}
	d := &PayMerchantDraft{
		Merchant: &gen.PayMerchant{
			ID:        id,
			Type:      entmerchant.TypeGeneral,
			Name:      name,
			NotifyURL: notifyURL,
			Enabled:   true,
		},
		No: id,
	}
	return d, draftKeys(d)
}

// DraftGameServerMerchant 准备游戏服务器商户：服务器要已有客户端应用，商户号就是它的应用 ID；
// 这台服务器已有商户时沿用它（换新密钥与通知地址）。
func (uc *PayAdminUsecase) DraftGameServerMerchant(ctx context.Context, s *gen.GameServer, notifyURL string) (*PayMerchantDraft, error) {
	if s.ClientAppID == nil {
		return nil, ErrPayAdminNoClientApp
	}
	if a, ok := GameAdapterByID(s.Game); !ok || a.PayNotifyPath == "" {
		return nil, ErrPayAdminGamePay
	}
	notifyURL, ok := payServerOrigin(notifyURL)
	if !ok {
		return nil, ErrPayAdminServerNotifyURL
	}
	d := &PayMerchantDraft{
		No: *s.ClientAppID,
	}
	m, err := uc.repo.Merchant(ctx, s.ID)
	switch {
	case err == nil:
		m.NotifyURL = notifyURL
		d.Merchant = m
		d.exists = true
	case gen.IsNotFound(err):
		d.Merchant = &gen.PayMerchant{
			ID:        s.ID,
			Type:      entmerchant.TypeGameServer,
			NotifyURL: notifyURL,
			Enabled:   true,
		}
	default:
		return nil, ErrSystem(err)
	}
	return d, draftKeys(d)
}

// SaveMerchant 保存准备好的商户：已有商户换上新密钥与通知地址，新商户建出来。
func (uc *PayAdminUsecase) SaveMerchant(ctx context.Context, d *PayMerchantDraft) error {
	if d.exists {
		if err := uc.repo.SetMerchantKeys(ctx, d.Merchant.ID, d.Merchant.PublicKey, d.Merchant.PlatformPrivateKey, d.Merchant.NotifyURL); err != nil {
			return ErrSystem(err)
		}
		uc.log.Infof("pay: keys of merchant %s replaced", d.No)
		return nil
	}
	if err := uc.repo.CreateMerchant(ctx, d.Merchant); err != nil {
		return ErrSystem(err)
	}
	uc.log.Infof("pay: %s merchant %s created", d.Merchant.Type, d.No)
	return nil
}

func merchantKey(d *PayMerchantDraft) *v1.PayMerchantKey {
	return &v1.PayMerchantKey{
		MerchantNo:         d.No,
		MerchantPrivateKey: d.MerchantPrivateKey,
		PlatformPublicKey:  d.PlatformPublicKey,
	}
}

func (uc *PayAdminUsecase) CreateMerchant(ctx context.Context, req *v1.CreatePayMerchantRequest) (*v1.PayMerchantKey, error) {
	notifyURL := strings.TrimSpace(req.NotifyUrl)
	var d *PayMerchantDraft
	var err error
	switch entmerchant.Type(req.Type) {
	case entmerchant.TypeGeneral:
		d, err = uc.DraftGeneralMerchant(req.Name, notifyURL)
	case entmerchant.TypeGameServer:
		var s *gen.GameServer
		if s, err = uc.servers.Get(ctx, req.GameServerId); err == nil {
			if _, err = uc.repo.Merchant(ctx, s.ID); err == nil {
				return nil, ErrPayAdminMerchantExists
			} else if !gen.IsNotFound(err) {
				return nil, ErrSystem(err)
			}
			d, err = uc.DraftGameServerMerchant(ctx, s, notifyURL)
		}
	default:
		return nil, ErrPayAdminMerchantType
	}
	if err != nil {
		return nil, err
	}
	if err := uc.SaveMerchant(ctx, d); err != nil {
		return nil, err
	}
	return merchantKey(d), nil
}

func (uc *PayAdminUsecase) SearchServers(ctx context.Context, req *v1.SearchGameServersRequest) (*v1.SearchGameServersResponse, error) {
	return uc.servers.Search(ctx, req.Q, req.Game, int(req.Limit), nil)
}

func (uc *PayAdminUsecase) ListMerchants(ctx context.Context, req *v1.ListPayMerchantsRequest) (*v1.ListPayMerchantsResponse, error) {
	page, size := pageOf(req.Page, req.PageSize, 20)
	typ := entmerchant.Type(req.Type)
	if typ != "" && entmerchant.TypeValidator(typ) != nil {
		return nil, ErrPayAdminMerchantType
	}
	list, total, err := uc.repo.Merchants(ctx, PayMerchantFilter{
		Q:      strings.TrimSpace(req.Q),
		Type:   typ,
		Offset: (page - 1) * size,
		Limit:  size,
	})
	if err != nil {
		return nil, ErrSystem(err)
	}
	ids := make([]string, 0, len(list))
	for _, m := range list {
		ids = append(ids, m.ID)
	}
	views, err := payMerchantViews(ctx, uc.repo, ids)
	if err != nil {
		return nil, err
	}
	out := &v1.ListPayMerchantsResponse{
		Items: make([]*v1.PayMerchant, 0, len(list)),
		Total: int32(total),
	}
	for _, m := range list {
		out.Items = append(out.Items, payMerchantProto(m, views[m.ID]))
	}
	return out, nil
}

func payMerchantProto(m *gen.PayMerchant, v payMerchantView) *v1.PayMerchant {
	return &v1.PayMerchant{
		Id:         m.ID,
		Type:       string(m.Type),
		MerchantNo: v.No,
		Name:       v.Name,
		NotifyUrl:  m.NotifyURL,
		Enabled:    m.Enabled,
		CreateTime: timestamppb.New(m.CreateTime),
		UpdateTime: timestamppb.New(m.UpdateTime),
	}
}

func (uc *PayAdminUsecase) GetMerchant(ctx context.Context, id string) (*v1.GetPayMerchantResponse, error) {
	m, err := uc.repo.Merchant(ctx, id)
	if gen.IsNotFound(err) {
		return &v1.GetPayMerchantResponse{}, nil
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	views, err := payMerchantViews(ctx, uc.repo, []string{m.ID})
	if err != nil {
		return nil, err
	}
	return &v1.GetPayMerchantResponse{
		Merchant: payMerchantProto(m, views[m.ID]),
	}, nil
}

func (uc *PayAdminUsecase) merchant(ctx context.Context, id string) (*gen.PayMerchant, error) {
	m, err := uc.repo.Merchant(ctx, id)
	if gen.IsNotFound(err) {
		return nil, ErrPayAdminMerchantNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return m, nil
}

func (uc *PayAdminUsecase) UpdateMerchant(ctx context.Context, req *v1.UpdatePayMerchantRequest) error {
	m, err := uc.merchant(ctx, req.Id)
	if err != nil {
		return err
	}
	name := m.Name
	if m.Type == entmerchant.TypeGeneral {
		name = strings.TrimSpace(req.Name)
		if name == "" || entmerchant.NameValidator(name) != nil {
			return ErrPayAdminMerchantName
		}
	}
	notifyURL := strings.TrimSpace(req.NotifyUrl)
	if m.Type == entmerchant.TypeGameServer {
		origin, ok := payServerOrigin(notifyURL)
		if !ok {
			return ErrPayAdminServerNotifyURL
		}
		notifyURL = origin
	} else if !validPayNotifyURL(notifyURL) {
		return ErrPayAdminNotifyURL
	}
	if err := uc.repo.UpdateMerchant(ctx, m.ID, name, notifyURL, req.Enabled); err != nil {
		return ErrSystem(err)
	}
	uc.log.Infof("pay: merchant %s updated: %s, enabled %t", m.ID, notifyURL, req.Enabled)
	return nil
}

func (uc *PayAdminUsecase) ResetMerchantKey(ctx context.Context, id string) (*v1.PayMerchantKey, error) {
	m, err := uc.merchant(ctx, id)
	if err != nil {
		return nil, err
	}
	views, err := payMerchantViews(ctx, uc.repo, []string{m.ID})
	if err != nil {
		return nil, err
	}
	d := &PayMerchantDraft{
		Merchant: m,
		No:       views[m.ID].No,
		exists:   true,
	}
	if err := draftKeys(d); err != nil {
		return nil, err
	}
	if err := uc.SaveMerchant(ctx, d); err != nil {
		return nil, err
	}
	return merchantKey(d), nil
}

func (uc *PayAdminUsecase) operatorName(ctx context.Context, adminID string) string {
	u, err := uc.users.FindByID(ctx, adminID)
	if err != nil {
		return adminID
	}
	return displayUserName(u)
}

func (uc *PayAdminUsecase) userBriefs(ctx context.Context, ids []string) (map[string]*v1.PassportUserBrief, error) {
	out := map[string]*v1.PassportUserBrief{}
	if len(ids) == 0 {
		return out, nil
	}
	found, err := uc.repo.Users(ctx, ids)
	if err != nil {
		return nil, ErrSystem(err)
	}
	for _, u := range found {
		out[u.ID] = passportUserBrief(u)
	}
	for _, id := range ids {
		if out[id] == nil {
			out[id] = &v1.PassportUserBrief{
				Id: id,
			}
		}
	}
	return out, nil
}

// payAdjustPickMax 一次勾选调整的用户数上限。
const payAdjustPickMax = 500

// AdjustWallets 管理员调整余额：勾选的用户，或符合筛选的全部用户（由数据层按条件分批处理，不在内存里列出全部用户）。
// 每个用户记一条流水与操作人；扣减不能扣到负数，任一用户不够扣时都不调整。
func (uc *PayAdminUsecase) AdjustWallets(ctx context.Context, adminID string, req *v1.AdjustPayWalletsRequest) (*v1.AdjustPayWalletsResponse, error) {
	if req.Amount == 0 || req.Amount == math.MinInt64 {
		return nil, ErrPayAdminAmount
	}
	note := strings.TrimSpace(req.Note)
	if enttx.NoteValidator(note) != nil {
		return nil, ErrPayAdminNote
	}
	sel := PayWalletSelection{
		All: req.All,
		Q:   strings.TrimSpace(req.Q),
	}
	if !req.All {
		seen := make(map[string]bool, len(req.UserIds))
		for _, id := range req.UserIds {
			id = strings.TrimSpace(id)
			if id == "" {
				return nil, ErrPayAdminSelection
			}
			if !seen[id] {
				seen[id] = true
				sel.UserIDs = append(sel.UserIDs, id)
			}
		}
		if len(sel.UserIDs) == 0 || len(sel.UserIDs) > payAdjustPickMax {
			return nil, ErrPayAdminSelection
		}
	}
	operator := uc.operatorName(ctx, adminID)
	n, err := uc.repo.AdjustBalances(ctx, sel, req.Amount, note, operator, time.Now())
	switch {
	case errors.Is(err, ErrPayRepoUser):
		return nil, ErrPayAdminUser
	case errors.Is(err, ErrPayRepoInsufficient):
		return nil, ErrPayAdminInsufficient
	case err != nil:
		return nil, ErrSystem(err)
	case n == 0:
		return nil, ErrPayAdminNoMatch
	}
	uc.log.Infof("pay: balance of %d users adjusted by %s: %d (%s)", n, operator, req.Amount, note)
	return &v1.AdjustPayWalletsResponse{
		Count: int32(n),
	}, nil
}

func (uc *PayAdminUsecase) ListWallets(ctx context.Context, req *v1.ListPayWalletsRequest) (*v1.ListPayWalletsResponse, error) {
	page, size := pageOf(req.Page, req.PageSize, 20)
	list, total, err := uc.repo.Wallets(ctx, PayWalletFilter{
		Q:      strings.TrimSpace(req.Q),
		Offset: (page - 1) * size,
		Limit:  size,
	})
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListPayWalletsResponse{
		Items: make([]*v1.PayWallet, 0, len(list)),
		Total: int32(total),
	}
	for _, u := range list {
		out.Items = append(out.Items, &v1.PayWallet{
			User:    passportUserBrief(u),
			Balance: u.Balance,
		})
	}
	return out, nil
}

func (uc *PayAdminUsecase) Wallet(ctx context.Context, userID string) (*v1.PayWallet, error) {
	users, err := uc.repo.Users(ctx, []string{userID})
	if err != nil {
		return nil, ErrSystem(err)
	}
	if len(users) == 0 {
		return nil, ErrPayAdminUser
	}
	return &v1.PayWallet{
		User:    passportUserBrief(users[0]),
		Balance: users[0].Balance,
	}, nil
}

func (uc *PayAdminUsecase) ListTransactions(ctx context.Context, req *v1.ListPayTransactionsRequest) (*v1.ListPayTransactionsResponse, error) {
	page, size := pageOf(req.Page, req.PageSize, 20)
	typ := enttx.Type(req.Type)
	if typ != "" && enttx.TypeValidator(typ) != nil {
		return nil, ErrPayAdminTxType
	}
	list, total, err := uc.repo.ListTransactions(ctx, PayTxFilter{
		UserID: strings.TrimSpace(req.UserId),
		Type:   typ,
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
	uids := make([]string, 0, len(list))
	for _, t := range list {
		uids = append(uids, t.UserID)
	}
	users, err := uc.userBriefs(ctx, uids)
	if err != nil {
		return nil, err
	}
	out := &v1.ListPayTransactionsResponse{
		Items: make([]*v1.PayTransaction, 0, len(list)),
		Total: int32(total),
	}
	for _, t := range list {
		out.Items = append(out.Items, &v1.PayTransaction{
			Id:            t.ID,
			User:          users[t.UserID],
			Type:          string(t.Type),
			Amount:        t.Amount,
			BalanceBefore: t.BalanceBefore,
			BalanceAfter:  t.BalanceAfter,
			OrderNo:       t.OrderNo,
			Subject:       subjects[t.OrderNo],
			Note:          t.Note,
			Operator:      t.Operator,
			CreateTime:    timestamppb.New(t.CreateTime),
		})
	}
	return out, nil
}

func (uc *PayAdminUsecase) ListOrders(ctx context.Context, req *v1.ListPayOrdersRequest) (*v1.ListPayOrdersResponse, error) {
	page, size := pageOf(req.Page, req.PageSize, 20)
	status := entorder.Status(req.Status)
	if status != "" && entorder.StatusValidator(status) != nil {
		return nil, ErrPayAdminStatus
	}
	list, total, err := uc.repo.ListOrders(ctx, PayOrderFilter{
		MerchantID: req.MerchantId,
		UserID:     req.UserId,
		Status:     status,
		Q:          strings.TrimSpace(req.Q),
		Offset:     (page - 1) * size,
		Limit:      size,
	})
	if err != nil {
		return nil, ErrSystem(err)
	}
	uids := make([]string, 0, len(list))
	for _, o := range list {
		uids = append(uids, o.UserID)
	}
	users, err := uc.userBriefs(ctx, uids)
	if err != nil {
		return nil, err
	}
	views, err := payOrderMerchantViews(ctx, uc.repo, list)
	if err != nil {
		return nil, err
	}
	out := &v1.ListPayOrdersResponse{
		Items: make([]*v1.PayOrder, 0, len(list)),
		Total: int32(total),
	}
	for _, o := range list {
		out.Items = append(out.Items, &v1.PayOrder{
			OrderNo:         o.ID,
			MerchantId:      views[o.MerchantID].No,
			MerchantName:    views[o.MerchantID].Name,
			MerchantOrderNo: o.MerchantOrderNo,
			User:            users[o.UserID],
			Subject:         o.Subject,
			Amount:          o.Amount,
			Status:          string(o.Status),
			CreateTime:      timestamppb.New(o.CreateTime),
			ExpireTime:      timestamppb.New(o.ExpireTime),
			PaidTime:        tsOrNil(o.PaidTime),
			ClosedTime:      tsOrNil(o.ClosedTime),
			RefundedTime:    tsOrNil(o.RefundedTime),
			RefundReason:    o.RefundReason,
			NotifyState:     string(o.NotifyState),
			NotifyAttempts:  int32(o.NotifyAttempts),
			NotifyError:     o.NotifyError,
			PaidBy:          o.PaidBy,
		})
	}
	return out, nil
}

func (uc *PayAdminUsecase) order(ctx context.Context, orderNo string) (*gen.PayOrder, error) {
	o, err := uc.repo.Order(ctx, orderNo)
	if gen.IsNotFound(err) {
		return nil, ErrPayAdminOrderNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return o, nil
}

// RefundOrder 退款：余额退回、记流水、订单转为已退款在同一事务里完成，然后马上通知商户。
func (uc *PayAdminUsecase) RefundOrder(ctx context.Context, adminID string, req *v1.RefundPayOrderRequest) error {
	o, err := uc.order(ctx, req.OrderNo)
	if err != nil {
		return err
	}
	reason := strings.TrimSpace(req.Reason)
	if entorder.RefundReasonValidator(reason) != nil {
		return ErrPayAdminNote
	}
	if o.Status != entorder.StatusPaid {
		return ErrPayAdminNotPaid
	}
	operator := uc.operatorName(ctx, adminID)
	err = uc.repo.RefundOrder(ctx, o.ID, reason, operator, time.Now())
	switch {
	case errors.Is(err, ErrPayRepoConflict):
		return ErrPayAdminNotPaid
	case errors.Is(err, ErrPayRepoUser):
		return ErrPayAdminRefundBalance
	case err != nil:
		return ErrSystem(err)
	}
	uc.log.Infof("pay: order %s refunded by %s: %s", o.ID, operator, reason)
	return uc.notifyNow(ctx, o.ID)
}

func (uc *PayAdminUsecase) CloseOrder(ctx context.Context, orderNo string) error {
	o, err := uc.order(ctx, orderNo)
	if err != nil {
		return err
	}
	if o.Status != entorder.StatusCreated {
		return ErrPayAdminNotOpen
	}
	_, err = uc.repo.CloseOrder(ctx, o.ID, time.Now())
	if errors.Is(err, ErrPayRepoConflict) {
		return ErrPayAdminNotOpen
	}
	if err != nil {
		return ErrSystem(err)
	}
	return nil
}

// MarkOrderPaid 管理员把一笔待支付的订单直接标记为已支付：不从付款人的余额扣款，记操作人，随后通知商户。
func (uc *PayAdminUsecase) MarkOrderPaid(ctx context.Context, adminID, orderNo string) error {
	o, err := uc.order(ctx, orderNo)
	if err != nil {
		return err
	}
	if o.Status != entorder.StatusCreated {
		return ErrPayAdminNotPayable
	}
	operator := uc.operatorName(ctx, adminID)
	err = uc.repo.MarkOrderPaid(ctx, o.ID, operator, time.Now())
	if errors.Is(err, ErrPayRepoConflict) {
		return ErrPayAdminNotPayable
	}
	if err != nil {
		return ErrSystem(err)
	}
	uc.log.Infof("pay: order %s marked paid by %s", o.ID, operator)
	return uc.notifyNow(ctx, o.ID)
}

// NotifyOrder 手动重新通知一笔已支付或已退款的订单。
func (uc *PayAdminUsecase) NotifyOrder(ctx context.Context, orderNo string) error {
	o, err := uc.order(ctx, orderNo)
	if err != nil {
		return err
	}
	if o.Status != entorder.StatusPaid && o.Status != entorder.StatusRefunded {
		return ErrPayAdminNoNotify
	}
	if err := uc.repo.RequestNotify(ctx, o.ID); err != nil {
		return ErrSystem(err)
	}
	return uc.notifyNow(ctx, o.ID)
}

// NotifyUndelivered 一键重新通知：通知还没送达的订单全部马上通知一次。
func (uc *PayAdminUsecase) NotifyUndelivered(ctx context.Context, req *v1.NotifyUndeliveredPayOrdersRequest) (*v1.NotifyUndeliveredPayOrdersResponse, error) {
	list, err := uc.repo.UndeliveredOrders(ctx, req.MerchantId)
	if err != nil {
		return nil, ErrSystem(err)
	}
	for _, o := range list {
		uc.pay.NotifyNow(o)
	}
	return &v1.NotifyUndeliveredPayOrdersResponse{
		Count: int32(len(list)),
	}, nil
}

func (uc *PayAdminUsecase) notifyNow(ctx context.Context, orderNo string) error {
	o, err := uc.order(ctx, orderNo)
	if err != nil {
		return err
	}
	uc.pay.NotifyNow(o)
	return nil
}
