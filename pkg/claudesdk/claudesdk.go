// Package claudesdk 用 Go 读写 Claude Code 存在本机的会话记录，结果与 Anthropic 官方 Agent SDK
// （@anthropic-ai/claude-agent-sdk）的 listSessions、getSessionInfo、getSessionMessages、
// listSubagents、getSubagentMessages、deleteSession 一致：选项同名，结果 json.Marshal 后与官方 JSON.stringify 的输出相同。
//
// 会话记录在配置目录（环境变量 CLAUDE_CONFIG_DIR，没设就是 ~/.claude）的
// projects/<目录名>/<会话 id>.jsonl，子 Agent 的在 projects/<目录名>/<会话 id>/subagents/agent-<id>.jsonl。
// 只读本机文件，不支持官方的 sessionStore（远端存储）。
package claudesdk

import "encoding/json"

// SessionInfo 一个会话的概要，对应官方的 SDKSessionInfo。
type SessionInfo struct {
	SessionID string `json:"sessionId"`
	// Summary 显示用的标题：自定义标题、自动摘要或第一句提问
	Summary string `json:"summary"`
	// LastModified 最后修改时间，毫秒
	LastModified int64 `json:"lastModified"`
	// FileSize 会话文件的字节数
	FileSize    int64  `json:"fileSize,omitempty"`
	CustomTitle string `json:"customTitle,omitempty"`
	FirstPrompt string `json:"firstPrompt,omitempty"`
	GitBranch   string `json:"gitBranch,omitempty"`
	Cwd         string `json:"cwd,omitempty"`
	Tag         string `json:"tag,omitempty"`
	// CreatedAt 第一条记录的时间，毫秒；没有时为 nil
	CreatedAt *int64 `json:"createdAt,omitempty"`
	// Archived 归档过才有：仍在归档中为 true，取消归档或之后又发过消息为 false
	Archived *bool `json:"archived,omitempty"`
}

// SessionMessage 会话里的一条消息，对应官方的 SessionMessage。
type SessionMessage struct {
	Type      string          `json:"type"`
	UUID      string          `json:"uuid"`
	SessionID string          `json:"session_id,omitempty"`
	Message   json.RawMessage `json:"message,omitempty"`
	// ParentToolUseID 子 Agent 的消息里是启动它的那次工具调用，其余为 nil
	ParentToolUseID *string `json:"parent_tool_use_id"`
	// ParentAgentID 子 Agent 由另一个子 Agent 启动时是那个子 Agent 的 id，其余为 nil
	ParentAgentID           *string          `json:"parent_agent_id"`
	InterruptedByShutdown   bool             `json:"interruptedByShutdown,omitempty"`
	ToolDenialUnanswered    string           `json:"toolDenialUnanswered,omitempty"`
	ToolResultMeta          []ToolResultMeta `json:"tool_result_meta,omitempty"`
	NamesPlanFile           string           `json:"names_plan_file,omitempty"`
	IsCompactSummary        bool             `json:"isCompactSummary,omitempty"`
	IsMeta                  bool             `json:"is_meta,omitempty"`
	IsQueuedCommand         bool             `json:"isQueuedCommand,omitempty"`
	ResultEndsInWaitingNote bool             `json:"resultEndsInWaitingNote,omitempty"`
	SpokenLineUUIDs         []string         `json:"spoken_line_uuids,omitempty"`
	IsCompletedLocalCommand bool             `json:"isCompletedLocalCommand,omitempty"`
	NoCommandRan            bool             `json:"noCommandRan,omitempty"`
	Timestamp               string           `json:"timestamp,omitempty"`
	Origin                  json.RawMessage  `json:"origin,omitempty"`
}

// ToolResultMeta 一条工具结果的附加说明（没执行的原因、谁拒绝的、怎么补救等）。
type ToolResultMeta struct {
	ID                string          `json:"id"`
	NonExecutionKind  string          `json:"non_execution_kind,omitempty"`
	CallEnded         string          `json:"call_ended,omitempty"`
	RefusedBy         string          `json:"refused_by,omitempty"`
	Remedy            json.RawMessage `json:"remedy,omitempty"`
	FileRefusal       json.RawMessage `json:"file_refusal,omitempty"`
	InputInvalid      bool            `json:"input_invalid,omitempty"`
	ForClaude         []string        `json:"for_claude,omitempty"`
	RewrittenByPlugin bool            `json:"rewritten_by_plugin,omitempty"`
	InputChanged      bool            `json:"input_changed,omitempty"`
}

// ListSessionsOptions 对应官方的 ListSessionsOptions。
type ListSessionsOptions struct {
	// Dir 只列这个目录（和它的 git worktree）的会话；空则列全部
	Dir string
	// Limit 最多返回几个，0 为不限
	Limit int
	// Offset 跳过前几个
	Offset int
	// IncludeWorktrees 带上 Dir 所在仓库其他 worktree 的会话，nil 为 true
	IncludeWorktrees *bool
	// IncludeProgrammatic 带上 SDK、守护进程启动的会话，nil 为 true
	IncludeProgrammatic *bool
}

// SessionOptions 只需指定目录的选项（getSessionInfo、listSubagents、deleteSession）。
type SessionOptions struct {
	// Dir 会话所在的项目目录；空则在所有项目里找
	Dir string
}

// GetSessionMessagesOptions 对应官方的 GetSessionMessagesOptions。
type GetSessionMessagesOptions struct {
	Dir    string
	Limit  int
	Offset int
	// IncludeSystemMessages 带上系统消息（压缩分界、提示等）；子 Agent 的消息不看这一项
	IncludeSystemMessages bool
}
