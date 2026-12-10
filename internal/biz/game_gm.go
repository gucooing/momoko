package biz

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	entschema "momoko/internal/data/ent/schema"
	"momoko/pkg/mgp"
	"momoko/pkg/mgp/games"
	"momoko/pkg/response"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var (
	ErrGmCommandNotFound        = response.BadRequest("这款游戏没有这个操作")
	ErrGmTargets                = response.BadRequest("操作目标不正确")
	ErrGmExecutionNotFound      = response.BadRequest("GM 记录不存在")
	ErrGmNotPending             = response.BadRequest("这条申请已经处理过了")
	ErrGmConfigConflict         = response.BadRequest("服务端的配置已被修改，请刷新后再发布")
	ErrGmConfigInvalidJSON      = response.BadRequest("配置内容不是有效的 JSON")
	ErrGmConfigNoDraft          = response.BadRequest("没有可发布的草稿")
	ErrGmConfigUnknown          = response.BadRequest("没有这份配置")
	ErrGmConfigRevisionNotFound = response.BadRequest("版本不存在")
	ErrGmParams                 = response.BadRequest("操作参数无效")
	ErrGmGameUnsupported        = response.BadRequest("这台服务器的游戏不支持这项功能")
)

// GmActor 执行操作的人。
type GmActor struct {
	UserID string
	Name   string
	// Kind admin 管理员 / player 玩家自助
	Kind string
	// Channel admin Momoko 后台 / passport 通行证 / game 游戏内
	Channel  string
	IP       string
	Platform string
}

// GmPassport 游戏账号属于的通行证（GM 页面展示用）：游戏在玩家条目里给出 passportUid，或游玩记录里缓存的 pid。
type GmPassport struct {
	PID            string
	PassportUserID string
	Username       string
	Name           string
}

// GmExecutionFilter GM 记录筛选。
type GmExecutionFilter struct {
	ServerID      string
	ActorKind     string
	ActorID       string
	Statuses      []string
	Risk          string
	Command       string
	PID           string
	Q             string
	Since, Until  *time.Time
	IncludeDryRun bool
	Page, Size    int
}

// GmRepo GM 运营在 Momoko 侧的持久化：执行记录、玩家自助、配置版本与绑定查询。
type GmRepo interface {
	CreateExecution(ctx context.Context, e *gen.GmExecution) (*gen.GmExecution, error)
	SaveExecution(ctx context.Context, e *gen.GmExecution) (*gen.GmExecution, error)
	GetExecution(ctx context.Context, id string) (*gen.GmExecution, error)
	ListExecutions(ctx context.Context, f GmExecutionFilter) ([]*gen.GmExecution, int, error)
	// CountExecutions 统计时间范围内（不含试运行）的 all / admin / player / pending / failed。
	CountExecutions(ctx context.Context, serverID string, since, until *time.Time) (map[string]int32, error)
	ListPending(ctx context.Context, serverID string, limit int) ([]*gen.GmExecution, error)
	CountPending(ctx context.Context, serverID string) (int, error)
	CountByTarget(ctx context.Context, serverID, pid string) (int, error)
	// CountUses 统计某执行者某指令在 since 之后有效（成功、部分成功、执行中、待审批）的次数；since 为零值时统计全部。
	CountUses(ctx context.Context, serverID, actorID, command string, since time.Time) (int, error)
	// LastUse 返回某执行者某指令最近一次有效执行的时间。
	LastUse(ctx context.Context, serverID, actorID, command string) (*gen.GmExecution, error)
	// PriorUses 统计某玩家某指令此前成功执行的次数。
	PriorUses(ctx context.Context, serverID, command, pid string) (int, error)

	ListSelfService(ctx context.Context, serverID string) ([]*gen.GmSelfService, error)
	GetSelfService(ctx context.Context, serverID, command string) (*gen.GmSelfService, error)
	SaveSelfService(ctx context.Context, p *gen.GmSelfService) (*gen.GmSelfService, error)

	GetConfigDraft(ctx context.Context, serverID, domain string) (*gen.GameConfigRevision, error)
	SaveConfigDraft(ctx context.Context, r *gen.GameConfigRevision) (*gen.GameConfigRevision, error)
	DeleteConfigDraft(ctx context.Context, serverID, domain string) error
	// ListConfigDrafts 一台服务器的所有草稿（不含内容），最近修改的在前
	ListConfigDrafts(ctx context.Context, serverID string) ([]*gen.GameConfigRevision, error)
	// PublishConfig 写入一条已发布版本（seq 递增）并删除草稿。
	PublishConfig(ctx context.Context, r *gen.GameConfigRevision) (*gen.GameConfigRevision, error)
	ListConfigRevisions(ctx context.Context, serverID, domain string, page, size int) ([]*gen.GameConfigRevision, int, error)
	GetConfigRevision(ctx context.Context, id string) (*gen.GameConfigRevision, error)
	LastPublished(ctx context.Context, serverID string) (map[string]*gen.GameConfigRevision, error)

	// PassportUsers 通行证用户 id → 用户名与昵称（PID 为空）。
	PassportUsers(ctx context.Context, ids []string) (map[string]*GmPassport, error)
	// PassportsByPIDs 游玩记录里缓存的 pid 属于的通行证（客户端日志用）。
	PassportsByPIDs(ctx context.Context, serverID string, pids []string) ([]*GmPassport, error)
	// FindPassportPIDs 用户名或昵称匹配的通行证在这台服务器上的 pid（游玩记录里缓存的）。
	FindPassportPIDs(ctx context.Context, serverID, q string, limit int) ([]string, error)
	// PassportPlayerCount 用通行证进过这台服务器的玩家数。
	PassportPlayerCount(ctx context.Context, serverID string) (int, error)
}

// GmUsecase GM 运营（管理端）的通用部分：操作执行与审计（GM 记录）、审批、玩家自助规则的设置、配置文档的草稿与版本、
// 玩家上传的客户端日志（game_client_log.go）。
// 游戏特有的操作与配置文档由游戏的用例（学マス：GakumasUsecase）给出；玩家自助的执行与客户端日志的上传在通行证一侧（PassportUsecase）。
type GmUsecase struct {
	servers    *GameServerUsecase
	repo       GmRepo
	passports  PassportRepo
	clientLogs GmClientLogRepo
	users      UserRepo
	log        *log.Helper
}

