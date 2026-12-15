package agentrun

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/pkg/agentproc"
	"momoko/pkg/agentsandbox"
	"momoko/pkg/claudesdk"
	"momoko/pkg/ndjson"
)

// Claude Code 适配层：照 Anthropic 官方 Agent SDK 的做法启动服务器上装的 claude，
// 标准输入输出上一行一条 JSON，用户消息、Agent 的消息和控制请求（初始化、批准、打断、换模式、还原文件、上下文明细……）都走这一条。
// 会话记录用 pkg/claudesdk（Go 写的官方 Agent SDK 会话函数：listSessions、getSessionMessages、listSubagents、
// getSubagentMessages、deleteSession，结果和官方一样）读、列、删，不自己解析 Claude Code 的会话文件。
// 官方账号的用量限额平时用它随回复报的（rate_limit_event）；用户点刷新时和 Claude Code 里的 /usage 一样，
// 用它存的登录凭据问官方的用量接口。
// 这套协议、环境变量和配置目录（CLAUDE_CONFIG_DIR、~/.claude）只有 Claude Code 有。

type claudeAdapter struct{}

func init() { register(claudeAdapter{}) }

func (claudeAdapter) Kind() v1.AgentAdapter { return v1.AgentAdapter_AGENT_ADAPTER_CLAUDE_CODE }

func (claudeAdapter) Name() string { return "Claude Code" }

func (claudeAdapter) Command() string { return "claude" }

// TerminalCommand 登录在 Claude Code 自己的界面里做（没登录时它会让你登录，登录过的输入 /login）；
// 安装用官方文档里的命令（Windows 上默认 shell 是 PowerShell），更新用它自己的 claude update。
func (claudeAdapter) TerminalCommand(action v1.AgentTerminalAction) (string, bool) {
	switch action {
	case v1.AgentTerminalAction_AGENT_TERMINAL_ACTION_LOGIN:
		return "claude", true
	case v1.AgentTerminalAction_AGENT_TERMINAL_ACTION_INSTALL:
		if runtime.GOOS == "windows" {
			return "irm https://claude.ai/install.ps1 | iex", true
		}
		return "curl -fsSL https://claude.ai/install.sh | bash", true
	case v1.AgentTerminalAction_AGENT_TERMINAL_ACTION_UPDATE:
		return "claude update", true
	}
	return "", false
}

func (claudeAdapter) Capabilities() *v1.AgentCapabilities {
	return &v1.AgentCapabilities{
		Resume: true, Fork: true, RewindConversation: true, RewindFiles: true, LineMentions: true, Steer: true, Images: true,
		ContextLimit: true, OutputLimit: true,
		ContextUsage: true, Subagents: true, Hooks: true, Suggestions: true, Budget: true, Limits: true,
		OutputStyles: true, SwitchMode: true, Skills: true, Mcp: true,
		TerminalActions: []v1.AgentTerminalAction{
			v1.AgentTerminalAction_AGENT_TERMINAL_ACTION_LOGIN, v1.AgentTerminalAction_AGENT_TERMINAL_ACTION_INSTALL, v1.AgentTerminalAction_AGENT_TERMINAL_ACTION_UPDATE,
		},
		Protocols:  []v1.AgentApiProtocol{v1.AgentApiProtocol_AGENT_API_PROTOCOL_ANTHROPIC},
		ServiceUrl: "https://api.anthropic.com",
		Modes:      claudeModeChoices,
	}
}

// claudeModeChoices 能选的权限模式，按 Claude Code 自己界面上的顺序；跳过权限确认要先确认。
var claudeModeChoices = []*v1.AgentModeChoice{
	{Id: "auto", Options: &v1.AgentOptions{PermissionMode: v1.AgentPermissionMode_AGENT_PERMISSION_MODE_AUTO}},
	{Id: "default", Options: &v1.AgentOptions{PermissionMode: v1.AgentPermissionMode_AGENT_PERMISSION_MODE_DEFAULT}},
	{Id: "acceptEdits", Options: &v1.AgentOptions{PermissionMode: v1.AgentPermissionMode_AGENT_PERMISSION_MODE_ACCEPT_EDITS}},
	{Id: "plan", Options: &v1.AgentOptions{PermissionMode: v1.AgentPermissionMode_AGENT_PERMISSION_MODE_PLAN}},
	{Id: "bypassPermissions", Options: &v1.AgentOptions{PermissionMode: v1.AgentPermissionMode_AGENT_PERMISSION_MODE_BYPASS}, Danger: true},
}

// claudeModes 权限模式在命令行和控制请求里的写法。
var claudeModes = map[v1.AgentPermissionMode]string{
	v1.AgentPermissionMode_AGENT_PERMISSION_MODE_DEFAULT:      "default",
	v1.AgentPermissionMode_AGENT_PERMISSION_MODE_ACCEPT_EDITS: "acceptEdits",
	v1.AgentPermissionMode_AGENT_PERMISSION_MODE_PLAN:         "plan",
	v1.AgentPermissionMode_AGENT_PERMISSION_MODE_AUTO:         "auto",
	v1.AgentPermissionMode_AGENT_PERMISSION_MODE_BYPASS:       "bypassPermissions",
}

var claudeHookEvents = map[v1.AgentHookEvent]string{
	v1.AgentHookEvent_AGENT_HOOK_EVENT_PRE_TOOL_USE:       "PreToolUse",
	v1.AgentHookEvent_AGENT_HOOK_EVENT_POST_TOOL_USE:      "PostToolUse",
	v1.AgentHookEvent_AGENT_HOOK_EVENT_USER_PROMPT_SUBMIT: "UserPromptSubmit",
	v1.AgentHookEvent_AGENT_HOOK_EVENT_STOP:               "Stop",
	v1.AgentHookEvent_AGENT_HOOK_EVENT_SUBAGENT_STOP:      "SubagentStop",
	v1.AgentHookEvent_AGENT_HOOK_EVENT_PERMISSION_REQUEST: "PermissionRequest",
	v1.AgentHookEvent_AGENT_HOOK_EVENT_PRE_COMPACT:        "PreCompact",
	v1.AgentHookEvent_AGENT_HOOK_EVENT_SESSION_START:      "SessionStart",
	v1.AgentHookEvent_AGENT_HOOK_EVENT_SESSION_END:        "SessionEnd",
	v1.AgentHookEvent_AGENT_HOOK_EVENT_NOTIFICATION:       "Notification",
}

