// 工作区页面里开着的终端：按会话分开记（还没有会话时按工作区，主目录也算一个），IDE 底部和 Agent 模式侧边栏看的是同一份。
// 这里只记开了哪些会话、看的是哪一个；终端的内容在服务器上，接上时回放。收起、切走只断开，关掉一个才结束它，离开页面时全部结束。
// 另外记着 IDE 底部终端的高度（拖动调整，在页面里换会话时留着）。由工作区页面提供。
import { inject, onBeforeUnmount, provide, reactive, ref, type InjectionKey, type Ref } from 'vue'
import { closeTerminal, openShellTerminal, openSshTerminal } from '@/api/terminal'
import type { AgentFileRoot } from '@/types/v1/agent_file'
import type { SSHHostInfo } from '@/types/v1/openssh'
import type { TerminalSession, TerminalShell } from '@/types/v1/terminal'

export interface TerminalTab {
  id: number
  /** 显示的名字：哪种 shell（Windows PowerShell、Git Bash……）或者哪台 SSH 主机；开默认的那种时开好了才知道 */
  label: string
  /** 开出来的会话；还在开时为空 */
  session: TerminalSession | null
}

/** 开哪种：本机的某种终端（不给为默认的那种），或者一台 SSH 主机 */
export type TerminalTarget = { shell?: TerminalShell } | { host: SSHHostInfo }

interface TerminalGroup {
  tabs: TerminalTab[]
  active: number
  /** 下一个的 id */
  next: number
}

export const TERMINAL_HEIGHT = { min: 120, max: 900 }

interface Terminals {
  groups: Map<string, TerminalGroup>
  height: Ref<number>
}

const KEY: InjectionKey<Terminals> = Symbol('agentTerminals')

/** 一组终端属于哪里：会话，或者还没有会话时的工作区（主目录） */
export const terminalKey = (root: AgentFileRoot) =>
  root.threadId ? `t:${root.threadId}` : root.projectId ? `p:${root.projectId}` : 'home'

export const provideTerminals = () => {
  const store: Terminals = { groups: reactive(new Map()), height: ref(240) }
  provide(KEY, store)
  onBeforeUnmount(() => {
    for (const g of store.groups.values()) for (const tab of g.tabs) if (tab.session) void closeTerminal(tab.session.id)
  })
  return store
}

/** IDE 底部终端的高度（拖动调整） */
export const useTerminalHeight = () => {
  const store = inject(KEY)
  if (!store) throw new Error('useTerminalHeight outside the Agent workspace')
  return store.height
}

/** 一组终端（key 见 terminalKey），新开的从 cwd 起（空为主目录） */
export const useTerminals = (key: string, cwd: string) => {
  const store = inject(KEY)
  if (!store) throw new Error('useTerminals outside the Agent workspace')
  if (!store.groups.has(key)) store.groups.set(key, { tabs: [], active: 0, next: 1 })
  const group = store.groups.get(key)!

  /** 新开一个并看它；开不了时去掉这一页（错误由请求统一提示） */
  const add = async (target: TerminalTarget = {}) => {
    const ssh = 'host' in target ? target.host : undefined
    const label = ssh ? ssh.name : ('shell' in target && target.shell?.name) || ''
    const tab = reactive<TerminalTab>({ id: group.next++, label, session: null })
    group.tabs.push(tab)
    group.active = tab.id
    let session: TerminalSession
    try {
      session = ssh ? await openSshTerminal(ssh.id) : await openShellTerminal(cwd, ('shell' in target && target.shell?.id) || '')
    } catch (e) {
      close(tab.id)
      throw e
    }
    // 开好之前就关掉了
    if (!group.tabs.includes(tab)) {
      void closeTerminal(session.id)
      return
    }
    tab.session = session
    if (!tab.label) tab.label = session.shellName || session.hostLabel
  }

  /** 关掉一个（结束它的会话），看旁边那个 */
  const close = (id: number) => {
    const i = group.tabs.findIndex((x) => x.id === id)
    if (i < 0) return
    const [tab] = group.tabs.splice(i, 1)
    if (tab?.session) void closeTerminal(tab.session.id)
    if (group.active === id) group.active = (group.tabs[i] ?? group.tabs[i - 1])?.id ?? 0
  }

  const select = (id: number) => (group.active = id)

  return { group, add, close, select }
}
