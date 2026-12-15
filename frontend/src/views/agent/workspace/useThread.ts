// 打开的一个会话：它的记录（打开时从 Agent 那里读最新的一页，往前翻时再读更早的一页，Momoko 不存）、正在流出来的文字
// （这一轮结束、会话空闲时没流完的清掉：打断时 Agent 把没说完的丢了，不会再有完整的那条）、
// 实时状态（排队的消息、等回应的请求、命令、模型、限额……），以及会话里的操作。订阅这个会话的推送：连上时读记录和实时状态
// （读的时候推来的事件先收着，读完接在后面），断了过几秒重连，记录变了（退回）时重读。
// 同一条目（工具调用、子 Agent、钩子、请求）的多次事件合成一项，显示最新的那次；请求的回应挂在请求上；
// Agent 给用户消息另起了 id 时，换掉发出时的那一条。
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import {
  clearAgentGoal,
  compactAgentThread,
  connectAgentStream,
  forkAgentThread,
  getAgentContextUsage,
  getAgentLiveState,
  getAgentSubagentHistory,
  getAgentThreadHistory,
  interruptAgentThread,
  previewAgentRewind,
  refreshAgentThreadLimits,
  respondAgentRequest,
  reviewAgentThread,
  rewindAgentThread,
  sendAgentMessage,
  sendQueuedAgentMessage,
  setAgentGoal,
  steerAgentThread,
  stopAgentTask,
  withdrawAgentMessage,
  type AgentStream,
} from '@/api/agent'
import {
  AgentDeltaKind,
  AgentRunStatus,
  type AgentAttachment,
  type AgentEvent,
  type AgentLiveState,
  type AgentRequestUpdate,
  type AgentReviewTarget,
  type RespondAgentRequestRequest,
} from '@/types/v1/agent'

const RECONNECT_MS = 3000

/** 会话里显示的一项：同一条目的最新事件，请求带上它的回应 */
export interface ConvItem {
  key: string
  event: AgentEvent
  update?: AgentRequestUpdate
}

/** 正在流出来、还没有完整事件的文字（按条目） */
export interface Streaming {
  itemId: string
  parent: string
  kind: AgentDeltaKind
  text: string
}

// 同一条目的事件合成一项用的键；没有条目的事件按它在列表里的位置各算一项
const keyOf = (e: AgentEvent, at: number) => {
  const id =
    e.text?.id ||
    e.thought?.id ||
    e.tool?.id ||
    e.subagent?.id ||
    e.hook?.id ||
    e.request?.id ||
    (e.user ? `user:${e.user.localId || e.user.id}` : '') ||
    (e.plan?.id ? `plan:${e.plan.id}` : '') ||
    (e.turn?.messageId ? `turn:${e.turn.messageId}` : '')
  return id ? `${e.parent}/${id}` : `#${at}`
}

