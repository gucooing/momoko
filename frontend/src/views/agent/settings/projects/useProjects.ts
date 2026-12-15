// 「工作区」分区：项目（服务器上的目录）的列表、添加（已有目录或从 Git 克隆，克隆在后台做）、修改默认值、移除；
// 编辑时要的 Agent 和第三方接口（选新会话默认用谁）、浏览服务器上的目录。克隆中的项目每几秒看一次。
import { onBeforeUnmount, onMounted, ref } from 'vue'
import {
  browseAgentDirs,
  deleteAgentProject,
  getAgentProject,
  listAgentAccounts,
  listAgentProjects,
  listAgents,
  saveAgentProject,
} from '@/api/agentSetting'
import { AgentProjectState, type Agent, type AgentAccount, type AgentProject, type SaveAgentProjectRequest } from '@/types/v1/agent_setting'

const CLONE_POLL_MS = 3000

export function useProjects() {
  const projects = ref<AgentProject[]>([])
  const loaded = ref(false)
  let timer = 0

  const load = async () => {
    window.clearTimeout(timer)
    projects.value = await listAgentProjects()
    loaded.value = true
    if (projects.value.some((p) => p.state === AgentProjectState.AGENT_PROJECT_STATE_CLONING)) {
      timer = window.setTimeout(() => void load(), CLONE_POLL_MS)
    }
  }

  const detail = (id: string) => getAgentProject(id)

  const save = async (req: SaveAgentProjectRequest) => {
    const saved = await saveAgentProject(req)
    await load()
    return saved
  }

  const remove = async (id: string) => {
    await deleteAgentProject(id)
    projects.value = projects.value.filter((p) => p.id !== id)
  }

  /** 编辑对话框里选默认 Agent 和账户用的 */
  const choices = async (): Promise<{ agents: Agent[]; accounts: AgentAccount[] }> => {
    const [agents, accounts] = await Promise.all([listAgents(), listAgentAccounts()])
    return { agents, accounts }
  }

  onMounted(load)
  onBeforeUnmount(() => window.clearTimeout(timer))

  return { projects, loaded, detail, save, remove, choices, browse: browseAgentDirs }
}
