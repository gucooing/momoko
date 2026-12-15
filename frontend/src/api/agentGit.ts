// Agent 工作区的 Git 面板：会话（或项目）的工作目录所在的那一个仓库。路径相对仓库根目录。
import { getAs, postAs, postOnly } from '@/utils/protoRequest'
import { AgentFileRoot } from '@/types/v1/agent_file'
import {
  AgentGitCommitDetail,
  AgentGitDiff,
  AgentGitOutput,
  AgentGitStatus,
  ApplyAgentGitLinesRequest,
  CommitAgentGitRequest,
  CommitAgentGitResponse,
  type ListAgentGitLogRequest,
  ListAgentGitLogResponse,
  ListAgentGitRefsResponse,
  ListAgentGitStashesResponse,
  SyncAgentGitRequest,
  UpdateAgentGitFilesRequest,
  UpdateAgentGitRefRequest,
  UpdateAgentGitRemoteRequest,
  UpdateAgentGitStashRequest,
  WriteAgentGitMessageResponse,
  type AgentGitDiffSource,
  type AgentGitOperationAction,
  type AgentGitResetMode,
} from '@/types/v1/agent_git'

// GET 接口的查询参数里怎么写目录
const rootQuery = (root: AgentFileRoot) =>
  root.threadId ? { 'root.threadId': root.threadId } : { 'root.projectId': root.projectId }

// 推送、拉取、合并这类要联网或改很多文件的操作
const SLOW = { timeout: 180_000 }

export const getAgentGitStatus = (root: AgentFileRoot) =>
  getAs(AgentGitStatus, '/agent/git/status', { params: rootQuery(root) })

export const getAgentGitDiff = (root: AgentFileRoot, source: AgentGitDiffSource, path: string, origPath: string, ref: string) =>
  getAs(AgentGitDiff, '/agent/git/diff', { params: { ...rootQuery(root), source, path, origPath, ref } })

export const updateAgentGitFiles = (req: UpdateAgentGitFilesRequest) =>
  postOnly('/agent/git/files', UpdateAgentGitFilesRequest.toJSON(req))

export const applyAgentGitLines = (req: ApplyAgentGitLinesRequest) =>
  postOnly('/agent/git/lines', ApplyAgentGitLinesRequest.toJSON(req))

/** 提交，返回新的 HEAD */
export const commitAgentGit = async (req: CommitAgentGitRequest) =>
  (await postAs(CommitAgentGitResponse, '/agent/git/commit', CommitAgentGitRequest.toJSON(req), SLOW)).head

/** 让会话的 Agent 写提交说明 */
export const writeAgentGitMessage = async (threadId: string) =>
  (await postAs(WriteAgentGitMessageResponse, '/agent/git/message', { threadId }, SLOW)).message

export const resetAgentGit = (root: AgentFileRoot, target: string, mode: AgentGitResetMode) =>
  postOnly('/agent/git/reset', { root: AgentFileRoot.toJSON(root), target, mode })

export const listAgentGitRefs = (root: AgentFileRoot) =>
  getAs(ListAgentGitRefsResponse, '/agent/git/refs', { params: rootQuery(root) })

/** 分支、标签操作，返回 git 说的话 */
export const updateAgentGitRef = async (req: UpdateAgentGitRefRequest) =>
  (await postAs(AgentGitOutput, '/agent/git/ref', UpdateAgentGitRefRequest.toJSON(req), SLOW)).output

/** 获取、拉取、推送，返回 git 说的话 */
export const syncAgentGit = async (req: SyncAgentGitRequest) =>
  (await postAs(AgentGitOutput, '/agent/git/sync', SyncAgentGitRequest.toJSON(req), SLOW)).output

export const updateAgentGitRemote = (req: UpdateAgentGitRemoteRequest) =>
  postOnly('/agent/git/remote', UpdateAgentGitRemoteRequest.toJSON(req))

export const listAgentGitStashes = async (root: AgentFileRoot) =>
  (await getAs(ListAgentGitStashesResponse, '/agent/git/stashes', { params: rootQuery(root) })).stashes

/** 储藏操作，返回 git 说的话 */
export const updateAgentGitStash = async (req: UpdateAgentGitStashRequest) =>
  (await postAs(AgentGitOutput, '/agent/git/stash', UpdateAgentGitStashRequest.toJSON(req), SLOW)).output

/** 拣选、还原一个提交，或继续、跳过、中止进行中的操作；返回 git 说的话 */
export const runAgentGitOperation = async (root: AgentFileRoot, action: AgentGitOperationAction, commit: string) =>
  (await postAs(AgentGitOutput, '/agent/git/operation', { root: AgentFileRoot.toJSON(root), action, commit }, SLOW)).output

/** 历史：skip、limit 分页，ref 从哪看（空为 HEAD）、all 看全部分支、path 只看这个路径、keyword 搜说明 */
export const listAgentGitLog = (root: AgentFileRoot, query: Omit<ListAgentGitLogRequest, 'root'>) =>
  getAs(ListAgentGitLogResponse, '/agent/git/log', { params: { ...rootQuery(root), ...query } })

export const getAgentGitCommit = (root: AgentFileRoot, hash: string, stash: boolean) =>
  getAs(AgentGitCommitDetail, '/agent/git/commit', { params: { ...rootQuery(root), hash, stash } })

export const initAgentGitRepo = (root: AgentFileRoot) => postOnly('/agent/git/init', { root: AgentFileRoot.toJSON(root) })
