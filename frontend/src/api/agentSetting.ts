// Agent 设置：服务器上的 Agent（检测、在终端里登录和安装、添加 ACP Agent）、沙箱和代理、第三方接口、工作区、MCP 服务器、
// 技能、钩子、运行和编辑器设置，以及工作区新建会话要的选项。
import { deleteOnly, getAs, postAs, postOnly, putAs } from '@/utils/protoRequest'
import { UploadInfo } from '@/types/v1/file'
import { TerminalSession } from '@/types/v1/terminal'
import {
  Agent,
  AgentAccount,
  AgentAccountDraft,
  AgentAccountRef,
  AgentEditorSettings,
  AgentHook,
  AgentModelLimit,
  AgentOptions,
  AgentProject,
  AgentProxy,
  AgentRunSettings,
  AgentSandbox,
  AgentServer,
  AgentSessionChoices,
  AgentSkill,
  ApplyAgentImportResponse,
  BrowseAgentDirsResponse,
  DetectAgentImportResponse,
  FetchAgentAccountModelsResponse,
  ImportAgentServersResponse,
  ImportAgentSkillsResponse,
  ListAgentAccountsResponse,
  ListAgentVendorsResponse,
  ListAgentHooksResponse,
  ListAgentProjectsResponse,
  ListAgentServersResponse,
  ListAgentSkillsResponse,
  ListAgentsResponse,
  SaveAgentProjectRequest,
  SendAgentAccountTestResponse,
  TestAgentProxyResponse,
  type AgentTerminalAction,
  type AgentSkillSource,
  type AgentVendor,
} from '@/types/v1/agent_setting'

const id = (s: string) => encodeURIComponent(s)
// 检测、登录、测试要启动 Agent 或请求第三方接口，比一般接口慢
const SLOW = { timeout: 180_000 }

// —— 服务器上的 Agent ——

export const listAgents = async () => (await getAs(ListAgentsResponse, '/agent/agents')).agents
export const getAgent = (agentId: string) => getAs(Agent, `/agent/agents/${id(agentId)}`)
export const saveAgent = (agent: Agent) => postAs(Agent, '/agent/agents', Agent.toJSON(agent))
export const deleteAgent = (agentId: string) => deleteOnly(`/agent/agents/${id(agentId)}`)
export const checkAgent = (agentId: string) => postAs(Agent, `/agent/agents/${id(agentId)}/check`, {}, SLOW)
/** 用官方账号时各模型的最长上下文、最长输出 */
export const setAgentModelLimits = (agentId: string, limits: AgentModelLimit[]) =>
  postAs(Agent, `/agent/agents/${id(agentId)}/model-limits`, { limits: limits.map((l) => AgentModelLimit.toJSON(l)) })
/** 在悬浮终端里打开这个 Agent 环境里的终端，敲入登录、退出登录或安装的命令 */
export const openAgentTerminal = (agentId: string, action: AgentTerminalAction) =>
  postAs(TerminalSession, `/agent/agents/${id(agentId)}/terminal`, { action })
export const refreshAgentLimits = (agentId: string) => postAs(Agent, `/agent/agents/${id(agentId)}/limits`, {}, SLOW)
export const detectAgentImport = async (agentId: string) =>
  (await postAs(DetectAgentImportResponse, `/agent/agents/${id(agentId)}/import/detect`, {}, SLOW)).items
export const applyAgentImport = async (agentId: string, keys: string[]) =>
  (await postAs(ApplyAgentImportResponse, `/agent/agents/${id(agentId)}/import/apply`, { keys }, SLOW)).imported

// —— 沙箱和代理 ——

export const getAgentSandbox = () => getAs(AgentSandbox, '/agent/sandbox')
export const installAgentSandbox = () => postAs(AgentSandbox, '/agent/sandbox/install', {})

/** 经代理访问一下：Agent 用自己的登录时连的地址（给 agentId），或者第三方接口的地址 */
export const testAgentProxy = (proxy: AgentProxy, target: { agentId: string } | { vendor: AgentVendor; baseUrl: string }) =>
  postAs(TestAgentProxyResponse, '/agent/proxy/test', { proxy: AgentProxy.toJSON(proxy), ...target }, SLOW)

// —— 第三方接口 ——

/** 能加的第三方接口类型（协议、固定地址、能否查余额） */
export const listAgentVendors = async () => (await getAs(ListAgentVendorsResponse, '/agent/vendors')).vendors
export const listAgentAccounts = async () => (await getAs(ListAgentAccountsResponse, '/agent/accounts')).accounts
export const getAgentAccount = (accountId: string) => getAs(AgentAccount, `/agent/accounts/${id(accountId)}`)
export const saveAgentAccount = (account: AgentAccount) =>
  postAs(AgentAccount, '/agent/accounts', AgentAccount.toJSON(account), SLOW)
export const deleteAgentAccount = (accountId: string) => deleteOnly(`/agent/accounts/${id(accountId)}`)
export const testAgentAccount = (accountId: string) => postAs(AgentAccount, `/agent/accounts/${id(accountId)}/test`, {}, SLOW)
export const fetchAgentAccountModels = async (draft: AgentAccountDraft) =>
  (await postAs(FetchAgentAccountModelsResponse, '/agent/accounts/models', AgentAccountDraft.toJSON(draft), SLOW)).models
