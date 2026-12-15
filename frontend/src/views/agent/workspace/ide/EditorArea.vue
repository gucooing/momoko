<!-- IDE 中间的编辑区：打开的文件一个标签（没保存的标点），当前文件的编辑器；保存时文件在打开之后又被改过，
     问一下是覆盖还是重读。图片、视频、音频在标签页里显示（文件管理的媒体显示区）；Markdown、HTML 默认显示渲染后的样子
     （文件管理的 DocPreview，预览的是编辑器里现在的内容），路径那一行能切到源码编辑（文件管理的预览 / 源码切换）；
     不是文本、太大的说一句，给下载。没打开文件时给提示。 -->
<template>
  <div class="ea">
    <div v-if="editor.draft.order.length" class="ea__tabs">
      <TabStrip :items="tabItems" :active="editor.draft.active || undefined" :label="t('agentWorkspace.ide.tabs')" @select="(p) => editor.activate(p)" @close="close">
        <div v-for="p in editor.draft.order" :key="p" class="ea__tab" :class="{ 'is-on': p === editor.draft.active }">
          <button type="button" role="tab" class="ea__tab-btn ag-ellipsis" :aria-selected="p === editor.draft.active" :title="p" @click="editor.activate(p)">
            {{ base(p) }}<span v-if="editor.dirty(p)" class="ea__dot">●</span>
          </button>
          <button type="button" class="ea__x" :aria-label="t('agentWorkspace.ide.closeTab', { name: base(p) })" @click="close(p)"><UIcon name="i-lucide-x" /></button>
        </div>
      </TabStrip>
    </div>
    <div v-if="file" class="ea__crumb ag-mono">
      <span class="ag-ellipsis">{{ file.path }}</span>
      <span class="ag-grow" />
      <DocViewSwitch v-if="doc && editable" :source="sourceOf.has(file.path)" @update:source="(on: boolean) => setSource(file!.path, on)" />
      <button v-if="!editable" type="button" class="ag-link" @click="saveFile(editor.root, file.path)">{{ t('agentWorkspace.preview.download') }}</button>
      <button v-if="selection && lineMentions" type="button" class="ag-link" @click="emit('mention', file.path, selection.from, selection.to)">
        {{ t('agentWorkspace.ide.mentionLines', { from: selection.from, to: selection.to }) }}
      </button>
      <button v-if="editable" type="button" class="ag-link" :disabled="!editor.dirty(file.path)" @click="save(file.path)">{{ t('agentWorkspace.common.save') }}</button>
    </div>
    <div v-if="conflict" class="ag-note ag-note--warn ea__conflict" role="alert">
      <span class="ag-grow">{{ t('agentWorkspace.ide.conflictContent', { name: base(conflict) }) }}</span>
      <button type="button" class="ag-link" @click="overwrite">{{ t('agentWorkspace.ide.overwrite') }}</button>
      <button type="button" class="ag-link" @click="reloadConflict">{{ t('agentWorkspace.ide.reload') }}</button>
    </div>
    <div class="ea__body">
      <p v-if="!file" class="ag-hint ea__empty">{{ t('agentWorkspace.ide.noFile') }}</p>
      <MediaFile v-else-if="media" :key="file.path" :root="editor.root" :path="file.path" :kind="media" />
      <div v-else-if="!editable" class="ea__note">
        <p class="ag-hint">{{ file.tooLarge ? t('agentWorkspace.ide.tooLarge') : t('agentWorkspace.ide.binary') }}</p>
        <button type="button" class="ag-btn" @click="saveFile(editor.root, file.path)">{{ t('agentWorkspace.preview.download') }}</button>
      </div>
      <DocPreview v-else-if="doc && !sourceOf.has(file.path)" :kind="doc" :text="file.text" :title="base(file.path)" class="ea__fill" />
      <CodeEditor
        v-else
        class="ea__fill"
        :key="file.path"
        :model-value="file.text"
        :path="file.path"
        :line="file.line"
        :settings="editor.settings.value"
        @update:model-value="(v: string) => editor.setText(file!.path, v)"
        @save="save(file.path)"
        @selection="(from, to) => (selection = { from, to })"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Dialog } from '@/utils/dialog'
import DocPreview from '@/components/file/DocPreview.vue'
import DocViewSwitch from '@/components/file/DocViewSwitch.vue'
import TabStrip from '@/components/ui/TabStrip.vue'
import { resolveDocKind, resolveFilePreviewKind } from '@/utils/file'
import { saveFile } from '../filePreview'
import MediaFile from './MediaFile.vue'
import type { EditorFilesState } from './useEditorFiles'

