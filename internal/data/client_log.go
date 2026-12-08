package data

import (
	"context"

	"entgo.io/ent/dialect/sql"

	"momoko/internal/biz"
	"momoko/internal/data/ent/gen"
	entclientlog "momoko/internal/data/ent/gen/clientlog"
	"momoko/internal/data/ent/gen/predicate"
)

type clientLogRepo struct {
	data *Data
}

func NewPassportClientLogRepo(data *Data) biz.PassportClientLogRepo {
	return &clientLogRepo{data: data}
}

func NewGmClientLogRepo(data *Data) biz.GmClientLogRepo {
	return &clientLogRepo{data: data}
}

// newestFirst 从新到旧（同一时刻按 id，顺序稳定）。
func newestFirst() []entclientlog.OrderOption {
	return []entclientlog.OrderOption{
		entclientlog.ByCreatedAt(sql.OrderDesc()),
		entclientlog.ByID(sql.OrderDesc()),
	}
}

func (r *clientLogRepo) Create(ctx context.Context, l *gen.ClientLog, keep int) (*gen.ClientLog, error) {
	var saved *gen.ClientLog
	err := WithTx(ctx, r.data.db, func(tx *gen.Tx) error {
		var err error
		saved, err = tx.ClientLog.Create().
			SetID(l.ID).
			SetUserID(l.UserID).
			SetGame(l.Game).
			SetServerID(l.ServerID).
			SetReason(l.Reason).
			SetSummary(l.Summary).
			SetNote(l.Note).
			SetDevice(l.Device).
			SetClientVersion(l.ClientVersion).
			SetSize(l.Size).
			SetContent(l.Content).
			SetOccurredAt(l.OccurredAt).
			SetCreatedAt(l.CreatedAt).
			Save(ctx)
		if err != nil {
			return err
		}
		ids, err := tx.ClientLog.Query().
			Where(entclientlog.UserID(l.UserID), entclientlog.Game(l.Game)).
			Order(newestFirst()...).
			IDs(ctx)
		if err != nil {
			return err
		}
		if len(ids) <= keep {
			return nil
		}
		_, err = tx.ClientLog.Delete().Where(entclientlog.IDIn(ids[keep:]...)).Exec(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (r *clientLogRepo) List(ctx context.Context, f biz.GmClientLogFilter) ([]*gen.ClientLog, int, error) {
	var where []predicate.ClientLog
	if f.UserID != "" {
		where = append(where, entclientlog.UserID(f.UserID))
	}
	if f.Game != "" {
		where = append(where, entclientlog.Game(f.Game))
	}
	if f.ServerID != "" {
		where = append(where, entclientlog.ServerID(f.ServerID))
	}
	if f.Reason != "" {
		where = append(where, entclientlog.Reason(f.Reason))
	}
	if f.Since != nil {
		where = append(where, entclientlog.CreatedAtGTE(*f.Since))
	}
	if f.Until != nil {
		where = append(where, entclientlog.CreatedAtLT(*f.Until))
	}
	if f.Q != "" {
		where = append(where, entclientlog.Or(
			entclientlog.SummaryContainsFold(f.Q),
			entclientlog.NoteContainsFold(f.Q),
			entclientlog.DeviceContainsFold(f.Q),
		))
	}
	total, err := r.data.db.ClientLog.Query().Where(where...).Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	q := r.data.db.ClientLog.Query().
		Where(where...).
		Order(newestFirst()...)
	if f.Limit > 0 {
		q = q.Offset(f.Offset).Limit(f.Limit)
	}
	list, err := q.
		Select(
			entclientlog.FieldID,
			entclientlog.FieldUserID,
			entclientlog.FieldGame,
			entclientlog.FieldServerID,
			entclientlog.FieldReason,
			entclientlog.FieldSummary,
			entclientlog.FieldNote,
			entclientlog.FieldDevice,
			entclientlog.FieldClientVersion,
			entclientlog.FieldSize,
			entclientlog.FieldOccurredAt,
			entclientlog.FieldCreatedAt,
		).
		All(ctx)
	return list, total, err
}

func (r *clientLogRepo) Get(ctx context.Context, id string) (*gen.ClientLog, error) {
	return r.data.db.ClientLog.Get(ctx, id)
}

func (r *clientLogRepo) Delete(ctx context.Context, id string) error {
	return r.data.db.ClientLog.DeleteOneID(id).Exec(ctx)
}
