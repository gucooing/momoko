<!-- IDE 模式（整页）：左边活动栏（资源管理器、搜索、源代码管理）和侧栏（顶上一行是 Agent / IDE 切换，和 Agent 模式的左边栏一样；
     侧栏关着时切换竖着放在活动栏顶上），中间编辑区，右边是会话（或新会话），编辑区下面能开终端（和 Agent 模式侧边栏里的是
     同一组，能开几个、能收起）。侧栏和会话能拖动改宽度，终端能拖动改高度。
     看的是会话的工作目录，还没有会话时是项目目录；换了会话或项目整个重建，打开的文件和没保存的改动在页面草稿里。 -->
<template>
  <div class="ih">
    <nav class="ih__bar" :aria-label="t('agentWorkspace.ide.activity')">
      <ViewSwitch v-if="!side" view="ide" vertical class="ih__switch" @set="(v) => emit('setView', v)" />
      <button
        v-for="a in ACTIVITIES"
        :key="a.key"
        type="button"
        class="ag-icon-btn ih__act"
        :class="{ 'is-on': side === a.key }"
        :aria-label="t(`agentWorkspace.ide.activities.${a.key}`)"
        :title="t(`agentWorkspace.ide.activities.${a.key}`)"
        @click="side = side === a.key ? '' : a.key"
      >
        <UIcon :name="a.icon" />
      </button>
      <span class="ag-grow" />
      <button v-if="canTerminal" type="button" class="ag-icon-btn ih__act" :class="{ 'is-on': showTerminal }" :aria-label="t('agentWorkspace.header.terminal')" :title="t('agentWorkspace.header.terminal')" @click="emit('toggleTerminal')">
        <UIcon name="i-lucide-square-terminal" />
      </button>
    </nav>
    <aside v-if="side" class="ih__side" :style="{ width: `${widths.sidebar}px` }">
      <div class="ih__top">
        <RouterLink v-if="standalone" to="/" class="ag-logo" :title="t('agentWorkspace.header.backToPanel')" :aria-label="t('agentWorkspace.header.backToPanel')">M</RouterLink>
        <span class="ag-grow" />
        <ViewSwitch view="ide" @set="(v) => emit('setView', v)" />
      </div>
      <div class="ih__side-head">{{ t(`agentWorkspace.ide.activities.${side}`) }}</div>
      <div class="ih__side-body">
        <FileTree v-if="side === 'files'" :tree="tree" :active="editor.draft.active" @open="(p) => editor.open(p)" @mention="(p) => pane?.mention(p)" />
        <SearchPanel v-else-if="side === 'search'" :root="root" @open="(p, line) => editor.open(p, line)" />
        <GitPanel v-else :git="git" :root="root" />
      </div>
    </aside>
    <ResizeHandle v-if="side" v-model="widths.sidebar" v-bind="PANEL_LIMITS.sidebar" edge="left" />
    <div class="ih__center">
      <EditorArea :editor="editor" :line-mentions="!!pane?.lineMentions" @mention="(p, from, to) => pane?.mention(p, from, to)" />
      <template v-if="showTerminal">
        <ResizeHandle v-model="terminalHeight" v-bind="TERMINAL_HEIGHT" edge="bottom" />
        <div class="ih__term" :style="{ height: `${terminalHeight}px` }">
          <TerminalPanel :group-key="terminalKey(root)" :cwd="cwd" @collapse="emit('toggleTerminal')" />
        </div>
      </template>
    </div>
    <ResizeHandle v-model="widths.side" v-bind="PANEL_LIMITS.side" edge="right" />
    <div class="ih__agent" :style="{ width: `${widths.side}px` }">
      <ThreadPane v-if="thread && state" ref="pane" :thread="thread" :state="state" :agent="agent" :accounts="accounts" @forked="(t) => emit('forked', t)" />
      <NewThreadPane
        v-else
        ref="pane"
        :project="project"
        :projects="projects"
        :choices="choices"
        @select-project="(id) => emit('selectProject', id)"
        @created="(t) => emit('created', t)"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentThread } from '@/types/v1/agent'
