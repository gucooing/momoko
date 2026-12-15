package data

import (
	"context"
	"sync"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"momoko/internal/biz"
	"momoko/internal/data/ent/gen"
	entclienthookaccess "momoko/internal/data/ent/gen/clienthookaccess"
	entclientlog "momoko/internal/data/ent/gen/clientlog"
	entredeem "momoko/internal/data/ent/gen/giftcoderedeem"
	entexec "momoko/internal/data/ent/gen/gmexecution"
	entselfservice "momoko/internal/data/ent/gen/gmselfservice"
	entgrant "momoko/internal/data/ent/gen/passportgrant"
	entinvite "momoko/internal/data/ent/gen/passportinvite"
	entlogin "momoko/internal/data/ent/gen/passportloginlog"
	entmsg "momoko/internal/data/ent/gen/passportmessage"
	entplay "momoko/internal/data/ent/gen/passportplay"
	entsession "momoko/internal/data/ent/gen/passportsession"
	entuser "momoko/internal/data/ent/gen/passportuser"
	"momoko/internal/data/ent/gen/predicate"
	"momoko/pkg/mgp"
	"momoko/pkg/utils"
)

type passportRepo struct {
	data *Data
	// lastTouch 会话最近一次写入活跃时间（节流）。
	lastTouch sync.Map
}

func NewPassportRepo(data *Data) biz.PassportRepo {
	return &passportRepo{data: data}
}

// ---------------- 用户 ----------------

func (r *passportRepo) CreateUser(ctx context.Context, u *gen.PassportUser) (*gen.PassportUser, error) {
	c := r.data.db.PassportUser.Create().
		SetID(u.ID).
		SetUsername(u.Username).
		SetEmail(u.Email).
		SetEmailVerified(u.EmailVerified).
		SetPassword(u.Password).
		SetName(u.Name).
		SetLanguage(u.Language).
		SetEmailCodeLogin(u.EmailCodeLogin).
		SetStatus(u.Status).
		SetInviteID(u.InviteID).
		SetRegisterIP(u.RegisterIP)
	if u.PasswordUpdatedAt != nil {
		c.SetPasswordUpdatedAt(*u.PasswordUpdatedAt)
	}
	return c.Save(ctx)
}

func (r *passportRepo) GetUser(ctx context.Context, id string) (*gen.PassportUser, error) {
	return r.data.db.PassportUser.Get(ctx, id)
}

func (r *passportRepo) UsersByID(ctx context.Context, ids []string) ([]*gen.PassportUser, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return r.data.db.PassportUser.Query().Where(entuser.IDIn(ids...)).All(ctx)
}

func (r *passportRepo) FindUserByUsername(ctx context.Context, username string) (*gen.PassportUser, error) {
	return r.data.db.PassportUser.Query().Where(entuser.UsernameEqualFold(username)).First(ctx)
}

func (r *passportRepo) FindUserByEmail(ctx context.Context, email string) (*gen.PassportUser, error) {
	if email == "" {
		return nil, &gen.NotFoundError{}
	}
	return r.data.db.PassportUser.Query().Where(entuser.EmailEqualFold(email)).Order(entuser.ByCreateTime()).First(ctx)
}

