<!-- 从别的 Agent 导入配置到这个 Agent：打开就让它找可以导入的，全部默认勾上；导入写进它自己的配置，原来那边不动。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="t('agentSettings.import.title', { name: agent.name })"
    :width="600"
    :show-footer="false"
    @update:model-value="emit('close')"
  >

    <p v-if="phase === 'scan'" class="ag-hint ag-busy">{{ t('agentSettings.import.scanning') }}</p>
    <p v-else-if="phase === 'none'" class="ag-hint">{{ t('agentSettings.import.none') }}</p>
    <div v-else class="ag-card">
      <label v-for="item in items" :key="item.key" class="ag-row im__row">
        <span class="ag-row__line">
          <input
            type="checkbox"
            :checked="picked.has(item.key)"
            :disabled="phase !== 'pick'"
            @change="toggle(item.key)"
          />
          <span class="ag-row__name">{{ item.description || item.kind }}</span>
          <span class="ag-tag">{{ item.kind }}</span>
        </span>
        <span v-if="item.source" class="ag-row__sub ag-mono ag-ellipsis">{{ item.source }}</span>
      </label>
    </div>
    <p v-if="phase === 'done'" class="ag-ok-text">{{ t('agentSettings.import.done', { n: imported, name: agent.name }) }}</p>
    <p v-if="error" class="ag-error" role="alert">{{ error }}</p>

    <div class="im__foot">
      <template v-if="phase === 'pick'">
        <button type="button" class="ag-btn" @click="emit('close')">{{ t('agentSettings.common.cancel') }}</button>
        <button type="button" class="ag-btn ag-btn--primary" @click="run">
          {{ t('agentSettings.import.apply', { n: picked.size }) }}
        </button>
      </template>
      <button v-else-if="phase === 'scan' || phase === 'run'" type="button" class="ag-btn" @click="emit('close')">
        {{ phase === 'run' ? t('agentSettings.import.background') : t('agentSettings.common.cancel') }}
      </button>
      <button v-else type="button" class="ag-btn ag-btn--primary" @click="emit('close')">
        {{ phase === 'done' ? t('agentSettings.import.finish') : t('agentSettings.common.close') }}
      </button>
    </div>
  </FormDialog>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import type { Agent } from '@/types/v1/agent_setting'
import { useAgentImport } from './useAgents'

defineOptions({ name: 'ImportDialog' })

const props = defineProps<{ agent: Agent }>()
const emit = defineEmits<{ close: [] }>()

const { t } = useI18n()
const { phase, items, picked, imported, toggle, apply } = useAgentImport(props.agent.id)
const error = ref('')

const run = async () => {
  if (!picked.value.size) {
    error.value = t('agentSettings.import.pickOne')
    return
  }
  error.value = ''
  const name = props.agent.name
  const n = await apply()
  feedback.success(t('agentSettings.import.toast', { name, n }))
}
</script>

<style scoped lang="scss">
.im__row {
  cursor: pointer;
}

.im__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 16px;
}
</style>
