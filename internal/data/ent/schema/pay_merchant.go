package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// PayMerchant 支付商户。通用商户自己有商户号与名称；游戏服务器商户的商户号与名称取它绑定的游戏服务器（客户端应用 ID 与服务器名称），这里不另存。
type PayMerchant struct {
	ent.Schema
}

func (PayMerchant) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable().Comment("通用商户为商户号；游戏服务器商户为绑定的游戏服务器 id"),
		field.Enum("type").Values("general", "game_server").Immutable().Comment("商户类型：general 通用 / game_server 游戏服务器（商户号为它的客户端应用 ID）"),
		field.String("name").Default("").MaxLen(64).Comment("通用商户的名称（游戏服务器商户取服务器名称，这里为空）"),
		field.Text("public_key").NotEmpty().Comment("商户公钥（base64 PKIX DER）：验商户请求的签名"),
		field.Text("platform_private_key").NotEmpty().Sensitive().Comment("这个商户的平台私钥（加密）：签发给它的通知"),
		field.String("notify_url").NotEmpty().MaxLen(512).Comment("支付结果通知地址（商户的 http(s) 地址）"),
		field.Bool("enabled").Default(true).Comment("启用"),
	}
}

func (PayMerchant) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}