func NewGmUsecase(servers *GameServerUsecase, repo GmRepo, passports PassportRepo, clientLogs GmClientLogRepo, users UserRepo, logger log.Logger) *GmUsecase {
	return &GmUsecase{
		servers:    servers,
		repo:       repo,
		passports:  passports,
		clientLogs: clientLogs,
		users:      users,
		log:        log.NewHelper(log.With(logger, "module", "biz/game_gm")),
	}
}

// Servers 返回游戏服务器用例。
func (uc *GmUsecase) Servers() *GameServerUsecase { return uc.servers }

// Repo 返回 GM 持久化（邮件、兑换码、通行证等同属 GM 的用例使用）。
func (uc *GmUsecase) Repo() GmRepo { return uc.repo }

// AdminActor 由当前登录的管理员生成执行者。
func (uc *GmUsecase) AdminActor(ctx context.Context, userID, ip, platform string) GmActor {
	a := GmActor{UserID: userID, Kind: "admin", Channel: "admin", IP: ip, Platform: platform}
	if u, err := uc.users.FindByID(ctx, userID); err == nil {
		a.Name = u.Name
		if a.Name == "" {
			a.Name = u.Username
		}
	}
	return a
}

// Context 返回 GM 页面上下文。
func (uc *GmUsecase) Context(ctx context.Context, userID, serverID string) (*v1.GetGmContextResponse, error) {
	s, err := uc.servers.Get(ctx, serverID)
	if err != nil {
		return nil, err
	}
	out := &v1.GetGmContextResponse{
		Server:   uc.servers.Brief(ctx, s),
		Timezone: uc.servers.Location(s).String(),
	}
	if n, err := uc.repo.CountPending(ctx, serverID); err == nil {
		out.PendingApprovals = int32(n)
	}
	if list, err := uc.repo.ListSelfService(ctx, serverID); err == nil {
		for _, p := range list {
			if p.Enabled {
				out.SelfServiceEnabled++
			}
		}
	}
	if n, err := uc.repo.PassportPlayerCount(ctx, serverID); err == nil {
		out.PassportPlayers = int32(n)
	}
	return out, nil
}

func gmPassportProto(p *GmPassport, ban *gen.PassportPlay) *v1.GmPlayerPassport {
	out := &v1.GmPlayerPassport{
		Pid:            p.PID,
		PassportUserId: p.PassportUserID,
		Username:       p.Username,
		Name:           p.Name,
	}
	if ban != nil {
		out.Ban = &v1.GmPassportBan{
			Until:    tsOrNil(ban.BanUntil),
			Reason:   ban.BanReason,
			Operator: ban.BannedBy,
			BannedAt: tsOrNil(ban.BannedAt),
		}
	}
	return out
}

// GmPlayerRef 玩家条目里的 pid 与游戏给出的通行证用户 id。
type GmPlayerRef struct {
	PID         string
	PassportUID string
}

// Passports 这些玩家属于的通行证与通行证在这台服务器上的封禁（游戏在玩家条目里给出 passportUid；没有的不返回）。
func (uc *GmUsecase) Passports(ctx context.Context, serverID string, players []GmPlayerRef) ([]*v1.GmPlayerPassport, error) {
	ids := make([]string, 0, len(players))
	for _, p := range players {
		if p.PassportUID != "" {
			ids = append(ids, p.PassportUID)
		}
	}
	out := []*v1.GmPlayerPassport{}
	if len(ids) == 0 {
		return out, nil
	}
	users, err := uc.repo.PassportUsers(ctx, ids)
	if err != nil {
		return nil, ErrSystem(err)
	}
	banned, _, err := uc.passports.ServerPlays(ctx, PassportServerUserFilter{
		ServerID: serverID,
		UserIDs:  ids,
		State:    passportAccessBanned,
		Now:      time.Now(),
		Limit:    len(ids),
	})
	if err != nil {
		return nil, ErrSystem(err)
	}
	bans := make(map[string]*gen.PassportPlay, len(banned))
	for _, b := range banned {
		bans[b.UserID] = b
	}
	for _, p := range players {
		if p.PassportUID == "" {
			continue
		}
		gp := &GmPassport{PID: p.PID, PassportUserID: p.PassportUID}
		if u, ok := users[p.PassportUID]; ok {
			gp.Username, gp.Name = u.Username, u.Name
		}
		out = append(out, gmPassportProto(gp, bans[p.PassportUID]))
	}
	return out, nil
}

// Momoko 自己执行的玩家操作（每款游戏都有）：封禁、解封作用于玩家属于的通行证在这台服务器上的使用权限
// （passport_plays，与通行证页面的封禁是同一份），游戏服务端没有账号封禁；封禁后经 MGP 踢下线。
// 被封禁的人用不了游戏空间与自助，所以不开放给玩家自助。
const (
	GmOpBan   = "player.ban"
	GmOpUnban = "player.unban"
)

var gmPassportOps = []mgp.Operation{
	{ID: GmOpBan, Title: "封禁", Group: "账号", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers},
	{ID: GmOpUnban, Title: "解封", Group: "账号", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers},
}

// gmOperations 一款游戏在 GM 里的全部操作：游戏的操作，加上 Momoko 自己执行的封禁、解封。
func gmOperations(g mgp.Game) []mgp.Operation {
	return append(slices.Clone(g.Operations()), gmPassportOps...)
}

// GmBanParams player.ban 的参数：Until 为截止时间（Unix 毫秒，0 为永久），Reason 为原因（玩家能看到）。
type GmBanParams struct {
	Until  int64  `json:"until"`
	Reason string `json:"reason"`
}

// 封禁、解封对一名玩家失败的原因：玩家不属于任何通行证（不是用通行证登录建的号）、他属于的通行证已经不存在、解封时没在封禁。
var (
	gmNoPassport       = &mgp.Error{Code: "PLAYER_NO_PASSPORT", Message: "the player does not belong to a passport"}
	gmPassportNotFound = &mgp.Error{Code: "PASSPORT_USER_NOT_FOUND", Message: "the passport of the player does not exist"}
	gmNotBanned        = &mgp.Error{Code: "PASSPORT_NOT_BANNED", Message: "the passport is not banned on this server"}
)

