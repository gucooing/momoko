// 消息的附件：选了、粘贴、拖进来的文件就开始分片上传，传完的带着 upload_id 随消息发出；也能引用工作目录里的文件或文件夹
// （不用上传，从文件树拖进来的也是引用）。
import { computed, onBeforeUnmount, ref } from 'vue'
import { createAgentUpload } from '@/api/agentFile'
import { uploadOne, useFileUpload } from '@/components/file/useFileUpload'
import type { AgentAttachment } from '@/types/v1/agent'

export interface AttachmentChip {
  key: string
  name: string
  /** 上传中的为 true */
  uploading: boolean
  error: string
  attachment: AgentAttachment | null
  /** 图片的缩略图（本地地址，移除时释放） */
  preview: string
}

/** 从文件树拖出来的工作目录里的路径（拖到输入框里就是引用它） */
export const PATH_DRAG_TYPE = 'application/x-momoko-agent-path'

let seed = 0

export function useAttachments(failedText: string) {
  const chips = ref<AttachmentChip[]>([])
  const queue = useFileUpload(
    () => ({ startUpload: (p) => createAgentUpload(p.fileName, p.fileSize, p.hash) }),
    () => '',
  )

  const addFiles = (files: File[]) => {
    for (const file of files) {
      const preview = file.type.startsWith('image/') ? URL.createObjectURL(file) : ''
      const chip: AttachmentChip = { key: `f${++seed}`, name: file.name, uploading: true, error: '', attachment: null, preview }
      chips.value.push(chip)
      uploadOne(queue, file, failedText)
        .then((uploadId) => {
          const c = chips.value.find((x) => x.key === chip.key)
          if (c) Object.assign(c, { uploading: false, attachment: { uploadId, path: '', lineFrom: 0, lineTo: 0 } })
        })
        .catch((e: unknown) => {
          const c = chips.value.find((x) => x.key === chip.key)
          if (c) Object.assign(c, { uploading: false, error: e instanceof Error ? e.message : String(e) })
        })
    }
  }

  /** 引用工作目录里的文件或文件夹（选了几行时带上行号） */
  const addPath = (path: string, lineFrom = 0, lineTo = 0) => {
    const name = lineFrom ? `${path}#L${lineFrom}-${lineTo}` : path
    chips.value.push({ key: `p${++seed}`, name, uploading: false, error: '', attachment: { uploadId: '', path, lineFrom, lineTo }, preview: '' })
  }

  const release = (list: AttachmentChip[]) => {
    for (const c of list) if (c.preview) URL.revokeObjectURL(c.preview)
  }

  const remove = (key: string) => {
    release(chips.value.filter((c) => c.key === key))
    chips.value = chips.value.filter((c) => c.key !== key)
  }

  const busy = computed(() => chips.value.some((c) => c.uploading))
  const ready = computed(() => chips.value.flatMap((c) => (c.attachment ? [c.attachment] : [])))

  const clear = () => {
    release(chips.value)
    chips.value = []
  }
  onBeforeUnmount(() => release(chips.value))

  return { chips, busy, ready, addFiles, addPath, remove, clear }
}
