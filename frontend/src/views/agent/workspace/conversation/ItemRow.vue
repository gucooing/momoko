<!-- 会话里的一项：按事件的种类交给对应的行。子 Agent 只显示一行，点它在侧边栏里看它自己的对话；它交回的话不在这里显示。 -->
<template>
  <UserRow
    v-if="e.user"
    :message="e.user"
    :actions="!e.parent"
    :can-rewind="!!caps?.rewindConversation"
    :can-fork="!!caps?.fork"
    @copy="emit('copy', showUserMessage(e.user.text).text)"
    @edit="emit('edit', e.user)"
    @fork="emit('fork', e.user.id)"
  />
  <pre v-else-if="e.text && output !== null" class="ir__output">{{ output }}</pre>
  <MarkdownText v-else-if="e.text" :text="e.text.text" />
  <ThoughtRow v-else-if="e.thought" :text="e.thought.text" :duration-ms="e.thought.durationMs" />
  <ToolRow v-else-if="e.tool" :tool="e.tool" :streamed="toolOutput(e.tool.id)" @stop-task="(id) => emit('stopTask', id)" />
  <PlanRow v-else-if="e.plan" :plan="e.plan" />
  <RequestCard
    v-else-if="e.request"
    :request="e.request"
    :update="item.update"
    :agent-name="agentName"
    @respond="(r) => emit('respond', r)"
  />
  <SubagentRow v-else-if="e.subagent" :run="e.subagent" @open="emit('openSubagent', e.subagent.id)" @stop-task="(id) => emit('stopTask', id)" />
  <HookRow v-else-if="e.hook" :hook="e.hook" />
  <TurnRow v-else-if="e.turn" :turn="e.turn" :time="e.time" />
  <NoticeRow v-else-if="e.notice" :notice="e.notice" />
  <div v-else-if="e.review" class="ir__review">
    <div class="ag-muted">{{ t('agentWorkspace.review.result') }}</div>
    <MarkdownText :text="e.review.text" />
  </div>
  <NoticeRow v-else-if="e.goal" :notice="{ kind: AgentNoticeKind.AGENT_NOTICE_KIND_GOAL_SET, text: e.goal.objective, count: 0 }" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { AgentNoticeKind, type AgentUserMessage, type RespondAgentRequestRequest } from '@/types/v1/agent'
import type { AgentCapabilities } from '@/types/v1/agent_setting'
import type { ConvItem } from '../useThread'
import { commandOutputOf, showUserMessage } from './messageNotation'
import HookRow from './HookRow.vue'
import MarkdownText from './MarkdownText.vue'
import NoticeRow from './NoticeRow.vue'
import PlanRow from './PlanRow.vue'
import RequestCard from './RequestCard.vue'
import SubagentRow from './SubagentRow.vue'
import ThoughtRow from './ThoughtRow.vue'
import ToolRow from './ToolRow.vue'
import TurnRow from './TurnRow.vue'
import UserRow from './UserRow.vue'

defineOptions({ name: 'ItemRow' })

const props = defineProps<{
  item: ConvItem
  agentName: string
  caps: AgentCapabilities | undefined
  toolOutput: (toolId: string) => string
}>()
const emit = defineEmits<{
  respond: [r: Omit<RespondAgentRequestRequest, 'id'>]
  stopTask: [taskId: string]
  copy: [text: string]
  edit: [message: AgentUserMessage]
  fork: [messageId: string]
  openSubagent: [id: string]
}>()

const { t } = useI18n()
const e = computed(() => props.item.event)
/** Claude Code 里直接跑的命令的输出：按原样的等宽文字显示 */
const output = computed(() => (e.value.text ? commandOutputOf(e.value.text.text) : null))
</script>

<style scoped lang="scss">
.ir__output {
  margin: 0;
  padding: 10px 12px;
  overflow-x: auto;
  border-radius: 10px;
  font-family: var(--m-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
  font-size: 12px;
  line-height: 1.6;
  white-space: pre;
  color: var(--m-ink2);
  background: var(--m-s2);
}

.ir__review {
  padding: 10px 12px;
  border: 1px solid var(--m-line);
  border-radius: 10px;
}
</style>
