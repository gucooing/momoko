// Agent 会话：会话快照的列表与详情、同步、一个会话的记录（从 Agent 那里读）、实时状态、发消息、批准、退回、复刻、进程，
// 以及会话的推送。
import { getAs, postAs, postOnly } from '@/utils/protoRequest'
import { buildBackendWebSocketUrl } from '@/utils/websocket'
import {
  AgentContextUsage,
  AgentGoal,
  AgentLiveState,
  AgentStreamMessage,
  AgentThread,
  AgentThreadHistory,
  ArchiveAgentThreadsResponse,
  CreateAgentThreadRequest,
  DeleteAgentThreadsResponse,
  ListAgentThreadsResponse,
  PreviewAgentRewindResponse,
  RespondAgentRequestRequest,
  RewindAgentThreadRequest,
  RewindAgentThreadResponse,
  SendAgentMessageRequest,
  SteerAgentThreadRequest,
  SyncAgentThreadsResponse,
  UpdateAgentThreadOptionsRequest,
  type AgentReviewTarget,
} from '@/types/v1/agent'
import { AgentLimits } from '@/types/v1/agent_setting'

const thread = (id: string) => `/agent/threads/${encodeURIComponent(id)}`
// 要启动 Agent 进程或等它回应的接口
const SLOW = { timeout: 180_000 }

export const listAgentThreads = async (archived: boolean) =>
  (await getAs(ListAgentThreadsResponse, '/agent/threads', { params: { archived } })).threads

export const getAgentThread = (id: string) => getAs(AgentThread, thread(id))

/** 会话记录的一页（从 Agent 那里读这一个会话）：before 为空读最新的一页，否则是上一页给的 older */
export const getAgentThreadHistory = (id: string, before = '') =>
  getAs(AgentThreadHistory, `${thread(id)}/history`, { ...SLOW, params: before ? { before } : {} })

/** 会话里一个子 Agent 自己的对话 */
export const getAgentSubagentHistory = async (id: string, subagentId: string) =>
  (await getAs(AgentThreadHistory, `${thread(id)}/subagents/${encodeURIComponent(subagentId)}/history`, SLOW)).events

/** 同步：列一次工作区（空为主目录）里各个 Agent 自己的会话 */
export const syncAgentThreads = (projectId: string) =>
  postAs(SyncAgentThreadsResponse, '/agent/threads/sync', { projectId }, SLOW)

export const getAgentLiveState = (id: string) => getAs(AgentLiveState, `${thread(id)}/live`)

export const createAgentThread = (req: CreateAgentThreadRequest) =>
  postAs(AgentThread, '/agent/threads', CreateAgentThreadRequest.toJSON(req), SLOW)

export const sendAgentMessage = (req: SendAgentMessageRequest) =>
  postOnly(`${thread(req.id)}/messages`, SendAgentMessageRequest.toJSON(req), SLOW)

export const steerAgentThread = (req: SteerAgentThreadRequest) =>
  postOnly(`${thread(req.id)}/steer`, SteerAgentThreadRequest.toJSON(req), SLOW)

export const withdrawAgentMessage = (id: string, messageId: string) =>
  postOnly(`${thread(id)}/queue/${encodeURIComponent(messageId)}/withdraw`, {})

export const sendQueuedAgentMessage = (id: string, messageId: string) =>
  postOnly(`${thread(id)}/queue/${encodeURIComponent(messageId)}/send`, {}, SLOW)

export const interruptAgentThread = (id: string) => postOnly(`${thread(id)}/interrupt`, {}, SLOW)

export const respondAgentRequest = (req: RespondAgentRequestRequest) =>
  postOnly(`${thread(req.id)}/requests/${encodeURIComponent(req.requestId)}`, RespondAgentRequestRequest.toJSON(req), SLOW)

export const stopAgentTask = (id: string, taskId: string) =>
  postOnly(`${thread(id)}/tasks/${encodeURIComponent(taskId)}/stop`, {}, SLOW)

export const updateAgentThreadOptions = (req: UpdateAgentThreadOptionsRequest) =>
  postAs(AgentThread, `${thread(req.id)}/options`, UpdateAgentThreadOptionsRequest.toJSON(req), SLOW)

export const renameAgentThread = (id: string, title: string) => postOnly(`${thread(id)}/rename`, { title })

export const pinAgentThread = (id: string, pinned: boolean) => postOnly(`${thread(id)}/pin`, { pinned })

/** 归档或取消归档，返回在跑、没归档的 */
export const archiveAgentThreads = async (ids: string[], archived: boolean) =>
  (await postAs(ArchiveAgentThreadsResponse, '/agent/threads/archive', { ids, archived })).skipped

/** 删除会话，返回在跑、没删的 */
export const deleteAgentThreads = async (ids: string[]) =>
  (await postAs(DeleteAgentThreadsResponse, '/agent/threads/delete', { ids })).skipped

/** 复刻：到 messageId 这条消息之前（空为整段） */
export const forkAgentThread = (id: string, messageId: string) =>
  postAs(AgentThread, `${thread(id)}/fork`, { messageId })

/** 退回到这条消息那一轮开始前会还原哪些文件 */
export const previewAgentRewind = async (id: string, messageId: string) =>
  (await postAs(PreviewAgentRewindResponse, `${thread(id)}/rewind/preview`, { messageId }, SLOW)).files

/** 退回，返回还原了的文件 */
export const rewindAgentThread = async (req: RewindAgentThreadRequest) =>
  (await postAs(RewindAgentThreadResponse, `${thread(req.id)}/rewind`, RewindAgentThreadRequest.toJSON(req), SLOW)).files

export const reviewAgentThread = (id: string, target: AgentReviewTarget, value: string) =>
  postOnly(`${thread(id)}/review`, { target, value }, SLOW)

export const compactAgentThread = (id: string) => postOnly(`${thread(id)}/compact`, {}, SLOW)

export const getAgentContextUsage = (id: string) => getAs(AgentContextUsage, `${thread(id)}/context`, SLOW)

export const setAgentGoal = (id: string, objective: string, tokenBudget: number) =>
  postAs(AgentGoal, `${thread(id)}/goal`, { objective, tokenBudget }, SLOW)

export const clearAgentGoal = (id: string) => postOnly(`${thread(id)}/goal/clear`, {}, SLOW)

/** 用户点了刷新：重新读会话用的官方账号的额度（存进 Agent 的那一份，推给在看的页面） */
export const refreshAgentThreadLimits = (id: string) => postAs(AgentLimits, `${thread(id)}/limits`, {}, SLOW)

export interface AgentStream {
  close: () => void
}

/**
 * 订阅会话的推送：给 threadId 时收这个会话的事件、文字流和状态，另外都收会话列表的变化。
 * 每一帧解码成 AgentStreamMessage 交给 onMessage；连接断了（不是自己 close 的）调用 onClose。
 */
export const connectAgentStream = (
  threadId: string,
  handlers: { onOpen: () => void; onMessage: (m: AgentStreamMessage) => void; onClose: () => void },
): AgentStream => {
  const socket = new WebSocket(
    buildBackendWebSocketUrl('/api/v1/agent/stream', (url) => {
      if (threadId) url.searchParams.set('thread', threadId)
    }),
  )
  let closed = false
  socket.onopen = () => handlers.onOpen()
  socket.onmessage = (event) => {
    if (typeof event.data === 'string') handlers.onMessage(AgentStreamMessage.fromJSON(JSON.parse(event.data)))
  }
  socket.onclose = () => {
    if (!closed) handlers.onClose()
  }
  return {
    close: () => {
      closed = true
      socket.close()
    },
  }
}
