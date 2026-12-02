package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type FileUpload struct {
	ent.Schema
}

func (FileUpload) Fields() []ent.Field {
	// 上传id
	return []ent.Field{
		field.String("id").Unique().Comment("id"),
		// 长度收紧（实际为「大小-sha256」约 75 字）：唯一索引里还有路径和文件名，MySQL 索引键最长 3072 字节
		field.String("hash").MaxLen(128).Comment("快速hash"),
		field.String("path").Comment("文件路径"),
		field.String("file_name").Comment("文件名称"),
		field.Uint64("file_size").Comment("文件大小"),
		field.Uint64("chunk_size").Comment("分片大小"),
		field.Uint64("total_chunks").Comment("分片数量"),
		field.Bool("completed").Default(false).Comment("是否完成"),
		field.Bool("cancel").Default(false).Comment("是否取消"),
		field.String("user_id").Comment("上传发起人"),
		// 上传目标来源：空=本地磁盘，否则为 file_source.id；用于服务重启后重建上传会话并落地到正确来源。
		field.String("source_id").MaxLen(64).Default("").Comment("目标文件来源id，空=本地"),
		// 来源侧句柄：如 OSS 分片上传的 uploadID；用于浏览器直传 OSS 时重启续传/收尾/中止。
		field.String("provider_ref").Default("").Comment("来源侧上传句柄(如OSS multipart uploadID)"),
		// 分片缓冲位置：true=缓冲在目标目录旁（本地类来源，收尾原子 rename），false=缓冲在统一本地临时目录（远端来源）。
		field.Bool("buffer_local").Default(false).Comment("分片是否缓冲在目标目录旁(本地类来源)"),
		// 进行中标记：进行中为 true，收尾或取消后置空。唯一索引带上它，只约束进行中的会话
		// （各数据库的唯一索引都不比较 NULL；MySQL 不支持部分索引，不能用 WHERE 条件限定）。
		field.Bool("active").Optional().Nillable().Comment("进行中=true，收尾或取消后为空"),
	}
}

func (FileUpload) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("user", User.Type).
			Field("user_id").
			Unique().
			Required().
			Comment("上传发起用户"),

		edge.From("chunks", FileUploadChunk.Type).
			Ref("upload").
			Comment("上传分片列表"),
	}
}

func (FileUpload) Indexes() []ent.Index {
	return []ent.Index{
		// 同一来源、同一目录下的同一个文件（文件名 + hash）只能有一条进行中的上传会话（续传时复用它）；
		// 内容相同、名字不同的文件各有各的会话。已收尾 / 已取消的会话 active 为空，不占用唯一性，同一文件可以再次上传。
		index.Fields("source_id", "path", "file_name", "hash", "active").Unique(),
	}
}

func (FileUpload) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}