import type { AgentFileRoot } from '@/types/v1/agent_file'
import type { AgentAccountChoice, AgentChoice, AgentProject, AgentSessionChoices } from '@/types/v1/agent_setting'
import ResizeHandle from '@/components/ui/ResizeHandle.vue'
import GitPanel from '../git/GitPanel.vue'
import { useGit } from '../git/useGit'
import NewThreadPane from '../NewThreadPane.vue'
import TerminalPanel from '../panel/TerminalPanel.vue'
import ThreadPane from '../ThreadPane.vue'
import { PANEL_LIMITS, usePanelWidths } from '../usePanelWidths'
import { TERMINAL_HEIGHT, terminalKey, useTerminalHeight } from '../useTerminals'
import { useThread } from '../useThread'
import ViewSwitch from '../ViewSwitch.vue'
import type { WorkspaceView } from '../useWorkspace'
import EditorArea from './EditorArea.vue'
import FileTree from './FileTree.vue'
import SearchPanel from './SearchPanel.vue'
import { useEditorFiles } from './useEditorFiles'
import { useFileTree } from './useFileTree'

defineOptions({ name: 'IdeHost' })

const ACTIVITIES = [
  { key: 'files', icon: 'i-lucide-files' },
  { key: 'search', icon: 'i-lucide-search' },
  { key: 'git', icon: 'i-lucide-git-branch' },
] as const

const props = defineProps<{
  thread: AgentThread | undefined
  project: AgentProject | undefined
  /** 新会话能选的工作区 */
  projects: AgentProject[]
  agent: AgentChoice | undefined
  accounts: AgentAccountChoice[]
  choices: AgentSessionChoices | null
  /** 一打开就打开的文件（从 Agent 模式的侧边栏点进来的） */
  openPath: string
  showTerminal: boolean
  canTerminal: boolean
  /** 单独打开的整页：侧栏顶上有回到管理面板的 M */
  standalone: boolean
}>()
const emit = defineEmits<{
  created: [thread: AgentThread]
  forked: [thread: AgentThread]
  selectProject: [id: string]
  setView: [view: WorkspaceView]
  toggleTerminal: []
}>()

const { t } = useI18n()
const root: AgentFileRoot = props.thread ? { threadId: props.thread.id } : props.project ? { projectId: props.project.id } : { home: true }
const cwd = props.thread?.cwd ?? props.project?.path ?? ''
const tree = useFileTree(root)
const editor = useEditorFiles(root)
if (props.openPath) void editor.open(props.openPath)
const git = useGit(root)
const state = props.thread ? useThread(props.thread.id) : null
const side = ref<'' | 'files' | 'search' | 'git'>('files')
/** 左边侧栏、右边会话的宽度：和 Agent 模式的左边栏、侧边栏共用，拖动调整 */
const widths = usePanelWidths()
const pane = ref<{ mention: (path: string, from?: number, to?: number) => void; lineMentions: boolean }>()
const terminalHeight = useTerminalHeight()
</script>

<style scoped lang="scss">
.ih {
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
}

.ih__bar {
  display: flex;
  flex: none;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  width: 46px;
  padding: 8px 0;
  border-right: 1px solid var(--m-line);
  background: var(--m-s);
}

.ih__switch {
  margin-bottom: 8px;
}

.ih__top {
  display: flex;
  flex: none;
  align-items: center;
  gap: 6px;
  height: 46px;
  padding: 0 10px;
}

.ih__act {
  width: 34px;
  height: 34px;
}

.ih__side {
  display: flex;
  flex: none;
  flex-direction: column;
  border-right: 1px solid var(--m-line);
  background: var(--m-s);
}

.ih__side-head {
  display: flex;
  align-items: center;
  height: 36px;
  padding: 0 12px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--m-ink2);
}

.ih__side-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.ih__center {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}

// 编辑区下面的终端：高度拖动调整，至少给编辑区留一点
.ih__term {
  display: flex;
  flex: none;
  max-height: calc(100% - 120px);
  border-top: 1px solid var(--m-line);
}

.ih__agent {
  display: flex;
  flex: none;
  flex-direction: column;
  min-width: 0;
  border-left: 1px solid var(--m-line);
  background: var(--m-s);
}
</style>
