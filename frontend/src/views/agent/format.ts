// Agent 两个页面共用的显示格式（时间、时长、用了多少的颜色档、各家的图标），和模式（AgentModeChoice）怎么套到选项上。
import { translate } from '@/locales'
import {
  AgentAdapter,
  AgentApprovalPolicy,
  AgentApprovalsReviewer,
  AgentPermissionMode,
  AgentSandboxMode,
  AgentVendor,
  type AgentModeChoice,
  type AgentOptions,
} from '@/types/v1/agent_setting'

const pad = (n: number) => String(n).padStart(2, '0')

/** 今天的显示「14:20」，今年的「12 月 15 日 09:00」，更早的带年份 */
export const formatTime = (d: Date | undefined) => {
  if (!d) return ''
  const now = new Date()
  const hm = `${pad(d.getHours())}:${pad(d.getMinutes())}`
  if (d.toDateString() === now.toDateString()) return hm
  if (d.getFullYear() === now.getFullYear())
    return translate('agentCommon.monthDay', { m: d.getMonth() + 1, d: d.getDate(), time: hm })
  return translate('agentCommon.fullDate', {
    y: d.getFullYear(),
    m: d.getMonth() + 1,
    d: d.getDate(),
    time: hm,
  })
}

/** 「刚刚」「5 分钟前」「3 小时前」，再早的给时间 */
export const formatAgo = (d: Date | undefined) => {
  if (!d) return ''
  const sec = Math.max(0, (Date.now() - d.getTime()) / 1000)
  if (sec < 60) return translate('agentCommon.justNow')
  if (sec < 3600) return translate('agentCommon.minutesAgo', { n: Math.floor(sec / 60) })
  if (sec < 86400) return translate('agentCommon.hoursAgo', { n: Math.floor(sec / 3600) })
  return formatTime(d)
}

/** 毫秒 → 「1.2 秒」「3 分 5 秒」 */
export const formatDuration = (ms: number) => {
  if (ms < 1000) return translate('agentCommon.ms', { n: ms })
  const s = ms / 1000
  if (s < 60) return translate('agentCommon.seconds', { n: s.toFixed(1) })
  return translate('agentCommon.minutes', { m: Math.floor(s / 60), s: Math.round(s % 60) })
}

/** 用了多少的颜色档：75% 起提醒，90% 起告急 */
export const usageTone = (percent: number) => (percent >= 90 ? 'bad' : percent >= 75 ? 'warn' : 'ok')

// —— 模式：Agent 给的每种模式设了选项里的几个字段（权限模式，或者沙箱、批准策略、由谁批准） ——
const MODE_FIELDS = ['permissionMode', 'sandbox', 'approval', 'approvalsReviewer'] as const
const NO_MODE: Pick<AgentOptions, (typeof MODE_FIELDS)[number]> = {
  permissionMode: AgentPermissionMode.AGENT_PERMISSION_MODE_UNSPECIFIED,
  sandbox: AgentSandboxMode.AGENT_SANDBOX_MODE_UNSPECIFIED,
  approval: AgentApprovalPolicy.AGENT_APPROVAL_POLICY_UNSPECIFIED,
  approvalsReviewer: AgentApprovalsReviewer.AGENT_APPROVALS_REVIEWER_UNSPECIFIED,
}
const setIn = (m: AgentModeChoice) => MODE_FIELDS.filter((k) => m.options && m.options[k] !== NO_MODE[k])

/** 选项是不是这种模式：模式设了的字段都一样 */
export const isMode = (m: AgentModeChoice, o: AgentOptions) => {
  const keys = setIn(m)
  return keys.length > 0 && keys.every((k) => o[k] === m.options?.[k])
}

/** 换成这种模式：模式相关的字段换成它的，别的选项不动 */
export const withMode = (o: AgentOptions, m: AgentModeChoice): AgentOptions => {
  const next = { ...o, ...NO_MODE }
  for (const k of setIn(m)) Object.assign(next, { [k]: m.options?.[k] })
  return next
}

/** 不指定模式（跟着 Agent 自己的设置） */
export const withoutMode = (o: AgentOptions): AgentOptions => ({ ...o, ...NO_MODE })

// 模式的图标：Codex 那三种照 Codex 桌面版，Claude Code 的照它各自的意思；ACP Agent 报的用圆点
const MODE_ICONS: Record<string, string> = {
  askApproval: 'i-lucide-hand',
  autoReview: 'i-lucide-shield-check',
  fullAccess: 'i-lucide-circle-alert',
  auto: 'i-lucide-sparkles',
  default: 'i-lucide-hand',
  acceptEdits: 'i-lucide-file-pen-line',
  plan: 'i-lucide-list-checks',
  bypassPermissions: 'i-lucide-circle-alert',
}
export const modeIcon = (id: string) => MODE_ICONS[id] ?? 'i-lucide-circle-dot'

// 各家的图标：单色、跟着文字颜色，深色浅色主题都看得清。图标集的名字不能带横杠（i-集合-图标 在第一个横杠处拆开）
const ADAPTER_ICONS: Partial<Record<AgentAdapter, string>> = {
  [AgentAdapter.AGENT_ADAPTER_CLAUDE_CODE]: 'i-ri-claude-fill',
  [AgentAdapter.AGENT_ADAPTER_CODEX]: 'i-thesvg-codex-openai',
}
const VENDOR_ICONS: Partial<Record<AgentVendor, string>> = {
  [AgentVendor.AGENT_VENDOR_ANTHROPIC]: 'i-ri-anthropic-fill',
  [AgentVendor.AGENT_VENDOR_OPENAI]: 'i-ri-openai-fill',
  [AgentVendor.AGENT_VENDOR_DEEPSEEK]: 'i-ri-deepseek-fill',
}

/** 接法的图标；通用的 ACP 用机器人 */
export const adapterIcon = (adapter: AgentAdapter) => ADAPTER_ICONS[adapter] ?? 'i-lucide-bot'

/** 第三方接口类型的图标 */
export const vendorIcon = (vendor: AgentVendor) => VENDOR_ICONS[vendor] ?? 'i-lucide-plug'
