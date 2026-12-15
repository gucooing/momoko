package agentrun

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/pkg/acp"
	"momoko/pkg/agentproc"
)

// ACP 适配层：通用的 Agent Client Protocol，任何实现了 ACP 的 Agent 都能用它接（命令由添加的人填）。
// 不针对哪一个 Agent，只用协议里的东西；不能复刻、不能退回对话，文件由调用方用自己的检查点还原。
// 会话记录：Agent 支持 session/load 的，打开会话时它把整段对话重放一遍，之后的由这个进程记着；列会话用 session/list。

type acpAdapter struct{}

func init() { register(acpAdapter{}) }

func (acpAdapter) Kind() v1.AgentAdapter { return v1.AgentAdapter_AGENT_ADAPTER_ACP }

func (acpAdapter) Capabilities() *v1.AgentCapabilities {
	return &v1.AgentCapabilities{
		Resume: true, Images: true, SwitchMode: true, Mcp: true,
		TerminalActions: []v1.AgentTerminalAction{v1.AgentTerminalAction_AGENT_TERMINAL_ACTION_LOGIN},
	}
}

// TerminalCommand ACP 没有统一的登录命令：只打开这个 Agent 环境里的终端，由人运行它自己的登录。
func (acpAdapter) TerminalCommand(action v1.AgentTerminalAction) (string, bool) {
	return "", action == v1.AgentTerminalAction_AGENT_TERMINAL_ACTION_LOGIN
}

var acpToolKinds = map[string]v1.AgentToolKind{
	"read":    v1.AgentToolKind_AGENT_TOOL_KIND_READ,
	"edit":    v1.AgentToolKind_AGENT_TOOL_KIND_EDIT,
	"delete":  v1.AgentToolKind_AGENT_TOOL_KIND_EDIT,
	"move":    v1.AgentToolKind_AGENT_TOOL_KIND_EDIT,
	"execute": v1.AgentToolKind_AGENT_TOOL_KIND_COMMAND,
	"search":  v1.AgentToolKind_AGENT_TOOL_KIND_SEARCH,
	"fetch":   v1.AgentToolKind_AGENT_TOOL_KIND_WEB,
}

var acpToolStatus = map[string]v1.AgentToolStatus{
	"pending":     v1.AgentToolStatus_AGENT_TOOL_STATUS_RUNNING,
	"in_progress": v1.AgentToolStatus_AGENT_TOOL_STATUS_RUNNING,
	"completed":   v1.AgentToolStatus_AGENT_TOOL_STATUS_COMPLETED,
	"failed":      v1.AgentToolStatus_AGENT_TOOL_STATUS_FAILED,
}

var acpStopStatus = map[string]v1.AgentTurnStatus{
	acp.StopEndTurn:         v1.AgentTurnStatus_AGENT_TURN_STATUS_COMPLETED,
	acp.StopMaxTokens:       v1.AgentTurnStatus_AGENT_TURN_STATUS_COMPLETED,
	acp.StopMaxTurnRequests: v1.AgentTurnStatus_AGENT_TURN_STATUS_COMPLETED,
	acp.StopRefusal:         v1.AgentTurnStatus_AGENT_TURN_STATUS_FAILED,
	acp.StopCancelled:       v1.AgentTurnStatus_AGENT_TURN_STATUS_INTERRUPTED,
	acp.StopError:           v1.AgentTurnStatus_AGENT_TURN_STATUS_FAILED,
}

// acpConn 一个跑着的 ACP Agent。
type acpConn struct {
	h        Handler
	proc     *agentproc.Process
	client   *acp.Client
	features acp.Features
	info     *acp.InitializeResponse

	mu      sync.Mutex
	session string
	config  []acp.ConfigOption
	modes   *acp.SessionModeState
	tools   map[string]*v1.AgentToolCall
	asks    map[string]acpAsk
	// 正在拼的一段文字（Agent 一块一块地发）
	text *acpText
	// v2 里一轮的结束从状态更新来
	running bool
	// loading 正在打开会话：Agent 重放的对话只记进 log，不当成新内容报上去
	loading bool
	log     eventLog
	// plan 这一轮的计划 id（同一轮的计划更新换掉前一份）
	plan string
}

type acpTextKind int

const (
	acpAgentText acpTextKind = iota
	acpThought
	acpUserText
)

