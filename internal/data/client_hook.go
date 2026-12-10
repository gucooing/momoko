package data

import (
	"context"
	"time"

	"momoko/internal/biz"
	"momoko/internal/data/ent/gen"
	entclienthook "momoko/internal/data/ent/gen/clienthook"
	entaccess "momoko/internal/data/ent/gen/clienthookaccess"
	entpuser "momoko/internal/data/ent/gen/passportuser"
	"momoko/pkg/utils"
)

type clientHookRepo struct {
	data *Data
}

func NewClientHookRepo(data *Data) biz.ClientHookRepo {
	return &clientHookRepo{data: data}
}

func (r *clientHookRepo) Hook(ctx context.Context, game string, platform entclienthook.Platform) (*gen.ClientHook, error) {
	return r.data.db.ClientHook.Query().Where(entclienthook.Game(game), entclienthook.PlatformEQ(platform)).Only(ctx)
}

func (r *clientHookRepo) Hooks(ctx context.Context) ([]*gen.ClientHook, error) {
	return r.data.db.ClientHook.Query().All(ctx)
}

func (r *clientHookRepo) ReplaceHook(ctx context.Context, h *gen.ClientHook) (*gen.ClientHook, error) {
	var old *gen.ClientHook
	err := utils.WithTx(ctx, r.data.db, func(tx *gen.Tx) error {
		existing, err := tx.ClientHook.Query().Where(entclienthook.Game(h.Game), entclienthook.PlatformEQ(h.Platform)).Only(ctx)
		if err != nil && !gen.IsNotFound(err) {
			return err
		}
		if existing != nil {
			if err := tx.ClientHook.DeleteOne(existing).Exec(ctx); err != nil {
				return err
			}
			old = existing
		}
		return tx.ClientHook.Create().
			SetID(h.ID).
			SetGame(h.Game).
			SetPlatform(h.Platform).
			SetClient(h.Client).
			SetVersion(h.Version).
			SetSha256(h.Sha256).
			SetSize(h.Size).
			SetContentKey(h.ContentKey).
			SetPrivateKey(h.PrivateKey).
			SetPublicKey(h.PublicKey).
			SetUploadedBy(h.UploadedBy).
			Exec(ctx)
	})
	return old, err
}

func (r *clientHookRepo) DeleteHook(ctx context.Context, game string, platform entclienthook.Platform) (*gen.ClientHook, error) {
	h, err := r.Hook(ctx, game, platform)
	if err != nil {
		return nil, err
	}
	return h, r.data.db.ClientHook.DeleteOne(h).Exec(ctx)
}

func (r *clientHookRepo) AddAccess(ctx context.Context, a *gen.ClientHookAccess) error {
	return r.data.db.ClientHookAccess.Create().
		SetID(a.ID).
		SetKind(a.Kind).
		SetUserID(a.UserID).
		SetServerID(a.ServerID).
		SetGame(a.Game).
		SetPlatform(a.Platform).
		SetHookID(a.HookID).
		SetVersion(a.Version).
		SetSuccess(a.Success).
		SetErrorCode(a.ErrorCode).
		SetIP(a.IP).
		SetUserAgent(a.UserAgent).
		Exec(ctx)
}

func (r *clientHookRepo) Accesses(ctx context.Context, f biz.ClientHookAccessFilter) ([]*gen.ClientHookAccess, int, error) {
	q := r.data.db.ClientHookAccess.Query()
	if f.Game != "" {
		q = q.Where(entaccess.Game(f.Game))
	}
	if f.Platform != "" {
		q = q.Where(entaccess.Platform(f.Platform))
	}
	if f.Kind != "" {
		q = q.Where(entaccess.KindEQ(entaccess.Kind(f.Kind)))
	}
	if f.UserID != "" {
		q = q.Where(entaccess.UserID(f.UserID))
	}
	if f.ServerID != "" {
		q = q.Where(entaccess.ServerID(f.ServerID))
	}
	if f.Success != nil {
		q = q.Where(entaccess.Success(*f.Success))
	}
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	list, err := q.Order(gen.Desc(entaccess.FieldCreateTime), gen.Desc(entaccess.FieldID)).Offset(f.Offset).Limit(f.Limit).All(ctx)
	return list, total, err
}

func (r *clientHookRepo) PruneAccesses(ctx context.Context, before time.Time) error {
	_, err := r.data.db.ClientHookAccess.Delete().Where(entaccess.CreateTimeLT(before)).Exec(ctx)
	return err
}

func (r *clientHookRepo) PassportUsers(ctx context.Context, ids []string) (map[string]*gen.PassportUser, error) {
	out := map[string]*gen.PassportUser{}
	if len(ids) == 0 {
		return out, nil
	}
	users, err := r.data.db.PassportUser.Query().Where(entpuser.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		out[u.ID] = u
	}
	return out, nil
}
