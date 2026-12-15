<!-- Agent 工作区：外壳里的普通页面（占满内容区），也能在新标签页单独打开（同一个页面，路由 /agent/workspace/standalone）。
     Agent 模式：左边栏（Agent / IDE 切换、新建、搜索、按工作区分组的会话、设置），顶栏是会话标题，右边开关侧边栏和活动面板；
     几栏之间能拖动改宽度。IDE 模式整页是 IDE。选中的工作区、会话和模式记在地址里（页内参数）。 -->
<template>
  <div class="ag-page aw" :class="{ 'is-standalone': standalone }">
    <IdeHost
      v-if="ws.loaded.value && ws.view.value === 'ide'"
      :key="ws.thread.value?.id ?? `p-${ws.projectId.value}`"
      :thread="ws.thread.value"
      :project="ws.project.value"
      :projects="ws.ready.value"
      :agent="ws.thread.value ? ws.agentOf(ws.thread.value.agentId) : undefined"
      :accounts="ws.choices.value?.accounts ?? []"
      :choices="ws.choices.value"
      :open-path="openPath"
      :show-terminal="showTerminal"
      :can-terminal="canTerminal"
      :standalone="standalone"
      @set-view="setView"
      @select-project="ws.selectProject"
      @created="openThread"
      @forked="openThread"
      @toggle-terminal="showTerminal = !showTerminal"
    />
    <template v-else>
      <SessionSidebar
        v-if="showSidebar"
        :style="{ width: `${widths.sidebar}px` }"
        :groups="ws.groups.value"
        :current="ws.projectId.value"
        :selected-id="ws.threadId.value"
        :syncing="ws.syncing.value"
        :view="ws.view.value"
        :standalone="standalone"
        :agent-of="ws.agentOf"
        @select="ws.selectThread"
        @new="ws.selectProject"
        @sync="sync"
        @archived="onArchived"
        @set-view="setView"
        @collapse="showSidebar = false"
      />
      <ResizeHandle v-if="showSidebar" v-model="widths.sidebar" v-bind="PANEL_LIMITS.sidebar" edge="left" />

      <div class="aw__main">
        <header class="aw__bar">
          <button
            v-if="!showSidebar"
            type="button"
            class="ag-icon-btn"
            :title="t('agentWorkspace.sidebar.expand')"
            :aria-label="t('agentWorkspace.sidebar.expand')"
            @click="showSidebar = true"
          >
            <UIcon name="i-lucide-panel-left-open" />
          </button>
          <span class="aw__title ag-ellipsis">{{ ws.thread.value?.title ?? t('agentWorkspace.header.newSession') }}</span>
          <span class="ag-grow" />
          <button
            v-if="ws.thread.value"
            type="button"
            class="ag-icon-btn"
            :class="{ 'is-on': showActivity }"
            :aria-pressed="showActivity"
            :title="t('agentWorkspace.header.activity')"
            :aria-label="t('agentWorkspace.header.activity')"
            @click="showActivity = !showActivity"
          >
            <UIcon name="i-lucide-activity" />
          </button>
          <button
            type="button"
            class="ag-icon-btn"
            :class="{ 'is-on': showSide }"
            :aria-pressed="showSide"
            :title="t('agentWorkspace.header.side')"
            :aria-label="t('agentWorkspace.header.side')"
            @click="showSide = !showSide"
          >
            <UIcon name="i-lucide-panel-right" />
          </button>
          <button
            v-if="!standalone"
            type="button"
            class="ag-icon-btn"
            :title="t('agentWorkspace.header.openStandalone')"
            :aria-label="t('agentWorkspace.header.openStandalone')"
            @click="openStandalone"
          >
            <UIcon name="i-lucide-external-link" />
          </button>
        </header>

        <div class="aw__body">
          <p v-if="!ws.loaded.value" class="ag-hint ag-busy aw__empty">{{ t('agentWorkspace.common.loading') }}</p>
          <ThreadHost
            v-else-if="ws.thread.value"
            :key="ws.thread.value.id"
            :thread="ws.thread.value"
            :project="ws.project.value"
            :agent="ws.agentOf(ws.thread.value.agentId)"
            :accounts="ws.choices.value?.accounts ?? []"
            :show-side="showSide"
            :show-activity="showActivity"
            :can-terminal="canTerminal"
            @forked="openThread"
            @open-file="openFile"
            @show-side="showSide = true"
            @toggle-side="showSide = !showSide"
            @toggle-activity="showActivity = !showActivity"
          />
          <NewHost
            v-else
            :project="ws.project.value"
            :projects="ws.ready.value"
            :choices="ws.choices.value"
            :show-side="showSide"
            :can-terminal="canTerminal"
            @select-project="ws.selectProject"
            @created="openThread"
            @open-file="openFile"
            @toggle-side="showSide = !showSide"
          />
        </div>
      </div>
    </template>

    <FileMediaDialog v-if="media" :model-value="true" :name="media.name" :kind="media.kind" :url="media.url" :download-url="media.url" @update:model-value="media = null" />
    <FileViewerDialog
      v-if="viewing"
      :model-value="true"
      :name="viewing.name"
      :preview-url="viewing.previewUrl"
      :download-url="viewing.downloadUrl"
      @update:model-value="viewing = null"
    />

    <!-- 单独打开的整页没有外壳：设置是弹窗，登录、安装开的终端在这里的悬浮终端里 -->
    <template v-if="standalone">
      <SettingsDialog v-if="settingsTab !== null" :tab="settingsTab" @close="closeSettings" />
      <TermDock v-if="dock.open && !dock.minimized" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import FileMediaDialog from '@/components/file/FileMediaDialog.vue'
