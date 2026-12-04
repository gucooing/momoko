// GM 操作的执行与结果（各游戏共用）：参数按操作表单的字段整理后经 runGmOperation 提交，GM 记录转为页面显示的结果。
import { runGmOperation } from '@/api/gameGm'
import type { Change, JSONSchema, OperationDef, OperationOptions, OperationOutcome, OperationRow } from '@/games/mgp'
import type { GmExecution } from '@/types/v1/game_gm'

/** 按表单字段的类型整理一个值：数字转为数字、文字去掉首尾空白、开关转为布尔。 */
const clean = (schema: JSONSchema | undefined, value: unknown): unknown => {
  if (value === undefined || value === null) return value
  switch (schema?.type) {
    case 'integer':
    case 'number':
      return value === '' ? undefined : Number(value) || 0
    case 'string':
      return typeof value === 'string' ? value.trim() : String(value)
    case 'boolean':
      return !!value
    case 'array':
      return Array.isArray(value) ? value.map((v) => clean(schema.items, v)) : value
    case 'object':
      if (typeof value !== 'object' || !schema.properties) return value
      return Object.fromEntries(Object.entries(value as Record<string, unknown>).map(([k, v]) => [k, clean(schema.properties?.[k], v)]))
  }
  return value
}

/** 操作表单的值 → 提交的参数。 */
export const operationParams = (op: OperationDef, values: Record<string, unknown>) => clean(op.params, values) as Record<string, unknown>

const parseData = (raw: string): object | undefined => {
  if (!raw) return undefined
  try {
    const v: unknown = JSON.parse(raw)
    return v && typeof v === 'object' ? v : undefined
  } catch {
    return undefined
  }
}

/** 一条 GM 记录 → 页面显示的结果：逐个对象的状态，结果里的 changes 单列，其余经 op.detail 转换；服务器操作的结果在 summary。 */
export const executionOutcome = (e: GmExecution, op?: OperationDef): OperationOutcome => {
  const out: OperationOutcome = {
    executionId: e.id,
    status: e.status,
    errorCode: e.errorCode || undefined,
    errorMessage: e.errorMessage || undefined,
    dryRun: e.dryRun,
    backupRef: e.backupRef || undefined,
    results: [],
  }
  if (e.targetKind === 'server') {
    out.summary = parseData(e.results[0]?.data || '')
    return out
  }
  out.results = e.results.map((r): OperationRow => {
    const row: OperationRow = { pid: r.pid, name: r.name, status: r.status, code: r.code || undefined, message: r.message || undefined }
    const data = parseData(r.data)
    if (data) {
      if ('changes' in data) row.changes = (data as { changes: Change[] }).changes
      else {
        const d = op?.detail ? op.detail(data) : data
        if (d !== undefined) row.detail = d
      }
    }
    return row
  })
  return out
}

/** 执行一个操作（作用于服务器的操作不带目标玩家），返回这条 GM 记录；页面用上下文的 outcomeOf 换成要显示的结果。 */
export const runOperation = (serverId: string, op: OperationDef, pids: string[], values: Record<string, unknown>, opt: OperationOptions) =>
  runGmOperation(serverId, op.id, {
    pids: op.target === 'server' ? [] : pids,
    params: operationParams(op, values),
    dryRun: opt.dryRun,
    summary: opt.summary,
  })

/** 作用于服务器的操作在游戏服务端的回复（试运行与成功时有）。 */
export const serverResult = <T>(e: GmExecution): T | undefined => parseData(e.results[0]?.data || '') as T | undefined

/** 操作没有执行成功时要显示的原因（失败的错误码与说明）；成功、部分成功与等待审批时为空。 */
export const executionError = (e: GmExecution) => (e.status === 'failed' || e.status === 'rejected' ? [e.errorCode, e.errorMessage].filter(Boolean).join(' ') : '')
