<!-- 用官方账号时各模型的最长上下文、最长输出：Agent 自己的默认不够时改（比如 Codex 默认 272k，模型能到 1m）。
     列的是上一次检测时 Agent 报的模型，加上设过、现在不在列表里的；只显示这个 Agent 能设的那几样。空为不设、用 Agent 自己的。
     启动会话时交给 Agent，不改它自己的配置；用官方账号在跑的会话重启后用上。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="t('agentSettings.limits.title', { name: agent.name })"
    :width="560"
    :loading="saving"
    :confirm-text="t('agentSettings.common.save')"
    @update:model-value="emit('close')"
    @confirm="save"
  >
    <p class="ag-hint">{{ t('agentSettings.limits.hint', { name: agent.name }) }}</p>
    <p v-if="!rows.length" class="ag-hint">{{ t('agentSettings.limits.noModels') }}</p>
    <div v-else class="ml__table" role="table" :aria-label="t('agentSettings.limits.title', { name: agent.name })">
      <div class="ml__row ml__head" role="row">
        <span role="columnheader">{{ t('agentSettings.limits.model') }}</span>
        <span v-if="caps?.contextLimit" role="columnheader">{{ t('agentSettings.wizard.contextWindow') }}</span>
        <span v-if="caps?.outputLimit" role="columnheader">{{ t('agentSettings.wizard.maxOutput') }}</span>
      </div>
      <div v-for="r in rows" :key="r.model" class="ml__row" role="row">
        <span class="ag-ellipsis" role="cell" :title="r.model">{{ r.name }}</span>
        <input
          v-if="caps?.contextLimit"
          v-model="r.context"
          class="ag-input ag-mono"
          role="cell"
          :aria-label="t('agentSettings.limits.contextAria', { model: r.name })"
          :placeholder="t('agentSettings.limits.agentDefault')"
        />
        <input
          v-if="caps?.outputLimit"
          v-model="r.output"
          class="ag-input ag-mono"
          role="cell"
          :aria-label="t('agentSettings.limits.outputAria', { model: r.name })"
          :placeholder="t('agentSettings.limits.agentDefault')"
        />
      </div>
    </div>
    <p v-if="error" class="ag-error" role="alert">{{ error }}</p>
  </FormDialog>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import type { Agent, AgentModelLimit } from '@/types/v1/agent_setting'
import { parseTokens, tokensText } from '../common/tokens'

defineOptions({ name: 'ModelLimitsDialog' })

const props = defineProps<{
  agent: Agent
  save: (limits: AgentModelLimit[]) => Promise<void>
}>()
const emit = defineEmits<{ close: [] }>()

const { t } = useI18n()
const caps = props.agent.capabilities
const saving = ref(false)
const error = ref('')

// 每个模型一行：Agent 报的模型在前，设过、现在不在列表里的接在后面
const known = props.agent.check?.models ?? []
const limitOf = (model: string) => props.agent.modelLimits.find((m) => m.model === model)
const rows = reactive(
  [
    ...known.map((m) => ({ model: m.id, name: m.name || m.id })),
    ...props.agent.modelLimits.filter((l) => !known.some((m) => m.id === l.model)).map((l) => ({ model: l.model, name: l.model })),
  ].map((r) => ({
    ...r,
    context: tokensText(limitOf(r.model)?.contextWindow ?? 0),
    output: tokensText(limitOf(r.model)?.maxOutput ?? 0),
  })),
)

const save = async () => {
  if (saving.value) return
  const limits: AgentModelLimit[] = []
  for (const r of rows) {
    const contextWindow = parseTokens(r.context)
    const maxOutput = parseTokens(r.output)
    if (contextWindow === null || maxOutput === null) {
      error.value = t('agentSettings.wizard.tokensInvalid', { value: contextWindow === null ? r.context : r.output })
      return
    }
    if (contextWindow || maxOutput) limits.push({ model: r.model, contextWindow, maxOutput })
  }
  saving.value = true
  error.value = ''
  try {
    await props.save(limits)
    emit('close')
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped lang="scss">
.ml__table {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 360px;
  overflow-y: auto;
}

.ml__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) repeat(2, 120px);
  align-items: center;
  gap: 8px;
  font-size: 13px;
}

.ml__head {
  font-size: 11.5px;
  color: var(--m-ink2);
}
</style>
