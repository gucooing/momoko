package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"entgo.io/ent/schema/mixin"
)

// AgentThread 一个 Agent 会话的快照：索引和状态。会话的内容只在 Agent 自己那里，这里不存。
type AgentThread struct{ ent.Schema }

func (AgentThread) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable(),
		field.String("title").NotEmpty(),
		field.String("agent_id").NotEmpty().Immutable(),
		field.String("remote_id").Default("").Comment("Agent 自己的会话 id"),
		field.String("project_id").Default("").Immutable().Comment("工作区；在主目录里跑的为空"),
		field.String("cwd").NotEmpty().Immutable().Comment("工作目录：工作区目录，或者服务器用户的主目录"),
		field.String("account_id").Default("").Comment("第三方接口；空为官方账号"),
		field.Strings("servers").Optional().Comment("这次开着的 Momoko MCP 服务器"),
		field.Float("budget_usd").Default(0),
		field.Bool("ultracode").Default(false).Comment("开了 Ultracode（只跟着会话，不在共用的选项列里）"),
		field.String("fork_from").Default("").Comment("还没开始的复刻：从 Agent 的这个会话分出来"),
		field.String("cut_at").Default("").Comment("退回、复刻到这条用户消息之前，Agent 那边下一轮写完之前记录只显示到它前面"),
		field.String("resume_at").Default("").Comment("下次启动时 Agent 接到这里为止（Agent 那边的位置）"),
		field.String("forked_from").Default("").Comment("复刻来源的标题"),
		field.Bool("pinned").Default(false),
		field.Bool("archived").Default(false),
	}
}

func (AgentThread) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}, agentOptionsMixin{}} }

func (AgentThread) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("agent_id", "remote_id"), index.Fields("project_id"), index.Fields("account_id"), index.Fields("archived"),
	}
}

// agentOptionsMixin 会话的选项（v1.AgentOptions）：会话自己的、工作区的默认值、Agent 上次在新会话里选的都用它。
type agentOptionsMixin struct{ mixin.Schema }

func (agentOptionsMixin) Fields() []ent.Field {
	return []ent.Field{
		field.String("model").Default("").Comment("模型（Agent 报的 id）"),
		field.String("effort").Default("").Comment("推理强度（Agent 报的值）"),
		field.Int32("permission_mode").Default(0).Comment("v1.AgentPermissionMode"),
		field.Int32("sandbox").Default(0).Comment("v1.AgentSandboxMode"),
		field.Int32("approval").Default(0).Comment("v1.AgentApprovalPolicy"),
		field.String("acp_mode").Default("").Comment("ACP Agent 报的模式 id"),
		field.String("output_style").Default("").Comment("回复风格（Agent 报的名字）"),
		field.String("service_tier").Default("").Comment("速度（Agent 报的服务档位 id，default 是标准速度）"),
		field.Int32("approvals_reviewer").Default(0).Comment("v1.AgentApprovalsReviewer"),
	}
}

// Agent 服务器上的一个 Agent：Claude Code、Codex 各一行（用服务器上装的），加上添加的 ACP Agent。
type Agent struct{ ent.Schema }

func (Agent) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable(),
		field.String("name").Default("").Comment("ACP Agent 的名称"),
		field.Int32("adapter").Immutable().Comment("v1.AgentAdapter"),
		field.String("command").Default("").Comment("ACP Agent 的启动命令"),
		field.Text("proxy_node").Default("").Sensitive().Comment("代理节点（secretbox 加密）"),
		field.String("proxy_timezone").Default(""),
		field.String("proxy_locale").Default(""),
		field.String("last_account_id").Default("").Comment("上次在新会话里选的第三方接口；空为官方账号"),
		field.JSON("model_limits", []ModelLimit{}).Optional().Comment("用官方账号时各模型的长度"),
		field.Time("chosen_at").Optional().Nillable().Comment("上次在新会话里选它的时间"),
		field.Bytes("check").Optional().Comment("上一次检测的结果（v1.AgentCheck）"),
	}
}

// Mixin 选项列是上次在新会话里给它选的选项。
func (Agent) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}, agentOptionsMixin{}} }

