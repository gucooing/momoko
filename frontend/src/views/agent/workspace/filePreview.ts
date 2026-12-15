// 工作区里的文件怎么看：消息、回复、工具、IDE 里的文件点开（工作区页面提供：图片、视频、音频用文件管理的媒体查看，
// 其余用文件管理的只读查看，Markdown、HTML 渲染出来）；文件的下载地址（文件管理的下载）、存到本机；回复里的链接是不是本机文件。
import { inject, onMounted, provide, ref, type InjectionKey } from 'vue'
import { createAgentFileDownload } from '@/api/agentFile'
import type { AgentFileRoot } from '@/types/v1/agent_file'
import { downloadFileFromUrl, getBaseName, resolveDownloadUrl } from '@/utils/file'

/** 要打开的文件：位置（绝对路径，或相对 root 的目录）和显示的名字 */
export interface PreviewFile {
  name: string
  path: string
}

export interface MessageFiles {
  /** 点开；相对路径按 root 算，不给时按当前会话的目录 */
  open: (file: PreviewFile, root?: AgentFileRoot) => void
  /** 当前会话的目录 */
  root: () => AgentFileRoot
}

const KEY: InjectionKey<MessageFiles> = Symbol('agentMessageFiles')

export const provideMessageFiles = (files: MessageFiles) => provide(KEY, files)

/** 不在工作区页面里（没人提供）时为 null：文件只显示名字，不能点 */
export const useMessageFiles = () => inject(KEY, null)

/** 文件的下载地址；inline 时在页面里显示 */
export const fileUrl = async (root: AgentFileRoot, path: string, inline: boolean) =>
  resolveDownloadUrl(await createAgentFileDownload(root, path, inline))

/** 在页面里显示的地址（缩略图）：组件建好时去要 */
export function useFileUrl(root: AgentFileRoot, path: string) {
  const url = ref('')
  const failed = ref(false)
  onMounted(async () => {
    try {
      url.value = await fileUrl(root, path, true)
    } catch {
      failed.value = true
    }
  })
  return { url, failed }
}

/** 下载到本机 */
export const saveFile = async (root: AgentFileRoot, path: string) => downloadFileFromUrl(await fileUrl(root, path, false), getBaseName(path))

/** 回复里链接的地址是不是本机文件（file:// 开头、盘符开头或者 / 开头的绝对路径）：是的话给出路径（去掉行号），不是为 null */
export const localPathOf = (href: string) => {
  let path: string
  if (/^file:\/\//i.test(href)) path = href.replace(/^file:\/\//i, '').replace(/^\/(?=[A-Za-z]:[\\/])/, '')
  else if (/^[A-Za-z]:[\\/]/.test(href) || /^\/(?!\/)/.test(href)) path = href
  else return null
  try {
    path = decodeURIComponent(path)
  } catch {
    // 不是编码过的，照原样
  }
  return path.replace(/#L\d+(-\d+)?$/, '').replace(/:\d+(:\d+)?$/, '')
}

/** Agent 记录里只有内容的图片（Claude Code 里贴的图）换成能直接显示的地址 */
export const dataUrl = (type: string, data: Uint8Array) => {
  let bin = ''
  for (let i = 0; i < data.length; i += 0x8000) bin += String.fromCharCode(...data.subarray(i, i + 0x8000))
  return `data:${type};base64,${btoa(bin)}`
}
