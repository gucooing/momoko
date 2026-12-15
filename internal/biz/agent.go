package biz

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/pkg/agentapi"
	"momoko/pkg/agentapi/anthropic"
	"momoko/pkg/agentapi/deepseek"
	"momoko/pkg/agentapi/openai"
	"momoko/pkg/agentfs"
	"momoko/pkg/agentgit"
	"momoko/pkg/agenthub"
	"momoko/pkg/agentinstall"
	"momoko/pkg/agentproc"
	"momoko/pkg/agentproxy"
	"momoko/pkg/agentrun"
	"momoko/pkg/agentsandbox"
	"momoko/pkg/agentskill"
	"momoko/pkg/common"
	"momoko/pkg/response"
	"momoko/pkg/shellcore"
)

const (
	// AgentStreamPath 会话推送的 WebSocket（?thread=<会话 id>；不带时只收列表变化）。
	AgentStreamPath = "/api/v1/agent/stream"

	agentTitleRunes   = 40
	agentStartTimeout = 2 * time.Minute
	agentStepTimeout  = 90 * time.Second
	// 读、列、删 Agent 自己的会话（要启动 Agent 的会多等一会）
	agentReadTimeout  = 2 * time.Minute
	agentAttachMax    = 64 << 20
	agentWriteTimeout = 30 * time.Second
	// 同步时 Agent 那边的会话比快照新这么多以上，才算在别处聊过
	agentSyncSlack = 10 * time.Second
)

// AgentThreadRecord 一个会话的快照：界面看到的字段，加上接着跑要用的。
type AgentThreadRecord struct {
	// Thread 存着的字段（名称、状态在这里补）
	Thread *v1.AgentThread
	// RemoteID Agent 自己的会话 id
	RemoteID string
	// ForkFrom 还没开始的复刻：从 Agent 的这个会话分出来
	ForkFrom string
	// CutAt 退回、复刻到这条用户消息之前：Agent 那边下一轮写完之前，记录只显示到它前面
	CutAt string
	// ResumeAt 下次启动时 Agent 接到这里为止（用户消息上的 ref）
	ResumeAt string
}

// AgentRepo 会话的快照（索引和状态）。会话的内容在 Agent 自己那里，不存。
type AgentRepo interface {
	ListThreads(ctx context.Context, archived bool) ([]*AgentThreadRecord, error)
	GetThread(ctx context.Context, id string) (*AgentThreadRecord, error)
	CreateThread(ctx context.Context, r *AgentThreadRecord) error
	SaveThreadOptions(ctx context.Context, id, accountID string, o *v1.AgentOptions) error
	RenameThread(ctx context.Context, id, title string) error
	PinThread(ctx context.Context, id string, pinned bool) error
	ArchiveThreads(ctx context.Context, ids []string, archived bool) error
	DeleteThreads(ctx context.Context, ids []string) error
	TouchThread(ctx context.Context, id string) error
	// SetRemote Agent 定下了自己的会话 id：还没开始的复刻已经生效
	SetRemote(ctx context.Context, id, remote string) error
	// SetCut 退回：下次启动时接着 remote 到 resumeAt 为止，记录在 cutAt 之前截断（remote 为空为重新开始）
	SetCut(ctx context.Context, id, remote, cutAt, resumeAt string) error
	// ClearCut Agent 写完了退回之后的一轮，记录不用再截断
	ClearCut(ctx context.Context, id string) error
	CountThreads(ctx context.Context) (*AgentSessionCounts, error)
	// RemoteThreads 一个 Agent 的会话快照，按 Agent 自己的会话 id（同步时对照）
	RemoteThreads(ctx context.Context, agentID string) (map[string]*AgentThreadRecord, error)
	// SyncThread 在别处聊过：标题和时间换成 Agent 那边的
	SyncThread(ctx context.Context, id, title string, updated time.Time) error
}

// AgentUsecase 会话：开会话、发消息、批准、退回、复刻、同步，管着在跑的 Agent 进程，把它们报上来的事推送给页面。
// 会话的内容只在 Agent 自己那里：打开哪个会话才读这一个会话的记录，正在跑的新内容只推送、不落库。
// 会话不分用户：有权限的人看到、操作的是同一份。
type AgentUsecase struct {
	repo    AgentRepo
	setting *AgentSettingUsecase
	files   *FileUsecase
	log     *log.Helper
	pool    *agentrun.Pool
	hub     *agenthub.Hub[*v1.AgentStreamMessage]
	// syncing 同一时间只同步一次，免得同一个会话被加两遍
	syncing sync.Mutex
}

func NewAgentUsecase(repo AgentRepo, setting *AgentSettingUsecase, files *FileUsecase, logger log.Logger) (*AgentUsecase, func(), error) {
	rs, err := setting.RunSettings(context.Background())
	if err != nil {
		return nil, nil, err
	}
	uc := &AgentUsecase{
		repo:    repo,
		setting: setting,
		files:   files,
		log:     log.NewHelper(log.With(logger, "module", "biz/agent")),
		pool:    agentrun.NewPool(time.Duration(rs.IdleMinutes) * time.Minute),
		hub:     agenthub.New[*v1.AgentStreamMessage](),
	}
	setting.attach(uc)
	return uc, func() {
		uc.pool.Close()
		uc.hub.Close()
	}, nil
}

// —— 给设置用的（agentRuntime）——

func (uc *AgentUsecase) sessionCounts(ctx context.Context) (*AgentSessionCounts, error) {
	return uc.repo.CountThreads(ctx)
}

// restartWhere 结束符合条件的会话的进程，下次发消息时按新的配置接着原来的会话。
func (uc *AgentUsecase) restartWhere(match func(t *v1.AgentThread) bool) {
	ctx, cancel := context.WithTimeout(context.Background(), agentWriteTimeout)
	defer cancel()
	for id := range uc.pool.Snapshot() {
		rec, err := uc.repo.GetThread(ctx, id)
		if err != nil {
			uc.log.Errorf("read thread %s: %v", id, err)
			continue
		}
		if match(rec.Thread) {
			uc.pool.Remove(id)
		}
	}
}

func (uc *AgentUsecase) restartAgent(agentID string) {
	uc.restartWhere(func(t *v1.AgentThread) bool { return t.AgentId == agentID })
}

// restartOfficial 用这个 Agent 官方账号的会话重启（官方账号的设置变了）。
func (uc *AgentUsecase) restartOfficial(agentID string) {
	uc.restartWhere(func(t *v1.AgentThread) bool { return t.AgentId == agentID && t.GetAccount().GetAccountId() == "" })
}

func (uc *AgentUsecase) restartAccount(accountID string) {
	uc.restartWhere(func(t *v1.AgentThread) bool { return t.GetAccount().GetAccountId() == accountID })
}

func (uc *AgentUsecase) applyRunSettings(s *v1.AgentRunSettings) {
	uc.pool.SetIdle(time.Duration(s.IdleMinutes) * time.Minute)
}

// —— 目录 ——

// threadDir 会话自己的文件：上传的附件（attachments/）。
func (uc *AgentUsecase) threadDir(id string, sub ...string) string {
	return filepath.Join(append([]string{uc.setting.root, "threads", id}, sub...)...)
}

// —— 推送 ——

func (uc *AgentUsecase) publish(thread string, e *v1.AgentEvent) {
	if e.Time == nil {
		e.Time = timestamppb.Now()
	}
	uc.hub.Publish(thread, &v1.AgentStreamMessage{ThreadId: thread, Body: &v1.AgentStreamMessage_Event{Event: e}})
}

// reload 会话的记录变了（退回），在看的页面重新读。
func (uc *AgentUsecase) reload(thread string) {
	uc.hub.Publish(thread, &v1.AgentStreamMessage{ThreadId: thread, Body: &v1.AgentStreamMessage_Reload{Reload: true}})
}

// notice 一条系统提示：进程在跑时按它的事件顺序推送。
func (uc *AgentUsecase) notice(thread string, n *v1.AgentNotice) {
	if run, ok := uc.pool.Get(thread); ok {
		run.Notice(n)
		return
	}
	uc.publish(thread, &v1.AgentEvent{Body: &v1.AgentEvent_Notice{Notice: n}})
}

func (uc *AgentUsecase) broadcastThreads() {
	uc.hub.Broadcast(&v1.AgentStreamMessage{Body: &v1.AgentStreamMessage_ThreadsChanged{ThreadsChanged: true}})
}

// broadcastLimits 一个 Agent 存着的官方账号用量限额变了，推给在看的页面。
func (uc *AgentUsecase) broadcastLimits(agent string, limits *v1.AgentLimits) {
	uc.hub.Broadcast(&v1.AgentStreamMessage{Body: &v1.AgentStreamMessage_LimitsChanged{
		LimitsChanged: &v1.AgentLimitsChanged{AgentId: agent, Limits: limits},
	}})
}

// Subscribe 订阅一个会话的推送（thread 为空只收列表变化）。
func (uc *AgentUsecase) Subscribe(thread string) *agenthub.Sub[*v1.AgentStreamMessage] {
	return uc.hub.Subscribe(thread)
}

func (uc *AgentUsecase) Unsubscribe(s *agenthub.Sub[*v1.AgentStreamMessage]) { uc.hub.Unsubscribe(s) }

// threadSink 一个在跑的会话报上来的事：推送、发通知、更新快照。按顺序在同一个协程里调用。
type threadSink struct {
	uc    *AgentUsecase
	id    string
	title string
	// agent 会话的 Agent；official 用的是它自己登录的官方账号（报上来的用量限额算它的）
	agent    string
	official bool
	status   v1.AgentRunStatus
	// cut 退回、复刻还没生效：Agent 写完下一轮后清掉
	cut bool
}

func (s *threadSink) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), agentWriteTimeout)
}

func (s *threadSink) Event(e *v1.AgentEvent) {
	s.uc.publish(s.id, e)
	ctx, cancel := s.ctx()
	defer cancel()
	switch b := e.Body.(type) {
	case *v1.AgentEvent_User:
		if !b.User.Steer && b.User.LocalId == "" {
			s.touch(ctx)
		}
	case *v1.AgentEvent_Turn:
		s.touch(ctx)
	}
}

func (s *threadSink) touch(ctx context.Context) {
	if err := s.uc.repo.TouchThread(ctx, s.id); err != nil {
		s.uc.log.Errorf("touch thread %s: %v", s.id, err)
	}
	s.uc.broadcastThreads()
}

func (s *threadSink) Delta(d *v1.AgentDelta) {
	s.uc.hub.Publish(s.id, &v1.AgentStreamMessage{ThreadId: s.id, Body: &v1.AgentStreamMessage_Delta{Delta: d}})
}

func (s *threadSink) State(st *v1.AgentLiveState) {
	s.uc.hub.Publish(s.id, &v1.AgentStreamMessage{ThreadId: s.id, Body: &v1.AgentStreamMessage_State{State: st}})
	if st.Status != s.status {
		s.status = st.Status
		s.uc.broadcastThreads()
	}
}

// Limits Agent 随回复报的官方账号用量限额：存进 Agent 的那一份（用第三方接口的会话不算），推给在看的页面。
func (s *threadSink) Limits(l *v1.AgentLimits) {
	if !s.official {
		return
	}
	ctx, cancel := s.ctx()
	defer cancel()
	limits, err := s.uc.setting.ReportLimits(ctx, s.agent, l)
	if err != nil {
		s.uc.log.Errorf("save limits of agent %s: %v", s.agent, err)
		return
	}
	s.uc.broadcastLimits(s.agent, limits)
}

func (s *threadSink) SessionID(id string) {
	ctx, cancel := s.ctx()
	defer cancel()
	if err := s.uc.repo.SetRemote(ctx, s.id, id); err != nil {
		s.uc.log.Errorf("save remote session of thread %s: %v", s.id, err)
	}
}

func (s *threadSink) TurnEnded(t *v1.AgentTurn) {
	if !s.cut || t.Status == v1.AgentTurnStatus_AGENT_TURN_STATUS_FAILED {
		return
	}
	ctx, cancel := s.ctx()
	defer cancel()
	if err := s.uc.repo.ClearCut(ctx, s.id); err != nil {
		s.uc.log.Errorf("thread %s: clear cut: %v", s.id, err)
		return
	}
	s.cut = false
}

// —— 进程 ——

// ensure 保证会话有进程：没有就按会话的 Agent、账户和选项启动（接着 Agent 自己的会话，或者从复刻、退回的位置接着）。
func (uc *AgentUsecase) ensure(ctx context.Context, rec *AgentThreadRecord) (*agentrun.Run, error) {
	t := rec.Thread
	run, err := uc.pool.Ensure(ctx, t.Id, func() (*agentrun.Run, error) {
		st, err := uc.setting.SessionStart(ctx, t.AgentId, t.GetAccount().GetAccountId(), t.Cwd, t.Servers)
		if err != nil {
			return nil, err
		}
		caps := st.Adapter.Capabilities()
		l := st.Launch
		l.Options = t.Options
		if caps.Budget {
			l.Budget = t.BudgetUsd
		}
		switch {
		case rec.ForkFrom != "":
			l.ForkFrom, l.ResumeAt = rec.ForkFrom, rec.ResumeAt
		case rec.RemoteID != "" && caps.Resume:
			l.Resume, l.ResumeAt = rec.RemoteID, rec.ResumeAt
		}
		sink := &threadSink{uc: uc, id: t.Id, title: t.Title, agent: t.AgentId, official: t.GetAccount().GetAccountId() == "",
			status: v1.AgentRunStatus_AGENT_RUN_STATUS_IDLE, cut: rec.CutAt != ""}
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), agentStartTimeout)
		defer cancel()
		run, err := agentrun.Start(sctx, st.Adapter, l, sink)
		if err != nil {
			return nil, response.BadRequest(err.Error())
		}
		go func() {
			<-run.Done()
			uc.broadcastThreads()
		}()
		uc.broadcastThreads()
		return run, nil
	})
	if errors.Is(err, agentrun.ErrPoolClosed) {
		return nil, response.BadRequest(err.Error())
	}
	return run, err
}

// live 正在跑的进程。
func (uc *AgentUsecase) live(id string) (*agentrun.Run, error) {
	run, ok := uc.pool.Get(id)
	if !ok {
		return nil, ErrAgentNotRunning
	}
	return run, nil
}

func runErr(err error) error {
	if err == nil {
		return nil
	}
	return response.BadRequest(err.Error())
}

// —— 会话 ——

func (uc *AgentUsecase) thread(ctx context.Context, id string) (*AgentThreadRecord, error) {
	rec, err := uc.repo.GetThread(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentThreadNotFound)
	}
	return rec, nil
}

// present 补上 Agent、工作区、账户的名称和进程的状态。
func (uc *AgentUsecase) present(rec *AgentThreadRecord, names *agentNames) *v1.AgentThread {
	t := rec.Thread
	if a, ok := names.agents[t.AgentId]; ok {
		t.AgentName, t.Adapter = a.Name, a.Adapter
	}
	t.ProjectName = names.projects[t.ProjectId]
	t.AccountName = names.accounts[t.GetAccount().GetAccountId()]
	t.Status = v1.AgentRunStatus_AGENT_RUN_STATUS_IDLE
	if run, ok := uc.pool.Get(t.Id); ok {
		t.Live, t.Status, t.Waiting = true, run.Status(), run.Waiting()
	}
	return t
}

func (uc *AgentUsecase) presentOne(ctx context.Context, rec *AgentThreadRecord) (*v1.AgentThread, error) {
	names, err := uc.setting.names(ctx)
	if err != nil {
		return nil, err
	}
	return uc.present(rec, names), nil
}

func (uc *AgentUsecase) ListThreads(ctx context.Context, archived bool) ([]*v1.AgentThread, error) {
	list, err := uc.repo.ListThreads(ctx, archived)
	if err != nil {
		return nil, ErrSystem(err)
	}
	names, err := uc.setting.names(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*v1.AgentThread, 0, len(list))
	for _, rec := range list {
		out = append(out, uc.present(rec, names))
	}
	return out, nil
}

func (uc *AgentUsecase) GetThread(ctx context.Context, id string) (*v1.AgentThread, error) {
	rec, err := uc.thread(ctx, id)
	if err != nil {
		return nil, err
	}
	return uc.presentOne(ctx, rec)
}

// history 会话记录的一页，从 Agent 那里读（before 为空读最新的一页）：进程在跑时用它读，不然按 Agent 的做法读
// （还没开始的复刻读复刻来源）。退回、复刻还没生效时截到那条消息之前：比它新的整页不要，接着往前读到它为止。
func (uc *AgentUsecase) history(ctx context.Context, rec *AgentThreadRecord, before string) (agentrun.Page, error) {
	read, err := uc.pageReader(ctx, rec)
	if err != nil || read == nil {
		return agentrun.Page{}, err
	}
	page, err := read(before)
	if err != nil || rec.CutAt == "" || before != "" {
		// 更早的页都在截断的那条之前
		return page, err
	}
	newest := page
	for {
		for i, e := range page.Events {
			if u := e.GetUser(); u != nil && !u.Steer && u.Id == rec.CutAt {
				page.Events = page.Events[:i]
				return page, nil
			}
		}
		if page.Older == "" {
			// 没找到那条消息：照原样给最新的一页
			return newest, nil
		}
		if page, err = read(page.Older); err != nil {
			return agentrun.Page{}, err
		}
	}
}

// pageReader 读这个会话记录一页的办法；会话还没开始（没有 Agent 自己的会话）时为 nil。
func (uc *AgentUsecase) pageReader(ctx context.Context, rec *AgentThreadRecord) (func(before string) (agentrun.Page, error), error) {
	if run, ok := uc.pool.Get(rec.Thread.Id); ok && run.Session().ID() != "" {
		return func(before string) (agentrun.Page, error) {
			page, err := run.History(ctx, before)
			return page, readErr(err)
		}, nil
	}
	source := rec.RemoteID
	if source == "" {
		source = rec.ForkFrom
	}
	if source == "" {
		return nil, nil
	}
	_, ad, l, err := uc.setting.agentLaunch(ctx, rec.Thread.AgentId, rec.Thread.Cwd)
	if err != nil {
		return nil, err
	}
	return func(before string) (agentrun.Page, error) {
		rctx, cancel := context.WithTimeout(ctx, agentReadTimeout)
		defer cancel()
		page, err := ad.Read(rctx, l, source, before)
		return page, readErr(err)
	}, nil
}

func readErr(err error) error {
	if errors.Is(err, agentrun.ErrUnsupported) {
		return response.BadRequest("这个 Agent 读不了以前的记录")
	}
	if err != nil {
		return runErr(err)
	}
	return nil
}

// History 打开会话、往前翻时读它记录的一页（只读这一个会话）。
func (uc *AgentUsecase) History(ctx context.Context, id, before string) (agentrun.Page, error) {
	rec, err := uc.thread(ctx, id)
	if err != nil {
		return agentrun.Page{}, err
	}
	return uc.history(ctx, rec, before)
}

// SubagentHistory 会话里一个子 Agent 自己的对话：Agent 单独记了的（Claude Code）从它那里读，别的返回空。
func (uc *AgentUsecase) SubagentHistory(ctx context.Context, id, subagent string) ([]*v1.AgentEvent, error) {
	rec, err := uc.thread(ctx, id)
	if err != nil {
		return nil, err
	}
	session := rec.RemoteID
	if run, ok := uc.pool.Get(id); ok && run.Session().ID() != "" {
		session = run.Session().ID()
	}
	if session == "" {
		return nil, nil
	}
	_, ad, l, err := uc.setting.agentLaunch(ctx, rec.Thread.AgentId, rec.Thread.Cwd)
	if err != nil {
		return nil, err
	}
	reader, ok := ad.(agentrun.SubagentReader)
	if !ok {
		return nil, nil
	}
	rctx, cancel := context.WithTimeout(ctx, agentReadTimeout)
	defer cancel()
	events, err := reader.ReadSubagent(rctx, l, session, subagent)
	if err != nil {
		return nil, runErr(err)
	}
	return events, nil
}