type acpText struct {
	id   string
	kind acpTextKind
	b    strings.Builder
}

// eventLog ACP 会话的记录：同一条目后来的事件换掉前面的，等回应的请求不记。
type eventLog struct {
	events []*v1.AgentEvent
	at     map[string]int
}

func (g *eventLog) add(e *v1.AgentEvent) {
	var key string
	switch b := e.Body.(type) {
	case *v1.AgentEvent_Request, *v1.AgentEvent_RequestUpdate:
		return
	case *v1.AgentEvent_User:
		key = "user:" + b.User.Id
	case *v1.AgentEvent_Text:
		key = b.Text.Id
	case *v1.AgentEvent_Thought:
		key = b.Thought.Id
	case *v1.AgentEvent_Tool:
		key = b.Tool.Id
	case *v1.AgentEvent_Plan:
		key = "plan:" + b.Plan.Id
	}
	if key != "" {
		if i, ok := g.at[key]; ok {
			g.events[i] = e
			return
		}
		if g.at == nil {
			g.at = map[string]int{}
		}
		g.at[key] = len(g.events)
	}
	g.events = append(g.events, e)
}

type acpAsk struct {
	permission func(*acp.RequestPermissionResponse)
	options    []acp.PermissionOption
	elicit     func(*acp.CreateElicitationResponse)
	fields     []acp.ElicitationField
}

func startACP(ctx context.Context, l Launch, h Handler) (*acpConn, error) {
	c := &acpConn{h: h, tools: map[string]*v1.AgentToolCall{}, asks: map[string]acpAsk{}}
	proc, err := agentproc.Start(l.Process)
	if err != nil {
		return nil, err
	}
	c.proc = proc
	c.client = acp.NewClient(proc.Stdout(), proc.Stdin(), c)
	info, err := c.client.Initialize(ctx, acp.Implementation{Name: "momoko", Title: "Momoko", Version: "1"},
		acp.ClientCapabilities{Elicitation: &acp.ElicitationCapabilities{Form: &struct{}{}}})
	if err != nil {
		c.Close()
		return nil, c.wrap(err)
	}
	c.info, c.features = info, info.Features()
	return c, nil
}

func (c *acpConn) wrap(err error) error {
	if msg := strings.TrimSpace(c.proc.LastError()); msg != "" && c.proc.Exited() {
		return errors.New("Agent 退出了：" + msg)
	}
	var rpcErr *acp.Error
	if errors.As(err, &rpcErr) {
		return errors.New("Agent：" + rpcErr.Message)
	}
	return err
}

func (c *acpConn) setup(l Launch) acp.SessionSetup {
	s := acp.SessionSetup{Cwd: l.Process.Dir}
	for _, srv := range l.Servers {
		switch srv.Transport {
		case v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_STDIO:
			m := acp.McpServer{Name: srv.Name, Command: srv.Command, Args: srv.Args}
			for k, v := range srv.Env {
				m.Env = append(m.Env, acp.EnvVariable{Name: k, Value: v})
			}
			s.McpServers = append(s.McpServers, m)
		case v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_HTTP:
			if !c.features.McpHTTP {
				continue
			}
			m := acp.McpServer{Type: "http", Name: srv.Name, URL: srv.URL}
			for k, v := range srv.Headers {
				m.Headers = append(m.Headers, acp.HTTPHeader{Name: k, Value: v})
			}
			s.McpServers = append(s.McpServers, m)
		}
	}
	return s
}

// emit 报一个事件，同时记进这个会话的记录；正在打开会话时只记不报。
func (c *acpConn) emit(e *v1.AgentEvent) {
	c.mu.Lock()
	if e.Time == nil {
		e.Time = timestamppb.Now()
	}
	c.log.add(e)
	loading := c.loading
	c.mu.Unlock()
	if !loading {
		c.h.Event(e)
	}
}

func (c *acpConn) delta(d *v1.AgentDelta) {
	c.mu.Lock()
	loading := c.loading
	c.mu.Unlock()
	if !loading {
		c.h.Delta(d)
	}
}

// load 打开已有会话：Agent 先把整段对话重放一遍（记进 log），再回复。
func (c *acpConn) load(ctx context.Context, id string, setup acp.SessionSetup) (*acp.SessionState, error) {
	c.mu.Lock()
	c.loading = true
	c.mu.Unlock()
	state, err := c.client.LoadSession(ctx, id, setup)
	c.flush()
	c.mu.Lock()
	c.loading = false
	c.mu.Unlock()
	return state, err
}

