// 应用控制台这一页的终端会话：一个应用一条连接，页面创建时连上、卸载时断开；再进来重新连，后端会重放最近的输出。
// 页面切到「文件」「配置」标签时连接还在（它属于页面），终端画面回到「控制台」时按连接收到的输出重画。
import { onBeforeUnmount } from 'vue'
import {
  deleteInstanceLogRequest,
  getInstanceInfoRequest,
  restartInstanceRequest,
  startInstanceRequest,
  stopInstanceRequest,
} from '@/api/instance'
import type { ConsoleFeatureItem } from '@/stores/instance/types'
import { InstanceStatus } from '@/types/v1/instance'
import { translate } from '@/locales'
import { createConsoleSession } from './consoleSession'

const FEATURE_ITEMS: ConsoleFeatureItem[] = [
  {
    key: 'file-manager',
    titleKey: 'instance.fileManagerTitle',
    descriptionKey: 'instance.fileManagerDescription',
    icon: 'HOutline:FolderIcon',
  },
  {
    key: 'event-task',
    titleKey: 'instance.eventTaskTitle',
    descriptionKey: 'instance.eventTaskDescription',
    icon: 'HOutline:ClockIcon',
  },
  {
    key: 'terminal-setting',
    titleKey: 'instance.consoleSettingTitle',
    descriptionKey: 'instance.consoleSettingDescription',
    icon: 'HOutline:AdjustmentsHorizontalIcon',
  },
  {
    key: 'instance-setting',
    titleKey: 'instance.instanceSettingTitle',
    descriptionKey: 'instance.instanceSettingDescription',
    icon: 'HOutline:SquaresPlusIcon',
  },
]

export const useInstanceConsole = (instanceId: string) => {
  const session = createConsoleSession({
    entityLabel: translate('instance.instanceEntity'),
    loadTargetLabel: translate('instance.instanceConsole'),
    featureItems: FEATURE_ITEMS,
    contextIdLabel: translate('instance.contextInstanceId'),
    getContextId: () => instanceId,
    extendSocketUrl: (url) => {
      if (instanceId) url.searchParams.set('instanceID', instanceId)
    },
    getInfo: async () => {
      const { data } = await getInstanceInfoRequest({ id: instanceId })
      return data.info
    },
  })
  onBeforeUnmount(session.dispose)

  const { terminalInfo, socketStatus, isBusy, pendingAction } = session
  const status = () => terminalInfo.value?.status

  /** 连上（重新连接也是它：重建会话，后端重放最近的输出） */
  const connect = () => session.initializeSession()

  const refreshCurrentInfo = () => session.refreshInfo({ silent: true, refreshOutput: false })

  const start = async () => {
    if (status() === InstanceStatus.INSTANCE_STATUS_RUNNING || pendingAction.value) return
    await session.runAction('start', () => startInstanceRequest({ id: instanceId }))
  }

  const stop = async (force = false) => {
    const s = status()
    if (s === InstanceStatus.INSTANCE_STATUS_STOPPED || s === InstanceStatus.INSTANCE_STATUS_UNSPECIFIED || pendingAction.value) {
      return
    }
    await session.runAction('stop', () => stopInstanceRequest({ id: instanceId, force }))
  }

  /** 运行中就停止，否则启动 */
  const togglePower = () => (status() === InstanceStatus.INSTANCE_STATUS_RUNNING ? stop() : start())

  const restartTerminal = async (force = false) => {
    if (pendingAction.value) return
    await session.runAction('restart', () => restartInstanceRequest({ id: instanceId, force }))
  }

  /** 清屏：清后端日志和连接收到的输出 */
  const clearScreen = async () => {
    if (!instanceId) return
    await deleteInstanceLogRequest({ id: instanceId })
    session.clearScreen()
    feedback.success(translate('instance.consoleCleared'))
  }

  return {
    terminalInfo,
    socketStatus,
    isBusy,
    connect,
    refreshCurrentInfo,
    togglePower,
    restartTerminal,
    forceStopConsole: () => stop(true),
    forceRestartTerminal: () => restartTerminal(true),
    clearScreen,
    sendRaw: session.sendRaw,
    sendResize: session.sendResize,
    subscribeOutput: session.onOutput,
    getOutputBuffer: session.getBuffer,
  }
}