// message 会话记录里的一条用户消息（退回、复刻的位置）：从最新一页往前找。
func (uc *AgentUsecase) message(ctx context.Context, rec *AgentThreadRecord, messageID string) (*v1.AgentEvent, error) {
	before := ""
	for {
		page, err := uc.history(ctx, rec, before)
		if err != nil {
			return nil, err
		}
		for _, e := range page.Events {
			if u := e.GetUser(); u != nil && !u.Steer && u.Id == messageID {
				return e, nil
			}
		}
		if page.Older == "" {
			return nil, ErrAgentMessageNotFound
		}
		before = page.Older
	}
}

func (uc *AgentUsecase) LiveState(id string) *v1.AgentLiveState {
	if run, ok := uc.pool.Get(id); ok {
		return run.Live()
	}
	return &v1.AgentLiveState{Status: v1.AgentRunStatus_AGENT_RUN_STATUS_IDLE}
}

func titleOf(text string, atts []*v1.AgentAttachment) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if utf8.RuneCountInString(line) > agentTitleRunes {
				line = string([]rune(line)[:agentTitleRunes]) + "…"
			}
			return line
		}
	}
	for _, a := range atts {
		if a.Path != "" {
			return filepath.Base(a.Path)
		}
	}
	return "附件"
}

// workDir 一个工作区（空为服务器用户的主目录）的目录。
func (uc *AgentUsecase) workDir(ctx context.Context, projectID string) (*v1.AgentProject, string, error) {
	if projectID == "" {
		dir, err := home()
		return nil, dir, err
	}
	p, err := uc.setting.Project(ctx, projectID)
	if err != nil {
		return nil, "", err
	}
	if p.State != v1.AgentProjectState_AGENT_PROJECT_STATE_READY || !agentfs.IsDir(p.Path) {
		return nil, "", response.BadRequest("工作区的目录现在用不了")
	}
	return p, p.Path, nil
}

// CreateThread 新建会话并发出第一条消息。启动不了时会话不留下。
func (uc *AgentUsecase) CreateThread(ctx context.Context, userID string, req *v1.CreateAgentThreadRequest) (*v1.AgentThread, error) {
	a, err := uc.setting.Agent(ctx, req.AgentId)
	if err != nil {
		return nil, err
	}
	ad, err := adapterOf(a.Adapter)
	if err != nil {
		return nil, err
	}
	caps := ad.Capabilities()
	_, dir, err := uc.workDir(ctx, req.ProjectId)
	if err != nil {
		return nil, err
	}
	accountID := req.GetAccount().GetAccountId()
	if err := uc.setting.checkChoice(ctx, ad, accountID, req.Options); err != nil {
		return nil, err
	}
	if len(req.Servers) > 0 && !caps.Mcp || req.BudgetUsd > 0 && !caps.Budget {
		return nil, response.BadRequest(agentrun.ErrUnsupported.Error())
	}
	if req.BudgetUsd < 0 {
		return nil, response.BadRequest("花费上限要填一个大于 0 的数")
	}
	id := uuid.NewString()
	t := &v1.AgentThread{
		Id: id, Title: titleOf(req.Text, req.Attachments), AgentId: a.Id, ProjectId: req.ProjectId, Cwd: dir,
		Account: &v1.AgentAccountRef{AccountId: accountID}, Options: req.Options, Servers: req.Servers,
		BudgetUsd: req.BudgetUsd,
	}
	rec := &AgentThreadRecord{Thread: t}
	if err := uc.repo.CreateThread(ctx, rec); err != nil {
		uc.removeFiles(id)
		return nil, ErrSystem(err)
	}
	if err := uc.send(ctx, userID, rec, req.Text, req.Attachments); err != nil {
		uc.pool.Remove(id)
		if derr := uc.repo.DeleteThreads(ctx, []string{id}); derr != nil {
			uc.log.Errorf("delete thread %s: %v", id, derr)
		}
		uc.removeFiles(id)
		return nil, err
	}
	// 新会话就是照这个选择开的：下次新会话接着用它
	if err := uc.setting.repo.SaveAgentChoice(ctx, a.Id, &AgentChoiceRecord{AccountID: accountID, Options: req.Options, ChosenAt: time.Now()}); err != nil {
		uc.log.Errorf("save choice of agent %s: %v", a.Id, err)
	}
	uc.broadcastThreads()
	return uc.presentOne(ctx, rec)
}

// input 把消息和带的文件变成发给 Agent 的内容：上传的附件挪进会话目录，引用的工作目录里的文件换成绝对路径。
// 怎么交给 Agent 由各家照自己客户端的写法定；引用几行只给认这种写法的 Agent。
func (uc *AgentUsecase) input(ctx context.Context, userID string, rec *AgentThreadRecord, text string, atts []*v1.AgentAttachment) (agentrun.Input, error) {
	in := agentrun.Input{Text: strings.TrimSpace(text)}
	if in.Text == "" && len(atts) == 0 {
		return in, response.BadRequest("消息不能为空")
	}
	if len(atts) == 0 {
		return in, nil
	}
	caps, err := uc.capsOf(ctx, rec.Thread)
	if err != nil {
		return in, err
	}
	uploads := uc.threadDir(rec.Thread.Id, "attachments")
	for _, a := range atts {
		switch {
		case a.UploadId != "":
			path, err := uc.files.TakeUpload(ctx, userID, a.UploadId, uploads, agentAttachMax)
			if err != nil {
				return in, err
			}
			in.Files = append(in.Files, agentrun.File{Path: path, Name: filepath.Base(path), Image: agentImage(path)})
		case a.Path != "":
			path, err := agentfs.SafeJoin(rec.Thread.Cwd, a.Path)
			if err != nil {
				return in, response.BadRequest(err.Error())
			}
			f := agentrun.File{Path: path, Name: filepath.Base(path)}
			if a.LineFrom > 0 {
				if !caps.LineMentions {
					return in, runErr(agentrun.ErrUnsupported)
				}
				f.LineFrom, f.LineTo = a.LineFrom, max(a.LineTo, a.LineFrom)
			}
			in.Files = append(in.Files, f)
		default:
			return in, response.BadRequest("附件不对")
		}
	}
	return in, nil
}

// agentImage 上传的文件是不是 Agent 当图片收的格式（PNG、JPEG、GIF、WebP）；别的图片也按文件交给 Agent。
func agentImage(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	switch http.DetectContentType(head[:n]) {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	}
	return false
}

// send 发一条消息：进程没在跑时先启动。
func (uc *AgentUsecase) send(ctx context.Context, userID string, rec *AgentThreadRecord, text string, atts []*v1.AgentAttachment) error {
	run, err := uc.ensure(ctx, rec)
	if err != nil {
		return err
	}
	in, err := uc.input(ctx, userID, rec, text, atts)
	if err != nil {
		return err
	}
	_, err = run.Send(in)
	return runErr(err)
}

func (uc *AgentUsecase) Send(ctx context.Context, userID string, req *v1.SendAgentMessageRequest) error {
	rec, err := uc.thread(ctx, req.Id)
	if err != nil {
		return err
	}
	return uc.send(ctx, userID, rec, req.Text, req.Attachments)
}

func (uc *AgentUsecase) Steer(ctx context.Context, userID string, req *v1.SteerAgentThreadRequest) error {
	rec, err := uc.thread(ctx, req.Id)
	if err != nil {
		return err
	}
	run, err := uc.live(req.Id)
	if err != nil {
		return err
	}
	in, err := uc.input(ctx, userID, rec, req.Text, req.Attachments)
	if err != nil {
		return err
	}
	return runErr(run.Steer(in))
}

func (uc *AgentUsecase) Withdraw(req *v1.WithdrawAgentMessageRequest) error {
	run, err := uc.live(req.Id)
	if err != nil {
		return err
	}
	return runErr(run.Withdraw(req.MessageId))
}

func (uc *AgentUsecase) SendQueued(req *v1.SendQueuedAgentMessageRequest) error {
	run, err := uc.live(req.Id)
	if err != nil {
		return err
	}
	return runErr(run.SendNow(req.MessageId))
}

func (uc *AgentUsecase) Interrupt(id string) error {
	run, err := uc.live(id)
	if err != nil {
		return err
	}
	return runErr(run.Interrupt())
}

func (uc *AgentUsecase) Respond(req *v1.RespondAgentRequestRequest) error {
	run, err := uc.live(req.Id)
	if err != nil {
		return err
	}
	return runErr(run.Respond(req))
}

func (uc *AgentUsecase) StopTask(ctx context.Context, req *v1.StopAgentTaskRequest) error {
	run, err := uc.live(req.Id)
	if err != nil {
		return err
	}
	stopper, ok := run.Session().(agentrun.TaskStopper)
	if !ok {
		return runErr(agentrun.ErrUnsupported)
	}
	return runErr(stopper.StopTask(ctx, req.TaskId))
}

// UpdateOptions 换账户或选项。选项能中途改的马上改；换账户、换中途改不了的选项要结束进程，下一条消息再启动、接着原来的会话，
// 所以要等这一轮结束。
func (uc *AgentUsecase) UpdateOptions(ctx context.Context, req *v1.UpdateAgentThreadOptionsRequest) (*v1.AgentThread, error) {
	rec, err := uc.thread(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	t := rec.Thread
	a, err := uc.setting.Agent(ctx, t.AgentId)
	if err != nil {
		return nil, err
	}
	ad, err := adapterOf(a.Adapter)
	if err != nil {
		return nil, err
	}
	accountID := req.GetAccount().GetAccountId()
	if err := uc.setting.checkChoice(ctx, ad, accountID, req.Options); err != nil {
		return nil, err
	}
	accountChanged := accountID != t.GetAccount().GetAccountId()
	optionsChanged := !proto.Equal(req.Options, t.Options)
	modeChanged := req.GetOptions().GetPermissionMode() != t.GetOptions().GetPermissionMode() ||
		req.GetOptions().GetSandbox() != t.GetOptions().GetSandbox() || req.GetOptions().GetAcpMode() != t.GetOptions().GetAcpMode()
	run, live := uc.pool.Get(t.Id)
	if live && optionsChanged && !accountChanged {
		if setter, ok := run.Session().(agentrun.OptionSetter); ok {
			sctx, cancel := context.WithTimeout(ctx, agentStepTimeout)
			err := setter.SetOptions(sctx, req.Options)
			cancel()
			if err != nil && !errors.Is(err, agentrun.ErrRestart) {
				return nil, runErr(err)
			}
			live = err != nil
		}
	}
	if live && (accountChanged || optionsChanged) {
		if run.Busy() {
			return nil, runErr(agentrun.ErrBusy)
		}
		uc.pool.Remove(t.Id)
	}
	if err := uc.repo.SaveThreadOptions(ctx, t.Id, accountID, req.Options); err != nil {
		return nil, ErrSystem(err)
	}
	if accountChanged {
		uc.notice(t.Id, &v1.AgentNotice{Kind: v1.AgentNoticeKind_AGENT_NOTICE_KIND_ACCOUNT_CHANGED})
	}
	if modeChanged {
		uc.notice(t.Id, &v1.AgentNotice{Kind: v1.AgentNoticeKind_AGENT_NOTICE_KIND_MODE_CHANGED})
	}
	uc.broadcastThreads()
	return uc.GetThread(ctx, t.Id)
}

func (uc *AgentUsecase) Rename(ctx context.Context, id, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return response.BadRequest("标题不能为空")
	}
	if err := uc.repo.RenameThread(ctx, id, title); err != nil {
		return settingErr(err, ErrAgentThreadNotFound)
	}
	uc.broadcastThreads()
	return nil
}

func (uc *AgentUsecase) Pin(ctx context.Context, id string, pinned bool) error {
	if err := uc.repo.PinThread(ctx, id, pinned); err != nil {
		return settingErr(err, ErrAgentThreadNotFound)
	}
	uc.broadcastThreads()
	return nil
}

// idleOnly 分出能动的（没在跑这一轮的，顺便结束它们的进程）和在忙、跳过的。
func (uc *AgentUsecase) idleOnly(ids []string) (ok, skipped []string) {
	for _, id := range ids {
		if run, live := uc.pool.Get(id); live && run.Busy() {
			skipped = append(skipped, id)
			continue
		}
		uc.pool.Remove(id)
		ok = append(ok, id)
	}
	return ok, skipped
}

// Archive 归档或取消归档；在跑的跳过。
func (uc *AgentUsecase) Archive(ctx context.Context, ids []string, archived bool) ([]string, error) {
	ok, skipped := ids, []string(nil)
	if archived {
		ok, skipped = uc.idleOnly(ids)
	}
	if len(ok) > 0 {
		if err := uc.repo.ArchiveThreads(ctx, ok, archived); err != nil {
			return nil, ErrSystem(err)
		}
	}
	uc.broadcastThreads()
	return skipped, nil
}

// removeFiles 删掉会话自己的目录（附件、检查点）。
func (uc *AgentUsecase) removeFiles(id string) {
	if err := os.RemoveAll(uc.threadDir(id)); err != nil {
		uc.log.Errorf("remove thread dir %s: %v", id, err)
	}
}

// Delete 删掉会话：Agent 自己的会话（Agent 删不了的只删快照）、快照、附件、检查点；
// 在跑的跳过。
func (uc *AgentUsecase) Delete(ctx context.Context, ids []string) ([]string, error) {
	ok, skipped := uc.idleOnly(ids)
	for _, id := range ok {
		rec, err := uc.repo.GetThread(ctx, id)
		if gen.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, ErrSystem(err)
		}
		if rec.RemoteID != "" {
			_, ad, l, err := uc.setting.agentLaunch(ctx, rec.Thread.AgentId, rec.Thread.Cwd)
			if err != nil {
				return nil, err
			}
			dctx, cancel := context.WithTimeout(ctx, agentReadTimeout)
			err = ad.Delete(dctx, l, rec.RemoteID)
			cancel()
			if err != nil && !errors.Is(err, agentrun.ErrUnsupported) {
				return nil, response.BadRequest("「" + rec.Thread.Title + "」：" + err.Error())
			}
		}
		if err := uc.repo.DeleteThreads(ctx, []string{id}); err != nil {
			return nil, ErrSystem(err)
		}
		uc.removeFiles(id)
	}
	uc.broadcastThreads()
	return skipped, nil
}

// Sync 列一次工作区（空为主目录）里各个 Agent 自己的会话：新的加进来，在别处聊过的换成 Agent 那边的标题和时间。
// 上次检测时没装的 Agent、列不了会话的 Agent 不参与；某个 Agent 列不出来的，记下原因接着同步别的。
func (uc *AgentUsecase) Sync(ctx context.Context, projectID string) (*v1.SyncAgentThreadsResponse, error) {
	uc.syncing.Lock()
	defer uc.syncing.Unlock()
	_, dir, err := uc.workDir(ctx, projectID)
	if err != nil {
		return nil, err
	}
	agents, err := uc.setting.agents(ctx)
	if err != nil {
		return nil, err
	}
	out := &v1.SyncAgentThreadsResponse{}
	for _, a := range agents {
		if a.GetCheck().GetMissing() {
			continue
		}
		_, ad, l, err := uc.setting.agentLaunch(ctx, a.Id, dir)
		var list []agentrun.SessionInfo
		if err == nil {
			lctx, cancel := context.WithTimeout(ctx, agentReadTimeout)
			list, err = ad.List(lctx, l)
			cancel()
		}
		if errors.Is(err, agentrun.ErrUnsupported) {
			continue
		}
		if err != nil {
			out.Failures = append(out.Failures, &v1.AgentSyncFailure{AgentName: a.Name, Error: err.Error()})
			continue
		}
		known, err := uc.repo.RemoteThreads(ctx, a.Id)
		if err != nil {
			return nil, ErrSystem(err)
		}
		for _, s := range list {
			title := titleOf(s.Title, nil)
			if rec, ok := known[s.ID]; ok {
				if s.Updated.After(rec.Thread.UpdateTime.AsTime().Add(agentSyncSlack)) {
					if err := uc.repo.SyncThread(ctx, rec.Thread.Id, title, s.Updated); err != nil {
						return nil, ErrSystem(err)
					}
					out.Updated++
				}
				continue
			}
			t := &v1.AgentThread{
				Id: uuid.NewString(), Title: title, AgentId: a.Id, ProjectId: projectID, Cwd: dir,
				// 在别处开的会话用的是 Agent 自己的登录
				Account:    &v1.AgentAccountRef{},
				CreateTime: timestamppb.New(s.Created), UpdateTime: timestamppb.New(s.Updated),
			}
			if s.Updated.IsZero() {
				t.CreateTime, t.UpdateTime = timestamppb.Now(), timestamppb.Now()
			}
			if err := uc.repo.CreateThread(ctx, &AgentThreadRecord{Thread: t, RemoteID: s.ID}); err != nil {
				return nil, ErrSystem(err)
			}
			out.Added++
		}
	}
	uc.broadcastThreads()
	return out, nil
}

