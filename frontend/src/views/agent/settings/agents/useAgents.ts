// 「Agent」分区的 Agent：Claude Code、Codex（服务器上装的）和添加的 ACP Agent。读列表（只读记下的检测结果，不启动 Agent）、
// 检测、添加或修改、移除；登录、退出登录、安装在悬浮终端里做。「从别的 Agent 导入配置」（写进那个 Agent 自己的配置）。
import { onMounted, reactive, ref } from 'vue'
import {
  applyAgentImport,
  checkAgent,
  deleteAgent,
  detectAgentImport,
  getAgent,
  listAgents,
  openAgentTerminal,
  saveAgent,
} from '@/api/agentSetting'
import { showTerminal } from '@/layouts/app/termDock/state'
import type { Agent, AgentImportItem, AgentTerminalAction } from '@/types/v1/agent_setting'

/** 在悬浮终端里打开这个 Agent 的终端（登录、退出登录、安装）并切过去 */
export const openTerminal = async (agentId: string, action: AgentTerminalAction) => {
  showTerminal((await openAgentTerminal(agentId, action)).id)
}

export function useAgents() {
  const agents = ref<Agent[]>([])
  const loaded = ref(false)
  /** 正在检测的 Agent */
  const checking = reactive(new Set<string>())

  const put = (a: Agent) => {
    const i = agents.value.findIndex((x) => x.id === a.id)
    if (i >= 0) agents.value.splice(i, 1, a)
    else agents.value.push(a)
  }

  const load = async () => {
    agents.value = await listAgents()
    loaded.value = true
  }

  /** 编辑时读完整的设置（含代理节点） */
  const detail = (id: string) => getAgent(id)

  const save = async (a: Agent) => {
    const saved = await saveAgent(a)
    put(saved)
    return saved
  }

  const remove = async (id: string) => {
    await deleteAgent(id)
    agents.value = agents.value.filter((a) => a.id !== id)
  }

  /** 找服务器上的命令、启动一次 Agent 看版本、登录状态和模型，返回检测后的 Agent */
  const check = async (id: string) => {
    checking.add(id)
    try {
      const a = await checkAgent(id)
      put(a)
      return a
    } finally {
      checking.delete(id)
    }
  }

  onMounted(load)

  return { agents, loaded, checking, detail, save, remove, check }
}

export type ImportPhase = 'scan' | 'none' | 'pick' | 'run' | 'done'

/** 从别的 Agent 导入配置：打开时让它找可以导入的，勾好后导入选中的 */
export function useAgentImport(agentId: string) {
  const phase = ref<ImportPhase>('scan')
  const items = ref<AgentImportItem[]>([])
  const picked = ref(new Set<string>())
  const imported = ref(0)

  onMounted(async () => {
    items.value = await detectAgentImport(agentId)
    picked.value = new Set(items.value.map((i) => i.key))
    phase.value = items.value.length ? 'pick' : 'none'
  })

  const toggle = (key: string) => {
    const next = new Set(picked.value)
    if (next.has(key)) next.delete(key)
    else next.add(key)
    picked.value = next
  }

  /** 导入选中的，返回导入了几项 */
  const apply = async () => {
    phase.value = 'run'
    try {
      imported.value = await applyAgentImport(agentId, [...picked.value])
      phase.value = 'done'
    } catch (e) {
      phase.value = 'pick'
      throw e
    }
    return imported.value
  }

  return { phase, items, picked, imported, toggle, apply }
}
