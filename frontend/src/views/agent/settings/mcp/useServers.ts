// 「MCP 服务器」分区里 Momoko 加的服务器：读、添加或修改（修改时按 id 读出来，密钥类的值不回来）、删除、
// 新会话默认开不开、粘贴 JSON 导入；命令参数在输入框里的写法（空格分开，带空格的用引号括起来）。
import { onMounted, ref } from 'vue'
import { deleteAgentServer, getAgentServer, importAgentServers, listAgentServers, saveAgentServer, setAgentServerDefault } from '@/api/agentSetting'
import type { AgentServer } from '@/types/v1/agent_setting'

export function useServers() {
  const servers = ref<AgentServer[]>([])
  const loaded = ref(false)

  const load = async () => {
    servers.value = await listAgentServers()
    loaded.value = true
  }

  const put = (s: AgentServer) => {
    const i = servers.value.findIndex((x) => x.id === s.id)
    if (i >= 0) servers.value.splice(i, 1, s)
    else servers.value.push(s)
  }

  const detail = (id: string) => getAgentServer(id)

  const save = async (s: AgentServer) => {
    const saved = await saveAgentServer(s)
    put(saved)
    return saved
  }

  const remove = async (id: string) => {
    await deleteAgentServer(id)
    servers.value = servers.value.filter((s) => s.id !== id)
  }

  const setDefault = async (s: AgentServer, on: boolean) => {
    await setAgentServerDefault(s.id, on)
    put({ ...s, defaultOn: on })
  }

  /** 导入一段配置，返回加上的名字 */
  const importJson = async (json: string) => {
    const added = await importAgentServers(json)
    await load()
    return added
  }

  onMounted(load)

  return { servers, loaded, detail, save, remove, setDefault, importJson }
}

export const splitArgs = (line: string): string[] => {
  const out: string[] = []
  let cur = ''
  let quote = ''
  let has = false
  for (const ch of line) {
    if (quote) {
      if (ch === quote) quote = ''
      else cur += ch
    } else if (ch === '"' || ch === "'") {
      quote = ch
      has = true
    } else if (ch === ' ' || ch === '\t') {
      if (has) out.push(cur)
      cur = ''
      has = false
    } else {
      cur += ch
      has = true
    }
  }
  if (has) out.push(cur)
  return out
}

export const joinArgs = (args: string[]) => args.map((a) => (/[\s"']/.test(a) || !a ? JSON.stringify(a) : a)).join(' ')
