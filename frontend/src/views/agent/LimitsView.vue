<!-- 官方账号的额度，设置和工作区共用（看的是同一份：Agent 检测结果里存的那一份）。一项一行：
     按时间窗口的（5 小时、每周、每月……）是用了百分之多少、横条和重置时间；按数量的是点数余额，或者花费上限的已用 / 上限
     （有百分比时也画横条）；重置卡是能用几张，有明细的列出标题、说明和到期时间。只区分整个账户和某一部分（额度桶、模型）。 -->
<template>
  <div class="lv">
    <div v-for="w in limits.windows" :key="`w/${w.minutes}/${w.scope}`" class="lv__item">
      <div class="lv__line">
        <span class="ag-ellipsis">{{ windowName(w) }}</span>
        <span class="lv__value">{{ Math.round(w.usedPercent) }}%</span>
      </div>
      <Meter :name="windowName(w)" :percent="w.usedPercent" />
      <span v-if="w.resetsAt" class="lv__small">{{ t('agentCommon.limits.resetsAt', { time: formatTime(w.resetsAt) }) }}</span>
    </div>

    <div v-for="a in shownAmounts" :key="`a/${a.kind}/${a.scope}`" class="lv__item">
      <div class="lv__line">
        <span class="ag-ellipsis">{{ amountName(a) }}</span>
        <span class="lv__value">{{ amountValue(a) }}</span>
      </div>
      <Meter v-if="a.usedPercent !== undefined && !a.unlimited" :name="amountName(a)" :percent="a.usedPercent" />
      <span v-if="a.resetsAt" class="lv__small">{{ t('agentCommon.limits.resetsAt', { time: formatTime(a.resetsAt) }) }}</span>
    </div>

    <div v-if="limits.resets" class="lv__item">
      <div class="lv__line">
        <span>{{ t('agentCommon.limits.resets') }}</span>
        <span class="lv__value">{{ t('agentCommon.limits.resetsCount', { n: limits.resets.available }) }}</span>
      </div>
      <div v-for="c in limits.resets.cards" :key="c.id" class="lv__card">
        <span class="ag-ellipsis">{{ c.title || t('agentCommon.limits.resetCard') }}</span>
        <span v-if="c.description" class="lv__small">{{ c.description }}</span>
        <span v-if="c.expiresAt" class="lv__small">{{ t('agentCommon.limits.expiresAt', { time: formatTime(c.expiresAt) }) }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, defineComponent, h } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  AgentLimitAmountKind,
  type AgentLimitAmount,
  type AgentLimits,
  type AgentLimitWindow,
} from '@/types/v1/agent_setting'
import { formatTime, usageTone } from './format'

defineOptions({ name: 'LimitsView' })

const props = defineProps<{ limits: AgentLimits }>()

const { t, locale } = useI18n()

const MINUTES_PER_HOUR = 60
const MINUTES_PER_DAY = 1440
const MINUTES_PER_WEEK = 10080
/** 28 到 31 天的窗口算「每月」 */
const MONTH = [28 * MINUTES_PER_DAY, 31 * MINUTES_PER_DAY]

/** 窗口的名字：「5 小时」「每周」「每月」，只算一部分的带上是哪部分（「每周 · Opus」） */
const windowName = (w: AgentLimitWindow) => {
  const m = w.minutes
  let name = ''
  if (m === MINUTES_PER_WEEK) name = t('agentCommon.limits.weekly')
  else if (m >= MONTH[0]! && m <= MONTH[1]!) name = t('agentCommon.limits.monthly')
  else if (m > 0 && m % MINUTES_PER_DAY === 0) name = t('agentCommon.limits.days', { n: m / MINUTES_PER_DAY })
  else if (m > 0 && m % MINUTES_PER_HOUR === 0) name = t('agentCommon.limits.hours', { n: m / MINUTES_PER_HOUR })
  else if (m > 0) name = t('agentCommon.limits.minutes', { n: m })
  return [name || (w.scope ? '' : t('agentCommon.limits.window')), w.scope].filter(Boolean).join(' · ')
}

const amountName = (a: AgentLimitAmount) => {
  const name = a.kind === AgentLimitAmountKind.AGENT_LIMIT_AMOUNT_KIND_BALANCE ? t('agentCommon.limits.balance') : t('agentCommon.limits.spend')
  return [name, a.scope].filter(Boolean).join(' · ')
}

// 金额照单位写：美元带 $，点数带「点」；单位不知道的只写数
const decimal = (s: string) => {
  const n = Number(s)
  return Number.isFinite(n) ? new Intl.NumberFormat(locale.value, { maximumFractionDigits: 2 }).format(n) : s
}
const money = (s: string, unit: string) => {
  if (unit === 'usd') return `$${decimal(s)}`
  if (unit === 'credit') return t('agentCommon.limits.credits', { n: decimal(s) })
  return decimal(s)
}

const amountValue = (a: AgentLimitAmount) => {
  if (a.kind === AgentLimitAmountKind.AGENT_LIMIT_AMOUNT_KIND_BALANCE) {
    return a.unlimited ? t('agentCommon.limits.unlimited') : money(a.balance, a.unit)
  }
  if (a.unlimited) return a.used ? `${money(a.used, a.unit)} · ${t('agentCommon.limits.unlimited')}` : t('agentCommon.limits.unlimited')
  if (a.used && a.limit) return `${money(a.used, a.unit)} / ${money(a.limit, a.unit)}`
  return a.usedPercent !== undefined ? `${Math.round(a.usedPercent)}%` : ''
}

/** 有东西可写的（余额报了数或者不限、花费上限报了已用或百分比） */
const shownAmounts = computed(() => props.limits.amounts.filter((a) => amountValue(a) !== ''))

/** 用了多少的横条（颜色按用了多少换档） */
const Meter = defineComponent({
  props: { name: { type: String, required: true }, percent: { type: Number, required: true } },
  setup(p) {
    return () =>
      h(
        'span',
        {
          class: ['ag-meter', 'lv__bar', `is-${usageTone(p.percent)}`],
          role: 'meter',
          'aria-valuenow': Math.round(p.percent),
          'aria-valuemin': 0,
          'aria-valuemax': 100,
          'aria-label': t('agentCommon.limits.meterAria', { name: p.name, n: Math.round(p.percent) }),
        },
        [h('span', { style: { width: `${Math.min(100, Math.max(0, p.percent))}%` } })],
      )
  },
})
</script>

<style scoped lang="scss">
.lv {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.lv__item {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.lv__line {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 22px;

  > :first-child {
    flex: 1;
    min-width: 0;
  }
}

.lv__value {
  flex: none;
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.lv__small {
  font-size: 12px;
  color: var(--m-ink2);
}

.lv__card {
  display: flex;
  flex-direction: column;
  gap: 1px;
  padding: 4px 0 4px 10px;
  border-left: 2px solid var(--m-line);
}

:deep(.lv__bar) {
  width: 100%;
  height: 4px;
}
</style>