func (r *passportRepo) UpdateUser(ctx context.Context, id string, p biz.PassportUserPatch) (*gen.PassportUser, error) {
	up := r.data.db.PassportUser.UpdateOneID(id)
	setString := func(c biz.Change[string], set func(string) *gen.PassportUserUpdateOne) {
		if c.Set {
			set(c.Value)
		}
	}
	setBool := func(c biz.Change[bool], set func(bool) *gen.PassportUserUpdateOne) {
		if c.Set {
			set(c.Value)
		}
	}
	setTime := func(c biz.Change[*time.Time], set func(time.Time) *gen.PassportUserUpdateOne, clear func() *gen.PassportUserUpdateOne) {
		switch {
		case !c.Set:
		case c.Value != nil:
			set(*c.Value)
		default:
			clear()
		}
	}
	setString(p.Name, up.SetName)
	setString(p.Bio, up.SetBio)
	setString(p.Language, up.SetLanguage)
	setString(p.Timezone, up.SetTimezone)
	setString(p.Avatar, up.SetAvatar)
	setString(p.AvatarKey, up.SetAvatarKey)
	setString(p.AvatarAsset, up.SetAvatarAsset)
	setString(p.Email, up.SetEmail)
	setBool(p.EmailVerified, up.SetEmailVerified)
	setBool(p.EmailCodeLogin, up.SetEmailCodeLogin)
	setString(p.Password, up.SetPassword)
	setTime(p.PasswordUpdatedAt, up.SetPasswordUpdatedAt, up.ClearPasswordUpdatedAt)
	setString(p.TotpSecret, up.SetTotpSecret)
	setTime(p.TotpEnabledAt, up.SetTotpEnabledAt, up.ClearTotpEnabledAt)
	if p.RecoveryCodes.Set {
		if len(p.RecoveryCodes.Value) > 0 {
			up.SetRecoveryCodes(p.RecoveryCodes.Value)
		} else {
			up.ClearRecoveryCodes()
		}
	}
	if p.Status.Set {
		up.SetStatus(p.Status.Value)
	}
	setTime(p.DisabledAt, up.SetDisabledAt, up.ClearDisabledAt)
	setString(p.DisabledByName, up.SetDisabledByName)
	setTime(p.DeletionScheduledAt, up.SetDeletionScheduledAt, up.ClearDeletionScheduledAt)
	setTime(p.ReviewsSyncedAt, up.SetReviewsSyncedAt, up.ClearReviewsSyncedAt)
	setTime(p.LastLoginAt, up.SetLastLoginAt, up.ClearLastLoginAt)
	setString(p.LastLoginIP, up.SetLastLoginIP)
	if p.LastLoginDevice.Set {
		up.SetLastLoginDevice(utils.TruncateRunes(p.LastLoginDevice.Value, utils.ColumnMax))
	}
	return up.Save(ctx)
}

// baseUserPredicates 搜索（不含状态）。
func baseUserPredicates(f biz.PassportUserFilter) []predicate.PassportUser {
	var ps []predicate.PassportUser
	if f.Q != "" {
		q := f.Q
		ps = append(ps, entuser.Or(
			entuser.UsernameContainsFold(q),
			entuser.NameContainsFold(q),
			entuser.EmailContainsFold(q),
			entuser.IDEQ(q),
		))
	}
	return ps
}

func statusPredicate(status string) predicate.PassportUser {
	switch status {
	case "active":
		return entuser.And(entuser.StatusEQ(entuser.StatusActive), entuser.DeletionScheduledAtIsNil())
	case "disabled":
		return entuser.StatusEQ(entuser.StatusDisabled)
	case "deleting":
		return entuser.DeletionScheduledAtNotNil()
	default:
		return nil
	}
}

func (r *passportRepo) ListUsers(ctx context.Context, f biz.PassportUserFilter) ([]*gen.PassportUser, int, error) {
	ps := baseUserPredicates(f)
	if p := statusPredicate(f.Status); p != nil {
		ps = append(ps, p)
	}
	q := r.data.db.PassportUser.Query().Where(ps...)
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	list, err := q.Order(entuser.ByCreateTime(sql.OrderDesc())).Offset(f.Offset).Limit(f.Limit).All(ctx)
	return list, total, err
}

func (r *passportRepo) UserCounts(ctx context.Context, f biz.PassportUserFilter) (map[string]int32, error) {
	base := baseUserPredicates(f)
	out := map[string]int32{}
	for _, status := range []string{"all", "active", "disabled", "deleting"} {
		ps := append([]predicate.PassportUser{}, base...)
		if p := statusPredicate(status); p != nil {
			ps = append(ps, p)
		}
		n, err := r.data.db.PassportUser.Query().Where(ps...).Count(ctx)
		if err != nil {
			return nil, err
		}
		out[status] = int32(n)
	}
	return out, nil
}

func (r *passportRepo) DeleteUserCascade(ctx context.Context, id string) error {
	return WithTx(ctx, r.data.db, func(tx *gen.Tx) error {
		if _, err := tx.PassportGrant.Delete().Where(entgrant.UserID(id)).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.PassportPlay.Delete().Where(entplay.UserID(id)).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.PassportSession.Delete().Where(entsession.UserID(id)).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.PassportMessage.Delete().Where(entmsg.UserID(id)).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.PassportLoginLog.Delete().Where(entlogin.UserID(id)).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.ClientLog.Delete().Where(entclientlog.UserID(id)).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.ClientHookAccess.Delete().Where(entclienthookaccess.UserID(id)).Exec(ctx); err != nil {
			return err
		}
		return tx.PassportUser.DeleteOneID(id).Exec(ctx)
	})
}

