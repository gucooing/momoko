// Package agentrun 是 Agent 的适配层：专门适配某个 Agent 的（Claude Code 用 Agent SDK 的流式 JSON、Codex 用 app-server），
// 和通用的 ACP（任何实现了 ACP 的 Agent 都能接）。每个适配层把自己的协议换成同一套会话接口和有类型的事件
// （api/gen/v1 的 AgentEvent 等）；协议里的字段只在各自的实现里解析，调用方看不到协议的 JSON。
//
// 会话就是 Agent 自己的会话：记录只在 Agent 那里，适配层按需读出来（Read、Session.History；Agent 能分页的从最新一页往前读）、
// 列出来（List）、删掉（Delete）。
// Adapter 只声明能力、负责启动；用什么命令、哪个账户由调用方在 Launch 里给。
package agentrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/pkg/agentproc"
)

// ErrUnsupported 这个适配层做不到。
var ErrUnsupported = errors.New("这个 Agent 不支持这项操作")

// Launch 启动一次 Agent 要的东西。
type Launch struct {
	// Process 命令、工作目录、环境变量和沙箱
	Process agentproc.Config
	// Resume 接着 Agent 自己的这个会话
	Resume string
	// ForkFrom 从 Agent 的这个会话复刻
	ForkFrom string
	// ResumeAt 接着（或复刻）时 Agent 接到这里为止（用户消息事件上的 ref；空为整段）
	ResumeAt string
	Options  *v1.AgentOptions
	// Provider 第三方接口；nil 为 Agent 自己的登录
	Provider *Provider
	// Limits 用官方账号时各模型的最长上下文、最长输出；DefaultModel 是 Agent 自己设置里的模型（会话没选模型时用它）
	Limits       []*v1.AgentModelLimit
	DefaultModel string
	Servers      []Server
	Skills       []Skill
	Hooks        []*v1.AgentHook
	// Budget 花费上限（美元，0 为不限）
	Budget float64
	// Ephemeral 临时会话：Agent 能不记进自己的会话记录的就不记
	Ephemeral bool
}

// ModelLimit 这个模型的最长上下文和最长输出（0 为不设、用 Agent 自己的）：第三方接口看它的模型目录，
// 官方账号看 Limits；model 为空时是第三方接口的主模型，或者 Agent 自己设置里的模型。
func (l Launch) ModelLimit(model string) (context, output int64) {
	if p := l.Provider; p != nil {
		m := p.ModelOf(model)
		return m.GetContextWindow(), m.GetMaxOutput()
	}
	if model == "" {
		model = l.DefaultModel
	}
	for _, m := range l.Limits {
		if m.GetModel() == model {
			return m.GetContextWindow(), m.GetMaxOutput()
		}
	}
	return 0, 0
}

// Provider 交给 Agent 的第三方接口：主模型、快速模型，模型目录（推理等级、最长上下文和最长输出）。
type Provider struct {
	Name      string
	Protocol  v1.AgentApiProtocol
	URL       string
	Key       string
	Model     string
	FastModel string
	Models    []*v1.AgentAccountModel
}

// ModelOf 模型目录里的一个模型（id 为空时是主模型）；目录里没有时为 nil。
func (p *Provider) ModelOf(id string) *v1.AgentAccountModel {
	if id == "" {
		id = p.Model
	}
	for _, m := range p.Models {
		if m.GetId() == id {
			return m
		}
	}
	return nil
}

// Effort 会话选的推理等级（等级名）交给 Agent 的值。set 为否表示照原样交（这个模型没设推理等级，或者没选、
// 选的等级已经不在了时为空，用 Agent 自己的）；为是时 value 为空表示关掉思考。
func (p *Provider) Effort(model, level string) (value string, set bool) {
	m := p.ModelOf(model)
	if m == nil || len(m.GetLevels()) == 0 {
		return level, false
	}
	for _, lv := range m.GetLevels() {
		if lv.GetName() == level {
			return lv.GetValue(), true
		}
	}
	return "", false
}

// Server 带进会话的一个 MCP 服务器。
type Server struct {
	Name      string
	Transport v1.AgentMcpTransport
	Command   string
	Args      []string
	Env       map[string]string
	URL       string
	Headers   map[string]string
}

// Skill 带进会话的一个技能。Plugin 是按插件目录组织的技能目录（.claude-plugin/plugin.json + skills/<名字>/SKILL.md），
// Entry 是其中的 SKILL.md。
type Skill struct {
	Name   string
	Plugin string
	Entry  string
}

// Input 发给 Agent 的一条消息。
type Input struct {
	// ID 这条用户消息的 id（由引擎定；Agent 自己另给 id 的，Session.Send 返回它给的）
	ID   string
	Text string
	// Files 带的文件，按加的顺序；各家按自己客户端的写法交给 Agent
	Files []File
}

