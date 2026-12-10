package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// PassportPlay 通行证用户在一台服务器上的记录：签发启动票据时写入或更新启动时间；向游戏（MGP /passport/users/{uid}）
// 查到他的号时刷新账号摘要。账号摘要只是游戏数据的缓存，以游戏为准；Momoko 不保存游戏账号的归属。
// status 为 banned 且没过截止时间时他被禁止使用这台服务器：拿不到启动票据与 Hook 包，游戏空间、自助、兑换码都用不了，
// 封禁时正在玩的被踢下线。游戏服务端没有账号封禁，只由这里决定。
type PassportPlay struct {
	ent.Schema
}

func (PassportPlay) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Comment("id"),
		field.String("user_id").NotEmpty().Comment("通行证用户 id（passport_users）"),
		field.String("server_id").NotEmpty().Comment("服务器 id"),
		field.String("game").Default("").Comment("游戏（适配器 id，冗余，按游戏筛选用）"),
		field.Time("first_launch_at").Optional().Nillable().Comment("第一次签发启动票据的时间"),
		field.Time("last_launch_at").Optional().Nillable().Comment("最近一次签发启动票据的时间"),
		field.String("player_id").Default("").Comment("游戏账号摘要：MGP pid（还没查到为空）"),
		field.String("display_id").Default("").Comment("游戏账号摘要：游戏内显示的 ID"),
		field.String("account").Default("").Comment("游戏账号摘要：游戏里的登录账号"),
		field.String("nickname").Default("").Comment("游戏账号摘要：昵称"),
		field.Int("level").Default(0).Comment("游戏账号摘要：等级"),
		field.String("avatar_asset").Default("").Comment("游戏账号摘要：头像资源"),
		field.Time("snapshot_at").Optional().Nillable().Comment("账号摘要最近一次从游戏读到的时间"),
		field.Time("seen_at").Default(time.Now).Comment("最近一次在通行证里使用这台服务器（启动或进入游戏空间）的时间，排序用"),
		field.Enum("status").Values("normal", "banned").Default("normal").Comment("状态：normal 正常 / banned 封禁"),
		field.Time("ban_until").Optional().Nillable().Comment("封禁截止时间（为空是永久；过了截止时间的不再生效）"),
		field.String("ban_reason").Default("").Comment("封禁原因（玩家能看到）"),
		field.String("banned_by").Default("").Comment("封禁的管理员"),
		field.Time("banned_at").Optional().Nillable().Comment("封禁的时间"),
	}
}

func (PassportPlay) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "server_id").Unique(),
		index.Fields("server_id", "player_id"),
		index.Fields("user_id", "seen_at"),
		index.Fields("server_id", "seen_at"),
	}
}

func (PassportPlay) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}
