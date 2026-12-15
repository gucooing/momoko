// IDE 里打开的文件：读内容（图片、视频、音频不读，标签页里按文件管理的下载地址显示）、保存（打开之后又被别人改过时先不存，
// 问一下再覆盖）、关闭；打开的文件和没保存的改动
// 放在页面的草稿里（见 useDrafts）。还有编辑器设置（字号、缩进、换行、自动保存）。
import { computed, onMounted, ref } from 'vue'
import { readAgentFile, saveAgentFile } from '@/api/agentFile'
import { getAgentEditorSettings } from '@/api/agentSetting'
import type { AgentFileRoot } from '@/types/v1/agent_file'
import type { AgentEditorSettings } from '@/types/v1/agent_setting'
import { isMediaFile } from '@/utils/file'
import { useDrafts } from '../useDrafts'

export type SaveResult = 'saved' | 'conflict'

export function useEditorFiles(root: AgentFileRoot) {
  const draft = useDrafts().editorOf(root)
  const files = draft.files
  const settings = ref<AgentEditorSettings | null>(null)

  onMounted(async () => {
    settings.value = await getAgentEditorSettings()
  })

  const open = async (path: string, line = 0) => {
    const existing = files.get(path)
    if (existing) {
      existing.line = line
      draft.active = path
      return
    }
    if (isMediaFile(path)) files.set(path, { path, saved: '', text: '', modTime: 0, binary: true, tooLarge: false, line })
    else {
      const r = await readAgentFile(root, path)
      files.set(path, { path, saved: r.content, text: r.content, modTime: r.modTime, binary: r.binary, tooLarge: r.tooLarge, line })
    }
    draft.order.push(path)
    draft.active = path
  }

  const dirty = (path: string) => {
    const f = files.get(path)
    return !!f && f.text !== f.saved
  }

  /** 保存；force 时不管之后有没有被改过 */
  const save = async (path: string, force = false): Promise<SaveResult> => {
    const f = files.get(path)
    if (!f) return 'saved'
    const text = f.text
    const r = await saveAgentFile({ root, path, content: text, create: false, baseModTime: f.modTime, force })
    if (r.conflict) return 'conflict'
    f.saved = text
    f.modTime = r.modTime
    return 'saved'
  }

  /** 从磁盘重读（放弃没保存的改动） */
  const reload = async (path: string) => {
    const r = await readAgentFile(root, path)
    const f = files.get(path)
    if (f) Object.assign(f, { saved: r.content, text: r.content, modTime: r.modTime, binary: r.binary, tooLarge: r.tooLarge })
  }

  const close = (path: string) => {
    files.delete(path)
    const i = draft.order.indexOf(path)
    draft.order.splice(i, 1)
    if (draft.active === path) draft.active = draft.order[Math.min(i, draft.order.length - 1)] ?? ''
  }

  const activate = (path: string) => {
    draft.active = path
  }

  /** 编辑器里改了内容 */
  const setText = (path: string, text: string) => {
    const f = files.get(path)
    if (f) f.text = text
  }

  const current = computed(() => files.get(draft.active))

  return { root, draft, files, current, settings, open, activate, setText, dirty, save, reload, close }
}

export type EditorFilesState = ReturnType<typeof useEditorFiles>