// File 消息带的一个文件：上传的附件，或者引用的工作目录里的文件、文件夹。
type File struct {
	// Path 绝对路径
	Path string
	// Name 显示的名字
	Name string
	// Image 上传的图片（Agent 收图片时按图片交给它）
	Image bool
	// LineFrom、LineTo 引用的几行（都为 0 是整个文件；只交给认这种写法的 Agent）
	LineFrom, LineTo int32
}

// Attachment 这个文件作为消息的附件：名字、位置和引用的几行（页面按位置去取）。
func (f File) Attachment() *v1.AgentMessageAttachment {
	return &v1.AgentMessageAttachment{Name: f.Name, Path: f.Path, LineFrom: f.LineFrom, LineTo: f.LineTo}
}

// SessionInfo Agent 自己的一个会话（List 列出来的）。
type SessionInfo struct {
	ID               string
	Title            string
	Cwd              string
	Created, Updated time.Time
}

// Page 会话记录的一页：事件从旧到新；Older 是读更早一页要带的位置（Agent 自己的游标），读到头了为空。
type Page struct {
	Events []*v1.AgentEvent
	Older  string
}

// Adapter 一个适配层。
type Adapter interface {
	Kind() v1.AgentAdapter
	Capabilities() *v1.AgentCapabilities
	// Start 启动 Agent 进程并打开会话（新建、接着 Resume，或者复刻）。ctx 只管启动这一段。
	Start(ctx context.Context, l Launch, h Handler) (Session, error)
	// Check 启动一次 Agent，读版本、登录状态、模型、模式，不开会话。
	Check(ctx context.Context, l Launch) (*v1.AgentCheck, error)
	// List 列出 Agent 自己在 l.Process.Dir 这个目录里的会话（有内容的），按 Agent 自己的做法列，不翻别的目录。
	// Agent 列不了会话时返回 ErrUnsupported。
	List(ctx context.Context, l Launch) ([]SessionInfo, error)
	// Read 读 Agent 记下的一个会话的一页（l.Process.Dir 是会话的工作目录），不接着跑它；before 为空读最新的一页，
	// 否则是上一页给的 Older。Agent 不分页的一次读完。读不了时返回 ErrUnsupported。
	// 用户消息事件的 ref 是退回、复刻到这条消息之前时 Agent 接到哪里。
	Read(ctx context.Context, l Launch, id, before string) (Page, error)
	// Delete 删掉 Agent 自己的一个会话。Agent 删不了时返回 ErrUnsupported。
	Delete(ctx context.Context, l Launch, id string) error
}

// SubagentReader 能单独读一个子 Agent 自己的对话（Agent 把它另存一份、跑着时不全推过来的，比如 Claude Code）。
type SubagentReader interface {
	// ReadSubagent 读会话 session 里，派子 Agent 的那次工具调用 subagent 对应的对话；事件都挂在 subagent 下面。
	ReadSubagent(ctx context.Context, l Launch, session, subagent string) ([]*v1.AgentEvent, error)
}

// Builtin 服务器上装的、有自己接法的 Agent（Claude Code、Codex）：命令名固定。
type Builtin interface {
	// Name 产品名
	Name() string
	// Command 服务器上的命令名
	Command() string
}

// Terminal 在终端里做的事（登录、退出登录、安装）：Momoko 打开这个 Agent 环境里的终端、敲入命令，之后都由人在终端里做。
type Terminal interface {
	// TerminalCommand 要敲的命令；ok 为 false 表示这件事不在终端里做，命令为空表示只打开终端。
	TerminalCommand(action v1.AgentTerminalAction) (command string, ok bool)
}

// Session 一个正在运行的会话。
type Session interface {
	// ID Agent 自己的会话 id（复刻出来的新会话在 Agent 定下之前为空）
	ID() string
	// Send 开始一轮，返回 Agent 给这条用户消息的 id（和 in.ID 一样，或者 Agent 自己另给的）。
	Send(ctx context.Context, in Input) (string, error)
	// History 这个会话到现在的记录的一页（和 Adapter.Read 一样）。
	History(ctx context.Context, before string) (Page, error)
	// Message 发出去的这条消息在 Agent 自己记录里的样子（读记录读回来的也是这样），页面照它显示。
	Message(in Input) *v1.AgentUserMessage
	Interrupt(ctx context.Context) error
	// Respond 回应 Handler.Request 交来的请求。
	Respond(ctx context.Context, requestID string, r *v1.RespondAgentRequestRequest) error
	Process() *agentproc.Process
	Done() <-chan struct{}
	Close()
}

// 会话的可选能力：做得到的实现它，调用方按能力决定显示哪些按钮。

// Steerer 一轮进行中插话。
type Steerer interface {
	Steer(ctx context.Context, in Input) error
}

// OptionSetter 会话中途换模型、推理强度、权限模式（下一轮生效的不用实现，由调用方在下一次 Send 前重启）。
// 这次换的要重启进程才生效时返回 ErrRestart，什么都不改，由调用方重启。
type OptionSetter interface {
	SetOptions(ctx context.Context, o *v1.AgentOptions) error
}

