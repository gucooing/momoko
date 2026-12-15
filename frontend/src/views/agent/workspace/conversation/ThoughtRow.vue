<!-- Agent 的思考：默认收起，点开看。 -->
<template>
  <div class="th">
    <button type="button" class="ag-link ag-link--plain" :aria-expanded="open" @click="open = !open">
      <UIcon :name="open ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" />
      {{ durationMs ? t('agentWorkspace.thought.withTime', { time: formatDuration(durationMs) }) : t('agentWorkspace.thought.title') }}
    </button>
    <div v-if="open" class="th__body">{{ text }}</div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatDuration } from '../../format'

defineOptions({ name: 'ThoughtRow' })

defineProps<{ text: string; durationMs: number }>()

const { t } = useI18n()
const open = ref(false)
</script>

<style scoped lang="scss">
.th__body {
  margin: 4px 0 0 6px;
  padding-left: 10px;
  border-left: 2px solid var(--m-line);
  font-size: 12.5px;
  line-height: 1.6;
  white-space: pre-wrap;
  color: var(--m-ink2);
}
</style>
