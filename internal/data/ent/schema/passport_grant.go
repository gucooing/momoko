package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// PassportGrant 通行证用户加入了一台仅邀请的服务器：接受邀请或管理员添加时写入，管理员把他移出时删掉
// （只是打不开这台服务器，游戏里的号和数据不动；不让他玩用封禁，见 passport_plays.status）。公开的服务器不需要这一条。每个用户在每台服务器最多一条。
type PassportGrant struct {
	ent.Schema
}

func (PassportGrant) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Comment("id"),
		field.String("user_id").NotEmpty().Comment("通行证用户 id（passport_users）"),
		field.String("server_id").NotEmpty().Comment("服务器 id"),
		field.String("invite_id").Default("").Comment("接受的邀请 id（管理员添加的为空）"),
	}
}

func (PassportGrant) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "server_id").Unique(),
		index.Fields("server_id"),
		index.Fields("invite_id"),
	}
}

func (PassportGrant) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}
