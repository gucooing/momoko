// 工具调用按什么样子显示：命令里 Agent 自己拆成的几步（Codex 的 commandActions）都是读文件的，当成读文件；都是搜索的，
// 当成搜索；都是列目录的，当成列目录；其它照命令显示（用拆好的几步，没有时用完整命令）。工具行和过程分组的概要都用它。
import { AgentToolKind, type AgentToolCall } from '@/types/v1/agent'

export type ShownKind = AgentToolKind | 'list'

const onlyType = (tool: AgentToolCall, type: string) => tool.actions.length > 0 && tool.actions.every((a) => a.type === type)

/** 显示成哪一种 */
export const shownKind = (tool: AgentToolCall): ShownKind => {
  if (tool.kind !== AgentToolKind.AGENT_TOOL_KIND_COMMAND) return tool.kind
  if (onlyType(tool, 'read')) return AgentToolKind.AGENT_TOOL_KIND_READ
  if (onlyType(tool, 'search')) return AgentToolKind.AGENT_TOOL_KIND_SEARCH
  if (onlyType(tool, 'listFiles')) return 'list'
  return tool.kind
}

/** 涉及的文件：工具报的，加上拆好的几步里的 */
export const shownPaths = (tool: AgentToolCall) => [...tool.paths, ...tool.actions.flatMap((a) => (a.path ? [a.path] : []))]

/** 命令显示成什么：拆好的几步，没有时完整命令 */
export const shownCommand = (tool: AgentToolCall) =>
  tool.actions.length ? tool.actions.map((a) => a.command).join('; ') : tool.command