func (acpAdapter) Start(ctx context.Context, l Launch, h Handler) (Session, error) {
	c, err := startACP(ctx, l, h)
	if err != nil {
		return nil, err
	}
	if err := c.open(ctx, l); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (c *acpConn) open(ctx context.Context, l Launch) error {
	setup := c.setup(l)
	var (
		state *acp.SessionState
		err   error
	)
	switch {
	case l.Resume != "" && c.features.Load:
		state, err = c.load(ctx, l.Resume, setup)
	case l.Resume != "" && c.features.Resume:
		state, err = c.client.ResumeSession(ctx, l.Resume, setup)
		if err == nil && state.SessionID == "" {
			state.SessionID = l.Resume
		}
	default:
		state, err = c.client.NewSession(ctx, setup)
		if err == nil && l.Resume != "" {
			// 接不上原来的会话：这是新开的一段对话
			c.emit(&v1.AgentEvent{Body: &v1.AgentEvent_Notice{Notice: &v1.AgentNotice{Kind: v1.AgentNoticeKind_AGENT_NOTICE_KIND_RESTARTED}}})
		}
	}
	if err != nil {
		return c.wrap(err)
	}
	c.mu.Lock()
	c.session, c.config, c.modes = state.SessionID, state.ConfigOptions, state.Modes
	c.mu.Unlock()
	if state.SessionID != l.Resume {
		c.h.SessionID(state.SessionID)
	}
	c.publishCatalog(state.AvailableCommands)
	return c.SetOptions(ctx, l.Options)
}

// publishCatalog Agent 报的模型、模式、命令放进实时状态。
func (c *acpConn) publishCatalog(commands []acp.AvailableCommand) {
	c.mu.Lock()
	models, modes := acpModels(c.config), acpModes(c.config, c.modes)
	c.mu.Unlock()
	c.h.Live(func(s *v1.AgentLiveState) {
		s.Models, s.Modes = models, modes
		if commands != nil {
			s.Commands = acpCommands(commands)
		}
	})
}

func acpCommands(list []acp.AvailableCommand) []*v1.AgentCommand {
	out := make([]*v1.AgentCommand, 0, len(list))
	for _, x := range list {
		out = append(out, &v1.AgentCommand{Name: "/" + strings.TrimPrefix(x.Name, "/"), Description: x.Description})
	}
	return out
}

func configByCategory(config []acp.ConfigOption, category string) *acp.ConfigOption {
	for i := range config {
		if config[i].Category == category {
			return &config[i]
		}
	}
	return nil
}

func acpModels(config []acp.ConfigOption) []*v1.AgentModel {
	opt := configByCategory(config, acp.CategoryModel)
	if opt == nil {
		return nil
	}
	var efforts []string
	if level := configByCategory(config, acp.CategoryThoughtLevel); level != nil {
		for _, v := range level.Values() {
			efforts = append(efforts, v.Value)
		}
	}
	var out []*v1.AgentModel
	for _, v := range opt.Values() {
		out = append(out, &v1.AgentModel{Id: v.Value, Name: v.Name, Efforts: efforts})
	}
	return out
}

func acpModes(config []acp.ConfigOption, modes *acp.SessionModeState) []*v1.AgentMode {
	var out []*v1.AgentMode
	if modes != nil {
		for _, m := range modes.AvailableModes {
			out = append(out, &v1.AgentMode{Id: m.ID, Name: m.Name, Description: m.Description})
		}
		return out
	}
	if opt := configByCategory(config, acp.CategoryMode); opt != nil {
		for _, v := range opt.Values() {
			out = append(out, &v1.AgentMode{Id: v.Value, Name: v.Name, Description: v.Description})
		}
	}
	return out
}

func (acpAdapter) Check(ctx context.Context, l Launch) (*v1.AgentCheck, error) {
	c, err := startACP(ctx, l, discard{})
	if err != nil {
		return nil, err
	}
	defer c.Close()
	out := &v1.AgentCheck{CheckedAt: timestamppb.Now(), Resume: c.features.Resume, Images: c.features.Image,
		LoginState: v1.AgentLoginState_AGENT_LOGIN_STATE_NOT_REQUIRED}
	if agent := c.info.Agent(); agent != nil {
		out.Version = agent.Version
	}
	state, err := c.client.NewSession(ctx, c.setup(l))
	switch {
	case acp.IsAuthRequired(err):
		out.LoginState = v1.AgentLoginState_AGENT_LOGIN_STATE_LOGGED_OUT
		return out, nil
	case err != nil:
		return nil, c.wrap(err)
	}
	if len(c.info.AuthMethods) > 0 {
		out.LoginState = v1.AgentLoginState_AGENT_LOGIN_STATE_LOGGED_IN
	}
	out.Models, out.Modes = acpModels(state.ConfigOptions), acpModes(state.ConfigOptions, state.Modes)
	return out, nil
}

// —— Session ——

func (c *acpConn) ID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session
}

