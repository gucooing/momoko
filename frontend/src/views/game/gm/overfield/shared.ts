// 开放空间 GM 页面共用：时间格式、输入框换算、限制与功能的名称、订单状态，以及 GM 记录的结果怎样显示。
import dayjs from 'dayjs'
import { i18n } from '@/locales'
import type { OperationOutcome, OperationRow } from '@/games/mgp'
import type { GmExecution } from '@/types/v1/game_gm'
import type { OperationData } from '@/types/v1/overfield/types'

const t = (key: string, params: Record<string, unknown> = {}) => i18n.global.t(key, params)

/** Unix 毫秒 → 本地时间；0 为「—」。 */
export const fmtTime = (ms: number | undefined) => (ms ? dayjs(ms).format('YYYY-MM-DD HH:mm') : '—')

/** Unix 毫秒 ↔ 日期时间输入框的值（datetime-local，本地时间）；空为 0。 */
export const toInput = (ms: number) => (ms ? dayjs(ms).format('YYYY-MM-DDTHH:mm') : '')
export const fromInput = (v: string) => (v ? dayjs(v).valueOf() : 0)

/** 逗号、空白或换行分隔的玩家 ID（去重）。 */
export const parsePids = (text: string) => [...new Set(text.split(/[\s,，]+/).map((s) => s.trim()).filter((s) => /^\d+$/.test(s)))]

/** 逗号、空白或换行分隔的正整数（去重）。 */
export const parseIds = (text: string) => [...new Set(text.split(/[\s,，]+/).map((s) => Number(s.trim())).filter((n) => Number.isInteger(n) && n > 0))]

export const errorMessage = (e: unknown) => (e instanceof Error ? e.message : String(e))

/** 限制的种类（Forbidden.type 0–5）。 */
export const FORBID_TYPES = ['mute', 'noSearch', 'noAdd', 'silent', 'noAbyss', 'noDrill'] as const
export const forbidName = (type: number) => (FORBID_TYPES[type] ? t(`ofGm.forbid.${FORBID_TYPES[type]}`) : t('ofGm.forbid.other', { n: type }))

/** 可以关闭的功能（ClosedModule.module 1–8）；1 卡池、2 活动按 ID 关闭。 */
export const MODULES = [1, 2, 3, 4, 5, 6, 7, 8] as const
const MODULE_KEYS = ['', 'gacha', 'activity', 'multiplayer', 'home', 'photo', 'chat', 'rename', 'sign']
export const moduleName = (m: number) => (MODULE_KEYS[m] ? t(`ofGm.modules.names.${MODULE_KEYS[m]}`) : t('ofGm.modules.names.other', { n: m }))
export const moduleById = (m: number) => m === 1 || m === 2

/** 付费订单的状态。 */
export const ORDER_STATUS = ['created', 'paid', 'delivered', 'closed', 'refunded'] as const
export const orderStatusName = (s: string) => ((ORDER_STATUS as readonly string[]).includes(s) ? t(`ofGm.order.status.${s}`) : s || '—')
export const orderStatusVariant = (s: string): 'success' | 'warning' | 'primary' | 'error' | 'neutral' =>
  s === 'delivered' ? 'success' : s === 'created' ? 'warning' : s === 'paid' ? 'primary' : s === 'refunded' ? 'error' : 'neutral'

/** 操作结果里要显示的内容（键为当前语言的说明，GM 记录与执行结果里原样显示）；没有可显示的内容时为 undefined。 */
const resultDetail = (d: Partial<OperationData>): Record<string, unknown> | undefined => {
  const out: Record<string, unknown> = {}
  const put = (key: string, value: unknown) => (out[t(`ofGm.result.${key}`)] = value)
  if (d.globalId) put('globalId', d.globalId)
  if (d.itemKinds !== undefined) put('itemKinds', d.itemKinds || t('ofGm.result.itemKindsNone'))
  if (d.sent) put('sent', d.sent)
  if (d.failed?.length) put('failed', d.failed.map((f) => `${f.pid} ${f.error}`).join('；'))
  if (d.codes?.length) put('codes', d.codes.length > 10 ? `${d.codes.slice(0, 10).join(', ')} … (${d.codes.length})` : d.codes.join(', '))
  if (d.code) put('code', d.code)
  if (d.id) put('id', d.id)
  if (d.text) put('text', d.text)
  if (d.order) put('order', `${d.order.orderId} · ${orderStatusName(d.order.status)}`)
  if (d.winners?.length) put('winners', d.winners.map((w) => `${w.pid}（${w.code}）`).join('、'))
  if (d.module) put('module', moduleName(d.module))
  if (d.ids?.length) put('ids', d.ids.join(', '))
  if (d.pass !== undefined) put('pass', d.pass ? t('ofGm.result.passYes') : t('ofGm.result.passNo'))
  if (d.progress) put('progress', d.progress)
  return Object.keys(out).length ? out : undefined
}

const parse = (raw: string): Partial<OperationData> | undefined => {
  if (!raw) return undefined
  try {
    return JSON.parse(raw) as Partial<OperationData>
  } catch {
    return undefined
  }
}

/** 一条 GM 记录 → GM 页面通用的操作结果：游戏服务端的回复换成看得懂的要点（作用的玩家与试运行标记不重复显示）。 */
export function outcomeOf(e: GmExecution): OperationOutcome {
  const out: OperationOutcome = {
    executionId: e.id,
    status: e.status,
    errorCode: e.errorCode || undefined,
    errorMessage: e.errorMessage || undefined,
    dryRun: e.dryRun,
    results: [],
  }
  if (e.targetKind === 'server') {
    const d = parse(e.results[0]?.data || '')
    out.summary = d ? resultDetail(d) : undefined
    return out
  }
  out.results = e.results.map((r): OperationRow => {
    const row: OperationRow = { pid: r.pid, name: r.name, status: r.status, code: r.code || undefined, message: r.message || undefined }
    const d = parse(r.data)
    const detail = d ? resultDetail(d) : undefined
    if (detail) row.detail = detail
    return row
  })
  return out
}

/** 作用于服务器的操作在游戏服务端的回复（试运行与成功时有）。 */
export const resultOf = (e: GmExecution): Partial<OperationData> => parse(e.results[0]?.data || '') || {}
