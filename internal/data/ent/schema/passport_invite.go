package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// PassportInvite 游戏邀请：一个邀请只对应一台服务器，接受后得到这台服务器的访问资格（passport_grants granted）。
// open 多人邀请拿到就能用（次数上限 0 不限）；personal 指定人邀请只给一个人用一次（指定已有用户或邮箱）。
// 注册方式为「仅邀请」时凭可用的邀请注册，注册成功即接受。
type PassportInvite struct {
	ent.Schema
}

func (PassportInvite) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Comment("id"),
		field.String("code").NotEmpty().Unique().Comment("邀请码（大写保存，比较时不区分大小写）"),
		field.String("server_id").NotEmpty().Comment("服务器 id"),
		field.Enum("kind").Values("open", "personal").Default("open").Comment("open 多人邀请 / personal 指定人邀请"),
		field.String("email").Default("").Comment("指定人邀请：邮箱（指定的是没有邮箱的已有用户时为空）"),
		field.String("user_id").Default("").Comment("指定人邀请：指定的已有通行证用户（指定的是邮箱时为空）"),
		field.Int("max_uses").Default(0).Comment("次数上限（0 不限；指定人邀请为 1）"),
		field.Int("used").Default(0).Comment("已用次数"),
		field.Time("expires_at").Optional().Nillable().Comment("过期时间（空为不过期）"),
		field.String("note").Default("").Comment("备注（只给管理员看）"),
		field.Bool("revoked").Default(false).Comment("已作废"),
		field.String("created_by").Default("").Comment("创建者（Momoko 管理员）id"),
		field.String("created_by_name").Default("").Comment("创建者名称快照"),
		field.Time("emailed_at").Optional().Nillable().Comment("最近一次发出邀请邮件的时间"),
	}
}

func (PassportInvite) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("create_time"),
		index.Fields("server_id", "create_time"),
	}
}

func (PassportInvite) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}