func (r *passportRepo) DueDeletions(ctx context.Context, now time.Time) ([]*gen.PassportUser, error) {
	return r.data.db.PassportUser.Query().Where(entuser.DeletionScheduledAtLTE(now)).Limit(200).All(ctx)
}

// ---------------- 会话 ----------------

func (r *passportRepo) CreateSession(ctx context.Context, s *gen.PassportSession) (*gen.PassportSession, error) {
	var out *gen.PassportSession
	err := WithTx(ctx, r.data.db, func(tx *gen.Tx) error {
		if _, err := tx.PassportSession.Delete().Where(entsession.UserID(s.UserID), entsession.DeviceID(s.DeviceID)).Exec(ctx); err != nil {
			return err
		}
		c := tx.PassportSession.Create().
			SetID(s.ID).
			SetUserID(s.UserID).
			SetDeviceID(utils.TruncateRunes(s.DeviceID, utils.ColumnMax)).
			SetDevice(utils.TruncateRunes(s.Device, utils.ColumnMax)).
			SetUserAgent(utils.TruncateRunes(s.UserAgent, utils.ColumnMax)).
			SetLoginMethod(s.LoginMethod).
			SetIP(s.IP).
			SetLastIP(s.LastIP).
			SetAccessNoise(s.AccessNoise).
			SetRefreshNoise(s.RefreshNoise).
			SetPersistent(s.Persistent).
			SetExpiresAt(s.ExpiresAt)
		if s.LastActiveAt != nil {
			c.SetLastActiveAt(*s.LastActiveAt)
		}
		var err error
		out, err = c.Save(ctx)
		return err
	})
	return out, err
}

func (r *passportRepo) GetSession(ctx context.Context, id string) (*gen.PassportSession, error) {
	return r.data.db.PassportSession.Get(ctx, id)
}

func (r *passportRepo) RotateSession(ctx context.Context, id, accessNoise, refreshNoise string, expiresAt time.Time) (*gen.PassportSession, error) {
	return r.data.db.PassportSession.UpdateOneID(id).
		SetAccessNoise(accessNoise).
		SetRefreshNoise(refreshNoise).
		SetExpiresAt(expiresAt).
		Save(ctx)
}

func (r *passportRepo) ListSessions(ctx context.Context, userID string) ([]*gen.PassportSession, error) {
	return r.data.db.PassportSession.Query().Where(entsession.UserID(userID)).Order(entsession.ByCreateTime(sql.OrderDesc())).All(ctx)
}

func (r *passportRepo) CountSessions(ctx context.Context, userID string) (int, error) {
	return r.data.db.PassportSession.Query().Where(entsession.UserID(userID), entsession.ExpiresAtGT(time.Now())).Count(ctx)
}

func (r *passportRepo) SessionCounts(ctx context.Context, userIDs []string) (map[string]int, error) {
	out := map[string]int{}
	if len(userIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		UserID string `json:"user_id"`
		Count  int    `json:"count"`
	}
	err := r.data.db.PassportSession.Query().
		Where(entsession.UserIDIn(userIDs...), entsession.ExpiresAtGT(time.Now())).
		GroupBy(entsession.FieldUserID).
		Aggregate(gen.Count()).
		Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.UserID] = row.Count
	}
	return out, nil
}

func (r *passportRepo) DeleteSession(ctx context.Context, userID, sessionID string) error {
	n, err := r.data.db.PassportSession.Delete().Where(entsession.ID(sessionID), entsession.UserID(userID)).Exec(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return &gen.NotFoundError{}
	}
	return nil
}

func (r *passportRepo) DeleteSessions(ctx context.Context, userID, except string) error {
	q := r.data.db.PassportSession.Delete().Where(entsession.UserID(userID))
	if except != "" {
		q.Where(entsession.IDNEQ(except))
	}
	_, err := q.Exec(ctx)
	return err
}

const passportTouchInterval = time.Minute

func (r *passportRepo) TouchSession(ctx context.Context, sessionID, ip string) {
	type touch struct {
		at time.Time
		ip string
	}
	now := time.Now()
	if v, ok := r.lastTouch.Load(sessionID); ok {
		t := v.(touch)
		if t.ip == ip && now.Sub(t.at) < passportTouchInterval {
			return
		}
	}
	r.lastTouch.Store(sessionID, touch{at: now, ip: ip})
	go func() {
		writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = r.data.db.PassportSession.Update().
			Where(entsession.ID(sessionID)).
			SetLastActiveAt(now).
			SetLastIP(ip).
			Exec(writeCtx)
	}()
}

// ---------------- 登录记录 ----------------

