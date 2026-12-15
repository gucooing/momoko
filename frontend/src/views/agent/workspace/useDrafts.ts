// 页面里用户自己还没保存的输入：IDE 打开的文件（连同没保存的改动）、没提交的提交说明。按工作目录分开，
// 在同一个页面里切换 Agent 和 IDE、切换会话时留着，页面卸载就没了；从接口读到的数据不放在这里。
import { inject, provide, reactive, type InjectionKey } from 'vue'
import type { AgentFileRoot } from '@/types/v1/agent_file'

export interface OpenFile {
  path: string
  /** 读到的内容 */
  saved: string
  /** 编辑器里现在的内容 */
  text: string
  modTime: number
  binary: boolean
  tooLarge: boolean
  /** 要跳到的行 */
  line: number
}

export interface EditorDraft {
  files: Map<string, OpenFile>
  order: string[]
  active: string
}

interface Drafts {
  editorOf: (root: AgentFileRoot) => EditorDraft
  messageOf: (root: AgentFileRoot) => { value: string }
}

const KEY: InjectionKey<Drafts> = Symbol('agent-workspace-drafts')

const keyOf = (root: AgentFileRoot) => (root.threadId ? `t:${root.threadId}` : `p:${root.projectId}`)

/** 在工作区页面上建 */
export function provideDrafts() {
  const editors = new Map<string, EditorDraft>()
  const messages = new Map<string, { value: string }>()
  const drafts: Drafts = {
    editorOf: (root) => {
      const key = keyOf(root)
      let d = editors.get(key)
      if (!d) {
        d = reactive({ files: new Map<string, OpenFile>(), order: [], active: '' }) as EditorDraft
        editors.set(key, d)
      }
      return d
    },
    messageOf: (root) => {
      const key = keyOf(root)
      let m = messages.get(key)
      if (!m) {
        m = reactive({ value: '' })
        messages.set(key, m)
      }
      return m
    },
  }
  provide(KEY, drafts)
}

export function useDrafts(): Drafts {
  const d = inject(KEY)
  if (!d) throw new Error('useDrafts outside the Agent workspace page')
  return d
}
