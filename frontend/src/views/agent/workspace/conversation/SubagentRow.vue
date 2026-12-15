<!-- 子 Agent：标题、用的定义、状态、进度；点它在侧边栏里看它自己的整段对话。在跑的能停下。 -->
<template>
  <div class="sr">
    <div class="sr__line">
      <button type="button" class="sr__head" @click="emit('open')">
        <UIcon name="i-lucide-bot" />
        <span class="ag-ellipsis sr__title">{{ run.title || run.definition }}</span>
        <span v-if="run.definition" class="ag-tag ag-mono">{{ run.definition }}</span>
        <span class="sr__state" :class="{ 'ag-busy': running }">{{ t(`agentWorkspace.subagent.status.${run.status}`) }}</span>
        <UIcon name="i-lucide-chevron-right" class="sr__chev" />
      </button>
      <button v-if="running && run.taskId" type="button" class="ag-link ag-link--danger sr__stop" @click="emit('stopTask', run.taskId)">
        {{ t('agentWorkspace.tool.stop') }}
      </button>
    </div>
    <p v-if="run.progress && run.progress !== run.title" class="sr__progress ag-muted">{{ run.progress }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { AgentSubagentStatus, type AgentSubagentRun } from '@/types/v1/agent'

defineOptions({ name: 'SubagentRow' })

const props = defineProps<{ run: AgentSubagentRun }>()
const emit = defineEmits<{ open: []; stopTask: [taskId: string] }>()

const { t } = useI18n()
const running = computed(() => props.run.status === AgentSubagentStatus.AGENT_SUBAGENT_STATUS_RUNNING)
</script>

<style scoped lang="scss">
.sr {
  position: relative;
  border: 1px solid var(--m-line);
  border-radius: 10px;
}

.sr__line {
  display: flex;
  align-items: center;
}

.sr__head {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  height: 34px;
  padding: 0 10px;
  border: 0;
  font-size: 12.5px;
  text-align: left;
  color: var(--m-ink);
  cursor: pointer;
  background: none;

  &:hover {
    background: var(--m-s2);
  }
}

.sr__title {
  flex: 1;
  min-width: 0;
}

.sr__state {
  font-size: 11.5px;
  color: var(--m-ink2);
}

.sr__chev {
  color: var(--m-ink2);
}

.sr__stop {
  flex: none;
  margin: 0 12px 0 4px;
}

.sr__progress {
  margin: 0 10px 8px 32px;
  font-size: 12px;
}
</style>
