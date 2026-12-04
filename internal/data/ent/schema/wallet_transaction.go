package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type WalletTransaction struct {
	ent.Schema
}

func (WalletTransaction) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable().Comment("流水号"),
		field.String("user_id").NotEmpty().Immutable().Comment("通行证用户 id"),
		field.Enum("type").Values("adjust", "pay", "refund").Immutable().Comment("adjust 管理员调整 / pay 支付 / refund 退款"),
		field.Int64("amount").Immutable().Comment("余额变化（Momoko 货币，增加为正）"),
		field.Int64("balance_before").Immutable().Comment("变化前余额"),
		field.Int64("balance_after").Immutable().Comment("变化后余额"),
		field.String("order_no").Default("").Immutable().Comment("关联的支付订单号"),
		field.String("note").Default("").MaxLen(200).Immutable().Comment("说明"),
		field.String("operator").Default("").Immutable().Comment("操作的管理员名称"),
		field.Time("create_time").Default(time.Now).Immutable().Comment("时间"),
	}
}

func (WalletTransaction) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "create_time"),
		index.Fields("order_no"),
		index.Fields("type", "create_time"),
		index.Fields("create_time"),
	}
}