export function useThread(threadId: string) {
  const events = ref<AgentEvent[]>([])
  const loaded = ref(false)
  const live = ref<AgentLiveState | null>(null)
  const streaming = reactive(new Map<string, Streaming>())
  /** 打开过的子 Agent 自己的对话（Agent 单独记的那份）；推过来的同一条目合在上面 */
  const subagentEvents = reactive(new Map<string, AgentEvent[]>())
  /** 正在读记录：这期间推来的事件先收在这里 */
  let pending: AgentEvent[] | null = null
  let reading = 0
  /** 读更早一页要带的位置（Agent 给的）；空为读到头了 */
  const older = ref('')
  const loadingOlder = ref(false)

  const load = async () => {
    const mine = ++reading
    pending = []
    let history: AgentEvent[] = []
    let cursor = ''
    try {
      const [h, state] = await Promise.all([getAgentThreadHistory(threadId), getAgentLiveState(threadId)])
      history = h.events
      cursor = h.older
      if (mine === reading) live.value = state
    } catch {
      // 读不出来的原因请求层已经提示过了；推送照样接着收
    }
    if (mine !== reading) return
    events.value = [...history, ...(pending ?? [])]
    older.value = cursor
    pending = null
    loaded.value = true
    if (idle()) streaming.clear()
    for (const e of history) {
      const id = e.text?.id || e.thought?.id
      if (id) streaming.delete(id)
    }
  }

  /** 读更早的一页，放在前面；读到了返回 true（正在重读记录、已经读到头时不读） */
  const loadOlder = async () => {
    const cursor = older.value
    if (!cursor || loadingOlder.value || pending) return false
    const mine = reading
    loadingOlder.value = true
    try {
      const h = await getAgentThreadHistory(threadId, cursor)
      if (mine !== reading || older.value !== cursor) return false
      events.value = [...h.events, ...events.value]
      older.value = h.older
      return true
    } catch {
      return false
    } finally {
      loadingOlder.value = false
    }
  }

  const onEvent = (e: AgentEvent) => {
    if (pending) pending.push(e)
    else events.value.push(e)
    const id = e.text?.id || e.thought?.id
    if (id) streaming.delete(id)
    // 主会话这一轮结束：没流完的不会再有完整的了
    if (e.turn && !e.parent) streaming.clear()
  }

  const idle = () => live.value?.status === AgentRunStatus.AGENT_RUN_STATUS_IDLE

  const onState = (state: AgentLiveState) => {
    live.value = state
    if (idle()) streaming.clear()
  }

  const onDelta = (itemId: string, parent: string, kind: AgentDeltaKind, text: string) => {
    const s = streaming.get(itemId)
    if (s) s.text += text
    else streaming.set(itemId, { itemId, parent, kind, text })
  }

  // —— 推送 ——
  let stream: AgentStream | null = null
  let retry = 0
  let stopped = false
  const connect = () => {
    stream = connectAgentStream(threadId, {
      onOpen: () => void load(),
      onMessage: (m) => {
        if (m.threadId !== threadId) return
        if (m.event) onEvent(m.event)
        else if (m.delta) onDelta(m.delta.itemId, m.delta.parent, m.delta.kind, m.delta.text)
        else if (m.state) onState(m.state)
        else if (m.reload) void load()
      },
      onClose: () => {
        stream = null
        if (!stopped) retry = window.setTimeout(connect, RECONNECT_MS)
      },
    })
  }
  onMounted(connect)
  onBeforeUnmount(() => {
    stopped = true
    window.clearTimeout(retry)
    stream?.close()
  })

  /** 合成后的条目，按第一次出现的顺序；还在等回应的请求（打开会话前就发来的只在实时状态里）接在后面 */
  const items = computed(() => {
    const out: ConvItem[] = []
    const at = new Map<string, number>()
    const requests = new Map<string, number>()
    const answered = new Map<string, AgentRequestUpdate>()
    const add = (e: AgentEvent, key: string) => {
      const i = at.get(key)
      if (i !== undefined) {
        out[i] = { ...out[i]!, event: e }
        return
      }
      at.set(key, out.length)
      if (e.request) requests.set(e.request.id, out.length)
      out.push({ key, event: e, update: e.request ? answered.get(e.request.id) : undefined })
    }
    // 子 Agent 自己的对话放在前面：推过来的同一条目合进去，新的接在后面
    const all = [...[...subagentEvents.values()].flat(), ...events.value]
    all.forEach((e, n) => {
      if (e.requestUpdate) {
        const i = requests.get(e.requestUpdate.id)
        if (i !== undefined) out[i] = { ...out[i]!, update: e.requestUpdate }
        else answered.set(e.requestUpdate.id, e.requestUpdate)
        return
      }
      add(e, keyOf(e, n))
    })
    for (const e of live.value?.requests ?? []) {
      const key = keyOf(e, -1)
      if (!at.has(key)) add(e, key)
    }
    return out
  })

  /** 主会话里的条目（子 Agent 的在它自己的条目下面） */
  const mainItems = computed(() => items.value.filter((i) => !i.event.parent))
  const childrenOf = (parent: string) => items.value.filter((i) => i.event.parent === parent)

  /** 会话里所有的子 Agent（进行中、完成、失败、停下的），按出现顺序 */
  const subagents = computed(() => items.value.flatMap((i) => (i.event.subagent ? [i.event.subagent] : [])))
  /** 后台任务：转到后台跑过的命令（有任务 id 的工具调用），按出现顺序 */
  const tasks = computed(() => items.value.flatMap((i) => (i.event.tool?.taskId ? [i.event.tool] : [])))

  /** 工具正在流出来的输出（按工具 id） */
  const toolOutput = (toolId: string) => streaming.get(toolId)?.text ?? ''

  /** 还没有对应事件的文字流（显示在最后） */
  const pendingText = computed(() =>
    [...streaming.values()].filter((s) => s.kind !== AgentDeltaKind.AGENT_DELTA_KIND_OUTPUT && !s.parent),
  )

  // —— 操作 ——
  const send = (text: string, attachments: AgentAttachment[]) => sendAgentMessage({ id: threadId, text, attachments })
  const steer = (text: string, attachments: AgentAttachment[]) => steerAgentThread({ id: threadId, text, attachments })
  const withdraw = (messageId: string) => withdrawAgentMessage(threadId, messageId)
  const sendNow = (messageId: string) => sendQueuedAgentMessage(threadId, messageId)
  const interrupt = () => interruptAgentThread(threadId)
  const respond = (req: Omit<RespondAgentRequestRequest, 'id'>) => respondAgentRequest({ ...req, id: threadId })
  const stopTask = (taskId: string) => stopAgentTask(threadId, taskId)
  const fork = (messageId: string) => forkAgentThread(threadId, messageId)
  const previewRewind = (messageId: string) => previewAgentRewind(threadId, messageId)
  /** 退回：conversation 退回对话，files 还原文件（按 Agent 自己能做的） */
  const rewind = (messageId: string, what: { conversation: boolean; files: boolean }, text: string, attachments: AgentAttachment[]) =>
    rewindAgentThread({ id: threadId, messageId, ...what, text, attachments })
  const review = (target: AgentReviewTarget, value: string) => reviewAgentThread(threadId, target, value)
  const compact = () => compactAgentThread(threadId)
  const contextUsage = () => getAgentContextUsage(threadId)
  /** 读一个子 Agent 自己的对话（打开它的时候） */
  const loadSubagent = async (id: string) => {
    subagentEvents.set(id, await getAgentSubagentHistory(threadId, id))
  }
  const setGoal = (objective: string, budget: number) => setAgentGoal(threadId, objective, budget)
  const clearGoal = () => clearAgentGoal(threadId)
  const refreshLimits = () => refreshAgentThreadLimits(threadId)

  return {
    events,
    loaded,
    older,
    loadingOlder,
    loadOlder,
    live,
    items,
    mainItems,
    childrenOf,
    subagents,
    tasks,
    toolOutput,
    pendingText,
    send,
    steer,
    withdraw,
    sendNow,
    interrupt,
    respond,
    stopTask,
    fork,
    previewRewind,
    rewind,
    review,
    compact,
    contextUsage,
    loadSubagent,
    setGoal,
    clearGoal,
    refreshLimits,
  }
}

export type ThreadState = ReturnType<typeof useThread>