import { useFullBleed } from '@/composables/useAppLayout'
import { PERM } from '@/config/permission'
import ResizeHandle from '@/components/ui/ResizeHandle.vue'
import { dock } from '@/layouts/app/termDock/state'
import { resolveFilePreviewKind, type FilePreviewKind } from '@/utils/file'
import { showRequestError } from '@/utils/request'
import type { AgentThread } from '@/types/v1/agent'
import type { AgentFileRoot } from '@/types/v1/agent_file'
import { fileUrl, provideMessageFiles, type PreviewFile } from './filePreview'
import IdeHost from './ide/IdeHost.vue'
import NewHost from './NewHost.vue'
import SessionSidebar from './SessionSidebar.vue'
import ThreadHost from './ThreadHost.vue'
import { provideDrafts } from './useDrafts'
import { PANEL_LIMITS, providePanelWidths } from './usePanelWidths'
import { provideTerminals } from './useTerminals'
import { provideWorkspaceOpen } from '../workspaceOpen'
import { provideOpenSettings, useWorkspace, type WorkspaceView } from './useWorkspace'
import '../agent.scss'

defineOptions({ name: 'AgentWorkspace' })

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const menuStore = useMenuStore()

// 菜单里的是外壳里的页面，/agent/workspace/standalone 是新标签页里的独立整页
const standalone = route.meta.standalone === true
if (!standalone) useFullBleed()

provideDrafts()
const ws = useWorkspace()
const widths = providePanelWidths()
// 开着的终端：IDE 底部和侧边栏共用一份，离开页面时全部结束
provideTerminals()

const SettingsDialog = defineAsyncComponent(() => import('../settings/SettingsDialog.vue'))
const TermDock = defineAsyncComponent(() => import('@/layouts/app/termDock/TermDock.vue'))
// 带 Monaco，点开文件时才下载
const FileViewerDialog = defineAsyncComponent(() => import('@/components/file/FileViewerDialog.vue'))

// 纯界面状态：左边栏、侧边栏、活动面板、IDE 的终端开没开
const showSidebar = ref(true)
const showSide = ref(false)
const showActivity = ref(false)
const showTerminal = ref(false)
const canTerminal = computed(() => menuStore.hasButtonPermission(PERM.SHELL_USE))
/** 从侧边栏点的文件：切到 IDE 后打开 */
const openPath = ref('')

// 设置弹窗开着的分区（null 为没开；只有独立整页用）
const settingsTab = ref<string | null>(null)
const openSettings = (tab = '') => {
  if (standalone) settingsTab.value = tab
  else void router.push({ path: '/agent/settings', query: tab ? { tab } : {} })
}
provideOpenSettings(openSettings)

// 消息、回复、工具、IDE 里的文件点开：图片、视频、音频用文件管理的媒体查看，其余用文件管理的只读查看
// （Markdown、HTML 渲染出来）；地址是文件管理的下载。相对路径默认按当前会话的目录算。
const fileRoot = (): AgentFileRoot => ({ threadId: ws.thread.value?.id ?? '' })
const media = ref<{ name: string; kind: FilePreviewKind; url: string } | null>(null)
const viewing = ref<{ name: string; previewUrl: string; downloadUrl: string } | null>(null)
const showFile = async (file: PreviewFile, root = fileRoot()) => {
  try {
    const kind = resolveFilePreviewKind(file.name || file.path)
    if (kind) {
      media.value = { name: file.name, kind, url: await fileUrl(root, file.path, true) }
      return
    }
    const [previewUrl, downloadUrl] = await Promise.all([fileUrl(root, file.path, true), fileUrl(root, file.path, false)])
    viewing.value = { name: file.name, previewUrl, downloadUrl }
  } catch (e) {
    showRequestError(e)
  }
}
provideMessageFiles({ open: (file, root) => void showFile(file, root), root: fileRoot })
// 设置里可能加了 Agent、账号或工作区：关掉后重读
const closeSettings = () => {
  settingsTab.value = null
  void ws.reloadChoices()
}

const setView = (v: WorkspaceView) => {
  openPath.value = ''
  ws.setView(v)
}

// 设置弹窗里点「查看文件」、会话名：在这个页面里打开，关掉设置
provideWorkspaceOpen({
  viewFiles: (projectId) => {
    closeSettings()
    ws.selectProject(projectId)
    setView('ide')
  },
  openThread: (threadId) => {
    closeSettings()
    ws.selectThread(threadId)
  },
})

const openFile = (path: string) => {
  openPath.value = path
  ws.setView('ide')
}

const openThread = async (thread: AgentThread) => {
  await ws.loadThreads()
  ws.selectThread(thread.id)
}

const sync = async (projectId: string) => {
  const r = await ws.sync(projectId)
  for (const f of r.failures) feedback.error(t('agentWorkspace.sidebar.syncFailed', { agent: f.agentName, error: f.error }))
  feedback.success(t('agentWorkspace.sidebar.synced', { added: r.added, updated: r.updated }))
}

const onArchived = (id: string) => {
  if (id === ws.threadId.value) ws.selectProject(ws.projectId.value)
}

const openStandalone = () => {
  const href = router.resolve({ path: '/agent/workspace/standalone', query: route.query }).href
  window.open(href, '_blank', 'noopener')
}
</script>

<style scoped lang="scss">
.aw {
  flex-direction: row;
}

.aw__main {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}

.aw__bar {
  display: flex;
  flex: none;
  align-items: center;
  gap: 6px;
  height: 46px;
  padding: 0 10px 0 16px;
  border-bottom: 1px solid var(--m-line);
}

.aw__title {
  font-size: 14px;
  font-weight: 600;
}

.aw__body {
  display: flex;
  flex: 1;
  min-height: 0;
}

.aw__empty {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
}
</style>
