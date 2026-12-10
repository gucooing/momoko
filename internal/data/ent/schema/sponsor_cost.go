package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// SponsorCost 一项每月成本：通行证赞助页上列出每一项和每月合计（管理后台「支付 → 赞助」配置）。
type SponsorCost struct {
	ent.Schema
}

func (SponsorCost) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable(),
		field.String("name").NotEmpty().MaxLen(128).Comment("名称（如 服务器），最多 32 个字"),
		field.String("description").Default("").MaxLen(800).Comment("说明（如 4 核 8G，按月付），最多 200 个字"),
		field.Int64("amount").NonNegative().Comment("每月金额（分，人民币）"),
		field.Int("sort").Default(0).Comment("排序：小的在前，一样的先建的在前"),
	}
}

func (SponsorCost) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}
