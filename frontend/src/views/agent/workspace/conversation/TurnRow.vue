<!-- 一轮结束：结束的时间、用了多久、输入和输出多少 token、缓存命中率、输出速度、改了几个文件；被停下、到了花费上限的说明。
     出错时上面一张卡片：标题按 Agent 报的错误类型写（认不出的写「这一轮出错了」），带上游的 HTTP 状态码；
     下面是 Agent 给的原话，长了先收起、能展开，能复制。 -->
<template>
  <div class="tr">
    <div v-if="failed" class="tr__card" role="alert">
      <UIcon name="i-lucide-circle-alert" class="tr__icon" />
      <div class="tr__body">
        <div class="tr__title">
          <strong>{{ errorTitle }}</strong>
          <span v-if="turn.errorStatus" class="tr__code ag-mono">HTTP {{ turn.errorStatus }}</span>
          <span class="ag-grow" />
          <button
            v-if="turn.error"
            type="button"
            class="ag-icon-btn tr__copy"
            :title="t('agentWorkspace.common.copy')"
            :aria-label="t('agentWorkspace.common.copy')"
            @click="copy"
          >
            <UIcon name="i-lucide-copy" />
          </button>
        </div>
        <p v-if="turn.error" class="tr__msg ag-mono" :class="{ 'is-clamped': long && !expanded }">{{ turn.error }}</p>
        <button v-if="long" type="button" class="ag-link tr__more" @click="expanded = !expanded">
          {{ expanded ? t('agentWorkspace.turn.collapse') : t('agentWorkspace.turn.expand') }}
        </button>
      </div>
    </div>
    <div class="tn">
      <span v-if="turn.status !== AgentTurnStatus.AGENT_TURN_STATUS_COMPLETED && !failed">{{ t(`agentWorkspace.turn.status.${turn.status}`) }}</span>
      <span v-if="time">{{ clock(time) }}</span>
      <span v-if="turn.durationMs">{{ formatDuration(turn.durationMs) }}</span>
      <template v-if="usage">
        <span>{{ t('agentWorkspace.turn.input', { n: num(usage.input) }) }}</span>
        <span>{{ t('agentWorkspace.turn.output', { n: num(usage.output) }) }}</span>
        <span v-if="usage.cacheRate !== null">{{ t('agentWorkspace.turn.cache', { n: usage.cacheRate.toFixed(2) }) }}</span>
        <span v-if="usage.speed !== null">{{ t('agentWorkspace.turn.speed', { n: usage.speed.toFixed(1) }) }}</span>
      </template>
      <span v-if="turn.files.length" :title="turn.files.join('\n')">{{ t('agentWorkspace.turn.files', { n: turn.files.length }) }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { copyTextToClipboard } from '@/utils/file'
import { AgentTurnStatus, type AgentTurn } from '@/types/v1/agent'
import { formatDuration } from '../../format'

defineOptions({ name: 'TurnRow' })

const props = defineProps<{ turn: AgentTurn; time: Date | undefined }>()
const { t, locale } = useI18n()

// —— 出错 ——
const failed = computed(() => props.turn.status === AgentTurnStatus.AGENT_TURN_STATUS_FAILED)
// Agent 报的错误类型（Codex 的 codexErrorInfo）里认得的，标题写成能看懂的话
const KNOWN_ERRORS = [
  'contextWindowExceeded', 'sessionBudgetExceeded', 'usageLimitExceeded', 'apiKeySpendLimitExceeded', 'projectSpendLimitExceeded',
  'organizationSpendLimitExceeded', 'rateLimitExceeded', 'flexUnavailable', 'serverOverloaded', 'modelNotFound',
  'policyCapacityUnavailable', 'cyberPolicy', 'bioPolicy', 'misalignmentPolicyViolation', 'tooManyDenials', 'internalServerError',
  'unauthorized', 'badRequest', 'sandboxError', 'httpConnectionFailed', 'responseStreamConnectionFailed', 'responseStreamDisconnected',
  'responseTooManyFailedAttempts', 'inferenceHookDenied',
]
const errorTitle = computed(() =>
  KNOWN_ERRORS.includes(props.turn.errorKind) ? t(`agentWorkspace.turn.errors.${props.turn.errorKind}`) : t('agentWorkspace.turn.errors.other'),
)
/** 原话长了先收起 */
const long = computed(() => props.turn.error.length > 240 || props.turn.error.split('\n').length > 3)
const expanded = ref(false)
const copy = async () => {
  await copyTextToClipboard(props.turn.error)
  feedback.success(t('agentWorkspace.common.copied'))
}

const num = (n: number) => new Intl.NumberFormat(locale.value, { notation: 'compact', maximumFractionDigits: 1 }).format(n)

// 结束的时间：今天的只写时分秒
const clock = (d: Date) =>
  d.toDateString() === new Date().toDateString()
    ? d.toLocaleTimeString(locale.value, { hour12: false })
    : d.toLocaleString(locale.value, { hour12: false, month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit' })

// 输入算上缓存读、缓存写的；缓存率是缓存读占输入的多少；速度是输出 token 除以请求模型的时间（不报时用整轮的时间）
const usage = computed(() => {
  const u = props.turn.usage
  if (!u || (!u.input && !u.output)) return null
  const input = u.input + u.cacheRead + u.cacheWrite
  const ms = props.turn.apiDurationMs || props.turn.durationMs
  return {
    input,
    output: u.output,
    cacheRate: input > 0 ? (u.cacheRead / input) * 100 : null,
    speed: ms > 0 && u.output > 0 ? u.output / (ms / 1000) : null,
  }
})
</script>

<style scoped lang="scss">
.tr {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.tr__card {
  display: flex;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid color-mix(in srgb, var(--m-bad) 35%, transparent);
  border-radius: 12px;
  background: var(--m-badSoft);
}

.tr__icon {
  flex: none;
  margin-top: 2px;
  font-size: 16px;
  color: var(--m-bad);
}

.tr__body {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-direction: column;
  gap: 4px;
}

.tr__title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 24px;

  strong {
    font-size: 13px;
    font-weight: 600;
    color: var(--m-bad);
  }
}

.tr__code {
  padding: 0 6px;
  border-radius: 6px;
  font-size: 11px;
  line-height: 18px;
  color: var(--m-bad);
  background: color-mix(in srgb, var(--m-bad) 14%, transparent);
}

.tr__copy {
  width: 24px;
  height: 24px;
}

.tr__msg {
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  color: var(--m-ink2);

  &.is-clamped {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
  }
}

.tr__more {
  align-self: flex-start;
  font-size: 12px;
}

.tn {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 10px;
  font-size: 11.5px;
  color: var(--m-ink2);
}
</style>
