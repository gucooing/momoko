package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// ClientLog 客户端上传的运行日志：玩家的客户端凭通行证访问令牌上传到通行证，属于上传它的通行证用户，与游戏服务器无关。
// 每个通行证用户在每个游戏只保留最新 5 份；日志原文 gzip 压缩后保存。
type ClientLog struct {
	ent.Schema
}

func (ClientLog) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable().Comment("日志 id（uuid）"),
		field.String("user_id").NotEmpty().Immutable().Comment("上传日志的通行证用户 id"),
		field.String("game").NotEmpty().Immutable().Comment("游戏（适配器 id）"),
		field.String("server_id").Default("").Immutable().Comment("上传时客户端所在的服务器 id（还没选服务器时为空）"),
		field.String("reason").NotEmpty().Immutable().Comment("上传原因：exception 异常 / crash 崩溃 / fatal 初始化失败（客户端自动上传）/ manual 玩家手动上传"),
		field.Text("summary").Default("").Immutable().Comment("摘要（最多 512 字）"),
		field.Text("note").Default("").Immutable().Comment("玩家填写的说明（最多 500 字）"),
		field.String("device").Default("").Immutable().Comment("设备（最多 200 字）"),
		field.String("client_version").Default("").Immutable().Comment("客户端版本（最多 64 字）"),
		field.Int("size").Default(0).Immutable().Comment("日志原文大小（字节，未压缩）"),
		field.Bytes("content").
			Immutable().
			SchemaType(map[string]string{dialect.MySQL: "longblob"}).
			Comment("日志原文（gzip 压缩）"),
		field.Time("occurred_at").Immutable().Comment("客户端记录日志的时间"),
		field.Time("created_at").Default(time.Now).Immutable().Comment("上传时间"),
	}
}

func (ClientLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "game", "created_at"),
		index.Fields("game", "created_at"),
		index.Fields("server_id", "created_at"),
		index.Fields("reason", "created_at"),
		index.Fields("created_at"),
	}
}
