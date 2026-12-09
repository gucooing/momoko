package data

import (
	"context"

	"momoko/internal/biz"
	"momoko/internal/data/ent/gen"
	entclienthook "momoko/internal/data/ent/gen/clienthook"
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
