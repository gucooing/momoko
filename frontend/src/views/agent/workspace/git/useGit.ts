// Git 面板的数据：工作目录所在的那一个仓库的状态、某个文件的改动、分支和远程、储藏、历史；
// 暂存、提交、切分支、同步这些操作做完都重读状态。没提交的提交说明放在页面的草稿里（见 useDrafts）。
import { ref } from 'vue'
import { useDrafts } from '../useDrafts'
import {
  commitAgentGit,
  getAgentGitCommit,
  getAgentGitDiff,
  getAgentGitStatus,
  initAgentGitRepo,
  listAgentGitLog,
  listAgentGitRefs,
  listAgentGitStashes,
  runAgentGitOperation,
  syncAgentGit,
  updateAgentGitFiles,
  updateAgentGitRef,
  updateAgentGitStash,
  writeAgentGitMessage,
} from '@/api/agentGit'
import type { AgentFileRoot } from '@/types/v1/agent_file'
import {
  AgentGitDiffSource,
  AgentGitFilesAction,
  AgentGitOperationAction,
  AgentGitPullMode,
  AgentGitRefAction,
  AgentGitStashAction,
  AgentGitSyncAction,
  type AgentGitCommit,
  type AgentGitCommitDetail,
  type AgentGitDiff,
  type AgentGitStash,
  type AgentGitStatus,
  type ListAgentGitRefsResponse,
} from '@/types/v1/agent_git'

const LOG_PAGE = 50

export function useGit(root: AgentFileRoot) {
  const status = ref<AgentGitStatus | null>(null)
  const loading = ref(false)
  const busy = ref('')
  const message = useDrafts().messageOf(root)
  const refs = ref<ListAgentGitRefsResponse | null>(null)
  const stashes = ref<AgentGitStash[]>([])
  const log = ref<AgentGitCommit[]>([])
  const logMore = ref(false)

  const refresh = async () => {
    loading.value = true
    try {
      status.value = await getAgentGitStatus(root)
    } finally {
      loading.value = false
    }
  }

  /** 做一件事，做完重读状态；返回 git 说的话 */
  const run = async <T>(name: string, task: () => Promise<T>) => {
    busy.value = name
    try {
      return await task()
    } finally {
      busy.value = ''
      await refresh()
    }
  }

  const diff = (path: string, origPath: string, source: AgentGitDiffSource, ref = ''): Promise<AgentGitDiff> =>
    getAgentGitDiff(root, source, path, origPath, ref)

  const files = (action: AgentGitFilesAction, paths: string[], all = false) =>
    run('files', () => updateAgentGitFiles({ root, action, paths, all }))

  const commit = (amend: boolean, all: boolean) =>
    run('commit', async () => {
      const head = await commitAgentGit({ root, message: message.value, amend, all, noVerify: false, signoff: false })
      message.value = ''
      return head
    })

  const setMessage = (value: string) => {
    message.value = value
  }

  /** 让会话的 Agent 写提交说明（只有会话里能用） */
  const writeMessage = async () => {
    if (!root.threadId) return
    busy.value = 'message'
    try {
      message.value = await writeAgentGitMessage(root.threadId)
    } finally {
      busy.value = ''
    }
  }

  const loadRefs = async () => {
    refs.value = await listAgentGitRefs(root)
  }

  const ref_ = (action: AgentGitRefAction, name: string, extra: { newName?: string; from?: string; checkout?: boolean; force?: boolean; message?: string; remote?: string } = {}) =>
    run('ref', () =>
      updateAgentGitRef({
        root,
        action,
        name,
        newName: extra.newName ?? '',
        from: extra.from ?? '',
        checkout: extra.checkout ?? false,
        force: extra.force ?? false,
        message: extra.message ?? '',
        remote: extra.remote ?? '',
      }),
    )

  const sync = (action: AgentGitSyncAction, remote = '', pullMode = AgentGitPullMode.AGENT_GIT_PULL_MODE_UNSPECIFIED, force = false) =>
    run('sync', () => syncAgentGit({ root, action, remote, pullMode, force, tags: false }))

  const operation = (action: AgentGitOperationAction, commitHash = '') =>
    run('operation', () => runAgentGitOperation(root, action, commitHash))

  const loadStashes = async () => {
    stashes.value = await listAgentGitStashes(root)
  }

  const stash = async (action: AgentGitStashAction, hash = '', msg = '') => {
    const out = await run('stash', () =>
      updateAgentGitStash({ root, action, hash, message: msg, untracked: true, staged: false, paths: [], index: false }),
    )
    await loadStashes()
    return out
  }

  const loadLog = async (reset: boolean) => {
    const page = await listAgentGitLog(root, { skip: reset ? 0 : log.value.length, limit: LOG_PAGE, ref: '', all: false, path: '', keyword: '' })
    log.value = reset ? page.commits : [...log.value, ...page.commits]
    logMore.value = page.more
  }

  const commitDetail = (hash: string, stashEntry = false): Promise<AgentGitCommitDetail> => getAgentGitCommit(root, hash, stashEntry)

  const init = () => run('init', () => initAgentGitRepo(root))

  return {
    status,
    loading,
    busy,
    message,
    refs,
    stashes,
    log,
    logMore,
    refresh,
    diff,
    files,
    commit,
    setMessage,
    writeMessage,
    loadRefs,
    ref: ref_,
    sync,
    operation,
    loadStashes,
    stash,
    loadLog,
    commitDetail,
    init,
  }
}

export type GitState = ReturnType<typeof useGit>
