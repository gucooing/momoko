<!-- 添加或修改一个 Momoko 加的钩子：什么时候跑、只管哪些工具（跟工具有关的时机才有）、命令、超时。修改时按 id 读出来。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="hookId ? t('agentSettings.hooks.editTitle') : t('agentSettings.hooks.addTitle')"
    :width="620"
    :loading="saving"
    :confirm-text="hookId ? t('agentSettings.common.save') : t('agentSettings.common.add')"
    @update:model-value="emit('close')"
    @confirm="submit"
  >
    <p v-if="loading" class="ag-hint ag-busy">{{ t('agentSettings.common.loading') }}</p>
    <template v-else>
      <div class="ag-field">
        <span class="ag-field__label">{{ t('agentSettings.hooks.when') }}</span>
        <div class="ag-options hd__events" role="radiogroup" :aria-label="t('agentSettings.hooks.when')">
          <button
            v-for="e in HOOK_EVENTS"
            :key="e"
            type="button"
            role="radio"
            class="ag-option"
            :aria-checked="draft.event === e"
            @click="draft.event = e"
          >
            <span class="ag-option__title">{{ t(`agentSettings.hookEvents.${e}`) }}</span>
          </button>
        </div>
      </div>
      <div v-if="TOOL_EVENTS.includes(draft.event)" class="ag-field">
        <label :for="`${uid}-matcher`">{{ t('agentSettings.hooks.matcher') }}</label>
        <input :id="`${uid}-matcher`" v-model="draft.matcher" class="ag-input ag-mono" :placeholder="t('agentSettings.hooks.matcherPlaceholder')" />
      </div>
      <div class="ag-field">
        <label :for="`${uid}-cmd`">{{ t('agentSettings.hooks.command') }}</label>
        <textarea :id="`${uid}-cmd`" v-model="draft.command" class="ag-textarea ag-mono" rows="3" :placeholder="t('agentSettings.hooks.commandPlaceholder')" @input="error = ''" />
      </div>
      <div class="ag-field">
        <label :for="`${uid}-timeout`">{{ t('agentSettings.hooks.timeout') }}</label>
        <input :id="`${uid}-timeout`" v-model="draft.timeout" class="ag-input hd__timeout" inputmode="numeric" :placeholder="t('agentSettings.hooks.timeoutDefault')" @input="error = ''" />
      </div>
      <p v-if="error" class="ag-error" role="alert">{{ error }}</p>
    </template>
  </FormDialog>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import { AgentHookEvent, type AgentHook } from '@/types/v1/agent_setting'
import { HOOK_EVENTS, TOOL_EVENTS } from './useHooks'

defineOptions({ name: 'HookDialog' })

const props = defineProps<{
  hookId: string
  detail: (id: string) => Promise<AgentHook>
  save: (h: AgentHook) => Promise<AgentHook>
}>()
const emit = defineEmits<{ close: []; saved: [hook: AgentHook, added: boolean] }>()

const { t } = useI18n()
const uid = useId()
const loading = ref(!!props.hookId)
const saving = ref(false)
const error = ref('')
const draft = reactive({
  event: AgentHookEvent.AGENT_HOOK_EVENT_POST_TOOL_USE as AgentHookEvent,
  matcher: '',
  command: '',
  timeout: '',
  enabled: true,
})

onMounted(async () => {
  if (!props.hookId) return
  const h = await props.detail(props.hookId)
  Object.assign(draft, { event: h.event, matcher: h.matcher, command: h.command, timeout: h.timeout ? String(h.timeout) : '', enabled: h.enabled })
  loading.value = false
})

const submit = async () => {
  if (saving.value || loading.value) return
  const timeout = draft.timeout.trim() ? Number(draft.timeout.trim()) : 0
  if (!draft.command.trim()) error.value = t('agentSettings.hooks.commandEmpty')
  else if (!Number.isInteger(timeout) || timeout < 0) error.value = t('agentSettings.hooks.timeoutInvalid')
  if (error.value) return
  saving.value = true
  try {
    const h: AgentHook = {
      id: props.hookId,
      event: draft.event,
      matcher: TOOL_EVENTS.includes(draft.event) ? draft.matcher.trim() : '',
      command: draft.command.trim(),
      timeout,
      enabled: draft.enabled,
    }
    emit('saved', await props.save(h), !props.hookId)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped lang="scss">
.hd__events {
  grid-template-columns: 1fr 1fr;
}

.hd__timeout {
  width: 140px;
}
</style>