// FileRewinder Agent 自己按用户消息还原文件；dry 时只报会改哪些文件。
type FileRewinder interface {
	RewindFiles(ctx context.Context, messageID string, dry bool) ([]string, error)
}

// Reverter 在会话里马上退回对话：去掉用户消息 messageID 开始的这一轮和之后的（文件不动）。
// 做不到的由调用方下次启动时用 Launch.ResumeAt 接到这条消息之前。
type Reverter interface {
	Revert(ctx context.Context, messageID string) error
}

type ContextReader interface {
	ContextUsage(ctx context.Context) (*v1.AgentContextUsage, error)
}

type Reviewer interface {
	Review(ctx context.Context, target v1.AgentReviewTarget, value string) error
}

type Compactor interface {
	Compact(ctx context.Context) error
}

type GoalKeeper interface {
	SetGoal(ctx context.Context, objective string, budget int64) (*v1.AgentGoal, error)
	ClearGoal(ctx context.Context) error
}

type TaskStopper interface {
	StopTask(ctx context.Context, taskID string) error
}

// Handler 接会话报上来的东西。同一个会话的调用按到达顺序、在同一个协程里依次发生，实现里不能阻塞太久。
type Handler interface {
	// Event 要落库的事件（用户消息由引擎自己记）。
	Event(e *v1.AgentEvent)
	// Delta 不落库的文字流。
	Delta(d *v1.AgentDelta)
	// Request Agent 要批准或回答的事，回应时调用 Session.Respond。
	Request(parent string, r *v1.AgentRequest)
	// Withdraw Agent 撤回了还没回应的请求。
	Withdraw(requestID string)
	// TurnStarted 一轮开始了：ref 是 Agent 那边这一轮的 id（没有时为空）。
	TurnStarted(ref string)
	// TurnEnded 一轮结束（主会话的；子 Agent 的结束是 AgentSubagentRun）。
	TurnEnded(t *v1.AgentTurn)
	// SessionID Agent 定下了自己的会话 id。
	SessionID(id string)
	// Limits Agent 随回复报了它登录的官方账号的用量限额（不是会话自己的状态，交给 Sink 存到 Agent 那里）。
	Limits(l *v1.AgentLimits)
	// Live 改会话的实时状态（命令、模型、建议、目标、上下文百分比……）。
	Live(update func(s *v1.AgentLiveState))
}

var adapters = map[v1.AgentAdapter]Adapter{}

func register(a Adapter) {
	if _, dup := adapters[a.Kind()]; dup || a.Kind() == v1.AgentAdapter_AGENT_ADAPTER_UNSPECIFIED {
		panic("重复或无效的适配层 " + a.Kind().String())
	}
	adapters[a.Kind()] = a
}

// Lookup 一个适配层。
func Lookup(kind v1.AgentAdapter) (Adapter, bool) {
	a, ok := adapters[kind]
	return a, ok
}

// Adapters 全部适配层，按枚举顺序。
func Adapters() []Adapter {
	out := make([]Adapter, 0, len(adapters))
	for _, a := range adapters {
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Adapter) int { return int(a.Kind()) - int(b.Kind()) })
	return out
}

// 适配器的可选能力（设置页用）。

// Importer 从别的 Agent 导入配置（写进这个 Agent 自己的配置）。
type Importer interface {
	DetectImport(ctx context.Context, l Launch) ([]*v1.AgentImportItem, error)
	ApplyImport(ctx context.Context, l Launch, keys []string) (int, error)
}

// AccountLimits 读 Agent 自己登录的账户的套餐和用量限额（Momoko 直接读，不用开会话）。
type AccountLimits interface {
	AccountLimits(ctx context.Context, l Launch) (*v1.AgentLimits, error)
}

// Ask 开一个临时会话问 Agent 一件事，等这一轮结束，返回它在主对话里最后说的话。
// 会话里要批准或回答的事一律拒绝，所以调用方要给只读的选项；能不记进 Agent 自己记录的就不记（Launch.Ephemeral）。
func Ask(ctx context.Context, a Adapter, l Launch, prompt string) (string, error) {
	l.Ephemeral = true
	h := &askHandler{done: make(chan *v1.AgentTurn, 1)}
	s, err := a.Start(ctx, l, h)
	if err != nil {
		return "", err
	}
	defer s.Close()
	h.mu.Lock()
	h.session = s
	h.mu.Unlock()
	if _, err := s.Send(ctx, Input{ID: uuid.NewString(), Text: prompt}); err != nil {
		return "", err
	}
	select {
	case t := <-h.done:
		if t.Status != v1.AgentTurnStatus_AGENT_TURN_STATUS_COMPLETED {
			if t.Error != "" {
				return "", errors.New(t.Error)
			}
			return "", errors.New("Agent 没有答完")
		}
	case <-s.Done():
		return "", ErrExited
	case <-ctx.Done():
		return "", ctx.Err()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.last, nil
}

// askHandler 只记主对话里最后一段话，请求一律拒绝。
type askHandler struct {
	mu      sync.Mutex
	session Session
	last    string
	done    chan *v1.AgentTurn
}

func (h *askHandler) Event(e *v1.AgentEvent) {
	if t := e.GetText(); t != nil && e.Parent == "" {
		h.mu.Lock()
		h.last = t.Text
		h.mu.Unlock()
	}
}

func (h *askHandler) Request(_ string, r *v1.AgentRequest) {
	h.mu.Lock()
	s := h.session
	h.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), stepTimeout)
		defer cancel()
		_ = s.Respond(ctx, r.Id, &v1.RespondAgentRequestRequest{RequestId: r.Id, Decision: v1.AgentDecision_AGENT_DECISION_DENY})
	}()
}

