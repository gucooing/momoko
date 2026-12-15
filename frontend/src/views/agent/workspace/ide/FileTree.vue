<!-- 资源管理器：一层一层展开的文件树，带 Git 改动标记；点文件打开，打开、切到的文件自动展开到它并滚到它；拖到输入框里引用；
     右键菜单（新建文件、新建文件夹、改名、删除、引用到消息里）。 -->
<template>
  <div ref="el" class="ft" role="tree" :aria-label="t('agentWorkspace.ide.explorer')">
    <div class="ft__bar">
      <button type="button" class="ag-icon-btn" :aria-label="t('agentWorkspace.ide.newFile')" :title="t('agentWorkspace.ide.newFile')" @click="create('', false)"><UIcon name="i-lucide-file-plus" /></button>
      <button type="button" class="ag-icon-btn" :aria-label="t('agentWorkspace.ide.newDir')" :title="t('agentWorkspace.ide.newDir')" @click="create('', true)"><UIcon name="i-lucide-folder-plus" /></button>
      <button type="button" class="ag-icon-btn" :aria-label="t('agentWorkspace.common.refresh')" :title="t('agentWorkspace.common.refresh')" @click="tree.refresh()"><UIcon name="i-lucide-refresh-cw" /></button>
    </div>
    <p v-if="tree.loading.value" class="ag-hint ag-busy ft__pad">{{ t('agentWorkspace.common.loading') }}</p>
    <template v-for="row in rows" :key="row.entry.path">
      <div
        class="ft__row"
        :class="{ 'is-on': row.entry.path === active }"
        :style="{ paddingLeft: `${8 + row.depth * 12}px` }"
        role="treeitem"
        :aria-expanded="row.entry.isDir ? tree.open.has(row.entry.path) : undefined"
        tabindex="0"
        draggable="true"
        @dragstart="drag($event, row.entry.path)"
        @click="activate(row.entry)"
        @keydown.enter="activate(row.entry)"
        @contextmenu.prevent="menu = { path: row.entry.path, isDir: row.entry.isDir, x: $event.clientX, y: $event.clientY }"
      >
        <UIcon :name="row.entry.isDir ? (tree.open.has(row.entry.path) ? 'i-lucide-folder-open' : 'i-lucide-folder') : 'i-lucide-file'" class="ft__icon" />
        <span class="ag-ellipsis" :class="markClass(row.entry.change)">{{ row.entry.name }}</span>
      </div>
    </template>
    <div v-if="menu" class="ft__menu" role="menu" :style="{ left: `${menu.x}px`, top: `${menu.y}px` }" @mouseleave="menu = null">
      <template v-if="menu.isDir">
        <button type="button" role="menuitem" @click="create(menu.path, false)">{{ t('agentWorkspace.ide.newFile') }}</button>
        <button type="button" role="menuitem" @click="create(menu.path, true)">{{ t('agentWorkspace.ide.newDir') }}</button>
      </template>
      <button v-else type="button" role="menuitem" @click="mention(menu.path)">{{ t('agentWorkspace.ide.mention') }}</button>
      <button type="button" role="menuitem" @click="rename(menu.path)">{{ t('agentWorkspace.ide.rename') }}</button>
      <button type="button" role="menuitem" class="is-danger" @click="remove(menu.path)">{{ t('agentWorkspace.common.delete') }}</button>
    </div>
    <FilePromptDialog
      v-if="prompt"
      :model-value="true"
      :title="prompt.title"
      :initial-value="prompt.value"
      @update:model-value="prompt = null"
      @confirm="onPrompt"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import FilePromptDialog from '@/components/file/FilePromptDialog.vue'
import { Dialog } from '@/utils/dialog'
import { AgentFileChange, type AgentFileEntry } from '@/types/v1/agent_file'
import { PATH_DRAG_TYPE } from '../useAttachments'
import type { FileTreeState } from './useFileTree'

defineOptions({ name: 'FileTree' })

// 拖到输入框里就是引用这个文件或文件夹
const drag = (e: DragEvent, path: string) => {
  if (!e.dataTransfer) return
  e.dataTransfer.setData(PATH_DRAG_TYPE, path)
  e.dataTransfer.setData('text/plain', path)
  e.dataTransfer.effectAllowed = 'copy'
}

const props = defineProps<{ tree: FileTreeState; active: string }>()
const emit = defineEmits<{ open: [path: string]; mention: [path: string] }>()

