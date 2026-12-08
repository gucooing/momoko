package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// FileShare 对外分享一个文件或文件夹：凭 token 访问，可设提取码或直链、有效期、下载次数上限，可随时启停与修改设置。
type FileShare struct {
	ent.Schema
}

func (FileShare) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Unique().Comment("id"),
		field.String("user_id").Comment("创建者用户id"),
		field.Enum("kind").Values("file", "folder").Comment("分享的是文件还是文件夹"),
		field.String("source_id").Default("").Comment("文件来源id，空=本机"),
		field.String("path").Comment("来源里的路径"),
		field.String("name").Comment("展示名称"),
		field.Uint64("size").Default(0).Comment("大小；文件夹为其下全部文件的总大小（统计不了为 0）"),
		field.Int64("file_count").Default(0).Comment("文件数；文件为 1，文件夹统计不了为 -1"),
		field.String("token").Unique().Comment("公开访问令牌"),
		field.String("code").Default("").Comment("提取码，空=无需"),
		field.Bool("direct").Default(false).Comment("直链：凭链接直接下载，不经分享页"),
		field.Time("expires_at").Optional().Nillable().Comment("过期时间，空=永久"),
		field.Int64("max_downloads").Default(0).Comment("下载次数上限，0=不限"),
		field.Int64("download_count").Default(0).Comment("已下载次数"),
		field.Bool("enabled").Default(true).Comment("是否启用"),
	}
}

func (FileShare) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("user", User.Type).
			Field("user_id").
			Unique().
			Required().
			Comment("创建者"),
	}
}

func (FileShare) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "kind"),
	}
}

func (FileShare) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}
