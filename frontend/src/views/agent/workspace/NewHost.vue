<!-- Agent 模式里的新会话：中间是新会话（输入框下面选文件夹、Agent、模型和模式），右边能开选中文件夹的侧边栏（能拖动改宽度）。 -->
<template>
  <div class="nh">
    <NewThreadPane
      ref="pane"
      :project="project"
      :projects="projects"
      :choices="choices"
      @select-project="(id) => emit('selectProject', id)"
      @created="(t) => emit('created', t)"
    />
    <template v-if="showSide">
      <ResizeHandle v-model="widths.side" v-bind="PANEL_LIMITS.side" edge="right" />
      <SidePanel
        :key="project?.id ?? ''"
        :style="{ width: `${widths.side}px` }"
        :root="project ? { projectId: project.id } : { home: true }"
        :cwd="project?.path ?? ''"
        :thread="null"
        :can-terminal="canTerminal"
        @open="(p) => emit('openFile', p)"
        @mention="(p) => pane?.mention(p)"
        @close="emit('toggleSide')"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import ResizeHandle from '@/components/ui/ResizeHandle.vue'
import type { AgentThread } from '@/types/v1/agent'
import type { AgentProject, AgentSessionChoices } from '@/types/v1/agent_setting'
import NewThreadPane from './NewThreadPane.vue'
import SidePanel from './panel/SidePanel.vue'
import { PANEL_LIMITS, usePanelWidths } from './usePanelWidths'

defineOptions({ name: 'NewHost' })

defineProps<{
  project: AgentProject | undefined
  /** 能选的工作区 */
  projects: AgentProject[]
  choices: AgentSessionChoices | null
  showSide: boolean
  canTerminal: boolean
}>()
const emit = defineEmits<{ created: [thread: AgentThread]; selectProject: [id: string]; openFile: [path: string]; toggleSide: [] }>()

const pane = ref<InstanceType<typeof NewThreadPane>>()
const widths = usePanelWidths()
</script>

<style scoped lang="scss">
.nh {
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
}
</style>
