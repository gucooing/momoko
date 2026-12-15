// IDE 的文件：文件树一层一层读（点开目录才读它，或者展开到打开的文件），带 Git 改动标记，新建、改名、删除后重读那一层；
// 搜索按内容搜（字面匹配）、按文件名找（打开文件用）。
import { reactive, ref } from 'vue'
import {
  createAgentDir,
  deleteAgentFiles,
  findAgentFiles,
  listAgentFiles,
  moveAgentFile,
  saveAgentFile,
  searchAgentFiles,
} from '@/api/agentFile'
import type { AgentFileEntry, AgentFileRoot, AgentSearchHit } from '@/types/v1/agent_file'

export function useFileTree(root: AgentFileRoot) {
  /** 每个读过的目录（'' 为根）的内容 */
  const dirs = reactive(new Map<string, AgentFileEntry[]>())
  const open = reactive(new Set<string>())
  const loading = ref(false)

  const readDir = async (dir: string) => {
    dirs.set(dir, await listAgentFiles(root, dir))
  }

  const loadRoot = async () => {
    loading.value = true
    try {
      await readDir('')
    } finally {
      loading.value = false
    }
  }

  const toggle = async (dir: string) => {
    if (open.has(dir)) {
      open.delete(dir)
      return
    }
    open.add(dir)
    if (!dirs.has(dir)) await readDir(dir)
  }

  /** 展开到这个文件（相对路径）：上面每一层目录都打开，没读过的读出来 */
  const reveal = async (path: string) => {
    const parts = path.split('/')
    for (let i = 1; i < parts.length; i++) {
      const dir = parts.slice(0, i).join('/')
      open.add(dir)
      if (!dirs.has(dir)) await readDir(dir)
    }
  }

  /** 重读读过的全部目录（Agent 改了文件之后） */
  const refresh = async () => {
    await Promise.all([...dirs.keys()].map(readDir))
  }

  const parentOf = (path: string) => (path.includes('/') ? path.slice(0, path.lastIndexOf('/')) : '')

  const createFile = async (path: string) => {
    await saveAgentFile({ root, path, content: '', create: true, baseModTime: 0, force: false })
    await readDir(parentOf(path))
  }

  const createDir = async (path: string) => {
    await createAgentDir(root, path)
    await readDir(parentOf(path))
  }

  const rename = async (from: string, to: string) => {
    await moveAgentFile(root, from, to)
    await Promise.all([readDir(parentOf(from)), readDir(parentOf(to))])
  }

  const remove = async (path: string) => {
    await deleteAgentFiles(root, [path])
    dirs.delete(path)
    open.delete(path)
    await readDir(parentOf(path))
  }

  return { dirs, open, loading, loadRoot, toggle, reveal, refresh, createFile, createDir, rename, remove }
}

export type FileTreeState = ReturnType<typeof useFileTree>

export function useFileSearch(root: AgentFileRoot) {
  const hits = ref<AgentSearchHit[]>([])
  const truncated = ref(false)
  const searching = ref(false)

  const search = async (query: string, caseSensitive: boolean) => {
    searching.value = true
    try {
      const r = await searchAgentFiles(root, query, caseSensitive)
      hits.value = r.hits
      truncated.value = r.truncated
    } finally {
      searching.value = false
    }
  }

  const find = async (keyword: string) => (await findAgentFiles(root, keyword)).paths

  return { hits, truncated, searching, search, find }
}
