<!-- 计划：每一步一行，做完的打勾，正在做的打点。 -->
<template>
  <div class="pr">
    <div class="pr__head">{{ t('agentWorkspace.plan.title', { done, total: plan.steps.length }) }}</div>
    <div v-for="(s, i) in plan.steps" :key="i" class="pr__step" :class="{ 'is-done': s.status === AgentPlanStepStatus.AGENT_PLAN_STEP_STATUS_COMPLETED }">
      <span class="pr__mark">{{ markOf(s.status) }}</span>{{ s.text }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { AgentPlanStepStatus, type AgentPlan } from '@/types/v1/agent'

defineOptions({ name: 'PlanRow' })

const props = defineProps<{ plan: AgentPlan }>()
const { t } = useI18n()

const done = computed(() => props.plan.steps.filter((s) => s.status === AgentPlanStepStatus.AGENT_PLAN_STEP_STATUS_COMPLETED).length)
const markOf = (s: AgentPlanStepStatus) =>
  s === AgentPlanStepStatus.AGENT_PLAN_STEP_STATUS_COMPLETED ? '✓' : s === AgentPlanStepStatus.AGENT_PLAN_STEP_STATUS_IN_PROGRESS ? '•' : ''
</script>

<style scoped lang="scss">
.pr {
  padding: 10px 12px;
  border: 1px solid var(--m-line);
  border-radius: 10px;
}

.pr__head {
  margin-bottom: 6px;
  font-size: 11.5px;
  color: var(--m-ink2);
}

.pr__step {
  display: flex;
  gap: 8px;
  line-height: 1.7;

  &.is-done {
    color: var(--m-ink2);
  }
}

.pr__mark {
  flex: none;
  width: 10px;
  color: var(--m-ok);
}
</style>