// Fork 复刻成一个新会话：到 messageID 这条消息之前（不给就是整段），工作目录不变。下一条消息发出时 Agent 才真正分出来。
func (uc *AgentUsecase) Fork(ctx context.Context, req *v1.ForkAgentThreadRequest) (*v1.AgentThread, error) {
	src, err := uc.thread(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	a, err := uc.setting.Agent(ctx, src.Thread.AgentId)
	if err != nil {
		return nil, err
	}
	ad, err := adapterOf(a.Adapter)
	if err != nil {
		return nil, err
	}
	if !ad.Capabilities().Fork {
		return nil, runErr(agentrun.ErrUnsupported)
	}
	if src.RemoteID == "" {
		return nil, response.BadRequest("这个会话还没开始，不能复刻")
	}
	t := proto.Clone(src.Thread).(*v1.AgentThread)
	t.Id, t.ForkedFrom, t.Pinned, t.Archived = uuid.NewString(), src.Thread.Title, false, false
	rec := &AgentThreadRecord{Thread: t, ForkFrom: src.RemoteID, CutAt: src.CutAt, ResumeAt: src.ResumeAt}
	if req.MessageId != "" {
		msg, err := uc.message(ctx, src, req.MessageId)
		if err != nil {
			return nil, err
		}
		rec.CutAt, rec.ResumeAt = req.MessageId, msg.Ref
		if msg.Ref == "" {
			// 从第一条消息之前复刻：一段新的对话
			rec.ForkFrom, rec.CutAt = "", ""
		}
	}
	if err := uc.repo.CreateThread(ctx, rec); err != nil {
		return nil, ErrSystem(err)
	}
	uc.broadcastThreads()
	return uc.presentOne(ctx, rec)
}

// capsOf 会话的 Agent 能做什么。
func (uc *AgentUsecase) capsOf(ctx context.Context, t *v1.AgentThread) (*v1.AgentCapabilities, error) {
	a, err := uc.setting.Agent(ctx, t.AgentId)
	if err != nil {
		return nil, err
	}
	ad, err := adapterOf(a.Adapter)
	if err != nil {
		return nil, err
	}
	return ad.Capabilities(), nil
}

// rewindTarget 要退回的会话、它的 Agent 能做什么和那条用户消息；这一轮还在跑时不能退回。
func (uc *AgentUsecase) rewindTarget(ctx context.Context, id, messageID string) (*AgentThreadRecord, *v1.AgentCapabilities, *v1.AgentEvent, error) {
	rec, err := uc.thread(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	if run, ok := uc.pool.Get(id); ok && run.Busy() {
		return nil, nil, nil, runErr(agentrun.ErrBusy)
	}
	caps, err := uc.capsOf(ctx, rec.Thread)
	if err != nil {
		return nil, nil, nil, err
	}
	msg, err := uc.message(ctx, rec, messageID)
	if err != nil {
		return nil, nil, nil, err
	}
	return rec, caps, msg, nil
}

// rewindFiles 用 Agent 自己的文件检查点还原用户消息 messageID 那一轮开始前的文件（dry 时只看会还原哪些）。
func (uc *AgentUsecase) rewindFiles(ctx context.Context, rec *AgentThreadRecord, messageID string, dry bool) ([]string, error) {
	run, err := uc.ensure(ctx, rec)
	if err != nil {
		return nil, err
	}
	rewinder, ok := run.Session().(agentrun.FileRewinder)
	if !ok {
		return nil, runErr(agentrun.ErrUnsupported)
	}
	files, err := rewinder.RewindFiles(ctx, messageID, dry)
	return files, runErr(err)
}

func (uc *AgentUsecase) PreviewRewind(ctx context.Context, req *v1.PreviewAgentRewindRequest) ([]string, error) {
	rec, caps, _, err := uc.rewindTarget(ctx, req.Id, req.MessageId)
	if err != nil {
		return nil, err
	}
	if !caps.RewindFiles {
		return nil, runErr(agentrun.ErrUnsupported)
	}
	return uc.rewindFiles(ctx, rec, req.MessageId, true)
}

// Rewind 退回到用户消息那一轮开始前，只做 Agent 自己能做的：还原文件（Agent 自己的文件检查点）、退回对话。
// 退回对话时给了新消息就接着发出去。对话：Agent 能在会话里马上退回的在进程里退回；不能的下次启动时接到这条消息之前，
// 在那之前记录截到它前面。
func (uc *AgentUsecase) Rewind(ctx context.Context, userID string, req *v1.RewindAgentThreadRequest) ([]string, error) {
	rec, caps, msg, err := uc.rewindTarget(ctx, req.Id, req.MessageId)
	if err != nil {
		return nil, err
	}
	if !req.Conversation && !req.Files {
		return nil, response.BadRequest("要退回对话还是还原文件？")
	}
	if req.Conversation && !caps.RewindConversation || req.Files && !caps.RewindFiles {
		return nil, runErr(agentrun.ErrUnsupported)
	}
	id := rec.Thread.Id
	var files []string
	if req.Files {
		if files, err = uc.rewindFiles(ctx, rec, req.MessageId, false); err != nil {
			return nil, err
		}
	}
	if !req.Conversation {
		uc.notice(id, &v1.AgentNotice{Kind: v1.AgentNoticeKind_AGENT_NOTICE_KIND_FILES_RESTORED, Count: int64(len(files))})
		return files, nil
	}
	run, err := uc.ensure(ctx, rec)
	if err != nil {
		return nil, err
	}
	if reverter, ok := run.Session().(agentrun.Reverter); ok {
		if err := reverter.Revert(ctx, req.MessageId); err != nil {
			return nil, runErr(err)
		}
	} else {
		uc.pool.Remove(id)
		remote, cut, at := rec.RemoteID, req.MessageId, msg.Ref
		if at == "" {
			// 退回到第一条消息之前：一段新的对话
			remote, cut = "", ""
		}
		if err := uc.repo.SetCut(ctx, id, remote, cut, at); err != nil {
			return nil, ErrSystem(err)
		}
		rec.RemoteID, rec.ForkFrom, rec.CutAt, rec.ResumeAt = remote, "", cut, at
	}
	uc.reload(id)
	uc.broadcastThreads()
	if strings.TrimSpace(req.Text) != "" || len(req.Attachments) > 0 {
		if err := uc.send(ctx, userID, rec, req.Text, req.Attachments); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// sessionAs 会话进程的一个可选能力（进程没在跑时先启动）。
func sessionAs[T any](ctx context.Context, uc *AgentUsecase, id string) (T, *agentrun.Run, error) {
	var zero T
	rec, err := uc.thread(ctx, id)
	if err != nil {
		return zero, nil, err
	}
	run, err := uc.ensure(ctx, rec)
	if err != nil {
		return zero, nil, err
	}
	s, ok := run.Session().(T)
	if !ok {
		return zero, nil, runErr(agentrun.ErrUnsupported)
	}
	return s, run, nil
}

func (uc *AgentUsecase) Review(ctx context.Context, req *v1.ReviewAgentThreadRequest) error {
	reviewer, _, err := sessionAs[agentrun.Reviewer](ctx, uc, req.Id)
	if err != nil {
		return err
	}
	if err := reviewer.Review(ctx, req.Target, strings.TrimSpace(req.Value)); err != nil {
		return runErr(err)
	}
	uc.notice(req.Id, &v1.AgentNotice{Kind: v1.AgentNoticeKind_AGENT_NOTICE_KIND_REVIEW_STARTED})
	return nil
}

func (uc *AgentUsecase) Compact(ctx context.Context, id string) error {
	compactor, _, err := sessionAs[agentrun.Compactor](ctx, uc, id)
	if err != nil {
		return err
	}
	return runErr(compactor.Compact(ctx))
}

// ContextUsage 上下文用了多少（进程没在跑时先启动，接着原来的会话）。
func (uc *AgentUsecase) ContextUsage(ctx context.Context, id string) (*v1.AgentContextUsage, error) {
	reader, _, err := sessionAs[agentrun.ContextReader](ctx, uc, id)
	if err != nil {
		return nil, err
	}
	usage, err := reader.ContextUsage(ctx)
	return usage, runErr(err)
}

func (uc *AgentUsecase) SetGoal(ctx context.Context, req *v1.SetAgentGoalRequest) (*v1.AgentGoal, error) {
	objective := strings.TrimSpace(req.Objective)
	if objective == "" {
		return nil, response.BadRequest("目标不能为空")
	}
	keeper, run, err := sessionAs[agentrun.GoalKeeper](ctx, uc, req.Id)
	if err != nil {
		return nil, err
	}
	goal, err := keeper.SetGoal(ctx, objective, req.TokenBudget)
	if err != nil {
		return nil, runErr(err)
	}
	run.SetLive(func(s *v1.AgentLiveState) { s.Goal = goal })
	uc.notice(req.Id, &v1.AgentNotice{Kind: v1.AgentNoticeKind_AGENT_NOTICE_KIND_GOAL_SET, Text: objective})
	return goal, nil
}

func (uc *AgentUsecase) ClearGoal(ctx context.Context, id string) error {
	keeper, run, err := sessionAs[agentrun.GoalKeeper](ctx, uc, id)
	if err != nil {
		return err
	}
	if err := keeper.ClearGoal(ctx); err != nil {
		return runErr(err)
	}
	run.SetLive(func(s *v1.AgentLiveState) { s.Goal = nil })
	uc.notice(id, &v1.AgentNotice{Kind: v1.AgentNoticeKind_AGENT_NOTICE_KIND_GOAL_CLEARED})
	return nil
}

// RefreshLimits 用户点了刷新：重新读会话用的官方账号的用量限额，存进 Agent 的那一份、推给在看的页面；
// 用第三方接口的会话没有。
func (uc *AgentUsecase) RefreshLimits(ctx context.Context, id string) (*v1.AgentLimits, error) {
	rec, err := uc.thread(ctx, id)
	if err != nil {
		return nil, err
	}
	if rec.Thread.GetAccount().GetAccountId() != "" {
		return nil, response.BadRequest("用第三方接口的会话没有用量限额")
	}
	limits, err := uc.setting.RefreshLimits(ctx, rec.Thread.AgentId)
	if err != nil {
		return nil, err
	}
	uc.broadcastLimits(rec.Thread.AgentId, limits)
	return limits, nil
}

// Dir 文件和 Git 面板看的目录：会话的工作目录、还没有会话时选中的工作区目录，或者服务器用户的主目录。
func (uc *AgentUsecase) Dir(ctx context.Context, root *v1.AgentFileRoot) (string, error) {
	switch t := root.GetTarget().(type) {
	case *v1.AgentFileRoot_ThreadId:
		rec, err := uc.thread(ctx, t.ThreadId)
		if err != nil {
			return "", err
		}
		return rec.Thread.Cwd, nil
	case *v1.AgentFileRoot_ProjectId:
		p, err := uc.setting.Project(ctx, t.ProjectId)
		if err != nil {
			return "", err
		}
		return p.Path, nil
	case *v1.AgentFileRoot_Home:
		return home()
	}
	return "", response.BadRequest("缺少会话或工作区")
}

// Ask 用会话的 Agent 和账户开一个只读的临时会话问一件事，不进这个会话的对话。
func (uc *AgentUsecase) Ask(ctx context.Context, threadID, prompt string) (string, error) {
	rec, err := uc.thread(ctx, threadID)
	if err != nil {
		return "", err
	}
	t := rec.Thread
	st, err := uc.setting.SessionStart(ctx, t.AgentId, t.GetAccount().GetAccountId(), t.Cwd, nil)
	if err != nil {
		return "", err
	}
	l := st.Launch
	l.Skills, l.Hooks = nil, nil
	o := &v1.AgentOptions{}
	if t.Options != nil {
		o = proto.Clone(t.Options).(*v1.AgentOptions)
	}
	o.PermissionMode = v1.AgentPermissionMode_AGENT_PERMISSION_MODE_PLAN
	o.Sandbox = v1.AgentSandboxMode_AGENT_SANDBOX_MODE_READ_ONLY
	o.Approval = v1.AgentApprovalPolicy_AGENT_APPROVAL_POLICY_NEVER
	o.Ultracode = false
	l.Options = o
	actx, cancel := context.WithTimeout(ctx, agentStartTimeout)
	defer cancel()
	answer, err := agentrun.Ask(actx, st.Adapter, l, prompt)
	if err != nil {
		return "", response.BadRequest(err.Error())
	}
	return strings.TrimSpace(answer), nil
}

const (
	// agentDataDir Agent 模块的文件：技能（skills/）、沙箱用的 sing-box（runtimes/）、会话的附件和文件检查点（threads/）、
	// 临时文件（tmp/）。
	agentDataDir = "data/agents"

	agentCheckTimeout = 2 * time.Minute
	agentTestTimeout  = 2 * time.Minute
	agentCloneTimeout = 30 * time.Minute

	agentIdleMinutesMax                = 24 * 60
	agentFontSizeMin, agentFontSizeMax = 10, 24
	agentTabSizeMin, agentTabSizeMax   = 1, 8
)

// AgentChoiceRecord 上次在新会话里给一个 Agent 选的账号和选项。
type AgentChoiceRecord struct {
	AccountID string
	Options   *v1.AgentOptions
	// ChosenAt 选的时间；没选过为零值
	ChosenAt time.Time
}

// AgentSettingRepo Agent 设置的存取。密钥类字段在 data 层加解密，这里拿到的是明文。
type AgentSettingRepo interface {
	ListAgents(ctx context.Context) ([]*v1.Agent, error)
	GetAgent(ctx context.Context, id string) (*v1.Agent, error)
	CreateAgent(ctx context.Context, a *v1.Agent) error
	UpdateAgent(ctx context.Context, a *v1.Agent) error
	SetAgentModelLimits(ctx context.Context, id string, limits []*v1.AgentModelLimit) error
	// AgentChoices 各 Agent 上次在新会话里的选择，按 Agent id
	AgentChoices(ctx context.Context) (map[string]*AgentChoiceRecord, error)
	SaveAgentChoice(ctx context.Context, id string, c *AgentChoiceRecord) error
	SaveAgentCheck(ctx context.Context, id string, c *v1.AgentCheck) error
	DeleteAgent(ctx context.Context, id string) error
	AgentNameTaken(ctx context.Context, name, except string) (bool, error)

	ListAccounts(ctx context.Context) ([]*v1.AgentAccount, error)
	GetAccount(ctx context.Context, id string) (*v1.AgentAccount, error)
	CreateAccount(ctx context.Context, a *v1.AgentAccount) error
	UpdateAccount(ctx context.Context, a *v1.AgentAccount) error
	SaveAccountTest(ctx context.Context, id string, at time.Time, testErr string, latency int64, balance string) error
	DeleteAccount(ctx context.Context, id string) error
	AccountNameTaken(ctx context.Context, name, except string) (bool, error)

	ListProjects(ctx context.Context) ([]*v1.AgentProject, error)
	GetProject(ctx context.Context, id string) (*v1.AgentProject, error)
	CreateProject(ctx context.Context, p *v1.AgentProject) error
	UpdateProject(ctx context.Context, p *v1.AgentProject) error
	SetProjectState(ctx context.Context, id string, state v1.AgentProjectState, errText string) error
	DeleteProject(ctx context.Context, id string) error
	ProjectPathTaken(ctx context.Context, path string) (bool, error)

	ListServers(ctx context.Context) ([]*v1.AgentServer, error)
	GetServer(ctx context.Context, id string) (*v1.AgentServer, error)
	SaveServer(ctx context.Context, s *v1.AgentServer, create bool) error
	DeleteServer(ctx context.Context, id string) error
	SetServerDefault(ctx context.Context, id string, on bool) error
	ServerNameTaken(ctx context.Context, name, except string) (bool, error)

	ListSkills(ctx context.Context, enabledOnly bool) ([]*v1.AgentSkill, error)
	GetSkill(ctx context.Context, id string) (*v1.AgentSkill, error)
	CreateSkill(ctx context.Context, s *v1.AgentSkill) error
	RenameSkill(ctx context.Context, id, name string) error
	SetSkillEnabled(ctx context.Context, id string, on bool) error
	DeleteSkill(ctx context.Context, id string) error
	SkillNameTaken(ctx context.Context, name, except string) (bool, error)

	ListHooks(ctx context.Context, enabledOnly bool) ([]*v1.AgentHook, error)
	GetHook(ctx context.Context, id string) (*v1.AgentHook, error)
	SaveHook(ctx context.Context, h *v1.AgentHook, create bool) error
	SetHookEnabled(ctx context.Context, id string, on bool) error
	DeleteHook(ctx context.Context, id string) error
}

// agentRuntime 会话那边（AgentUsecase）给设置用的：各处有几个会话在用、配置改了以后重启进程、运行设置生效。
type agentRuntime interface {
	sessionCounts(ctx context.Context) (*AgentSessionCounts, error)
	restartAgent(agentID string)
	restartOfficial(agentID string)
	restartAccount(accountID string)
	applyRunSettings(s *v1.AgentRunSettings)
}

// AgentSessionCounts 每个 Agent、第三方接口、工作区有几个（没归档的）会话在用。
type AgentSessionCounts struct {
	Agents, Accounts, Projects map[string]int32
}

// AgentStart 启动一个会话要的配置：适配层、Agent 和启动参数（会话那边再加上续接、选项、附加文件夹）。
type AgentStart struct {
	Agent   *v1.Agent
	Adapter agentrun.Adapter
	Launch  agentrun.Launch
}

// AgentSettingUsecase Agent 设置：服务器上的 Agent（Claude Code、Codex 用服务器上装的，别的经 ACP 自己添加）、第三方接口、
// 工作区、MCP、技能、子智能体、钩子、通知、运行和编辑器设置。Agent 自己的配置不读、不改。
// 设置不分用户：有权限的人看到、改的是同一份。
type AgentSettingUsecase struct {
	repo    AgentSettingRepo
	config  ConfigRepo
	files   *FileUsecase
	log     *log.Helper
	root    string
	skills  agentskill.Store
	vendors map[v1.AgentVendor]agentapi.Vendor
	// 登录、安装在悬浮终端里做
	terminal *TerminalUsecase

	mu         sync.Mutex
	runtime    agentRuntime
	installing bool
	installErr string
	// limitsMu 改存着的用量限额时拿着（会话报的、刷新读的不互相覆盖）
	limitsMu sync.Mutex
}

func NewAgentSettingUsecase(repo AgentSettingRepo, config ConfigRepo, files *FileUsecase, terminal *TerminalUsecase, logger log.Logger) (*AgentSettingUsecase, error) {
	root, err := filepath.Abs(agentDataDir)
	if err != nil {
		return nil, err
	}
	uc := &AgentSettingUsecase{
		repo:     repo,
		config:   config,
		files:    files,
		log:      log.NewHelper(log.With(logger, "module", "biz/agent_setting")),
		root:     root,
		skills:   agentskill.Store{Root: filepath.Join(root, "skills")},
		vendors:  map[v1.AgentVendor]agentapi.Vendor{},
		terminal: terminal,
	}
	for _, v := range []agentapi.Vendor{anthropic.Vendor{}, openai.Vendor{}, deepseek.Vendor{}} {
		uc.vendors[v.ID()] = v
	}
	if err := uc.addBuiltins(context.Background()); err != nil {
		return nil, err
	}
	return uc, nil
}

// addBuiltins Claude Code、Codex 各有一行设置（代理、默认账户和选项、检测结果），第一次启动时建上。
func (uc *AgentSettingUsecase) addBuiltins(ctx context.Context) error {
	list, err := uc.repo.ListAgents(ctx)
	if err != nil {
		return err
	}
	for _, ad := range agentrun.Adapters() {
		if _, ok := ad.(agentrun.Builtin); !ok {
			continue
		}
		if slices.ContainsFunc(list, func(a *v1.Agent) bool { return a.Adapter == ad.Kind() }) {
			continue
		}
		if err := uc.repo.CreateAgent(ctx, &v1.Agent{Id: uuid.NewString(), Adapter: ad.Kind()}); err != nil {
			return err
		}
	}
	return nil
}

// attach 会话那边建好后挂上来。
func (uc *AgentSettingUsecase) attach(rt agentRuntime) {
	uc.mu.Lock()
	uc.runtime = rt
	uc.mu.Unlock()
}

func (uc *AgentSettingUsecase) rt() agentRuntime {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	return uc.runtime
}

func (uc *AgentSettingUsecase) tmpDir() (string, error) {
	base := filepath.Join(uc.root, "tmp")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(base, "setting-")
}

func (uc *AgentSettingUsecase) singBoxDir() string {
	return filepath.Join(uc.root, "runtimes", "sing-box")
}

// settingErr 读不到记录时给 missing，别的错误是系统错误。
func settingErr(err, missing error) error {
	if gen.IsNotFound(err) {
		return missing
	}
	return ErrSystem(err)
}

func last4(secret string) string {
	r := []rune(secret)
	if len(r) <= 4 {
		return ""
	}
	return string(r[len(r)-4:])
}

func validEnum[E ~int32](names map[int32]string, v E) bool {
	_, ok := names[int32(v)]
	return ok && v != 0
}

func (uc *AgentSettingUsecase) counts(ctx context.Context) (*AgentSessionCounts, error) {
	c, err := uc.rt().sessionCounts(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return c, nil
}

// —— 适配层 ——

func adapterOf(kind v1.AgentAdapter) (agentrun.Adapter, error) {
	a, ok := agentrun.Lookup(kind)
	if !ok {
		return nil, response.BadRequest("不认识的接法")
	}
	return a, nil
}

// —— 启动 Agent ——

// sandboxFor 配了代理时的沙箱；没配为 nil。
func (uc *AgentSettingUsecase) sandboxFor(p *v1.AgentProxy) (*agentsandbox.Config, error) {
	if p.GetNode() == "" {
		return nil, nil
	}
	proxy, err := agentproxy.New(p.GetNode(), p.GetTimezone(), p.GetLocale())
	if err != nil {
		return nil, response.BadRequest("代理设置有误：" + err.Error())
	}
	installed, ok := agentinstall.Installed(uc.singBoxDir())
	if !ok {
		return nil, response.BadRequest("配了代理要先在「Agent」里下载沙箱")
	}
	return &agentsandbox.Config{Proxy: proxy, SingBox: installed.Command}, nil
}

// httpFor 第三方接口发请求用的客户端：配了代理时经沙箱发，否则为 nil（直连）。
func (uc *AgentSettingUsecase) httpFor(p *v1.AgentProxy) (*http.Client, error) {
	sb, err := uc.sandboxFor(p)
	if err != nil || sb == nil {
		return nil, err
	}
	return &http.Client{Transport: agentsandbox.Transport{Config: *sb}, Timeout: agentTestTimeout}, nil
}

// provider 把第三方接口交给 Agent 时用的协议和地址：取 Agent 能用的协议里这个接口给的第一个。
func (uc *AgentSettingUsecase) provider(caps *v1.AgentCapabilities, account *v1.AgentAccount) (*agentrun.Provider, error) {
	vendor, ok := uc.vendors[account.Vendor]
	if !ok {
		return nil, response.BadRequest("不认识的接口类型")
	}
	for _, protocol := range caps.GetProtocols() {
		if agentapi.Serves(vendor, protocol) {
			conn := agentapi.Conn{BaseURL: account.BaseUrl, APIKey: account.ApiKey}
			return &agentrun.Provider{
				Name: account.Name, Protocol: protocol, URL: vendor.Endpoint(protocol, conn), Key: account.ApiKey,
				Model: account.Model, FastModel: account.FastModel, Models: account.Models,
			}, nil
		}
	}
	return nil, response.BadRequest("「" + account.Name + "」不能给这个 Agent 用")
}

// command 启动 Agent 的命令：Claude Code、Codex 用服务器上装的（按名字在 PATH 里找），ACP Agent 用添加时填的。
func command(a *v1.Agent, ad agentrun.Adapter) (string, []string) {
	if b, ok := ad.(agentrun.Builtin); ok {
		return b.Command(), nil
	}
	return agentproc.SplitCommand(a.Command)
}

// launchFor 启动 Agent 的命令、沙箱和账户（account 为 nil 时用官方账号，也就是 Agent 自己的登录）。
func (uc *AgentSettingUsecase) launchFor(a *v1.Agent, ad agentrun.Adapter, account *v1.AgentAccount, dir string) (agentrun.Launch, error) {
	name, args := command(a, ad)
	path, ok := agentproc.Lookup(name)
	if !ok {
		return agentrun.Launch{}, response.BadRequest("服务器上找不到 " + name)
	}
	proxy := a.Proxy
	if account != nil {
		proxy = account.Proxy
	}
	sb, err := uc.sandboxFor(proxy)
	if err != nil {
		return agentrun.Launch{}, err
	}
	l := agentrun.Launch{Process: agentproc.Config{Command: path, Args: args, Dir: dir, Sandbox: sb}}
	if account == nil {
		// 官方账号：模型长度按设置里的，会话没选模型时是 Agent 自己设置里的那个
		l.Limits, l.DefaultModel = a.ModelLimits, a.GetCheck().GetConfigured().GetModel()
		return l, nil
	}
	if l.Provider, err = uc.provider(ad.Capabilities(), account); err != nil {
		return agentrun.Launch{}, err
	}
	return l, nil
}

// home 服务器用户的主目录：检测、登录 Agent 在这里，不用工作区的会话也在这里跑。
func home() (string, error) {
	dir, err := os.UserHomeDir()
	if err != nil {
		return "", ErrSystem(err)
	}
	return dir, nil
}

// agentLaunch 用 Agent 自己的登录，在 dir（空为主目录）里启动（检测、登录，读、列、删 Agent 自己的会话）。
func (uc *AgentSettingUsecase) agentLaunch(ctx context.Context, id, dir string) (*v1.Agent, agentrun.Adapter, agentrun.Launch, error) {
	a, err := uc.repo.GetAgent(ctx, id)
	if err != nil {
		return nil, nil, agentrun.Launch{}, settingErr(err, ErrAgentNotFound)
	}
	ad, err := adapterOf(a.Adapter)
	if err != nil {
		return nil, nil, agentrun.Launch{}, err
	}
	if dir == "" {
		if dir, err = home(); err != nil {
			return nil, nil, agentrun.Launch{}, err
		}
	}
	l, err := uc.launchFor(a, ad, nil, dir)
	return a, ad, l, err
}

// SessionStart 会话启动要的配置：Agent、账户（空为 Agent 自己的登录）、选中的 MCP 服务器，加上启用的技能、子智能体和钩子。
func (uc *AgentSettingUsecase) SessionStart(ctx context.Context, agentID, accountID, dir string, serverIDs []string) (*AgentStart, error) {
	a, err := uc.repo.GetAgent(ctx, agentID)
	if err != nil {
		return nil, settingErr(err, ErrAgentNotFound)
	}
	ad, err := adapterOf(a.Adapter)
	if err != nil {
		return nil, err
	}
	var account *v1.AgentAccount
	if accountID != "" {
		if account, err = uc.repo.GetAccount(ctx, accountID); err != nil {
			return nil, settingErr(err, ErrAgentAccountNotFound)
		}
	}
	l, err := uc.launchFor(a, ad, account, dir)
	if err != nil {
		return nil, err
	}
	caps := ad.Capabilities()
	if caps.Mcp {
		for _, id := range serverIDs {
			s, err := uc.repo.GetServer(ctx, id)
			if err != nil {
				return nil, settingErr(err, ErrAgentServerNotFound)
			}
			l.Servers = append(l.Servers, agentrun.Server{
				Name: s.Name, Transport: s.Transport, Command: s.Command, Args: s.Args, Env: secretMap(s.Env),
				URL: s.Url, Headers: secretMap(s.Headers),
			})
		}
	}
	if caps.Skills {
		skills, err := uc.repo.ListSkills(ctx, true)
		if err != nil {
			return nil, ErrSystem(err)
		}
		for _, s := range skills {
			l.Skills = append(l.Skills, agentrun.Skill{Name: s.Name, Plugin: uc.skills.Plugin(s.Id), Entry: uc.skills.Entry(s.Id, s.Name)})
		}
	}
	if caps.Hooks {
		if l.Hooks, err = uc.repo.ListHooks(ctx, true); err != nil {
			return nil, ErrSystem(err)
		}
	}
	return &AgentStart{Agent: a, Adapter: ad, Launch: l}, nil
}

func secretMap(entries []*v1.AgentSecretEntry) map[string]string {
	if len(entries) == 0 {
		return nil
	}
	out := make(map[string]string, len(entries))
	for _, e := range entries {
		out[e.Name] = e.Value
	}
	return out
}

// —— 服务器上的 Agent ——

func proxySummary(p *v1.AgentProxy) *v1.AgentProxySummary {
	if p.GetNode() == "" {
		return nil
	}
	proxy, err := agentproxy.New(p.Node, p.Timezone, p.Locale)
	if err != nil {
		return nil
	}
	return &v1.AgentProxySummary{Protocol: proxy.Protocol(), Server: proxy.Server()}
}

// named Claude Code、Codex 的名字是产品名（不存）。
func named(a *v1.Agent) *v1.Agent {
	if ad, ok := agentrun.Lookup(a.Adapter); ok {
		if b, ok := ad.(agentrun.Builtin); ok {
			a.Name = b.Name()
		}
	}
	return a
}

// agents 全部 Agent：Claude Code、Codex 在前，后面是添加的 ACP Agent（按添加的先后）。
func (uc *AgentSettingUsecase) agents(ctx context.Context) ([]*v1.Agent, error) {
	list, err := uc.repo.ListAgents(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	for _, a := range list {
		named(a)
	}
	slices.SortStableFunc(list, func(a, b *v1.Agent) int { return int(a.Adapter) - int(b.Adapter) })
	return list, nil
}

// presentAgent 补上名字、能力、安装进度和会话数；列表里代理只给摘要。
func (uc *AgentSettingUsecase) presentAgent(a *v1.Agent, counts *AgentSessionCounts, detail bool) *v1.Agent {
	named(a)
	if ad, ok := agentrun.Lookup(a.Adapter); ok {
		a.Capabilities = ad.Capabilities()
	}
	a.SessionCount = counts.Agents[a.Id]
	a.ProxySummary = proxySummary(a.Proxy)
	if !detail {
		a.Proxy = nil
	}
	return a
}

func (uc *AgentSettingUsecase) ListAgents(ctx context.Context) ([]*v1.Agent, error) {
	list, err := uc.agents(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := uc.counts(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		uc.presentAgent(a, counts, false)
	}
	return list, nil
}

func (uc *AgentSettingUsecase) agentRow(ctx context.Context, id string, detail bool) (*v1.Agent, error) {
	a, err := uc.repo.GetAgent(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentNotFound)
	}
	counts, err := uc.counts(ctx)
	if err != nil {
		return nil, err
	}
	return uc.presentAgent(a, counts, detail), nil
}

func (uc *AgentSettingUsecase) GetAgent(ctx context.Context, id string) (*v1.Agent, error) {
	return uc.agentRow(ctx, id, true)
}

func (uc *AgentSettingUsecase) checkProxy(p *v1.AgentProxy) error {
	if p.GetNode() == "" {
		return nil
	}
	if !agentsandbox.Supported() {
		return response.BadRequest(agentsandbox.ErrUnsupported.Error())
	}
	if _, err := agentproxy.New(p.Node, p.Timezone, p.Locale); err != nil {
		return response.BadRequest("代理设置有误：" + err.Error())
	}
	return nil
}

func builtin(a *v1.Agent) bool {
	ad, ok := agentrun.Lookup(a.Adapter)
	if !ok {
		return false
	}
	_, ok = ad.(agentrun.Builtin)
	return ok
}

// SaveAgent 添加 ACP Agent（id 为空），或修改：ACP Agent 的名称和启动命令，每个 Agent 的代理。
// Claude Code、Codex 只改代理。命令或代理改了，正在运行的会话重启。
func (uc *AgentSettingUsecase) SaveAgent(ctx context.Context, in *v1.Agent) (*v1.Agent, error) {
	if err := uc.checkProxy(in.Proxy); err != nil {
		return nil, err
	}
	var old *v1.Agent
	if in.Id == "" {
		if in.Adapter != v1.AgentAdapter_AGENT_ADAPTER_ACP {
			return nil, response.BadRequest("只能添加 ACP Agent")
		}
	} else {
		var err error
		if old, err = uc.repo.GetAgent(ctx, in.Id); err != nil {
			return nil, settingErr(err, ErrAgentNotFound)
		}
		in.Adapter = old.Adapter
	}
	if builtin(in) {
		in.Name, in.Command = "", ""
	} else {
		in.Name, in.Command = strings.TrimSpace(in.Name), strings.TrimSpace(in.Command)
		if in.Name == "" {
			return nil, response.BadRequest("名称不能为空")
		}
		if in.Command == "" {
			return nil, response.BadRequest("启动命令不能为空")
		}
		taken, err := uc.repo.AgentNameTaken(ctx, in.Name, in.Id)
		if err != nil {
			return nil, ErrSystem(err)
		}
		if taken {
			return nil, response.BadRequest("已经有一个叫 " + in.Name + " 的 Agent 了")
		}
	}
	if old == nil {
		in.Id = uuid.NewString()
		if err := uc.repo.CreateAgent(ctx, in); err != nil {
			return nil, ErrSystem(err)
		}
		return uc.agentRow(ctx, in.Id, false)
	}
	if err := uc.repo.UpdateAgent(ctx, in); err != nil {
		return nil, ErrSystem(err)
	}
	if old.Command != in.Command || !proto.Equal(old.Proxy, in.Proxy) {
		uc.rt().restartAgent(in.Id)
	}
	return uc.agentRow(ctx, in.Id, false)
}

// DeleteAgent 移除添加的 ACP Agent：已有的会话快照还在，只是不能再接着跑。Claude Code、Codex 不能移除。
func (uc *AgentSettingUsecase) DeleteAgent(ctx context.Context, id string) error {
	a, err := uc.repo.GetAgent(ctx, id)
	if err != nil {
		return settingErr(err, ErrAgentNotFound)
	}
	if builtin(a) {
		return response.BadRequest("Claude Code、Codex 不能移除")
	}
	if err := uc.repo.DeleteAgent(ctx, id); err != nil {
		return settingErr(err, ErrAgentNotFound)
	}
	uc.rt().restartAgent(id)
	return nil
}

// checkChoice 选的账号和选项能给这个 Agent 用：账号它能用（空为 Agent 自己的登录），选项的值都认识，
// 模型是这个账号的（第三方接口要在它的模型目录里；官方账号的模型由 Agent 自己报，不拦）。
func (uc *AgentSettingUsecase) checkChoice(ctx context.Context, ad agentrun.Adapter, accountID string, o *v1.AgentOptions) error {
	if o != nil && (o.PermissionMode != 0 && !validEnum(v1.AgentPermissionMode_name, o.PermissionMode) ||
		o.Sandbox != 0 && !validEnum(v1.AgentSandboxMode_name, o.Sandbox) ||
		o.Approval != 0 && !validEnum(v1.AgentApprovalPolicy_name, o.Approval) ||
		o.ApprovalsReviewer != 0 && !validEnum(v1.AgentApprovalsReviewer_name, o.ApprovalsReviewer)) {
		return response.BadRequest("选项不对")
	}
	if accountID == "" {
		return nil
	}
	account, err := uc.repo.GetAccount(ctx, accountID)
	if err != nil {
		return settingErr(err, ErrAgentAccountNotFound)
	}
	if _, err := uc.provider(ad.Capabilities(), account); err != nil {
		return err
	}
	model := o.GetModel()
	if model == "" || model == account.Model || slices.ContainsFunc(account.Models, func(m *v1.AgentAccountModel) bool { return m.Id == model }) {
		return nil
	}
	return response.BadRequest(fmt.Sprintf("「%s」里没有模型 %s", account.Name, model))
}

// SetAgentModelLimits 用官方账号时各模型的最长上下文、最长输出：去掉空的、重复的、两样都没设的，Agent 不能设的那样不收。
// 用官方账号在跑的会话重启后用上。
func (uc *AgentSettingUsecase) SetAgentModelLimits(ctx context.Context, req *v1.SetAgentModelLimitsRequest) (*v1.Agent, error) {
	a, err := uc.repo.GetAgent(ctx, req.Id)
	if err != nil {
		return nil, settingErr(err, ErrAgentNotFound)
	}
	ad, err := adapterOf(a.Adapter)
	if err != nil {
		return nil, err
	}
	caps := ad.Capabilities()
	var limits []*v1.AgentModelLimit
	for _, m := range req.Limits {
		model := strings.TrimSpace(m.GetModel())
		if model == "" || m.GetContextWindow() <= 0 && m.GetMaxOutput() <= 0 ||
			slices.ContainsFunc(limits, func(x *v1.AgentModelLimit) bool { return x.Model == model }) {
			continue
		}
		if m.GetContextWindow() < 0 || m.GetMaxOutput() < 0 {
			return nil, response.BadRequest(model + " 的最长上下文、最长输出不能是负数")
		}
		if m.GetContextWindow() > 0 && !caps.ContextLimit || m.GetMaxOutput() > 0 && !caps.OutputLimit {
			return nil, response.BadRequest(agentrun.ErrUnsupported.Error())
		}
		limits = append(limits, &v1.AgentModelLimit{Model: model, ContextWindow: m.GetContextWindow(), MaxOutput: m.GetMaxOutput()})
	}
	if err := uc.repo.SetAgentModelLimits(ctx, a.Id, limits); err != nil {
		return nil, ErrSystem(err)
	}
	uc.rt().restartOfficial(a.Id)
	return uc.agentRow(ctx, a.Id, false)
}

// SaveAgentChoice 记下新会话里给这个 Agent 选的账号和选项，下次新会话照这个开始。
func (uc *AgentSettingUsecase) SaveAgentChoice(ctx context.Context, req *v1.SaveAgentChoiceRequest) error {
	a, err := uc.repo.GetAgent(ctx, req.AgentId)
	if err != nil {
		return settingErr(err, ErrAgentNotFound)
	}
	ad, err := adapterOf(a.Adapter)
	if err != nil {
		return err
	}
	accountID := req.GetAccount().GetAccountId()
	if err := uc.checkChoice(ctx, ad, accountID, req.Options); err != nil {
		return err
	}
	if err := uc.repo.SaveAgentChoice(ctx, a.Id, &AgentChoiceRecord{AccountID: accountID, Options: req.Options, ChosenAt: time.Now()}); err != nil {
		return ErrSystem(err)
	}
	return nil
}

// CheckAgent 检测：先找服务器上的命令（没有就记下没装），再启动一次 Agent，记下版本、登录状态、模型和模式。
// 没能启动的原因也记下来。
func (uc *AgentSettingUsecase) CheckAgent(ctx context.Context, id string) (*v1.Agent, error) {
	a, err := uc.repo.GetAgent(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentNotFound)
	}
	ad, err := adapterOf(a.Adapter)
	if err != nil {
		return nil, err
	}
	var check *v1.AgentCheck
	name, _ := command(a, ad)
	if _, found := agentproc.Lookup(name); !found {
		check = &v1.AgentCheck{Missing: true}
	} else {
		_, _, l, err := uc.agentLaunch(ctx, id, "")
		if err == nil {
			cctx, cancel := context.WithTimeout(ctx, agentCheckTimeout)
			check, err = ad.Check(cctx, l)
			cancel()
		}
		if err != nil {
			check = &v1.AgentCheck{Error: err.Error()}
		}
		check.Path = l.Process.Command
	}
	check.CheckedAt = timestamppb.Now()
	if err := uc.repo.SaveAgentCheck(ctx, id, check); err != nil {
		return nil, ErrSystem(err)
	}
	return uc.agentRow(ctx, id, false)
}

// OpenTerminal 在悬浮终端里打开这个 Agent 环境里的终端（配了代理的在沙箱里），敲入登录、退出登录或安装的命令。
// 之后的事都在终端里由人做，Momoko 不跟着处理。
func (uc *AgentSettingUsecase) OpenTerminal(ctx context.Context, req *v1.OpenAgentTerminalRequest) (*v1.TerminalSession, error) {
	a, err := uc.repo.GetAgent(ctx, req.Id)
	if err != nil {
		return nil, settingErr(err, ErrAgentNotFound)
	}
	ad, err := adapterOf(a.Adapter)
	if err != nil {
		return nil, err
	}
	t, ok := ad.(agentrun.Terminal)
	if !ok {
		return nil, response.BadRequest(agentrun.ErrUnsupported.Error())
	}
	command, ok := t.TerminalCommand(req.Action)
	if !ok {
		return nil, response.BadRequest(agentrun.ErrUnsupported.Error())
	}
	spec, profile, err := shellcore.Shell("", "")
	if err != nil {
		return nil, response.BadRequest(err.Error())
	}
	if spec.Sandbox, err = uc.sandboxFor(a.Proxy); err != nil {
		return nil, err
	}
	return uc.terminal.OpenCommand(spec, profile.Name, command)
}

// —— 官方账号的用量限额：只存一份，在 Agent 的检测结果里（设置和工作区看的都是它） ——

// RefreshAgentLimits 设置里点了刷新：重新读 Agent 自己登录的账户的用量限额。
func (uc *AgentSettingUsecase) RefreshAgentLimits(ctx context.Context, id string) (*v1.Agent, error) {
	if _, err := uc.RefreshLimits(ctx, id); err != nil {
		return nil, err
	}
	return uc.agentRow(ctx, id, false)
}

// RefreshLimits 用户点了刷新才调用：Momoko 直接读一次 Agent 自己登录的账户的用量限额，整份换掉存着的。
func (uc *AgentSettingUsecase) RefreshLimits(ctx context.Context, id string) (*v1.AgentLimits, error) {
	_, ad, l, err := uc.agentLaunch(ctx, id, "")
	if err != nil {
		return nil, err
	}
	reader, ok := ad.(agentrun.AccountLimits)
	if !ok {
		return nil, response.BadRequest(agentrun.ErrUnsupported.Error())
	}
	limits, err := reader.AccountLimits(ctx, l)
	if err != nil {
		return nil, response.BadRequest(err.Error())
	}
	return uc.saveLimits(ctx, id, func(*v1.AgentLimits) *v1.AgentLimits { return limits })
}

// ReportLimits 会话里 Agent 随回复报的额度（零散的更新）：报了哪个窗口、哪项余额或上限就换哪个，没报的留着；
// 报了套餐、重置卡才换。
func (uc *AgentSettingUsecase) ReportLimits(ctx context.Context, id string, reported *v1.AgentLimits) (*v1.AgentLimits, error) {
	return uc.saveLimits(ctx, id, func(old *v1.AgentLimits) *v1.AgentLimits {
		out := &v1.AgentLimits{Plan: reported.GetPlan(), Resets: reported.GetResets()}
		if out.Plan == "" {
			out.Plan = old.GetPlan()
		}
		if out.Resets == nil {
			out.Resets = old.GetResets()
		}
		out.Windows = mergeBy(old.GetWindows(), reported.GetWindows(),
			func(w *v1.AgentLimitWindow) string { return fmt.Sprintf("%d/%s", w.GetMinutes(), w.GetScope()) })
		out.Amounts = mergeBy(old.GetAmounts(), reported.GetAmounts(),
			func(a *v1.AgentLimitAmount) string { return fmt.Sprintf("%d/%s", a.GetKind(), a.GetScope()) })
		return out
	})
}

// mergeBy 新报的换掉同一个键的旧的，旧的里没被换掉的留着；按键排好（时间窗口按长度、余额在花费上限前，同类按名字）。
func mergeBy[T any](old, fresh []T, key func(T) string) []T {
	replaced := map[string]bool{}
	for _, x := range fresh {
		replaced[key(x)] = true
	}
	var out []T
	for _, x := range old {
		if !replaced[key(x)] {
			out = append(out, x)
		}
	}
	out = append(out, fresh...)
	slices.SortStableFunc(out, func(a, b T) int { return compareKeys(key(a), key(b)) })
	return out
}

// compareKeys 「数字/名字」这样的键：先比数字，再比名字。
func compareKeys(a, b string) int {
	na, ra, _ := strings.Cut(a, "/")
	nb, rb, _ := strings.Cut(b, "/")
	ia, _ := strconv.Atoi(na)
	ib, _ := strconv.Atoi(nb)
	if ia != ib {
		return ia - ib
	}
	return strings.Compare(ra, rb)
}

// saveLimits 改存在 Agent 检测结果里的那一份用量限额（同一时间只有一处在改）。
func (uc *AgentSettingUsecase) saveLimits(ctx context.Context, id string, change func(old *v1.AgentLimits) *v1.AgentLimits) (*v1.AgentLimits, error) {
	uc.limitsMu.Lock()
	defer uc.limitsMu.Unlock()
	a, err := uc.repo.GetAgent(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentNotFound)
	}
	check := a.Check
	if check == nil {
		check = &v1.AgentCheck{CheckedAt: timestamppb.Now()}
	}
	check.Limits = change(check.Limits)
	if err := uc.repo.SaveAgentCheck(ctx, id, check); err != nil {
		return nil, ErrSystem(err)
	}
	return check.Limits, nil
}

// —— 导入别的 Agent 的配置、读 Agent 自己的配置 ——

func (uc *AgentSettingUsecase) importer(ctx context.Context, id string) (agentrun.Importer, agentrun.Launch, error) {
	_, ad, l, err := uc.agentLaunch(ctx, id, "")
	if err != nil {
		return nil, l, err
	}
	im, ok := ad.(agentrun.Importer)
	if !ok {
		return nil, l, response.BadRequest(agentrun.ErrUnsupported.Error())
	}
	return im, l, nil
}

func (uc *AgentSettingUsecase) DetectImport(ctx context.Context, id string) ([]*v1.AgentImportItem, error) {
	im, l, err := uc.importer(ctx, id)
	if err != nil {
		return nil, err
	}
	items, err := im.DetectImport(ctx, l)
	if err != nil {
		return nil, response.BadRequest(err.Error())
	}
	return items, nil
}

func (uc *AgentSettingUsecase) ApplyImport(ctx context.Context, req *v1.ApplyAgentImportRequest) (int32, error) {
	im, l, err := uc.importer(ctx, req.Id)
	if err != nil {
		return 0, err
	}
	n, err := im.ApplyImport(ctx, l, req.Keys)
	if err != nil {
		return 0, response.BadRequest(err.Error())
	}
	return int32(n), nil
}

// —— 沙箱和代理 ——

func (uc *AgentSettingUsecase) Sandbox() *v1.AgentSandbox {
	if !agentsandbox.Supported() {
		return &v1.AgentSandbox{State: v1.AgentSandboxState_AGENT_SANDBOX_STATE_UNSUPPORTED, Reason: agentsandbox.ErrUnsupported.Error()}
	}
	if err := agentsandbox.Check(); err != nil {
		return &v1.AgentSandbox{State: v1.AgentSandboxState_AGENT_SANDBOX_STATE_UNAVAILABLE, Reason: err.Error()}
	}
	uc.mu.Lock()
	installing, installErr := uc.installing, uc.installErr
	uc.mu.Unlock()
	if installing {
		return &v1.AgentSandbox{State: v1.AgentSandboxState_AGENT_SANDBOX_STATE_INSTALLING}
	}
	if launch, ok := agentinstall.Installed(uc.singBoxDir()); ok {
		return &v1.AgentSandbox{State: v1.AgentSandboxState_AGENT_SANDBOX_STATE_READY, Version: launch.Version}
	}
	return &v1.AgentSandbox{State: v1.AgentSandboxState_AGENT_SANDBOX_STATE_NOT_INSTALLED, Reason: installErr}
}

// InstallSandbox 在后台下载沙箱用的 sing-box（装过的更新到最新版本），马上返回「正在安装」。
func (uc *AgentSettingUsecase) InstallSandbox() (*v1.AgentSandbox, error) {
	rel, ok := agentsandbox.SingBoxRelease()
	if !ok {
		return nil, response.BadRequest(agentsandbox.ErrUnsupported.Error())
	}
	uc.mu.Lock()
	if uc.installing {
		uc.mu.Unlock()
		return uc.Sandbox(), nil
	}
	uc.installing, uc.installErr = true, ""
	uc.mu.Unlock()
	go func() {
		_, err := agentinstall.Install(context.Background(), rel, uc.singBoxDir(), nil)
		uc.mu.Lock()
		uc.installing = false
		if err != nil {
			uc.installErr = err.Error()
		}
		uc.mu.Unlock()
	}()
	return uc.Sandbox(), nil
}

// TestProxy 经代理访问一下：Agent 用自己的登录时连的地址，或者第三方接口的地址。
func (uc *AgentSettingUsecase) TestProxy(ctx context.Context, req *v1.TestAgentProxyRequest) (*v1.TestAgentProxyResponse, error) {
	if req.GetProxy().GetNode() == "" {
		return nil, response.BadRequest("先填代理节点")
	}
	if err := uc.checkProxy(req.Proxy); err != nil {
		return nil, err
	}
	var target string
	if req.AgentId != "" {
		a, err := uc.repo.GetAgent(ctx, req.AgentId)
		if err != nil {
			return nil, settingErr(err, ErrAgentNotFound)
		}
		ad, err := adapterOf(a.Adapter)
		if err != nil {
			return nil, err
		}
		if target = ad.Capabilities().ServiceUrl; target == "" {
			return nil, response.BadRequest("这个 Agent 连的地址不固定，测不了")
		}
	} else {
		vendor, ok := uc.vendors[req.Vendor]
		if !ok {
			return nil, response.BadRequest("不认识的接口类型")
		}
		if target = vendor.BaseURL(); target == "" {
			target = strings.TrimSpace(req.BaseUrl)
		}
		if target == "" {
			return nil, response.BadRequest("先填接口地址")
		}
	}
	client, err := uc.httpFor(req.Proxy)
	if err != nil {
		return nil, err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, response.BadRequest("地址不对")
	}
	start := time.Now()
	resp, err := client.Do(hreq)
	if err != nil {
		return nil, response.BadRequest("不通：" + err.Error())
	}
	_ = resp.Body.Close()
	return &v1.TestAgentProxyResponse{Target: target, LatencyMs: time.Since(start).Milliseconds(), Status: int32(resp.StatusCode)}, nil
}

// —— 第三方接口 ——

// Vendors 能加的第三方接口类型，按枚举顺序。
func (uc *AgentSettingUsecase) Vendors() []*v1.AgentVendorInfo {
	out := make([]*v1.AgentVendorInfo, 0, len(uc.vendors))
	for _, v := range uc.vendors {
		_, balance := v.(agentapi.Balancer)
		out = append(out, &v1.AgentVendorInfo{Vendor: v.ID(), Protocols: v.Protocols(), BaseUrl: v.BaseURL(), Balance: balance})
	}
	slices.SortFunc(out, func(a, b *v1.AgentVendorInfo) int { return int(a.Vendor) - int(b.Vendor) })
	return out
}

// presentAccount 不给密钥（只给末四位），列表里代理只给摘要，补上能给哪些协议用和会话数。
func (uc *AgentSettingUsecase) presentAccount(a *v1.AgentAccount, counts *AgentSessionCounts, detail bool) *v1.AgentAccount {
	a.ApiKeyLast4, a.ApiKey = last4(a.ApiKey), ""
	a.ProxySummary = proxySummary(a.Proxy)
	if !detail {
		a.Proxy = nil
	}
	if v, ok := uc.vendors[a.Vendor]; ok {
		a.Protocols = v.Protocols()
	}
	a.SessionCount = counts.Accounts[a.Id]
	return a
}

func (uc *AgentSettingUsecase) ListAccounts(ctx context.Context) ([]*v1.AgentAccount, error) {
	list, err := uc.repo.ListAccounts(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	counts, err := uc.counts(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		uc.presentAccount(a, counts, false)
	}
	return list, nil
}

func (uc *AgentSettingUsecase) accountRow(ctx context.Context, id string, detail bool) (*v1.AgentAccount, error) {
	a, err := uc.repo.GetAccount(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentAccountNotFound)
	}
	counts, err := uc.counts(ctx)
	if err != nil {
		return nil, err
	}
	return uc.presentAccount(a, counts, detail), nil
}

func (uc *AgentSettingUsecase) GetAccount(ctx context.Context, id string) (*v1.AgentAccount, error) {
	return uc.accountRow(ctx, id, true)
}

// cleanModels 整理模型目录：去掉空的、重复的模型和推理等级，长度不能是负数。
func cleanModels(models []*v1.AgentAccountModel) ([]*v1.AgentAccountModel, error) {
	out := make([]*v1.AgentAccountModel, 0, len(models))
	for _, m := range models {
		id := strings.TrimSpace(m.GetId())
		if id == "" || slices.ContainsFunc(out, func(x *v1.AgentAccountModel) bool { return x.Id == id }) {
			continue
		}
		if m.GetContextWindow() < 0 || m.GetMaxOutput() < 0 {
			return nil, response.BadRequest(id + " 的最长上下文、最长输出不能是负数")
		}
		clean := &v1.AgentAccountModel{Id: id, ContextWindow: m.GetContextWindow(), MaxOutput: m.GetMaxOutput()}
		for _, lv := range m.GetLevels() {
			name := strings.TrimSpace(lv.GetName())
			if name == "" || slices.ContainsFunc(clean.Levels, func(x *v1.AgentModelLevel) bool { return x.Name == name }) {
				continue
			}
			clean.Levels = append(clean.Levels, &v1.AgentModelLevel{Name: name, Value: strings.TrimSpace(lv.GetValue())})
		}
		out = append(out, clean)
	}
	return out, nil
}

// SaveAccount 添加或修改第三方接口。修改时密钥留空表示不改；地址、密钥或代理改了，用它的会话重启。
func (uc *AgentSettingUsecase) SaveAccount(ctx context.Context, in *v1.AgentAccount) (*v1.AgentAccount, error) {
	in.Name, in.BaseUrl, in.ApiKey = strings.TrimSpace(in.Name), strings.TrimSpace(in.BaseUrl), strings.TrimSpace(in.ApiKey)
	in.Model, in.FastModel = strings.TrimSpace(in.Model), strings.TrimSpace(in.FastModel)
	models, err := cleanModels(in.Models)
	if err != nil {
		return nil, err
	}
	in.Models = models
	if in.Name == "" {
		return nil, response.BadRequest("名称不能为空")
	}
	if err := uc.checkProxy(in.Proxy); err != nil {
		return nil, err
	}
	taken, err := uc.repo.AccountNameTaken(ctx, in.Name, in.Id)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if taken {
		return nil, response.BadRequest("已经有一个叫 " + in.Name + " 的接口了")
	}
	if in.Id == "" {
		vendor, ok := uc.vendors[in.Vendor]
		if !ok {
			return nil, response.BadRequest("不认识的接口类型")
		}
		if vendor.BaseURL() != "" {
			in.BaseUrl = ""
		} else if in.BaseUrl == "" {
			return nil, response.BadRequest("接口地址不能为空")
		}
		if in.ApiKey == "" {
			return nil, response.BadRequest("API Key 不能为空")
		}
		in.Id = uuid.NewString()
		if err := uc.repo.CreateAccount(ctx, in); err != nil {
			return nil, ErrSystem(err)
		}
		return uc.accountRow(ctx, in.Id, false)
	}
	old, err := uc.repo.GetAccount(ctx, in.Id)
	if err != nil {
		return nil, settingErr(err, ErrAgentAccountNotFound)
	}
	if uc.vendors[old.Vendor].BaseURL() != "" {
		in.BaseUrl = ""
	} else if in.BaseUrl == "" {
		return nil, response.BadRequest("接口地址不能为空")
	}
	if in.ApiKey == "" {
		in.ApiKey = old.ApiKey
	}
	if err := uc.repo.UpdateAccount(ctx, in); err != nil {
		return nil, ErrSystem(err)
	}
	if old.BaseUrl != in.BaseUrl || old.ApiKey != in.ApiKey || !proto.Equal(old.Proxy, in.Proxy) ||
		old.Model != in.Model || old.FastModel != in.FastModel {
		uc.rt().restartAccount(in.Id)
	}
	return uc.accountRow(ctx, in.Id, false)
}

func (uc *AgentSettingUsecase) DeleteAccount(ctx context.Context, id string) error {
	if err := uc.repo.DeleteAccount(ctx, id); err != nil {
		return settingErr(err, ErrAgentAccountNotFound)
	}
	uc.rt().restartAccount(id)
	return nil
}

// conn 连到一个接口：地址、密钥和（配了代理时）经沙箱的客户端。
func (uc *AgentSettingUsecase) conn(vendorID v1.AgentVendor, baseURL, key string, proxy *v1.AgentProxy) (agentapi.Vendor, agentapi.Conn, error) {
	vendor, ok := uc.vendors[vendorID]
	if !ok {
		return nil, agentapi.Conn{}, response.BadRequest("不认识的接口类型")
	}
	client, err := uc.httpFor(proxy)
	if err != nil {
		return nil, agentapi.Conn{}, err
	}
	return vendor, agentapi.Conn{BaseURL: baseURL, APIKey: key, HTTP: client}, nil
}

// TestAccount 用已保存的接口发一条测试消息（主模型），记下结果、耗时，能查余额的顺便查余额。
func (uc *AgentSettingUsecase) TestAccount(ctx context.Context, id string) (*v1.AgentAccount, error) {
	a, err := uc.repo.GetAccount(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentAccountNotFound)
	}
	vendor, conn, err := uc.conn(a.Vendor, a.BaseUrl, a.ApiKey, a.Proxy)
	if err != nil {
		return nil, err
	}
	model := a.Model
	if model == "" && len(a.Models) > 0 {
		model = a.Models[0].Id
	}
	if model == "" {
		return nil, response.BadRequest("先给它加一个模型")
	}
	start := time.Now()
	_, testErr := vendor.Test(ctx, vendor.Protocols()[0], conn, model, "hello")
	latency := time.Since(start).Milliseconds()
	errText, balance := "", a.Balance
	if testErr != nil {
		errText, latency = testErr.Error(), 0
	} else if b, ok := vendor.(agentapi.Balancer); ok {
		if got, err := b.Balance(ctx, conn); err == nil && len(got.Items) > 0 {
			// 每种币种各一项（人民币、美元），都列出来
			parts := make([]string, 0, len(got.Items))
			for _, it := range got.Items {
				parts = append(parts, it.Total+" "+it.Currency)
			}
			balance = strings.Join(parts, " · ")
		}
	}
	if err := uc.repo.SaveAccountTest(ctx, id, time.Now(), errText, latency, balance); err != nil {
		return nil, ErrSystem(err)
	}
	return uc.accountRow(ctx, id, false)
}

// draftConn 还没保存（或正在修改）的接口：修改时密钥留空用已保存的。
func (uc *AgentSettingUsecase) draftConn(ctx context.Context, d *v1.AgentAccountDraft) (agentapi.Vendor, agentapi.Conn, error) {
	key := strings.TrimSpace(d.ApiKey)
	if key == "" && d.Id != "" {
		old, err := uc.repo.GetAccount(ctx, d.Id)
		if err != nil {
			return nil, agentapi.Conn{}, settingErr(err, ErrAgentAccountNotFound)
		}
		key = old.ApiKey
	}
	if key == "" {
		return nil, agentapi.Conn{}, response.BadRequest("先填 API Key")
	}
	if err := uc.checkProxy(d.Proxy); err != nil {
		return nil, agentapi.Conn{}, err
	}
	vendor, conn, err := uc.conn(d.Vendor, strings.TrimSpace(d.BaseUrl), key, d.Proxy)
	if err != nil {
		return nil, conn, err
	}
	if vendor.BaseURL() == "" && conn.BaseURL == "" {
		return nil, conn, response.BadRequest("先填接口地址")
	}
	return vendor, conn, nil
}

func (uc *AgentSettingUsecase) FetchModels(ctx context.Context, d *v1.AgentAccountDraft) ([]string, error) {
	vendor, conn, err := uc.draftConn(ctx, d)
	if err != nil {
		return nil, err
	}
	models, err := vendor.Models(ctx, conn)
	if err != nil {
		return nil, response.BadRequest(err.Error())
	}
	out := make([]string, 0, len(models))
	for _, m := range models {
		out = append(out, m.ID)
	}
	return out, nil
}

// SendTest 用接口能给的每种协议各发一条消息。
func (uc *AgentSettingUsecase) SendTest(ctx context.Context, req *v1.SendAgentAccountTestRequest) ([]*v1.AgentAccountTestReply, error) {
	vendor, conn, err := uc.draftConn(ctx, req.Draft)
	if err != nil {
		return nil, err
	}
	model, message := strings.TrimSpace(req.Model), strings.TrimSpace(req.Message)
	if model == "" || message == "" {
		return nil, response.BadRequest("先选模型、填消息")
	}
	var out []*v1.AgentAccountTestReply
	for _, protocol := range vendor.Protocols() {
		start := time.Now()
		reply, err := vendor.Test(ctx, protocol, conn, model, message)
		r := &v1.AgentAccountTestReply{Protocol: protocol, LatencyMs: time.Since(start).Milliseconds()}
		if err != nil {
			r.Error = err.Error()
		} else {
			r.Reply, r.InputTokens, r.OutputTokens = reply.Text, reply.InputTokens, reply.OutputTokens
		}
		out = append(out, r)
	}
	return out, nil
}

// —— 工作区 ——

// presentProject 补上目录现在的样子（不在了、是不是 Git 仓库、当前分支）和会话数。
func presentProject(p *v1.AgentProject, counts *AgentSessionCounts) *v1.AgentProject {
	if p.State == v1.AgentProjectState_AGENT_PROJECT_STATE_READY {
		if !agentfs.IsDir(p.Path) {
			p.State = v1.AgentProjectState_AGENT_PROJECT_STATE_MISSING
		} else {
			p.IsGit, p.Branch = agentgit.Info(p.Path)
		}
	}
	p.SessionCount = counts.Projects[p.Id]
	return p
}

func (uc *AgentSettingUsecase) ListProjects(ctx context.Context) ([]*v1.AgentProject, error) {
	list, err := uc.repo.ListProjects(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	counts, err := uc.counts(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		presentProject(p, counts)
	}
	return list, nil
}

func (uc *AgentSettingUsecase) GetProject(ctx context.Context, id string) (*v1.AgentProject, error) {
	p, err := uc.repo.GetProject(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentProjectNotFound)
	}
	counts, err := uc.counts(ctx)
	if err != nil {
		return nil, err
	}
	return presentProject(p, counts), nil
}

// Project 工作区（会话那边用）。
func (uc *AgentSettingUsecase) Project(ctx context.Context, id string) (*v1.AgentProject, error) {
	p, err := uc.repo.GetProject(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentProjectNotFound)
	}
	return p, nil
}

// Agent 一个 Agent（会话那边用）。
func (uc *AgentSettingUsecase) Agent(ctx context.Context, id string) (*v1.Agent, error) {
	a, err := uc.repo.GetAgent(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentNotFound)
	}
	return named(a), nil
}

// SaveProject 添加工作区（已有的目录，或者把仓库克隆到一个新目录，克隆在后台做）或改名、改默认值。
func (uc *AgentSettingUsecase) SaveProject(ctx context.Context, req *v1.SaveAgentProjectRequest) (*v1.AgentProject, error) {
	in := req.GetProject()
	if in == nil {
		return nil, response.BadRequest("缺少工作区")
	}
	if in.DefaultAgentId != "" {
		a, err := uc.repo.GetAgent(ctx, in.DefaultAgentId)
		if err != nil {
			return nil, settingErr(err, ErrAgentNotFound)
		}
		ad, err := adapterOf(a.Adapter)
		if err != nil {
			return nil, err
		}
		if err := uc.checkChoice(ctx, ad, in.GetDefaultAccount().GetAccountId(), in.Defaults); err != nil {
			return nil, err
		}
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Id != "" {
		if in.Name == "" {
			return nil, response.BadRequest("名称不能为空")
		}
		if err := uc.repo.UpdateProject(ctx, in); err != nil {
			return nil, settingErr(err, ErrAgentProjectNotFound)
		}
		return uc.GetProject(ctx, in.Id)
	}
	path := strings.TrimSpace(in.Path)
	if !filepath.IsAbs(path) {
		return nil, response.BadRequest("要填服务器上的绝对路径")
	}
	path = filepath.Clean(path)
	taken, err := uc.repo.ProjectPathTaken(ctx, path)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if taken {
		return nil, response.BadRequest("这个目录已经是一个工作区了")
	}
	cloneURL := strings.TrimSpace(req.CloneUrl)
	if cloneURL == "" && !agentfs.IsDir(path) {
		return nil, response.BadRequest("目录不存在")
	}
	if cloneURL != "" && agentfs.IsDir(path) && !agentfs.Empty(path) {
		return nil, response.BadRequest("要克隆到的目录里已经有东西了")
	}
	in.Id, in.Path = uuid.NewString(), path
	if in.Name == "" {
		in.Name = filepath.Base(path)
	}
	in.State = v1.AgentProjectState_AGENT_PROJECT_STATE_READY
	if cloneURL != "" {
		in.State = v1.AgentProjectState_AGENT_PROJECT_STATE_CLONING
	}
	if err := uc.repo.CreateProject(ctx, in); err != nil {
		return nil, ErrSystem(err)
	}
	if cloneURL != "" {
		go uc.clone(in.Id, cloneURL, strings.TrimSpace(req.CloneBranch), path)
	}
	return uc.GetProject(ctx, in.Id)
}

func (uc *AgentSettingUsecase) clone(id, url, branch, path string) {
	ctx, cancel := context.WithTimeout(context.Background(), agentCloneTimeout)
	defer cancel()
	state, errText := v1.AgentProjectState_AGENT_PROJECT_STATE_READY, ""
	if err := agentgit.Clone(ctx, url, branch, path, 0); err != nil {
		state, errText = v1.AgentProjectState_AGENT_PROJECT_STATE_CLONE_FAILED, err.Error()
	}
	if err := uc.repo.SetProjectState(context.Background(), id, state, errText); err != nil {
		uc.log.Errorf("save project %s clone state: %v", id, err)
	}
}

// DeleteProject 只移除记录，目录里的文件不动。
func (uc *AgentSettingUsecase) DeleteProject(ctx context.Context, id string) error {
	if err := uc.repo.DeleteProject(ctx, id); err != nil {
		return settingErr(err, ErrAgentProjectNotFound)
	}
	return nil
}

// BrowseDirs 列一层子目录（添加工作区、附加文件夹时选目录）。
func (uc *AgentSettingUsecase) BrowseDirs(path string) *v1.BrowseAgentDirsResponse {
	current, parent, up, dirs := agentfs.Subdirs(path)
	out := &v1.BrowseAgentDirsResponse{Path: current, Parent: parent, HasParent: up}
	for _, d := range dirs {
		isGit, _ := agentgit.Info(d.Path)
		out.Dirs = append(out.Dirs, &v1.AgentDirEntry{Name: d.Name, Path: d.Path, IsGit: isGit})
	}
	return out
}

// —— MCP 服务器 ——

func maskEntries(entries []*v1.AgentSecretEntry) {
	for _, e := range entries {
		e.ValueLast4, e.Value = last4(e.Value), ""
	}
}

func maskServer(s *v1.AgentServer) *v1.AgentServer {
	maskEntries(s.Env)
	maskEntries(s.Headers)
	return s
}

func (uc *AgentSettingUsecase) ListServers(ctx context.Context) ([]*v1.AgentServer, error) {
	list, err := uc.repo.ListServers(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	for _, s := range list {
		maskServer(s)
	}
	return list, nil
}

func (uc *AgentSettingUsecase) GetServer(ctx context.Context, id string) (*v1.AgentServer, error) {
	s, err := uc.repo.GetServer(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentServerNotFound)
	}
	return maskServer(s), nil
}

// mergeEntries 修改时值留空的项用原来的值。
func mergeEntries(in, old []*v1.AgentSecretEntry) ([]*v1.AgentSecretEntry, error) {
	prev := map[string]string{}
	for _, e := range old {
		prev[e.Name] = e.Value
	}
	out := make([]*v1.AgentSecretEntry, 0, len(in))
	seen := map[string]bool{}
	for _, e := range in {
		name := strings.TrimSpace(e.Name)
		if name == "" || seen[name] {
			return nil, response.BadRequest("名称不能为空或重复")
		}
		seen[name] = true
		value := e.Value
		if value == "" {
			value = prev[name]
		}
		out = append(out, &v1.AgentSecretEntry{Name: name, Value: value})
	}
	return out, nil
}

// SaveServer 添加或修改 MCP 服务器；修改时环境变量、请求头的值留空表示不改。
func (uc *AgentSettingUsecase) SaveServer(ctx context.Context, in *v1.AgentServer) (*v1.AgentServer, error) {
	in.Name, in.Command, in.Url = strings.TrimSpace(in.Name), strings.TrimSpace(in.Command), strings.TrimSpace(in.Url)
	if in.Name == "" {
		return nil, response.BadRequest("名称不能为空")
	}
	switch in.Transport {
	case v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_STDIO:
		if in.Command == "" {
			return nil, response.BadRequest("命令不能为空")
		}
		in.Url, in.Headers = "", nil
	case v1.AgentMcpTransport_AGENT_MCP_TRANSPORT_HTTP:
		if in.Url == "" {
			return nil, response.BadRequest("地址不能为空")
		}
		in.Command, in.Args, in.Env = "", nil, nil
	default:
		return nil, response.BadRequest("不认识的连接方式")
	}
	taken, err := uc.repo.ServerNameTaken(ctx, in.Name, in.Id)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if taken {
		return nil, response.BadRequest("已经有一个叫 " + in.Name + " 的 MCP 服务器了")
	}
	var old *v1.AgentServer
	create := in.Id == ""
	if create {
		in.Id, old = uuid.NewString(), &v1.AgentServer{}
	} else if old, err = uc.repo.GetServer(ctx, in.Id); err != nil {
		return nil, settingErr(err, ErrAgentServerNotFound)
	}
	if in.Env, err = mergeEntries(in.Env, old.Env); err != nil {
		return nil, err
	}
	if in.Headers, err = mergeEntries(in.Headers, old.Headers); err != nil {
		return nil, err
	}
	if err := uc.repo.SaveServer(ctx, in, create); err != nil {
		return nil, ErrSystem(err)
	}
	return uc.GetServer(ctx, in.Id)
}

func (uc *AgentSettingUsecase) DeleteServer(ctx context.Context, id string) error {
	if err := uc.repo.DeleteServer(ctx, id); err != nil {
		return settingErr(err, ErrAgentServerNotFound)
	}
	return nil
}

func (uc *AgentSettingUsecase) SetServerDefault(ctx context.Context, id string, on bool) error {
	if err := uc.repo.SetServerDefault(ctx, id, on); err != nil {
		return settingErr(err, ErrAgentServerNotFound)
	}
	return nil
}

// ImportServers 从一段 MCP 配置 JSON 里加服务器，同名的跳过。
func (uc *AgentSettingUsecase) ImportServers(ctx context.Context, raw string) ([]string, error) {
	servers, err := agentrun.ParseServers([]byte(raw))
	if err != nil {
		return nil, response.BadRequest(err.Error())
	}
	var added []string
	for _, s := range servers {
		taken, err := uc.repo.ServerNameTaken(ctx, s.Name, "")
		if err != nil {
			return nil, ErrSystem(err)
		}
		if taken || s.Name == "" {
			continue
		}
		in := &v1.AgentServer{
			Id: uuid.NewString(), Name: s.Name, Transport: s.Transport, Command: s.Command, Args: s.Args, Url: s.URL,
			Env: entriesOf(s.Env), Headers: entriesOf(s.Headers), DefaultOn: true,
		}
		if err := uc.repo.SaveServer(ctx, in, true); err != nil {
			return nil, ErrSystem(err)
		}
		added = append(added, s.Name)
	}
	return added, nil
}

func entriesOf(m map[string]string) []*v1.AgentSecretEntry {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]*v1.AgentSecretEntry, 0, len(keys))
	for _, k := range keys {
		out = append(out, &v1.AgentSecretEntry{Name: k, Value: m[k]})
	}
	return out
}

