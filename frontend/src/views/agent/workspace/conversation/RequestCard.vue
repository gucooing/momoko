<!-- Agent 要你批准或回答的事：跑命令、改文件、用工具、按计划开始、提问、要沙箱外的权限。等着时给按钮（Agent 给了哪些决定就有哪些），
     回应过的换成一行说明。 -->
<template>
  <div class="rc" :class="{ 'is-waiting': !update }">
    <div class="rc__title">
      <UIcon :name="icon" class="rc__icon" />
      <span>{{ title }}</span>
    </div>

    <template v-if="request.kind === AgentRequestKind.AGENT_REQUEST_KIND_PLAN">
      <MarkdownText v-if="request.plan" class="rc__plan" :text="request.plan" />
    </template>
    <template v-else-if="request.kind !== AgentRequestKind.AGENT_REQUEST_KIND_QUESTION">
      <pre v-if="request.command" class="ag-pre">{{ request.command }}</pre>
      <div v-if="request.path" class="ag-mono rc__path">{{ request.path }}</div>
      <pre v-if="request.diff" class="ag-pre rc__diff">{{ request.diff }}</pre>
      <p v-if="request.reason" class="ag-hint">{{ request.reason }}</p>
    </template>

    <!-- 回应过了 -->
    <p v-if="update" class="ag-muted rc__done">{{ doneText }}</p>

    <QuestionCard
      v-else-if="request.kind === AgentRequestKind.AGENT_REQUEST_KIND_QUESTION"
      :questions="request.questions"
      @answer="(answers) => answer({ answers })"
      @skip="answer({ decision: AgentDecision.AGENT_DECISION_DENY })"
    />

    <template v-else-if="request.kind === AgentRequestKind.AGENT_REQUEST_KIND_PERMISSIONS">
      <div class="rc__perms" role="group" :aria-label="t('agentWorkspace.request.permsAria')">
        <label v-for="(p, i) in request.permissions" :key="i" class="rc__perm">
          <input v-model="grantedIdx" type="checkbox" :value="i" />
          <span class="ag-muted rc__kind">{{ t(`agentWorkspace.request.permKinds.${p.kind}`) }}</span>
          <span class="ag-mono">{{ p.target }}</span>
        </label>
      </div>
      <div class="ag-seg" role="group" :aria-label="t('agentWorkspace.request.scope')">
        <button type="button" :aria-pressed="scope === AgentPermissionScope.AGENT_PERMISSION_SCOPE_TURN" @click="scope = AgentPermissionScope.AGENT_PERMISSION_SCOPE_TURN">
          {{ t('agentWorkspace.request.scopeTurn') }}
        </button>
        <button type="button" :aria-pressed="scope === AgentPermissionScope.AGENT_PERMISSION_SCOPE_SESSION" @click="scope = AgentPermissionScope.AGENT_PERMISSION_SCOPE_SESSION">
          {{ t('agentWorkspace.request.scopeSession') }}
        </button>
      </div>
      <div class="rc__btns">
        <button type="button" class="ag-btn ag-btn--primary ag-btn--sm" @click="grant">{{ t('agentWorkspace.request.grant') }}</button>
        <button type="button" class="ag-link ag-link--danger" @click="answer({ decision: AgentDecision.AGENT_DECISION_DENY })">{{ t('agentWorkspace.request.deny') }}</button>
      </div>
    </template>

    <template v-else>
      <div class="rc__btns">
        <button
          v-for="d in request.decisions.filter((x) => x !== AgentDecision.AGENT_DECISION_DENY && x !== AgentDecision.AGENT_DECISION_CANCEL)"
          :key="d"
          type="button"
          :class="['ag-btn', 'ag-btn--sm', d === primary ? 'ag-btn--primary' : '']"
          @click="answer({ decision: d })"
        >
          {{ decisionLabel(d) }}
        </button>
        <button v-if="request.kind === AgentRequestKind.AGENT_REQUEST_KIND_PLAN" type="button" class="ag-btn ag-btn--sm" :aria-expanded="revising" @click="revising = !revising">
          {{ t('agentWorkspace.request.revise') }}
        </button>
        <button v-if="request.decisions.includes(AgentDecision.AGENT_DECISION_DENY) && request.kind !== AgentRequestKind.AGENT_REQUEST_KIND_PLAN" type="button" class="ag-link ag-link--danger" @click="answer({ decision: AgentDecision.AGENT_DECISION_DENY })">
          {{ t('agentWorkspace.request.deny') }}
        </button>
      </div>
      <div v-if="revising" class="rc__revise">
        <input v-model="feedbackText" class="ag-input" :placeholder="t('agentWorkspace.request.revisePlaceholder')" :aria-label="t('agentWorkspace.request.reviseAria')" @keydown.enter="revise" @keydown.esc="revising = false" />
        <button type="button" class="ag-btn ag-btn--primary ag-btn--sm" @click="revise">{{ t('agentWorkspace.request.send') }}</button>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  AgentDecision,
  AgentPermissionScope,
  AgentRequestKind,
  AgentRequestOutcome,
  type AgentRequest,
  type AgentRequestUpdate,
  type RespondAgentRequestRequest,
} from '@/types/v1/agent'
import MarkdownText from './MarkdownText.vue'
import QuestionCard from './QuestionCard.vue'