func (h *askHandler) TurnEnded(t *v1.AgentTurn) {
	select {
	case h.done <- t:
	default:
	}
}

func (h *askHandler) Delta(*v1.AgentDelta)            {}
func (h *askHandler) Withdraw(string)                 {}
func (h *askHandler) TurnStarted(string)              {}
func (h *askHandler) SessionID(string)                {}
func (h *askHandler) Limits(*v1.AgentLimits)          {}
func (h *askHandler) Live(func(s *v1.AgentLiveState)) {}

type mcpEntry struct {
	Type    string            `json:"type"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

// ParseServers 读通用的 MCP 服务器配置 JSON（{"mcpServers": {名字: {...}}}，Claude Code 的 .mcp.json、Claude Desktop、
// Cursor 等都用这个写法；也认省掉外层 mcpServers 的写法），按名字排序返回。
func ParseServers(raw []byte) ([]Server, error) {
	var wrapped struct {
		Servers map[string]mcpEntry `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &wrapped); err != nil {
		return nil, errors.New("不是合法的 JSON")
	}
	entries := wrapped.Servers
	if entries == nil {
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, errors.New("没有找到 mcpServers")
		}
	}
	if len(entries) == 0 {
		return nil, errors.New("里面没有 MCP 服务器")
	}
	out := make([]Server, 0, len(entries))
	for name, e := range entries {
		s := Server{Name: strings.TrimSpace(name), Command: strings.TrimSpace(e.Command), Args: e.Args, Env: e.Env,
			URL: strings.TrimSpace(e.URL), Headers: e.Headers}
		switch strings.ToLower(strings.TrimSpace(e.Type)) {
		case "stdio":
			s.Transport = v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_STDIO
		case "http", "streamable-http":
			s.Transport = v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_HTTP
		case "":
			if s.URL != "" {
				s.Transport = v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_HTTP
			} else {
				s.Transport = v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_STDIO
			}
		default:
			return nil, fmt.Errorf("%s 用的 %s 连接不支持，只支持命令和 HTTP", name, e.Type)
		}
		if s.Transport == v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_STDIO && s.Command == "" {
			return nil, fmt.Errorf("%s 没有写 command", name)
		}
		if s.Transport == v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_HTTP && s.URL == "" {
			return nil, fmt.Errorf("%s 没有写 url", name)
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Server) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// Sink 引擎把会话里发生的事交给调用方：推送、做检查点、发通知。同一个会话的调用按顺序、在同一个协程里依次发生。
// 事件不落库：会话的记录在 Agent 自己那里。
type Sink interface {
	// Event 推送一条事件。
	Event(e *v1.AgentEvent)
	// Delta 推送文字流。
	Delta(d *v1.AgentDelta)
	// State 推送会话现在的状态。
	State(s *v1.AgentLiveState)
	// SessionID Agent 定下了自己的会话 id。
	SessionID(id string)
	// Limits Agent 随回复报的官方账号用量限额。
	Limits(l *v1.AgentLimits)
	// TurnEnded 一轮结束、事件已经交给 Event 之后（发通知）。
	TurnEnded(t *v1.AgentTurn)
}

// ErrBusy 要等这一轮结束。
var ErrBusy = errors.New("这一轮还在进行，等它结束再试")

// ErrRestart 中途换不了，要重启 Agent 进程才生效。
var ErrRestart = errors.New("要重启 Agent 才能生效")

// ErrExited Agent 进程已经结束。
var ErrExited = errors.New("Agent 进程已经结束")

// 一轮发给 Agent、回应请求等单次操作的超时。
const stepTimeout = 90 * time.Second

type turn struct {
	id      string
	ref     string
	started time.Time
	files   map[string]struct{}
}

type pendingRequest struct {
	parent  string
	request *v1.AgentRequest
}

// Run 一个正在运行的会话：一轮一轮地发消息，运行中发的消息排队，记着等回应的请求（按 Agent 发来的顺序）。
type Run struct {
	session  Session
	sink     Sink
	out      *queue
	exitOnce sync.Once

	mu       sync.Mutex
	alive    bool
	active   time.Time
	current  *turn
	queued   []Input
	requests map[string]pendingRequest
	asked    []string
	live     *v1.AgentLiveState
	// recent 最近一轮开始以来的事件（从用户消息起）：Agent 还没把这一轮写进自己的记录时，读记录要补上
	recent []*v1.AgentEvent
}

// Start 用 a 启动会话，之后会话里的事交给 sink。
func Start(ctx context.Context, a Adapter, l Launch, sink Sink) (*Run, error) {
	r := &Run{
		sink:     sink,
		out:      newQueue(),
		alive:    true,
		active:   time.Now(),
		requests: map[string]pendingRequest{},
		live:     &v1.AgentLiveState{Status: v1.AgentRunStatus_AGENT_RUN_STATUS_IDLE},
	}
	s, err := a.Start(ctx, l, (*runHandler)(r))
	if err != nil {
		r.out.close()
		return nil, err
	}
	r.session = s
	go func() {
		<-s.Done()
		r.exit()
	}()
	return r, nil
}

// Session 会话本身（用来取可选能力）。
func (r *Run) Session() Session { return r.session }

// History 会话到现在的记录的一页：从 Agent 那里读；最新一页里 Agent 还没把最近这一轮写进去时（刚发出去），
// 补上这一轮到现在的事件。
func (r *Run) History(ctx context.Context, before string) (Page, error) {
	page, err := r.session.History(ctx, before)
	if err != nil || before != "" {
		return page, err
	}
	page.Events = r.withRecent(page.Events)
	return page, nil
}

// withRecent 最新一页的记录接上 Agent 还没记下的这一轮。
func (r *Run) withRecent(events []*v1.AgentEvent) []*v1.AgentEvent {
	r.mu.Lock()
	recent := slices.Clone(r.recent)
	r.mu.Unlock()
	if len(recent) == 0 {
		return events
	}
	// 这一轮开头那条用户消息：Agent 另给了 id 的（Codex 用这一轮的 id），后面还记了一条带它给的 id 的，两个 id 都算
	sent := recent[0].GetUser()
	ids := []string{sent.GetId()}
	for _, e := range recent[1:] {
		if u := e.GetUser(); u != nil && u.LocalId == sent.GetId() {
			ids = append(ids, u.Id)
		}
	}
	written := slices.ContainsFunc(events, func(e *v1.AgentEvent) bool {
		u := e.GetUser()
		return u != nil && (slices.Contains(ids, u.Id) || u.LocalId == sent.GetId())
	})
	if written {
		return events
	}
	// Agent 还没记下：补上这一轮；另给了 id 的，发出时那条已经换成了它给 id 的那条
	if len(ids) > 1 {
		recent = recent[1:]
	}
	return append(events, recent...)
}

// ActiveAt 最近一次有动静的时间。
func (r *Run) ActiveAt() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.active
}

