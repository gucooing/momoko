// GM 运营里各游戏共用的接口（权限 game:gm）：服务器上下文、执行 GM 操作、GM 记录与审批、玩家自助设置、
// 配置文档（草稿、校验、发布、版本）、玩家上传的客户端日志。各游戏自己的数据查询见 src/api/<游戏>.ts。
import request from '@/utils/request'
import type { SearchGameServersRequest, SearchGameServersResponse } from '@/types/v1/game_common'
import type {
  ApproveGmExecutionRequest,
  DeleteGmClientLogResponse,
  DiscardGmConfigDraftResponse,
  GetGmConfigResponse,
  GetGmContextResponse,
  GmClientLog,
  GmConfigDraft,
  GmConfigRevision,
  GmExecution,
  GmSelfServicePolicy,
  ListGmClientLogsRequest,
  ListGmClientLogsResponse,
  ListGmConfigDraftsResponse,
  ListGmConfigRevisionsResponse,
  ListGmExecutionsRequest,
  ListGmExecutionsResponse,
  ListGmSelfServiceResponse,
  PublishGmConfigResponse,
  RejectGmExecutionRequest,
  UpdateGmSelfServiceRequest,
  ValidateGmConfigResponse,
} from '@/types/v1/game_gm'

const seg = (value: string) => encodeURIComponent(value)
const base = (serverId: string) => `/game/gm/${seg(serverId)}`

export const searchGmServers = (params: Partial<SearchGameServersRequest>) =>
  request.get<SearchGameServersResponse>('/game/gm/servers', { params })

// 页面自己显示读取失败，不弹全局提示
export const getGmContext = (serverId: string) => request.get<GetGmContextResponse>(`${base(serverId)}/context`, { silent: true })

// ---------------- GM 操作 ----------------

/** 执行一个 GM 操作的输入：目标玩家（作用于服务器的操作为空）、参数（各游戏各操作自己的字段）、试运行、记录用的摘要。 */
export interface GmOperationInput {
  pids?: string[]
  params?: Record<string, unknown>
  dryRun?: boolean
  summary?: Record<string, string>
}

/** 执行一个 GM 操作；返回这条 GM 记录（含逐个对象的结果）。需要审批时状态为 pending。 */
export const runGmOperation = async (serverId: string, command: string, input: GmOperationInput) =>
  (
    await request.post<GmExecution>(`${base(serverId)}/operations/${seg(command)}`, {
      serverId,
      command,
      pids: input.pids || [],
      params: input.params || {},
      dryRun: !!input.dryRun,
      summary: input.summary || {},
    })
  ).data

// ---------------- GM 记录与审批 ----------------

export const listGmExecutions = (params: ListGmExecutionsRequest) => {
  const { serverId, ...rest } = params
  return request.get<ListGmExecutionsResponse>(`${base(serverId)}/executions`, { params: rest })
}

export const getGmExecution = (serverId: string, id: string) => request.get<GmExecution>(`${base(serverId)}/executions/${seg(id)}`)

export const approveGmExecution = (data: ApproveGmExecutionRequest) =>
  request.post<GmExecution>(`${base(data.serverId)}/executions/${seg(data.id)}/approve`, data)

export const rejectGmExecution = (data: RejectGmExecutionRequest) =>
  request.post<GmExecution>(`${base(data.serverId)}/executions/${seg(data.id)}/reject`, data)

// ---------------- 玩家自助 ----------------

export const listGmSelfService = (serverId: string) => request.get<ListGmSelfServiceResponse>(`${base(serverId)}/self-service`)

export const updateGmSelfService = (data: UpdateGmSelfServiceRequest) =>
  request.put<GmSelfServicePolicy>(`${base(data.serverId)}/self-service/${seg(data.command)}`, data)

// ---------------- 配置文档 ----------------

/** 一份配置文档（游戏服务端的数据文件）的接口：草稿与版本由 Momoko 保存，发布写回游戏服务端并热重载。 */
export interface ConfigApi {
  get: (serverId: string) => Promise<GetGmConfigResponse>
  saveDraft: (serverId: string, content: string, baseRevision: string, comment?: string) => Promise<GmConfigDraft>
  discardDraft: (serverId: string) => Promise<DiscardGmConfigDraftResponse>
  validate: (serverId: string, content: string) => Promise<ValidateGmConfigResponse>
  publish: (serverId: string, content: string, baseRevision: string, comment?: string) => Promise<PublishGmConfigResponse>
  revisions: (serverId: string, page: number, pageSize: number) => Promise<ListGmConfigRevisionsResponse>
  revision: (serverId: string, id: string) => Promise<GmConfigRevision>
}

/** 未发布的草稿（不含内容，最近修改的在前）。 */
export const listGmConfigDrafts = async (serverId: string) =>
  (await request.get<ListGmConfigDraftsResponse>(`${base(serverId)}/config-drafts`)).data

export const gmConfigApi = (domain: string): ConfigApi => {
  const path = (serverId: string) => `${base(serverId)}/config/${seg(domain)}`
  return {
    get: async (serverId) => (await request.get<GetGmConfigResponse>(path(serverId))).data,
    saveDraft: async (serverId, content, baseRevision, comment) =>
      (await request.put<GmConfigDraft>(`${path(serverId)}/draft`, { serverId, domain, content, baseRevision, comment })).data,
    discardDraft: async (serverId) => (await request.delete<DiscardGmConfigDraftResponse>(`${path(serverId)}/draft`)).data,
    validate: async (serverId, content) =>
      (await request.post<ValidateGmConfigResponse>(`${path(serverId)}/validate`, { serverId, domain, content })).data,
    publish: async (serverId, content, baseRevision, comment) =>
      (await request.post<PublishGmConfigResponse>(`${path(serverId)}/publish`, { serverId, domain, content, baseRevision, comment })).data,
    revisions: async (serverId, page, pageSize) =>
      (await request.get<ListGmConfigRevisionsResponse>(`${path(serverId)}/revisions`, { params: { page, pageSize } })).data,
    revision: async (serverId, id) => (await request.get<GmConfigRevision>(`${path(serverId)}/revisions/${seg(id)}`)).data,
  }
}

// ---------------- 客户端日志 ----------------

/** 客户端日志（全部服务器，从新到旧，分页，不含日志原文）；GM 玩家详情按服务器与玩家筛选。 */
export const listGmClientLogs = (params: Partial<ListGmClientLogsRequest>) =>
  request.get<ListGmClientLogsResponse>('/game/client-logs', { params })

/** 一份客户端日志（含日志原文）。 */
export const getGmClientLog = (id: string) => request.get<GmClientLog>(`/game/client-logs/${seg(id)}`)

export const deleteGmClientLog = (id: string) => request.delete<DeleteGmClientLogResponse>(`/game/client-logs/${seg(id)}`)

/** GM 实时动态（SSE）地址：用 fetch 带 Authorization 头读取（EventSource 不能带头）。 */
export const gmEventsPath = (serverId: string) => `/game/gm-events/${seg(serverId)}`