func (claudeAdapter) Start(ctx context.Context, l Launch, h Handler) (Session, error) {
	c, err := startClaude(ctx, l, h)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// Check 检测：初始化的回复，加上哪些模型能开 Ultracode；用订阅登录的再带上用量限额（读不到不算检测失败）。
func (claudeAdapter) Check(ctx context.Context, l Launch) (*v1.AgentCheck, error) {
	l.Resume, l.ForkFrom, l.ResumeAt = "", "", ""
	c, err := startClaude(ctx, l, discard{})
	if err != nil {
		return nil, err
	}
	defer c.Close()
	c.checkUltracode(ctx)
	if l.Provider == nil && c.check.Plan != "" {
		if limits, err := claudeLimits(ctx, l.Process.Sandbox); err == nil {
			c.check.Limits = limits
		}
	}
	return c.check, nil
}

// AccountLimits Claude Code 登录的账户的套餐和用量限额：Momoko 直接读，不用启动它。
func (claudeAdapter) AccountLimits(ctx context.Context, l Launch) (*v1.AgentLimits, error) {
	if l.Provider != nil {
		return nil, ErrUnsupported
	}
	return claudeLimits(ctx, l.Process.Sandbox)
}

// claudeConn 一个跑着的 Claude Code。
type claudeConn struct {
	h    Handler
	proc *agentproc.Process
	// cwd 会话的工作目录（会话文件按它放）
	cwd string

	writeMu sync.Mutex

	mu sync.Mutex
	id string
	// launch 启动时给的；里面的 Options 中途换了就跟着换，一直是在用的选项
	launch Launch
	// reported 已经告诉 Handler 的会话 id（接着的会话一开始就是它；新会话、复刻等 Claude 报了才告诉）
	reported string
	pending  map[string]chan claudeReply
	// 等回应的 can_use_tool：请求 id → 内容
	asks map[string]claudeAsk
	conv *claudeConv
	// 正在流式输出的 Agent 消息
	streaming string
	// plan 登录的套餐（初始化时报的）；windows 随回复报过的各个限额窗口（按 claudeWindows 的键）
	plan    string
	windows map[string]*v1.AgentLimitWindow
	// 主对话最近一次请求的模型和它报的 token 数（上下文现在有多大）
	lastModel string
	lastSize  int64

	check *v1.AgentCheck
}

type claudeAsk struct {
	tool        string
	input       map[string]json.RawMessage
	suggestions json.RawMessage
}

type claudeTool struct {
	name   string
	parent string
	// call 这次工具调用现在完整的样子（不是派子 Agent 的）：结果、转到后台、结束都在它上面改
	call *v1.AgentToolCall
}

type claudeReply struct {
	ok       bool
	error    string
	response json.RawMessage
}

type claudeRequest map[string]any

func startClaude(ctx context.Context, l Launch, h Handler) (*claudeConn, error) {
	c := &claudeConn{h: h, cwd: l.Process.Dir, launch: l, pending: map[string]chan claudeReply{}, asks: map[string]claudeAsk{}, conv: newClaudeConv(),
		windows: map[string]*v1.AgentLimitWindow{}}
	cfg, err := c.config(l)
	if err != nil {
		return nil, err
	}
	proc, err := agentproc.Start(cfg)
	if err != nil {
		return nil, err
	}
	c.proc = proc
	go c.read()
	init := claudeRequest{"subtype": "initialize", "hooks": nil, "promptSuggestions": true, "agentProgressSummaries": true, "forwardSubagentText": true}
	var r claudeInit
	if err := c.control(ctx, init, &r); err != nil {
		c.Close()
		return nil, err
	}
	c.check = r.check()
	c.mu.Lock()
	c.plan = c.check.Plan
	c.mu.Unlock()
	h.Live(func(s *v1.AgentLiveState) {
		s.Models = c.check.Models
		s.Commands = c.check.Commands
	})
	return c, nil
}

// claudeTuning 选项里的模型、推理强度按账号换成交给 Claude Code 的值，和跟着它们走的环境变量（启动时定死，中途改不了）。
type claudeTuning struct {
	// model、effort 为空时用 Claude Code 自己的设置
	model, effort string
	env           map[string]string
}

// claudeTune 第三方接口没选模型时用它的主模型，推理等级换成模型目录里设的值（设成空就关掉思考）；
// 最长上下文和最长输出看第三方接口的模型目录，或者官方账号的模型长度设置。
func claudeTune(l Launch) claudeTuning {
	t := claudeTuning{model: l.Options.GetModel(), effort: l.Options.GetEffort(), env: map[string]string{}}
	if p := l.Provider; p != nil {
		if t.model == "" {
			t.model = p.Model
		}
		var set bool
		if t.effort, set = p.Effort(t.model, t.effort); set && t.effort == "" {
			t.env["MAX_THINKING_TOKENS"] = "0"
		}
	}
	window, output := l.ModelLimit(t.model)
	if window > 0 {
		t.env["CLAUDE_CODE_MAX_CONTEXT_TOKENS"] = strconv.FormatInt(window, 10)
	}
	if output > 0 {
		t.env["CLAUDE_CODE_MAX_OUTPUT_TOKENS"] = strconv.FormatInt(output, 10)
	}
	return t
}

// config 照 Agent SDK 拼命令行。
func (c *claudeConn) config(l Launch) (agentproc.Config, error) {
	cfg := l.Process
	args := append([]string{}, cfg.Args...)
	args = append(args, "--output-format", "stream-json", "--verbose", "--input-format", "stream-json",
		"--permission-prompt-tool=stdio", "--include-partial-messages", "--include-hook-events", "--replay-user-messages")
	o := l.Options
	if mode := claudeModes[o.GetPermissionMode()]; mode != "" {
		args = append(args, "--permission-mode="+mode)
	}
	tuning := claudeTune(l)
	if tuning.model != "" {
		args = append(args, "--model="+tuning.model)
	}
	if tuning.effort != "" {
		args = append(args, "--effort="+tuning.effort)
	}
	if l.Budget > 0 {
		args = append(args, "--max-budget-usd="+strconv.FormatFloat(l.Budget, 'f', -1, 64))
	}
	switch {
	case l.ForkFrom != "":
		args = append(args, "--resume="+l.ForkFrom, "--fork-session")
		c.id = ""
	case l.Resume != "":
		args = append(args, "--resume="+l.Resume)
		c.id, c.reported = l.Resume, l.Resume
	default:
		c.id = uuid.NewString()
		args = append(args, "--session-id="+c.id)
	}
	if l.ResumeAt != "" {
		args = append(args, "--resume-session-at="+l.ResumeAt)
	}
	if l.Ephemeral {
		args = append(args, "--no-session-persistence")
	}
	if len(l.Servers) > 0 {
		raw, err := json.Marshal(map[string]any{"mcpServers": claudeServers(l.Servers)})
		if err != nil {
			return cfg, err
		}
		args = append(args, "--mcp-config", string(raw))
	}
	settings := map[string]any{}
	if o.GetOutputStyle() != "" {
		settings["outputStyle"] = o.GetOutputStyle()
	}
	if hooks := claudeHooks(l.Hooks); len(hooks) > 0 {
		settings["hooks"] = hooks
	}
	if o.GetUltracode() {
		settings["ultracode"] = true
	}
	if len(settings) > 0 {
		raw, err := json.Marshal(settings)
		if err != nil {
			return cfg, err
		}
		args = append(args, "--settings", string(raw))
	}
	for _, s := range l.Skills {
		args = append(args, "--plugin-dir="+s.Plugin)
	}
	cfg.Args = args
	env := map[string]string{"CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING": "true"}
	for k, v := range cfg.Env {
		env[k] = v
	}
	for k, v := range tuning.env {
		env[k] = v
	}
	if p := l.Provider; p != nil {
		env["ANTHROPIC_BASE_URL"] = p.URL
		env["ANTHROPIC_AUTH_TOKEN"] = p.Key
		env["ANTHROPIC_API_KEY"] = ""
		if p.FastModel != "" {
			env["ANTHROPIC_DEFAULT_HAIKU_MODEL"] = p.FastModel
		}
	}
	cfg.Env = env
	return cfg, nil
}

func claudeServers(servers []Server) map[string]any {
	out := map[string]any{}
	for _, s := range servers {
		switch s.Transport {
		case v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_STDIO:
			out[s.Name] = map[string]any{"type": "stdio", "command": s.Command, "args": s.Args, "env": s.Env}
		case v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_HTTP:
			out[s.Name] = map[string]any{"type": "http", "url": s.URL, "headers": s.Headers}
		}
	}
	return out
}

func claudeHooks(hooks []*v1.AgentHook) map[string]any {
	out := map[string][]any{}
	for _, h := range hooks {
		event := claudeHookEvents[h.Event]
		if event == "" {
			continue
		}
		cmd := map[string]any{"type": "command", "command": h.Command}
		if h.Timeout > 0 {
			cmd["timeout"] = h.Timeout
		}
		out[event] = append(out[event], map[string]any{"matcher": h.Matcher, "hooks": []any{cmd}})
	}
	res := map[string]any{}
	for k, v := range out {
		res[k] = v
	}
	return res
}

// claudeInit 初始化的回复里 Momoko 用到的部分。
type claudeInit struct {
	Commands []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"commands"`
	Models []struct {
		Value                 string   `json:"value"`
		ResolvedModel         string   `json:"resolvedModel"`
		DisplayName           string   `json:"displayName"`
		SupportedEffortLevels []string `json:"supportedEffortLevels"`
	} `json:"models"`
	OutputStyles []string `json:"available_output_styles"`
	Account      struct {
		Email            string `json:"email"`
		Organization     string `json:"organization"`
		SubscriptionType string `json:"subscriptionType"`
		TokenSource      string `json:"tokenSource"`
		APIKeySource     string `json:"apiKeySource"`
	} `json:"account"`
	Version string `json:"claude_code_version"`
}

func (r claudeInit) check() *v1.AgentCheck {
	c := &v1.AgentCheck{CheckedAt: timestamppb.Now(), Version: r.Version, OutputStyles: r.OutputStyles, Resume: true, Images: true,
		Identity: r.Account.Email, Organization: r.Account.Organization, Plan: r.Account.SubscriptionType,
		LoginState: v1.AgentLoginState_AGENT_LOGIN_STATE_LOGGED_OUT}
	if r.Account.Email != "" || known(r.Account.TokenSource) || known(r.Account.APIKeySource) {
		c.LoginState = v1.AgentLoginState_AGENT_LOGIN_STATE_LOGGED_IN
	}
	if c.Identity == "" && known(r.Account.APIKeySource) {
		c.Identity = r.Account.APIKeySource
	}
	for _, m := range r.Models {
		c.Models = append(c.Models, &v1.AgentModel{Id: m.Value, Name: m.DisplayName, Efforts: m.SupportedEffortLevels, Resolved: m.ResolvedModel})
	}
	c.Commands = r.commands()
	return c
}

// claudeUltracodeEffort 能开 Ultracode 的模型都有这一档推理强度（Claude Code 按它判断模型支不支持）
const claudeUltracodeEffort = "xhigh"

// checkUltracode 在检测结果里标出能开 Ultracode 的模型。模型列表里没有这一项，只能问当前模型（get_settings 的
// ultracodeAvailable：模型支持，并且这台服务器、这个账号能用工作流），所以换到一个支持的模型问一次，答案对支持的模型都一样。
// 旧版本答不了，当作不能开。
func (c *claudeConn) checkUltracode(ctx context.Context) {
	var models []*v1.AgentModel
	for _, m := range c.check.Models {
		if slices.Contains(m.Efforts, claudeUltracodeEffort) {
			models = append(models, m)
		}
	}
	for _, m := range models {
		if c.control(ctx, claudeRequest{"subtype": "set_model", "model": m.Id}, nil) != nil {
			continue
		}
		var r struct {
			Applied struct {
				Available bool `json:"ultracodeAvailable"`
			} `json:"applied"`
		}
		if c.control(ctx, claudeRequest{"subtype": "get_settings"}, &r) != nil {
			return
		}
		for _, m := range models {
			m.Ultracode = r.Applied.Available
		}
		return
	}
}

func known(source string) bool { return source != "" && source != "none" }

func (r claudeInit) commands() []*v1.AgentCommand {
	out := make([]*v1.AgentCommand, 0, len(r.Commands))
	for _, c := range r.Commands {
		out = append(out, &v1.AgentCommand{Name: "/" + strings.TrimPrefix(c.Name, "/"), Description: c.Description})
	}
	return out
}

// —— 收发 ——

func (c *claudeConn) write(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = c.proc.Stdin().Write(append(raw, '\n'))
	return err
}

// control 发一个控制请求，等回复；out 不为空时解回复里的 response。
func (c *claudeConn) control(ctx context.Context, req claudeRequest, out any) error {
	id := "req_" + uuid.NewString()
	ch := make(chan claudeReply, 1)
	c.mu.Lock()
	c.pending[id] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()
	if err := c.write(map[string]any{"type": "control_request", "request_id": id, "request": req}); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.proc.Done():
		return c.exitError()
	case r := <-ch:
		if !r.ok {
			return errors.New("Claude Code：" + r.error)
		}
		if out == nil || len(r.response) == 0 {
			return nil
		}
		return json.Unmarshal(r.response, out)
	}
}

func (c *claudeConn) exitError() error {
	if msg := strings.TrimSpace(c.proc.LastError()); msg != "" {
		return errors.New("Claude Code 退出了：" + msg)
	}
	return errors.New("Claude Code 退出了")
}

// read 一行一条读 Claude Code 的输出，直到它退出；太长的一行跳过，接着读（不能停下：停了它写不出来就卡住了）。
func (c *claudeConn) read() {
	r := ndjson.NewReader(c.proc.Stdout())
	for {
		line, over, err := r.Next()
		var m claudeMessage
		if !over && json.Unmarshal(line, &m) == nil {
			c.handle(&m)
		}
		if err != nil {
			return
		}
	}
}

// claudeMessage 标准输出上的一行（只解 Momoko 用到的字段）。
type claudeMessage struct {
	Type            string          `json:"type"`
	Subtype         string          `json:"subtype"`
	UUID            string          `json:"uuid"`
	SessionID       string          `json:"session_id"`
	ParentToolUseID string          `json:"parent_tool_use_id"`
	RequestID       string          `json:"request_id"`
	Request         json.RawMessage `json:"request"`
	Response        json.RawMessage `json:"response"`
	Message         struct {
		ID      string            `json:"id"`
		Model   string            `json:"model"`
		Content []json.RawMessage `json:"content"`
		Usage   *claudeTokens     `json:"usage"`
	} `json:"message"`
	Event json.RawMessage `json:"event"`
	// ToolUseResult 工具结果消息里 Claude Code 另给的结构化结果
	ToolUseResult json.RawMessage `json:"tool_use_result"`
	// result
	IsError    bool         `json:"is_error"`
	Result     string       `json:"result"`
	Errors     []string     `json:"errors"`
	DurationMs int64        `json:"duration_ms"`
	APIMs      int64        `json:"duration_api_ms"`
	TotalCost  float64      `json:"total_cost_usd"`
	Terminal   string       `json:"terminal_reason"`
	Usage      claudeTokens `json:"usage"`
	// ModelUsage 这个会话到现在各模型一共用的 token（Claude Code 记的累计数）和模型的上下文窗口
	ModelUsage map[string]struct {
		Input         int64 `json:"inputTokens"`
		Output        int64 `json:"outputTokens"`
		CacheRead     int64 `json:"cacheReadInputTokens"`
		CacheWrite    int64 `json:"cacheCreationInputTokens"`
		ContextWindow int64 `json:"contextWindow"`
	} `json:"modelUsage"`
	// rate_limit_event 的限额读数
	RateLimit json.RawMessage `json:"rate_limit_info"`
	// system
	Commands    json.RawMessage `json:"commands"`
	TaskID      string          `json:"task_id"`
	ToolUseID   string          `json:"tool_use_id"`
	Description string          `json:"description"`
	SubagentTyp string          `json:"subagent_type"`
	Status      string          `json:"status"`
	Summary     string          `json:"summary"`
	// OutputFile 后台任务结束时 Claude Code 给的输出文件
	OutputFile string `json:"output_file"`
	HookID     string `json:"hook_id"`
	HookName   string `json:"hook_name"`
	HookEvent  string `json:"hook_event"`
	ExitCode   int32  `json:"exit_code"`
	Outcome    string `json:"outcome"`
	Output     string `json:"output"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	Suggestion string `json:"suggestion"`
}

func (c *claudeConn) handle(m *claudeMessage) {
	switch m.Type {
	case "control_response":
		c.reply(m.Response)
	case "control_request":
		c.request(m.RequestID, m.Request)
	case "control_cancel_request":
		c.mu.Lock()
		delete(c.asks, m.RequestID)
		c.mu.Unlock()
		c.h.Withdraw(m.RequestID)
	case "system":
		c.system(m)
	case "stream_event":
		c.stream(m)
	case "assistant":
		c.assistant(m)
	case "user":
		c.toolResults(m)
	case "result":
		c.result(m)
	case "rate_limit_event":
		c.rateLimit(m.RateLimit)
	case "prompt_suggestion":
		c.h.Live(func(s *v1.AgentLiveState) { s.Suggestion = m.Suggestion })
	}
}

func (c *claudeConn) reply(raw json.RawMessage) {
	var r struct {
		Subtype   string          `json:"subtype"`
		RequestID string          `json:"request_id"`
		Response  json.RawMessage `json:"response"`
		Error     string          `json:"error"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return
	}
	c.mu.Lock()
	ch := c.pending[r.RequestID]
	c.mu.Unlock()
	if ch != nil {
		ch <- claudeReply{ok: r.Subtype == "success", error: r.Error, response: r.Response}
	}
}

func (c *claudeConn) system(m *claudeMessage) {
	switch m.Subtype {
	case "init":
		c.mu.Lock()
		changed := m.SessionID != "" && m.SessionID != c.reported
		if changed {
			c.id, c.reported = m.SessionID, m.SessionID
		}
		c.mu.Unlock()
		if changed {
			c.h.SessionID(m.SessionID)
		}
	case "commands_changed":
		var list []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		}
		if json.Unmarshal(m.Commands, &list) != nil {
			return
		}
		cmds := make([]*v1.AgentCommand, 0, len(list))
		for _, x := range list {
			cmds = append(cmds, &v1.AgentCommand{Name: "/" + strings.TrimPrefix(x.Name, "/"), Description: x.Description})
		}
		c.h.Live(func(s *v1.AgentLiveState) { s.Commands = cmds })
	case "task_started", "task_progress", "task_notification":
		c.task(m)
	case "hook_started", "hook_response":
		c.hook(m)
	case "compact_boundary":
		c.h.Event(&v1.AgentEvent{Body: &v1.AgentEvent_Notice{Notice: &v1.AgentNotice{Kind: v1.AgentNoticeKind_AGENT_NOTICE_KIND_COMPACTED}}})
	}
}

// task 子 Agent 和后台任务的进展。
func (c *claudeConn) task(m *claudeMessage) {
	c.mu.Lock()
	tool := c.conv.tools[m.ToolUseID]
	c.mu.Unlock()
	if !claudeSpawns(tool.name) {
		// 转到后台的命令：在这次调用完整的那份上改状态（结束时 Claude Code 给的输出文件、概要一起带上）
		if m.Subtype != "task_started" && m.Subtype != "task_notification" {
			return
		}
		c.mu.Lock()
		call := c.conv.tool(m.ToolUseID, func(t *v1.AgentToolCall) {
			t.TaskId = m.TaskID
			if m.Subtype == "task_started" {
				t.Status = v1.AgentToolStatus_AGENT_TOOL_STATUS_BACKGROUND
				return
			}
			t.Status = claudeTaskStatus(m.Status)
			if m.OutputFile != "" {
				t.OutputFile = m.OutputFile
			}
			if m.Summary != "" {
				t.Output = m.Summary
			}
		})
		c.mu.Unlock()
		c.h.Event(&v1.AgentEvent{Parent: tool.parent, Body: &v1.AgentEvent_Tool{Tool: call}})
		return
	}
	c.mu.Lock()
	run := c.conv.run(m.ToolUseID, func(r *v1.AgentSubagentRun) {
		// 标题用派它时给的；进度消息里的描述是在做什么，不当标题
		if r.Title == "" && m.Subtype == "task_started" {
			r.Title = m.Description
		}
		if r.Definition == "" && m.SubagentTyp != "" {
			r.Definition = m.SubagentTyp
		}
		if m.TaskID != "" {
			r.TaskId = m.TaskID
		}
		switch m.Subtype {
		case "task_started":
			r.Status = v1.AgentSubagentStatus_AGENT_SUBAGENT_STATUS_RUNNING
		case "task_progress":
			r.Status, r.Progress = v1.AgentSubagentStatus_AGENT_SUBAGENT_STATUS_RUNNING, m.Summary
		case "task_notification":
			r.Progress = ""
			switch claudeTaskStatus(m.Status) {
			case v1.AgentToolStatus_AGENT_TOOL_STATUS_FAILED:
				r.Status = v1.AgentSubagentStatus_AGENT_SUBAGENT_STATUS_FAILED
			case v1.AgentToolStatus_AGENT_TOOL_STATUS_STOPPED:
				r.Status = v1.AgentSubagentStatus_AGENT_SUBAGENT_STATUS_STOPPED
			default:
				r.Status = v1.AgentSubagentStatus_AGENT_SUBAGENT_STATUS_COMPLETED
			}
		}
	})
	c.mu.Unlock()
	c.h.Event(&v1.AgentEvent{Parent: tool.parent, Body: &v1.AgentEvent_Subagent{Subagent: run}})
}

func claudeTaskStatus(s string) v1.AgentToolStatus {
	switch s {
	case "failed":
		return v1.AgentToolStatus_AGENT_TOOL_STATUS_FAILED
	case "stopped":
		return v1.AgentToolStatus_AGENT_TOOL_STATUS_STOPPED
	default:
		return v1.AgentToolStatus_AGENT_TOOL_STATUS_COMPLETED
	}
}

// claudeSpawns 这个工具是派子 Agent。
func claudeSpawns(name string) bool { return name == "Task" || name == "Agent" }

func (c *claudeConn) hook(m *claudeMessage) {
	run := &v1.AgentHookRun{Id: m.HookID, Name: m.HookName, Status: v1.AgentHookStatus_AGENT_HOOK_STATUS_RUNNING}
	for event, name := range claudeHookEvents {
		if name == m.HookEvent {
			run.Event = event
		}
	}
	if m.Subtype == "hook_response" {
		run.ExitCode = m.ExitCode
		run.Output = strings.TrimSpace(strings.Join(nonEmpty(m.Output, m.Stdout, m.Stderr), "\n"))
		switch {
		case m.Outcome == "success" && m.ExitCode == 0:
			run.Status = v1.AgentHookStatus_AGENT_HOOK_STATUS_PASSED
		case m.ExitCode == 2:
			// 退出码 2：钩子拦下了这一步
			run.Status = v1.AgentHookStatus_AGENT_HOOK_STATUS_BLOCKED
		default:
			run.Status = v1.AgentHookStatus_AGENT_HOOK_STATUS_FAILED
		}
	}
	c.h.Event(&v1.AgentEvent{Body: &v1.AgentEvent_Hook{Hook: run}})
}

func nonEmpty(values ...string) []string {
	out := values[:0]
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}

// stream 文字流：内容块按 Agent 消息 id 和序号认，和之后完整的那条消息对得上。
func (c *claudeConn) stream(m *claudeMessage) {
	var ev struct {
		Type    string `json:"type"`
		Index   int    `json:"index"`
		Message struct {
			ID string `json:"id"`
		} `json:"message"`
		Delta struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
		} `json:"delta"`
	}
	if json.Unmarshal(m.Event, &ev) != nil {
		return
	}
	switch ev.Type {
	case "message_start":
		c.mu.Lock()
		c.streaming = ev.Message.ID
		c.mu.Unlock()
	case "content_block_delta":
		c.mu.Lock()
		item := blockID(c.streaming, ev.Index)
		c.mu.Unlock()
		switch ev.Delta.Type {
		case "text_delta":
			c.h.Delta(&v1.AgentDelta{ItemId: item, Parent: m.ParentToolUseID, Kind: v1.AgentDeltaKind_AGENT_DELTA_KIND_TEXT, Text: ev.Delta.Text})
		case "thinking_delta":
			c.h.Delta(&v1.AgentDelta{ItemId: item, Parent: m.ParentToolUseID, Kind: v1.AgentDeltaKind_AGENT_DELTA_KIND_THOUGHT, Text: ev.Delta.Thinking})
		}
	}
}

func blockID(message string, index int) string { return message + "#" + strconv.Itoa(index) }

// claudeConv 把 Claude Code 的消息换成事件（正在跑的会话和从会话文件里读的记录共用）：
// 记着每条 Agent 消息已经出了几个内容块（内容块的 id 是 消息 id#序号，和流式输出对得上）、每个工具调用是什么、属于哪个子 Agent，
// 以及主对话里最后一条 Agent 消息的 uuid（退回、复刻时从它接着：--resume-session-at）。
type claudeConv struct {
	blocks map[string]int
	tools  map[string]claudeTool
	// runs 子 Agent（按派它的那次工具调用的 id）：状态、进度变了时带着标题、用的定义一起发
	runs map[string]*v1.AgentSubagentRun
	last string
}

func newClaudeConv() *claudeConv {
	return &claudeConv{blocks: map[string]int{}, tools: map[string]claudeTool{}, runs: map[string]*v1.AgentSubagentRun{}}
}

// tool 工具调用的一次更新（结果、转到后台、结束）：在记着的完整那份上改，发出去的是改完的副本。
// 同一条目的事件每次都是完整的，页面显示最新的那次。
func (v *claudeConv) tool(id string, update func(*v1.AgentToolCall)) *v1.AgentToolCall {
	tool := v.tools[id]
	if tool.call == nil {
		tool.call = &v1.AgentToolCall{Id: id, Name: tool.name}
	}
	update(tool.call)
	v.tools[id] = tool
	return proto.Clone(tool.call).(*v1.AgentToolCall)
}

// run 子 Agent 的一次更新：在记着的那份上改，发出去的是改完的副本。
func (v *claudeConv) run(id string, update func(*v1.AgentSubagentRun)) *v1.AgentSubagentRun {
	r := v.runs[id]
	if r == nil {
		r = &v1.AgentSubagentRun{Id: id}
		v.runs[id] = r
	}
	update(r)
	return proto.Clone(r).(*v1.AgentSubagentRun)
}

// assistant 一条完整的 Agent 消息（会话文件里一个内容块一行，同一条消息的 id 一样）。
func (v *claudeConv) assistant(uuid, parent, messageID string, content []json.RawMessage) []*v1.AgentEvent {
	if parent == "" {
		v.last = uuid
	}
	var out []*v1.AgentEvent
	for _, raw := range content {
		var b struct {
			Type     string                     `json:"type"`
			Text     string                     `json:"text"`
			Thinking string                     `json:"thinking"`
			ID       string                     `json:"id"`
			Name     string                     `json:"name"`
			Input    map[string]json.RawMessage `json:"input"`
		}
		if json.Unmarshal(raw, &b) != nil {
			continue
		}
		index := v.blocks[messageID]
		v.blocks[messageID] = index + 1
		item := blockID(messageID, index)
		switch b.Type {
		// 退回对话、复刻时接到的位置是这条 Agent 消息的 uuid
		case "text":
			out = append(out, &v1.AgentEvent{Parent: parent, Ref: uuid, Body: &v1.AgentEvent_Text{Text: &v1.AgentText{Id: item, Text: b.Text}}})
		case "thinking":
			out = append(out, &v1.AgentEvent{Parent: parent, Ref: uuid, Body: &v1.AgentEvent_Thought{Thought: &v1.AgentText{Id: item, Text: b.Thinking}}})
		case "tool_use":
			v.tools[b.ID] = claudeTool{name: b.Name, parent: parent}
			if e := claudeToolUse(parent, uuid, b.ID, b.Name, b.Input); e != nil {
				if t := e.GetTool(); t != nil {
					// 调用本身定下这次调用是什么：整份换成它
					e.Body = &v1.AgentEvent_Tool{Tool: v.tool(b.ID, func(c *v1.AgentToolCall) { proto.Reset(c); proto.Merge(c, t) })}
				}
				if s := e.GetSubagent(); s != nil {
					e.Body = &v1.AgentEvent_Subagent{Subagent: v.run(s.Id, func(r *v1.AgentSubagentRun) {
						r.Title, r.Definition, r.Status = s.Title, s.Definition, s.Status
					})}
				}
				out = append(out, e)
			}
		}
	}
	return out
}

func str(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

// claudeToolUse 一次工具调用的事件；批准和提问走请求，不单独成一项。
func claudeToolUse(parent, ref, id, name string, input map[string]json.RawMessage) *v1.AgentEvent {
	switch {
	case name == "AskUserQuestion" || name == "ExitPlanMode":
		return nil
	case claudeSpawns(name):
		return &v1.AgentEvent{Parent: parent, Ref: ref, Body: &v1.AgentEvent_Subagent{Subagent: &v1.AgentSubagentRun{
			Id: id, Title: str(input["description"]), Definition: str(input["subagent_type"]), Status: v1.AgentSubagentStatus_AGENT_SUBAGENT_STATUS_RUNNING,
		}}}
	case name == "TodoWrite":
		var todos []struct {
			Content string `json:"content"`
			Status  string `json:"status"`
		}
		_ = json.Unmarshal(input["todos"], &todos)
		plan := &v1.AgentPlan{Id: id}
		for _, t := range todos {
			plan.Steps = append(plan.Steps, &v1.AgentPlanStep{Text: t.Content, Status: planStatus(t.Status)})
		}
		return &v1.AgentEvent{Parent: parent, Ref: ref, Body: &v1.AgentEvent_Plan{Plan: plan}}
	}
	return &v1.AgentEvent{Parent: parent, Ref: ref, Body: &v1.AgentEvent_Tool{Tool: claudeToolCall(id, name, input)}}
}

func planStatus(s string) v1.AgentPlanStepStatus {
	switch s {
	case "completed":
		return v1.AgentPlanStepStatus_AGENT_PLAN_STEP_STATUS_COMPLETED
	case "in_progress", "inProgress":
		return v1.AgentPlanStepStatus_AGENT_PLAN_STEP_STATUS_IN_PROGRESS
	default:
		return v1.AgentPlanStepStatus_AGENT_PLAN_STEP_STATUS_PENDING
	}
}

func claudeToolCall(id, name string, in map[string]json.RawMessage) *v1.AgentToolCall {
	t := &v1.AgentToolCall{Id: id, Name: name, Status: v1.AgentToolStatus_AGENT_TOOL_STATUS_RUNNING, Description: str(in["description"])}
	switch name {
	case "Read":
		t.Kind, t.Paths = v1.AgentToolKind_AGENT_TOOL_KIND_READ, []string{str(in["file_path"])}
	case "Edit", "Write", "MultiEdit", "NotebookEdit":
		t.Kind = v1.AgentToolKind_AGENT_TOOL_KIND_EDIT
		path := str(in["file_path"])
		if path == "" {
			path = str(in["notebook_path"])
		}
		t.Paths = []string{path}
		t.Diff = editDiff(name, in)
	case "Bash":
		t.Kind, t.Command = v1.AgentToolKind_AGENT_TOOL_KIND_COMMAND, str(in["command"])
	case "Grep", "Glob":
		t.Kind, t.Query = v1.AgentToolKind_AGENT_TOOL_KIND_SEARCH, str(in["pattern"])
		if p := str(in["path"]); p != "" {
			t.Paths = []string{p}
		}
	case "WebSearch":
		t.Kind, t.WebAction, t.Query = v1.AgentToolKind_AGENT_TOOL_KIND_WEB, v1.AgentWebAction_AGENT_WEB_ACTION_SEARCH, str(in["query"])
	case "WebFetch":
		t.Kind, t.WebAction, t.Url = v1.AgentToolKind_AGENT_TOOL_KIND_WEB, v1.AgentWebAction_AGENT_WEB_ACTION_OPEN_PAGE, str(in["url"])
	default:
		if strings.HasPrefix(name, "mcp__") {
			t.Kind = v1.AgentToolKind_AGENT_TOOL_KIND_MCP
			t.Name = strings.Replace(strings.TrimPrefix(name, "mcp__"), "__", "/", 1)
		} else {
			t.Kind = v1.AgentToolKind_AGENT_TOOL_KIND_OTHER
		}
	}
	return t
}

// editDiff Edit / Write 的改动写成删除和新增的行（给对话里看，还原文件不靠它）。
func editDiff(name string, in map[string]json.RawMessage) string {
	var b strings.Builder
	lines := func(prefix, text string) {
		for _, l := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
			b.WriteString(prefix + l + "\n")
		}
	}
	switch name {
	case "Edit":
		lines("-", str(in["old_string"]))
		lines("+", str(in["new_string"]))
	case "MultiEdit":
		var edits []struct {
			Old string `json:"old_string"`
			New string `json:"new_string"`
		}
		_ = json.Unmarshal(in["edits"], &edits)
		for _, e := range edits {
			lines("-", e.Old)
			lines("+", e.New)
		}
	case "Write":
		lines("+", str(in["content"]))
	}
	return b.String()
}

// toolResults 工具的结果（在用户消息里）。result 是这条消息里 Claude Code 另给的结构化结果（子 Agent 交回的报告在它的 content 里，
// 内容块里的是包了一层说明的）。
func (v *claudeConv) toolResults(content []json.RawMessage, result json.RawMessage) []*v1.AgentEvent {
	var out []*v1.AgentEvent
	for _, raw := range content {
		var b struct {
			Type      string          `json:"type"`
			ToolUseID string          `json:"tool_use_id"`
			Content   json.RawMessage `json:"content"`
			IsError   bool            `json:"is_error"`
		}
		if json.Unmarshal(raw, &b) != nil || b.Type != "tool_result" {
			continue
		}
		tool, ok := v.tools[b.ToolUseID]
		if !ok || tool.name == "AskUserQuestion" || tool.name == "ExitPlanMode" || tool.name == "TodoWrite" {
			continue
		}
		text := resultText(b.Content)
		if claudeSpawns(tool.name) {
			status := v1.AgentSubagentStatus_AGENT_SUBAGENT_STATUS_COMPLETED
			if b.IsError {
				status = v1.AgentSubagentStatus_AGENT_SUBAGENT_STATUS_FAILED
			}
			var structured struct {
				Content json.RawMessage `json:"content"`
			}
			if json.Unmarshal(result, &structured) == nil && len(structured.Content) > 0 {
				text = resultText(structured.Content)
			}
			run := v.run(b.ToolUseID, func(r *v1.AgentSubagentRun) { r.Status, r.Progress = status, "" })
			out = append(out,
				&v1.AgentEvent{Parent: tool.parent, Body: &v1.AgentEvent_Subagent{Subagent: run}},
				&v1.AgentEvent{Parent: tool.parent, Body: &v1.AgentEvent_Relay{Relay: &v1.AgentRelay{SubagentId: b.ToolUseID, Text: strings.TrimSpace(text)}}})
			continue
		}
		status := v1.AgentToolStatus_AGENT_TOOL_STATUS_COMPLETED
		if b.IsError {
			status = v1.AgentToolStatus_AGENT_TOOL_STATUS_FAILED
		}
		// 转到后台的命令：Claude Code 在结构化结果里给了输出文件
		var bg struct {
			OutputPath string `json:"backgroundOutputPath"`
		}
		_ = json.Unmarshal(result, &bg)
		out = append(out, &v1.AgentEvent{Parent: tool.parent, Body: &v1.AgentEvent_Tool{Tool: v.tool(b.ToolUseID, func(t *v1.AgentToolCall) {
			t.Status, t.Output = status, tail(text, outputKeep)
			if bg.OutputPath != "" {
				t.OutputFile = bg.OutputPath
			}
		})}})
	}
	return out
}

func (c *claudeConn) emit(events []*v1.AgentEvent) {
	for _, e := range events {
		c.h.Event(e)
	}
}

// assistant 正在跑的会话里一条完整的 Agent 消息。
func (c *claudeConn) assistant(m *claudeMessage) {
	c.mu.Lock()
	events := c.conv.assistant(m.UUID, m.ParentToolUseID, m.Message.ID, m.Message.Content)
	// 主对话这次请求报的 token 数就是上下文现在有多大（一轮结束时和窗口一起交出去）
	if u := m.Message.Usage; u != nil && m.ParentToolUseID == "" {
		c.lastModel, c.lastSize = m.Message.Model, u.Input+u.CacheRead+u.CacheWrite+u.Output
	}
	c.mu.Unlock()
	c.emit(events)
}

// toolResults 正在跑的会话里工具的结果。
func (c *claudeConn) toolResults(m *claudeMessage) {
	c.mu.Lock()
	events := c.conv.toolResults(m.Message.Content, m.ToolUseResult)
	c.mu.Unlock()
	c.emit(events)
}

// outputKeep 工具输出最多留多少字节（末尾）。
const outputKeep = 48 << 10

// tail s 的最后 n 个字节以内，从完整的字符开始。
func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	for i := 0; i < utf8.UTFMax && i < len(s); i++ {
		if utf8.RuneStart(s[i]) {
			return s[i:]
		}
	}
	return s
}

// resultText 工具结果的文字：字符串，或者内容块里的文字。
func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(raw, &blocks)
	var b strings.Builder
	for _, x := range blocks {
		if x.Type == "text" {
			b.WriteString(x.Text)
		}
	}
	return b.String()
}

// result 一轮结束。
func (c *claudeConn) result(m *claudeMessage) {
	t := &v1.AgentTurn{Status: v1.AgentTurnStatus_AGENT_TURN_STATUS_COMPLETED, DurationMs: m.DurationMs, ApiDurationMs: m.APIMs, CostUsd: m.TotalCost,
		Usage: m.Usage.proto()}
	switch {
	case m.Subtype == "error_max_budget_usd":
		t.Status = v1.AgentTurnStatus_AGENT_TURN_STATUS_BUDGET
	case strings.HasPrefix(m.Terminal, "aborted"):
		t.Status = v1.AgentTurnStatus_AGENT_TURN_STATUS_INTERRUPTED
	case m.IsError:
		t.Status = v1.AgentTurnStatus_AGENT_TURN_STATUS_FAILED
		t.Error = m.Result
		if t.Error == "" {
			t.Error = strings.Join(m.Errors, "\n")
		}
	}
	c.mu.Lock()
	t.Ref = c.conv.last
	model, size := c.lastModel, c.lastSize
	c.mu.Unlock()
	// 都是这一轮的结果里带的：这个会话一共用的 token，上下文现在多大（主对话最近一次请求）和这个模型的窗口
	if len(m.ModelUsage) > 0 {
		total := &v1.AgentUsage{}
		for _, u := range m.ModelUsage {
			total.Input += u.Input
			total.Output += u.Output
			total.CacheRead += u.CacheRead
			total.CacheWrite += u.CacheWrite
		}
		var level *v1.AgentContextLevel
		if w := m.ModelUsage[model].ContextWindow; w > 0 && size > 0 {
			level = &v1.AgentContextLevel{Used: size, Window: w}
		}
		c.h.Live(func(s *v1.AgentLiveState) {
			s.Usage = total
			if level != nil {
				s.Context = level
			}
		})
	}
	c.h.TurnEnded(t)
}

// claudeTokens 一次请求或一轮报的 token 数。
type claudeTokens struct {
	Input      int64 `json:"input_tokens"`
	Output     int64 `json:"output_tokens"`
	CacheRead  int64 `json:"cache_read_input_tokens"`
	CacheWrite int64 `json:"cache_creation_input_tokens"`
}

func (u claudeTokens) proto() *v1.AgentUsage {
	return &v1.AgentUsage{Input: u.Input, Output: u.Output, CacheRead: u.CacheRead, CacheWrite: u.CacheWrite}
}

// —— 官方账号的用量限额 ——

// claudeWindows 认得的限额窗口：键（rateLimitType 的取值，也是官方用量接口和按窗口读数里的键）、长度（分钟）、
// 只算哪个模型；也是交出去时的顺序。seven_day_overage_included 是 Fable 的每周限额（Claude Code 自己也这么叫它），
// 只在随回复报的读数里有；用量接口把它和别的模型的每周限额一起列在 limits 里（见 claudeUsage）。
var claudeWindows = []struct {
	key     string
	minutes int32
	scope   string
}{
	{"five_hour", 5 * 60, ""},
	{"seven_day", 7 * 24 * 60, ""},
	{"seven_day_opus", 7 * 24 * 60, "Opus"},
	{"seven_day_sonnet", 7 * 24 * 60, "Sonnet"},
	{"seven_day_overage_included", 7 * 24 * 60, "Fable"},
}

// claudeReading 一个窗口的读数：用掉的比例和重置时间（秒）。
type claudeReading struct {
	Utilization *float64 `json:"utilization"`
	ResetsAt    *float64 `json:"resetsAt"`
}

// rateLimit rate_limit_event：Claude Code 读到回复里的限额响应头、有窗口变了就报一次（只有订阅登录的有）。
// rate_limit_info 顶层是现在限着的那个窗口（rateLimitType、utilization、resetsAt），新版本还带各个窗口的读数
// （那个字段不在公开的类型里，按里面的窗口键认）；utilization 是用掉的比例（0–1）。报过的窗口记下来，每次交出全部。
func (c *claudeConn) rateLimit(raw json.RawMessage) {
	var top struct {
		Type string `json:"rateLimitType"`
		claudeReading
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil || json.Unmarshal(raw, &fields) != nil {
		return
	}
	readings := map[string]claudeReading{top.Type: top.claudeReading}
	for _, v := range fields {
		var per map[string]claudeReading
		if json.Unmarshal(v, &per) != nil {
			continue
		}
		for key, r := range per {
			readings[key] = r
		}
	}
	c.mu.Lock()
	changed := false
	for _, w := range claudeWindows {
		r, ok := readings[w.key]
		if !ok || r.Utilization == nil {
			continue
		}
		win := &v1.AgentLimitWindow{Minutes: w.minutes, Scope: w.scope, UsedPercent: *r.Utilization * 100}
		if r.ResetsAt != nil && *r.ResetsAt > 0 {
			win.ResetsAt = timestamppb.New(time.Unix(int64(*r.ResetsAt), 0))
		}
		c.windows[w.key], changed = win, true
	}
	limits := &v1.AgentLimits{Plan: c.plan}
	for _, w := range claudeWindows {
		if win := c.windows[w.key]; win != nil {
			limits.Windows = append(limits.Windows, win)
		}
	}
	c.mu.Unlock()
	if changed {
		c.h.Limits(limits)
	}
}

// —— 发起的请求 ——

func (c *claudeConn) request(id string, raw json.RawMessage) {
	var r struct {
		Subtype     string                     `json:"subtype"`
		ToolName    string                     `json:"tool_name"`
		Input       map[string]json.RawMessage `json:"input"`
		Suggestions json.RawMessage            `json:"permission_suggestions"`
		ToolUseID   string                     `json:"tool_use_id"`
		BlockedPath string                     `json:"blocked_path"`
		Reason      string                     `json:"decision_reason"`
		Description string                     `json:"description"`
	}
	if json.Unmarshal(raw, &r) != nil || r.Subtype != "can_use_tool" {
		_ = c.write(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "error", "request_id": id, "error": "Momoko 不处理这个请求"}})
		return
	}
	c.mu.Lock()
	c.asks[id] = claudeAsk{tool: r.ToolName, input: r.Input, suggestions: r.Suggestions}
	parent := c.conv.tools[r.ToolUseID].parent
	c.mu.Unlock()
	req := &v1.AgentRequest{Id: id, Tool: r.ToolName, Reason: r.Reason}
	switch r.ToolName {
	case "ExitPlanMode":
		req.Kind, req.Plan = v1.AgentRequestKind_AGENT_REQUEST_KIND_PLAN, str(r.Input["plan"])
		req.Decisions = []v1.AgentDecision{v1.AgentDecision_AGENT_DECISION_PLAN_ACCEPT_EDITS, v1.AgentDecision_AGENT_DECISION_PLAN_ASK, v1.AgentDecision_AGENT_DECISION_PLAN_REVISE}
	case "AskUserQuestion":
		req.Kind = v1.AgentRequestKind_AGENT_REQUEST_KIND_QUESTION
		req.Questions = claudeQuestions(r.Input["questions"])
		req.Decisions = []v1.AgentDecision{v1.AgentDecision_AGENT_DECISION_ANSWER, v1.AgentDecision_AGENT_DECISION_SKIP}
	default:
		tool := claudeToolCall(r.ToolUseID, r.ToolName, r.Input)
		req.Command, req.Diff = tool.Command, tool.Diff
		if len(tool.Paths) > 0 {
			req.Path = tool.Paths[0]
		}
		if r.BlockedPath != "" {
			req.Path = r.BlockedPath
		}
		switch tool.Kind {
		case v1.AgentToolKind_AGENT_TOOL_KIND_COMMAND:
			req.Kind = v1.AgentRequestKind_AGENT_REQUEST_KIND_COMMAND
		case v1.AgentToolKind_AGENT_TOOL_KIND_EDIT:
			req.Kind = v1.AgentRequestKind_AGENT_REQUEST_KIND_FILE
		default:
			req.Kind = v1.AgentRequestKind_AGENT_REQUEST_KIND_TOOL
			req.Reason = firstNonEmpty(r.Description, r.Reason)
		}
		req.Decisions = []v1.AgentDecision{v1.AgentDecision_AGENT_DECISION_ALLOW}
		if rule := claudeRule(r.Suggestions); rule != "" {
			req.Rule = rule
			req.Decisions = append(req.Decisions, v1.AgentDecision_AGENT_DECISION_ALLOW_ALWAYS)
		}
		req.Decisions = append(req.Decisions, v1.AgentDecision_AGENT_DECISION_DENY)
	}
	c.h.Request(parent, req)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func claudeQuestions(raw json.RawMessage) []*v1.AgentQuestion {
	var qs []struct {
		Question    string `json:"question"`
		Header      string `json:"header"`
		MultiSelect bool   `json:"multiSelect"`
		Options     []struct {
			Label       string `json:"label"`
			Description string `json:"description"`
		} `json:"options"`
	}
	_ = json.Unmarshal(raw, &qs)
	out := make([]*v1.AgentQuestion, 0, len(qs))
	for _, q := range qs {
		// 回答按问题原文对上
		x := &v1.AgentQuestion{Id: q.Question, Header: q.Header, Text: q.Question, Multiple: q.MultiSelect, Other: true}
		for _, o := range q.Options {
			x.Options = append(x.Options, &v1.AgentQuestionOption{Label: o.Label, Description: o.Description})
		}
		out = append(out, x)
	}
	return out
}

// claudeRule 「总是允许」会加的规则，写成 工具(内容) 给人看。
func claudeRule(raw json.RawMessage) string {
	var updates []struct {
		Type  string `json:"type"`
		Rules []struct {
			ToolName    string `json:"toolName"`
			RuleContent string `json:"ruleContent"`
		} `json:"rules"`
	}
	if json.Unmarshal(raw, &updates) != nil {
		return ""
	}
	var rules []string
	for _, u := range updates {
		for _, r := range u.Rules {
			if r.RuleContent != "" {
				rules = append(rules, r.ToolName+"("+r.RuleContent+")")
			} else {
				rules = append(rules, r.ToolName)
			}
		}
	}
	return strings.Join(rules, "、")
}

// —— Session ——

func (c *claudeConn) ID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.id
}

func (c *claudeConn) Process() *agentproc.Process { return c.proc }
func (c *claudeConn) Done() <-chan struct{}       { return c.proc.Done() }
func (c *claudeConn) Close()                      { c.proc.Kill() }

// Send 写一条用户消息；它在会话文件里的 uuid 就是 in.ID。
func (c *claudeConn) Send(_ context.Context, in Input) (string, error) {
	m, err := c.userMessage(in)
	if err != nil {
		return "", err
	}
	return in.ID, c.write(m)
}

// userMessage 照 Claude 桌面版的写法：上传的图片是图片块；其余文件在文字最前面写成 @"路径"（几行时 @"路径#L起-止"），
// 由 Claude Code 自己去读。
func (c *claudeConn) userMessage(in Input) (map[string]any, error) {
	content := make([]map[string]any, 0, len(in.Files)+1)
	for _, f := range in.Files {
		if !f.Image {
			continue
		}
		b, err := os.ReadFile(f.Path)
		if err != nil {
			return nil, err
		}
		content = append(content, map[string]any{"type": "image", "source": map[string]any{
			"type": "base64", "media_type": http.DetectContentType(b), "data": base64.StdEncoding.EncodeToString(b),
		}})
	}
	if text := claudeText(in); text != "" {
		content = append(content, map[string]any{"type": "text", "text": text})
	}
	return map[string]any{
		"type": "user", "session_id": c.ID(), "uuid": in.ID, "parent_tool_use_id": nil,
		"message": map[string]any{"role": "user", "content": content},
	}, nil
}

// claudeText 消息的文字：引用的文件在最前面，空格隔开，换行后是正文。
func claudeText(in Input) string {
	var mentions []string
	for _, f := range in.Files {
		if !f.Image {
			mentions = append(mentions, claudeMention(f))
		}
	}
	if len(mentions) == 0 {
		return in.Text
	}
	return strings.TrimSuffix(strings.Join(mentions, " ")+"\n"+in.Text, "\n")
}

// Message 这条消息在会话文件里的样子：图片块和文字（引用的文件写在文字最前面）。
func (c *claudeConn) Message(in Input) *v1.AgentUserMessage {
	m := &v1.AgentUserMessage{Id: in.ID, Text: claudeText(in)}
	for _, f := range in.Files {
		if f.Image {
			m.Attachments = append(m.Attachments, f.Attachment())
		}
	}
	return m
}

// claudeMention 引用一个文件：@"路径"，几行时 @"路径#L起-止"。
func claudeMention(f File) string {
	ref := f.Path
	if f.LineFrom > 0 {
		ref += "#L" + strconv.Itoa(int(f.LineFrom)) + "-" + strconv.Itoa(int(f.LineTo))
	}
	return `@"` + ref + `"`
}

// Steer 一轮进行中再写一条用户消息，Claude Code 会把它带进这一轮。
func (c *claudeConn) Steer(_ context.Context, in Input) error {
	m, err := c.userMessage(in)
	if err != nil {
		return err
	}
	return c.write(m)
}

// History 读这个会话记录的一页（Claude Code 边跑边写会话文件，官方 SDK 照样读）。
func (c *claudeConn) History(_ context.Context, before string) (Page, error) {
	id := c.ID()
	if id == "" {
		return Page{}, nil
	}
	return claudeRead(c.cwd, id, before)
}

func (c *claudeConn) Interrupt(ctx context.Context) error {
	return c.control(ctx, claudeRequest{"subtype": "interrupt"}, nil)
}

func (c *claudeConn) Respond(ctx context.Context, id string, r *v1.RespondAgentRequestRequest) error {
	c.mu.Lock()
	ask, ok := c.asks[id]
	delete(c.asks, id)
	c.mu.Unlock()
	if !ok {
		return errors.New("这个请求已经结束了")
	}
	allow := map[string]any{"behavior": "allow", "updatedInput": ask.input}
	deny := func(message string, interrupt bool) map[string]any {
		return map[string]any{"behavior": "deny", "message": message, "interrupt": interrupt}
	}
	var result map[string]any
	switch r.Decision {
	case v1.AgentDecision_AGENT_DECISION_ALLOW:
		result = allow
	case v1.AgentDecision_AGENT_DECISION_ALLOW_ALWAYS:
		result = allow
		result["updatedPermissions"] = ask.suggestions
	case v1.AgentDecision_AGENT_DECISION_PLAN_ACCEPT_EDITS, v1.AgentDecision_AGENT_DECISION_PLAN_ASK:
		mode := v1.AgentPermissionMode_AGENT_PERMISSION_MODE_ACCEPT_EDITS
		if r.Decision == v1.AgentDecision_AGENT_DECISION_PLAN_ASK {
			mode = v1.AgentPermissionMode_AGENT_PERMISSION_MODE_DEFAULT
		}
		if err := c.control(ctx, claudeRequest{"subtype": "set_permission_mode", "mode": claudeModes[mode]}, nil); err != nil {
			result = deny(err.Error(), false)
			break
		}
		result = allow
	case v1.AgentDecision_AGENT_DECISION_PLAN_REVISE:
		result = deny(r.Feedback, false)
	case v1.AgentDecision_AGENT_DECISION_ANSWER:
		answers := map[string]string{}
		for _, a := range r.Answers {
			answers[a.QuestionId] = strings.Join(a.Values, ", ")
		}
		input := map[string]any{}
		for k, v := range ask.input {
			input[k] = v
		}
		input["answers"] = answers
		result = map[string]any{"behavior": "allow", "updatedInput": input}
	case v1.AgentDecision_AGENT_DECISION_SKIP:
		result = deny("用户跳过了这些问题，按你自己的判断继续", false)
	case v1.AgentDecision_AGENT_DECISION_CANCEL:
		result = deny("用户拒绝了，并停下了这一轮", true)
	default:
		result = deny("用户拒绝了", false)
	}
	return c.write(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": id, "response": result}})
}

// claudeNeedsRestart 选项从 old 换成 next 要不要重启：启动时定死的变了（回复风格，关掉思考、模型长度这些环境变量），
// 或者模型改回 Claude Code 自己的设置（中途只能换到它推荐的默认模型，不是设置里的那个）。
func claudeNeedsRestart(old, next Launch) bool {
	was, now := claudeTune(old), claudeTune(next)
	return old.Options.GetOutputStyle() != next.Options.GetOutputStyle() || !maps.Equal(was.env, now.env) ||
		was.model != "" && now.model == ""
}

// SetOptions 中途换模型、权限模式、推理强度，开关 Ultracode，下一次请求就用上；要重启才换得了的返回 ErrRestart，什么都不改。
func (c *claudeConn) SetOptions(ctx context.Context, o *v1.AgentOptions) error {
	c.mu.Lock()
	old := c.launch
	c.mu.Unlock()
	next := old
	next.Options = o
	if claudeNeedsRestart(old, next) {
		return ErrRestart
	}
	was, now := claudeTune(old), claudeTune(next)
	if now.model != "" {
		if err := c.control(ctx, claudeRequest{"subtype": "set_model", "model": now.model}, nil); err != nil {
			return err
		}
	}
	if mode := claudeModes[o.GetPermissionMode()]; mode != "" {
		if err := c.control(ctx, claudeRequest{"subtype": "set_permission_mode", "mode": mode}, nil); err != nil {
			return err
		}
	}
	if was.effort != now.effort || old.Options.GetUltracode() != o.GetUltracode() {
		// 两样要一起交：只换推理强度时 Claude Code 会把 Ultracode 关掉。effortLevel 为 null 是用它自己的设置
		settings := map[string]any{"effortLevel": nil, "ultracode": o.GetUltracode()}
		if now.effort != "" {
			settings["effortLevel"] = now.effort
		}
		if err := c.control(ctx, claudeRequest{"subtype": "apply_flag_settings", "settings": settings}, nil); err != nil {
			return err
		}
	}
	c.mu.Lock()
	c.launch.Options = o
	c.mu.Unlock()
	return nil
}

func (c *claudeConn) RewindFiles(ctx context.Context, messageID string, dry bool) ([]string, error) {
	var r struct {
		CanRewind    bool     `json:"canRewind"`
		Error        string   `json:"error"`
		FilesChanged []string `json:"filesChanged"`
	}
	if err := c.control(ctx, claudeRequest{"subtype": "rewind_files", "user_message_id": messageID, "dry_run": dry}, &r); err != nil {
		return nil, err
	}
	if !r.CanRewind {
		return nil, errors.New("Claude Code 还原不了这一轮的文件：" + r.Error)
	}
	return r.FilesChanged, nil
}

func (c *claudeConn) StopTask(ctx context.Context, taskID string) error {
	return c.control(ctx, claudeRequest{"subtype": "stop_task", "task_id": taskID}, nil)
}

// ContextUsage 上下文明细（和在 Claude Code 里输入 /context 看到的一样）。
func (c *claudeConn) ContextUsage(ctx context.Context) (*v1.AgentContextUsage, error) {
	var r struct {
		Model        string  `json:"model"`
		TotalTokens  int64   `json:"totalTokens"`
		MaxTokens    int64   `json:"maxTokens"`
		RawMaxTokens int64   `json:"rawMaxTokens"`
		Percentage   float64 `json:"percentage"`
		AutoCompact  bool    `json:"isAutoCompactEnabled"`
		Categories   []struct {
			Name     string `json:"name"`
			Tokens   int64  `json:"tokens"`
			Deferred bool   `json:"isDeferred"`
		} `json:"categories"`
		MemoryFiles []struct {
			Path   string `json:"path"`
			Tokens int64  `json:"tokens"`
		} `json:"memoryFiles"`
		McpTools []struct {
			ServerName string `json:"serverName"`
			Tokens     int64  `json:"tokens"`
		} `json:"mcpTools"`
	}
	if err := c.control(ctx, claudeRequest{"subtype": "get_context_usage"}, &r); err != nil {
		return nil, err
	}
	u := &v1.AgentContextUsage{Model: r.Model, Used: r.TotalTokens, Window: r.MaxTokens, RawWindow: r.RawMaxTokens, AutoCompact: r.AutoCompact, Percent: int32(r.Percentage + 0.5)}
	for _, x := range r.Categories {
		u.Categories = append(u.Categories, &v1.AgentContextCategory{Name: x.Name, Tokens: x.Tokens, Deferred: x.Deferred})
	}
	for _, f := range r.MemoryFiles {
		u.MemoryFiles = append(u.MemoryFiles, &v1.AgentContextFile{Path: f.Path, Tokens: f.Tokens})
	}
	servers := map[string]*v1.AgentContextServer{}
	for _, t := range r.McpTools {
		s := servers[t.ServerName]
		if s == nil {
			s = &v1.AgentContextServer{Name: t.ServerName}
			servers[t.ServerName] = s
			u.Servers = append(u.Servers, s)
		}
		s.Tools++
		s.Tokens += t.Tokens
	}
	return u, nil
}

// —— 官方账号的用量限额 ——

// claudeUsageURL Claude Code 里 /usage 读的官方用量接口，claudeOAuthBeta 是问它时带的 beta 头
const (
	claudeUsageURL  = "https://api.anthropic.com/api/oauth/usage"
	claudeOAuthBeta = "oauth-2025-04-20"
)

// claudeLimits 主动读（检测、用户点刷新时）Claude Code 登录的账户的套餐和各窗口用了多少，和在 Claude Code 里输入 /usage
// 看到的一样：拿它存在配置目录里的登录凭据问官方的用量接口（utilization 是百分数）；sandbox 不为空时经沙箱发（和 Agent 走同一个代理）。
func claudeLimits(ctx context.Context, sandbox *agentsandbox.Config) (*v1.AgentLimits, error) {
	token, plan, err := claudeOAuth()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, claudeUsageURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("anthropic-beta", claudeOAuthBeta)
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 30 * time.Second}
	if sandbox != nil {
		client.Transport = agentsandbox.Transport{Config: *sandbox}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("读用量限额失败：%w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("读用量限额失败：%w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("读用量限额失败：%s %s", resp.Status, clip(strings.TrimSpace(string(body)), 300))
	}
	out, err := claudeUsage(body)
	if err != nil {
		return nil, err
	}
	out.Plan = plan
	return out, nil
}

// claudeUsage 用量接口的回复：整个账户的窗口各有一个键；单个模型的每周限额列在 limits 里（kind 是 weekly_scoped，
// 带模型的显示名），同一个模型两处都有时只留一份；开了额外用量的再带上它的花费上限。
func claudeUsage(body []byte) (*v1.AgentLimits, error) {
	var r map[string]json.RawMessage
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("用量限额读不懂：%w", err)
	}
	out := &v1.AgentLimits{}
	add := func(minutes int32, scope string, percent *float64, resetsAt string) {
		if percent == nil || slices.ContainsFunc(out.Windows, func(w *v1.AgentLimitWindow) bool { return w.Minutes == minutes && w.Scope == scope }) {
			return
		}
		w := &v1.AgentLimitWindow{Minutes: minutes, UsedPercent: *percent, Scope: scope}
		if at, err := time.Parse(time.RFC3339Nano, resetsAt); err == nil {
			w.ResetsAt = timestamppb.New(at)
		}
		out.Windows = append(out.Windows, w)
	}
	for _, w := range claudeWindows {
		var win struct {
			Utilization *float64 `json:"utilization"`
			ResetsAt    string   `json:"resets_at"`
		}
		if raw, ok := r[w.key]; ok && json.Unmarshal(raw, &win) == nil {
			add(w.minutes, w.scope, win.Utilization, win.ResetsAt)
		}
	}
	var rows []json.RawMessage
	if raw, ok := r["limits"]; ok {
		_ = json.Unmarshal(raw, &rows)
	}
	for _, raw := range rows {
		var row struct {
			Kind     string   `json:"kind"`
			Percent  *float64 `json:"percent"`
			ResetsAt string   `json:"resets_at"`
			Scope    struct {
				Model struct {
					DisplayName string `json:"display_name"`
				} `json:"model"`
			} `json:"scope"`
		}
		if json.Unmarshal(raw, &row) == nil && row.Kind == "weekly_scoped" && row.Scope.Model.DisplayName != "" {
			add(7*24*60, row.Scope.Model.DisplayName, row.Percent, row.ResetsAt)
		}
	}
	// 额外用量：每月的花费上限（开了才有）。金额的单位接口没说，只交用了百分之多少
	var extra struct {
		Enabled     bool     `json:"is_enabled"`
		Utilization *float64 `json:"utilization"`
	}
	if raw, ok := r["extra_usage"]; ok && json.Unmarshal(raw, &extra) == nil && extra.Enabled {
		out.Amounts = append(out.Amounts, &v1.AgentLimitAmount{Kind: v1.AgentLimitAmountKind_AGENT_LIMIT_AMOUNT_KIND_SPEND, UsedPercent: extra.Utilization})
	}
	return out, nil
}

// clip s 的前 n 个字符，截掉了的末尾加省略号。
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// claudeOAuth Claude Code 存在配置目录里的官方账号登录凭据：访问令牌和套餐。过期了不用（Claude Code 下次请求时自己续）。
func claudeOAuth() (token, plan string, err error) {
	raw, err := os.ReadFile(filepath.Join(claudesdk.ConfigDir(), ".credentials.json"))
	if errors.Is(err, os.ErrNotExist) {
		return "", "", errors.New("没有找到 Claude Code 的官方账号登录")
	}
	if err != nil {
		return "", "", err
	}
	var c struct {
		OAuth *struct {
			AccessToken      string `json:"accessToken"`
			ExpiresAt        int64  `json:"expiresAt"`
			SubscriptionType string `json:"subscriptionType"`
		} `json:"claudeAiOauth"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return "", "", fmt.Errorf("Claude Code 的登录凭据读不懂：%w", err)
	}
	if c.OAuth == nil || c.OAuth.AccessToken == "" {
		return "", "", errors.New("Claude Code 没有用官方账号登录")
	}
	if c.OAuth.ExpiresAt > 0 && time.Now().UnixMilli() >= c.OAuth.ExpiresAt {
		return "", "", errors.New("Claude Code 的登录过期了，用它跑一轮就会续上")
	}
	return c.OAuth.AccessToken, c.OAuth.SubscriptionType, nil
}

// discard 只检测、不开会话时用。
type discard struct{}

func (discard) Event(*v1.AgentEvent)             {}
func (discard) Delta(*v1.AgentDelta)             {}
func (discard) Request(string, *v1.AgentRequest) {}
func (discard) Withdraw(string)                  {}
func (discard) TurnStarted(string)               {}
func (discard) TurnEnded(*v1.AgentTurn)          {}
func (discard) SessionID(string)                 {}
func (discard) Limits(*v1.AgentLimits)           {}
func (discard) Live(func(s *v1.AgentLiveState))  {}

// —— 会话记录（pkg/claudesdk：Go 写的官方 Agent SDK 会话函数，结果和官方一样）——

// claudeHistoryPrompts 读记录一页多少轮（按用户自己发的话算）
const claudeHistoryPrompts = 10

// claudeRead 会话记录的一页：官方 getSessionMessages 读出现在这条对话（大文件只有最后一次压缩之后的），
// 从新到旧按用户发的话分页（官方的 limit / offset 也是在读出的整段上截）；before 是上一页从第几条消息开始。
// 工具结果要接上它的调用、用户消息要知道接在哪条后面，所以从头换成事件，只留这一页的。
func claudeRead(cwd, id, before string) (Page, error) {
	msgs, err := claudesdk.GetSessionMessages(id, claudesdk.GetSessionMessagesOptions{Dir: cwd})
	if err != nil {
		return Page{}, err
	}
	end := len(msgs)
	if before != "" {
		n, err := strconv.Atoi(before)
		if err != nil || n < 0 || n > len(msgs) {
			return Page{}, nil
		}
		end = n
	}
	start, prompts := end, 0
	for start > 0 && prompts < claudeHistoryPrompts {
		start--
		if claudePrompt(msgs[start]) {
			prompts++
		}
	}
	page := Page{Events: claudeEvents(msgs[:end], start, "")}
	if start > 0 {
		page.Older = strconv.Itoa(start)
	}
	return page, nil
}

// claudeReadSubagent 子 Agent 自己的对话：官方 listSubagents 列出的里面，消息挂在派它的那次工具调用 subagent 下面的那个。
func claudeReadSubagent(cwd, session, subagent string) ([]*v1.AgentEvent, error) {
	ids, err := claudesdk.ListSubagents(session, claudesdk.SessionOptions{Dir: cwd})
	if err != nil {
		return nil, err
	}
	for _, agentID := range ids {
		msgs, err := claudesdk.GetSubagentMessages(session, agentID, claudesdk.GetSessionMessagesOptions{Dir: cwd})
		if err != nil {
			return nil, err
		}
		if len(msgs) > 0 && msgs[0].ParentToolUseID != nil && *msgs[0].ParentToolUseID == subagent {
			return claudeEvents(msgs, 0, subagent), nil
		}
	}
	return nil, nil
}

// claudeEvents 官方 SDK 给的消息换成事件，只留第 from 条起的（前面的也要过一遍：接上工具调用、知道接在哪条后面）；
// 子 Agent 的对话 parent 是派它的那次工具调用。
func claudeEvents(msgs []claudesdk.SessionMessage, from int, parent string) []*v1.AgentEvent {
	conv := newClaudeConv()
	var out []*v1.AgentEvent
	for i, m := range msgs {
		events := conv.message(m, parent)
		if i < from {
			continue
		}
		at := claudeTime(m.Timestamp)
		for _, e := range events {
			e.Time = at
			out = append(out, e)
		}
	}
	return out
}

// claudeBody 一条消息里的 message：Agent 消息的 id 和内容（文字，或者内容块）。
type claudeBody struct {
	ID      string          `json:"id"`
	Content json.RawMessage `json:"content"`
}

// message 官方 SDK 给的一条消息换成事件：Agent 的消息、工具结果、用户发的话，压缩摘要是一条「压缩过」。
func (v *claudeConv) message(m claudesdk.SessionMessage, parent string) []*v1.AgentEvent {
	var body claudeBody
	_ = json.Unmarshal(m.Message, &body)
	switch m.Type {
	case "assistant":
		var blocks []json.RawMessage
		_ = json.Unmarshal(body.Content, &blocks)
		return v.assistant(m.UUID, parent, body.ID, blocks)
	case "user":
		if m.IsCompactSummary {
			return []*v1.AgentEvent{{Body: &v1.AgentEvent_Notice{Notice: &v1.AgentNotice{Kind: v1.AgentNoticeKind_AGENT_NOTICE_KIND_COMPACTED}}}}
		}
		text, images, blocks := claudeUserContent(body.Content)
		out := v.toolResults(blocks, nil)
		if text != "" || len(images) > 0 {
			out = append(out, &v1.AgentEvent{Parent: parent, Ref: v.last, Body: &v1.AgentEvent_User{User: &v1.AgentUserMessage{Id: m.UUID, Text: text, Attachments: images}}})
		}
		return out
	}
	return nil
}

// claudePrompt 这条是用户自己发的话（不是工具结果、压缩摘要）：分页按它算轮。
func claudePrompt(m claudesdk.SessionMessage) bool {
	if m.Type != "user" || m.IsCompactSummary {
		return false
	}
	var body claudeBody
	_ = json.Unmarshal(m.Message, &body)
	text, images, _ := claudeUserContent(body.Content)
	return text != "" || len(images) > 0
}

// claudeUserContent 用户消息的文字（原样）、图片块（base64）和全部内容块（工具结果另给）。
func claudeUserContent(content json.RawMessage) (string, []*v1.AgentMessageAttachment, []json.RawMessage) {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return strings.TrimSpace(text), nil, nil
	}
	var blocks []json.RawMessage
	_ = json.Unmarshal(content, &blocks)
	var parts []string
	var images []*v1.AgentMessageAttachment
	for _, raw := range blocks {
		var b struct {
			Type   string `json:"type"`
			Text   string `json:"text"`
			Source struct {
				Type      string `json:"type"`
				MediaType string `json:"media_type"`
				Data      string `json:"data"`
			} `json:"source"`
		}
		if json.Unmarshal(raw, &b) != nil {
			continue
		}
		switch {
		case b.Type == "text" && strings.TrimSpace(b.Text) != "":
			parts = append(parts, strings.TrimSpace(b.Text))
		case b.Type == "image" && b.Source.Type == "base64":
			if data, err := base64.StdEncoding.DecodeString(b.Source.Data); err == nil {
				images = append(images, &v1.AgentMessageAttachment{MediaType: b.Source.MediaType, Data: data})
			}
		}
	}
	return strings.Join(parts, "\n\n"), images, blocks
}

