<!-- 钩子跑了一次：什么时候、命令、结果（拦下的标红），点开看输出。 -->
<template>
  <div class="hr">
    <button type="button" class="ag-link ag-link--plain hr__head" :aria-expanded="open" @click="open = !open">
      <UIcon :name="open ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" />
      <UIcon name="i-lucide-anchor" />
      {{ t('agentWorkspace.hook.title', { event: t(`agentSettings.hookEvents.${hook.event}`) }) }}
      <span class="ag-mono ag-ellipsis">{{ hook.name }}</span>
      <span :class="tone">{{ t(`agentWorkspace.hook.status.${hook.status}`) }}</span>
    </button>
    <pre v-if="open && hook.output" class="ag-pre">{{ hook.output }}</pre>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { AgentHookStatus, type AgentHookRun } from '@/types/v1/agent'

defineOptions({ name: 'HookRow' })

const props = defineProps<{ hook: AgentHookRun }>()
const { t } = useI18n()
const open = ref(false)
const tone = computed(() => {
  if (props.hook.status === AgentHookStatus.AGENT_HOOK_STATUS_PASSED) return 'hr__ok'
  if (props.hook.status === AgentHookStatus.AGENT_HOOK_STATUS_RUNNING) return 'ag-busy'
  return 'hr__bad'
})
</script>

<style scoped lang="scss">
.hr__head {
  max-width: 100%;
  font-size: 12px;
}

.hr__ok {
  color: var(--m-ok);
}

.hr__bad {
  color: var(--m-bad);
}
</style>
