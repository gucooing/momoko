// 接入终端的 WebSocket：节点先回放保留的输出，之后收发实时的输入输出；改尺寸发一个 JSON 帧。
// 悬浮终端和 Agent 设置里的登录终端用的是同一种连接。

export interface TerminalHandlers {
  /** 连上了 */
  onOpen: () => void
  /** 终端的输出 */
  onOutput: (text: string) => void
  /** 连接断了（调用方自己 close 的不算） */
  onClose: () => void
}

export interface TerminalConnection {
  /** 键盘输入 */
  input: (data: string | Uint8Array) => void
  resize: (cols: number, rows: number) => void
  close: () => void
}

export const connectTerminal = (url: string, handlers: TerminalHandlers): TerminalConnection => {
  const socket = new WebSocket(url)
  let closed = false
  let size: { cols: number; rows: number } | null = null
  const sendSize = () => {
    if (size && socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type: 'resize', ...size }))
  }
  socket.onopen = () => {
    // 连上之前定下的尺寸在这里补发
    sendSize()
    handlers.onOpen()
  }
  socket.onmessage = (event) => {
    if (typeof event.data === 'string') handlers.onOutput(event.data)
  }
  socket.onclose = () => {
    if (!closed) handlers.onClose()
  }
  return {
    input: (data) => {
      if (socket.readyState === WebSocket.OPEN) socket.send(data)
    },
    resize: (cols, rows) => {
      size = { cols, rows }
      sendSize()
    },
    close: () => {
      closed = true
      socket.close()
    },
  }
}
