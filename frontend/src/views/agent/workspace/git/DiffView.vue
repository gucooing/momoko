<!-- 一个文件的改动（统一 diff）：加的绿、删的红；二进制或太大的只说一句。 -->
<template>
  <div class="dv">
    <p v-if="!diff" class="ag-hint ag-busy">{{ t('agentWorkspace.common.loading') }}</p>
    <p v-else-if="diff.binary" class="ag-hint">{{ t('agentWorkspace.git.binary') }}</p>
    <p v-else-if="diff.tooLarge" class="ag-hint">{{ t('agentWorkspace.git.tooLarge') }}</p>
    <pre v-else class="ag-pre dv__pre"><span v-for="(l, i) in lines" :key="i" :class="classOf(l)">{{ l }}
</span></pre>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentGitDiff } from '@/types/v1/agent_git'

defineOptions({ name: 'DiffView' })

const props = defineProps<{ diff: AgentGitDiff | null }>()
const { t } = useI18n()
const lines = computed(() => (props.diff?.patch ?? '').split('\n'))
const classOf = (l: string) => {
  if (l.startsWith('+') && !l.startsWith('+++')) return 'dv__add'
  if (l.startsWith('-') && !l.startsWith('---')) return 'dv__del'
  if (l.startsWith('@@')) return 'dv__hunk'
  return ''
}
</script>

<style scoped lang="scss">
.dv__pre {
  max-height: 420px;
  overflow: auto;
}

.dv__add {
  color: var(--m-ok);
}

.dv__del {
  color: var(--m-bad);
}

.dv__hunk {
  color: var(--m-a2);
}
</style>