const { t } = useI18n()
const menu = ref<{ path: string; isDir: boolean; x: number; y: number } | null>(null)

onMounted(() => void props.tree.loadRoot())

// 打开、切到的文件：展开它上面的目录，滚到它
const el = ref<HTMLElement>()
watch(
  () => props.active,
  async (path) => {
    if (!path) return
    await props.tree.reveal(path)
    await nextTick()
    el.value?.querySelector('.ft__row.is-on')?.scrollIntoView({ block: 'nearest' })
  },
  { immediate: true },
)

// 展开的目录按层铺平
const rows = computed(() => {
  const out: { entry: AgentFileEntry; depth: number }[] = []
  const walk = (dir: string, depth: number) => {
    for (const e of props.tree.dirs.get(dir) ?? []) {
      out.push({ entry: e, depth })
      if (e.isDir && props.tree.open.has(e.path)) walk(e.path, depth + 1)
    }
  }
  walk('', 0)
  return out
})

const markClass = (c: AgentFileChange) => {
  switch (c) {
    case AgentFileChange.AGENT_FILE_CHANGE_ADDED:
      return 'ft--add'
    case AgentFileChange.AGENT_FILE_CHANGE_CONFLICTED:
      return 'ft--bad'
    case AgentFileChange.AGENT_FILE_CHANGE_MODIFIED:
    case AgentFileChange.AGENT_FILE_CHANGE_CONTAINS:
      return 'ft--mod'
    default:
      return ''
  }
}

const activate = (e: AgentFileEntry) => {
  if (e.isDir) void props.tree.toggle(e.path)
  else emit('open', e.path)
}

// 要用户填一个名字的事：新建文件、新建文件夹、改名
const prompt = ref<{ title: string; value: string; done: (value: string) => Promise<void> } | null>(null)
const onPrompt = async (value: string) => {
  const p = prompt.value
  prompt.value = null
  if (p && value.trim()) await p.done(value.trim())
}

const create = (dir: string, isDir: boolean) => {
  menu.value = null
  prompt.value = {
    title: isDir ? t('agentWorkspace.ide.newDirName') : t('agentWorkspace.ide.newFileName'),
    value: '',
    done: async (name) => {
      const path = dir ? `${dir}/${name}` : name
      if (isDir) await props.tree.createDir(path)
      else {
        await props.tree.createFile(path)
        emit('open', path)
      }
    },
  }
}

const rename = (path: string) => {
  menu.value = null
  prompt.value = {
    title: t('agentWorkspace.ide.renameTo'),
    value: path,
    done: async (to) => {
      if (to !== path) await props.tree.rename(path, to)
    },
  }
}

const remove = (path: string) => {
  menu.value = null
  Dialog.confirm({
    title: t('agentWorkspace.ide.deleteTitle', { name: path }),
    content: t('agentWorkspace.ide.deleteContent'),
    confirmText: t('agentWorkspace.common.delete'),
    onConfirm: () => props.tree.remove(path),
  })
}

const mention = (path: string) => {
  menu.value = null
  emit('mention', path)
}
</script>

<style scoped lang="scss">
.ft {
  position: relative;
  font-size: 12.5px;
}

.ft__bar {
  display: flex;
  justify-content: flex-end;
  padding: 2px 6px;
}

.ft__pad {
  padding: 8px;
}

.ft__row {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 24px;
  padding-right: 8px;
  cursor: pointer;

  &:hover {
    background: var(--m-s2);
  }

  &.is-on {
    background: var(--m-pSoft);
  }
}

.ft__icon {
  flex: none;
  color: var(--m-ink2);
}

.ft--add {
  color: var(--m-ok);
}

.ft--mod {
  color: var(--m-warn);
}

.ft--bad {
  color: var(--m-bad);
}

.ft__menu {
  position: fixed;
  z-index: 40;
  display: flex;
  flex-direction: column;
  min-width: 160px;
  padding: 4px;
  border: 1px solid var(--m-line);
  border-radius: 10px;
  background: var(--m-s);
  box-shadow: 0 10px 28px rgb(0 0 0 / 14%);

  button {
    height: 28px;
    padding: 0 10px;
    border: 0;
    border-radius: 8px;
    text-align: left;
    cursor: pointer;
    background: none;

    &:hover {
      background: var(--m-s2);
    }

    &.is-danger {
      color: var(--m-bad);
    }
  }
}
</style>
