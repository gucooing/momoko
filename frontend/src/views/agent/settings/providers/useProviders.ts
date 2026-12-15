// 「模型供应商」分区：每个 Agent 的官方账号（用量限额、默认账号）和第三方接口；测试、删除第三方接口，
// 改 Agent 新会话默认用的账号，刷新用量。添加和编辑第三方接口的向导。
import { onMounted, reactive, ref } from 'vue'
import { deleteAgentAccount, fetchAgentAccountModels, getAgentAccount, listAgentAccounts, listAgents, listAgentVendors, refreshAgentLimits, saveAgentAccount, sendAgentAccountTest, setAgentModelLimits, testAgentAccount } from '@/api/agentSetting'
import { type Agent, type AgentAccount, type AgentAccountDraft, type AgentAccountTestReply, type AgentModelLimit, type AgentVendorInfo } from '@/types/v1/agent_setting'

export function useProviders() {
  const agents = ref<Agent[]>([])
  const accounts = ref<AgentAccount[]>([])
  const loaded = ref(false)
  /** 正在做的事：测试接口、刷新用量（按 id） */
  const busy = reactive(new Set<string>())

  const load = async () => {
    const [a, b] = await Promise.all([listAgents(), listAgentAccounts()])
    agents.value = a
    accounts.value = b
    loaded.value = true
  }

  const putAgent = (a: Agent) => {
    const i = agents.value.findIndex((x) => x.id === a.id)
    if (i >= 0) agents.value.splice(i, 1, a)
  }

  const putAccount = (a: AgentAccount) => {
    const i = accounts.value.findIndex((x) => x.id === a.id)
    if (i >= 0) accounts.value.splice(i, 1, a)
    else accounts.value.push(a)
  }

  const withBusy = async <T>(id: string, run: () => Promise<T>) => {
    busy.add(id)
    try {
      return await run()
    } finally {
      busy.delete(id)
    }
  }

  const testAccount = (id: string) =>
    withBusy(id, async () => {
      const a = await testAgentAccount(id)
      putAccount(a)
      return a
    })

  const removeAccount = async (id: string) => {
    await deleteAgentAccount(id)
    // 上次在新会话里选了它的 Agent、以它为默认的工作区改回官方账号了
    await load()
  }

  const refreshLimits = (agent: Agent) => withBusy(agent.id, async () => putAgent(await refreshAgentLimits(agent.id)))

  /** 用官方账号时各模型的最长上下文、最长输出 */
  const setModelLimits = async (agent: Agent, limits: AgentModelLimit[]) => {
    putAgent(await setAgentModelLimits(agent.id, limits))
  }

  onMounted(load)

  return { agents, accounts, loaded, busy, load, putAccount, testAccount, removeAccount, refreshLimits, setModelLimits }
}

export function useAccountWizard() {
  const vendors = ref<AgentVendorInfo[]>([])
  const fetching = ref(false)
  const sending = ref(false)
  const replies = ref<AgentAccountTestReply[]>([])

  const loadVendors = async () => {
    vendors.value = await listAgentVendors()
  }

  const detail = (id: string) => getAgentAccount(id)

  const fetchModels = async (draft: AgentAccountDraft) => {
    fetching.value = true
    try {
      return await fetchAgentAccountModels(draft)
    } finally {
      fetching.value = false
    }
  }

  /** 每种协议各发一条，结果在 replies 里 */
  const sendTest = async (draft: AgentAccountDraft, model: string, message: string) => {
    sending.value = true
    replies.value = []
    try {
      replies.value = await sendAgentAccountTest(draft, model, message)
    } finally {
      sending.value = false
    }
  }

  const clearTest = () => {
    replies.value = []
  }

  const save = (account: AgentAccount) => saveAgentAccount(account)

  return { vendors, fetching, sending, replies, loadVendors, detail, fetchModels, sendTest, clearTest, save }
}