// —— 技能 ——

// describeSkill 从 SKILL.md 补上说明和文件数（列表用）。
func (uc *AgentSettingUsecase) describeSkill(s *v1.AgentSkill) *v1.AgentSkill {
	if raw, err := os.ReadFile(uc.skills.Entry(s.Id, s.Name)); err == nil {
		_, s.Description = agentskill.Frontmatter(string(raw))
	}
	s.FileCount = int32(uc.skills.Count(s.Id, s.Name))
	return s
}

func (uc *AgentSettingUsecase) ListSkills(ctx context.Context) ([]*v1.AgentSkill, error) {
	list, err := uc.repo.ListSkills(ctx, false)
	if err != nil {
		return nil, ErrSystem(err)
	}
	for _, s := range list {
		uc.describeSkill(s)
	}
	return list, nil
}

// GetSkill 详情：SKILL.md 的正文和其它文本文件。
func (uc *AgentSettingUsecase) GetSkill(ctx context.Context, id string) (*v1.AgentSkill, error) {
	s, err := uc.repo.GetSkill(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentSkillNotFound)
	}
	files := uc.skills.Read(s.Id, s.Name)
	s.FileCount = int32(len(files))
	for _, f := range files {
		switch {
		case f.Path == agentskill.MainFile:
			_, s.Description, s.Body = agentskill.Split(f.Content)
		case !f.Binary:
			s.Files = append(s.Files, &v1.AgentSkillFile{Path: f.Path, Content: f.Content})
		}
	}
	return s, nil
}