func (r *passportRepo) AddLoginLog(ctx context.Context, l *gen.PassportLoginLog) error {
	return r.data.db.PassportLoginLog.Create().
		SetID(l.ID).
		SetUserID(l.UserID).
		SetMethod(l.Method).
		SetSuccess(l.Success).
		SetErrorCode(l.ErrorCode).
		SetIP(l.IP).
		SetDeviceID(utils.TruncateRunes(l.DeviceID, utils.ColumnMax)).
		SetDevice(utils.TruncateRunes(l.Device, utils.ColumnMax)).
		SetUserAgent(utils.TruncateRunes(l.UserAgent, utils.ColumnMax)).
		Exec(ctx)
}

func (r *passportRepo) ListLoginLogs(ctx context.Context, userID string, limit int) ([]*gen.PassportLoginLog, error) {
	return r.data.db.PassportLoginLog.Query().
		Where(entlogin.UserID(userID), entlogin.Success(true)).
		Order(entlogin.ByCreateTime(sql.OrderDesc())).
		Limit(limit).
		All(ctx)
}

func (r *passportRepo) LoginLogPage(ctx context.Context, userID string, offset, limit int) ([]*gen.PassportLoginLog, int, error) {
	q := r.data.db.PassportLoginLog.Query().Where(entlogin.UserID(userID))
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	list, err := q.Order(entlogin.ByCreateTime(sql.OrderDesc())).Offset(offset).Limit(limit).All(ctx)
	return list, total, err
}

func (r *passportRepo) LoginHistory(ctx context.Context, userID, deviceID string) (bool, bool, error) {
	anyLogin, err := r.data.db.PassportLoginLog.Query().Where(entlogin.UserID(userID), entlogin.Success(true)).Exist(ctx)
	if err != nil || !anyLogin {
		return anyLogin, false, err
	}
	same, err := r.data.db.PassportLoginLog.Query().Where(entlogin.UserID(userID), entlogin.Success(true), entlogin.DeviceID(deviceID)).Exist(ctx)
	return true, same, err
}

// ---------------- 消息 ----------------

func (r *passportRepo) AddMessages(ctx context.Context, msgs []*gen.PassportMessage) error {
	if len(msgs) == 0 {
		return nil
	}
	builders := make([]*gen.PassportMessageCreate, 0, len(msgs))
	for _, m := range msgs {
		builders = append(builders, r.data.db.PassportMessage.Create().
			SetID(m.ID).
			SetUserID(m.UserID).
			SetKind(m.Kind).
			SetServerID(m.ServerID).
			SetParams(m.Params))
	}
	return r.data.db.PassportMessage.CreateBulk(builders...).Exec(ctx)
}