func (c *acpConn) Process() *agentproc.Process { return c.proc }
func (c *acpConn) Done() <-chan struct{}       { return c.proc.Done() }

func (c *acpConn) Close() {
	c.client.Close()
	c.proc.Kill()
}

// Send 发一条消息，带上 in.ID 当消息 id（支持消息 id 的 Agent 重放对话时带回来），返回 in.ID。
func (c *acpConn) Send(_ context.Context, in Input) (string, error) {
	blocks := []acp.ContentBlock{}
	if in.Text != "" {
		blocks = append(blocks, acp.ContentBlock{Type: "text", Text: in.Text})
	}
	// 图片是图片块（Agent 收图片时），其余文件是资源链接
	for _, f := range in.Files {
		if !f.Image {
			blocks = append(blocks, acp.ContentBlock{Type: "resource_link", URI: fileURI(f.Path), Name: f.Name})
			continue
		}
		if !c.features.Image {
			return "", errors.New("这个 Agent 不收图片")
		}
		b, err := os.ReadFile(f.Path)
		if err != nil {
			return "", err
		}
		blocks = append(blocks, acp.ContentBlock{Type: "image", MimeType: http.DetectContentType(b), Data: base64.StdEncoding.EncodeToString(b)})
	}
	c.mu.Lock()
	c.running = true
	c.plan = "plan/" + in.ID
	session := c.session
	c.log.add(&v1.AgentEvent{Time: timestamppb.Now(), Body: &v1.AgentEvent_User{User: c.Message(in)}})
	c.mu.Unlock()
	// v1 的 session/prompt 等这一轮做完才回，不能在这里等
	go func() {
		resp, err := c.client.Prompt(context.Background(), session, in.ID, blocks)
		switch {
		case err != nil:
			c.ended(&v1.AgentTurn{Status: v1.AgentTurnStatus_AGENT_TURN_STATUS_FAILED, Error: c.wrap(err).Error()})
		case !c.client.V2():
			c.ended(acpTurn(resp.StopReason, resp.Usage))
		}
	}()
	return in.ID, nil
}

// Message 交给 Agent 的样子：文字块，图片块和资源链接（都是结构化的，作为附件）。
func (c *acpConn) Message(in Input) *v1.AgentUserMessage {
	m := &v1.AgentUserMessage{Id: in.ID, Text: in.Text}
	for _, f := range in.Files {
		m.Attachments = append(m.Attachments, f.Attachment())
	}
	return m
}

