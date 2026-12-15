<!-- Agent 模式里打开的一个会话：中间是会话（对话、输入框），右边能开侧边栏和活动面板（之间能拖动改宽度）。
     活动面板里点子智能体、任务，在侧边栏打开它（侧边栏关着就先打开）。会话的事件流在这里建，换会话时整个重建。 -->
<template>
  <div class="th">
    <ThreadPane
      ref="pane"
      :thread="thread"
      :state="state"
      :agent="agent"
      :accounts="accounts"
      @forked="(t) => emit('forked', t)"
      @open-subagent="(id) => openInSide({ kind: 'subagents', ref: id })"
    />
    <template v-if="showSide">
      <ResizeHandle v-model="widths.side" v-bind="PANEL_LIMITS.side" edge="right" />
      <SidePanel
        ref="side"
        :style="{ width: `${widths.side}px` }"
        :root="root"
        :cwd="thread.cwd"
        :thread="state"
        :can-terminal="canTerminal"
        @open="(p) => emit('openFile', p)"
        @mention="(p) => pane?.mention(p)"
        @close="emit('toggleSide')"
      />
    </template>
    <template v-if="showActivity">
      <ResizeHandle v-model="widths.activity" v-bind="PANEL_LIMITS.activity" edge="right" />
      <ActivityPanel
        :style="{ width: `${widths.activity}px` }"
        :thread="thread"
        :state="state"
        :project="project"
        :limits="thread.account?.accountId ? undefined : agent?.limits"
        :refresh-limits="!thread.account?.accountId && agent?.capabilities?.limits ? state.refreshLimits : undefined"
        @open-subagent="(id) => openInSide({ kind: 'subagents', ref: id })"
        @open-task="(id) => openInSide({ kind: 'tasks', ref: id })"
        @close="emit('toggleActivity')"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { nextTick, ref } from 'vue'
import ResizeHandle from '@/components/ui/ResizeHandle.vue'
import type { AgentThread } from '@/types/v1/agent'
import type { AgentFileRoot } from '@/types/v1/agent_file'
import type { AgentAccountChoice, AgentChoice, AgentProject } from '@/types/v1/agent_setting'
import ActivityPanel from './panel/ActivityPanel.vue'
import SidePanel, { type SideTarget } from './panel/SidePanel.vue'
import ThreadPane from './ThreadPane.vue'
import { PANEL_LIMITS, usePanelWidths } from './usePanelWidths'
import { useThread } from './useThread'

defineOptions({ name: 'ThreadHost' })

const props = defineProps<{
  thread: AgentThread
  project: AgentProject | undefined
  agent: AgentChoice | undefined
  accounts: AgentAccountChoice[]
  showSide: boolean
  showActivity: boolean
  canTerminal: boolean
}>()
const emit = defineEmits<{
  forked: [thread: AgentThread]
  openFile: [path: string]
  showSide: []
  toggleSide: []
  toggleActivity: []
}>()

const root: AgentFileRoot = { threadId: props.thread.id, projectId: undefined }
const state = useThread(props.thread.id)
const widths = usePanelWidths()
const pane = ref<InstanceType<typeof ThreadPane>>()
const side = ref<InstanceType<typeof SidePanel>>()

const openInSide = async (target: SideTarget) => {
  if (!props.showSide) {
    emit('showSide')
    await nextTick()
  }
  side.value?.open(target)
}
</script>

<style scoped lang="scss">
.th {
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
}
</style>