// AgentAccount 第三方接口。
type AgentAccount struct{ ent.Schema }

func (AgentAccount) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable(),
		field.String("name").NotEmpty().Unique(),
		field.Int32("vendor").Immutable().Comment("v1.AgentVendor"),
		field.String("base_url").Default(""),
		field.Text("api_key").Sensitive().Comment("密钥（secretbox 加密）"),
		field.JSON("models", []AccountModel{}).Optional().Comment("模型目录"),
		field.String("model").Default(""),
		field.String("fast_model").Default(""),
		field.Text("proxy_node").Default("").Sensitive().Comment("代理节点（secretbox 加密）"),
		field.String("proxy_timezone").Default(""),
		field.String("proxy_locale").Default(""),
		field.Time("tested_at").Optional().Nillable(),
		field.String("test_error").Default(""),
		field.Int64("latency_ms").Default(0),
		field.String("balance").Default(""),
	}
}

func (AgentAccount) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}} }

// AccountModel 第三方接口模型目录里的一个模型：推理等级，最长上下文和最长输出（token 数，0 为不设）。
type AccountModel struct {
	ID            string       `json:"id"`
	Levels        []ModelLevel `json:"levels,omitempty"`
	ContextWindow int64        `json:"context_window,omitempty"`
	MaxOutput     int64        `json:"max_output,omitempty"`
}

// ModelLimit 用官方账号时一个模型的最长上下文和最长输出（token 数，0 为不设）。
type ModelLimit struct {
	Model         string `json:"model"`
	ContextWindow int64  `json:"context_window,omitempty"`
	MaxOutput     int64  `json:"max_output,omitempty"`
}

// ModelLevel 一个推理等级：会话里显示的名字，交给 Agent 的值（空为关掉思考）。
type ModelLevel struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// AgentProject 项目（工作区）：服务器上的一个目录。
type AgentProject struct{ ent.Schema }

func (AgentProject) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable(),
		field.String("name").NotEmpty(),
		field.String("path").NotEmpty().Unique().Immutable(),
		field.Int32("state").Comment("v1.AgentProjectState"),
		field.String("error").Default("").Comment("克隆失败的原因"),
		field.String("default_agent_id").Default(""),
		field.String("default_account_id").Default(""),
	}
}

func (AgentProject) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}, agentOptionsMixin{}} }

func (AgentProject) Indexes() []ent.Index {
	return []ent.Index{index.Fields("default_agent_id"), index.Fields("default_account_id")}
}

// AgentServer Momoko 加的 MCP 服务器，启动会话时带进去。
type AgentServer struct{ ent.Schema }

func (AgentServer) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable(),
		field.String("name").NotEmpty().Unique(),
		field.String("description").Default(""),
		field.Int32("transport").Comment("v1.AgentMcpTransport"),
		field.String("command").Default(""),
		field.Strings("args").Optional(),
		field.String("url").Default(""),
		field.Text("env").Default("").Sensitive().Comment("环境变量（v1.AgentSecretEntries，secretbox 加密）"),
		field.Text("headers").Default("").Sensitive().Comment("请求头（v1.AgentSecretEntries，secretbox 加密）"),
		field.Bool("default_on").Default(true),
	}
}

func (AgentServer) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}} }

// AgentSkillPack Momoko 加的技能。SKILL.md 和配套文件放在技能目录里，这里只记名字、来源、开关。
type AgentSkillPack struct{ ent.Schema }

func (AgentSkillPack) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable(),
		field.String("name").NotEmpty().Unique(),
		field.Int32("source").Comment("v1.AgentSkillSource"),
		field.Bool("enabled").Default(true),
	}
}

func (AgentSkillPack) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}} }

// AgentHook Momoko 加的钩子。
type AgentHook struct{ ent.Schema }

func (AgentHook) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").NotEmpty().Unique().Immutable(),
		field.Int32("event").Comment("v1.AgentHookEvent"),
		field.String("matcher").Default(""),
		field.Text("command"),
		field.Int32("timeout").Default(0),
		field.Bool("enabled").Default(true),
	}
}

func (AgentHook) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}} }