defineOptions({ name: 'RequestCard' })

const props = defineProps<{ request: AgentRequest; update?: AgentRequestUpdate; agentName: string }>()
const emit = defineEmits<{ respond: [r: Omit<RespondAgentRequestRequest, 'id'>] }>()

const { t } = useI18n()
const revising = ref(false)
const feedbackText = ref('')
const grantedIdx = ref<number[]>(props.request.permissions.map((_, i) => i))
const scope = ref(AgentPermissionScope.AGENT_PERMISSION_SCOPE_TURN)

const ICONS: Record<string, string> = {
  [AgentRequestKind.AGENT_REQUEST_KIND_PLAN]: 'i-lucide-list-checks',
  [AgentRequestKind.AGENT_REQUEST_KIND_QUESTION]: 'i-lucide-message-circle-question',
}
const icon = computed(() => ICONS[props.request.kind] ?? 'i-lucide-shield-alert')
const title = computed(() => t(`agentWorkspace.request.titles.${props.request.kind}`, { agent: props.agentName, tool: props.request.tool }))
// 计划默认「自动接受编辑」开始，别的默认「允许这一次」
const primary = computed(() =>
  props.request.decisions.includes(AgentDecision.AGENT_DECISION_PLAN_ACCEPT_EDITS) ? AgentDecision.AGENT_DECISION_PLAN_ACCEPT_EDITS : AgentDecision.AGENT_DECISION_ALLOW,
)

const decisionLabel = (d: AgentDecision) => {
  if (props.request.kind === AgentRequestKind.AGENT_REQUEST_KIND_PLAN) return t(`agentWorkspace.request.plan.${d}`)
  if (d === AgentDecision.AGENT_DECISION_ALLOW_ALWAYS && props.request.rule) return t('agentWorkspace.request.alwaysRule', { rule: props.request.rule })
  return t(`agentWorkspace.request.decisions.${d}`)
}

const empty: Omit<RespondAgentRequestRequest, 'id'> = {
  requestId: '',
  decision: AgentDecision.AGENT_DECISION_UNSPECIFIED,
  answers: [],
  feedback: '',
  granted: [],
  scope: AgentPermissionScope.AGENT_PERMISSION_SCOPE_UNSPECIFIED,
}
const answer = (patch: Partial<Omit<RespondAgentRequestRequest, 'id'>>) =>
  emit('respond', { ...empty, decision: AgentDecision.AGENT_DECISION_ALLOW, ...patch, requestId: props.request.id })

const revise = () => {
  if (!feedbackText.value.trim()) {
    feedback.warning(t('agentWorkspace.request.reviseEmpty'))
    return
  }
  answer({ decision: AgentDecision.AGENT_DECISION_DENY, feedback: feedbackText.value.trim() })
}

const grant = () =>
  answer({ granted: grantedIdx.value.map((i) => props.request.permissions[i]!).filter(Boolean), scope: scope.value })

const doneText = computed(() => {
  const u = props.update
  if (!u) return ''
  if (u.outcome === AgentRequestOutcome.AGENT_REQUEST_OUTCOME_CANCELLED) return t('agentWorkspace.request.cancelled')
  if (u.outcome === AgentRequestOutcome.AGENT_REQUEST_OUTCOME_WITHDRAWN) return t('agentWorkspace.request.withdrawn')
  if (u.answers.length) return t('agentWorkspace.request.answered', { answers: u.answers.map((a) => a.values.join(t('agentWorkspace.common.listSep'))).join('；') })
  if (u.feedback) return t('agentWorkspace.request.revised', { text: u.feedback })
  if (props.request.kind === AgentRequestKind.AGENT_REQUEST_KIND_QUESTION && u.decision === AgentDecision.AGENT_DECISION_DENY) return t('agentWorkspace.request.skipped')
  if (props.request.kind === AgentRequestKind.AGENT_REQUEST_KIND_PLAN && u.decision !== AgentDecision.AGENT_DECISION_DENY) return t(`agentWorkspace.request.planDone.${u.decision}`)
  if (u.granted.length) return t('agentWorkspace.request.granted', { n: u.granted.length })
  return t(`agentWorkspace.request.done.${u.decision}`)
})
</script>

<style scoped lang="scss">
.rc {
  padding: 12px 14px;
  border: 1px solid var(--m-line);
  border-radius: 12px;

  &.is-waiting {
    border-color: var(--m-warn);
    background: var(--m-warnSoft);
  }
}

.rc__title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-weight: 600;
}

.rc__icon {
  color: var(--m-warn);
}

.rc__plan {
  margin-top: 8px;
}

.rc__path {
  margin-top: 6px;
  font-size: 12px;
}

.rc__diff {
  max-height: 260px;
  overflow: auto;
}

.rc__done {
  margin: 8px 0 0;
  font-size: 12.5px;
}

.rc__btns,
.rc__revise {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
  flex-wrap: wrap;
}

.rc__perms {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 8px 0;
}

.rc__perm {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 34px;
  cursor: pointer;
}

.rc__kind {
  width: 32px;
}
</style>
