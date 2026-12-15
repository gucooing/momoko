// 工作区页面的数据：工作区和会话快照的列表（左边按工作区分组，主目录也算一组）、能用的 Agent（能力决定显示哪些按钮、
// 官方账号的额度）和账户、选中的工作区（新会话开在哪里，空为服务器用户的主目录）和会话、Agent 还是 IDE；
// 订阅会话列表和 Agent 额度的变化（断了过几秒重连并重读）；
// 按工作区同步（点了才列一次 Agent 自己在那个目录里的会话）；对会话的操作。
// 选中的工作区、会话和模式在页面创建时从地址读一次，之后由页面改，改的时候同步到地址（页内参数，不换页）。
import { computed, inject, onBeforeUnmount, onMounted, provide, ref, type InjectionKey } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  archiveAgentThreads,
  connectAgentStream,
  createAgentThread,
  forkAgentThread,
  listAgentThreads,
  pinAgentThread,
  renameAgentThread,
  syncAgentThreads,
  updateAgentThreadOptions,
  type AgentStream,
} from '@/api/agent'
import { getAgentSessionChoices, listAgentProjects } from '@/api/agentSetting'
import type { AgentThread, CreateAgentThreadRequest } from '@/types/v1/agent'
import {
  AgentProjectState,
  type AgentAccountRef,
  type AgentOptions,
  type AgentProject,
  type AgentSessionChoices,
} from '@/types/v1/agent_setting'

const RECONNECT_MS = 3000
/** 地址里表示「主目录」的 workspace 取值（工作区的 id 是 UUID，不会和它重） */
const HOME = 'home'

export type WorkspaceView = 'agent' | 'ide'

/** 左边的一组：一个工作区（id 为空是主目录）和它的会话（置顶的在前，再按最近改动） */
export interface ThreadGroup {
  id: string
  project: AgentProject | undefined
  threads: AgentThread[]
}

