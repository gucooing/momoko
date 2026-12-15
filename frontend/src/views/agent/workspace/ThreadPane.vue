<!-- 打开的一个会话：对话、输入框（模型旁边是上下文用量）。改账户和选项马上交给会话；改旧消息时按 Agent 自己能做的退回（对话、文件）再发，
     什么都不能退回的放回输入框；复刻成新会话后切过去。 -->
<template>
  <div class="tp">
    <ConversationView
      :key="thread.id"
      :thread="state"
      :agent-name="thread.agentName"
      :caps="agent?.capabilities"
      :forked-from="thread.forkedFrom"
      @edit="edit"
      @fork="fork"
      @open-subagent="(id) => emit('openSubagent', id)"
    />

    <MessageComposer
      ref="composer"
      :placeholder="t('agentWorkspace.composer.placeholder', { agent: thread.agentName })"
      :agent="agent"
      :accounts="accounts"
      :account="shownAccount"
      :options="shownOptions"
      :running="running"
      :can-steer="!!agent?.capabilities?.steer"
      :queue="state.live.value?.queue ?? []"
      :commands="state.live.value?.commands ?? []"
      :on-send="send"
      @stop="state.interrupt()"
      @withdraw="withdraw"
      @send-now="sendNow"
      @choose="updateOptions"
    >
      <template #status>
        <ContextMeter
          :level="state.live.value?.context"
          :read="agent?.capabilities?.contextUsage ? state.contextUsage : undefined"
        />
      </template>
    </MessageComposer>

    <RewindDialog
      v-if="rewinding"
      :thread="state"
      :message="rewinding"
      :caps="agent?.capabilities"
      @close="rewinding = null"
      @done="onRewound"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  AgentRunStatus,
  type AgentAttachment,
  type AgentThread,
  type AgentUserMessage,
} from '@/types/v1/agent'
import { AgentOptions, type AgentAccountChoice, type AgentChoice } from '@/types/v1/agent_setting'
import ContextMeter from './conversation/ContextMeter.vue'
import MessageComposer from './conversation/MessageComposer.vue'
import ConversationView from './conversation/ConversationView.vue'
import RewindDialog from './conversation/RewindDialog.vue'
import { showUserMessage } from './conversation/messageNotation'
import type { ThreadState } from './useThread'
import { useThreadActions } from './useWorkspace'

defineOptions({ name: 'ThreadPane' })

const props = defineProps<{
  thread: AgentThread
  state: ThreadState
  agent: AgentChoice | undefined
  accounts: AgentAccountChoice[]
}>()
const emit = defineEmits<{ forked: [thread: AgentThread]; openSubagent: [id: string] }>()

const { t } = useI18n()
const actions = useThreadActions()
const state = props.state
const composer = ref<InstanceType<typeof MessageComposer>>()
const rewinding = ref<AgentUserMessage | null>(null)
const emptyOptions = AgentOptions.fromJSON({})

/** 把工作目录里的文件（或其中几行，Agent 认这种写法时）引用到消息里 */
defineExpose({
  mention: (path: string, from = 0, to = 0) => composer.value?.addPath(path, from, to),
  lineMentions: computed(() => !!props.agent?.capabilities?.lineMentions),
})

const running = computed(() => {
  const s = state.live.value?.status
  return (
    !!s &&
    s !== AgentRunStatus.AGENT_RUN_STATUS_IDLE &&
    s !== AgentRunStatus.AGENT_RUN_STATUS_UNSPECIFIED
  )
})

const send = async (text: string, attachments: AgentAttachment[], steer: boolean) => {
  if (steer) {
    await state.steer(text, attachments)
    feedback.success(t('agentWorkspace.composer.steered'))
  } else await state.send(text, attachments)
}

const withdraw = async (id: string) => {
  await state.withdraw(id)
  feedback.success(t('agentWorkspace.composer.withdrawn'))
}

const sendNow = async (id: string) => {
  await state.sendNow(id)
  if (props.agent?.capabilities?.steer) feedback.success(t('agentWorkspace.composer.steered'))
}

// 刚选的账号和选项：服务器改好、列表刷新回来之前先按它显示（不然滑块这些会先跳回旧值再跳过去）；没改成就退回去
const pending = ref<{ account: string; options: AgentOptions } | null>(null)
const savedAccount = computed(() => props.thread.account?.accountId ?? '')
const savedOptions = computed(() => props.thread.options ?? emptyOptions)
const shownAccount = computed(() => pending.value?.account ?? savedAccount.value)
const shownOptions = computed(() => pending.value?.options ?? savedOptions.value)
const sameOptions = (a: AgentOptions, b: AgentOptions) => JSON.stringify(AgentOptions.toJSON(a)) === JSON.stringify(AgentOptions.toJSON(b))
watch([savedAccount, savedOptions], () => {
  const p = pending.value
  if (p && p.account === savedAccount.value && sameOptions(p.options, savedOptions.value)) pending.value = null
})

const updateOptions = async (accountId: string, options: AgentOptions) => {
  pending.value = { account: accountId, options }
  try {
    await actions.updateOptions(props.thread.id, { accountId }, options)
  } catch {
    pending.value = null
  }
}

// 改旧消息：Agent 能退回对话或还原文件的打开退回；都不能的放回输入框作为新消息
const edit = (m: AgentUserMessage) => {
  const caps = props.agent?.capabilities
  if (caps?.rewindConversation || caps?.rewindFiles) {
    rewinding.value = m
    return
  }
  composer.value?.putBack(showUserMessage(m.text).text)
  feedback.info(t('agentWorkspace.composer.putBack'))
}

const onRewound = (files: string[], conversation: boolean) => {
  rewinding.value = null
  feedback.success(conversation ? t('agentWorkspace.rewind.done') : t('agentWorkspace.rewind.filesDone', { n: files.length }))
}

const fork = async (messageId: string) => {
  const forked = await state.fork(messageId)
  feedback.success(t('agentWorkspace.fork.done'))
  emit('forked', forked)
}
</script>

<style scoped lang="scss">
.tp {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
</style>