// Alive 进程还在。
func (r *Run) Alive() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.alive
}

// Busy 一轮在进行或有请求等回应。
func (r *Run) Busy() bool {
	return r.Status() != v1.AgentRunStatus_AGENT_RUN_STATUS_IDLE
}

// Status 会话现在的状态。
func (r *Run) Status() v1.AgentRunStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.statusLocked()
}

// Waiting 最早在等回应的那件事（没有时为 UNSPECIFIED）。
func (r *Run) Waiting() v1.AgentRequestKind {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.asked) == 0 {
		return v1.AgentRequestKind_AGENT_REQUEST_KIND_UNSPECIFIED
	}
	return r.requests[r.asked[0]].request.Kind
}

// Live 会话现在的状态（副本）。
func (r *Run) Live() *v1.AgentLiveState {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.liveLocked()
}

// Done 进程结束时关闭。
func (r *Run) Done() <-chan struct{} { return r.session.Done() }

// Shutdown 结束进程。
func (r *Run) Shutdown() {
	r.session.Close()
	r.exit()
}

// Send 发一条消息：没在跑时开始一轮，在跑时排队。返回这条消息的 id。
func (r *Run) Send(in Input) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.alive {
		return "", ErrExited
	}
	in.ID = uuid.NewString()
	if r.current == nil {
		r.beginLocked(in)
		return in.ID, nil
	}
	r.queued = append(r.queued, in)
	r.publishLocked()
	return in.ID, nil
}

// Steer 插进正在进行的这一轮。
func (r *Run) Steer(in Input) error {
	st, ok := r.session.(Steerer)
	if !ok {
		return ErrUnsupported
	}
	r.mu.Lock()
	if !r.alive {
		r.mu.Unlock()
		return ErrExited
	}
	if r.current == nil {
		r.mu.Unlock()
		return errors.New("这一轮已经结束了，直接发就行")
	}
	in.ID = uuid.NewString()
	r.active = time.Now()
	m := r.session.Message(in)
	m.Steer = true
	r.recordLocked(&v1.AgentEvent{Body: &v1.AgentEvent_User{User: m}})
	r.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), stepTimeout)
	defer cancel()
	return st.Steer(ctx, in)
}

// Withdraw 撤回排队的消息。
func (r *Run) Withdraw(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := slices.IndexFunc(r.queued, func(q Input) bool { return q.ID == id })
	if i < 0 {
		return errors.New("这条消息已经发出去了")
	}
	r.queued = slices.Delete(r.queued, i, i+1)
	r.publishLocked()
	return nil
}