// History 打开会话时 Agent 重放的对话，加上之后这个进程记下的（ACP 一次重放完，没有更早的页）。
func (c *acpConn) History(_ context.Context, before string) (Page, error) {
	if before != "" {
		return Page{}, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return Page{Events: append([]*v1.AgentEvent(nil), c.log.events...)}, nil
}

// Read 开一个进程用 session/load 读会话（Agent 不支持时读不了），一次读完。
func (acpAdapter) Read(ctx context.Context, l Launch, id, before string) (Page, error) {
	if before != "" {
		return Page{}, nil
	}
	c, err := startACP(ctx, l, discard{})
	if err != nil {
		return Page{}, err
	}
	defer c.Close()
	if !c.features.Load {
		return Page{}, ErrUnsupported
	}
	if _, err := c.load(ctx, id, c.setup(l)); err != nil {
		return Page{}, c.wrap(err)
	}
	return c.History(ctx, "")
}

// List session/list 按目录列会话（一页一页读完；Agent 不支持时列不了）。
func (acpAdapter) List(ctx context.Context, l Launch) ([]SessionInfo, error) {
	c, err := startACP(ctx, l, discard{})
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if !c.features.List {
		return nil, ErrUnsupported
	}
	var out []SessionInfo
	cursor := ""
	for {
		resp, err := c.client.ListSessions(ctx, acp.ListSessionsRequest{Cwd: l.Process.Dir, Cursor: cursor})
		if err != nil {
			return nil, c.wrap(err)
		}
		for _, s := range resp.Sessions {
			title := strings.TrimSpace(s.Title)
			if title == "" {
				continue
			}
			info := SessionInfo{ID: s.SessionID, Title: title, Cwd: firstNonEmpty(s.Cwd, l.Process.Dir)}
			if t, err := time.Parse(time.RFC3339Nano, s.UpdatedAt); err == nil {
				info.Created, info.Updated = t, t
			}
			out = append(out, info)
		}
		if resp.NextCursor == "" || resp.NextCursor == cursor {
			return out, nil
		}
		cursor = resp.NextCursor
	}
}

// Delete ACP 没有删会话的方法。
func (acpAdapter) Delete(context.Context, Launch, string) error { return ErrUnsupported }

func acpTurn(stop string, usage *acp.Usage) *v1.AgentTurn {
	t := &v1.AgentTurn{Status: acpStopStatus[stop]}
	if t.Status == v1.AgentTurnStatus_AGENT_TURN_STATUS_UNSPECIFIED {
		t.Status = v1.AgentTurnStatus_AGENT_TURN_STATUS_COMPLETED
	}
	if usage != nil {
		t.Usage = &v1.AgentUsage{Input: usage.InputTokens, Output: usage.OutputTokens}
		if usage.CachedReadTokens != nil {
			t.Usage.CacheRead = *usage.CachedReadTokens
			t.Usage.Input -= *usage.CachedReadTokens
		}
		if usage.CachedWriteTokens != nil {
			t.Usage.CacheWrite = *usage.CachedWriteTokens
		}
		if usage.ThoughtTokens != nil {
			t.Usage.Reasoning = *usage.ThoughtTokens
		}
	}
	return t
}

func (c *acpConn) ended(t *v1.AgentTurn) {
	c.mu.Lock()
	running := c.running
	c.running = false
	c.mu.Unlock()
	if !running {
		return
	}
	c.flush()
	c.h.TurnEnded(t)
}

func (c *acpConn) Interrupt(context.Context) error {
	return c.client.Cancel(c.ID())
}

// SetOptions 换模式、模型、推理强度（Agent 给了的才换）。
func (c *acpConn) SetOptions(ctx context.Context, o *v1.AgentOptions) error {
	c.mu.Lock()
	session, modes := c.session, c.modes
	model, level, mode := configByCategory(c.config, acp.CategoryModel), configByCategory(c.config, acp.CategoryThoughtLevel), configByCategory(c.config, acp.CategoryMode)
	c.mu.Unlock()
	set := func(opt *acp.ConfigOption, value string) error {
		if opt == nil || value == "" || opt.Current() == value {
			return nil
		}
		config, err := c.client.SetConfigOption(ctx, session, opt.ID, value)
		if err != nil {
			return c.wrap(err)
		}
		c.mu.Lock()
		c.config = config
		c.mu.Unlock()
		return nil
	}
	if err := set(model, o.GetModel()); err != nil {
		return err
	}
	if err := set(level, o.GetEffort()); err != nil {
		return err
	}
	if m := o.GetAcpMode(); m != "" {
		if modes != nil {
			if modes.CurrentModeID != m {
				if err := c.client.SetMode(ctx, session, m); err != nil {
					return c.wrap(err)
				}
			}
		} else if err := set(mode, m); err != nil {
			return err
		}
	}
	c.publishCatalog(nil)
	return nil
}

func (c *acpConn) Respond(_ context.Context, id string, r *v1.RespondAgentRequestRequest) error {
	c.mu.Lock()
	ask, ok := c.asks[id]
	delete(c.asks, id)
	c.mu.Unlock()
	if !ok {
		return errors.New("这个请求已经结束了")
	}
	if ask.elicit != nil {
		if r.Decision != v1.AgentDecision_AGENT_DECISION_ANSWER {
			ask.elicit(&acp.CreateElicitationResponse{Action: acp.ElicitationDecline})
			return nil
		}
		content := map[string]any{}
		for _, a := range r.Answers {
			for _, f := range ask.fields {
				if f.Key != a.QuestionId {
					continue
				}
				if f.Type == "array" {
					content[f.Key] = a.Values
				} else if len(a.Values) > 0 {
					content[f.Key] = a.Values[0]
				}
			}
		}
		ask.elicit(&acp.CreateElicitationResponse{Action: acp.ElicitationAccept, Content: content})
		return nil
	}
	want := map[v1.AgentDecision][]string{
		v1.AgentDecision_AGENT_DECISION_ALLOW:        {acp.PermissionAllowOnce},
		v1.AgentDecision_AGENT_DECISION_ALLOW_ALWAYS: {acp.PermissionAllowAlways},
		v1.AgentDecision_AGENT_DECISION_DENY:         {acp.PermissionRejectOnce, acp.PermissionRejectAlways},
	}[r.Decision]
	for _, kind := range want {
		for _, o := range ask.options {
			if o.Kind == kind {
				ask.permission(acp.PermissionSelected(o.OptionID))
				return nil
			}
		}
	}
	ask.permission(acp.PermissionCancelled())
	return nil
}

// —— ACP 的 Events ——

func (c *acpConn) SessionUpdate(n *acp.SessionNotification) {
	u := n.Update
	switch u.Kind {
	case acp.UpdateAgentMessageChunk, acp.UpdateAgentThoughtChunk, acp.UpdateUserMessageChunk:
		block := u.Chunk()
		if block == nil || block.Type != "text" {
			return
		}
		kind := acpAgentText
		switch u.Kind {
		case acp.UpdateAgentThoughtChunk:
			kind = acpThought
		case acp.UpdateUserMessageChunk:
			c.mu.Lock()
			loading := c.loading
			c.mu.Unlock()
			// 用户的消息只在重放对话时来；平时由引擎自己记
			if !loading {
				return
			}
			kind = acpUserText
		}
		c.chunk(u.MessageID, kind, block.Text)
	case acp.UpdateToolCall, acp.UpdateToolCallUpdate:
		c.flush()
		c.tool(&u)
	case acp.UpdatePlan:
		c.flush()
		c.mu.Lock()
		plan := &v1.AgentPlan{Id: c.plan}
		c.mu.Unlock()
		for _, e := range u.Entries {
			plan.Steps = append(plan.Steps, &v1.AgentPlanStep{Text: e.Content, Status: planStatus(e.Status)})
		}
		c.emit(&v1.AgentEvent{Body: &v1.AgentEvent_Plan{Plan: plan}})
	case acp.UpdateAvailableCommands:
		cmds := acpCommands(u.AvailableCommands)
		c.h.Live(func(s *v1.AgentLiveState) { s.Commands = cmds })
	case acp.UpdateConfigOption:
		c.mu.Lock()
		c.config = u.ConfigOptions
		c.mu.Unlock()
		c.publishCatalog(nil)
	case acp.UpdateCurrentMode:
		c.mu.Lock()
		if c.modes != nil {
			c.modes.CurrentModeID = u.CurrentModeID
		}
		c.mu.Unlock()
	case acp.UpdateUsage:
		if u.Used != nil && u.Size != nil && *u.Size > 0 {
			level := &v1.AgentContextLevel{Used: *u.Used, Window: *u.Size}
			c.h.Live(func(s *v1.AgentLiveState) { s.Context = level })
		}
	case acp.UpdateState:
		if u.StateName() == acp.StateIdle {
			t := acpTurn(u.StopReason, u.Usage)
			if u.Error != nil {
				t.Status, t.Error = v1.AgentTurnStatus_AGENT_TURN_STATUS_FAILED, u.Error.Message
			}
			c.ended(t)
		}
	}
}

// chunk 文字一块一块地来：流式推送，换了一段（或者有别的事件插进来）时把整段报上去。
func (c *acpConn) chunk(messageID string, kind acpTextKind, text string) {
	c.mu.Lock()
	cur := c.text
	if cur != nil && (cur.kind != kind || (messageID != "" && cur.id != messageID)) {
		c.mu.Unlock()
		c.flush()
		c.mu.Lock()
		cur = nil
	}
	if cur == nil {
		id := messageID
		if id == "" {
			id = uuid.NewString()
		}
		cur = &acpText{id: id, kind: kind}
		c.text = cur
	}
	cur.b.WriteString(text)
	id := cur.id
	c.mu.Unlock()
	switch kind {
	case acpAgentText:
		c.delta(&v1.AgentDelta{ItemId: id, Kind: v1.AgentDeltaKind_AGENT_DELTA_KIND_TEXT, Text: text})
	case acpThought:
		c.delta(&v1.AgentDelta{ItemId: id, Kind: v1.AgentDeltaKind_AGENT_DELTA_KIND_THOUGHT, Text: text})
	}
}

func (c *acpConn) flush() {
	c.mu.Lock()
	cur := c.text
	c.text = nil
	c.mu.Unlock()
	if cur == nil || cur.b.Len() == 0 {
		return
	}
	switch cur.kind {
	case acpUserText:
		c.emit(&v1.AgentEvent{Body: &v1.AgentEvent_User{User: &v1.AgentUserMessage{Id: cur.id, Text: cur.b.String()}}})
	case acpThought:
		c.emit(&v1.AgentEvent{Body: &v1.AgentEvent_Thought{Thought: &v1.AgentText{Id: cur.id, Text: cur.b.String()}}})
	default:
		c.emit(&v1.AgentEvent{Body: &v1.AgentEvent_Text{Text: &v1.AgentText{Id: cur.id, Text: cur.b.String()}}})
	}
}

// tool 工具调用开始和后来的更新：合在一起再报。
func (c *acpConn) tool(u *acp.SessionUpdate) {
	c.mu.Lock()
	t := c.tools[u.ToolCallID]
	if t == nil {
		t = &v1.AgentToolCall{Id: u.ToolCallID, Kind: v1.AgentToolKind_AGENT_TOOL_KIND_OTHER, Status: v1.AgentToolStatus_AGENT_TOOL_STATUS_RUNNING}
		c.tools[u.ToolCallID] = t
	}
	if u.Title != nil {
		t.Description = *u.Title
	}
	if kind, ok := acpToolKinds[u.ToolKind]; ok {
		t.Kind, t.Name = kind, u.ToolKind
	}
	if status, ok := acpToolStatus[u.Status]; ok {
		t.Status = status
	}
	if len(u.Locations) > 0 {
		t.Paths = t.Paths[:0]
		for _, l := range u.Locations {
			t.Paths = append(t.Paths, l.Path)
		}
	}
	if cmd := str(rawField(u.RawInput, "command")); cmd != "" {
		t.Command = cmd
	}
	if content, ok := u.ToolContent(); ok {
		var out, diff strings.Builder
		for _, item := range content {
			switch item.Type {
			case "content":
				if item.Content != nil && item.Content.Type == "text" {
					out.WriteString(item.Content.Text)
				}
			case "diff":
				if !containsString(t.Paths, item.Path) {
					t.Paths = append(t.Paths, item.Path)
				}
				old := ""
				if item.OldText != nil {
					old = *item.OldText
				}
				diff.WriteString(lineDiff(old, item.NewText))
			}
		}
		if out.Len() > 0 {
			t.Output = tail(out.String(), outputKeep)
		}
		if diff.Len() > 0 {
			t.Diff = diff.String()
		}
	}
	report := proto.Clone(t).(*v1.AgentToolCall)
	c.mu.Unlock()
	c.emit(&v1.AgentEvent{Body: &v1.AgentEvent_Tool{Tool: report}})
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// lineDiff 改动写成删除和新增的行（给对话里看）。
func lineDiff(old, now string) string {
	var b strings.Builder
	if old != "" {
		for _, l := range strings.Split(strings.TrimSuffix(old, "\n"), "\n") {
			b.WriteString("-" + l + "\n")
		}
	}
	for _, l := range strings.Split(strings.TrimSuffix(now, "\n"), "\n") {
		b.WriteString("+" + l + "\n")
	}
	return b.String()
}

func (c *acpConn) RequestPermission(id string, req *acp.RequestPermissionRequest, reply func(*acp.RequestPermissionResponse)) {
	c.flush()
	tc := req.ToolCall
	r := &v1.AgentRequest{Id: id, Reason: firstNonEmpty(req.Description, req.Title)}
	if tc.Title != nil {
		r.Tool = *tc.Title
	}
	switch acpToolKinds[tc.Kind] {
	case v1.AgentToolKind_AGENT_TOOL_KIND_COMMAND:
		r.Kind, r.Command = v1.AgentRequestKind_AGENT_REQUEST_KIND_COMMAND, firstNonEmpty(str(rawField(tc.RawInput, "command")), r.Tool)
	case v1.AgentToolKind_AGENT_TOOL_KIND_EDIT:
		r.Kind = v1.AgentRequestKind_AGENT_REQUEST_KIND_FILE
		var diff strings.Builder
		for _, item := range tc.Content {
			if item.Type == "diff" {
				r.Path = item.Path
				old := ""
				if item.OldText != nil {
					old = *item.OldText
				}
				diff.WriteString(lineDiff(old, item.NewText))
			}
		}
		r.Diff = diff.String()
	default:
		r.Kind = v1.AgentRequestKind_AGENT_REQUEST_KIND_TOOL
	}
	if r.Path == "" && len(tc.Locations) > 0 {
		r.Path = tc.Locations[0].Path
	}
	seen := map[v1.AgentDecision]bool{}
	for _, o := range req.Options {
		var d v1.AgentDecision
		switch o.Kind {
		case acp.PermissionAllowOnce:
			d = v1.AgentDecision_AGENT_DECISION_ALLOW
		case acp.PermissionAllowAlways:
			d = v1.AgentDecision_AGENT_DECISION_ALLOW_ALWAYS
		case acp.PermissionRejectOnce, acp.PermissionRejectAlways:
			d = v1.AgentDecision_AGENT_DECISION_DENY
		default:
			continue
		}
		if !seen[d] {
			seen[d] = true
			r.Decisions = append(r.Decisions, d)
		}
	}
	c.mu.Lock()
	c.asks[id] = acpAsk{permission: reply, options: req.Options}
	c.mu.Unlock()
	c.h.Request("", r)
}

// Elicit Agent 要填的表：每一项变成一个问题。
func (c *acpConn) Elicit(id string, req *acp.CreateElicitationRequest, reply func(*acp.CreateElicitationResponse)) {
	c.flush()
	r := &v1.AgentRequest{Id: id, Kind: v1.AgentRequestKind_AGENT_REQUEST_KIND_QUESTION, Reason: req.Message,
		Decisions: []v1.AgentDecision{v1.AgentDecision_AGENT_DECISION_ANSWER, v1.AgentDecision_AGENT_DECISION_SKIP}}
	fields := req.RequestedSchema.Properties
	for _, f := range fields {
		q := &v1.AgentQuestion{Id: f.Key, Header: f.Title, Text: firstNonEmpty(f.Description, f.Title, f.Key)}
		for _, o := range f.OneOf {
			q.Options = append(q.Options, &v1.AgentQuestionOption{Label: o.Const, Description: firstNonEmpty(o.Title, o.Description)})
		}
		for i, e := range f.Enum {
			label := ""
			if i < len(f.EnumNames) {
				label = f.EnumNames[i]
			}
			q.Options = append(q.Options, &v1.AgentQuestionOption{Label: e, Description: label})
		}
		if f.Type == "array" && f.Items != nil {
			q.Multiple = true
			for _, o := range f.Items.AnyOf {
				q.Options = append(q.Options, &v1.AgentQuestionOption{Label: o.Const, Description: firstNonEmpty(o.Title, o.Description)})
			}
			for _, e := range f.Items.Enum {
				q.Options = append(q.Options, &v1.AgentQuestionOption{Label: e})
			}
		}
		q.Other = len(q.Options) == 0
		r.Questions = append(r.Questions, q)
	}
	c.mu.Lock()
	c.asks[id] = acpAsk{elicit: reply, fields: fields}
	c.mu.Unlock()
	c.h.Request("", r)
}

func (c *acpConn) RequestCancelled(id string) {
	c.mu.Lock()
	_, ok := c.asks[id]
	delete(c.asks, id)
	c.mu.Unlock()
	if ok {
		c.h.Withdraw(id)
	}
}

func (c *acpConn) AuthStatus(acp.AuthStatus) {}

// rawField 取 JSON 对象里的一个字段；不是对象或没有时为空。
func rawField(raw json.RawMessage, key string) json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return nil
	}
	return obj[key]
}

// fileURI 本机文件的 file:// 地址。
func fileURI(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}
