// 节点上保持运行的终端会话：打开、列出、结束、无连接超时，以及接入一个会话。
import { getAs, postAs, postOnly, putAs } from '@/utils/protoRequest'
import { buildBackendWebSocketUrl } from '@/utils/websocket'
import { connectTerminal, type TerminalConnection, type TerminalHandlers } from '@/api/terminalSocket'
import {
  ListTerminalShellsResponse,
  ListTerminalsResponse,
  TerminalKind,
  TerminalSession,
  TerminalSettings,
} from '@/types/v1/terminal'

export const listTerminals = async () => (await getAs(ListTerminalsResponse, '/terminal/sessions')).sessions

/** 节点上现在能开的本机终端（几种 shell，服务器按现在的环境找），默认的在最前 */
export const listTerminalShells = async () => (await getAs(ListTerminalShellsResponse, '/terminal/shells')).shells

/** 在 cwd（空为主目录）打开 shell 这种本机终端（空为默认的） */
export const openShellTerminal = (cwd: string, shell = '') => postAs(TerminalSession, '/terminal/shell', { cwd, shell })

export const openSshTerminal = (hostId: string) => postAs(TerminalSession, '/terminal/ssh', { hostId })

export const closeTerminal = (id: string) => postOnly(`/terminal/sessions/${encodeURIComponent(id)}/close`, {})

export const getTerminalSettings = () => getAs(TerminalSettings, '/terminal/settings')

export const updateTerminalSettings = (settings: TerminalSettings) =>
  putAs(TerminalSettings, '/terminal/settings', TerminalSettings.toJSON(settings))

const attachPath: Record<TerminalKind, string> = {
  [TerminalKind.TERMINAL_KIND_SHELL]: '/api/v1/terminal/shell/attach',
  [TerminalKind.TERMINAL_KIND_SSH]: '/api/v1/terminal/ssh/attach',
  [TerminalKind.TERMINAL_KIND_UNSPECIFIED]: '',
  [TerminalKind.UNRECOGNIZED]: '',
}

/** 接入一个终端会话：先收到回放的输出，再收发实时输入输出 */
export const attachTerminal = (session: TerminalSession, handlers: TerminalHandlers): TerminalConnection => {
  const path = attachPath[session.kind]
  if (!path) throw new Error(`unknown terminal kind ${session.kind}`)
  return connectTerminal(buildBackendWebSocketUrl(path, (url) => url.searchParams.set('id', session.id)), handlers)
}
