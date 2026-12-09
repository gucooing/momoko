// 蓝色星原 GM 页面共用：按当前语言的名称、时间格式、游标分页、操作结果的转换。
import dayjs from 'dayjs'
import { getCurrentLocale, i18n } from '@/locales'
import { azurNames, kindOf } from '@/games/azurpromilia/names'
import type { OperationOutcome, OperationRow } from '@/games/mgp'
import type { GmExecution } from '@/types/v1/game_gm'
import type { OperationData } from '@/types/v1/azurpromilia/types'

/** 按管理端当前语言显示的奖励与条目名称。 */
export const { kindName, rewardTypeName, itemName, rewardText, rewardsText, searchItems } = azurNames(getCurrentLocale)

/** 调整道具与货币时能扣除的种类：只有货币与普通道具（服务端规则）。 */
export const canTake = (type: number) => ['currency', 'common_item'].includes(kindOf(type))

/** Unix 毫秒 → 本地时间；0 为「—」。 */
export const fmtTime = (ms: number | undefined) => (ms ? dayjs(ms).format('YYYY-MM-DD HH:mm') : '—')

/** Unix 毫秒 → 日期时间输入框的值（datetime-local）。 */
export const toInput = (ms: number) => (ms ? dayjs(ms).format('YYYY-MM-DDTHH:mm') : '')
export const fromInput = (v: string) => (v ? dayjs(v).valueOf() : 0)

/** 逗号、空白或换行分隔的 pid。 */
export const parsePids = (text: string) => [...new Set(text.split(/[\s,，]+/).map((s) => s.trim()).filter((s) => /^\d+$/.test(s)))]

export const errorMessage = (e: unknown) => (e instanceof Error ? e.message : String(e))

/** 一条 GM 记录 → GM 页面通用的操作结果：道具变化按蓝色星原的规则换算（不计数的道具只显示增减），封禁、改名等列出要点。 */
export function outcomeOf(e: GmExecution): OperationOutcome {
  return {
    executionId: e.id,
    status: e.status,
    errorCode: e.errorCode || undefined,
    errorMessage: e.errorMessage || undefined,
    dryRun: e.dryRun,
    backupRef: e.backupRef || undefined,
    results: e.results.map((r): OperationRow => {
      const row: OperationRow = { pid: r.pid, name: r.name, status: r.status, code: r.code || undefined, message: r.message || undefined }
      const d = r.data ? (JSON.parse(r.data) as Partial<OperationData>) : undefined
      if (d?.changes?.length) {
        row.changes = d.changes.map((c) => ({
          kind: c.kind,
          resourceId: c.resourceId,
          before: c.counted ? Number(c.before) : 0,
          after: c.counted ? Number(c.after) : Number(c.delta),
        }))
      } else if (d) {
        const detail: Record<string, unknown> = {}
        if (d.kicked) detail.kicked = true
        if (d.reason || d.until) {
          detail.until = d.until ? fmtTime(Number(d.until)) : i18n.global.t('azurGm.common.permanent')
          if (d.reason) detail.reason = d.reason
        }
        if (d.removed) detail.removed = true
        if (d.name) detail.name = d.name
        if (d.enabled !== undefined) {
          detail.enabled = d.enabled
          detail.changed = !!d.changed
        }
        if (Object.keys(detail).length) row.detail = detail
      }
      return row
    }),
  }
}
