package data

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/agent"
	"momoko/internal/data/ent/gen/agentaccount"
	"momoko/internal/data/ent/gen/agenthook"
	"momoko/internal/data/ent/gen/agentproject"
	"momoko/internal/data/ent/gen/agentserver"
	"momoko/internal/data/ent/gen/agentskillpack"
	"momoko/internal/data/ent/gen/agentthread"
	"momoko/internal/data/ent/schema"
	authpkg "momoko/pkg/auth"
	"momoko/pkg/secretbox"
)

type agentRepo struct {
	data *Data
}

func NewAgentRepo(data *Data) biz.AgentRepo {
	return &agentRepo{data: data}
}

func threadRecord(row *gen.AgentThread) *biz.AgentThreadRecord {
	options := optionsPB(row.Model, row.Effort, row.PermissionMode, row.Sandbox, row.Approval, row.AcpMode, row.OutputStyle, row.ServiceTier,
		row.ApprovalsReviewer)
	options.Ultracode = row.Ultracode
	return &biz.AgentThreadRecord{
		Thread: &v1.AgentThread{
			Id: row.ID, Title: row.Title, AgentId: row.AgentID, ProjectId: row.ProjectID,
			Cwd: row.Cwd, Account: &v1.AgentAccountRef{AccountId: row.AccountID}, Options: options,
			Servers: row.Servers, BudgetUsd: row.BudgetUsd, Pinned: row.Pinned, Archived: row.Archived,
			ForkedFrom: row.ForkedFrom, CreateTime: timestamppb.New(row.CreateTime), UpdateTime: timestamppb.New(row.UpdateTime),
		},
		RemoteID: row.RemoteID, ForkFrom: row.ForkFrom, CutAt: row.CutAt, ResumeAt: row.ResumeAt,
	}
}

func (r *agentRepo) ListThreads(ctx context.Context, archived bool) ([]*biz.AgentThreadRecord, error) {
	rows, err := r.data.db.AgentThread.Query().Where(agentthread.Archived(archived)).
		Order(gen.Desc(agentthread.FieldPinned), gen.Desc(agentthread.FieldUpdateTime)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*biz.AgentThreadRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, threadRecord(row))
	}
	return out, nil
}

func (r *agentRepo) GetThread(ctx context.Context, id string) (*biz.AgentThreadRecord, error) {
	row, err := r.data.db.AgentThread.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return threadRecord(row), nil
}

// CreateThread 记下一个会话；同步来的带着 Agent 那边的创建和更新时间。
func (r *agentRepo) CreateThread(ctx context.Context, rec *biz.AgentThreadRecord) error {
	t, o := rec.Thread, rec.Thread.GetOptions()
	c := r.data.db.AgentThread.Create().SetID(t.Id).SetTitle(t.Title).SetAgentID(t.AgentId).SetRemoteID(rec.RemoteID).
		SetProjectID(t.ProjectId).SetCwd(t.Cwd).
		SetAccountID(t.GetAccount().GetAccountId()).SetServers(t.Servers).SetBudgetUsd(t.BudgetUsd).SetUltracode(o.GetUltracode()).
		SetForkFrom(rec.ForkFrom).SetCutAt(rec.CutAt).SetResumeAt(rec.ResumeAt).SetForkedFrom(t.ForkedFrom)
	setOptions(c.Mutation(), o)
	if t.CreateTime != nil {
		c.SetCreateTime(t.CreateTime.AsTime())
	}
	if t.UpdateTime != nil {
		c.SetUpdateTime(t.UpdateTime.AsTime())
	}
	return c.Exec(ctx)
}

func (r *agentRepo) SaveThreadOptions(ctx context.Context, id, accountID string, o *v1.AgentOptions) error {
	u := r.data.db.AgentThread.UpdateOneID(id).SetAccountID(accountID).SetUltracode(o.GetUltracode())
	setOptions(u.Mutation(), o)
	return u.Exec(ctx)
}