export const sendAgentAccountTest = async (draft: AgentAccountDraft, model: string, message: string) =>
  (
    await postAs(
      SendAgentAccountTestResponse,
      '/agent/accounts/send-test',
      { draft: AgentAccountDraft.toJSON(draft), model, message },
      SLOW,
    )
  ).replies

// —— 项目 ——

export const listAgentProjects = async () => (await getAs(ListAgentProjectsResponse, '/agent/projects')).projects
export const getAgentProject = (projectId: string) => getAs(AgentProject, `/agent/projects/${id(projectId)}`)
export const saveAgentProject = (req: SaveAgentProjectRequest) =>
  postAs(AgentProject, '/agent/projects', SaveAgentProjectRequest.toJSON(req))
export const deleteAgentProject = (projectId: string) => deleteOnly(`/agent/projects/${id(projectId)}`)
export const browseAgentDirs = (path: string) => getAs(BrowseAgentDirsResponse, '/agent/dirs', { params: { path } })

// —— MCP 服务器 ——

export const listAgentServers = async () => (await getAs(ListAgentServersResponse, '/agent/servers')).servers
export const getAgentServer = (serverId: string) => getAs(AgentServer, `/agent/servers/${id(serverId)}`)
export const saveAgentServer = (server: AgentServer) => postAs(AgentServer, '/agent/servers', AgentServer.toJSON(server))
export const deleteAgentServer = (serverId: string) => deleteOnly(`/agent/servers/${id(serverId)}`)
export const setAgentServerDefault = (serverId: string, defaultOn: boolean) =>
  postOnly(`/agent/servers/${id(serverId)}/default`, { defaultOn })
/** 从一段 MCP 配置 JSON 加服务器，返回加上的名字 */
export const importAgentServers = async (json: string) =>
  (await postAs(ImportAgentServersResponse, '/agent/servers/import', { json })).added

// —— 技能 ——

export const listAgentSkills = async () => (await getAs(ListAgentSkillsResponse, '/agent/skills')).skills
export const getAgentSkill = (skillId: string) => getAs(AgentSkill, `/agent/skills/${id(skillId)}`)
export const saveAgentSkill = (skill: AgentSkill) => postAs(AgentSkill, '/agent/skills', AgentSkill.toJSON(skill))
export const deleteAgentSkill = (skillId: string) => deleteOnly(`/agent/skills/${id(skillId)}`)
export const setAgentSkillEnabled = (skillId: string, enabled: boolean) =>
  postOnly(`/agent/skills/${id(skillId)}/enabled`, { enabled })
/** 开始上传技能压缩包（分片上传的信息） */
export const createAgentSkillUpload = (fileName: string, fileSize: number, hash: string) =>
  postAs(UploadInfo, '/agent/skills/uploads', { fileName, fileSize, hash })
/** 导入技能：Git 地址、上传的 upload_id，或服务器上的目录 */
export const importAgentSkills = (source: AgentSkillSource, location: string) =>
  postAs(ImportAgentSkillsResponse, '/agent/skills/import', { source, location }, SLOW)

// —— 钩子 ——

export const listAgentHooks = async () => (await getAs(ListAgentHooksResponse, '/agent/hooks')).hooks
export const getAgentHook = (hookId: string) => getAs(AgentHook, `/agent/hooks/${id(hookId)}`)
export const saveAgentHook = (hook: AgentHook) => postAs(AgentHook, '/agent/hooks', AgentHook.toJSON(hook))
export const deleteAgentHook = (hookId: string) => deleteOnly(`/agent/hooks/${id(hookId)}`)
export const setAgentHookEnabled = (hookId: string, enabled: boolean) =>
  postOnly(`/agent/hooks/${id(hookId)}/enabled`, { enabled })

// —— 运行和编辑器设置 ——

export const getAgentRunSettings = () => getAs(AgentRunSettings, '/agent/run-settings')
export const updateAgentRunSettings = (settings: AgentRunSettings) =>
  putAs(AgentRunSettings, '/agent/run-settings', AgentRunSettings.toJSON(settings))
export const getAgentEditorSettings = () => getAs(AgentEditorSettings, '/agent/editor-settings')
export const updateAgentEditorSettings = (settings: AgentEditorSettings) =>
  putAs(AgentEditorSettings, '/agent/editor-settings', AgentEditorSettings.toJSON(settings))

/** 工作区新建会话要的选项：能选的 Agent、第三方接口、Momoko 加的 MCP 服务器 */
export const getAgentSessionChoices = () => getAs(AgentSessionChoices, '/agent/session-choices')
/** 记下新会话里给这个 Agent 选的账号和选项（下次新会话照这个开始） */
export const saveAgentChoice = (agentId: string, account: AgentAccountRef, options: AgentOptions) =>
  postOnly(`/agent/agents/${id(agentId)}/choice`, { account: AgentAccountRef.toJSON(account), options: AgentOptions.toJSON(options) })
