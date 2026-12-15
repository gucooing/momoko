package service

import (
	"context"

	"golang.org/x/net/websocket"
	"google.golang.org/protobuf/encoding/protojson"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/pkg/access"
	"momoko/pkg/constant"
)

type AgentService struct {
	v1.UnimplementedAgentServiceServer

	uc *biz.AgentUsecase
}

func NewAgentService(uc *biz.AgentUsecase) *AgentService {
	return &AgentService{uc: uc}
}

// Routes 会话推送的 WebSocket 与它的鉴权。
func (s *AgentService) Routes() []access.Route {
	return []access.Route{
		{Path: biz.AgentStreamPath, Rule: access.ForPermission(string(constant.AgentUse)), Handler: websocket.Handler(s.stream)},
	}
}

// streamJSON 推送和接口返回用同一种 JSON。
var streamJSON = protojson.MarshalOptions{EmitUnpopulated: true}

// stream 把订阅的推送按 JSON 发出去。订阅被断开（收得太慢）时告诉对方重新读，然后断开。
func (s *AgentService) stream(conn *websocket.Conn) {
	defer conn.Close()
	thread := conn.Request().URL.Query().Get("thread")
	sub := s.uc.Subscribe(thread)
	defer s.uc.Unsubscribe(sub)
	closed := make(chan struct{})
	go func() {
		// 不收对方的消息，只为了知道连接断了
		var discard []byte
		for websocket.Message.Receive(conn, &discard) == nil {
		}
		close(closed)
	}()
	for {
		select {
		case <-closed:
			return
		case m, ok := <-sub.C():
			if !ok {
				m = &v1.AgentStreamMessage{ThreadId: thread, Body: &v1.AgentStreamMessage_Reload{Reload: true}}
			}
			raw, err := streamJSON.Marshal(m)
			if err != nil || websocket.Message.Send(conn, string(raw)) != nil || !ok {
				return
			}
		}
	}
}

func (s *AgentService) ListAgentThreads(ctx context.Context, req *v1.ListAgentThreadsRequest) (*v1.ListAgentThreadsResponse, error) {
	list, err := s.uc.ListThreads(ctx, req.Archived)
	if err != nil {
		return nil, err
	}
	return &v1.ListAgentThreadsResponse{Threads: list}, nil
}

func (s *AgentService) GetAgentThread(ctx context.Context, req *v1.GetAgentThreadRequest) (*v1.AgentThread, error) {
	return s.uc.GetThread(ctx, req.Id)
}

func (s *AgentService) GetAgentThreadHistory(ctx context.Context, req *v1.GetAgentThreadHistoryRequest) (*v1.AgentThreadHistory, error) {
	page, err := s.uc.History(ctx, req.Id, req.Before)
	if err != nil {
		return nil, err
	}
	return &v1.AgentThreadHistory{Events: page.Events, Older: page.Older}, nil
}

func (s *AgentService) GetAgentSubagentHistory(ctx context.Context, req *v1.GetAgentSubagentHistoryRequest) (*v1.AgentThreadHistory, error) {
	events, err := s.uc.SubagentHistory(ctx, req.Id, req.SubagentId)
	if err != nil {
		return nil, err
	}
	return &v1.AgentThreadHistory{Events: events}, nil
}

func (s *AgentService) SyncAgentThreads(ctx context.Context, req *v1.SyncAgentThreadsRequest) (*v1.SyncAgentThreadsResponse, error) {
	return s.uc.Sync(ctx, req.ProjectId)
}

func (s *AgentService) GetAgentLiveState(_ context.Context, req *v1.GetAgentLiveStateRequest) (*v1.AgentLiveState, error) {
	return s.uc.LiveState(req.Id), nil
}

func (s *AgentService) CreateAgentThread(ctx context.Context, req *v1.CreateAgentThreadRequest) (*v1.AgentThread, error) {
	uid, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.CreateThread(ctx, uid, req)
}