defineOptions({ name: 'EditorArea' })

// 带 Monaco，打开文件时才下载
const CodeEditor = defineAsyncComponent(() => import('./CodeEditor.vue'))

// 自动保存：停手这么久后存
const AUTO_SAVE_MS = 1500

const props = defineProps<{
  editor: EditorFilesState
  /** 旁边会话的 Agent 认「引用文件里的几行」 */
  lineMentions: boolean
}>()
const emit = defineEmits<{ mention: [path: string, from: number, to: number] }>()

const { t } = useI18n()
const file = computed(() => props.editor.current.value)
const selection = ref<{ from: number; to: number } | null>(null)
watch(() => props.editor.draft.active, () => (selection.value = null))

const base = (p: string) => p.split('/').pop() ?? p
/** 放不下时「全部标签」列表里的：文件名（没保存的带点），停留显示完整路径 */
const tabItems = computed(() => props.editor.draft.order.map((p) => ({ key: p, label: props.editor.dirty(p) ? `${base(p)} ●` : base(p), title: p })))

/** 能在编辑器里改（是文本、不太大） */
const editable = computed(() => !!file.value && !file.value.binary && !file.value.tooLarge)
// Markdown、HTML 默认显示渲染后的样子；切到源码的文件记在这里
const doc = computed(() => (file.value ? resolveDocKind(file.value.path) : null))
const media = computed(() => (file.value ? resolveFilePreviewKind(file.value.path) : null))
const sourceOf = ref(new Set<string>())
const setSource = (path: string, on: boolean) => {
  const next = new Set(sourceOf.value)
  if (on) next.add(path)
  else next.delete(path)
  sourceOf.value = next
}

// 保存时发现打开之后被改过的文件：问是覆盖还是重读
const conflict = ref('')
const save = async (path: string) => {
  if ((await props.editor.save(path)) === 'conflict') conflict.value = path
}
const overwrite = async () => {
  const path = conflict.value
  conflict.value = ''
  await props.editor.save(path, true)
}
const reloadConflict = async () => {
  const path = conflict.value
  conflict.value = ''
  await props.editor.reload(path)
}

let timer = 0
watch(
  () => file.value?.text,
  () => {
    window.clearTimeout(timer)
    const f = file.value
    if (f && props.editor.settings.value?.autoSave && props.editor.dirty(f.path)) {
      timer = window.setTimeout(() => void save(f.path), AUTO_SAVE_MS)
    }
  },
)

const close = (path: string) => {
  if (!props.editor.dirty(path)) {
    props.editor.close(path)
    return
  }
  Dialog.confirm({
    title: t('agentWorkspace.ide.closeDirtyTitle', { name: base(path) }),
    content: t('agentWorkspace.ide.closeDirtyContent'),
    confirmText: t('agentWorkspace.ide.discardClose'),
    onConfirm: () => props.editor.close(path),
  })
}
</script>

<style scoped lang="scss">
.ea {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}

.ea__tabs {
  --ts-gap: 0;
  --ts-align: stretch;

  display: flex;
  flex: none;
  height: 34px;
  border-bottom: 1px solid var(--m-line);
}

.ea__tab {
  display: flex;
  flex: none;
  align-items: center;
  max-width: 200px;
  border-right: 1px solid var(--m-line);

  &.is-on {
    background: var(--m-s);
  }
}

.ea__tab-btn {
  height: 100%;
  padding: 0 4px 0 12px;
  border: 0;
  font-size: 12.5px;
  cursor: pointer;
  background: none;
}

.ea__dot {
  margin-left: 4px;
  color: var(--m-warn);
}

.ea__x {
  display: inline-flex;
  padding: 0 8px;
  border: 0;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;
}

.ea__crumb {
  display: flex;
  flex: none;
  align-items: center;
  gap: 8px;
  height: 30px;
  padding: 0 12px;
  font-size: 12px;
  border-bottom: 1px solid var(--m-line);
}

.ea__conflict {
  margin: 6px 10px 0;
}

.ea__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}

.ea__fill {
  flex: 1;
  min-height: 0;
}

.ea__empty {
  padding: 40px;
  text-align: center;
}

.ea__note {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 40px;

  p {
    margin: 0;
  }
}

</style>