// SaveSkill 新建或修改一个写出来的技能：SKILL.md 和其它文本文件；不是文本的文件原样保留。
func (uc *AgentSettingUsecase) SaveSkill(ctx context.Context, in *v1.AgentSkill) (*v1.AgentSkill, error) {
	in.Name, in.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	if !agentskill.ValidName(in.Name) {
		return nil, response.BadRequest("名称只能用小写字母、数字、点、横线和下划线")
	}
	if in.Description == "" {
		return nil, response.BadRequest("要写什么时候用它")
	}
	taken, err := uc.repo.SkillNameTaken(ctx, in.Name, in.Id)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if taken {
		return nil, response.BadRequest("已经有一个叫 " + in.Name + " 的技能了")
	}
	files := []agentskill.File{{Path: agentskill.MainFile, Content: in.Body}}
	for _, f := range in.Files {
		files = append(files, agentskill.File{Path: f.Path, Content: f.Content})
	}
	create := in.Id == ""
	oldName := ""
	if create {
		in.Id = uuid.NewString()
	} else {
		old, err := uc.repo.GetSkill(ctx, in.Id)
		if err != nil {
			return nil, settingErr(err, ErrAgentSkillNotFound)
		}
		oldName = old.Name
		for _, f := range uc.skills.Read(old.Id, old.Name) {
			if f.Binary {
				files = append(files, f)
			}
		}
	}
	if _, err := uc.skills.Write(in.Id, in.Name, in.Description, oldName, files); err != nil {
		return nil, response.BadRequest(err.Error())
	}
	if create {
		err = uc.repo.CreateSkill(ctx, &v1.AgentSkill{Id: in.Id, Name: in.Name, Source: v1.AgentSkillSource_AGENT_SKILL_SOURCE_WRITTEN, Enabled: true})
	} else {
		err = uc.repo.RenameSkill(ctx, in.Id, in.Name)
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return uc.GetSkill(ctx, in.Id)
}

func (uc *AgentSettingUsecase) DeleteSkill(ctx context.Context, id string) error {
	if err := uc.repo.DeleteSkill(ctx, id); err != nil {
		return settingErr(err, ErrAgentSkillNotFound)
	}
	if err := uc.skills.Remove(id); err != nil {
		return ErrSystem(err)
	}
	return nil
}

func (uc *AgentSettingUsecase) SetSkillEnabled(ctx context.Context, id string, on bool) error {
	if err := uc.repo.SetSkillEnabled(ctx, id, on); err != nil {
		return settingErr(err, ErrAgentSkillNotFound)
	}
	return nil
}

func (uc *AgentSettingUsecase) CreateSkillUpload(ctx context.Context, userID string, req *v1.CreateAgentSkillUploadRequest) (*v1.UploadInfo, error) {
	return uc.files.StageUpload(ctx, userID, req.FileName, req.FileSize, req.Hash, agentskill.MaxArchive)
}

// ImportSkills 从 Git 仓库、上传的压缩包或服务器上的目录导入技能：每个带 SKILL.md 的目录算一个，同名的跳过。
func (uc *AgentSettingUsecase) ImportSkills(ctx context.Context, userID string, req *v1.ImportAgentSkillsRequest) (*v1.ImportAgentSkillsResponse, error) {
	location := strings.TrimSpace(req.Location)
	if location == "" {
		return nil, response.BadRequest("先填来源")
	}
	tmp, err := uc.tmpDir()
	if err != nil {
		return nil, ErrSystem(err)
	}
	defer os.RemoveAll(tmp)
	var found []agentskill.Found
	switch req.Source {
	case v1.AgentSkillSource_AGENT_SKILL_SOURCE_GIT:
		if !strings.HasPrefix(location, "https://") && !strings.HasPrefix(location, "git@") {
			return nil, response.BadRequest("地址要以 https:// 或 git@ 开头")
		}
		repo := filepath.Join(tmp, "repo")
		if err := agentgit.Clone(ctx, location, "", repo, 1); err != nil {
			return nil, response.BadRequest(err.Error())
		}
		found = agentskill.Find(repo, agentgit.RepoName(location))
	case v1.AgentSkillSource_AGENT_SKILL_SOURCE_ZIP:
		staged, err := uc.files.TakeUpload(ctx, userID, location, tmp, agentskill.MaxArchive)
		if err != nil {
			return nil, err
		}
		dest := filepath.Join(tmp, "unzip")
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return nil, ErrSystem(err)
		}
		if err := agentskill.ExtractZip(ctx, staged, dest); err != nil {
			return nil, response.BadRequest(err.Error())
		}
		found = agentskill.Find(dest, "")
	case v1.AgentSkillSource_AGENT_SKILL_SOURCE_DIR:
		if !filepath.IsAbs(location) || !agentfs.IsDir(location) {
			return nil, response.BadRequest("目录不存在")
		}
		found = agentskill.Find(location, filepath.Base(location))
	default:
		return nil, response.BadRequest("不认识的来源")
	}
	out := &v1.ImportAgentSkillsResponse{}
	for _, f := range found {
		taken, err := uc.repo.SkillNameTaken(ctx, f.Name, "")
		if err != nil {
			return nil, ErrSystem(err)
		}
		if taken {
			out.Skipped = append(out.Skipped, f.Name)
			continue
		}
		id := uuid.NewString()
		if _, err := uc.skills.Import(id, f); err != nil {
			_ = uc.skills.Remove(id)
			return nil, response.BadRequest(f.Name + "：" + err.Error())
		}
		if err := uc.repo.CreateSkill(ctx, &v1.AgentSkill{Id: id, Name: f.Name, Source: req.Source, Enabled: true}); err != nil {
			return nil, ErrSystem(err)
		}
		out.Imported = append(out.Imported, f.Name)
	}
	return out, nil
}

