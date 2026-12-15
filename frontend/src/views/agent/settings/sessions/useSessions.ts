// 「会话」「运行」「编辑器」分区：全部会话（没归档的和归档的），批量归档、取消归档、删除；
// 空闲多久结束进程；IDE 里编辑器的字号、缩进、换行、自动保存（这两组改了马上保存，大家共用一份）。
import { onMounted, ref } from 'vue'
import { archiveAgentThreads, deleteAgentThreads, listAgentThreads } from '@/api/agent'
import type { AgentThread } from '@/types/v1/agent'
import { getAgentEditorSettings, getAgentRunSettings, updateAgentEditorSettings, updateAgentRunSettings } from '@/api/agentSetting'
import type { AgentEditorSettings, AgentRunSettings } from '@/types/v1/agent_setting'

export function useSessions() {
  const threads = ref<AgentThread[]>([])
  const loaded = ref(false)

  const load = async () => {
    const [active, archived] = await Promise.all([listAgentThreads(false), listAgentThreads(true)])
    threads.value = [...active, ...archived]
    loaded.value = true
  }

  /** 归档或取消归档，返回在跑、没动的 */
  const archive = async (ids: string[], archived: boolean) => {
    const skipped = await archiveAgentThreads(ids, archived)
    await load()
    return skipped
  }

  /** 删除，返回在跑、没删的 */
  const remove = async (ids: string[]) => {
    const skipped = await deleteAgentThreads(ids)
    await load()
    return skipped
  }

  onMounted(load)

  return { threads, loaded, archive, remove }
}

export function useRunSettings() {
  const settings = ref<AgentRunSettings | null>(null)

  onMounted(async () => {
    settings.value = await getAgentRunSettings()
  })

  const update = async (patch: Partial<AgentRunSettings>) => {
    if (!settings.value) return
    settings.value = await updateAgentRunSettings({ ...settings.value, ...patch })
  }

  return { settings, update }
}

export function useEditorSettings() {
  const settings = ref<AgentEditorSettings | null>(null)

  onMounted(async () => {
    settings.value = await getAgentEditorSettings()
  })

  const update = async (patch: Partial<AgentEditorSettings>) => {
    if (!settings.value) return
    settings.value = await updateAgentEditorSettings({ ...settings.value, ...patch })
  }

  return { settings, update }
}