func claudeTime(s string) *timestamppb.Timestamp {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return nil
	}
	return timestamppb.New(t)
}

// Read 读一页会话记录（官方 SDK 的 getSessionMessages）。
func (claudeAdapter) Read(_ context.Context, l Launch, id, before string) (Page, error) {
	return claudeRead(l.Process.Dir, id, before)
}

func (claudeAdapter) ReadSubagent(_ context.Context, l Launch, session, subagent string) ([]*v1.AgentEvent, error) {
	return claudeReadSubagent(l.Process.Dir, session, subagent)
}

// List 官方 SDK 的 listSessions 列这个目录的会话（不带同一仓库别的 worktree 的：Momoko 按目录同步）。
func (claudeAdapter) List(_ context.Context, l Launch) ([]SessionInfo, error) {
	worktrees := false
	list, err := claudesdk.ListSessions(claudesdk.ListSessionsOptions{Dir: l.Process.Dir, IncludeWorktrees: &worktrees})
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(list))
	for _, s := range list {
		info := SessionInfo{ID: s.SessionID, Title: s.Summary, Cwd: s.Cwd, Updated: time.UnixMilli(s.LastModified)}
		if info.Cwd == "" {
			info.Cwd = l.Process.Dir
		}
		info.Created = info.Updated
		if s.CreatedAt != nil {
			info.Created = time.UnixMilli(*s.CreatedAt)
		}
		out = append(out, info)
	}
	return out, nil
}

// Delete 官方 SDK 的 deleteSession；已经不在了不算错。
func (claudeAdapter) Delete(_ context.Context, l Launch, id string) error {
	err := claudesdk.DeleteSession(id, claudesdk.SessionOptions{Dir: l.Process.Dir})
	if errors.Is(err, claudesdk.ErrSessionNotFound) {
		return nil
	}
	return err
}