// passportCall 封禁、解封对一名玩家的调用：向游戏查他属于的通行证，再封禁或解封这个通行证在这台服务器上的使用权限。
func (uc *GmUsecase) passportCall(s *gen.GameServer, g mgp.Game, c *mgp.Client, command string, params json.RawMessage) (mgp.OperationCall, error) {
	var until *time.Time
	reason := ""
	if command == GmOpBan {
		p, err := mgp.Params[GmBanParams](params)
		if err != nil {
			return nil, err
		}
		if p.Until > 0 {
			t := time.UnixMilli(p.Until)
			until = &t
		}
		reason = strings.TrimSpace(p.Reason)
		if p.Until < 0 || !passportBanValid(until, reason, time.Now()) {
			return nil, mgp.ErrInvalidParams
		}
	}
	return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
		uid, err := g.PassportOf(ctx, c, pid)
		if err != nil {
			return nil, err
		}
		if uid == "" {
			return nil, gmNoPassport
		}
		u, err := uc.passports.GetUser(ctx, uid)
		if gen.IsNotFound(err) {
			return nil, gmPassportNotFound
		}
		if err != nil {
			return nil, ErrSystem(err)
		}
		out := &v1.GmPassportBanResult{PassportUserId: uid, Username: u.Username}
		now := time.Now()
		if command == GmOpUnban {
			p, err := playOf(ctx, uc.passports, uid, s.ID)
			if err != nil {
				return nil, err
			}
			if !passportBanned(p, now) {
				return nil, gmNotBanned
			}
			if opt.DryRun {
				return out, nil
			}
			if _, err := uc.passports.UnbanPlay(ctx, uid, s.ID); err != nil {
				return nil, ErrSystem(err)
			}
			return out, nil
		}
		if !passportBanValid(until, reason, now) {
			return nil, ErrGmParams
		}
		out.Until, out.Reason = tsOrNil(until), reason
		if opt.DryRun {
			return out, nil
		}
		return out, passportBan(ctx, uc.servers, uc.passports, uc.log, s, uid, until, reason, opt.Operator, now)
	}, nil
}

// MissingPassportPIDs 用户名或昵称匹配 q 的通行证在这台服务器上的 pid 里，不在 have 中的那些（玩家列表第一页的关键字搜索补上）。
func (uc *GmUsecase) MissingPassportPIDs(ctx context.Context, serverID, q string, have []string) ([]string, error) {
	found, err := uc.FindPassportPIDs(ctx, serverID, q, 10)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(have))
	for _, pid := range have {
		seen[pid] = true
	}
	var out []string
	for _, pid := range found {
		if !seen[pid] {
			out = append(out, pid)
		}
	}
	return out, nil
}

// FindPassportPIDs 按通行证用户名或昵称查找这台服务器上的玩家（游玩记录里缓存的 pid）。
func (uc *GmUsecase) FindPassportPIDs(ctx context.Context, serverID, q string, limit int) ([]string, error) {
	pids, err := uc.repo.FindPassportPIDs(ctx, serverID, q, limit)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return pids, nil
}

// CountExecutions 涉及某玩家的 GM 记录数。
func (uc *GmUsecase) CountExecutions(ctx context.Context, serverID, pid string) (int32, error) {
	n, err := uc.repo.CountByTarget(ctx, serverID, pid)
	if err != nil {
		return 0, ErrSystem(err)
	}
	return int32(n), nil
}

// GmMaxTargets 一次操作最多的玩家数。
const GmMaxTargets = 200

// GmExecutionInput 一次操作的输入。Params 为操作参数（记入 GM 记录，审批时重放）。
type GmExecutionInput struct {
	Targets []string
	Params  json.RawMessage
	DryRun  bool
	Summary map[string]string
	Reason  string
	Source  string
}

// GmTargetOutcome 操作对一个目标的结果：记录格式见 entschema.GmOutcome；Result 为调用返回的内容（失败时为空）。
type GmTargetOutcome struct {
	entschema.GmOutcome
	Result proto.Message `json:"-"`
}

// targetsValid 按操作的目标类型校验目标数量。
func targetsValid(op mgp.Operation, targets []string) bool {
	switch op.Target {
	case mgp.TargetServer:
		return len(targets) == 0
	case mgp.TargetPlayer:
		return len(targets) == 1 && targets[0] != ""
	default:
		if len(targets) == 0 || len(targets) > GmMaxTargets {
			return false
		}
		seen := map[string]bool{}
		for _, t := range targets {
			if t == "" || seen[t] {
				return false
			}
			seen[t] = true
		}
		return true
	}
}

func (uc *GmUsecase) newExecution(s *gen.GameServer, op mgp.Operation, actor GmActor, in GmExecutionInput) *gen.GmExecution {
	params := in.Params
	if len(params) == 0 {
		params = json.RawMessage("{}")
	}
	targets := make([]entschema.GmTarget, 0, len(in.Targets))
	for _, pid := range in.Targets {
		targets = append(targets, entschema.GmTarget{PID: pid})
	}
	return &gen.GmExecution{
		ID:           uuid.NewString(),
		ServerID:     s.ID,
		Command:      op.ID,
		CommandTitle: op.Title,
		CommandGroup: op.Group,
		Risk:         op.Risk,
		TargetKind:   op.Target,
		ActorID:      actor.UserID,
		ActorName:    actor.Name,
		ActorKind:    gmActorKind(actor.Kind),
		Channel:      gmChannel(actor.Channel),
		ClientIP:     actor.IP,
		Platform:     actor.Platform,
		Targets:      targets,
		TargetPids:   in.Targets,
		Params:       string(params),
		Summary:      in.Summary,
		Reason:       strings.TrimSpace(in.Reason),
		DryRun:       in.DryRun,
		RequestID:    "momoko-" + uuid.NewString(),
		Source:       in.Source,
	}
}

// gameOf 服务器所属游戏的 GM 适配与 MGP 客户端；Momoko 不认识这款游戏时为 ErrGmGameUnsupported。
func (uc *GmUsecase) gameOf(s *gen.GameServer) (mgp.Game, *mgp.Client, error) {
	g, ok := games.Of(s.Game)
	if !ok {
		return nil, nil, ErrGmGameUnsupported
	}
	c, err := uc.servers.Client(s)
	if err != nil {
		return nil, nil, err
	}
	return g, c, nil
}

// ServerClient 一台服务器的 MGP 客户端（各游戏自己的接口读数据用）：服务器必须运行 game 这款游戏。
func (uc *GmUsecase) ServerClient(ctx context.Context, serverID, game string) (*gen.GameServer, *mgp.Client, error) {
	s, c, err := uc.servers.ClientOf(ctx, serverID)
	if err != nil {
		return nil, nil, err
	}
	if s.Game != game {
		return nil, nil, ErrGmGameUnsupported
	}
	return s, c, nil
}

// gmPrepared 准备好的一次操作：操作、按参数选好的调用与目标当前的昵称。
type gmPrepared struct {
	game  mgp.Game
	op    mgp.Operation
	call  mgp.OperationCall
	names map[string]string
}

