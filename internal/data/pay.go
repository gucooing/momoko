package data

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	"momoko/internal/biz"
	"momoko/internal/data/ent/gen"
	entgameserver "momoko/internal/data/ent/gen/gameserver"
	entuser "momoko/internal/data/ent/gen/passportuser"
	entmerchant "momoko/internal/data/ent/gen/paymerchant"
	entorder "momoko/internal/data/ent/gen/payorder"
	"momoko/internal/data/ent/gen/predicate"
	enttx "momoko/internal/data/ent/gen/wallettransaction"
)

type payRepo struct {
	data *Data
}

func NewPayRepo(data *Data) biz.PayRepo {
	return &payRepo{data: data}
}

func (r *payRepo) CreateMerchant(ctx context.Context, m *gen.PayMerchant) error {
	return r.data.db.PayMerchant.Create().
		SetID(m.ID).
		SetType(m.Type).
		SetName(m.Name).
		SetPublicKey(m.PublicKey).
		SetPlatformPrivateKey(m.PlatformPrivateKey).
		SetNotifyURL(m.NotifyURL).
		SetEnabled(m.Enabled).
		Exec(ctx)
}

func (r *payRepo) Merchant(ctx context.Context, id string) (*gen.PayMerchant, error) {
	return r.data.db.PayMerchant.Get(ctx, id)
}