// —— 子智能体 ——

// —— 钩子 ——

// hookToolEvents 跟工具有关的事件，只有它们用得上工具名匹配。
var hookToolEvents = []v1.AgentHookEvent{
	v1.AgentHookEvent_AGENT_HOOK_EVENT_PRE_TOOL_USE, v1.AgentHookEvent_AGENT_HOOK_EVENT_POST_TOOL_USE,
	v1.AgentHookEvent_AGENT_HOOK_EVENT_PERMISSION_REQUEST,
}

func (uc *AgentSettingUsecase) ListHooks(ctx context.Context) ([]*v1.AgentHook, error) {
	list, err := uc.repo.ListHooks(ctx, false)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return list, nil
}

func (uc *AgentSettingUsecase) GetHook(ctx context.Context, id string) (*v1.AgentHook, error) {
	h, err := uc.repo.GetHook(ctx, id)
	if err != nil {
		return nil, settingErr(err, ErrAgentHookNotFound)
	}
	return h, nil
}

func (uc *AgentSettingUsecase) SaveHook(ctx context.Context, in *v1.AgentHook) (*v1.AgentHook, error) {
	in.Command, in.Matcher = strings.TrimSpace(in.Command), strings.TrimSpace(in.Matcher)
	if !validEnum(v1.AgentHookEvent_name, in.Event) {
		return nil, response.BadRequest("不认识的时机")
	}
	if in.Command == "" {
		return nil, response.BadRequest("命令不能为空")
	}
	if in.Timeout < 0 {
		return nil, response.BadRequest("超时不能小于 0")
	}
	if !slices.Contains(hookToolEvents, in.Event) {
		in.Matcher = ""
	}
	create := in.Id == ""
	if create {
		in.Id = uuid.NewString()
	}
	if err := uc.repo.SaveHook(ctx, in, create); err != nil {
		return nil, settingErr(err, ErrAgentHookNotFound)
	}
	return uc.GetHook(ctx, in.Id)
}

