package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// SponsorChannel 赞助渠道：通行证赞助页上的一项，玩家点开去 url 赞助（管理后台「支付 → 赞助」配置）。
type SponsorChannel struct {
	ent.Schema
}

func (SponsorChannel) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable(),
		field.String("name").NotEmpty().MaxLen(128).Comment("名称（如 爱发电），最多 32 个字"),
		field.String("description").Default("").MaxLen(800).Comment("说明（如 支持支付宝、微信），最多 200 个字"),
		field.String("url").NotEmpty().MaxLen(512).Comment("赞助地址（http / https）"),
		field.Int("sort").Default(0).Comment("排序：小的在前，一样的先建的在前"),
	}
}

func (SponsorChannel) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}