// prepare 准备服务器所属游戏的一次操作。
func (uc *GmUsecase) prepare(ctx context.Context, s *gen.GameServer, command string, params json.RawMessage, pids []string) (*gmPrepared, error) {
	g, c, err := uc.gameOf(s)
	if err != nil {
		return nil, err
	}
	op, ok := mgp.FindOperation(gmOperations(g), command)
	if !ok {
		return nil, ErrGmCommandNotFound
	}
	var call mgp.OperationCall
	switch command {
	case GmOpBan, GmOpUnban:
		call, err = uc.passportCall(s, g, c, command, params)
	default:
		call, err = g.Prepare(c, command, params)
	}
	if errors.Is(err, mgp.ErrUnknownOperation) {
		return nil, ErrGmCommandNotFound
	}
	if err != nil {
		return nil, ErrGmParams
	}
	names, err := g.Names(ctx, c, pids)
	if err != nil {
		return nil, GameMGPError(err)
	}
	return &gmPrepared{game: g, op: op, call: call, names: names}, nil
}

// Run 执行一个 GM 操作（GM 页面）：校验目标，写一条 GM 记录，再对每个目标调用游戏服务端（单个目标失败不影响其他目标）。
func (uc *GmUsecase) Run(ctx context.Context, actor GmActor, serverID, command string, in GmExecutionInput) (*gen.GmExecution, []GmTargetOutcome, error) {
	s, err := uc.servers.Get(ctx, serverID)
	if err != nil {
		return nil, nil, err
	}
	p, err := uc.prepare(ctx, s, command, in.Params, in.Targets)
	if err != nil {
		return nil, nil, err
	}
	if !targetsValid(p.op, in.Targets) {
		return nil, nil, ErrGmTargets
	}
	e := uc.newExecution(s, p.op, actor, in)
	e.Status = "running"
	if e, err = uc.repo.CreateExecution(ctx, e); err != nil {
		return nil, nil, ErrSystem(err)
	}
	e, outcomes := uc.run(ctx, p.op, e, p.names, p.call)
	return e, outcomes, nil
}

// run 逐个目标调用并把结果写回记录。幂等键为记录的 requestId（玩家操作再加上 pid），
// 审批后重放与网络重试都不会让游戏服务端重复执行。
func (uc *GmUsecase) run(ctx context.Context, op mgp.Operation, e *gen.GmExecution, names map[string]string, call mgp.OperationCall) (*gen.GmExecution, []GmTargetOutcome) {
	opt := mgp.OperationOptions{
		Operator: e.ActorName,
		DryRun:   e.DryRun,
	}
	start := time.Now()
	targets := e.TargetPids
	if op.Target == mgp.TargetServer {
		targets = []string{""}
	}
	outcomes := make([]GmTargetOutcome, 0, len(targets))
	for _, pid := range targets {
		opt.IdempotencyKey = e.RequestID
		if pid != "" {
			opt.IdempotencyKey += ":" + pid
		}
		o := GmTargetOutcome{
			GmOutcome: entschema.GmOutcome{
				PID:    pid,
				Name:   names[pid],
				Status: "success",
			},
		}
		result, err := call(ctx, pid, opt)
		if err == nil {
			o.Result = result
			o.Data, err = protojson.Marshal(result)
		}
		if err != nil {
			o.Status, o.Result, o.Data = "failed", nil, nil
			var me *mgp.Error
			if errors.As(err, &me) {
				o.Code, o.Message = me.Code, me.Message
			} else {
				o.Code, o.Message = "INTERNAL", err.Error()
			}
		}
		outcomes = append(outcomes, o)
	}
	now := time.Now()
	e.DurationMs, e.FinishedAt = int(now.Sub(start).Milliseconds()), &now
	e.SuccessCount, e.FailedCount = 0, 0
	for _, o := range outcomes {
		if o.Status == "success" {
			e.SuccessCount++
			continue
		}
		e.FailedCount++
		if e.ErrorCode == "" {
			e.ErrorCode, e.ErrorMessage = o.Code, o.Message
		}
	}
	for i, t := range e.Targets {
		if name := names[t.PID]; name != "" {
			e.Targets[i].Name = name
		}
	}
	switch {
	case e.FailedCount == 0:
		e.Status = "success"
	case e.SuccessCount == 0:
		e.Status = "failed"
	default:
		e.Status = "partial"
	}
	raw, _ := json.Marshal(outcomes)
	e.Result = string(raw)
	saved, err := uc.repo.SaveExecution(context.WithoutCancel(ctx), e)
	if err != nil {
		uc.log.Errorf("save gm execution %s: %v", e.ID, err)
		saved = e
	}
	return saved, outcomes
}

// ListExecutions GM 记录列表、时间范围内的计数与全部待审批。
func (uc *GmUsecase) ListExecutions(ctx context.Context, req *v1.ListGmExecutionsRequest) (*v1.ListGmExecutionsResponse, error) {
	if _, err := uc.servers.Get(ctx, req.ServerId); err != nil {
		return nil, err
	}
	f := GmExecutionFilter{
		ServerID:      req.ServerId,
		ActorKind:     req.ActorKind,
		ActorID:       req.ActorId,
		Risk:          req.Risk,
		Command:       req.Command,
		PID:           req.Pid,
		Q:             strings.TrimSpace(req.Q),
		IncludeDryRun: req.IncludeDryRun,
		Page:          int(req.Page),
		Size:          int(req.PageSize),
	}
	switch req.Status {
	case "pending":
		f.Statuses = []string{"pending"}
	case "failed":
		f.Statuses = []string{"failed", "partial", "rejected"}
	case "success":
		f.Statuses = []string{"success"}
	case "":
	default:
		f.Statuses = []string{req.Status}
	}
	if req.Since != nil {
		t := req.Since.AsTime()
		f.Since = &t
	}
	if req.Until != nil {
		t := req.Until.AsTime()
		f.Until = &t
	}
	items, total, err := uc.repo.ListExecutions(ctx, f)
	if err != nil {
		return nil, ErrSystem(err)
	}
	counts, err := uc.repo.CountExecutions(ctx, req.ServerId, f.Since, f.Until)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListGmExecutionsResponse{Total: int32(total), Counts: counts}
	for _, e := range items {
		out.Items = append(out.Items, GmExecutionProto(e, false))
	}
	if req.ActorId == "" {
		pending, err := uc.repo.ListPending(ctx, req.ServerId, 20)
		if err == nil {
			for _, e := range pending {
				p := GmExecutionProto(e, false)
				if len(e.TargetPids) == 1 {
					if n, err := uc.repo.PriorUses(ctx, e.ServerID, e.Command, e.TargetPids[0]); err == nil {
						p.PriorUses = int32(n)
					}
				}
				out.Pending = append(out.Pending, p)
			}
		}
	}
	return out, nil
}