func (s *AgentService) SendAgentMessage(ctx context.Context, req *v1.SendAgentMessageRequest) (*v1.SendAgentMessageResponse, error) {
	uid, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.Send(ctx, uid, req); err != nil {
		return nil, err
	}
	return &v1.SendAgentMessageResponse{}, nil
}

func (s *AgentService) SteerAgentThread(ctx context.Context, req *v1.SteerAgentThreadRequest) (*v1.SteerAgentThreadResponse, error) {
	uid, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.Steer(ctx, uid, req); err != nil {
		return nil, err
	}
	return &v1.SteerAgentThreadResponse{}, nil
}

func (s *AgentService) WithdrawAgentMessage(_ context.Context, req *v1.WithdrawAgentMessageRequest) (*v1.WithdrawAgentMessageResponse, error) {
	if err := s.uc.Withdraw(req); err != nil {
		return nil, err
	}
	return &v1.WithdrawAgentMessageResponse{}, nil
}

func (s *AgentService) SendQueuedAgentMessage(_ context.Context, req *v1.SendQueuedAgentMessageRequest) (*v1.SendQueuedAgentMessageResponse, error) {
	if err := s.uc.SendQueued(req); err != nil {
		return nil, err
	}
	return &v1.SendQueuedAgentMessageResponse{}, nil
}

func (s *AgentService) InterruptAgentThread(_ context.Context, req *v1.InterruptAgentThreadRequest) (*v1.InterruptAgentThreadResponse, error) {
	if err := s.uc.Interrupt(req.Id); err != nil {
		return nil, err
	}
	return &v1.InterruptAgentThreadResponse{}, nil
}

func (s *AgentService) RespondAgentRequest(_ context.Context, req *v1.RespondAgentRequestRequest) (*v1.RespondAgentRequestResponse, error) {
	if err := s.uc.Respond(req); err != nil {
		return nil, err
	}
	return &v1.RespondAgentRequestResponse{}, nil
}

func (s *AgentService) StopAgentTask(ctx context.Context, req *v1.StopAgentTaskRequest) (*v1.StopAgentTaskResponse, error) {
	if err := s.uc.StopTask(ctx, req); err != nil {
		return nil, err
	}
	return &v1.StopAgentTaskResponse{}, nil
}

func (s *AgentService) UpdateAgentThreadOptions(ctx context.Context, req *v1.UpdateAgentThreadOptionsRequest) (*v1.AgentThread, error) {
	return s.uc.UpdateOptions(ctx, req)
}

func (s *AgentService) RenameAgentThread(ctx context.Context, req *v1.RenameAgentThreadRequest) (*v1.RenameAgentThreadResponse, error) {
	if err := s.uc.Rename(ctx, req.Id, req.Title); err != nil {
		return nil, err
	}
	return &v1.RenameAgentThreadResponse{}, nil
}

func (s *AgentService) PinAgentThread(ctx context.Context, req *v1.PinAgentThreadRequest) (*v1.PinAgentThreadResponse, error) {
	if err := s.uc.Pin(ctx, req.Id, req.Pinned); err != nil {
		return nil, err
	}
	return &v1.PinAgentThreadResponse{}, nil
}

func (s *AgentService) ArchiveAgentThreads(ctx context.Context, req *v1.ArchiveAgentThreadsRequest) (*v1.ArchiveAgentThreadsResponse, error) {
	skipped, err := s.uc.Archive(ctx, req.Ids, req.Archived)
	if err != nil {
		return nil, err
	}
	return &v1.ArchiveAgentThreadsResponse{Skipped: skipped}, nil
}

func (s *AgentService) DeleteAgentThreads(ctx context.Context, req *v1.DeleteAgentThreadsRequest) (*v1.DeleteAgentThreadsResponse, error) {
	skipped, err := s.uc.Delete(ctx, req.Ids)
	if err != nil {
		return nil, err
	}
	return &v1.DeleteAgentThreadsResponse{Skipped: skipped}, nil
}