// Merchants 按名称或商户号筛选商户：通用商户比它自己的名称与商户号，游戏服务器商户比服务器名称与客户端应用 ID。
func (r *payRepo) Merchants(ctx context.Context, f biz.PayMerchantFilter) ([]*gen.PayMerchant, int, error) {
	q := r.data.db.PayMerchant.Query()
	if f.Type != "" {
		q.Where(entmerchant.TypeEQ(f.Type))
	}
	if f.Q != "" {
		servers, err := r.data.db.GameServer.Query().
			Where(entgameserver.Or(entgameserver.NameContainsFold(f.Q), entgameserver.ClientAppID(f.Q))).
			IDs(ctx)
		if err != nil {
			return nil, 0, err
		}
		q.Where(entmerchant.Or(
			entmerchant.And(entmerchant.TypeEQ(entmerchant.TypeGeneral), entmerchant.Or(entmerchant.NameContainsFold(f.Q), entmerchant.ID(f.Q))),
			entmerchant.And(entmerchant.TypeEQ(entmerchant.TypeGameServer), entmerchant.IDIn(servers...)),
		))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	list, err := q.Order(gen.Desc(entmerchant.FieldCreateTime), gen.Desc(entmerchant.FieldID)).Offset(f.Offset).Limit(f.Limit).All(ctx)
	return list, total, err
}

func (r *payRepo) MerchantsByIDs(ctx context.Context, ids []string) ([]*gen.PayMerchant, error) {
	return r.data.db.PayMerchant.Query().Where(entmerchant.IDIn(ids...)).All(ctx)
}

func (r *payRepo) UpdateMerchant(ctx context.Context, id, name, notifyURL string, enabled bool) error {
	return r.data.db.PayMerchant.UpdateOneID(id).SetName(name).SetNotifyURL(notifyURL).SetEnabled(enabled).Exec(ctx)
}

func (r *payRepo) SetMerchantKeys(ctx context.Context, id, publicKey, platformPrivateKey, notifyURL string) error {
	return r.data.db.PayMerchant.UpdateOneID(id).SetPublicKey(publicKey).SetPlatformPrivateKey(platformPrivateKey).SetNotifyURL(notifyURL).Exec(ctx)
}

func (r *payRepo) GameServers(ctx context.Context, ids []string) ([]*gen.GameServer, error) {
	return r.data.db.GameServer.Query().Where(entgameserver.IDIn(ids...)).All(ctx)
}

func (r *payRepo) GameServerByAppID(ctx context.Context, appID string) (*gen.GameServer, error) {
	return r.data.db.GameServer.Query().Where(entgameserver.ClientAppID(appID)).Only(ctx)
}

func (r *payRepo) CreateOrder(ctx context.Context, o *gen.PayOrder) (*gen.PayOrder, error) {
	out, err := r.data.db.PayOrder.Create().
		SetID(o.ID).
		SetMerchantID(o.MerchantID).
		SetMerchantOrderNo(o.MerchantOrderNo).
		SetUserID(o.UserID).
		SetSubject(o.Subject).
		SetAmount(o.Amount).
		SetAttach(o.Attach).
		SetExpireTime(o.ExpireTime).
		Save(ctx)
	if gen.IsConstraintError(err) {
		return nil, biz.ErrPayRepoConflict
	}
	return out, err
}

func (r *payRepo) Order(ctx context.Context, orderNo string) (*gen.PayOrder, error) {
	return r.data.db.PayOrder.Get(ctx, orderNo)
}

func (r *payRepo) OrderByMerchant(ctx context.Context, merchantID, merchantOrderNo string) (*gen.PayOrder, error) {
	return r.data.db.PayOrder.Query().Where(entorder.MerchantID(merchantID), entorder.MerchantOrderNo(merchantOrderNo)).Only(ctx)
}

func (r *payRepo) OrdersByNos(ctx context.Context, orderNos []string) ([]*gen.PayOrder, error) {
	return r.data.db.PayOrder.Query().Where(entorder.IDIn(orderNos...)).All(ctx)
}

func (r *payRepo) ListOrders(ctx context.Context, f biz.PayOrderFilter) ([]*gen.PayOrder, int, error) {
	var ps []predicate.PayOrder
	if f.MerchantID != "" {
		ps = append(ps, entorder.MerchantID(f.MerchantID))
	}
	if f.Status != "" {
		ps = append(ps, entorder.StatusEQ(f.Status))
	}
	if f.UserID != "" {
		ps = append(ps, entorder.UserID(f.UserID))
	}
	if f.Q != "" {
		ps = append(ps, entorder.Or(entorder.ID(f.Q), entorder.MerchantOrderNo(f.Q)))
	}
	q := r.data.db.PayOrder.Query().Where(ps...)
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	list, err := q.Order(gen.Desc(entorder.FieldCreateTime), gen.Desc(entorder.FieldID)).Offset(f.Offset).Limit(f.Limit).All(ctx)
	return list, total, err
}

func (r *payRepo) UserOrders(ctx context.Context, userID string, offset, limit int) ([]*gen.PayOrder, int, error) {
	q := r.data.db.PayOrder.Query().Where(entorder.UserID(userID))
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	list, err := q.Order(gen.Desc(entorder.FieldCreateTime), gen.Desc(entorder.FieldID)).Offset(offset).Limit(limit).All(ctx)
	return list, total, err
}

// balanceRoom 余额能变动 amount 的条件：扣减时余额要够，增加时不能超过 int64 上限。
func balanceRoom(amount int64) predicate.PassportUser {
	if amount > 0 {
		return entuser.BalanceLTE(math.MaxInt64 - amount)
	}
	return entuser.BalanceGTE(-amount)
}

// moveBalance 在事务里按条件改余额，返回改后的余额。
func moveBalance(ctx context.Context, tx *gen.Tx, userID string, amount int64) (int64, error) {
	n, err := tx.PassportUser.Update().
		Where(entuser.ID(userID), balanceRoom(amount)).
		AddBalance(amount).
		Save(ctx)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		exists, err := tx.PassportUser.Query().Where(entuser.ID(userID)).Exist(ctx)
		if err != nil {
			return 0, err
		}
		if !exists {
			return 0, biz.ErrPayRepoUser
		}
		return 0, biz.ErrPayRepoInsufficient
	}
	u, err := tx.PassportUser.Query().Where(entuser.ID(userID)).Select(entuser.FieldBalance).Only(ctx)
	if err != nil {
		return 0, err
	}
	return u.Balance, nil
}

func addTransaction(ctx context.Context, tx *gen.Tx, userID string, typ enttx.Type, amount, after int64, orderNo, note, operator string, now time.Time) error {
	return newTransaction(tx, userID, typ, amount, after, orderNo, note, operator, now).Exec(ctx)
}

func newTransaction(tx *gen.Tx, userID string, typ enttx.Type, amount, after int64, orderNo, note, operator string, now time.Time) *gen.WalletTransactionCreate {
	return tx.WalletTransaction.Create().
		SetID(uuid.NewString()).
		SetUserID(userID).
		SetType(typ).
		SetAmount(amount).
		SetBalanceBefore(after - amount).
		SetBalanceAfter(after).
		SetOrderNo(orderNo).
		SetNote(note).
		SetOperator(operator).
		SetCreateTime(now)
}

