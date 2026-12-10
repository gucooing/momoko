package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// ClientHookAccess 玩家下载 Hook 包、申请版本密钥的记录（审计）：成功与失败都记，保留 180 天。
// 游戏与版本号按请求时的情况记下（没能确定的为空），版本 id 与平台按请求原样记下。
type ClientHookAccess struct {
	ent.Schema
}

func (ClientHookAccess) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable().Comment("记录 id"),
		field.Enum("kind").Values("download", "key").Immutable().Comment("download 下载加密包；key 申请版本密钥"),
		field.String("user_id").NotEmpty().Immutable().Comment("通行证用户 id"),
		field.String("server_id").Default("").MaxLen(64).Immutable().Comment("请求的服务器 id"),
		field.String("game").Default("").MaxLen(32).Immutable().Comment("服务器所属的游戏"),
		field.String("platform").Default("").MaxLen(16).Immutable().Comment("请求的平台"),
		field.String("hook_id").Default("").MaxLen(64).Immutable().Comment("请求的版本 id"),
		field.String("version").Default("").MaxLen(64).Immutable().Comment("这个版本的 Hook 版本号（版本已被替换或不存在时为空）"),
		field.Bool("success").Immutable().Comment("是否成功"),
		field.String("error_code").Default("").MaxLen(64).Immutable().Comment("失败原因代码"),
		field.String("ip").Default("").MaxLen(64).Immutable().Comment("IP"),
		field.String("user_agent").Default("").MaxLen(512).Immutable().Comment("User-Agent"),
	}
}

func (ClientHookAccess) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("create_time"),
		index.Fields("user_id", "create_time"),
		index.Fields("game", "platform", "create_time"),
	}
}

func (ClientHookAccess) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}
