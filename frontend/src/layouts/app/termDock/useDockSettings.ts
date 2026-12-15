// 悬浮窗设置面板里的节点设置：终端会话没有连接后保留多久（对这台节点上的全部会话生效）。
import { onMounted, ref } from 'vue'
import { getTerminalSettings, updateTerminalSettings } from '@/api/terminal'

export const IDLE_MIN = 1
export const IDLE_MAX = 1440

export function useDockSettings() {
  const idleMinutes = ref(0)
  const loaded = ref(false)
  const saving = ref(false)

  onMounted(async () => {
    idleMinutes.value = (await getTerminalSettings()).idleMinutes
    loaded.value = true
  })

  /** 改无连接超时；不在范围内的不提交，返回保存后的值 */
  const saveIdle = async (minutes: number) => {
    if (!Number.isInteger(minutes) || minutes < IDLE_MIN || minutes > IDLE_MAX) return idleMinutes.value
    saving.value = true
    try {
      idleMinutes.value = (await updateTerminalSettings({ idleMinutes: minutes })).idleMinutes
    } finally {
      saving.value = false
    }
    return idleMinutes.value
  }

  return { idleMinutes, loaded, saving, saveIdle }
}
