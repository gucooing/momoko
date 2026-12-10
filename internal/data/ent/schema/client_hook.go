package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// ClientHook 一个游戏、一个平台现在的 Hook 包（每个游戏、平台只有一条；上传新的就整条换掉，旧文件与密钥一起删）。
// 游戏、平台、游戏客户端版本与 Hook 版本从上传的明文包的头部读出；文件是加密后的，在主控本机 data/client-hooks/<id>.mhook。
type ClientHook struct {
	ent.Schema
}

func (ClientHook) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable().Comment("这个版本的 id，每次上传都不同"),
		field.String("game").NotEmpty().MaxLen(32).Immutable().Comment("游戏 ID"),
		field.Enum("platform").Values("windows", "android").Immutable().Comment("平台"),
		field.String("client").NotEmpty().MaxLen(32).Immutable().Comment("对应的游戏客户端版本（如 1.1.12）"),
		field.String("version").NotEmpty().MaxLen(64).Immutable().Comment("Hook 版本号"),
		field.String("sha256").NotEmpty().Immutable().Comment("加密后的包的 SHA-256（十六进制小写）"),
		field.Int64("size").Positive().Immutable().Comment("加密后的包的字节数"),
		field.Text("content_key").NotEmpty().Sensitive().Immutable().Comment("加密包用的版本密钥（secretbox 加密）"),
		field.Text("private_key").NotEmpty().Sensitive().Immutable().Comment("这个版本的 RSA 私钥：解客户端取密钥的请求（secretbox 加密）"),
		field.Text("public_key").NotEmpty().Immutable().Comment("这个版本的 RSA 公钥（PKIX DER 的 base64）"),
		field.String("uploaded_by").NotEmpty().Immutable().Comment("上传的后台用户 id"),
	}
}

func (ClientHook) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("game", "platform").Unique(),
	}
}

func (ClientHook) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}
