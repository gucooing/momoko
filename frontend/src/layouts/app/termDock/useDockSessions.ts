// 悬浮终端的会话（外壳共用：顶栏按钮显示有几个，窗口里列成标签）。会话在当前节点上：第一次用时读取，
// 换节点、打开窗口、别的页面开了终端切过来时重读；打开、结束都直接改节点上的会话。
import { effectScope, ref, watch } from 'vue'
import { closeTerminal, listTerminals, openShellTerminal, openSshTerminal } from '@/api/terminal'
import type { TerminalSession } from '@/types/v1/terminal'
import { dock } from './state'

const sessions = ref<TerminalSession[]>([])
const loaded = ref(false)

const load = async () => {
  sessions.value = await listTerminals()
  loaded.value = true
}

/** 在主目录打开 shell 这种本机终端，返回新会话 */
const openShell = async (shell: string) => {
  const session = await openShellTerminal('', shell)
  sessions.value = [...sessions.value, session]
  return session
}

/** 连接一台 SSH 主机，返回新会话 */
const openSsh = async (hostId: string) => {
  const session = await openSshTerminal(hostId)
  sessions.value = [...sessions.value, session]
  return session
}

/** 结束一个会话；已经自己结束的，按节点上现在的列表更新 */
const close = async (id: string) => {
  try {
    await closeTerminal(id)
  } finally {
    await load()
  }
}

/** 关窗口：结束全部会话 */
const closeAll = async () => {
  await Promise.allSettled(sessions.value.map((s) => closeTerminal(s.id)))
  sessions.value = []
}

let started = false

/** 第一次用时读列表，之后换节点、切到列表里还没有的会话时重读（跟着外壳，不随哪个组件卸载而停） */
const start = () => {
  if (started) return
  started = true
  const nodeStore = useNodeStore()
  effectScope(true).run(() => {
    watch(() => nodeStore.nodeId, load, { immediate: true })
    watch(
      () => dock.active,
      (id) => {
        if (id && loaded.value && !sessions.value.some((s) => s.id === id)) void load()
      },
    )
  })
}

export function useDockSessions() {
  start()
  return { sessions, loaded, load, openShell, openSsh, close, closeAll }
}