func (r *agentRepo) RenameThread(ctx context.Context, id, title string) error {
	return r.data.db.AgentThread.UpdateOneID(id).SetTitle(title).Exec(ctx)
}

func (r *agentRepo) PinThread(ctx context.Context, id string, pinned bool) error {
	return r.data.db.AgentThread.UpdateOneID(id).SetPinned(pinned).Exec(ctx)
}

func (r *agentRepo) ArchiveThreads(ctx context.Context, ids []string, archived bool) error {
	return r.data.db.AgentThread.Update().Where(agentthread.IDIn(ids...)).SetArchived(archived).Exec(ctx)
}

func (r *agentRepo) DeleteThreads(ctx context.Context, ids []string) error {
	_, err := r.data.db.AgentThread.Delete().Where(agentthread.IDIn(ids...)).Exec(ctx)
	return err
}

func (r *agentRepo) TouchThread(ctx context.Context, id string) error {
	return r.data.db.AgentThread.UpdateOneID(id).SetUpdateTime(time.Now()).Exec(ctx)
}

// SetRemote Agent 定下了自己的会话 id：还没开始的复刻已经生效。
func (r *agentRepo) SetRemote(ctx context.Context, id, remote string) error {
	return r.data.db.AgentThread.UpdateOneID(id).SetRemoteID(remote).SetForkFrom("").Exec(ctx)
}

// SetCut 退回：下次启动时接着 remote 到 resumeAt 为止，记录在 cutAt 之前截断（remote 为空为重新开始）。
func (r *agentRepo) SetCut(ctx context.Context, id, remote, cutAt, resumeAt string) error {
	return r.data.db.AgentThread.UpdateOneID(id).SetRemoteID(remote).SetForkFrom("").SetCutAt(cutAt).SetResumeAt(resumeAt).Exec(ctx)
}

// ClearCut Agent 写完了退回、复刻之后的一轮。
func (r *agentRepo) ClearCut(ctx context.Context, id string) error {
	return r.data.db.AgentThread.UpdateOneID(id).SetCutAt("").SetResumeAt("").Exec(ctx)
}

// CountThreads 没归档的会话里，每个 Agent、第三方接口、工作区各有几个。
func (r *agentRepo) CountThreads(ctx context.Context) (*biz.AgentSessionCounts, error) {
	var rows []struct {
		AgentID   string `json:"agent_id"`
		AccountID string `json:"account_id"`
		ProjectID string `json:"project_id"`
		Count     int32  `json:"count"`
	}
	err := r.data.db.AgentThread.Query().Where(agentthread.Archived(false)).
		GroupBy(agentthread.FieldAgentID, agentthread.FieldAccountID, agentthread.FieldProjectID).
		Aggregate(gen.Count()).Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	out := &biz.AgentSessionCounts{Agents: map[string]int32{}, Accounts: map[string]int32{}, Projects: map[string]int32{}}
	add := func(to map[string]int32, key string, n int32) {
		if key != "" {
			to[key] += n
		}
	}
	for _, row := range rows {
		add(out.Agents, row.AgentID, row.Count)
		add(out.Accounts, row.AccountID, row.Count)
		add(out.Projects, row.ProjectID, row.Count)
	}
	return out, nil
}

// RemoteThreads 一个 Agent 已经有快照的会话，按 Agent 自己的会话 id。
func (r *agentRepo) RemoteThreads(ctx context.Context, agentID string) (map[string]*biz.AgentThreadRecord, error) {
	rows, err := r.data.db.AgentThread.Query().Where(agentthread.AgentID(agentID), agentthread.RemoteIDNEQ("")).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*biz.AgentThreadRecord, len(rows))
	for _, row := range rows {
		out[row.RemoteID] = threadRecord(row)
	}
	return out, nil
}

