<!-- 用户消息：右边的气泡，上面一排是带的文件（图片显示缩略图，其余显示名字，引用几行的带上行号），下面是文字；插话的标「插入」。
     文字按 Agent 记录里的写法拆开（messageNotation）：引用的文件变成上面的小块，在 Agent 里直接跑的命令按敲的样子显示。
     悬停时能复制、改这条再发（或放回输入框）、从这里复刻。 -->
<template>
  <div class="ur">
    <div class="ur__bubble">
      <div v-if="thumbs.length || chips.length" class="ur__atts">
        <template v-for="(f, i) in thumbs" :key="`i${i}`">
          <button v-if="files && f.path" type="button" class="ur__open" :title="f.path" @click="files.open(f)">
            <FileImage :root="files.root()" :path="f.path" class="ur__thumb" />
          </button>
          <img v-else :src="f.src" :alt="f.name" :title="f.path" class="ur__thumb" />
        </template>
        <template v-for="(f, i) in chips" :key="`f${i}`">
          <button v-if="files && f.path" type="button" class="ag-chip ur__file" :title="f.path" @click="files.open(f)">
            <UIcon :name="fileIcon(f)" />{{ fileLabel(f) }}
          </button>
          <span v-else class="ag-chip" :title="f.path"><UIcon :name="fileIcon(f)" />{{ fileLabel(f) }}</span>
        </template>
      </div>
      <div v-if="shown.text" class="ur__text" :class="{ 'ag-mono': shown.command }">{{ shown.text }}</div>
    </div>
    <div class="ur__foot">
      <span v-if="message.steer" class="ag-muted">{{ t('agentWorkspace.user.steer') }}</span>
      <span class="ag-grow" />
      <template v-if="actions">
        <button type="button" class="ag-icon-btn ur__act" :aria-label="t('agentWorkspace.common.copy')" :title="t('agentWorkspace.common.copy')" @click="emit('copy')">
          <UIcon name="i-lucide-copy" />
        </button>
        <button type="button" class="ag-icon-btn ur__act" :aria-label="editLabel" :title="editLabel" @click="emit('edit')">
          <UIcon name="i-lucide-pencil" />
        </button>
        <button v-if="canFork" type="button" class="ag-icon-btn ur__act" :aria-label="t('agentWorkspace.user.fork')" :title="t('agentWorkspace.user.fork')" @click="emit('fork')">
          <UIcon name="i-lucide-git-fork" />
        </button>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentUserMessage } from '@/types/v1/agent'
import FileImage from '../FileImage.vue'
import { resolveDocKind, resolveFilePreviewKind } from '@/utils/file'
import { dataUrl, useMessageFiles } from '../filePreview'
import { samePath, showUserMessage, type MentionedFile } from './messageNotation'

defineOptions({ name: 'UserRow' })

const props = defineProps<{
  message: AgentUserMessage
  /** 主会话里才有复制、改、复刻 */
  actions: boolean
  canRewind: boolean
  canFork: boolean
}>()
const emit = defineEmits<{ copy: []; edit: []; fork: [] }>()

const { t } = useI18n()
const editLabel = computed(() => (props.canRewind ? t('agentWorkspace.user.editResend') : t('agentWorkspace.user.putBack')))
const shown = computed(() => showUserMessage(props.message.text))
/** 消息带的文件：附件和文字里引用的（同一个文件只列一次）；图片显示缩略图 */
interface ShownFile extends MentionedFile {
  /** Agent 记录里只有内容的图片：内容换成的地址 */
  src: string
  thumb: boolean
}
const files = useMessageFiles()
const shownFiles = computed<ShownFile[]>(() => {
  const list: ShownFile[] = props.message.attachments.map((a) => ({
    name: a.name || a.path.split(/[\\/]/).pop() || '',
    path: a.path,
    lineFrom: a.lineFrom,
    lineTo: a.lineTo,
    // Agent 记录里只有内容的图片（Claude Code 里贴的图）
    src: a.data.length ? dataUrl(a.mediaType, a.data) : '',
    thumb: false,
  }))
  for (const f of shown.value.files) {
    if (!list.some((x) => x.path && samePath(x.path, f.path))) list.push({ ...f, src: '', thumb: false })
  }
  for (const f of list) {
    // 有位置的图片下载下来显示（要在工作区页面里）
    f.thumb = !!f.src || (!!f.path && !!files && !f.lineFrom && resolveFilePreviewKind(f.name || f.path) === 'image')
  }
  return list
})
const thumbs = computed(() => shownFiles.value.filter((f) => f.thumb))
const chips = computed(() => shownFiles.value.filter((f) => !f.thumb))

const MEDIA_ICON = { image: 'i-lucide-image', video: 'i-lucide-film', audio: 'i-lucide-music' }
const fileIcon = (f: MentionedFile) => {
  const media = resolveFilePreviewKind(f.name || f.path)
  if (media) return MEDIA_ICON[media]
  return resolveDocKind(f.name || f.path) ? 'i-lucide-file-text' : 'i-lucide-paperclip'
}
const fileLabel = (f: MentionedFile) => (f.lineFrom ? `${f.name}#L${f.lineFrom}-${f.lineTo}` : f.name)
</script>

<style scoped lang="scss">
.ur {
  display: flex;
  flex-direction: column;
  align-items: flex-end;

  &:hover .ur__act,
  &:focus-within .ur__act {
    opacity: 1;
  }
}

.ur__bubble {
  max-width: 82%;
  padding: 8px 12px;
  border-radius: 14px 14px 4px 14px;
  line-height: 1.6;
  background: var(--m-s2);
}

.ur__text {
  white-space: pre-wrap;
  word-break: break-word;
}

.ur__atts {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 6px;
  margin-bottom: 6px;
}

.ur__atts:last-child {
  margin-bottom: 0;
}

.ur__open {
  padding: 0;
  border: 0;
  border-radius: 10px;
  cursor: zoom-in;
  background: none;
}

.ur__file {
  cursor: pointer;

  &:hover {
    color: var(--m-ink);
  }
}

.ur__thumb {
  max-width: 240px;
  max-height: 180px;
  border-radius: 10px;
  object-fit: cover;
}

.ur__foot {
  display: flex;
  align-items: center;
  gap: 2px;
  min-height: 26px;
  font-size: 11.5px;
}

.ur__act {
  width: 24px;
  height: 24px;
  opacity: 0;
  transition: opacity 0.15s;
}
</style>
