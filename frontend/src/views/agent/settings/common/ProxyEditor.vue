<!-- 代理编辑器（Agent 的设置、第三方接口第 3 步共用）：节点、时区、语言，「测试代理」；
     走代理的进程在沙箱里跑，只经这个节点联网，不通就没网。只有 Linux 上有。 -->
<template>
  <div class="pe">
    <div class="ag-field">
      <label :for="nodeId">{{ t('agentSettings.proxy.node') }}</label>
      <textarea
        :id="nodeId"
        v-model="model.node"
        class="ag-textarea ag-mono"
        rows="4"
        :placeholder="t('agentSettings.proxy.nodePlaceholder')"
        :aria-invalid="!nodeOk"
        spellcheck="false"
        @input="emit('changed')"
      />
      <p v-if="!nodeOk" class="ag-error">{{ t('agentSettings.proxy.nodeInvalid') }}</p>
    </div>

    <template v-if="model.node.trim()">
      <div class="pe__pair">
        <div class="ag-field">
          <label :for="`${nodeId}-tz`">{{ t('agentSettings.proxy.timezone') }}</label>
          <input
            :id="`${nodeId}-tz`"
            v-model="model.timezone"
            class="ag-input ag-mono"
            :list="`${nodeId}-tzs`"
            :placeholder="t('agentSettings.proxy.sameAsServer')"
            :aria-invalid="!tzOk"
            @input="emit('changed')"
          />
          <datalist :id="`${nodeId}-tzs`"><option v-for="z in TIMEZONE_SUGGESTIONS" :key="z" :value="z" /></datalist>
        </div>
        <div class="ag-field">
          <label :for="`${nodeId}-lc`">{{ t('agentSettings.proxy.locale') }}</label>
          <input
            :id="`${nodeId}-lc`"
            v-model="model.locale"
            class="ag-input ag-mono"
            :list="`${nodeId}-lcs`"
            :placeholder="t('agentSettings.proxy.sameAsServer')"
            :aria-invalid="!localeOk"
            @input="emit('changed')"
          />
          <datalist :id="`${nodeId}-lcs`"><option v-for="l in LOCALE_SUGGESTIONS" :key="l" :value="l" /></datalist>
        </div>
      </div>
      <p v-if="!tzOk || !localeOk" class="ag-error">{{ !tzOk ? t('agentSettings.proxy.timezoneInvalid') : t('agentSettings.proxy.localeInvalid') }}</p>

      <div class="pe__test">
        <button type="button" class="ag-btn ag-btn--sm" :disabled="!nodeOk || testing" @click="emit('test')">
          <UIcon name="i-lucide-radar" :class="{ 'ag-busy': testing }" />{{ t('agentSettings.proxy.test') }}
        </button>
        <span v-if="result?.ok && result.response" class="ag-tag ag-tag--ok ag-mono" role="status">
          {{ t('agentSettings.proxy.testOk', { target: result.response.target, ms: result.response.latencyMs }) }}
        </span>
        <span v-else-if="result && !result.ok" class="ag-tag ag-tag--bad" role="status" :title="result.error">{{ t('agentSettings.proxy.testFail') }}</span>
      </div>
      <p v-if="result && !result.ok" class="ag-error ag-mono" role="alert">{{ result.error }}</p>
    </template>

    <div v-if="model.node.trim() && sandboxMissing" class="ag-note ag-note--warn">
      <UIcon name="i-lucide-triangle-alert" />
      <span>{{ t('agentSettings.proxy.sandboxMissing') }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentProxy } from '@/types/v1/agent_setting'
import { LOCALE_SUGGESTIONS, TIMEZONE_SUGGESTIONS, localeValid, nodeValid, timezoneValid, type ProxyTestResult } from './useSandbox'

defineOptions({ name: 'ProxyEditor' })

defineProps<{
  testing: boolean
  result: ProxyTestResult | null
  /** 沙箱要用的 sing-box 还没下载 */
  sandboxMissing: boolean
}>()
const emit = defineEmits<{ test: []; changed: [] }>()
const model = defineModel<AgentProxy>({ required: true })

const { t } = useI18n()
const nodeId = useId()

const nodeOk = computed(() => nodeValid(model.value.node))
const tzOk = computed(() => timezoneValid(model.value.timezone))
const localeOk = computed(() => localeValid(model.value.locale))
</script>

<style scoped lang="scss">
.pe__pair {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.pe__test {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 10px;
}
</style>