// SyncThread 在别处聊过：标题和时间换成 Agent 那边的。
func (r *agentRepo) SyncThread(ctx context.Context, id, title string, updated time.Time) error {
	return r.data.db.AgentThread.UpdateOneID(id).SetTitle(title).SetUpdateTime(updated).Exec(ctx)
}

type agentSettingRepo struct {
	data *Data
}

func NewAgentSettingRepo(data *Data) biz.AgentSettingRepo {
	return &agentSettingRepo{data: data}
}

// box 每次按当前 auth.AuthSecretKey 现建（wire 构造时密钥可能还没从配置写入）。
func (r *agentSettingRepo) box() *secretbox.Box { return secretbox.New(authpkg.AuthSecretKey) }

func (r *agentSettingRepo) seal(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	return r.box().Encrypt(plain)
}

func (r *agentSettingRepo) open(sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	return r.box().Decrypt(sealed)
}

func (r *agentSettingRepo) sealMessage(m proto.Message) (string, error) {
	raw, err := proto.Marshal(m)
	if err != nil {
		return "", err
	}
	return r.seal(string(raw))
}

func (r *agentSettingRepo) openMessage(sealed string, m proto.Message) error {
	plain, err := r.open(sealed)
	if err != nil {
		return err
	}
	return proto.Unmarshal([]byte(plain), m)
}

// optionsPB 选项列（agentOptionsMixin）读成 v1.AgentOptions。
func optionsPB(model, effort string, mode, sandbox, approval int32, acpMode, style, tier string, reviewer int32) *v1.AgentOptions {
	return &v1.AgentOptions{
		Model: model, Effort: effort, PermissionMode: v1.AgentPermissionMode(mode), Sandbox: v1.AgentSandboxMode(sandbox),
		Approval: v1.AgentApprovalPolicy(approval), AcpMode: acpMode, OutputStyle: style, ServiceTier: tier,
		ApprovalsReviewer: v1.AgentApprovalsReviewer(reviewer),
	}
}

// optionsMutation 会话、工作区和 Agent 上次的选择共用的选项列在 ent 里的写法。
type optionsMutation interface {
	SetModel(string)
	SetEffort(string)
	SetPermissionMode(int32)
	SetSandbox(int32)
	SetApproval(int32)
	SetAcpMode(string)
	SetOutputStyle(string)
	SetServiceTier(string)
	SetApprovalsReviewer(int32)
}

// setOptions 把选项写进选项列。
func setOptions(m optionsMutation, o *v1.AgentOptions) {
	m.SetModel(o.GetModel())
	m.SetEffort(o.GetEffort())
	m.SetPermissionMode(int32(o.GetPermissionMode()))
	m.SetSandbox(int32(o.GetSandbox()))
	m.SetApproval(int32(o.GetApproval()))
	m.SetAcpMode(o.GetAcpMode())
	m.SetOutputStyle(o.GetOutputStyle())
	m.SetServiceTier(o.GetServiceTier())
	m.SetApprovalsReviewer(int32(o.GetApprovalsReviewer()))
}

// —— 本机 Agent ——

func (r *agentSettingRepo) agentPB(row *gen.Agent) (*v1.Agent, error) {
	node, err := r.open(row.ProxyNode)
	if err != nil {
		return nil, err
	}
	a := &v1.Agent{
		Id: row.ID, Name: row.Name, Adapter: v1.AgentAdapter(row.Adapter), Command: row.Command,
		Proxy: &v1.AgentProxy{Node: node, Timezone: row.ProxyTimezone, Locale: row.ProxyLocale},
	}
	for _, m := range row.ModelLimits {
		a.ModelLimits = append(a.ModelLimits, &v1.AgentModelLimit{Model: m.Model, ContextWindow: m.ContextWindow, MaxOutput: m.MaxOutput})
	}
	if len(row.Check) > 0 {
		a.Check = &v1.AgentCheck{}
		if err := proto.Unmarshal(row.Check, a.Check); err != nil {
			return nil, err
		}
	}
	return a, nil
}