// SendNow 排队的消息马上发：能插话的插进这一轮；不能的排到最前面并停下这一轮。
func (r *Run) SendNow(id string) error {
	r.mu.Lock()
	i := slices.IndexFunc(r.queued, func(q Input) bool { return q.ID == id })
	if i < 0 {
		r.mu.Unlock()
		return errors.New("这条消息已经发出去了")
	}
	in := r.queued[i]
	r.queued = slices.Delete(r.queued, i, i+1)
	if _, ok := r.session.(Steerer); ok {
		r.publishLocked()
		r.mu.Unlock()
		return r.Steer(in)
	}
	r.queued = append([]Input{in}, r.queued...)
	r.publishLocked()
	r.mu.Unlock()
	return r.Interrupt()
}

// Interrupt 停下这一轮。
func (r *Run) Interrupt() error {
	r.mu.Lock()
	running := r.current != nil
	r.mu.Unlock()
	if !running {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), stepTimeout)
	defer cancel()
	return r.session.Interrupt(ctx)
}

// Respond 回应一个请求。
func (r *Run) Respond(req *v1.RespondAgentRequestRequest) error {
	r.mu.Lock()
	p, ok := r.requests[req.RequestId]
	if !ok {
		r.mu.Unlock()
		return errors.New("这个请求已经结束了")
	}
	r.forgetLocked(req.RequestId)
	r.active = time.Now()
	r.recordLocked(&v1.AgentEvent{Parent: p.parent, Body: &v1.AgentEvent_RequestUpdate{RequestUpdate: &v1.AgentRequestUpdate{
		Id:       req.RequestId,
		Outcome:  v1.AgentRequestOutcome_AGENT_REQUEST_OUTCOME_ANSWERED,
		Decision: req.Decision,
		Answers:  req.Answers,
		Feedback: req.Feedback,
		Granted:  req.Granted,
		Scope:    req.Scope,
	}}})
	r.publishLocked()
	r.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), stepTimeout)
	defer cancel()
	return r.session.Respond(ctx, req.RequestId, req)
}

// SetLive 改实时状态并推送（比如换了权限模式）。
func (r *Run) SetLive(update func(s *v1.AgentLiveState)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	update(r.live)
	r.publishLocked()
}

// Notice 记一条系统提示。
func (r *Run) Notice(n *v1.AgentNotice) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.recordLocked(&v1.AgentEvent{Body: &v1.AgentEvent_Notice{Notice: n}})
}

func (r *Run) beginLocked(in Input) {
	t := &turn{id: in.ID, started: time.Now(), files: map[string]struct{}{}}
	r.current = t
	r.active = time.Now()
	r.recent = nil
	r.recordLocked(&v1.AgentEvent{Body: &v1.AgentEvent_User{User: r.session.Message(in)}})
	r.publishLocked()
	r.out.push(func() {
		ctx, cancel := context.WithTimeout(context.Background(), stepTimeout)
		id, err := r.session.Send(ctx, in)
		cancel()
		if err != nil {
			(*runHandler)(r).TurnEnded(&v1.AgentTurn{Status: v1.AgentTurnStatus_AGENT_TURN_STATUS_FAILED, Error: err.Error()})
			return
		}
		if id == in.ID {
			return
		}
		// Agent 给这条消息另起了 id：页面上换成它，这一轮也按它记
		r.mu.Lock()
		if r.current == t {
			t.id = id
		}
		m := r.session.Message(in)
		m.Id, m.LocalId = id, in.ID
		r.recordLocked(&v1.AgentEvent{Body: &v1.AgentEvent_User{User: m}})
		r.mu.Unlock()
	})
}

func (r *Run) statusLocked() v1.AgentRunStatus {
	asking := false
	for _, id := range r.asked {
		if r.requests[id].request.Kind != v1.AgentRequestKind_AGENT_REQUEST_KIND_QUESTION {
			return v1.AgentRunStatus_AGENT_RUN_STATUS_WAITING
		}
		asking = true
	}
	switch {
	case asking:
		return v1.AgentRunStatus_AGENT_RUN_STATUS_ASKING
	case r.current != nil:
		return v1.AgentRunStatus_AGENT_RUN_STATUS_RUNNING
	default:
		return v1.AgentRunStatus_AGENT_RUN_STATUS_IDLE
	}
}

func (r *Run) liveLocked() *v1.AgentLiveState {
	s := proto.Clone(r.live).(*v1.AgentLiveState)
	s.Status = r.statusLocked()
	s.Queue = make([]*v1.AgentQueuedMessage, 0, len(r.queued))
	for _, q := range r.queued {
		s.Queue = append(s.Queue, &v1.AgentQueuedMessage{Id: q.ID, Text: q.Text})
	}
	s.Requests = make([]*v1.AgentEvent, 0, len(r.asked))
	for _, id := range r.asked {
		p := r.requests[id]
		s.Requests = append(s.Requests, &v1.AgentEvent{Parent: p.parent, Body: &v1.AgentEvent_Request{Request: p.request}})
	}
	return s
}

