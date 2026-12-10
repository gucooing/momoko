// 开放空间 GM 标签里执行作用于服务器的操作（邮件、公告、功能开关、订单、活动……）：经 runGmOperation 执行并写 GM 记录，
// 返回游戏服务端的回复；没执行成功时给出原因。高风险与危险的操作先确认。
import { ref } from 'vue'
import { runGmOperation } from '@/api/gameGm'
import { i18n } from '@/locales'
import { Dialog } from '@/utils/dialog'
import type { OperationData } from '@/types/v1/overfield/types'
import { executionError } from '../runOperation'
import { useOverfieldContext } from './context'
import { errorMessage, resultOf } from './shared'

export function useServerOp() {
  const ctx = useOverfieldContext()
  /** 正在执行的操作 */
  const running = ref('')
  /** 上一次没有执行成功的原因 */
  const error = ref('')

  /** 执行一个操作；成功时返回游戏服务端的回复，失败时返回 undefined（原因在 error）。 */
  const run = async (command: string, params: Record<string, unknown>, summary: Record<string, string> = {}): Promise<Partial<OperationData> | undefined> => {
    running.value = command
    error.value = ''
    try {
      const e = await runGmOperation(ctx.serverId.value, command, { params, summary })
      const failed = executionError(e)
      if (failed) {
        error.value = failed
        return undefined
      }
      return resultOf(e)
    } catch (e) {
      error.value = errorMessage(e)
      return undefined
    } finally {
      running.value = ''
    }
  }

  /** 先确认再执行（确认框的内容为 message）；取消时不执行。 */
  const confirmRun = (command: string, message: string, params: Record<string, unknown>, summary: Record<string, string> = {}) =>
    new Promise<Partial<OperationData> | undefined>((resolve) => {
      Dialog.confirm({
        title: ctx.commandTitle(command, ctx.operation(command)?.title || command),
        content: message,
        confirmText: i18n.global.t('ofGm.common.run'),
        onConfirm: async () => resolve(await run(command, params, summary)),
        onClose: () => resolve(undefined),
      }).catch(() => undefined)
    })

  return { running, error, run, confirmRun }
}