func (r *payRepo) PayOrder(ctx context.Context, orderNo, userID string, now time.Time) (*gen.PayOrder, error) {
	var out *gen.PayOrder
	err := WithTx(ctx, r.data.db, func(tx *gen.Tx) error {
		n, err := tx.PayOrder.Update().
			Where(entorder.ID(orderNo), entorder.UserID(userID), entorder.StatusEQ(entorder.StatusCreated), entorder.ExpireTimeGT(now)).
			SetStatus(entorder.StatusPaid).
			SetPaidTime(now).
			SetNotifyState(entorder.NotifyStatePending).
			SetNotifyError("").
			Save(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return biz.ErrPayRepoConflict
		}
		o, err := tx.PayOrder.Get(ctx, orderNo)
		if err != nil {
			return err
		}
		after, err := moveBalance(ctx, tx, userID, -o.Amount)
		if err != nil {
			return err
		}
		if err := addTransaction(ctx, tx, userID, enttx.TypePay, -o.Amount, after, o.ID, "", "", now); err != nil {
			return err
		}
		out = o
		return nil
	})
	return out, err
}

func (r *payRepo) CloseOrder(ctx context.Context, orderNo string, now time.Time) (*gen.PayOrder, error) {
	n, err := r.data.db.PayOrder.Update().
		Where(entorder.ID(orderNo), entorder.StatusEQ(entorder.StatusCreated)).
		SetStatus(entorder.StatusClosed).
		SetClosedTime(now).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, biz.ErrPayRepoConflict
	}
	return r.data.db.PayOrder.Get(ctx, orderNo)
}

func (r *payRepo) ExpireOrder(ctx context.Context, orderNo string, now time.Time) error {
	return r.data.db.PayOrder.Update().
		Where(entorder.ID(orderNo), entorder.StatusEQ(entorder.StatusCreated), entorder.ExpireTimeLTE(now)).
		SetStatus(entorder.StatusExpired).
		SetClosedTime(now).
		Exec(ctx)
}

func (r *payRepo) ExpireOverdue(ctx context.Context, now time.Time) (int, error) {
	return r.data.db.PayOrder.Update().
		Where(entorder.StatusEQ(entorder.StatusCreated), entorder.ExpireTimeLTE(now)).
		SetStatus(entorder.StatusExpired).
		SetClosedTime(now).
		Save(ctx)
}

func (r *payRepo) RefundOrder(ctx context.Context, orderNo, reason, operator string, now time.Time) error {
	return WithTx(ctx, r.data.db, func(tx *gen.Tx) error {
		n, err := tx.PayOrder.Update().
			Where(entorder.ID(orderNo), entorder.StatusEQ(entorder.StatusPaid)).
			SetStatus(entorder.StatusRefunded).
			SetRefundedTime(now).
			SetRefundReason(reason).
			SetNotifyState(entorder.NotifyStatePending).
			SetNotifyError("").
			ClearNotifyDoneTime().
			Save(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return biz.ErrPayRepoConflict
		}
		o, err := tx.PayOrder.Get(ctx, orderNo)
		if err != nil {
			return err
		}
		if o.PaidBy != "" {
			return nil
		}
		after, err := moveBalance(ctx, tx, o.UserID, o.Amount)
		if err != nil {
			return err
		}
		return addTransaction(ctx, tx, o.UserID, enttx.TypeRefund, o.Amount, after, o.ID, reason, operator, now)
	})
}

func (r *payRepo) MarkOrderPaid(ctx context.Context, orderNo, operator string, now time.Time) error {
	n, err := r.data.db.PayOrder.Update().
		Where(entorder.ID(orderNo), entorder.StatusEQ(entorder.StatusCreated)).
		SetStatus(entorder.StatusPaid).
		SetPaidTime(now).
		SetPaidBy(operator).
		SetNotifyState(entorder.NotifyStatePending).
		SetNotifyError("").
		Save(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return biz.ErrPayRepoConflict
	}
	return nil
}

func (r *payRepo) RequestNotify(ctx context.Context, orderNo string) error {
	return r.data.db.PayOrder.Update().
		Where(entorder.ID(orderNo), entorder.StatusIn(entorder.StatusPaid, entorder.StatusRefunded)).
		SetNotifyState(entorder.NotifyStatePending).
		Exec(ctx)
}

func (r *payRepo) UndeliveredOrders(ctx context.Context, merchantID string) ([]*gen.PayOrder, error) {
	q := r.data.db.PayOrder.Query().Where(entorder.NotifyStateEQ(entorder.NotifyStatePending))
	if merchantID != "" {
		q.Where(entorder.MerchantID(merchantID))
	}
	return q.Order(gen.Asc(entorder.FieldPaidTime)).All(ctx)
}