func (uc *AgentSettingUsecase) SetHookEnabled(ctx context.Context, id string, on bool) error {
	if err := uc.repo.SetHookEnabled(ctx, id, on); err != nil {
		return settingErr(err, ErrAgentHookNotFound)
	}
	return nil
}

func (uc *AgentSettingUsecase) DeleteHook(ctx context.Context, id string) error {
	if err := uc.repo.DeleteHook(ctx, id); err != nil {
		return settingErr(err, ErrAgentHookNotFound)
	}
	return nil
}

// —— 通知 ——

func (uc *AgentSettingUsecase) configBool(ctx context.Context, key common.ConfigKey) (bool, error) {
	raw, err := uc.config.Get(ctx, key)
	if err != nil {
		return false, err
	}
	return strconv.ParseBool(strings.TrimSpace(raw))
}

func (uc *AgentSettingUsecase) configInt(ctx context.Context, key common.ConfigKey) (int32, error) {
	raw, err := uc.config.Get(ctx, key)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	return int32(n), err
}

// —— 运行和编辑器设置 ——

func (uc *AgentSettingUsecase) RunSettings(ctx context.Context) (*v1.AgentRunSettings, error) {
	idle, err := uc.configInt(ctx, common.ConfigAgentIdleMinutes)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.AgentRunSettings{IdleMinutes: idle}, nil
}

func (uc *AgentSettingUsecase) UpdateRunSettings(ctx context.Context, in *v1.AgentRunSettings) (*v1.AgentRunSettings, error) {
	if in.IdleMinutes < 0 || in.IdleMinutes > agentIdleMinutesMax {
		return nil, response.BadRequest(fmt.Sprintf("空闲时间要在 0 到 %d 分钟之间", agentIdleMinutesMax))
	}
	if err := uc.config.BatchUpdate(ctx, map[common.ConfigKey]string{
		common.ConfigAgentIdleMinutes: strconv.Itoa(int(in.IdleMinutes)),
	}); err != nil {
		return nil, ErrSystem(err)
	}
	uc.rt().applyRunSettings(in)
	return in, nil
}

func (uc *AgentSettingUsecase) EditorSettings(ctx context.Context) (*v1.AgentEditorSettings, error) {
	out := &v1.AgentEditorSettings{}
	var err error
	if out.FontSize, err = uc.configInt(ctx, common.ConfigAgentEditorFontSize); err != nil {
		return nil, ErrSystem(err)
	}
	if out.TabSize, err = uc.configInt(ctx, common.ConfigAgentEditorTabSize); err != nil {
		return nil, ErrSystem(err)
	}
	if out.WordWrap, err = uc.configBool(ctx, common.ConfigAgentEditorWordWrap); err != nil {
		return nil, ErrSystem(err)
	}
	if out.AutoSave, err = uc.configBool(ctx, common.ConfigAgentEditorAutoSave); err != nil {
		return nil, ErrSystem(err)
	}
	return out, nil
}

func (uc *AgentSettingUsecase) UpdateEditorSettings(ctx context.Context, in *v1.AgentEditorSettings) (*v1.AgentEditorSettings, error) {
	if in.FontSize < agentFontSizeMin || in.FontSize > agentFontSizeMax {
		return nil, response.BadRequest(fmt.Sprintf("字号要在 %d 到 %d 之间", agentFontSizeMin, agentFontSizeMax))
	}
	if in.TabSize < agentTabSizeMin || in.TabSize > agentTabSizeMax {
		return nil, response.BadRequest(fmt.Sprintf("缩进要在 %d 到 %d 之间", agentTabSizeMin, agentTabSizeMax))
	}
	if err := uc.config.BatchUpdate(ctx, map[common.ConfigKey]string{
		common.ConfigAgentEditorFontSize: strconv.Itoa(int(in.FontSize)),
		common.ConfigAgentEditorTabSize:  strconv.Itoa(int(in.TabSize)),
		common.ConfigAgentEditorWordWrap: strconv.FormatBool(in.WordWrap),
		common.ConfigAgentEditorAutoSave: strconv.FormatBool(in.AutoSave),
	}); err != nil {
		return nil, ErrSystem(err)
	}
	return in, nil
}

// —— 工作区新建会话要的选项 ——

// SessionChoices 能选的 Agent（连同上一次检测到的模型、模式）、第三方接口和 Momoko 加的 MCP 服务器。
func (uc *AgentSettingUsecase) SessionChoices(ctx context.Context) (*v1.AgentSessionChoices, error) {
	agents, err := uc.agents(ctx)
	if err != nil {
		return nil, err
	}
	accounts, err := uc.repo.ListAccounts(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	servers, err := uc.repo.ListServers(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	choices, err := uc.repo.AgentChoices(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.AgentSessionChoices{}
	var lastAt time.Time
	for _, a := range agents {
		ad, ok := agentrun.Lookup(a.Adapter)
		if !ok {
			continue
		}
		c := a.GetCheck()
		choice := &v1.AgentChoice{
			Id: a.Id, Name: a.Name, Adapter: a.Adapter, Capabilities: ad.Capabilities(), LoginState: c.GetLoginState(),
			Identity: c.GetIdentity(), Models: c.GetModels(), Modes: c.GetModes(), OutputStyles: c.GetOutputStyles(),
			Limits: c.GetLimits(), Missing: c.GetMissing(), Commands: c.GetCommands(), Configured: c.GetConfigured(),
			LastAccount: &v1.AgentAccountRef{}, LastOptions: &v1.AgentOptions{},
		}
		if last := choices[a.Id]; last != nil {
			choice.LastAccount.AccountId, choice.LastOptions = last.AccountID, last.Options
			if last.ChosenAt.After(lastAt) {
				lastAt, out.LastAgentId = last.ChosenAt, a.Id
			}
		}
		out.Agents = append(out.Agents, choice)
	}
	for _, a := range accounts {
		out.Accounts = append(out.Accounts, &v1.AgentAccountChoice{
			Id: a.Id, Name: a.Name, Protocols: uc.vendors[a.Vendor].Protocols(), Models: a.Models, Model: a.Model,
		})
	}
	for _, s := range servers {
		out.Servers = append(out.Servers, &v1.AgentServerChoice{Id: s.Id, Name: s.Name, DefaultOn: s.DefaultOn})
	}
	return out, nil
}

// agentNames 会话列表要显示的：每个 Agent（名称、接法）、工作区和第三方接口的名称。
type agentNames struct {
	agents   map[string]*v1.Agent
	projects map[string]string
	accounts map[string]string
}

func (uc *AgentSettingUsecase) names(ctx context.Context) (*agentNames, error) {
	agents, err := uc.agents(ctx)
	if err != nil {
		return nil, err
	}
	projects, err := uc.repo.ListProjects(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	accounts, err := uc.repo.ListAccounts(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &agentNames{agents: map[string]*v1.Agent{}, projects: map[string]string{}, accounts: map[string]string{}}
	for _, a := range agents {
		out.agents[a.Id] = a
	}
	for _, p := range projects {
		out.projects[p.Id] = p.Name
	}
	for _, a := range accounts {
		out.accounts[a.Id] = a.Name
	}
	return out, nil
}

const (
	// 编辑器里能打开的单个文件大小
	agentFileTextMax = 4 << 20
	agentFindMax     = 200
	agentSearchMax   = 500
)

var fileMarks = map[agentgit.Mark]v1.AgentFileChange{
	agentgit.MarkModified:   v1.AgentFileChange_AGENT_FILE_CHANGE_MODIFIED,
	agentgit.MarkAdded:      v1.AgentFileChange_AGENT_FILE_CHANGE_ADDED,
	agentgit.MarkConflicted: v1.AgentFileChange_AGENT_FILE_CHANGE_CONFLICTED,
	agentgit.MarkContains:   v1.AgentFileChange_AGENT_FILE_CHANGE_CONTAINS,
}

// AgentFileUsecase 工作区的文件：会话的工作目录，或者还没有会话时选中的项目目录。路径相对这个目录。
type AgentFileUsecase struct {
	agent     *AgentUsecase
	files     *FileUsecase
	downloads *Downloads
}

func NewAgentFileUsecase(agent *AgentUsecase, files *FileUsecase, downloads *Downloads) *AgentFileUsecase {
	return &AgentFileUsecase{agent: agent, files: files, downloads: downloads}
}

func fileErr(err error) error {
	if err == nil {
		return nil
	}
	return response.BadRequest(err.Error())
}

// List 一层目录，在 Git 仓库里时带上改动标记。
func (uc *AgentFileUsecase) List(ctx context.Context, req *v1.ListAgentFilesRequest) ([]*v1.AgentFileEntry, error) {
	root, err := uc.agent.Dir(ctx, req.Root)
	if err != nil {
		return nil, err
	}
	entries, err := agentfs.List(root, req.Dir)
	if err != nil {
		return nil, fileErr(err)
	}
	var marks map[string]agentgit.Mark
	if isGit, _ := agentgit.Info(root); isGit {
		if marks, err = agentgit.Marks(ctx, root, req.Dir); err != nil {
			return nil, fileErr(err)
		}
	}
	out := make([]*v1.AgentFileEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, &v1.AgentFileEntry{
			Name: e.Name, Path: e.Path, IsDir: e.IsDir, Size: e.Size, ModTime: timestamppb.New(e.ModTime), Change: fileMarks[marks[e.Path]],
		})
	}
	return out, nil
}

// filePath 文件的位置：相对路径按会话或工作区的目录算，绝对路径（消息、回复里提到的）直接用。
func (uc *AgentFileUsecase) filePath(ctx context.Context, root *v1.AgentFileRoot, path string) (string, error) {
	if full := filepath.FromSlash(path); filepath.IsAbs(full) {
		return full, nil
	}
	dir, err := uc.agent.Dir(ctx, root)
	if err != nil {
		return "", err
	}
	full, err := agentfs.SafeJoin(dir, path)
	if err != nil {
		return "", response.BadRequest(err.Error())
	}
	return full, nil
}

// Read 读一个文本文件（不是文本、太大时不给内容）。
func (uc *AgentFileUsecase) Read(ctx context.Context, req *v1.ReadAgentFileRequest) (*v1.ReadAgentFileResponse, error) {
	full, err := uc.filePath(ctx, req.Root, req.Path)
	if err != nil {
		return nil, err
	}
	t, err := agentfs.ReadText(full, agentFileTextMax)
	if err != nil {
		return nil, fileErr(err)
	}
	return &v1.ReadAgentFileResponse{
		Path: req.Path, Content: t.Content, Binary: t.Binary, TooLarge: t.TooLarge, Size: t.Size, ModTime: t.ModTime,
	}, nil
}

// Save 保存文本文件；打开之后又被改过时（不强制）不保存，回 conflict。
func (uc *AgentFileUsecase) Save(ctx context.Context, req *v1.SaveAgentFileRequest) (*v1.SaveAgentFileResponse, error) {
	root, err := uc.agent.Dir(ctx, req.Root)
	if err != nil {
		return nil, err
	}
	base := req.BaseModTime
	if req.Force {
		base = 0
	}
	mod, err := agentfs.SaveText(root, req.Path, req.Content, req.Create, base)
	if errors.Is(err, agentfs.ErrChanged) {
		return &v1.SaveAgentFileResponse{Conflict: true}, nil
	}
	if err != nil {
		return nil, fileErr(err)
	}
	return &v1.SaveAgentFileResponse{ModTime: mod}, nil
}

func (uc *AgentFileUsecase) MakeDir(ctx context.Context, req *v1.CreateAgentDirRequest) error {
	root, err := uc.agent.Dir(ctx, req.Root)
	if err != nil {
		return err
	}
	return fileErr(agentfs.MakeDir(root, req.Path))
}

func (uc *AgentFileUsecase) Move(ctx context.Context, req *v1.MoveAgentFileRequest) error {
	root, err := uc.agent.Dir(ctx, req.Root)
	if err != nil {
		return err
	}
	return fileErr(agentfs.Rename(root, req.From, req.To))
}

func (uc *AgentFileUsecase) Delete(ctx context.Context, req *v1.DeleteAgentFilesRequest) error {
	root, err := uc.agent.Dir(ctx, req.Root)
	if err != nil {
		return err
	}
	for _, p := range req.Paths {
		if err := agentfs.Remove(root, p); err != nil {
			return fileErr(err)
		}
	}
	return nil
}

// Find 按文件名找：Git 仓库里问 git（只看没被忽略的），别的目录有上限地逐层找。
func (uc *AgentFileUsecase) Find(ctx context.Context, req *v1.FindAgentFilesRequest) (*v1.FindAgentFilesResponse, error) {
	root, err := uc.agent.Dir(ctx, req.Root)
	if err != nil {
		return nil, err
	}
	var paths []string
	var truncated bool
	if isGit, _ := agentgit.Info(root); isGit {
		paths, truncated, err = agentgit.FindFiles(ctx, root, req.Keyword, agentFindMax)
	} else {
		paths, truncated, err = agentfs.Find(root, req.Keyword, agentFindMax)
	}
	if err != nil {
		return nil, fileErr(err)
	}
	return &v1.FindAgentFilesResponse{Paths: paths, Truncated: truncated}, nil
}

// Search 按内容搜（字面匹配）。
func (uc *AgentFileUsecase) Search(ctx context.Context, req *v1.SearchAgentFilesRequest) (*v1.SearchAgentFilesResponse, error) {
	if strings.TrimSpace(req.Query) == "" {
		return &v1.SearchAgentFilesResponse{}, nil
	}
	root, err := uc.agent.Dir(ctx, req.Root)
	if err != nil {
		return nil, err
	}
	hits, truncated, err := agentgit.Grep(ctx, root, req.Query, req.CaseSensitive, agentSearchMax)
	if err != nil {
		return nil, fileErr(err)
	}
	out := &v1.SearchAgentFilesResponse{Truncated: truncated}
	for _, h := range hits {
		out.Hits = append(out.Hits, &v1.AgentSearchHit{Path: h.Path, Line: int32(h.Line), Text: h.Text})
	}
	return out, nil
}

// Download 给一个文件开下载（文件管理的下载凭证）；目录不行。
func (uc *AgentFileUsecase) Download(ctx context.Context, userID string, req *v1.CreateAgentFileDownloadRequest) (*v1.FileDownload, error) {
	full, err := uc.filePath(ctx, req.Root, req.Path)
	if err != nil {
		return nil, err
	}
	if !agentfs.IsFile(full) {
		return nil, ErrFileNotExist
	}
	return uc.downloads.Issue(userID, Download{Path: full, Inline: req.Inline})
}

func (uc *AgentFileUsecase) CreateUpload(ctx context.Context, userID string, req *v1.CreateAgentUploadRequest) (*v1.UploadInfo, error) {
	return uc.files.StageUpload(ctx, userID, req.FileName, req.FileSize, req.Hash, agentAttachMax)
}

const (
	// 让 Agent 写提交说明时给它看的改动最多这么长
	agentGitMessageDiff = 60 << 10
	// 历史一页最多多少个提交
	agentGitLogMax = 200
)

var gitChanges = map[agentgit.Change]v1.AgentGitChange{
	agentgit.ChangeModified:    v1.AgentGitChange_AGENT_GIT_CHANGE_MODIFIED,
	agentgit.ChangeAdded:       v1.AgentGitChange_AGENT_GIT_CHANGE_ADDED,
	agentgit.ChangeDeleted:     v1.AgentGitChange_AGENT_GIT_CHANGE_DELETED,
	agentgit.ChangeRenamed:     v1.AgentGitChange_AGENT_GIT_CHANGE_RENAMED,
	agentgit.ChangeCopied:      v1.AgentGitChange_AGENT_GIT_CHANGE_COPIED,
	agentgit.ChangeTypeChanged: v1.AgentGitChange_AGENT_GIT_CHANGE_TYPE_CHANGED,
	agentgit.ChangeUntracked:   v1.AgentGitChange_AGENT_GIT_CHANGE_UNTRACKED,
}

var gitConflicts = map[agentgit.Conflict]v1.AgentGitConflict{
	agentgit.ConflictBothModified:  v1.AgentGitConflict_AGENT_GIT_CONFLICT_BOTH_MODIFIED,
	agentgit.ConflictBothAdded:     v1.AgentGitConflict_AGENT_GIT_CONFLICT_BOTH_ADDED,
	agentgit.ConflictBothDeleted:   v1.AgentGitConflict_AGENT_GIT_CONFLICT_BOTH_DELETED,
	agentgit.ConflictAddedByUs:     v1.AgentGitConflict_AGENT_GIT_CONFLICT_ADDED_BY_US,
	agentgit.ConflictAddedByThem:   v1.AgentGitConflict_AGENT_GIT_CONFLICT_ADDED_BY_THEM,
	agentgit.ConflictDeletedByUs:   v1.AgentGitConflict_AGENT_GIT_CONFLICT_DELETED_BY_US,
	agentgit.ConflictDeletedByThem: v1.AgentGitConflict_AGENT_GIT_CONFLICT_DELETED_BY_THEM,
}

var gitOperations = map[string]v1.AgentGitOperation{
	agentgit.OpMerge:      v1.AgentGitOperation_AGENT_GIT_OPERATION_MERGE,
	agentgit.OpRebase:     v1.AgentGitOperation_AGENT_GIT_OPERATION_REBASE,
	agentgit.OpAm:         v1.AgentGitOperation_AGENT_GIT_OPERATION_AM,
	agentgit.OpCherryPick: v1.AgentGitOperation_AGENT_GIT_OPERATION_CHERRY_PICK,
	agentgit.OpRevert:     v1.AgentGitOperation_AGENT_GIT_OPERATION_REVERT,
	agentgit.OpBisect:     v1.AgentGitOperation_AGENT_GIT_OPERATION_BISECT,
}

var gitDiffSources = map[v1.AgentGitDiffSource]string{
	v1.AgentGitDiffSource_AGENT_GIT_DIFF_SOURCE_UNSTAGED: agentgit.DiffUnstaged,
	v1.AgentGitDiffSource_AGENT_GIT_DIFF_SOURCE_STAGED:   agentgit.DiffStaged,
	v1.AgentGitDiffSource_AGENT_GIT_DIFF_SOURCE_CONFLICT: agentgit.DiffConflict,
	v1.AgentGitDiffSource_AGENT_GIT_DIFF_SOURCE_COMMIT:   agentgit.DiffCommit,
	v1.AgentGitDiffSource_AGENT_GIT_DIFF_SOURCE_STASH:    agentgit.DiffStash,
}

var gitLinesActions = map[v1.AgentGitLinesAction]string{
	v1.AgentGitLinesAction_AGENT_GIT_LINES_ACTION_STAGE:   agentgit.LinesStage,
	v1.AgentGitLinesAction_AGENT_GIT_LINES_ACTION_UNSTAGE: agentgit.LinesUnstage,
	v1.AgentGitLinesAction_AGENT_GIT_LINES_ACTION_DISCARD: agentgit.LinesDiscard,
}

var gitResetModes = map[v1.AgentGitResetMode]string{
	v1.AgentGitResetMode_AGENT_GIT_RESET_MODE_SOFT:  agentgit.ResetSoft,
	v1.AgentGitResetMode_AGENT_GIT_RESET_MODE_MIXED: agentgit.ResetMixed,
	v1.AgentGitResetMode_AGENT_GIT_RESET_MODE_HARD:  agentgit.ResetHard,
}

// 空为按仓库自己的设置
var gitPullModes = map[v1.AgentGitPullMode]string{
	v1.AgentGitPullMode_AGENT_GIT_PULL_MODE_UNSPECIFIED: "",
	v1.AgentGitPullMode_AGENT_GIT_PULL_MODE_MERGE:       agentgit.PullMerge,
	v1.AgentGitPullMode_AGENT_GIT_PULL_MODE_REBASE:      agentgit.PullRebase,
	v1.AgentGitPullMode_AGENT_GIT_PULL_MODE_FF_ONLY:     agentgit.PullFFOnly,
}

var gitSequenceActions = map[v1.AgentGitOperationAction]string{
	v1.AgentGitOperationAction_AGENT_GIT_OPERATION_ACTION_CONTINUE: agentgit.SequenceContinue,
	v1.AgentGitOperationAction_AGENT_GIT_OPERATION_ACTION_SKIP:     agentgit.SequenceSkip,
	v1.AgentGitOperationAction_AGENT_GIT_OPERATION_ACTION_ABORT:    agentgit.SequenceAbort,
}

// AgentGitUsecase 工作区的 Git 面板：会话（或项目）的工作目录所在的那一个仓库。路径都相对仓库根目录。
type AgentGitUsecase struct {
	agent *AgentUsecase
}

func NewAgentGitUsecase(agent *AgentUsecase) *AgentGitUsecase {
	return &AgentGitUsecase{agent: agent}
}

func gitErr(err error) error {
	if err == nil {
		return nil
	}
	return response.BadRequest(err.Error())
}

// repo 工作目录所在仓库的根目录；不在仓库里时报错。
func (uc *AgentGitUsecase) repo(ctx context.Context, root *v1.AgentFileRoot) (string, error) {
	dir, err := uc.agent.Dir(ctx, root)
	if err != nil {
		return "", err
	}
	top, _, ok, err := agentgit.Root(ctx, dir)
	if err != nil {
		return "", gitErr(err)
	}
	if !ok {
		return "", response.BadRequest("这个目录不在 Git 仓库里")
	}
	return top, nil
}

func gitFilePB(f agentgit.File) *v1.AgentGitFile {
	return &v1.AgentGitFile{
		Path: f.Path, OrigPath: f.OrigPath, Change: gitChanges[f.Change()], Conflict: gitConflicts[f.Conflict()],
		Added: int32(f.Added), Deleted: int32(f.Deleted), Binary: f.Binary,
	}
}

func gitFilesPB(files []agentgit.File) []*v1.AgentGitFile {
	out := make([]*v1.AgentGitFile, 0, len(files))
	for _, f := range files {
		out = append(out, gitFilePB(f))
	}
	return out
}

func gitTime(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func (uc *AgentGitUsecase) Status(ctx context.Context, root *v1.AgentFileRoot) (*v1.AgentGitStatus, error) {
	dir, err := uc.agent.Dir(ctx, root)
	if err != nil {
		return nil, err
	}
	top, prefix, ok, err := agentgit.Root(ctx, dir)
	if err != nil {
		return nil, gitErr(err)
	}
	if !ok {
		return &v1.AgentGitStatus{NotRepo: true}, nil
	}
	st, err := agentgit.GetStatus(ctx, top)
	if err != nil {
		return nil, gitErr(err)
	}
	return &v1.AgentGitStatus{
		Root: top, Prefix: prefix, Branch: st.Branch, Head: st.Head, Upstream: st.Upstream, UpstreamGone: st.UpstreamGone,
		Ahead: int32(st.Ahead), Behind: int32(st.Behind), Operation: gitOperations[st.Operation], OperationRef: st.OperationRef,
		OperationOnto: st.OperationOnto, OperationStep: int32(st.OperationStep), OperationTotal: int32(st.OperationTotal),
		Staged: gitFilesPB(st.Staged), Unstaged: gitFilesPB(st.Unstaged), Conflicted: gitFilesPB(st.Conflicted),
		Stashes: int32(st.Stashes), Remotes: st.Remotes, Truncated: st.Truncated, LastMessage: st.LastMessage,
	}, nil
}

func (uc *AgentGitUsecase) Diff(ctx context.Context, req *v1.GetAgentGitDiffRequest) (*v1.AgentGitDiff, error) {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return nil, err
	}
	source, ok := gitDiffSources[req.Source]
	if !ok {
		return nil, response.BadRequest("不认识的改动来源")
	}
	d, err := agentgit.GetDiff(ctx, dir, source, req.Path, req.OrigPath, req.Ref)
	if err != nil {
		return nil, gitErr(err)
	}
	return &v1.AgentGitDiff{Patch: d.Patch, Binary: d.Binary, TooLarge: d.TooLarge}, nil
}

func (uc *AgentGitUsecase) Files(ctx context.Context, req *v1.UpdateAgentGitFilesRequest) error {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return err
	}
	switch req.Action {
	case v1.AgentGitFilesAction_AGENT_GIT_FILES_ACTION_STAGE:
		err = agentgit.StageFiles(ctx, dir, req.Paths, req.All)
	case v1.AgentGitFilesAction_AGENT_GIT_FILES_ACTION_UNSTAGE:
		err = agentgit.UnstageFiles(ctx, dir, req.Paths, req.All)
	case v1.AgentGitFilesAction_AGENT_GIT_FILES_ACTION_DISCARD:
		err = agentgit.DiscardFiles(ctx, dir, req.Paths, req.All)
	case v1.AgentGitFilesAction_AGENT_GIT_FILES_ACTION_OURS:
		err = agentgit.ResolveFiles(ctx, dir, req.Paths, agentgit.SideOurs)
	case v1.AgentGitFilesAction_AGENT_GIT_FILES_ACTION_THEIRS:
		err = agentgit.ResolveFiles(ctx, dir, req.Paths, agentgit.SideTheirs)
	case v1.AgentGitFilesAction_AGENT_GIT_FILES_ACTION_RESOLVE:
		err = agentgit.ResolveFiles(ctx, dir, req.Paths, "")
	case v1.AgentGitFilesAction_AGENT_GIT_FILES_ACTION_IGNORE:
		err = agentgit.IgnoreFiles(dir, req.Paths)
	default:
		return response.BadRequest("不认识的操作")
	}
	return gitErr(err)
}

func (uc *AgentGitUsecase) Lines(ctx context.Context, req *v1.ApplyAgentGitLinesRequest) error {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return err
	}
	action, ok := gitLinesActions[req.Action]
	if !ok {
		return response.BadRequest("不认识的操作")
	}
	lines := make([]int, 0, len(req.Lines))
	for _, l := range req.Lines {
		lines = append(lines, int(l))
	}
	return gitErr(agentgit.ApplyLines(ctx, dir, req.Path, req.Patch, lines, action))
}

func (uc *AgentGitUsecase) Commit(ctx context.Context, req *v1.CommitAgentGitRequest) (string, error) {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return "", err
	}
	head, err := agentgit.Commit(ctx, dir, agentgit.CommitOptions{
		Message: req.Message, Amend: req.Amend, All: req.All, NoVerify: req.NoVerify, Signoff: req.Signoff,
	})
	return head, gitErr(err)
}

// WriteMessage 让会话的 Agent 按要提交的改动和最近的提交说明写一条提交说明。
func (uc *AgentGitUsecase) WriteMessage(ctx context.Context, threadID string) (string, error) {
	dir, err := uc.repo(ctx, &v1.AgentFileRoot{Target: &v1.AgentFileRoot_ThreadId{ThreadId: threadID}})
	if err != nil {
		return "", err
	}
	diff, staged, recent := agentgit.MessageContext(ctx, dir, agentGitMessageDiff)
	if strings.TrimSpace(diff) == "" {
		return "", response.BadRequest("没有可以提交的改动")
	}
	scope := "全部改动"
	if staged {
		scope = "暂存的改动"
	}
	prompt := "给下面这些" + scope + "写一条 Git 提交说明。语言和写法跟最近的提交说明保持一致；" +
		"只回复提交说明本身，不要解释，不要加引号或代码块，也不要改任何文件。\n\n最近的提交说明：\n" +
		strings.Join(recent, "\n") + "\n\n改动：\n" + diff
	return uc.agent.Ask(ctx, threadID, prompt)
}

func (uc *AgentGitUsecase) Reset(ctx context.Context, req *v1.ResetAgentGitRequest) error {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return err
	}
	mode, ok := gitResetModes[req.Mode]
	if !ok {
		return response.BadRequest("不认识的重置方式")
	}
	return gitErr(agentgit.Reset(ctx, dir, req.Target, mode))
}

