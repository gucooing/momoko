// 一个 SSH 标签的连接：在节点上开一个 SSH 终端会话并接上；断开、离开页面时结束这个会话。
import { onBeforeUnmount, ref } from 'vue'
import { attachTerminal, closeTerminal, openSshTerminal } from '@/api/terminal'
import type { TerminalConnection } from '@/api/terminalSocket'
import type { ConsoleSocketStatus } from '@/stores/instance/types'
import type { TerminalSession } from '@/types/v1/terminal'

export function useSshConnection(
  hostId: string,
  handlers: { output: (text: string) => void; closed: () => void },
) {
  const status = ref<ConsoleSocketStatus>('disconnected')
  /** 连上的时刻（毫秒，没连上为 0） */
  const startedAt = ref(0)
  let session: TerminalSession | null = null
  let conn: TerminalConnection | null = null

  const end = () => {
    conn?.close()
    conn = null
    startedAt.value = 0
    if (session) void closeTerminal(session.id)
    session = null
  }

  /** 开会话并接上；cols、rows 是终端现在的尺寸 */
  const connect = async (cols: number, rows: number) => {
    end()
    status.value = 'connecting'
    try {
      session = await openSshTerminal(hostId)
    } catch {
      status.value = 'error'
      return
    }
    const c = attachTerminal(session, {
      onOpen: () => {
        status.value = 'connected'
        startedAt.value = Date.now()
      },
      onOutput: handlers.output,
      onClose: () => {
        conn = null
        startedAt.value = 0
        status.value = 'disconnected'
        handlers.closed()
      },
    })
    if (cols > 0 && rows > 0) c.resize(cols, rows)
    conn = c
  }

  const disconnect = () => {
    const live = conn !== null
    end()
    status.value = 'disconnected'
    return live
  }

  const input = (data: string | Uint8Array) => conn?.input(data)
  const resize = (cols: number, rows: number) => conn?.resize(cols, rows)
  const connected = () => status.value === 'connected'

  onBeforeUnmount(end)

  return { status, startedAt, connect, disconnect, input, resize, connected }
}