func (r *Run) publishLocked() {
	s := r.liveLocked()
	r.out.push(func() { r.sink.State(s) })
}

func (r *Run) recordLocked(e *v1.AgentEvent) {
	e.Time = timestamppb.Now()
	r.recent = append(r.recent, e)
	r.out.push(func() { r.sink.Event(e) })
}

func (r *Run) forgetLocked(id string) {
	delete(r.requests, id)
	r.asked = slices.DeleteFunc(r.asked, func(x string) bool { return x == id })
}

// cancelRequestsLocked 这一轮结束或进程结束：没回应的请求作废。
func (r *Run) cancelRequestsLocked() {
	for _, id := range r.asked {
		p := r.requests[id]
		r.recordLocked(&v1.AgentEvent{Parent: p.parent, Body: &v1.AgentEvent_RequestUpdate{RequestUpdate: &v1.AgentRequestUpdate{
			Id: id, Outcome: v1.AgentRequestOutcome_AGENT_REQUEST_OUTCOME_CANCELLED,
		}}})
	}
	clear(r.requests)
	r.asked = nil
}

func (r *Run) exit() {
	r.exitOnce.Do(func() {
		r.mu.Lock()
		r.alive = false
		r.cancelRequestsLocked()
		if r.current != nil {
			t := &v1.AgentTurn{MessageId: r.current.id, Status: v1.AgentTurnStatus_AGENT_TURN_STATUS_FAILED, Error: ErrExited.Error(),
				DurationMs: time.Since(r.current.started).Milliseconds(), Files: sortedKeys(r.current.files), Ref: r.current.ref}
			r.current = nil
			r.recordLocked(&v1.AgentEvent{Body: &v1.AgentEvent_Turn{Turn: t}})
			r.out.push(func() { r.sink.TurnEnded(t) })
		}
		r.queued = nil
		r.publishLocked()
		r.mu.Unlock()
		r.out.close()
	})
}

// runHandler 接会话报上来的东西。
type runHandler Run

func (h *runHandler) run() *Run { return (*Run)(h) }

func (h *runHandler) Event(e *v1.AgentEvent) {
	r := h.run()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.active = time.Now()
	if tool := e.GetTool(); tool != nil && r.current != nil && tool.Kind == v1.AgentToolKind_AGENT_TOOL_KIND_EDIT {
		for _, p := range tool.Paths {
			r.current.files[p] = struct{}{}
		}
	}
	r.recordLocked(e)
}

func (h *runHandler) Delta(d *v1.AgentDelta) {
	r := h.run()
	r.mu.Lock()
	r.active = time.Now()
	r.mu.Unlock()
	r.out.push(func() { r.sink.Delta(d) })
}

func (h *runHandler) Request(parent string, req *v1.AgentRequest) {
	r := h.run()
	r.mu.Lock()
	defer r.mu.Unlock()
	if req.Id == "" {
		req.Id = uuid.NewString()
	}
	if _, dup := r.requests[req.Id]; !dup {
		r.asked = append(r.asked, req.Id)
	}
	r.requests[req.Id] = pendingRequest{parent: parent, request: req}
	r.active = time.Now()
	r.recordLocked(&v1.AgentEvent{Parent: parent, Body: &v1.AgentEvent_Request{Request: req}})
	r.publishLocked()
}

func (h *runHandler) Withdraw(id string) {
	r := h.run()
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.requests[id]
	if !ok {
		return
	}
	r.forgetLocked(id)
	r.recordLocked(&v1.AgentEvent{Parent: p.parent, Body: &v1.AgentEvent_RequestUpdate{RequestUpdate: &v1.AgentRequestUpdate{
		Id: id, Outcome: v1.AgentRequestOutcome_AGENT_REQUEST_OUTCOME_WITHDRAWN,
	}}})
	r.publishLocked()
}

func (h *runHandler) TurnStarted(ref string) {
	r := h.run()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.current == nil {
		// Agent 自己开始的一轮（比如朝目标接着做），前面没有用户消息
		r.current = &turn{started: time.Now(), files: map[string]struct{}{}}
		r.publishLocked()
	}
	r.current.ref = ref
	r.active = time.Now()
}

func (h *runHandler) TurnEnded(t *v1.AgentTurn) {
	r := h.run()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.current == nil {
		return
	}
	r.cancelRequestsLocked()
	t.MessageId = r.current.id
	if t.Ref == "" {
		t.Ref = r.current.ref
	}
	if t.DurationMs == 0 {
		t.DurationMs = time.Since(r.current.started).Milliseconds()
	}
	if len(t.Files) == 0 {
		t.Files = sortedKeys(r.current.files)
	}
	if t.CostUsd > 0 {
		r.live.CostUsd = t.CostUsd
	}
	r.current = nil
	r.active = time.Now()
	r.recordLocked(&v1.AgentEvent{Body: &v1.AgentEvent_Turn{Turn: t}})
	r.out.push(func() { r.sink.TurnEnded(t) })
	if len(r.queued) > 0 && r.alive {
		next := r.queued[0]
		r.queued = r.queued[1:]
		r.beginLocked(next)
		return
	}
	r.publishLocked()
}

