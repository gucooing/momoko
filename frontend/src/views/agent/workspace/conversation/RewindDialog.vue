<!-- 退回到这条消息那一轮开始前，只给 Agent 自己能做的：退回对话、还原文件（Agent 自己的文件检查点，先看会还原哪些），
     两样都能做的可以一起退回或只做一样。退回对话时改了这条消息，就退回后作为新消息发出去。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="t('agentWorkspace.rewind.title')"
    :width="560"
    :loading="running"
    :confirm-text="t('agentWorkspace.rewind.confirm')"
    @update:model-value="emit('close')"
    @confirm="submit"
  >
    <div v-if="choices.length > 1" class="ag-seg" role="group" :aria-label="t('agentWorkspace.rewind.what')">
      <button v-for="c in choices" :key="c" type="button" :aria-pressed="what === c" @click="what = c">
        {{ t(`agentWorkspace.rewind.choices.${c}`) }}
      </button>
    </div>

    <div v-if="withFiles" class="ag-field">
      <span class="ag-field__label">{{ t('agentWorkspace.rewind.files') }}</span>
      <p v-if="files === null" class="ag-hint ag-busy">{{ t('agentWorkspace.common.loading') }}</p>
      <p v-else-if="!files.length" class="ag-hint">{{ t('agentWorkspace.rewind.noFiles') }}</p>
      <div v-else class="rw__files">
        <div v-for="f in files" :key="f" class="ag-mono ag-ellipsis">{{ f }}</div>
      </div>
    </div>

    <div v-if="withConversation" class="ag-field">
      <label :for="uid">{{ t('agentWorkspace.rewind.text') }}</label>
      <textarea :id="uid" v-model="text" class="ag-textarea" rows="4" />
    </div>
    <p v-if="error" class="ag-error" role="alert">{{ error }}</p>
  </FormDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import type { AgentUserMessage } from '@/types/v1/agent'
import type { AgentCapabilities } from '@/types/v1/agent_setting'
import type { ThreadState } from '../useThread'
import { showUserMessage } from './messageNotation'

defineOptions({ name: 'RewindDialog' })

const props = defineProps<{ thread: ThreadState; message: AgentUserMessage; caps: AgentCapabilities | undefined }>()
const emit = defineEmits<{ close: []; done: [files: string[], conversation: boolean] }>()

const { t } = useI18n()
const uid = useId()

type What = 'both' | 'conversation' | 'files'
const choices = computed(() => {
  const out: What[] = []
  const conversation = !!props.caps?.rewindConversation
  const files = !!props.caps?.rewindFiles
  if (conversation && files) out.push('both')
  if (conversation) out.push('conversation')
  if (files) out.push('files')
  return out
})
const what = ref<What>(choices.value[0] ?? 'conversation')
const withFiles = computed(() => what.value !== 'conversation')
const withConversation = computed(() => what.value !== 'files')

const files = ref<string[] | null>(null)
// 改的是用户自己写的那段（Agent 记录里列出文件的写法不算）
const text = ref(showUserMessage(props.message.text).text)
const running = ref(false)
const error = ref('')

onMounted(async () => {
  if (!props.caps?.rewindFiles) return
  try {
    files.value = await props.thread.previewRewind(props.message.id)
  } catch (e) {
    files.value = []
    error.value = e instanceof Error ? e.message : String(e)
  }
})

const submit = async () => {
  if (running.value) return
  running.value = true
  error.value = ''
  try {
    const restored = await props.thread.rewind(
      props.message.id,
      { conversation: withConversation.value, files: withFiles.value },
      withConversation.value ? text.value.trim() : '',
      [],
    )
    emit('done', restored, withConversation.value)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    running.value = false
  }
}
</script>

<style scoped lang="scss">
.rw__files {
  max-height: 200px;
  overflow-y: auto;
  padding: 8px 10px;
  border-radius: 10px;
  font-size: 12px;
  background: var(--m-s2);
}
</style>