// GmExecutionProto 转为接口结构（从不包含请求参数）；withResult 时带上逐个对象的结果。
func GmExecutionProto(e *gen.GmExecution, withResult bool) *v1.GmExecution {
	out := &v1.GmExecution{
		Id:           e.ID,
		ServerId:     e.ServerID,
		Command:      e.Command,
		CommandTitle: e.CommandTitle,
		CommandGroup: e.CommandGroup,
		Risk:         e.Risk,
		TargetKind:   e.TargetKind,
		ActorId:      e.ActorID,
		ActorName:    e.ActorName,
		ActorKind:    string(e.ActorKind),
		Channel:      string(e.Channel),
		ClientIp:     e.ClientIP,
		Platform:     e.Platform,
		Summary:      e.Summary,
		Reason:       e.Reason,
		DryRun:       e.DryRun,
		Status:       string(e.Status),
		SuccessCount: int32(e.SuccessCount),
		FailedCount:  int32(e.FailedCount),
		ErrorCode:    e.ErrorCode,
		ErrorMessage: e.ErrorMessage,
		RequestId:    e.RequestID,
		Source:       e.Source,
		ReviewedBy:   e.ReviewedBy,
		ReviewerName: e.ReviewerName,
		ReviewNote:   e.ReviewNote,
		CreateTime:   timestamppb.New(e.CreateTime),
		DurationMs:   int32(e.DurationMs),
	}
	if out.Summary == nil {
		out.Summary = map[string]string{}
	}
	for _, t := range e.Targets {
		out.Targets = append(out.Targets, &v1.GameTarget{Pid: t.PID, Name: t.Name, DisplayId: t.DisplayID})
	}
	if e.ReviewedAt != nil {
		out.ReviewedAt = timestamppb.New(*e.ReviewedAt)
	}
	if e.FinishedAt != nil {
		out.FinishedAt = timestamppb.New(*e.FinishedAt)
	}
	if withResult {
		for _, o := range entschema.ParseGmOutcomes(e.Result) {
			out.Results = append(out.Results, &v1.GmExecutionResult{
				Pid:     o.PID,
				Name:    o.Name,
				Status:  o.Status,
				Code:    o.Code,
				Message: o.Message,
				Data:    string(o.Data),
			})
		}
	}
	return out
}