func gitBranchesPB(list []agentgit.Branch, inWorktree map[string]bool) []*v1.AgentGitBranch {
	out := make([]*v1.AgentGitBranch, 0, len(list))
	for _, b := range list {
		out = append(out, &v1.AgentGitBranch{
			Name: b.Name, Commit: b.Commit, Subject: b.Subject, Date: gitTime(b.Date), Current: b.Current, Upstream: b.Upstream,
			UpstreamGone: b.UpstreamGone, Ahead: int32(b.Ahead), Behind: int32(b.Behind), InWorktree: inWorktree[b.Name],
		})
	}
	return out
}

func (uc *AgentGitUsecase) Refs(ctx context.Context, root *v1.AgentFileRoot) (*v1.ListAgentGitRefsResponse, error) {
	dir, err := uc.repo(ctx, root)
	if err != nil {
		return nil, err
	}
	refs, err := agentgit.ListRefs(ctx, dir)
	if err != nil {
		return nil, gitErr(err)
	}
	inWorktree, err := agentgit.WorktreeBranches(ctx, dir)
	if err != nil {
		return nil, gitErr(err)
	}
	out := &v1.ListAgentGitRefsResponse{
		Branches: gitBranchesPB(refs.Branches, inWorktree), RemoteBranches: gitBranchesPB(refs.RemoteBranches, nil),
	}
	for _, t := range refs.Tags {
		out.Tags = append(out.Tags, &v1.AgentGitTag{Name: t.Name, Commit: t.Commit, Subject: t.Subject, Date: gitTime(t.Date)})
	}
	for _, r := range refs.Remotes {
		out.Remotes = append(out.Remotes, &v1.AgentGitRemote{Name: r.Name, FetchUrl: r.FetchURL, PushUrl: r.PushURL})
	}
	return out, nil
}

// Ref 分支、标签的操作；返回 git 说的话（合并、变基、推送时有）。
func (uc *AgentGitUsecase) Ref(ctx context.Context, req *v1.UpdateAgentGitRefRequest) (string, error) {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return "", err
	}
	var out string
	switch req.Action {
	case v1.AgentGitRefAction_AGENT_GIT_REF_ACTION_CHECKOUT:
		out, err = agentgit.Checkout(ctx, dir, req.Name)
	case v1.AgentGitRefAction_AGENT_GIT_REF_ACTION_CREATE_BRANCH:
		err = agentgit.CreateBranch(ctx, dir, req.Name, req.From, req.Checkout)
	case v1.AgentGitRefAction_AGENT_GIT_REF_ACTION_RENAME_BRANCH:
		err = agentgit.RenameBranch(ctx, dir, req.Name, req.NewName)
	case v1.AgentGitRefAction_AGENT_GIT_REF_ACTION_DELETE_BRANCH:
		err = agentgit.DeleteBranch(ctx, dir, req.Name, req.Force)
	case v1.AgentGitRefAction_AGENT_GIT_REF_ACTION_DELETE_REMOTE_BRANCH:
		out, err = agentgit.DeleteRemoteBranch(ctx, dir, req.Name)
	case v1.AgentGitRefAction_AGENT_GIT_REF_ACTION_MERGE:
		out, err = agentgit.Merge(ctx, dir, req.Name)
	case v1.AgentGitRefAction_AGENT_GIT_REF_ACTION_REBASE:
		out, err = agentgit.Rebase(ctx, dir, req.Name)
	case v1.AgentGitRefAction_AGENT_GIT_REF_ACTION_CREATE_TAG:
		err = agentgit.CreateTag(ctx, dir, req.Name, req.From, req.Message)
	case v1.AgentGitRefAction_AGENT_GIT_REF_ACTION_DELETE_TAG:
		err = agentgit.DeleteTag(ctx, dir, req.Name)
	case v1.AgentGitRefAction_AGENT_GIT_REF_ACTION_PUSH_TAG:
		out, err = agentgit.PushTag(ctx, dir, req.Remote, req.Name, false)
	case v1.AgentGitRefAction_AGENT_GIT_REF_ACTION_DELETE_REMOTE_TAG:
		out, err = agentgit.PushTag(ctx, dir, req.Remote, req.Name, true)
	default:
		return "", response.BadRequest("不认识的操作")
	}
	return out, gitErr(err)
}

func (uc *AgentGitUsecase) Sync(ctx context.Context, req *v1.SyncAgentGitRequest) (string, error) {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return "", err
	}
	var out string
	switch req.Action {
	case v1.AgentGitSyncAction_AGENT_GIT_SYNC_ACTION_FETCH:
		out, err = agentgit.Fetch(ctx, dir, req.Remote)
	case v1.AgentGitSyncAction_AGENT_GIT_SYNC_ACTION_PULL:
		mode, ok := gitPullModes[req.PullMode]
		if !ok {
			return "", response.BadRequest("不认识的拉取方式")
		}
		out, err = agentgit.Pull(ctx, dir, mode)
	case v1.AgentGitSyncAction_AGENT_GIT_SYNC_ACTION_PUSH:
		out, err = agentgit.Push(ctx, dir, req.Remote, req.Force, req.Tags)
	default:
		return "", response.BadRequest("不认识的操作")
	}
	return out, gitErr(err)
}

func (uc *AgentGitUsecase) Remote(ctx context.Context, req *v1.UpdateAgentGitRemoteRequest) error {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return err
	}
	switch req.Action {
	case v1.AgentGitRemoteAction_AGENT_GIT_REMOTE_ACTION_ADD:
		err = agentgit.AddRemote(ctx, dir, req.Name, req.Url)
	case v1.AgentGitRemoteAction_AGENT_GIT_REMOTE_ACTION_SET_URL:
		err = agentgit.SetRemoteURL(ctx, dir, req.Name, req.Url)
	case v1.AgentGitRemoteAction_AGENT_GIT_REMOTE_ACTION_RENAME:
		err = agentgit.RenameRemote(ctx, dir, req.Name, req.NewName)
	case v1.AgentGitRemoteAction_AGENT_GIT_REMOTE_ACTION_REMOVE:
		err = agentgit.RemoveRemote(ctx, dir, req.Name)
	default:
		return response.BadRequest("不认识的操作")
	}
	return gitErr(err)
}

func (uc *AgentGitUsecase) Stashes(ctx context.Context, root *v1.AgentFileRoot) ([]*v1.AgentGitStash, error) {
	dir, err := uc.repo(ctx, root)
	if err != nil {
		return nil, err
	}
	list, err := agentgit.ListStashes(ctx, dir)
	if err != nil {
		return nil, gitErr(err)
	}
	out := make([]*v1.AgentGitStash, 0, len(list))
	for _, s := range list {
		out = append(out, &v1.AgentGitStash{Index: int32(s.Index), Hash: s.Hash, Message: s.Message, Branch: s.Branch, Date: gitTime(s.Date)})
	}
	return out, nil
}

func (uc *AgentGitUsecase) Stash(ctx context.Context, req *v1.UpdateAgentGitStashRequest) (string, error) {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return "", err
	}
	var out string
	switch req.Action {
	case v1.AgentGitStashAction_AGENT_GIT_STASH_ACTION_PUSH:
		out, err = agentgit.StashPush(ctx, dir, req.Message, req.Untracked, req.Staged, req.Paths)
	case v1.AgentGitStashAction_AGENT_GIT_STASH_ACTION_APPLY:
		out, err = agentgit.StashApply(ctx, dir, req.Hash, false, req.Index)
	case v1.AgentGitStashAction_AGENT_GIT_STASH_ACTION_POP:
		out, err = agentgit.StashApply(ctx, dir, req.Hash, true, req.Index)
	case v1.AgentGitStashAction_AGENT_GIT_STASH_ACTION_DROP:
		err = agentgit.StashDrop(ctx, dir, req.Hash)
	default:
		return "", response.BadRequest("不认识的操作")
	}
	return out, gitErr(err)
}

// Operation 拣选、还原一个提交，或者继续、跳过、中止进行中的操作。
func (uc *AgentGitUsecase) Operation(ctx context.Context, req *v1.RunAgentGitOperationRequest) (string, error) {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return "", err
	}
	var out string
	switch req.Action {
	case v1.AgentGitOperationAction_AGENT_GIT_OPERATION_ACTION_CHERRY_PICK:
		out, err = agentgit.CherryPick(ctx, dir, req.Commit)
	case v1.AgentGitOperationAction_AGENT_GIT_OPERATION_ACTION_REVERT:
		out, err = agentgit.RevertCommit(ctx, dir, req.Commit)
	default:
		action, ok := gitSequenceActions[req.Action]
		if !ok {
			return "", response.BadRequest("不认识的操作")
		}
		out, err = agentgit.Sequence(ctx, dir, action)
	}
	return out, gitErr(err)
}

func gitCommitPB(c agentgit.LogCommit) *v1.AgentGitCommit {
	return &v1.AgentGitCommit{
		Hash: c.Hash, ShortHash: c.Short, Parents: c.Parents, Author: c.Author, Email: c.Email, Date: gitTime(c.Date),
		Subject: c.Subject, Refs: c.Refs,
	}
}

func (uc *AgentGitUsecase) Log(ctx context.Context, req *v1.ListAgentGitLogRequest) (*v1.ListAgentGitLogResponse, error) {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return nil, err
	}
	if req.Limit <= 0 || req.Limit > agentGitLogMax || req.Skip < 0 {
		return nil, response.BadRequest("分页不对")
	}
	list, more, err := agentgit.Log(ctx, dir, agentgit.LogOptions{
		Skip: int(req.Skip), Limit: int(req.Limit), Ref: req.Ref, All: req.All, Path: req.Path, Keyword: req.Keyword,
	})
	if err != nil {
		return nil, gitErr(err)
	}
	out := &v1.ListAgentGitLogResponse{More: more}
	for _, c := range list {
		out.Commits = append(out.Commits, gitCommitPB(c))
	}
	return out, nil
}

func (uc *AgentGitUsecase) CommitDetail(ctx context.Context, req *v1.GetAgentGitCommitRequest) (*v1.AgentGitCommitDetail, error) {
	dir, err := uc.repo(ctx, req.Root)
	if err != nil {
		return nil, err
	}
	d, err := agentgit.GetCommit(ctx, dir, req.Hash, req.Stash)
	if err != nil {
		return nil, gitErr(err)
	}
	return &v1.AgentGitCommitDetail{
		Commit: gitCommitPB(d.LogCommit), Body: d.Body, Committer: d.Committer, CommitDate: gitTime(d.CommitDate), Files: gitFilesPB(d.Files),
	}, nil
}

// Init 在工作目录里建一个仓库。
func (uc *AgentGitUsecase) Init(ctx context.Context, root *v1.AgentFileRoot) error {
	dir, err := uc.agent.Dir(ctx, root)
	if err != nil {
		return err
	}
	return gitErr(agentgit.Init(ctx, dir))
}