func (r *passportRepo) ListMessages(ctx context.Context, userID string, unreadOnly bool, offset, limit int) ([]*gen.PassportMessage, int, error) {
	q := r.data.db.PassportMessage.Query().Where(entmsg.UserID(userID))
	if unreadOnly {
		q.Where(entmsg.ReadAtIsNil())
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	list, err := q.Order(entmsg.ByCreateTime(sql.OrderDesc())).Offset(offset).Limit(limit).All(ctx)
	return list, total, err
}

func (r *passportRepo) CountUnread(ctx context.Context, userID string) (int, error) {
	return r.data.db.PassportMessage.Query().Where(entmsg.UserID(userID), entmsg.ReadAtIsNil()).Count(ctx)
}

func (r *passportRepo) ReadMessages(ctx context.Context, userID string, ids []string, all bool) error {
	q := r.data.db.PassportMessage.Update().Where(entmsg.UserID(userID), entmsg.ReadAtIsNil())
	if !all {
		q.Where(entmsg.IDIn(ids...))
	}
	return q.SetReadAt(time.Now()).Exec(ctx)
}

// ---------------- 邀请 ----------------

func inviteCreate(c *gen.PassportInviteCreate, i *gen.PassportInvite) *gen.PassportInviteCreate {
	c.SetID(i.ID).
		SetCode(i.Code).
		SetServerID(i.ServerID).
		SetKind(i.Kind).
		SetEmail(i.Email).
		SetUserID(i.UserID).
		SetMaxUses(i.MaxUses).
		SetNote(i.Note).
		SetCreatedBy(i.CreatedBy).
		SetCreatedByName(i.CreatedByName)
	if i.ExpiresAt != nil {
		c.SetExpiresAt(*i.ExpiresAt)
	}
	return c
}

func (r *passportRepo) CreateInvites(ctx context.Context, list []*gen.PassportInvite) ([]*gen.PassportInvite, error) {
	if len(list) == 0 {
		return nil, nil
	}
	builders := make([]*gen.PassportInviteCreate, 0, len(list))
	for _, i := range list {
		builders = append(builders, inviteCreate(r.data.db.PassportInvite.Create(), i))
	}
	return r.data.db.PassportInvite.CreateBulk(builders...).Save(ctx)
}

func (r *passportRepo) GetInvite(ctx context.Context, id string) (*gen.PassportInvite, error) {
	return r.data.db.PassportInvite.Get(ctx, id)
}

func (r *passportRepo) GetInviteByCode(ctx context.Context, code string) (*gen.PassportInvite, error) {
	if code == "" {
		return nil, &gen.NotFoundError{}
	}
	return r.data.db.PassportInvite.Query().Where(entinvite.CodeEqualFold(code)).First(ctx)
}

// inviteUsable 邀请可用：没作废、没过期、没用完（次数上限 0 不限）。
func inviteUsable(now time.Time) predicate.PassportInvite {
	return entinvite.And(
		entinvite.Revoked(false),
		entinvite.Or(entinvite.ExpiresAtIsNil(), entinvite.ExpiresAtGT(now)),
		entinvite.Or(
			entinvite.MaxUses(0),
			func(s *sql.Selector) { s.Where(sql.ColumnsLT(s.C(entinvite.FieldUsed), s.C(entinvite.FieldMaxUses))) },
		),
	)
}

// inviteStatePredicate 邀请状态的筛选（与 biz 的 inviteState 一致）。
func inviteStatePredicate(state string, now time.Time) predicate.PassportInvite {
	notExpired := entinvite.Or(entinvite.ExpiresAtIsNil(), entinvite.ExpiresAtGT(now))
	switch state {
	case "active":
		return inviteUsable(now)
	case "revoked":
		return entinvite.Revoked(true)
	case "expired":
		return entinvite.And(entinvite.Revoked(false), entinvite.ExpiresAtLTE(now))
	case "used_up":
		return entinvite.And(
			entinvite.Revoked(false),
			notExpired,
			entinvite.MaxUsesGT(0),
			func(s *sql.Selector) { s.Where(sql.ColumnsGTE(s.C(entinvite.FieldUsed), s.C(entinvite.FieldMaxUses))) },
		)
	default:
		return nil
	}
}

func (r *passportRepo) ListInvites(ctx context.Context, f biz.PassportInviteFilter) ([]*gen.PassportInvite, int, error) {
	q := r.data.db.PassportInvite.Query()
	if f.ServerID != "" {
		q.Where(entinvite.ServerID(f.ServerID))
	}
	switch f.Kind {
	case string(entinvite.KindOpen), string(entinvite.KindPersonal):
		q.Where(entinvite.KindEQ(entinvite.Kind(f.Kind)))
	}
	if p := inviteStatePredicate(f.State, f.Now); p != nil {
		q.Where(p)
	}
	if f.Q != "" {
		q.Where(entinvite.Or(entinvite.CodeContainsFold(f.Q), entinvite.EmailContainsFold(f.Q), entinvite.NoteContainsFold(f.Q)))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	list, err := q.Order(entinvite.ByCreateTime(sql.OrderDesc())).Offset(f.Offset).Limit(f.Limit).All(ctx)
	return list, total, err
}

func (r *passportRepo) RevokeInvite(ctx context.Context, id string) (*gen.PassportInvite, error) {
	return r.data.db.PassportInvite.UpdateOneID(id).SetRevoked(true).Save(ctx)
}

func (r *passportRepo) MarkInviteEmailed(ctx context.Context, id string, at time.Time) error {
	return r.data.db.PassportInvite.UpdateOneID(id).SetEmailedAt(at).Exec(ctx)
}

// consumeInvite 在 client（或事务）上原子地占用一次邀请。
func consumeInvite(ctx context.Context, c *gen.PassportInviteClient, id string, now time.Time) (bool, error) {
	n, err := c.Update().Where(entinvite.ID(id), inviteUsable(now)).AddUsed(1).Save(ctx)
	return n > 0, err
}

func (r *passportRepo) ConsumeInvite(ctx context.Context, id string, now time.Time) (bool, error) {
	return consumeInvite(ctx, r.data.db.PassportInvite, id, now)
}

func (r *passportRepo) AcceptInvite(ctx context.Context, inv *gen.PassportInvite, g *gen.PassportGrant, now time.Time) (bool, error) {
	ok := false
	err := WithTx(ctx, r.data.db, func(tx *gen.Tx) error {
		used, err := consumeInvite(ctx, tx.PassportInvite, inv.ID, now)
		if err != nil || !used {
			return err
		}
		if err := grantCreate(tx.PassportGrant.Create(), g).Exec(ctx); err != nil {
			return err
		}
		ok = true
		return nil
	})
	return ok, err
}

// ---------------- 使用权限 ----------------

func grantCreate(c *gen.PassportGrantCreate, g *gen.PassportGrant) *gen.PassportGrantCreate {
	return c.SetID(g.ID).SetUserID(g.UserID).SetServerID(g.ServerID).SetInviteID(g.InviteID)
}

func (r *passportRepo) GrantOf(ctx context.Context, userID, serverID string) (*gen.PassportGrant, error) {
	return r.data.db.PassportGrant.Query().Where(entgrant.UserID(userID), entgrant.ServerID(serverID)).Only(ctx)
}

func (r *passportRepo) GrantsOfUser(ctx context.Context, userID string) ([]*gen.PassportGrant, error) {
	return r.data.db.PassportGrant.Query().Where(entgrant.UserID(userID)).Order(entgrant.ByCreateTime(sql.OrderDesc())).All(ctx)
}

func (r *passportRepo) GrantsOfInvite(ctx context.Context, inviteID string) ([]*gen.PassportGrant, error) {
	return r.data.db.PassportGrant.Query().Where(entgrant.InviteID(inviteID)).Order(entgrant.ByCreateTime(sql.OrderDesc())).Limit(500).All(ctx)
}

func (r *passportRepo) AddGrant(ctx context.Context, g *gen.PassportGrant) error {
	return grantCreate(r.data.db.PassportGrant.Create(), g).Exec(ctx)
}

func (r *passportRepo) GrantsOn(ctx context.Context, serverID string, userIDs []string) ([]*gen.PassportGrant, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	return r.data.db.PassportGrant.Query().Where(entgrant.ServerID(serverID), entgrant.UserIDIn(userIDs...)).All(ctx)
}

func (r *passportRepo) SearchUserIDs(ctx context.Context, q string, limit int) ([]string, error) {
	return r.data.db.PassportUser.Query().Where(baseUserPredicates(biz.PassportUserFilter{Q: q})...).Limit(limit).IDs(ctx)
}

func (r *passportRepo) RemoveGrant(ctx context.Context, userID, serverID string) (bool, error) {
	n, err := r.data.db.PassportGrant.Delete().Where(entgrant.UserID(userID), entgrant.ServerID(serverID)).Exec(ctx)
	return n > 0, err
}

func (r *passportRepo) GrantedUsers(ctx context.Context, serverID string) (map[string]struct{}, error) {
	ids, err := r.data.db.PassportGrant.Query().
		Where(entgrant.ServerID(serverID)).
		Select(entgrant.FieldUserID).
		Strings(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		out[id] = struct{}{}
	}
	return out, nil
}

// ---------------- 游玩记录 ----------------

func (r *passportRepo) PlayOf(ctx context.Context, userID, serverID string) (*gen.PassportPlay, error) {
	return r.data.db.PassportPlay.Query().Where(entplay.UserID(userID), entplay.ServerID(serverID)).Only(ctx)
}

func (r *passportRepo) PlaysOfUser(ctx context.Context, userID string) ([]*gen.PassportPlay, error) {
	return r.data.db.PassportPlay.Query().Where(entplay.UserID(userID)).Order(entplay.BySeenAt(sql.OrderDesc())).All(ctx)
}

func (r *passportRepo) PlaysOnServer(ctx context.Context, serverID string) ([]*gen.PassportPlay, error) {
	return r.data.db.PassportPlay.Query().Where(entplay.ServerID(serverID)).All(ctx)
}

// upsertPlay 改用户在服务器上的游玩记录：有时按 update 修改，没有时按 create 新建（并发新建撞上唯一索引时改为修改）。
func (r *passportRepo) upsertPlay(ctx context.Context, userID, serverID, game string, update func(*gen.PassportPlayUpdateOne, *gen.PassportPlay), create func(*gen.PassportPlayCreate)) error {
	for attempt := 0; attempt < 2; attempt++ {
		old, err := r.PlayOf(ctx, userID, serverID)
		if err == nil {
			u := r.data.db.PassportPlay.UpdateOneID(old.ID)
			update(u, old)
			return u.Exec(ctx)
		}
		if !gen.IsNotFound(err) {
			return err
		}
		c := r.data.db.PassportPlay.Create().
			SetID(uuid.NewString()).
			SetUserID(userID).
			SetServerID(serverID).
			SetGame(game)
		create(c)
		if err = c.Exec(ctx); err == nil || !gen.IsConstraintError(err) {
			return err
		}
	}
	return nil
}

func (r *passportRepo) RecordLaunch(ctx context.Context, userID, serverID, game string, at time.Time) error {
	return r.upsertPlay(ctx, userID, serverID, game, func(u *gen.PassportPlayUpdateOne, old *gen.PassportPlay) {
		if old.FirstLaunchAt == nil {
			u.SetFirstLaunchAt(at)
		}
		u.SetLastLaunchAt(at).SetSeenAt(at)
	}, func(c *gen.PassportPlayCreate) {
		c.SetFirstLaunchAt(at).SetLastLaunchAt(at).SetSeenAt(at)
	})
}

func (r *passportRepo) SaveAccountSnapshot(ctx context.Context, userID, serverID, game string, p *mgp.Player, at time.Time) error {
	return r.upsertPlay(ctx, userID, serverID, game, func(u *gen.PassportPlayUpdateOne, _ *gen.PassportPlay) {
		u.SetPlayerID(p.PID).
			SetDisplayID(p.DisplayID).
			SetAccount(utils.TruncateRunes(p.Account, utils.ColumnMax)).
			SetNickname(utils.TruncateRunes(p.Name, utils.ColumnMax)).
			SetLevel(p.Level).
			SetAvatarAsset(p.Avatar).
			SetSnapshotAt(at)
	}, func(c *gen.PassportPlayCreate) {
		c.SetPlayerID(p.PID).
			SetDisplayID(p.DisplayID).
			SetAccount(utils.TruncateRunes(p.Account, utils.ColumnMax)).
			SetNickname(utils.TruncateRunes(p.Name, utils.ColumnMax)).
			SetLevel(p.Level).
			SetAvatarAsset(p.Avatar).
			SetSnapshotAt(at).
			SetSeenAt(at)
	})
}

func (r *passportRepo) TouchPlay(ctx context.Context, userID, serverID string, at time.Time) error {
	return r.data.db.PassportPlay.Update().Where(entplay.UserID(userID), entplay.ServerID(serverID)).SetSeenAt(at).Exec(ctx)
}

// playBanned 记录处于封禁中（截止时间没过）。
func playBanned(now time.Time) predicate.PassportPlay {
	return entplay.And(entplay.StatusEQ(entplay.StatusBanned), entplay.Or(entplay.BanUntilIsNil(), entplay.BanUntilGT(now)))
}

// playGranted 记录的用户加入了这台服务器（passport_grants）。
func playGranted(serverID string) predicate.PassportPlay {
	return func(s *sql.Selector) {
		t := sql.Table(entgrant.Table)
		s.Where(sql.In(s.C(entplay.FieldUserID), sql.Select(t.C(entgrant.FieldUserID)).From(t).Where(sql.EQ(t.C(entgrant.FieldServerID), serverID))))
	}
}

// serverPlayPredicates 服务器上按状态筛选的记录（状态与 biz.passportAccessOf 相同：封禁中为 banned，仅邀请且没加入为 no_access，否则 ok）。
func serverPlayPredicates(f biz.PassportServerUserFilter, state string) []predicate.PassportPlay {
	ps := []predicate.PassportPlay{entplay.ServerID(f.ServerID)}
	if f.UserIDs != nil {
		ps = append(ps, entplay.UserIDIn(f.UserIDs...))
	}
	switch state {
	case "banned":
		ps = append(ps, playBanned(f.Now))
	case "ok":
		ps = append(ps, entplay.Not(playBanned(f.Now)))
		if f.InviteOnly {
			ps = append(ps, playGranted(f.ServerID))
		}
	case "no_access":
		if !f.InviteOnly {
			ps = append(ps, func(s *sql.Selector) { s.Where(sql.False()) })
			break
		}
		ps = append(ps, entplay.Not(playBanned(f.Now)), entplay.Not(playGranted(f.ServerID)))
	}
	return ps
}

func (r *passportRepo) ServerPlays(ctx context.Context, f biz.PassportServerUserFilter) ([]*gen.PassportPlay, int, error) {
	q := r.data.db.PassportPlay.Query().Where(serverPlayPredicates(f, f.State)...)
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	list, err := q.Order(entplay.BySeenAt(sql.OrderDesc()), entplay.ByID()).Offset(f.Offset).Limit(f.Limit).All(ctx)
	return list, total, err
}

func (r *passportRepo) ServerPlayCounts(ctx context.Context, f biz.PassportServerUserFilter) (map[string]int32, error) {
	out := make(map[string]int32, 4)
	for _, state := range []string{"", "ok", "banned", "no_access"} {
		n, err := r.data.db.PassportPlay.Query().Where(serverPlayPredicates(f, state)...).Count(ctx)
		if err != nil {
			return nil, err
		}
		key := state
		if key == "" {
			key = "all"
		}
		out[key] = int32(n)
	}
	return out, nil
}

func (r *passportRepo) BanPlay(ctx context.Context, userID, serverID, game string, until *time.Time, reason, operator string, at time.Time) error {
	return r.upsertPlay(ctx, userID, serverID, game, func(u *gen.PassportPlayUpdateOne, _ *gen.PassportPlay) {
		u.SetStatus(entplay.StatusBanned).SetNillableBanUntil(until).SetBanReason(reason).SetBannedBy(operator).SetBannedAt(at)
		if until == nil {
			u.ClearBanUntil()
		}
	}, func(c *gen.PassportPlayCreate) {
		c.SetStatus(entplay.StatusBanned).SetNillableBanUntil(until).SetBanReason(reason).SetBannedBy(operator).SetBannedAt(at).SetSeenAt(at)
	})
}

func (r *passportRepo) UnbanPlay(ctx context.Context, userID, serverID string) (bool, error) {
	n, err := r.data.db.PassportPlay.Update().
		Where(entplay.UserID(userID), entplay.ServerID(serverID), entplay.StatusEQ(entplay.StatusBanned)).
		SetStatus(entplay.StatusNormal).
		ClearBanUntil().
		SetBanReason("").
		SetBannedBy("").
		ClearBannedAt().
		Save(ctx)
	return n > 0, err
}

func (r *passportRepo) SelfServiceCounts(ctx context.Context) (map[string]int, error) {
	var rows []struct {
		ServerID string `json:"server_id"`
		Count    int    `json:"count"`
	}
	if err := r.data.db.GmSelfService.Query().
		Where(entselfservice.Enabled(true)).
		GroupBy(entselfservice.FieldServerID).
		Aggregate(gen.Count()).
		Scan(ctx, &rows); err != nil {
		return nil, err
	}
	out := make(map[string]int, len(rows))
	for _, row := range rows {
		out[row.ServerID] = row.Count
	}
	return out, nil
}

// ---------------- 玩家自己的 GM 记录与兑换 ----------------

func (r *passportRepo) ListPlayerExecutions(ctx context.Context, f biz.PassportExecFilter) ([]*gen.GmExecution, int, error) {
	q := r.data.db.GmExecution.Query().Where(
		entexec.ActorKindEQ(entexec.ActorKindPlayer),
		entexec.ActorID(f.UserID),
		entexec.DryRun(false),
	)
	if f.ServerID != "" {
		q.Where(entexec.ServerID(f.ServerID))
	}
	if f.Reviewable {
		q.Where(entexec.Or(entexec.StatusEQ(entexec.StatusPending), entexec.ReviewedAtNotNil()))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 20
	}
	list, err := q.Order(entexec.ByCreateTime(sql.OrderDesc())).Offset(f.Offset).Limit(limit).All(ctx)
	return list, total, err
}

func (r *passportRepo) ReviewedSince(ctx context.Context, userID string, since time.Time) ([]*gen.GmExecution, error) {
	return r.data.db.GmExecution.Query().
		Where(
			entexec.ActorKindEQ(entexec.ActorKindPlayer),
			entexec.ActorID(userID),
			entexec.ReviewedAtGT(since),
		).
		Order(entexec.ByReviewedAt()).
		Limit(100).
		All(ctx)
}

func (r *passportRepo) ListRedeems(ctx context.Context, userID, serverID string, offset, limit int) ([]*gen.GiftCodeRedeem, int, error) {
	q := r.data.db.GiftCodeRedeem.Query().Where(entredeem.PassportUserID(userID))
	if serverID != "" {
		q.Where(entredeem.ServerID(serverID))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 20
	}
	list, err := q.Order(entredeem.ByCreateTime(sql.OrderDesc())).Offset(offset).Limit(limit).All(ctx)
	return list, total, err
}
