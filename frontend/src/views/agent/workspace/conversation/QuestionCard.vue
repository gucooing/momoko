<!-- Agent 的提问：一题一页（单选、多选、可以自己写），最后确认一遍再提交；也能整组跳过。 -->
<template>
  <div class="qc">
    <div class="qc__tabs" role="tablist" :aria-label="t('agentWorkspace.question.tabs')">
      <button
        v-for="(q, i) in questions"
        :key="q.id || i"
        type="button"
        role="tab"
        :aria-selected="i === step"
        class="qc__tab"
        @click="step = i"
      >
        <UIcon :name="answered(i) ? 'i-lucide-check' : 'i-lucide-circle'" :class="{ 'qc__ok': answered(i) }" />
        {{ q.header || t('agentWorkspace.question.nth', { n: i + 1 }) }}
      </button>
      <button type="button" role="tab" class="qc__tab" :class="{ 'is-dim': !allAnswered }" :aria-selected="step === questions.length" @click="toReview">
        {{ t('agentWorkspace.question.review') }}
      </button>
      <span class="ag-grow" />
      <span class="ag-mono ag-muted">{{ Math.min(step + 1, questions.length) }} / {{ questions.length }}</span>
    </div>

    <template v-if="current">
      <p class="qc__q">{{ current.text }} <span v-if="current.multiple" class="ag-tag">{{ t('agentWorkspace.question.multiple') }}</span></p>
      <div class="qc__opts" :role="current.multiple ? 'group' : 'radiogroup'">
        <button
          v-for="(o, i) in current.options"
          :key="o.label"
          type="button"
          :role="current.multiple ? 'checkbox' : 'radio'"
          :aria-checked="picked(o.label)"
          class="qc__opt"
          @click="pick(o.label)"
        >
          <span class="ag-mono ag-muted">{{ i + 1 }}</span>
          <span class="qc__label">{{ o.label }} <span v-if="o.description" class="ag-muted">{{ o.description }}</span></span>
          <span v-if="picked(o.label)">✓</span>
        </button>
        <div v-if="current.other" class="qc__opt">
          <span class="ag-mono ag-muted">{{ current.options.length + 1 }}</span>
          <input v-model="others[step]" class="ag-input" :placeholder="t('agentWorkspace.question.other')" :aria-label="t('agentWorkspace.question.otherAria')" @input="onOther" @keydown.enter="next" />
        </div>
      </div>
    </template>
    <div v-else class="qc__review">
      <p>{{ t('agentWorkspace.question.confirm') }}</p>
      <div v-for="(q, i) in questions" :key="q.id || i" class="qc__rrow">
        <button type="button" class="ag-link ag-link--plain" @click="step = i">{{ q.text }}</button>
        <span>{{ valuesOf(i).join(t('agentWorkspace.common.listSep')) || t('agentWorkspace.question.unanswered') }}</span>
      </div>
    </div>

    <div class="qc__foot">
      <button v-if="step > 0" type="button" class="ag-btn ag-btn--sm" @click="step--">{{ t('agentWorkspace.question.prev') }}</button>
      <button type="button" class="ag-btn ag-btn--primary ag-btn--sm" @click="next">
        {{ step >= questions.length ? t('agentWorkspace.question.submit') : t('agentWorkspace.question.next') }}
      </button>
      <span class="ag-grow" />
      <button type="button" class="ag-link ag-link--plain" @click="emit('skip')">{{ t('agentWorkspace.question.skip') }}</button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentAnswer, AgentQuestion } from '@/types/v1/agent'

defineOptions({ name: 'QuestionCard' })

const props = defineProps<{ questions: AgentQuestion[] }>()
const emit = defineEmits<{ answer: [answers: AgentAnswer[]]; skip: [] }>()

const { t } = useI18n()
const step = ref(0)
const chosen = reactive<string[][]>(props.questions.map(() => []))
const others = reactive<string[]>(props.questions.map(() => ''))

const current = computed(() => props.questions[step.value])
const valuesOf = (i: number) => [...(chosen[i] ?? []), ...(others[i]?.trim() ? [others[i]!.trim()] : [])]
const answered = (i: number) => valuesOf(i).length > 0
const allAnswered = computed(() => props.questions.every((_, i) => answered(i)))
const picked = (label: string) => !!chosen[step.value]?.includes(label)

const pick = (label: string) => {
  const q = current.value
  if (!q) return
  const list = chosen[step.value] ?? []
  if (q.multiple) chosen[step.value] = list.includes(label) ? list.filter((x) => x !== label) : [...list, label]
  else {
    chosen[step.value] = [label]
    others[step.value] = ''
  }
}

// 单选时自己写的答案代替选项
const onOther = () => {
  if (!current.value?.multiple && others[step.value]?.trim()) chosen[step.value] = []
}

const toReview = () => {
  if (!allAnswered.value) {
    feedback.warning(t('agentWorkspace.question.answerAll'))
    return
  }
  step.value = props.questions.length
}

const next = () => {
  if (step.value >= props.questions.length) {
    emit('answer', props.questions.map((q, i) => ({ questionId: q.id, values: valuesOf(i) })))
    return
  }
  if (!answered(step.value)) {
    feedback.warning(t('agentWorkspace.question.pickOne'))
    return
  }
  if (step.value === props.questions.length - 1) toReview()
  else step.value++
}
</script>

<style scoped lang="scss">
.qc__tabs {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.qc__tab {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 26px;
  padding: 0 8px;
  border: 0;
  border-radius: 8px;
  font-size: 12px;
  cursor: pointer;
  background: none;

  &[aria-selected='true'] {
    background: var(--m-s2);
  }

  &.is-dim {
    opacity: 0.5;
  }
}

.qc__ok {
  color: var(--m-ok);
}

.qc__q {
  margin: 10px 0 8px;
  font-size: 13.5px;
}

.qc__opts {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.qc__opt {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 36px;
  padding: 0 10px;
  border: 1px solid var(--m-line);
  border-radius: 10px;
  text-align: left;
  cursor: pointer;
  background: var(--m-s);

  &[aria-checked='true'] {
    border-color: var(--m-p);
    background: var(--m-pSoft);
  }
}

.qc__label {
  flex: 1;
}

.qc__review {
  margin-top: 10px;
}

.qc__rrow {
  display: flex;
  gap: 10px;
  align-items: baseline;
}

.qc__foot {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 12px;
}
</style>
