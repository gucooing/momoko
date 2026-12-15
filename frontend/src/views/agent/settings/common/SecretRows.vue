<!-- 名称 = 值 的几行（MCP 的环境变量、请求头）：值是密钥，存过的只给末四位，留空表示不改。 -->
<template>
  <div class="sr">
    <div v-for="(row, i) in rows" :key="i" class="sr__row">
      <input v-model="row.name" class="ag-input ag-mono" :placeholder="namePlaceholder" spellcheck="false" />
      <span class="ag-muted">=</span>
      <input
        v-model="row.value"
        class="ag-input ag-mono"
        type="password"
        autocomplete="off"
        :placeholder="row.valueLast4 ? t('agentSettings.secret.keep', { last4: row.valueLast4 }) : valuePlaceholder"
        :aria-label="t('agentSettings.secret.valueAria', { name: row.name || t('agentSettings.secret.thisRow') })"
      />
      <button type="button" class="ag-icon-btn" :aria-label="t('agentSettings.secret.removeRow')" @click="rows.splice(i, 1)">
        <UIcon name="i-lucide-trash-2" />
      </button>
    </div>
    <button type="button" class="ag-link" @click="rows.push({ name: '', value: '', valueLast4: '' })">
      <UIcon name="i-lucide-plus" />{{ t('agentSettings.secret.addRow') }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { AgentSecretEntry } from '@/types/v1/agent_setting'

defineOptions({ name: 'SecretRows' })

defineProps<{ namePlaceholder: string; valuePlaceholder: string }>()
const rows = defineModel<AgentSecretEntry[]>({ required: true })

const { t } = useI18n()
</script>

<style scoped lang="scss">
.sr {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
}

.sr__row {
  display: grid;
  grid-template-columns: 1fr auto 1.4fr auto;
  gap: 6px;
  align-items: center;
  width: 100%;
}
</style>
