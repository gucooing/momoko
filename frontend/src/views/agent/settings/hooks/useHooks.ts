// 「钩子」分区里 Momoko 加的钩子：读、添加或修改（修改时按 id 读）、启用、删除；钩子能挂的时机，和其中跟工具有关的
// （这几个才能按工具名匹配）。
import { onMounted, ref } from 'vue'
import { deleteAgentHook, getAgentHook, listAgentHooks, saveAgentHook, setAgentHookEnabled } from '@/api/agentSetting'
import { AgentHookEvent, type AgentHook } from '@/types/v1/agent_setting'

export function useHooks() {
  const hooks = ref<AgentHook[]>([])
  const loaded = ref(false)

  const load = async () => {
    hooks.value = await listAgentHooks()
    loaded.value = true
  }

  const detail = (id: string) => getAgentHook(id)

  const save = async (h: AgentHook) => {
    const saved = await saveAgentHook(h)
    await load()
    return saved
  }

  const remove = async (id: string) => {
    await deleteAgentHook(id)
    hooks.value = hooks.value.filter((h) => h.id !== id)
  }

  const setEnabled = async (h: AgentHook, enabled: boolean) => {
    await setAgentHookEnabled(h.id, enabled)
    h.enabled = enabled
  }

  onMounted(load)

  return { hooks, loaded, detail, save, remove, setEnabled }
}

export const HOOK_EVENTS = [
  AgentHookEvent.AGENT_HOOK_EVENT_PRE_TOOL_USE,
  AgentHookEvent.AGENT_HOOK_EVENT_POST_TOOL_USE,
  AgentHookEvent.AGENT_HOOK_EVENT_USER_PROMPT_SUBMIT,
  AgentHookEvent.AGENT_HOOK_EVENT_STOP,
  AgentHookEvent.AGENT_HOOK_EVENT_SUBAGENT_STOP,
  AgentHookEvent.AGENT_HOOK_EVENT_PERMISSION_REQUEST,
  AgentHookEvent.AGENT_HOOK_EVENT_PRE_COMPACT,
  AgentHookEvent.AGENT_HOOK_EVENT_SESSION_START,
  AgentHookEvent.AGENT_HOOK_EVENT_SESSION_END,
  AgentHookEvent.AGENT_HOOK_EVENT_NOTIFICATION,
]

export const TOOL_EVENTS = [
  AgentHookEvent.AGENT_HOOK_EVENT_PRE_TOOL_USE,
  AgentHookEvent.AGENT_HOOK_EVENT_POST_TOOL_USE,
  AgentHookEvent.AGENT_HOOK_EVENT_PERMISSION_REQUEST,
]
