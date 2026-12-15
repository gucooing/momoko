// 沙箱和代理：沙箱的状态（能不能用、sing-box 下没下载）和下载 sing-box（在后台下，期间每几秒看一次状态）；
// 代理设置的填写检查（保存时后端还会再查一遍）；「测试代理」用还没保存的节点经沙箱访问一下目标地址，改了代理就清掉结果。
import { computed, onBeforeUnmount, ref } from 'vue'
import { getAgentSandbox, installAgentSandbox, testAgentProxy } from '@/api/agentSetting'
import { AgentSandboxState, type AgentProxy, type AgentSandbox, type AgentVendor, type TestAgentProxyResponse } from '@/types/v1/agent_setting'

const POLL_MS = 3000

export function useSandbox() {
  const sandbox = ref<AgentSandbox | null>(null)
  let timer = 0

  const stopPolling = () => {
    window.clearTimeout(timer)
    timer = 0
  }

  const load = async () => {
    sandbox.value = await getAgentSandbox()
    stopPolling()
    if (sandbox.value.state === AgentSandboxState.AGENT_SANDBOX_STATE_INSTALLING) {
      timer = window.setTimeout(() => void load(), POLL_MS)
    }
  }

  const install = async () => {
    sandbox.value = await installAgentSandbox()
    stopPolling()
    timer = window.setTimeout(() => void load(), POLL_MS)
  }

  /** 这台电脑能用代理（只有 Linux） */
  const supported = computed(
    () => !!sandbox.value && sandbox.value.state !== AgentSandboxState.AGENT_SANDBOX_STATE_UNSUPPORTED,
  )
  /** 能用代理但 sing-box 还没装好 */
  const missing = computed(
    () => supported.value && sandbox.value?.state !== AgentSandboxState.AGENT_SANDBOX_STATE_READY,
  )

  onBeforeUnmount(stopPolling)

  return { sandbox, supported, missing, load, install }
}

const SCHEMES = ['vless', 'vmess', 'trojan', 'ss', 'hysteria2', 'hy2', 'hysteria', 'tuic', 'anytls', 'wireguard', 'wg', 'socks', 'socks5', 'socks5h']
const TZ_RE = /^[A-Za-z][A-Za-z0-9_+-]*(\/[A-Za-z0-9_+-]+)*$/
const LOCALE_RE = /^[A-Za-z][A-Za-z0-9_.-]{0,39}$/

export const TIMEZONE_SUGGESTIONS = [
  'America/Los_Angeles',
  'America/New_York',
  'America/Chicago',
  'Europe/London',
  'Europe/Berlin',
  'Asia/Tokyo',
  'Asia/Singapore',
  'Asia/Hong_Kong',
  'Asia/Taipei',
  'UTC',
]
export const LOCALE_SUGGESTIONS = ['en_US.UTF-8', 'en_GB.UTF-8', 'ja_JP.UTF-8', 'zh_TW.UTF-8', 'zh_HK.UTF-8', 'C.UTF-8']

/** 节点认不认得出（空的算认得出：不走代理） */
export const nodeValid = (node: string) => {
  const v = node.trim()
  if (!v) return true
  if (v.startsWith('{')) {
    try {
      return typeof (JSON.parse(v) as { type?: unknown }).type === 'string'
    } catch {
      return false
    }
  }
  const scheme = /^([a-z0-9]+):\/\//i.exec(v)?.[1]?.toLowerCase()
  return !!scheme && SCHEMES.includes(scheme)
}

export const timezoneValid = (tz: string) => !tz.trim() || TZ_RE.test(tz.trim())
export const localeValid = (locale: string) => !locale.trim() || LOCALE_RE.test(locale.trim())

export const proxyValid = (p: AgentProxy) => nodeValid(p.node) && timezoneValid(p.timezone) && localeValid(p.locale)

/** 去掉首尾空白；没填节点时整个不走代理 */
export const cleanProxy = (p: AgentProxy): AgentProxy =>
  p.node.trim() ? { node: p.node.trim(), timezone: p.timezone.trim(), locale: p.locale.trim() } : { node: '', timezone: '', locale: '' }

export const emptyProxy = (): AgentProxy => ({ node: '', timezone: '', locale: '' })

export type ProxyTarget = { agentId: string } | { vendor: AgentVendor; baseUrl: string }

export interface ProxyTestResult {
  ok: boolean
  response?: TestAgentProxyResponse
  error?: string
}

export function useProxyTest() {
  const testing = ref(false)
  const result = ref<ProxyTestResult | null>(null)

  const test = async (proxy: AgentProxy, target: ProxyTarget) => {
    testing.value = true
    result.value = null
    try {
      result.value = { ok: true, response: await testAgentProxy(proxy, target) }
    } catch (e) {
      result.value = { ok: false, error: e instanceof Error ? e.message : String(e) }
    } finally {
      testing.value = false
    }
  }

  const clear = () => {
    result.value = null
  }

  return { testing, result, test, clear }
}
