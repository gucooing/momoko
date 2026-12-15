// Agent 工作区的文件：会话的工作目录，或者还没有会话时选中的项目目录。路径相对这个目录。
import { getAs, postAs, postOnly } from '@/utils/protoRequest'
import { FileDownload, UploadInfo } from '@/types/v1/file'
import {
  AgentFileRoot,
  FindAgentFilesResponse,
  ListAgentFilesResponse,
  ReadAgentFileResponse,
  SaveAgentFileRequest,
  SaveAgentFileResponse,
  SearchAgentFilesResponse,
} from '@/types/v1/agent_file'

// GET 接口的查询参数里怎么写目录
const rootQuery = (root: AgentFileRoot): Record<string, string> => {
  if (root.threadId) return { 'root.threadId': root.threadId }
  if (root.projectId) return { 'root.projectId': root.projectId }
  return root.home ? { 'root.home': 'true' } : {}
}

const rootBody = (root: AgentFileRoot) => AgentFileRoot.toJSON(root)

export const listAgentFiles = async (root: AgentFileRoot, dir: string) =>
  (await getAs(ListAgentFilesResponse, '/agent/files', { params: { ...rootQuery(root), dir } })).entries

/** 读一个文本文件：相对路径按 root 算，绝对路径（消息、回复里提到的）直接读；不是文本、太大时不给内容 */
export const readAgentFile = (root: AgentFileRoot, path: string) =>
  getAs(ReadAgentFileResponse, '/agent/files/read', { params: { ...rootQuery(root), path } })

/** 保存；打开之后又被改过时（不强制）返回 conflict */
export const saveAgentFile = (req: SaveAgentFileRequest) =>
  postAs(SaveAgentFileResponse, '/agent/files/save', SaveAgentFileRequest.toJSON(req))

export const createAgentDir = (root: AgentFileRoot, path: string) =>
  postOnly('/agent/files/mkdir', { root: rootBody(root), path })

export const moveAgentFile = (root: AgentFileRoot, from: string, to: string) =>
  postOnly('/agent/files/move', { root: rootBody(root), from, to })

export const deleteAgentFiles = (root: AgentFileRoot, paths: string[]) =>
  postOnly('/agent/files/delete', { root: rootBody(root), paths })

/** 按文件名找 */
export const findAgentFiles = (root: AgentFileRoot, keyword: string) =>
  getAs(FindAgentFilesResponse, '/agent/files/find', { params: { ...rootQuery(root), keyword } })

/** 按内容搜 */
export const searchAgentFiles = (root: AgentFileRoot, query: string, caseSensitive: boolean) =>
  getAs(SearchAgentFilesResponse, '/agent/files/search', {
    params: { ...rootQuery(root), query, caseSensitive },
    timeout: 60_000,
  })

/** 给一个文件开下载，返回下载地址（文件管理的下载：分段、续传）；inline 时在页面里显示。路径同 readAgentFile */
export const createAgentFileDownload = async (root: AgentFileRoot, path: string, inline = false) =>
  (await postAs(FileDownload, '/agent/files/download', { root: rootBody(root), path, inline })).url

/** 开始上传消息的附件（分片上传的信息） */
export const createAgentUpload = (fileName: string, fileSize: number, hash: string) =>
  postAs(UploadInfo, '/agent/uploads', { fileName, fileSize, hash })