func (r *agentSettingRepo) ListAgents(ctx context.Context) ([]*v1.Agent, error) {
	rows, err := r.data.db.Agent.Query().Order(gen.Asc(agent.FieldCreateTime)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*v1.Agent, 0, len(rows))
	for _, row := range rows {
		a, err := r.agentPB(row)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func (r *agentSettingRepo) GetAgent(ctx context.Context, id string) (*v1.Agent, error) {
	row, err := r.data.db.Agent.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return r.agentPB(row)
}

func (r *agentSettingRepo) CreateAgent(ctx context.Context, a *v1.Agent) error {
	node, err := r.seal(a.GetProxy().GetNode())
	if err != nil {
		return err
	}
	return r.data.db.Agent.Create().SetID(a.Id).SetName(a.Name).SetAdapter(int32(a.Adapter)).SetCommand(a.Command).
		SetProxyNode(node).SetProxyTimezone(a.GetProxy().GetTimezone()).SetProxyLocale(a.GetProxy().GetLocale()).Exec(ctx)
}

func (r *agentSettingRepo) UpdateAgent(ctx context.Context, a *v1.Agent) error {
	node, err := r.seal(a.GetProxy().GetNode())
	if err != nil {
		return err
	}
	return r.data.db.Agent.UpdateOneID(a.Id).SetName(a.Name).SetCommand(a.Command).
		SetProxyNode(node).SetProxyTimezone(a.GetProxy().GetTimezone()).SetProxyLocale(a.GetProxy().GetLocale()).Exec(ctx)
}

func (r *agentSettingRepo) SetAgentModelLimits(ctx context.Context, id string, limits []*v1.AgentModelLimit) error {
	rows := make([]schema.ModelLimit, 0, len(limits))
	for _, m := range limits {
		rows = append(rows, schema.ModelLimit{Model: m.Model, ContextWindow: m.ContextWindow, MaxOutput: m.MaxOutput})
	}
	return r.data.db.Agent.UpdateOneID(id).SetModelLimits(rows).Exec(ctx)
}

func (r *agentSettingRepo) AgentChoices(ctx context.Context) (map[string]*biz.AgentChoiceRecord, error) {
	rows, err := r.data.db.Agent.Query().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*biz.AgentChoiceRecord, len(rows))
	for _, row := range rows {
		c := &biz.AgentChoiceRecord{
			AccountID: row.LastAccountID,
			Options: optionsPB(row.Model, row.Effort, row.PermissionMode, row.Sandbox, row.Approval, row.AcpMode, row.OutputStyle,
				row.ServiceTier, row.ApprovalsReviewer),
		}
		if row.ChosenAt != nil {
			c.ChosenAt = *row.ChosenAt
		}
		out[row.ID] = c
	}
	return out, nil
}

func (r *agentSettingRepo) SaveAgentChoice(ctx context.Context, id string, c *biz.AgentChoiceRecord) error {
	u := r.data.db.Agent.UpdateOneID(id).SetLastAccountID(c.AccountID).SetChosenAt(c.ChosenAt)
	setOptions(u.Mutation(), c.Options)
	return u.Exec(ctx)
}

func (r *agentSettingRepo) SaveAgentCheck(ctx context.Context, id string, c *v1.AgentCheck) error {
	raw, err := proto.Marshal(c)
	if err != nil {
		return err
	}
	return r.data.db.Agent.UpdateOneID(id).SetCheck(raw).Exec(ctx)
}

// DeleteAgent 删掉 Agent，以它为默认的项目改成不指定。
func (r *agentSettingRepo) DeleteAgent(ctx context.Context, id string) error {
	tx, err := r.data.db.Tx(ctx)
	if err != nil {
		return err
	}
	if err := tx.AgentProject.Update().Where(agentproject.DefaultAgentID(id)).SetDefaultAgentID("").Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Agent.DeleteOneID(id).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (r *agentSettingRepo) AgentNameTaken(ctx context.Context, name, except string) (bool, error) {
	return r.data.db.Agent.Query().Where(agent.Name(name), agent.IDNEQ(except)).Exist(ctx)
}

// —— 第三方接口 ——

func (r *agentSettingRepo) accountPB(row *gen.AgentAccount) (*v1.AgentAccount, error) {
	key, err := r.open(row.APIKey)
	if err != nil {
		return nil, err
	}
	node, err := r.open(row.ProxyNode)
	if err != nil {
		return nil, err
	}
	a := &v1.AgentAccount{
		Id: row.ID, Name: row.Name, Vendor: v1.AgentVendor(row.Vendor), BaseUrl: row.BaseURL, ApiKey: key, Models: accountModelsPB(row.Models),
		Model: row.Model, FastModel: row.FastModel, Proxy: &v1.AgentProxy{Node: node, Timezone: row.ProxyTimezone, Locale: row.ProxyLocale},
		TestError: row.TestError, LatencyMs: row.LatencyMs, Balance: row.Balance,
	}
	if row.TestedAt != nil {
		a.TestedAt = timestamppb.New(*row.TestedAt)
	}
	return a, nil
}

func (r *agentSettingRepo) ListAccounts(ctx context.Context) ([]*v1.AgentAccount, error) {
	rows, err := r.data.db.AgentAccount.Query().Order(gen.Asc(agentaccount.FieldCreateTime)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*v1.AgentAccount, 0, len(rows))
	for _, row := range rows {
		a, err := r.accountPB(row)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func (r *agentSettingRepo) GetAccount(ctx context.Context, id string) (*v1.AgentAccount, error) {
	row, err := r.data.db.AgentAccount.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return r.accountPB(row)
}

func (r *agentSettingRepo) CreateAccount(ctx context.Context, a *v1.AgentAccount) error {
	key, err := r.seal(a.ApiKey)
	if err != nil {
		return err
	}
	node, err := r.seal(a.GetProxy().GetNode())
	if err != nil {
		return err
	}
	return r.data.db.AgentAccount.Create().SetID(a.Id).SetName(a.Name).SetVendor(int32(a.Vendor)).SetBaseURL(a.BaseUrl).
		SetAPIKey(key).SetModels(accountModels(a.Models)).SetModel(a.Model).SetFastModel(a.FastModel).
		SetProxyNode(node).SetProxyTimezone(a.GetProxy().GetTimezone()).SetProxyLocale(a.GetProxy().GetLocale()).Exec(ctx)
}

func (r *agentSettingRepo) UpdateAccount(ctx context.Context, a *v1.AgentAccount) error {
	key, err := r.seal(a.ApiKey)
	if err != nil {
		return err
	}
	node, err := r.seal(a.GetProxy().GetNode())
	if err != nil {
		return err
	}
	return r.data.db.AgentAccount.UpdateOneID(a.Id).SetName(a.Name).SetBaseURL(a.BaseUrl).
		SetAPIKey(key).SetModels(accountModels(a.Models)).SetModel(a.Model).SetFastModel(a.FastModel).
		SetProxyNode(node).SetProxyTimezone(a.GetProxy().GetTimezone()).SetProxyLocale(a.GetProxy().GetLocale()).Exec(ctx)
}

func accountModels(in []*v1.AgentAccountModel) []schema.AccountModel {
	out := make([]schema.AccountModel, 0, len(in))
	for _, m := range in {
		am := schema.AccountModel{ID: m.Id, ContextWindow: m.ContextWindow, MaxOutput: m.MaxOutput}
		for _, lv := range m.Levels {
			am.Levels = append(am.Levels, schema.ModelLevel{Name: lv.Name, Value: lv.Value})
		}
		out = append(out, am)
	}
	return out
}

func accountModelsPB(in []schema.AccountModel) []*v1.AgentAccountModel {
	out := make([]*v1.AgentAccountModel, 0, len(in))
	for _, m := range in {
		pm := &v1.AgentAccountModel{Id: m.ID, ContextWindow: m.ContextWindow, MaxOutput: m.MaxOutput}
		for _, lv := range m.Levels {
			pm.Levels = append(pm.Levels, &v1.AgentModelLevel{Name: lv.Name, Value: lv.Value})
		}
		out = append(out, pm)
	}
	return out
}

func (r *agentSettingRepo) SaveAccountTest(ctx context.Context, id string, at time.Time, testErr string, latency int64, balance string) error {
	return r.data.db.AgentAccount.UpdateOneID(id).SetTestedAt(at).SetTestError(testErr).SetLatencyMs(latency).SetBalance(balance).Exec(ctx)
}

// DeleteAccount 删掉第三方接口：上次在新会话里选了它的 Agent、以它为默认账户的项目改回用 Agent 自己的登录
// （Agent 上次选的模型、推理强度、速度是这个接口的，一起清掉）。
func (r *agentSettingRepo) DeleteAccount(ctx context.Context, id string) error {
	tx, err := r.data.db.Tx(ctx)
	if err != nil {
		return err
	}
	if err := tx.Agent.Update().Where(agent.LastAccountID(id)).SetLastAccountID("").
		SetModel("").SetEffort("").SetServiceTier("").Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.AgentProject.Update().Where(agentproject.DefaultAccountID(id)).SetDefaultAccountID("").Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.AgentAccount.DeleteOneID(id).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (r *agentSettingRepo) AccountNameTaken(ctx context.Context, name, except string) (bool, error) {
	return r.data.db.AgentAccount.Query().Where(agentaccount.Name(name), agentaccount.IDNEQ(except)).Exist(ctx)
}

// —— 项目 ——

func projectPB(row *gen.AgentProject) *v1.AgentProject {
	return &v1.AgentProject{
		Id: row.ID, Name: row.Name, Path: row.Path, State: v1.AgentProjectState(row.State), Error: row.Error,
		DefaultAgentId: row.DefaultAgentID, DefaultAccount: &v1.AgentAccountRef{AccountId: row.DefaultAccountID},
		Defaults: optionsPB(row.Model, row.Effort, row.PermissionMode, row.Sandbox, row.Approval, row.AcpMode, row.OutputStyle, row.ServiceTier,
			row.ApprovalsReviewer),
	}
}

func (r *agentSettingRepo) ListProjects(ctx context.Context) ([]*v1.AgentProject, error) {
	rows, err := r.data.db.AgentProject.Query().Order(gen.Asc(agentproject.FieldName)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*v1.AgentProject, 0, len(rows))
	for _, row := range rows {
		out = append(out, projectPB(row))
	}
	return out, nil
}

func (r *agentSettingRepo) GetProject(ctx context.Context, id string) (*v1.AgentProject, error) {
	row, err := r.data.db.AgentProject.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return projectPB(row), nil
}

func (r *agentSettingRepo) CreateProject(ctx context.Context, p *v1.AgentProject) error {
	o := p.GetDefaults()
	c := r.data.db.AgentProject.Create().SetID(p.Id).SetName(p.Name).SetPath(p.Path).SetState(int32(p.State)).
		SetDefaultAgentID(p.DefaultAgentId).SetDefaultAccountID(p.GetDefaultAccount().GetAccountId())
	setOptions(c.Mutation(), o)
	return c.Exec(ctx)
}

func (r *agentSettingRepo) UpdateProject(ctx context.Context, p *v1.AgentProject) error {
	o := p.GetDefaults()
	u := r.data.db.AgentProject.UpdateOneID(p.Id).SetName(p.Name).
		SetDefaultAgentID(p.DefaultAgentId).SetDefaultAccountID(p.GetDefaultAccount().GetAccountId())
	setOptions(u.Mutation(), o)
	return u.Exec(ctx)
}

func (r *agentSettingRepo) SetProjectState(ctx context.Context, id string, state v1.AgentProjectState, errText string) error {
	return r.data.db.AgentProject.UpdateOneID(id).SetState(int32(state)).SetError(errText).Exec(ctx)
}

func (r *agentSettingRepo) DeleteProject(ctx context.Context, id string) error {
	return r.data.db.AgentProject.DeleteOneID(id).Exec(ctx)
}

func (r *agentSettingRepo) ProjectPathTaken(ctx context.Context, path string) (bool, error) {
	return r.data.db.AgentProject.Query().Where(agentproject.Path(path)).Exist(ctx)
}

// —— MCP 服务器 ——

func (r *agentSettingRepo) serverPB(row *gen.AgentServer) (*v1.AgentServer, error) {
	env, headers := &v1.AgentSecretEntries{}, &v1.AgentSecretEntries{}
	if err := r.openMessage(row.Env, env); err != nil {
		return nil, err
	}
	if err := r.openMessage(row.Headers, headers); err != nil {
		return nil, err
	}
	return &v1.AgentServer{
		Id: row.ID, Name: row.Name, Description: row.Description, Transport: v1.AgentMcpTransport(row.Transport),
		Command: row.Command, Args: row.Args, Url: row.URL, Env: env.Entries, Headers: headers.Entries, DefaultOn: row.DefaultOn,
	}, nil
}

func (r *agentSettingRepo) ListServers(ctx context.Context) ([]*v1.AgentServer, error) {
	rows, err := r.data.db.AgentServer.Query().Order(gen.Asc(agentserver.FieldName)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*v1.AgentServer, 0, len(rows))
	for _, row := range rows {
		s, err := r.serverPB(row)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func (r *agentSettingRepo) GetServer(ctx context.Context, id string) (*v1.AgentServer, error) {
	row, err := r.data.db.AgentServer.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return r.serverPB(row)
}

func (r *agentSettingRepo) SaveServer(ctx context.Context, s *v1.AgentServer, create bool) error {
	env, err := r.sealMessage(&v1.AgentSecretEntries{Entries: s.Env})
	if err != nil {
		return err
	}
	headers, err := r.sealMessage(&v1.AgentSecretEntries{Entries: s.Headers})
	if err != nil {
		return err
	}
	if create {
		return r.data.db.AgentServer.Create().SetID(s.Id).SetName(s.Name).SetDescription(s.Description).SetTransport(int32(s.Transport)).
			SetCommand(s.Command).SetArgs(s.Args).SetURL(s.Url).SetEnv(env).SetHeaders(headers).SetDefaultOn(s.DefaultOn).Exec(ctx)
	}
	return r.data.db.AgentServer.UpdateOneID(s.Id).SetName(s.Name).SetDescription(s.Description).SetTransport(int32(s.Transport)).
		SetCommand(s.Command).SetArgs(s.Args).SetURL(s.Url).SetEnv(env).SetHeaders(headers).SetDefaultOn(s.DefaultOn).Exec(ctx)
}

func (r *agentSettingRepo) DeleteServer(ctx context.Context, id string) error {
	return r.data.db.AgentServer.DeleteOneID(id).Exec(ctx)
}

func (r *agentSettingRepo) SetServerDefault(ctx context.Context, id string, on bool) error {
	return r.data.db.AgentServer.UpdateOneID(id).SetDefaultOn(on).Exec(ctx)
}

func (r *agentSettingRepo) ServerNameTaken(ctx context.Context, name, except string) (bool, error) {
	return r.data.db.AgentServer.Query().Where(agentserver.Name(name), agentserver.IDNEQ(except)).Exist(ctx)
}

// —— 技能 ——

func skillPB(row *gen.AgentSkillPack) *v1.AgentSkill {
	return &v1.AgentSkill{Id: row.ID, Name: row.Name, Source: v1.AgentSkillSource(row.Source), Enabled: row.Enabled}
}

func (r *agentSettingRepo) ListSkills(ctx context.Context, enabledOnly bool) ([]*v1.AgentSkill, error) {
	q := r.data.db.AgentSkillPack.Query()
	if enabledOnly {
		q = q.Where(agentskillpack.Enabled(true))
	}
	rows, err := q.Order(gen.Asc(agentskillpack.FieldName)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*v1.AgentSkill, 0, len(rows))
	for _, row := range rows {
		out = append(out, skillPB(row))
	}
	return out, nil
}

func (r *agentSettingRepo) GetSkill(ctx context.Context, id string) (*v1.AgentSkill, error) {
	row, err := r.data.db.AgentSkillPack.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return skillPB(row), nil
}

func (r *agentSettingRepo) CreateSkill(ctx context.Context, s *v1.AgentSkill) error {
	return r.data.db.AgentSkillPack.Create().SetID(s.Id).SetName(s.Name).SetSource(int32(s.Source)).SetEnabled(s.Enabled).Exec(ctx)
}

func (r *agentSettingRepo) RenameSkill(ctx context.Context, id, name string) error {
	return r.data.db.AgentSkillPack.UpdateOneID(id).SetName(name).Exec(ctx)
}

func (r *agentSettingRepo) SetSkillEnabled(ctx context.Context, id string, on bool) error {
	return r.data.db.AgentSkillPack.UpdateOneID(id).SetEnabled(on).Exec(ctx)
}

func (r *agentSettingRepo) DeleteSkill(ctx context.Context, id string) error {
	return r.data.db.AgentSkillPack.DeleteOneID(id).Exec(ctx)
}

func (r *agentSettingRepo) SkillNameTaken(ctx context.Context, name, except string) (bool, error) {
	return r.data.db.AgentSkillPack.Query().Where(agentskillpack.Name(name), agentskillpack.IDNEQ(except)).Exist(ctx)
}

// —— 钩子 ——

func hookPB(row *gen.AgentHook) *v1.AgentHook {
	return &v1.AgentHook{Id: row.ID, Event: v1.AgentHookEvent(row.Event), Matcher: row.Matcher, Command: row.Command, Timeout: row.Timeout, Enabled: row.Enabled}
}

func (r *agentSettingRepo) ListHooks(ctx context.Context, enabledOnly bool) ([]*v1.AgentHook, error) {
	q := r.data.db.AgentHook.Query()
	if enabledOnly {
		q = q.Where(agenthook.Enabled(true))
	}
	rows, err := q.Order(gen.Asc(agenthook.FieldEvent), gen.Asc(agenthook.FieldCreateTime)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*v1.AgentHook, 0, len(rows))
	for _, row := range rows {
		out = append(out, hookPB(row))
	}
	return out, nil
}

func (r *agentSettingRepo) GetHook(ctx context.Context, id string) (*v1.AgentHook, error) {
	row, err := r.data.db.AgentHook.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return hookPB(row), nil
}

func (r *agentSettingRepo) SaveHook(ctx context.Context, h *v1.AgentHook, create bool) error {
	if create {
		return r.data.db.AgentHook.Create().SetID(h.Id).SetEvent(int32(h.Event)).SetMatcher(h.Matcher).SetCommand(h.Command).
			SetTimeout(h.Timeout).SetEnabled(h.Enabled).Exec(ctx)
	}
	return r.data.db.AgentHook.UpdateOneID(h.Id).SetEvent(int32(h.Event)).SetMatcher(h.Matcher).SetCommand(h.Command).
		SetTimeout(h.Timeout).SetEnabled(h.Enabled).Exec(ctx)
}

func (r *agentSettingRepo) SetHookEnabled(ctx context.Context, id string, on bool) error {
	return r.data.db.AgentHook.UpdateOneID(id).SetEnabled(on).Exec(ctx)
}

func (r *agentSettingRepo) DeleteHook(ctx context.Context, id string) error {
	return r.data.db.AgentHook.DeleteOneID(id).Exec(ctx)
}