// SaveNotifyResult 记下一次通知的结果；只在订单仍是通知时的状态、且仍待送达时才记，送达即转为已确认。
func (r *payRepo) SaveNotifyResult(ctx context.Context, orderNo string, status entorder.Status, notifyError string, now time.Time) error {
	u := r.data.db.PayOrder.Update().
		Where(entorder.ID(orderNo), entorder.StatusEQ(status), entorder.NotifyStateEQ(entorder.NotifyStatePending)).
		AddNotifyAttempts(1).
		SetNotifyError(notifyError)
	if notifyError == "" {
		u.SetNotifyState(entorder.NotifyStateDone).SetNotifyDoneTime(now)
	}
	return u.Exec(ctx)
}

// adjustBatch 记流水时每批读取、写入的用户数。
const adjustBatch = 500

func (r *payRepo) AdjustBalances(ctx context.Context, sel biz.PayWalletSelection, amount int64, note, operator string, now time.Time) (int, error) {
	pick := []predicate.PassportUser{entuser.IDIn(sel.UserIDs...)}
	if sel.All {
		pick = walletMatch(sel.Q)
	}
	count := 0
	err := WithTx(ctx, r.data.db, func(tx *gen.Tx) error {
		matched, err := tx.PassportUser.Query().Where(pick...).Count(ctx)
		if err != nil {
			return err
		}
		if !sel.All && matched != len(sel.UserIDs) {
			return biz.ErrPayRepoUser
		}
		if matched == 0 {
			return nil
		}
		n, err := tx.PassportUser.Update().Where(append(pick, balanceRoom(amount))...).AddBalance(amount).Save(ctx)
		if err != nil {
			return err
		}
		if n != matched {
			return biz.ErrPayRepoInsufficient
		}
		last := ""
		for {
			q := tx.PassportUser.Query().Where(pick...)
			if last != "" {
				q.Where(entuser.IDGT(last))
			}
			users, err := q.Order(gen.Asc(entuser.FieldID)).Limit(adjustBatch).Select(entuser.FieldID, entuser.FieldBalance).All(ctx)
			if err != nil {
				return err
			}
			if len(users) == 0 {
				break
			}
			rows := make([]*gen.WalletTransactionCreate, 0, len(users))
			for _, u := range users {
				rows = append(rows, newTransaction(tx, u.ID, enttx.TypeAdjust, amount, u.Balance, "", note, operator, now))
			}
			if err := tx.WalletTransaction.CreateBulk(rows...).Exec(ctx); err != nil {
				return err
			}
			last = users[len(users)-1].ID
		}
		count = matched
		return nil
	})
	return count, err
}

func (r *payRepo) ListTransactions(ctx context.Context, f biz.PayTxFilter) ([]*gen.WalletTransaction, int, error) {
	var ps []predicate.WalletTransaction
	if f.UserID != "" {
		ps = append(ps, enttx.UserID(f.UserID))
	}
	if f.Type != "" {
		ps = append(ps, enttx.TypeEQ(f.Type))
	}
	q := r.data.db.WalletTransaction.Query().Where(ps...)
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	list, err := q.Order(gen.Desc(enttx.FieldCreateTime), gen.Desc(enttx.FieldID)).Offset(f.Offset).Limit(f.Limit).All(ctx)
	return list, total, err
}

// walletMatch 钱包列表的筛选：用户名、昵称或邮箱包含 q（q 为空不筛选）。
func walletMatch(q string) []predicate.PassportUser {
	if q == "" {
		return nil
	}
	return []predicate.PassportUser{entuser.Or(entuser.UsernameContainsFold(q), entuser.NameContainsFold(q), entuser.EmailContainsFold(q))}
}

func (r *payRepo) Wallets(ctx context.Context, f biz.PayWalletFilter) ([]*gen.PassportUser, int, error) {
	q := r.data.db.PassportUser.Query().Where(walletMatch(f.Q)...)
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	list, err := q.Order(gen.Desc(entuser.FieldBalance), gen.Asc(entuser.FieldUsername)).Offset(f.Offset).Limit(f.Limit).All(ctx)
	return list, total, err
}

func (r *payRepo) Users(ctx context.Context, ids []string) ([]*gen.PassportUser, error) {
	return r.data.db.PassportUser.Query().Where(entuser.IDIn(ids...)).All(ctx)
}
