// 悬浮窗里一个终端会话的连接：随视图挂上、卸载；节点先回放保留的输出，再收发实时输入输出。
// 断开时只报告，要不要重连由用户点。
import { onBeforeUnmount, ref } from 'vue'
import { attachTerminal } from '@/api/terminal'
import type { TerminalConnection } from '@/api/terminalSocket'
import type { TerminalSession } from '@/types/v1/terminal'

export type DockConnectionStatus = 'connecting' | 'connected' | 'disconnected'

export function useDockConnection(
  session: TerminalSession,
  handlers: { output: (text: string) => void; dropped: () => void },
) {
  const status = ref<DockConnectionStatus>('connecting')
  let conn: TerminalConnection | null = null

  /** 接上会话；cols、rows 是终端现在的尺寸 */
  const connect = (cols: number, rows: number) => {
    conn?.close()
    status.value = 'connecting'
    const c = attachTerminal(session, {
      onOpen: () => {
        status.value = 'connected'
      },
      onOutput: handlers.output,
      onClose: () => {
        conn = null
        status.value = 'disconnected'
        handlers.dropped()
      },
    })
    if (cols > 0 && rows > 0) c.resize(cols, rows)
    conn = c
  }

  const input = (data: string | Uint8Array) => conn?.input(data)
  const resize = (cols: number, rows: number) => conn?.resize(cols, rows)

  onBeforeUnmount(() => {
    conn?.close()
    conn = null
  })

  return { status, connect, input, resize }
}