func (h *runHandler) SessionID(id string) {
	r := h.run()
	r.out.push(func() { r.sink.SessionID(id) })
}

func (h *runHandler) Limits(l *v1.AgentLimits) {
	r := h.run()
	r.out.push(func() { r.sink.Limits(l) })
}

func (h *runHandler) Live(update func(s *v1.AgentLiveState)) {
	h.run().SetLive(update)
}

func sortedKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// queue 按顺序在一个协程里执行交给它的事，push 不阻塞。
type queue struct {
	mu     sync.Mutex
	items  []func()
	wake   chan struct{}
	closed bool
	done   chan struct{}
}

func newQueue() *queue {
	q := &queue{wake: make(chan struct{}, 1), done: make(chan struct{})}
	go q.loop()
	return q
}

func (q *queue) push(fn func()) {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.items = append(q.items, fn)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// close 执行完已经交来的事就停。
func (q *queue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *queue) loop() {
	defer close(q.done)
	for {
		q.mu.Lock()
		items := q.items
		q.items = nil
		closed := q.closed
		q.mu.Unlock()
		for _, fn := range items {
			fn()
		}
		if len(items) > 0 {
			continue
		}
		if closed {
			return
		}
		<-q.wake
	}
}

// ErrPoolClosed Momoko 正在停止。
var ErrPoolClosed = errors.New("Momoko 正在停止")

// Pool 有进程在跑的会话：同一个会话同时只启动一次；空闲太久的自动结束。进程结束（不管为什么）就从池里移除。
type Pool struct {
	mu       sync.Mutex
	live     map[string]*Run
	starting map[string]chan struct{}
	idle     time.Duration
	closed   bool
	stop     chan struct{}
}

// NewPool idle 是空闲多久后结束（0 为不自动结束）。
func NewPool(idle time.Duration) *Pool {
	p := &Pool{live: map[string]*Run{}, starting: map[string]chan struct{}{}, idle: idle, stop: make(chan struct{})}
	go p.reap()
	return p
}

// SetIdle 改空闲时长。
func (p *Pool) SetIdle(idle time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.idle = idle
}

// Get 这个会话正在跑的进程。
func (p *Pool) Get(id string) (*Run, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r, ok := p.live[id]
	return r, ok
}

// Snapshot 现在所有在跑的进程。
func (p *Pool) Snapshot() map[string]*Run {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make(map[string]*Run, len(p.live))
	for id, r := range p.live {
		out[id] = r
	}
	return out
}

// Ensure 保证这个会话有进程：有就直接用；没有就调用 start 起一个。同一个会话同时只起一次，后来的等前面那次。
func (p *Pool) Ensure(ctx context.Context, id string, start func() (*Run, error)) (*Run, error) {
	for {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return nil, ErrPoolClosed
		}
		if r, ok := p.live[id]; ok {
			p.mu.Unlock()
			return r, nil
		}
		if wait, ok := p.starting[id]; ok {
			p.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		done := make(chan struct{})
		p.starting[id] = done
		p.mu.Unlock()

		r, err := start()

		p.mu.Lock()
		delete(p.starting, id)
		if err == nil {
			p.live[id] = r
		}
		p.mu.Unlock()
		close(done)
		if err != nil {
			return nil, err
		}
		go p.watch(id, r)
		return r, nil
	}
}

// watch 进程结束时移除（同一个会话可能已经换成了新的进程）。
func (p *Pool) watch(id string, r *Run) {
	<-r.Done()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.live[id] == r {
		delete(p.live, id)
	}
}

// Remove 结束这个会话的进程。
func (p *Pool) Remove(id string) {
	p.mu.Lock()
	r, ok := p.live[id]
	if ok {
		delete(p.live, id)
	}
	p.mu.Unlock()
	if ok {
		r.Shutdown()
	}
}

// Close 结束所有进程，之后不能再起。
func (p *Pool) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	close(p.stop)
	all := make([]*Run, 0, len(p.live))
	for id, r := range p.live {
		all = append(all, r)
		delete(p.live, id)
	}
	p.mu.Unlock()
	for _, r := range all {
		r.Shutdown()
	}
}

// reap 每分钟结束空闲超过设定时长的进程。
func (p *Pool) reap() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-p.stop:
			return
		case <-ticker.C:
		}
		p.mu.Lock()
		var stale []*Run
		if p.idle > 0 {
			for id, r := range p.live {
				if !r.Busy() && time.Since(r.ActiveAt()) > p.idle {
					stale = append(stale, r)
					delete(p.live, id)
				}
			}
		}
		p.mu.Unlock()
		for _, r := range stale {
			r.Shutdown()
		}
	}
}