// GetExecution GM 记录详情（不含请求参数）。
func (uc *GmUsecase) GetExecution(ctx context.Context, serverID, id string) (*v1.GmExecution, error) {
	e, err := uc.repo.GetExecution(ctx, id)
	if gen.IsNotFound(err) || (err == nil && e.ServerID != serverID) {
		return nil, ErrGmExecutionNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := GmExecutionProto(e, true)
	if e.Status == "pending" && len(e.TargetPids) == 1 {
		if n, err := uc.repo.PriorUses(ctx, e.ServerID, e.Command, e.TargetPids[0]); err == nil {
			out.PriorUses = int32(n)
		}
	}
	return out, nil
}

func (uc *GmUsecase) pendingOf(ctx context.Context, serverID, id string) (*gen.GmExecution, error) {
	e, err := uc.repo.GetExecution(ctx, id)
	if gen.IsNotFound(err) || (err == nil && e.ServerID != serverID) {
		return nil, ErrGmExecutionNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	if e.Status != "pending" {
		return nil, ErrGmNotPending
	}
	return e, nil
}

// Approve 批准玩家的申请并按记录里保存的参数执行。
func (uc *GmUsecase) Approve(ctx context.Context, reviewer GmActor, serverID, id, note string) (*v1.GmExecution, error) {
	e, err := uc.pendingOf(ctx, serverID, id)
	if err != nil {
		return nil, err
	}
	s, err := uc.servers.Get(ctx, serverID)
	if err != nil {
		return nil, err
	}
	p, err := uc.prepare(ctx, s, e.Command, json.RawMessage(e.Params), e.TargetPids)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	e.ReviewedBy, e.ReviewerName, e.ReviewedAt, e.ReviewNote = reviewer.UserID, reviewer.Name, &now, strings.TrimSpace(note)
	e.Status = "running"
	if e, err = uc.repo.SaveExecution(ctx, e); err != nil {
		return nil, ErrSystem(err)
	}
	e, _ = uc.run(ctx, p.op, e, p.names, p.call)
	return GmExecutionProto(e, true), nil
}

// Reject 驳回玩家的申请。
func (uc *GmUsecase) Reject(ctx context.Context, reviewer GmActor, serverID, id, note string) (*v1.GmExecution, error) {
	e, err := uc.pendingOf(ctx, serverID, id)
	if err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, response.BadRequest("请填写驳回原因")
	}
	now := time.Now()
	e.ReviewedBy, e.ReviewerName, e.ReviewedAt, e.ReviewNote = reviewer.UserID, reviewer.Name, &now, note
	e.Status, e.FinishedAt = "rejected", &now
	if e, err = uc.repo.SaveExecution(ctx, e); err != nil {
		return nil, ErrSystem(err)
	}
	return GmExecutionProto(e, true), nil
}

// SelfServicePolicies 玩家自助设置：只列出服务器所属游戏允许开放给玩家自助的操作（没有设置的视为未开放）。
func (uc *GmUsecase) SelfServicePolicies(ctx context.Context, serverID string) ([]*v1.GmSelfServicePolicy, error) {
	s, err := uc.servers.Get(ctx, serverID)
	if err != nil {
		return nil, err
	}
	g, ok := games.Of(s.Game)
	if !ok {
		return nil, ErrGmGameUnsupported
	}
	rows, err := uc.repo.ListSelfService(ctx, serverID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	byCmd := map[string]*gen.GmSelfService{}
	for _, r := range rows {
		byCmd[r.Command] = r
	}
	var out []*v1.GmSelfServicePolicy
	for _, op := range g.Operations() {
		if !op.SelfService {
			continue
		}
		p := &v1.GmSelfServicePolicy{
			Command: op.ID,
			Title:   op.Title,
			Group:   op.Group,
			Risk:    op.Risk,
			Target:  op.Target,
		}
		p.PeriodDays = 1
		if r, ok := byCmd[op.ID]; ok {
			fillSelfServicePolicy(p, r)
		}
		out = append(out, p)
	}
	return out, nil
}

// UpdateSelfService 修改一个操作的玩家自助设置（立即生效）。
func (uc *GmUsecase) UpdateSelfService(ctx context.Context, actor GmActor, req *v1.UpdateGmSelfServiceRequest) (*v1.GmSelfServicePolicy, error) {
	policies, err := uc.SelfServicePolicies(ctx, req.ServerId)
	if err != nil {
		return nil, err
	}
	var target *v1.GmSelfServicePolicy
	for _, p := range policies {
		if p.Command == req.Command {
			target = p
			break
		}
	}
	if target == nil {
		return nil, response.BadRequest("这个操作不允许开放给玩家")
	}
	if req.Limit < 0 || req.Limit > 1000 || req.PeriodDays < 0 || req.PeriodDays > 365 {
		return nil, response.BadRequest("次数或刷新天数超出范围")
	}
	note := strings.TrimSpace(req.PlayerNote)
	if len([]rune(note)) > 200 {
		return nil, response.BadRequest("说明最多 200 字")
	}
	row := &gen.GmSelfService{
		ServerID:      req.ServerId,
		Command:       req.Command,
		Enabled:       req.Enabled,
		UseLimit:      int(req.Limit),
		PeriodDays:    int(req.PeriodDays),
		NeedApproval:  req.NeedApproval,
		PlayerNote:    note,
		UpdatedBy:     actor.UserID,
		UpdatedByName: actor.Name,
	}
	saved, err := uc.repo.SaveSelfService(ctx, row)
	if err != nil {
		return nil, ErrSystem(err)
	}
	fillSelfServicePolicy(target, saved)
	return target, nil
}

func fillSelfServicePolicy(p *v1.GmSelfServicePolicy, r *gen.GmSelfService) {
	p.Enabled, p.Limit, p.PeriodDays = r.Enabled, int32(r.UseLimit), int32(r.PeriodDays)
	p.NeedApproval, p.PlayerNote, p.UpdatedByName = r.NeedApproval, r.PlayerNote, r.UpdatedByName
	p.UpdateTime = timestamppb.New(r.UpdateTime)
}

func configDraftProto(d *gen.GameConfigRevision) *v1.GmConfigDraft {
	if d == nil {
		return nil
	}
	return &v1.GmConfigDraft{
		Id:           d.ID,
		Content:      d.Content,
		BaseRevision: d.BaseRevision,
		AuthorName:   d.AuthorName,
		Comment:      d.Comment,
		UpdateTime:   timestamppb.New(d.UpdateTime),
	}
}

func validJSON(content string) bool {
	return content != "" && json.Valid([]byte(content))
}

// ConfigRevisionProto 转为接口结构。
func ConfigRevisionProto(r *gen.GameConfigRevision, withContent bool) *v1.GmConfigRevision {
	out := &v1.GmConfigRevision{
		Id:           r.ID,
		Domain:       r.Domain,
		Seq:          int32(r.Seq),
		Revision:     r.Revision,
		BaseRevision: r.BaseRevision,
		AuthorName:   r.AuthorName,
		Comment:      r.Comment,
		State:        string(r.State),
		CreateTime:   timestamppb.New(r.CreateTime),
		ExecutionId:  r.ExecutionID,
	}
	if r.PublishedAt != nil {
		out.PublishedAt = timestamppb.New(*r.PublishedAt)
	}
	if withContent {
		out.Content = r.Content
	}
	return out
}

// 客户端日志（管理端）：「客户端日志」页查看全部日志（筛选、查看全文、下载与删除），GM 玩家详情按玩家的通行证列出同一个列表。

var ErrGmClientLogNotFound = response.BadRequest("客户端日志不存在")

// GmClientLogFilter 客户端日志列表的筛选（空值表示不限）。
type GmClientLogFilter struct {
	UserID   string
	Game     string
	ServerID string
	Reason   string
	// Q 关键字：摘要、说明、设备（不区分大小写）
	Q            string
	Since, Until *time.Time
	Offset       int
	Limit        int
}

// GmClientLogRepo 管理端读取与删除客户端日志。
type GmClientLogRepo interface {
	// List 按筛选分页列出日志（不读日志原文），从新到旧；同时返回总数。
	List(ctx context.Context, f GmClientLogFilter) ([]*gen.ClientLog, int, error)
	Get(ctx context.Context, id string) (*gen.ClientLog, error)
	Delete(ctx context.Context, id string) error
}

// clientLogUsers 上传日志的通行证用户（用户名与昵称），键为用户 id；已注销的用户只有 id。
func (uc *GmUsecase) clientLogUsers(ctx context.Context, logs []*gen.ClientLog) map[string]*v1.GmClientLogUser {
	ids := make([]string, 0, len(logs))
	seen := map[string]bool{}
	for _, l := range logs {
		if !seen[l.UserID] {
			seen[l.UserID] = true
			ids = append(ids, l.UserID)
		}
	}
	users, err := uc.repo.PassportUsers(ctx, ids)
	if err != nil {
		uc.log.Warnf("client log users: %v", err)
	}
	out := make(map[string]*v1.GmClientLogUser, len(ids))
	for _, id := range ids {
		user := &v1.GmClientLogUser{Id: id}
		if u, ok := users[id]; ok {
			user.Username, user.Name = u.Username, u.Name
		}
		out[id] = user
	}
	return out
}

func (uc *GmUsecase) clientLogProto(ctx context.Context, l *gen.ClientLog, servers map[string]*gen.GameServer, users map[string]*v1.GmClientLogUser) *v1.GmClientLog {
	out := &v1.GmClientLog{
		Id:            l.ID,
		Game:          l.Game,
		User:          users[l.UserID],
		Reason:        l.Reason,
		Summary:       l.Summary,
		Note:          l.Note,
		Device:        l.Device,
		ClientVersion: l.ClientVersion,
		Size:          int32(l.Size),
		OccurredAt:    timestamppb.New(l.OccurredAt),
		CreatedAt:     timestamppb.New(l.CreatedAt),
	}
	if l.ServerID != "" {
		if s, ok := servers[l.ServerID]; ok {
			out.Server = uc.servers.Brief(ctx, s)
		} else {
			out.Server = &v1.GameServerBrief{Id: l.ServerID, Tags: []string{}, Online: -1, Registered: -1}
		}
	}
	return out
}

// ListClientLogs 客户端日志（从新到旧，分页，不含日志原文）。
func (uc *GmUsecase) ListClientLogs(ctx context.Context, req *v1.ListGmClientLogsRequest) (*v1.ListGmClientLogsResponse, error) {
	page, size := pageOf(req.Page, req.PageSize, 20)
	f := GmClientLogFilter{
		UserID:   strings.TrimSpace(req.UserId),
		Game:     strings.TrimSpace(req.Game),
		ServerID: strings.TrimSpace(req.ServerId),
		Reason:   strings.TrimSpace(req.Reason),
		Q:        strings.TrimSpace(req.Q),
		Offset:   (page - 1) * size,
		Limit:    size,
	}
	if req.Since != nil {
		t := req.Since.AsTime()
		f.Since = &t
	}
	if req.Until != nil {
		t := req.Until.AsTime()
		f.Until = &t
	}
	list, total, err := uc.clientLogs.List(ctx, f)
	if err != nil {
		return nil, ErrSystem(err)
	}
	servers := passportServerMap(ctx, uc.servers)
	users := uc.clientLogUsers(ctx, list)
	out := &v1.ListGmClientLogsResponse{Items: make([]*v1.GmClientLog, 0, len(list)), Total: int32(total)}
	for _, l := range list {
		out.Items = append(out.Items, uc.clientLogProto(ctx, l, servers, users))
	}
	return out, nil
}

// GetClientLog 一份客户端日志（含解压后的日志原文）。
func (uc *GmUsecase) GetClientLog(ctx context.Context, id string) (*v1.GmClientLog, error) {
	l, err := uc.clientLogs.Get(ctx, id)
	if gen.IsNotFound(err) {
		return nil, ErrGmClientLogNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(l.Content))
	if err != nil {
		return nil, ErrSystem(err)
	}
	defer zr.Close()
	content, err := io.ReadAll(zr)
	if err != nil {
		return nil, ErrSystem(err)
	}
	servers := map[string]*gen.GameServer{}
	if l.ServerID != "" {
		if s, err := uc.servers.Get(ctx, l.ServerID); err == nil {
			servers[s.ID] = s
		}
	}
	out := uc.clientLogProto(ctx, l, servers, uc.clientLogUsers(ctx, []*gen.ClientLog{l}))
	out.Content = string(content)
	return out, nil
}

// DeleteClientLog 删除一份客户端日志。
func (uc *GmUsecase) DeleteClientLog(ctx context.Context, id string) error {
	if err := uc.clientLogs.Delete(ctx, id); err != nil {
		if gen.IsNotFound(err) {
			return ErrGmClientLogNotFound
		}
		return ErrSystem(err)
	}
	return nil
}

// GM 配置文档：游戏服务端的数据文件（卡池、公告……），由实现了 mgp.ConfigEditor 的游戏提供。
// Momoko 保存草稿与已发布的版本；发布时写回游戏服务端（热重载），并记一条 config.publish GM 记录。

// configEditor 服务器所属游戏的配置编辑与它的 MGP 客户端；游戏没有可编辑的配置时为 ErrGmGameUnsupported。
func (uc *GmUsecase) configEditor(ctx context.Context, serverID string) (*gen.GameServer, mgp.ConfigEditor, *mgp.Client, error) {
	s, err := uc.servers.Get(ctx, serverID)
	if err != nil {
		return nil, nil, nil, err
	}
	g, c, err := uc.gameOf(s)
	if err != nil {
		return nil, nil, nil, err
	}
	ed, ok := g.(mgp.ConfigEditor)
	if !ok {
		return nil, nil, nil, ErrGmGameUnsupported
	}
	return s, ed, c, nil
}

// configDoc 一份配置文档的定义。
func configDoc(ed mgp.ConfigEditor, id string) (mgp.ConfigDoc, error) {
	for _, d := range ed.ConfigDocs() {
		if d.ID == id {
			return d, nil
		}
	}
	return mgp.ConfigDoc{}, ErrGmConfigUnknown
}

// configError 游戏服务端读写配置的错误。
func configError(err error) error {
	if errors.Is(err, mgp.ErrUnknownConfig) {
		return ErrGmConfigUnknown
	}
	return GameMGPError(err)
}

// Config 读一份配置文档：服务端内容与 revision、草稿与最近发布。
func (uc *GmUsecase) Config(ctx context.Context, serverID, id string) (*v1.GetGmConfigResponse, error) {
	_, ed, c, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	d, err := configDoc(ed, id)
	if err != nil {
		return nil, err
	}
	doc, err := ed.ReadConfig(ctx, c, id)
	if err != nil {
		return nil, configError(err)
	}
	out := &v1.GmConfigDomain{Id: id, Title: d.Title, File: doc.File, Revision: doc.Revision}
	if draft, err := uc.repo.GetConfigDraft(ctx, serverID, id); err == nil && draft != nil {
		out.Draft = configDraftProto(draft)
	}
	if last, err := uc.repo.LastPublished(ctx, serverID); err == nil {
		if r, ok := last[id]; ok {
			out.LastSeq, out.LastPublishedBy = int32(r.Seq), r.AuthorName
			if r.PublishedAt != nil {
				out.LastPublishedAt = timestamppb.New(*r.PublishedAt)
			}
		}
	}
	return &v1.GetGmConfigResponse{Domain: out, Content: string(doc.Content)}, nil
}

// SaveConfigDraft 保存草稿（每份配置文档一份）。
func (uc *GmUsecase) SaveConfigDraft(ctx context.Context, actor GmActor, serverID, id, content, baseRevision, comment string) (*v1.GmConfigDraft, error) {
	_, ed, _, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if _, err := configDoc(ed, id); err != nil {
		return nil, err
	}
	if !validJSON(content) {
		return nil, ErrGmConfigInvalidJSON
	}
	saved, err := uc.repo.SaveConfigDraft(ctx, &gen.GameConfigRevision{
		ServerID:     serverID,
		Domain:       id,
		BaseRevision: baseRevision,
		Content:      content,
		AuthorID:     actor.UserID,
		AuthorName:   actor.Name,
		Comment:      strings.TrimSpace(comment),
	})
	if err != nil {
		return nil, ErrSystem(err)
	}
	return configDraftProto(saved), nil
}

// DiscardConfigDraft 放弃草稿。
func (uc *GmUsecase) DiscardConfigDraft(ctx context.Context, serverID, id string) error {
	_, ed, _, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return err
	}
	if _, err := configDoc(ed, id); err != nil {
		return err
	}
	if err := uc.repo.DeleteConfigDraft(ctx, serverID, id); err != nil {
		return ErrSystem(err)
	}
	return nil
}

// ValidateConfig 用游戏服务端的加载逻辑校验内容（试运行发布，不改变服务端）。
func (uc *GmUsecase) ValidateConfig(ctx context.Context, serverID, id, content string) (*v1.ValidateGmConfigResponse, error) {
	_, ed, c, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if _, err := configDoc(ed, id); err != nil {
		return nil, err
	}
	if !validJSON(content) {
		return &v1.ValidateGmConfigResponse{Valid: false, Error: "invalid JSON"}, nil
	}
	r, err := ed.PublishConfig(ctx, c, id, json.RawMessage(content), "", "", mgp.OperationOptions{DryRun: true})
	if err != nil {
		return nil, configError(err)
	}
	return &v1.ValidateGmConfigResponse{Valid: r.Valid, Error: r.Error}, nil
}

// PublishConfig 发布配置：写回游戏服务端并热重载，记一个版本与一条 config.publish GM 记录。content 为空时发布草稿。
func (uc *GmUsecase) PublishConfig(ctx context.Context, actor GmActor, serverID, id, content, baseRevision, comment string) (*v1.PublishGmConfigResponse, error) {
	s, ed, c, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	d, err := configDoc(ed, id)
	if err != nil {
		return nil, err
	}
	base := baseRevision
	comment = strings.TrimSpace(comment)
	if content == "" {
		draft, _ := uc.repo.GetConfigDraft(ctx, serverID, id)
		if draft == nil {
			return nil, ErrGmConfigNoDraft
		}
		content = draft.Content
		if base == "" {
			base = draft.BaseRevision
		}
	}
	if !validJSON(content) {
		return nil, ErrGmConfigInvalidJSON
	}
	last, _ := uc.repo.LastPublished(ctx, serverID)
	fromSeq := 0
	if r, ok := last[id]; ok {
		fromSeq = r.Seq
	}
	e := &gen.GmExecution{
		ID:           uuid.NewString(),
		ServerID:     s.ID,
		Command:      "config.publish",
		CommandTitle: d.Title,
		Risk:         mgp.RiskHigh,
		TargetKind:   mgp.TargetServer,
		ActorID:      actor.UserID,
		ActorName:    actor.Name,
		ActorKind:    gmActorKind(actor.Kind),
		Channel:      gmChannel(actor.Channel),
		ClientIP:     actor.IP,
		Platform:     actor.Platform,
		Params:       "{}",
		Summary: map[string]string{
			"domain":  id,
			"title":   d.Title,
			"fromSeq": strconv.Itoa(fromSeq),
			"toSeq":   strconv.Itoa(fromSeq + 1),
			"comment": comment,
		},
		Status:    "running",
		RequestID: "momoko-" + uuid.NewString(),
		Source:    "config:" + id,
	}
	if e, err = uc.repo.CreateExecution(ctx, e); err != nil {
		return nil, ErrSystem(err)
	}
	start := time.Now()
	r, err := ed.PublishConfig(ctx, c, id, json.RawMessage(content), base, comment, mgp.OperationOptions{
		IdempotencyKey: e.RequestID,
		Operator:       actor.Name,
	})
	now := time.Now()
	e.DurationMs, e.FinishedAt = int(now.Sub(start).Milliseconds()), &now
	if err != nil {
		e.Status, e.FailedCount, e.ErrorCode, e.ErrorMessage = "failed", 1, mgp.CodeOf(err), err.Error()
		_, _ = uc.repo.SaveExecution(context.WithoutCancel(ctx), e)
		if mgp.CodeOf(err) == "REVISION_MISMATCH" {
			return nil, ErrGmConfigConflict
		}
		return nil, configError(err)
	}
	e.Status, e.SuccessCount = "success", 1
	e.Summary["revision"] = r.Revision
	rev, err := uc.repo.PublishConfig(ctx, &gen.GameConfigRevision{
		ServerID:     s.ID,
		Domain:       id,
		Revision:     r.Revision,
		BaseRevision: base,
		Content:      content,
		AuthorID:     actor.UserID,
		AuthorName:   actor.Name,
		Comment:      comment,
		PublishedAt:  &now,
		ExecutionID:  e.ID,
	})
	if err != nil {
		uc.log.Errorf("record config revision: %v", err)
	}
	seq := fromSeq + 1
	if rev != nil {
		seq = rev.Seq
		e.Summary["toSeq"] = strconv.Itoa(seq)
	}
	_, _ = uc.repo.SaveExecution(context.WithoutCancel(ctx), e)
	return &v1.PublishGmConfigResponse{Revision: r.Revision, Seq: int32(seq), ExecutionId: e.ID}, nil
}

// ConfigDrafts 未发布的草稿（只读数据库，不读游戏服务端；草稿不含内容）。
func (uc *GmUsecase) ConfigDrafts(ctx context.Context, serverID string) ([]*v1.GmConfigDomain, error) {
	_, ed, _, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	items, err := uc.repo.ListConfigDrafts(ctx, serverID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := []*v1.GmConfigDomain{}
	for _, draft := range items {
		d, err := configDoc(ed, draft.Domain)
		if err != nil {
			continue
		}
		out = append(out, &v1.GmConfigDomain{Id: d.ID, Title: d.Title, Draft: configDraftProto(draft)})
	}
	return out, nil
}

// ConfigRevisions 一份配置文档的版本记录。
func (uc *GmUsecase) ConfigRevisions(ctx context.Context, serverID, id string, page, size int32) (*v1.ListGmConfigRevisionsResponse, error) {
	_, ed, _, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if _, err := configDoc(ed, id); err != nil {
		return nil, err
	}
	items, total, err := uc.repo.ListConfigRevisions(ctx, serverID, id, int(page), int(size))
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListGmConfigRevisionsResponse{Total: int32(total)}
	for _, r := range items {
		out.Items = append(out.Items, ConfigRevisionProto(r, false))
	}
	return out, nil
}

// ConfigRevision 某个版本的内容。
func (uc *GmUsecase) ConfigRevision(ctx context.Context, serverID, domain, id string) (*v1.GmConfigRevision, error) {
	_, ed, _, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if _, err := configDoc(ed, domain); err != nil {
		return nil, err
	}
	r, err := uc.repo.GetConfigRevision(ctx, id)
	if gen.IsNotFound(err) || (err == nil && (r.ServerID != serverID || r.Domain != domain)) {
		return nil, ErrGmConfigRevisionNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return ConfigRevisionProto(r, true), nil
}