export function useWorkspace() {
  const route = useRoute()
  const router = useRouter()

  const projects = ref<AgentProject[]>([])
  const threads = ref<AgentThread[]>([])
  const choices = ref<AgentSessionChoices | null>(null)
  const loaded = ref(false)
  /** 正在同步的那一组（工作区 id，主目录为空串）；没在同步为 null */
  const syncing = ref<string | null>(null)
  const fromRoute = typeof route.query.workspace === 'string' ? route.query.workspace : ''
  /** 选中的工作区；空为主目录 */
  const projectId = ref(fromRoute === HOME ? '' : fromRoute)
  /** 选中的会话；空为新会话 */
  const threadId = ref(typeof route.query.session === 'string' ? route.query.session : '')
  const view = ref<WorkspaceView>(route.query.view === 'ide' ? 'ide' : 'agent')

  const syncRoute = () => {
    const query = {
      ...route.query,
      workspace: projectId.value || HOME,
      session: threadId.value || undefined,
      view: view.value === 'ide' ? 'ide' : undefined,
    }
    void router.replace({ query })
  }

  const loadThreads = async () => {
    threads.value = await listAgentThreads(false)
  }

  const load = async () => {
    const [p, c] = await Promise.all([listAgentProjects(), getAgentSessionChoices(), loadThreads()])
    projects.value = p
    choices.value = c
    // 地址里没指定（或指定的工作区不在了）：用选中会话的工作区，没有选会话就用第一个能用的工作区，都没有就是主目录
    if (fromRoute !== HOME && !projects.value.some((x) => x.id === projectId.value)) {
      const selected = threads.value.find((t) => t.id === threadId.value)
      projectId.value = selected ? selected.projectId : (ready.value[0]?.id ?? '')
      syncRoute()
    }
    loaded.value = true
  }

  // —— 会话列表的变化 ——
  let stream: AgentStream | null = null
  let retry = 0
  let stopped = false
  /** 断过线：重连上后连同 Agent（额度可能在断线时变了）一起重读 */
  let dropped = false
  const connect = () => {
    stream = connectAgentStream('', {
      onOpen: () => {
        void loadThreads()
        if (dropped) void reloadChoices()
      },
      onMessage: (m) => {
        if (m.threadsChanged || m.reload) void loadThreads()
        if (m.limitsChanged) {
          const agent = agentOf(m.limitsChanged.agentId)
          if (agent) agent.limits = m.limitsChanged.limits
        }
      },
      onClose: () => {
        stream = null
        dropped = true
        if (!stopped) retry = window.setTimeout(connect, RECONNECT_MS)
      },
    })
  }

  onMounted(async () => {
    await load()
    connect()
  })
  onBeforeUnmount(() => {
    stopped = true
    window.clearTimeout(retry)
    stream?.close()
  })

  /** 能用的工作区（克隆中、出错的不能开会话） */
  const ready = computed(() => projects.value.filter((p) => p.state === AgentProjectState.AGENT_PROJECT_STATE_READY))
  const project = computed(() => projects.value.find((p) => p.id === projectId.value))
  const thread = computed(() => threads.value.find((t) => t.id === threadId.value))

  const groups = computed<ThreadGroup[]>(() => {
    const order = (a: AgentThread, b: AgentThread) =>
      Number(b.pinned) - Number(a.pinned) || (b.updateTime?.getTime() ?? 0) - (a.updateTime?.getTime() ?? 0)
    const of = (id: string) => threads.value.filter((t) => t.projectId === id).sort(order)
    return [...ready.value.map((p) => ({ id: p.id, project: p, threads: of(p.id) })), { id: '', project: undefined, threads: of('') }]
  })

  /** 一个 Agent（能力、模型、模式） */
  const agentOf = (id: string) => choices.value?.agents.find((a) => a.id === id)

  /** 新会话里能选的设置变了（比如刚在设置里登录）时重读 */
  const reloadChoices = async () => {
    choices.value = await getAgentSessionChoices()
  }

  /** 同步一个工作区（空为主目录）：列一次各个 Agent 自己在那里的会话 */
  const sync = async (id: string) => {
    syncing.value = id
    try {
      const result = await syncAgentThreads(id)
      await loadThreads()
      return result
    } finally {
      syncing.value = null
    }
  }

  /** 选工作区：新会话开在那里 */
  const selectProject = (id: string) => {
    projectId.value = id
    threadId.value = ''
    syncRoute()
  }

  const selectThread = (id: string) => {
    threadId.value = id
    const t = threads.value.find((x) => x.id === id)
    if (t) projectId.value = t.projectId
    syncRoute()
  }

  const setView = (v: WorkspaceView) => {
    view.value = v
    syncRoute()
  }

  return {
    projects,
    ready,
    threads,
    choices,
    loaded,
    syncing,
    projectId,
    threadId,
    view,
    project,
    thread,
    groups,
    loadThreads,
    agentOf,
    reloadChoices,
    sync,
    selectProject,
    selectThread,
    setView,
  }
}

export type Workspace = ReturnType<typeof useWorkspace>

/** 新会话：建会话并发出第一条消息 */
export function useNewThread() {
  const create = (req: CreateAgentThreadRequest) => createAgentThread(req)
  return { create }
}

/** 对一个会话的操作：重命名、置顶、归档、整段复刻，换账户和选项（模型、推理强度、模式） */
export function useThreadActions() {
  const rename = (id: string, title: string) => renameAgentThread(id, title)
  const pin = (id: string, pinned: boolean) => pinAgentThread(id, pinned)
  /** 归档，返回没归档（还在跑）的 */
  const archive = (id: string) => archiveAgentThreads([id], true)
  /** 整段复刻成新会话 */
  const fork = (id: string) => forkAgentThread(id, '')
  const updateOptions = (id: string, account: AgentAccountRef, options: AgentOptions) =>
    updateAgentThreadOptions({ id, account, options })
  return { rename, pin, archive, fork, updateOptions }
}

/** 打开 Agent 设置（tab 为分区，空为第一个）：外壳里跳到设置页，单独打开的整页里是设置弹窗。由工作区页面提供。 */
export type OpenSettings = (tab?: string) => void
const OPEN_SETTINGS: InjectionKey<OpenSettings> = Symbol('agentOpenSettings')

export const provideOpenSettings = (open: OpenSettings) => provide(OPEN_SETTINGS, open)

export const useOpenSettings = (): OpenSettings => {
  const open = inject(OPEN_SETTINGS)
  if (!open) throw new Error('useOpenSettings outside the Agent workspace')
  return open
}
