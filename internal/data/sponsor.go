package data

import (
	"context"

	"entgo.io/ent/dialect/sql"

	"momoko/internal/biz"
	"momoko/internal/data/ent/gen"
	entchannel "momoko/internal/data/ent/gen/sponsorchannel"
	entcost "momoko/internal/data/ent/gen/sponsorcost"
)

type sponsorRepo struct {
	data *Data
}

func NewSponsorRepo(data *Data) biz.SponsorRepo {
	return &sponsorRepo{data: data}
}

func (r *sponsorRepo) Channels(ctx context.Context) ([]*gen.SponsorChannel, error) {
	return r.data.db.SponsorChannel.Query().
		Order(entchannel.BySort(), entchannel.ByCreateTime(), entchannel.ByID(sql.OrderAsc())).
		All(ctx)
}

func (r *sponsorRepo) CreateChannel(ctx context.Context, c *gen.SponsorChannel) (*gen.SponsorChannel, error) {
	return r.data.db.SponsorChannel.Create().
		SetID(c.ID).
		SetName(c.Name).
		SetDescription(c.Description).
		SetURL(c.URL).
		SetSort(c.Sort).
		Save(ctx)
}

func (r *sponsorRepo) UpdateChannel(ctx context.Context, c *gen.SponsorChannel) (*gen.SponsorChannel, error) {
	return r.data.db.SponsorChannel.UpdateOneID(c.ID).
		SetName(c.Name).
		SetDescription(c.Description).
		SetURL(c.URL).
		SetSort(c.Sort).
		Save(ctx)
}

func (r *sponsorRepo) DeleteChannel(ctx context.Context, id string) error {
	return r.data.db.SponsorChannel.DeleteOneID(id).Exec(ctx)
}

func (r *sponsorRepo) Costs(ctx context.Context) ([]*gen.SponsorCost, error) {
	return r.data.db.SponsorCost.Query().
		Order(entcost.BySort(), entcost.ByCreateTime(), entcost.ByID(sql.OrderAsc())).
		All(ctx)
}

func (r *sponsorRepo) CreateCost(ctx context.Context, c *gen.SponsorCost) (*gen.SponsorCost, error) {
	return r.data.db.SponsorCost.Create().
		SetID(c.ID).
		SetName(c.Name).
		SetDescription(c.Description).
		SetAmount(c.Amount).
		SetSort(c.Sort).
		Save(ctx)
}

func (r *sponsorRepo) UpdateCost(ctx context.Context, c *gen.SponsorCost) (*gen.SponsorCost, error) {
	return r.data.db.SponsorCost.UpdateOneID(c.ID).
		SetName(c.Name).
		SetDescription(c.Description).
		SetAmount(c.Amount).
		SetSort(c.Sort).
		Save(ctx)
}

func (r *sponsorRepo) DeleteCost(ctx context.Context, id string) error {
	return r.data.db.SponsorCost.DeleteOneID(id).Exec(ctx)
}