func (s *AgentService) ForkAgentThread(ctx context.Context, req *v1.ForkAgentThreadRequest) (*v1.AgentThread, error) {
	return s.uc.Fork(ctx, req)
}

func (s *AgentService) PreviewAgentRewind(ctx context.Context, req *v1.PreviewAgentRewindRequest) (*v1.PreviewAgentRewindResponse, error) {
	files, err := s.uc.PreviewRewind(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.PreviewAgentRewindResponse{Files: files}, nil
}

func (s *AgentService) RewindAgentThread(ctx context.Context, req *v1.RewindAgentThreadRequest) (*v1.RewindAgentThreadResponse, error) {
	uid, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	files, err := s.uc.Rewind(ctx, uid, req)
	if err != nil {
		return nil, err
	}
	return &v1.RewindAgentThreadResponse{Files: files}, nil
}

func (s *AgentService) ReviewAgentThread(ctx context.Context, req *v1.ReviewAgentThreadRequest) (*v1.ReviewAgentThreadResponse, error) {
	if err := s.uc.Review(ctx, req); err != nil {
		return nil, err
	}
	return &v1.ReviewAgentThreadResponse{}, nil
}

func (s *AgentService) CompactAgentThread(ctx context.Context, req *v1.CompactAgentThreadRequest) (*v1.CompactAgentThreadResponse, error) {
	if err := s.uc.Compact(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.CompactAgentThreadResponse{}, nil
}

func (s *AgentService) GetAgentContextUsage(ctx context.Context, req *v1.GetAgentContextUsageRequest) (*v1.AgentContextUsage, error) {
	return s.uc.ContextUsage(ctx, req.Id)
}

func (s *AgentService) SetAgentGoal(ctx context.Context, req *v1.SetAgentGoalRequest) (*v1.AgentGoal, error) {
	return s.uc.SetGoal(ctx, req)
}

func (s *AgentService) ClearAgentGoal(ctx context.Context, req *v1.ClearAgentGoalRequest) (*v1.ClearAgentGoalResponse, error) {
	if err := s.uc.ClearGoal(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.ClearAgentGoalResponse{}, nil
}

func (s *AgentService) RefreshAgentThreadLimits(ctx context.Context, req *v1.RefreshAgentThreadLimitsRequest) (*v1.AgentLimits, error) {
	return s.uc.RefreshLimits(ctx, req.Id)
}

type AgentSettingService struct {
	v1.UnimplementedAgentSettingServiceServer

	uc *biz.AgentSettingUsecase
}

func NewAgentSettingService(uc *biz.AgentSettingUsecase) *AgentSettingService {
	return &AgentSettingService{uc: uc}
}

// —— 服务器上的 Agent ——

func (s *AgentSettingService) ListAgents(ctx context.Context, _ *v1.ListAgentsRequest) (*v1.ListAgentsResponse, error) {
	list, err := s.uc.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ListAgentsResponse{Agents: list}, nil
}

func (s *AgentSettingService) GetAgent(ctx context.Context, req *v1.GetAgentRequest) (*v1.Agent, error) {
	return s.uc.GetAgent(ctx, req.Id)
}

func (s *AgentSettingService) OpenAgentTerminal(ctx context.Context, req *v1.OpenAgentTerminalRequest) (*v1.TerminalSession, error) {
	return s.uc.OpenTerminal(ctx, req)
}

func (s *AgentSettingService) SaveAgent(ctx context.Context, req *v1.Agent) (*v1.Agent, error) {
	return s.uc.SaveAgent(ctx, req)
}

func (s *AgentSettingService) DeleteAgent(ctx context.Context, req *v1.DeleteAgentRequest) (*v1.DeleteAgentResponse, error) {
	if err := s.uc.DeleteAgent(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteAgentResponse{}, nil
}

func (s *AgentSettingService) SetAgentModelLimits(ctx context.Context, req *v1.SetAgentModelLimitsRequest) (*v1.Agent, error) {
	return s.uc.SetAgentModelLimits(ctx, req)
}

func (s *AgentSettingService) CheckAgent(ctx context.Context, req *v1.CheckAgentRequest) (*v1.Agent, error) {
	return s.uc.CheckAgent(ctx, req.Id)
}

func (s *AgentSettingService) RefreshAgentLimits(ctx context.Context, req *v1.RefreshAgentLimitsRequest) (*v1.Agent, error) {
	return s.uc.RefreshAgentLimits(ctx, req.Id)
}

func (s *AgentSettingService) DetectAgentImport(ctx context.Context, req *v1.DetectAgentImportRequest) (*v1.DetectAgentImportResponse, error) {
	items, err := s.uc.DetectImport(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.DetectAgentImportResponse{Items: items}, nil
}

func (s *AgentSettingService) ApplyAgentImport(ctx context.Context, req *v1.ApplyAgentImportRequest) (*v1.ApplyAgentImportResponse, error) {
	n, err := s.uc.ApplyImport(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.ApplyAgentImportResponse{Imported: n}, nil
}

// —— 沙箱和代理 ——

func (s *AgentSettingService) GetAgentSandbox(context.Context, *v1.GetAgentSandboxRequest) (*v1.AgentSandbox, error) {
	return s.uc.Sandbox(), nil
}

func (s *AgentSettingService) InstallAgentSandbox(context.Context, *v1.InstallAgentSandboxRequest) (*v1.AgentSandbox, error) {
	return s.uc.InstallSandbox()
}

func (s *AgentSettingService) TestAgentProxy(ctx context.Context, req *v1.TestAgentProxyRequest) (*v1.TestAgentProxyResponse, error) {
	return s.uc.TestProxy(ctx, req)
}

// —— 第三方接口 ——

func (s *AgentSettingService) ListAgentVendors(context.Context, *v1.ListAgentVendorsRequest) (*v1.ListAgentVendorsResponse, error) {
	return &v1.ListAgentVendorsResponse{Vendors: s.uc.Vendors()}, nil
}

func (s *AgentSettingService) ListAgentAccounts(ctx context.Context, _ *v1.ListAgentAccountsRequest) (*v1.ListAgentAccountsResponse, error) {
	list, err := s.uc.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ListAgentAccountsResponse{Accounts: list}, nil
}

func (s *AgentSettingService) GetAgentAccount(ctx context.Context, req *v1.GetAgentAccountRequest) (*v1.AgentAccount, error) {
	return s.uc.GetAccount(ctx, req.Id)
}

func (s *AgentSettingService) SaveAgentAccount(ctx context.Context, req *v1.AgentAccount) (*v1.AgentAccount, error) {
	return s.uc.SaveAccount(ctx, req)
}

func (s *AgentSettingService) DeleteAgentAccount(ctx context.Context, req *v1.DeleteAgentAccountRequest) (*v1.DeleteAgentAccountResponse, error) {
	if err := s.uc.DeleteAccount(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteAgentAccountResponse{}, nil
}

func (s *AgentSettingService) TestAgentAccount(ctx context.Context, req *v1.TestAgentAccountRequest) (*v1.AgentAccount, error) {
	return s.uc.TestAccount(ctx, req.Id)
}

func (s *AgentSettingService) FetchAgentAccountModels(ctx context.Context, req *v1.AgentAccountDraft) (*v1.FetchAgentAccountModelsResponse, error) {
	models, err := s.uc.FetchModels(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.FetchAgentAccountModelsResponse{Models: models}, nil
}

func (s *AgentSettingService) SendAgentAccountTest(ctx context.Context, req *v1.SendAgentAccountTestRequest) (*v1.SendAgentAccountTestResponse, error) {
	replies, err := s.uc.SendTest(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.SendAgentAccountTestResponse{Replies: replies}, nil
}

// —— 项目 ——

func (s *AgentSettingService) ListAgentProjects(ctx context.Context, _ *v1.ListAgentProjectsRequest) (*v1.ListAgentProjectsResponse, error) {
	list, err := s.uc.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ListAgentProjectsResponse{Projects: list}, nil
}

func (s *AgentSettingService) GetAgentProject(ctx context.Context, req *v1.GetAgentProjectRequest) (*v1.AgentProject, error) {
	return s.uc.GetProject(ctx, req.Id)
}

func (s *AgentSettingService) SaveAgentProject(ctx context.Context, req *v1.SaveAgentProjectRequest) (*v1.AgentProject, error) {
	return s.uc.SaveProject(ctx, req)
}

func (s *AgentSettingService) DeleteAgentProject(ctx context.Context, req *v1.DeleteAgentProjectRequest) (*v1.DeleteAgentProjectResponse, error) {
	if err := s.uc.DeleteProject(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteAgentProjectResponse{}, nil
}

func (s *AgentSettingService) BrowseAgentDirs(_ context.Context, req *v1.BrowseAgentDirsRequest) (*v1.BrowseAgentDirsResponse, error) {
	return s.uc.BrowseDirs(req.Path), nil
}

// —— MCP 服务器 ——

func (s *AgentSettingService) ListAgentServers(ctx context.Context, _ *v1.ListAgentServersRequest) (*v1.ListAgentServersResponse, error) {
	list, err := s.uc.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ListAgentServersResponse{Servers: list}, nil
}

func (s *AgentSettingService) GetAgentServer(ctx context.Context, req *v1.GetAgentServerRequest) (*v1.AgentServer, error) {
	return s.uc.GetServer(ctx, req.Id)
}

func (s *AgentSettingService) SaveAgentServer(ctx context.Context, req *v1.AgentServer) (*v1.AgentServer, error) {
	return s.uc.SaveServer(ctx, req)
}

func (s *AgentSettingService) DeleteAgentServer(ctx context.Context, req *v1.DeleteAgentServerRequest) (*v1.DeleteAgentServerResponse, error) {
	if err := s.uc.DeleteServer(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteAgentServerResponse{}, nil
}

func (s *AgentSettingService) SetAgentServerDefault(ctx context.Context, req *v1.SetAgentServerDefaultRequest) (*v1.SetAgentServerDefaultResponse, error) {
	if err := s.uc.SetServerDefault(ctx, req.Id, req.DefaultOn); err != nil {
		return nil, err
	}
	return &v1.SetAgentServerDefaultResponse{}, nil
}

func (s *AgentSettingService) ImportAgentServers(ctx context.Context, req *v1.ImportAgentServersRequest) (*v1.ImportAgentServersResponse, error) {
	added, err := s.uc.ImportServers(ctx, req.Json)
	if err != nil {
		return nil, err
	}
	return &v1.ImportAgentServersResponse{Added: added}, nil
}

// —— 技能 ——

func (s *AgentSettingService) ListAgentSkills(ctx context.Context, _ *v1.ListAgentSkillsRequest) (*v1.ListAgentSkillsResponse, error) {
	list, err := s.uc.ListSkills(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ListAgentSkillsResponse{Skills: list}, nil
}

func (s *AgentSettingService) GetAgentSkill(ctx context.Context, req *v1.GetAgentSkillRequest) (*v1.AgentSkill, error) {
	return s.uc.GetSkill(ctx, req.Id)
}

func (s *AgentSettingService) SaveAgentSkill(ctx context.Context, req *v1.AgentSkill) (*v1.AgentSkill, error) {
	return s.uc.SaveSkill(ctx, req)
}

func (s *AgentSettingService) DeleteAgentSkill(ctx context.Context, req *v1.DeleteAgentSkillRequest) (*v1.DeleteAgentSkillResponse, error) {
	if err := s.uc.DeleteSkill(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteAgentSkillResponse{}, nil
}

func (s *AgentSettingService) SetAgentSkillEnabled(ctx context.Context, req *v1.SetAgentSkillEnabledRequest) (*v1.SetAgentSkillEnabledResponse, error) {
	if err := s.uc.SetSkillEnabled(ctx, req.Id, req.Enabled); err != nil {
		return nil, err
	}
	return &v1.SetAgentSkillEnabledResponse{}, nil
}

func (s *AgentSettingService) CreateAgentSkillUpload(ctx context.Context, req *v1.CreateAgentSkillUploadRequest) (*v1.UploadInfo, error) {
	uid, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.CreateSkillUpload(ctx, uid, req)
}

func (s *AgentSettingService) ImportAgentSkills(ctx context.Context, req *v1.ImportAgentSkillsRequest) (*v1.ImportAgentSkillsResponse, error) {
	uid, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.ImportSkills(ctx, uid, req)
}

// —— 钩子 ——

func (s *AgentSettingService) ListAgentHooks(ctx context.Context, _ *v1.ListAgentHooksRequest) (*v1.ListAgentHooksResponse, error) {
	list, err := s.uc.ListHooks(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ListAgentHooksResponse{Hooks: list}, nil
}

func (s *AgentSettingService) GetAgentHook(ctx context.Context, req *v1.GetAgentHookRequest) (*v1.AgentHook, error) {
	return s.uc.GetHook(ctx, req.Id)
}

func (s *AgentSettingService) SaveAgentHook(ctx context.Context, req *v1.AgentHook) (*v1.AgentHook, error) {
	return s.uc.SaveHook(ctx, req)
}

func (s *AgentSettingService) DeleteAgentHook(ctx context.Context, req *v1.DeleteAgentHookRequest) (*v1.DeleteAgentHookResponse, error) {
	if err := s.uc.DeleteHook(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteAgentHookResponse{}, nil
}

func (s *AgentSettingService) SetAgentHookEnabled(ctx context.Context, req *v1.SetAgentHookEnabledRequest) (*v1.SetAgentHookEnabledResponse, error) {
	if err := s.uc.SetHookEnabled(ctx, req.Id, req.Enabled); err != nil {
		return nil, err
	}
	return &v1.SetAgentHookEnabledResponse{}, nil
}

// —— 运行和编辑器设置 ——

func (s *AgentSettingService) GetAgentRunSettings(ctx context.Context, _ *v1.GetAgentRunSettingsRequest) (*v1.AgentRunSettings, error) {
	return s.uc.RunSettings(ctx)
}

func (s *AgentSettingService) UpdateAgentRunSettings(ctx context.Context, req *v1.AgentRunSettings) (*v1.AgentRunSettings, error) {
	return s.uc.UpdateRunSettings(ctx, req)
}

func (s *AgentSettingService) GetAgentEditorSettings(ctx context.Context, _ *v1.GetAgentEditorSettingsRequest) (*v1.AgentEditorSettings, error) {
	return s.uc.EditorSettings(ctx)
}

func (s *AgentSettingService) UpdateAgentEditorSettings(ctx context.Context, req *v1.AgentEditorSettings) (*v1.AgentEditorSettings, error) {
	return s.uc.UpdateEditorSettings(ctx, req)
}

func (s *AgentSettingService) GetAgentSessionChoices(ctx context.Context, _ *v1.GetAgentSessionChoicesRequest) (*v1.AgentSessionChoices, error) {
	return s.uc.SessionChoices(ctx)
}

func (s *AgentSettingService) SaveAgentChoice(ctx context.Context, req *v1.SaveAgentChoiceRequest) (*v1.SaveAgentChoiceResponse, error) {
	if err := s.uc.SaveAgentChoice(ctx, req); err != nil {
		return nil, err
	}
	return &v1.SaveAgentChoiceResponse{}, nil
}

type AgentFileService struct {
	v1.UnimplementedAgentFileServiceServer

	uc *biz.AgentFileUsecase
}

func NewAgentFileService(uc *biz.AgentFileUsecase) *AgentFileService {
	return &AgentFileService{uc: uc}
}

func (s *AgentFileService) CreateAgentFileDownload(ctx context.Context, req *v1.CreateAgentFileDownloadRequest) (*v1.FileDownload, error) {
	uid, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.Download(ctx, uid, req)
}

func (s *AgentFileService) ListAgentFiles(ctx context.Context, req *v1.ListAgentFilesRequest) (*v1.ListAgentFilesResponse, error) {
	entries, err := s.uc.List(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.ListAgentFilesResponse{Entries: entries}, nil
}

func (s *AgentFileService) ReadAgentFile(ctx context.Context, req *v1.ReadAgentFileRequest) (*v1.ReadAgentFileResponse, error) {
	return s.uc.Read(ctx, req)
}

func (s *AgentFileService) SaveAgentFile(ctx context.Context, req *v1.SaveAgentFileRequest) (*v1.SaveAgentFileResponse, error) {
	return s.uc.Save(ctx, req)
}

func (s *AgentFileService) CreateAgentDir(ctx context.Context, req *v1.CreateAgentDirRequest) (*v1.CreateAgentDirResponse, error) {
	if err := s.uc.MakeDir(ctx, req); err != nil {
		return nil, err
	}
	return &v1.CreateAgentDirResponse{}, nil
}

func (s *AgentFileService) MoveAgentFile(ctx context.Context, req *v1.MoveAgentFileRequest) (*v1.MoveAgentFileResponse, error) {
	if err := s.uc.Move(ctx, req); err != nil {
		return nil, err
	}
	return &v1.MoveAgentFileResponse{}, nil
}

func (s *AgentFileService) DeleteAgentFiles(ctx context.Context, req *v1.DeleteAgentFilesRequest) (*v1.DeleteAgentFilesResponse, error) {
	if err := s.uc.Delete(ctx, req); err != nil {
		return nil, err
	}
	return &v1.DeleteAgentFilesResponse{}, nil
}

func (s *AgentFileService) FindAgentFiles(ctx context.Context, req *v1.FindAgentFilesRequest) (*v1.FindAgentFilesResponse, error) {
	return s.uc.Find(ctx, req)
}

func (s *AgentFileService) SearchAgentFiles(ctx context.Context, req *v1.SearchAgentFilesRequest) (*v1.SearchAgentFilesResponse, error) {
	return s.uc.Search(ctx, req)
}

func (s *AgentFileService) CreateAgentUpload(ctx context.Context, req *v1.CreateAgentUploadRequest) (*v1.UploadInfo, error) {
	uid, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	return s.uc.CreateUpload(ctx, uid, req)
}

type AgentGitService struct {
	v1.UnimplementedAgentGitServiceServer

	uc *biz.AgentGitUsecase
}

func NewAgentGitService(uc *biz.AgentGitUsecase) *AgentGitService {
	return &AgentGitService{uc: uc}
}

func (s *AgentGitService) GetAgentGitStatus(ctx context.Context, req *v1.GetAgentGitStatusRequest) (*v1.AgentGitStatus, error) {
	return s.uc.Status(ctx, req.Root)
}

func (s *AgentGitService) GetAgentGitDiff(ctx context.Context, req *v1.GetAgentGitDiffRequest) (*v1.AgentGitDiff, error) {
	return s.uc.Diff(ctx, req)
}

func (s *AgentGitService) UpdateAgentGitFiles(ctx context.Context, req *v1.UpdateAgentGitFilesRequest) (*v1.UpdateAgentGitFilesResponse, error) {
	if err := s.uc.Files(ctx, req); err != nil {
		return nil, err
	}
	return &v1.UpdateAgentGitFilesResponse{}, nil
}

func (s *AgentGitService) ApplyAgentGitLines(ctx context.Context, req *v1.ApplyAgentGitLinesRequest) (*v1.ApplyAgentGitLinesResponse, error) {
	if err := s.uc.Lines(ctx, req); err != nil {
		return nil, err
	}
	return &v1.ApplyAgentGitLinesResponse{}, nil
}

func (s *AgentGitService) CommitAgentGit(ctx context.Context, req *v1.CommitAgentGitRequest) (*v1.CommitAgentGitResponse, error) {
	head, err := s.uc.Commit(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.CommitAgentGitResponse{Head: head}, nil
}

func (s *AgentGitService) WriteAgentGitMessage(ctx context.Context, req *v1.WriteAgentGitMessageRequest) (*v1.WriteAgentGitMessageResponse, error) {
	msg, err := s.uc.WriteMessage(ctx, req.ThreadId)
	if err != nil {
		return nil, err
	}
	return &v1.WriteAgentGitMessageResponse{Message: msg}, nil
}

func (s *AgentGitService) ResetAgentGit(ctx context.Context, req *v1.ResetAgentGitRequest) (*v1.ResetAgentGitResponse, error) {
	if err := s.uc.Reset(ctx, req); err != nil {
		return nil, err
	}
	return &v1.ResetAgentGitResponse{}, nil
}

func (s *AgentGitService) ListAgentGitRefs(ctx context.Context, req *v1.ListAgentGitRefsRequest) (*v1.ListAgentGitRefsResponse, error) {
	return s.uc.Refs(ctx, req.Root)
}

func (s *AgentGitService) UpdateAgentGitRef(ctx context.Context, req *v1.UpdateAgentGitRefRequest) (*v1.AgentGitOutput, error) {
	out, err := s.uc.Ref(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.AgentGitOutput{Output: out}, nil
}

func (s *AgentGitService) SyncAgentGit(ctx context.Context, req *v1.SyncAgentGitRequest) (*v1.AgentGitOutput, error) {
	out, err := s.uc.Sync(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.AgentGitOutput{Output: out}, nil
}

func (s *AgentGitService) UpdateAgentGitRemote(ctx context.Context, req *v1.UpdateAgentGitRemoteRequest) (*v1.UpdateAgentGitRemoteResponse, error) {
	if err := s.uc.Remote(ctx, req); err != nil {
		return nil, err
	}
	return &v1.UpdateAgentGitRemoteResponse{}, nil
}

func (s *AgentGitService) ListAgentGitStashes(ctx context.Context, req *v1.ListAgentGitStashesRequest) (*v1.ListAgentGitStashesResponse, error) {
	list, err := s.uc.Stashes(ctx, req.Root)
	if err != nil {
		return nil, err
	}
	return &v1.ListAgentGitStashesResponse{Stashes: list}, nil
}

func (s *AgentGitService) UpdateAgentGitStash(ctx context.Context, req *v1.UpdateAgentGitStashRequest) (*v1.AgentGitOutput, error) {
	out, err := s.uc.Stash(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.AgentGitOutput{Output: out}, nil
}

func (s *AgentGitService) RunAgentGitOperation(ctx context.Context, req *v1.RunAgentGitOperationRequest) (*v1.AgentGitOutput, error) {
	out, err := s.uc.Operation(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.AgentGitOutput{Output: out}, nil
}

func (s *AgentGitService) ListAgentGitLog(ctx context.Context, req *v1.ListAgentGitLogRequest) (*v1.ListAgentGitLogResponse, error) {
	return s.uc.Log(ctx, req)
}

func (s *AgentGitService) GetAgentGitCommit(ctx context.Context, req *v1.GetAgentGitCommitRequest) (*v1.AgentGitCommitDetail, error) {
	return s.uc.CommitDetail(ctx, req)
}

func (s *AgentGitService) InitAgentGitRepo(ctx context.Context, req *v1.InitAgentGitRepoRequest) (*v1.InitAgentGitRepoResponse, error) {
	if err := s.uc.Init(ctx, req.Root); err != nil {
		return nil, err
	}
	return &v1.InitAgentGitRepoResponse{}, nil
}
