package schema

import (
	"regexp"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type PayOrder struct {
	ent.Schema
}

func (PayOrder) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable().Comment("支付订单号"),
		field.String("merchant_id").NotEmpty().Immutable().Comment("商户号"),
		field.String("merchant_order_no").MaxLen(64).Match(regexp.MustCompile(`^[A-Za-z0-9_-]+$`)).Immutable().Comment("商户订单号（字母、数字、_ 与 -，出现在商户接口的路径里）"),
		field.String("user_id").NotEmpty().Immutable().Comment("付款的通行证用户 id"),
		field.String("subject").NotEmpty().MaxLen(128).Immutable().Comment("标题"),
		field.Int64("amount").Positive().Immutable().Comment("金额（Momoko 货币）"),
		field.String("attach").Default("").MaxLen(512).Immutable().Comment("商户附加数据，通知时原样带回"),
		field.Enum("status").Values("created", "paid", "closed", "expired", "refunded").Default("created").Comment("状态：created 待支付 / paid 已支付 / closed 已关闭（商户或管理员关单） / expired 已超时（过了截止时间没有支付） / refunded 已退款"),
		field.Time("expire_time").Immutable().Comment("支付截止时间"),
		field.Time("paid_time").Optional().Nillable().Comment("支付时间"),
		field.String("paid_by").Default("").MaxLen(64).Comment("管理员标记为已支付时的操作人（没有从余额扣款）；用余额支付为空"),
		field.Time("closed_time").Optional().Nillable().Comment("关闭或超时的时间"),
		field.Time("refunded_time").Optional().Nillable().Comment("退款时间"),
		field.String("refund_reason").Default("").MaxLen(200).Comment("退款原因"),
		field.Enum("notify_state").Values("none", "pending", "done").Default("none").Comment("结果通知：none 无需通知 / pending 待送达 / done 商户已确认"),
		field.Int("notify_attempts").Default(0).Comment("已尝试通知的次数"),
		field.Text("notify_error").Default("").Comment("最近一次通知失败的原因"),
		field.Time("notify_done_time").Optional().Nillable().Comment("商户确认通知的时间"),
	}
}

func (PayOrder) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("merchant_id", "merchant_order_no").Unique(),
		index.Fields("merchant_id", "create_time"),
		index.Fields("user_id", "create_time"),
		index.Fields("status", "create_time"),
		index.Fields("status", "expire_time"),
		index.Fields("notify_state"),
		index.Fields("create_time"),
	}
}

func (PayOrder) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}
