<!-- 活动面板（打开的会话）：环境（Agent、账号、文件夹、分支）；使用情况，照 Claude 桌面版收起时只显示用得最多的那项额度，
     展开是官方账号的套餐和额度（时间窗口、点数余额、花费上限、重置卡，和设置里看的是同一份），和这个会话一共用的 token、
     缓存命中（第三方接口再加 Agent 估算的花费）；最下面是进行中的子智能体和任务，点了在侧边栏打开。
     数都是被动来的：额度是 Agent 随回复报、存在 Agent 那里的那一份（变了会推过来），token 和花费是会话实时状态里 Agent 报的累计数；
     只有用户点刷新时才去读一次额度。 -->
<template>
  <aside class="ap">
    <section class="ap__sec">
      <div class="ap__head">
        <span>{{ t('agentWorkspace.activity.env') }}</span>
        <span class="ag-grow" />
        <button type="button" class="ag-icon-btn" :aria-label="t('agentWorkspace.activity.close')" @click="emit('close')"><UIcon name="i-lucide-x" /></button>
      </div>
      <div class="ap__row">
        <UIcon :name="adapterIcon(thread.adapter)" />
        <span class="ag-ellipsis">{{ thread.agentName }}</span>
      </div>
      <div class="ap__row">
        <UIcon name="i-lucide-key-round" />
        <span class="ag-ellipsis">{{ thread.accountName || t('agentWorkspace.composer.local') }}</span>
      </div>
      <div class="ap__row">
        <UIcon :name="project ? 'i-lucide-folder' : 'i-lucide-house'" />
        <span class="ag-ellipsis">{{ project?.name ?? t('agentWorkspace.header.home') }}</span>
        <span class="ag-muted ag-mono ag-ellipsis ap__path">{{ thread.cwd }}</span>
      </div>
      <div v-if="project?.branch" class="ap__row">
        <UIcon name="i-lucide-git-branch" />
        <span class="ag-mono ag-ellipsis">{{ project.branch }}</span>
      </div>
    </section>

    <section v-if="limits || refreshLimits || tokens || cost" class="ap__sec">
      <button type="button" class="ap__toggle" :aria-expanded="usageOpen" @click="usageOpen = !usageOpen">
        <span>{{ t('agentWorkspace.activity.usage') }}</span>
        <UIcon :name="usageOpen ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" class="ap__chev" />
        <span class="ag-grow" />
        <template v-if="!usageOpen && top !== undefined">
          <span class="ag-muted ap__num">{{ Math.round(top) }}%</span>
          <PercentRing :percent="top" />
        </template>
      </button>

      <template v-if="usageOpen">
        <template v-if="limits || refreshLimits">
          <div class="ap__line ap__caption">
            <span class="ag-ellipsis">
              {{ t('agentWorkspace.activity.plan') }}<span v-if="limits?.plan" class="ap__plan"> · {{ limits.plan }}</span>
            </span>
            <button
              v-if="refreshLimits"
              type="button"
              class="ag-icon-btn ap__refresh"
              :disabled="refreshing"
              :aria-label="t('agentWorkspace.activity.refreshLimits')"
              :title="t('agentWorkspace.activity.refreshLimits')"
              @click="refresh"
            >
              <UIcon name="i-lucide-refresh-cw" :class="{ 'ag-busy': refreshing }" />
            </button>
          </div>
          <LimitsView v-if="limits" :limits="limits" />
          <p v-else class="ag-hint ap__hint">{{ t('agentWorkspace.activity.noLimits') }}</p>
        </template>

        <template v-if="tokens || cost">
          <div class="ap__line ap__caption">{{ t('agentWorkspace.activity.session') }}</div>
          <div v-if="tokens" class="ap__line">
            <span>{{ t('agentWorkspace.activity.tokens') }}</span>
            <span class="ap__num">{{ num(tokens) }}</span>
          </div>
          <div v-if="cacheHit !== null" class="ap__line">
            <span>{{ t('agentWorkspace.activity.cacheHit') }}</span>
            <span class="ap__num">{{ cacheHit }}%</span>
          </div>
          <div v-if="cost" class="ap__line">
            <span>{{ t('agentWorkspace.activity.cost') }}</span>
            <span class="ap__num">${{ cost.toFixed(2) }}</span>
          </div>
        </template>
      </template>
    </section>

    <section v-if="runningSubagents.length" class="ap__sec">
      <div class="ap__head">{{ t('agentWorkspace.activity.subagents') }}</div>
      <button v-for="r in runningSubagents" :key="r.id" type="button" class="ap__item" @click="emit('openSubagent', r.id)">
        <span class="ap__dot is-run" />
        <span class="ag-ellipsis">{{ r.title || r.definition }}</span>
        <span class="ag-grow" />
        <span class="ag-muted ap__state">{{ t(`agentWorkspace.subagent.status.${r.status}`) }}</span>
      </button>
    </section>

    <section v-if="runningTasks.length" class="ap__sec">
      <div class="ap__head">{{ t('agentWorkspace.activity.tasks') }}</div>
      <button v-for="task in runningTasks" :key="task.id" type="button" class="ap__item" @click="emit('openTask', task.id)">
        <span class="ap__dot is-run" />
        <span class="ag-ellipsis">{{ task.description || task.command || task.name }}</span>
      </button>
    </section>
  </aside>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { AgentSubagentStatus, AgentToolStatus, type AgentThread } from '@/types/v1/agent'
import type { AgentLimits, AgentProject } from '@/types/v1/agent_setting'
import { adapterIcon } from '../../format'
import LimitsView from '../../LimitsView.vue'
import PercentRing from '../PercentRing.vue'
import type { ThreadState } from '../useThread'

defineOptions({ name: 'ActivityPanel' })

const props = defineProps<{
  thread: AgentThread
  state: ThreadState
  project: AgentProject | undefined
  /** 官方账号的额度：Agent 那里存的那一份（还没报过为空）；用第三方接口的会话没有 */
  limits?: AgentLimits
  /** 用户点刷新时重新读额度；Agent 不报额度、用第三方接口的会话没有 */
  refreshLimits?: () => Promise<unknown>
}>()
const emit = defineEmits<{ openSubagent: [id: string]; openTask: [toolId: string]; close: [] }>()

const { t, locale } = useI18n()

// 数字用简写（中文是「万」）
const num = (n: number) => new Intl.NumberFormat(locale.value, { notation: 'compact', maximumFractionDigits: 1 }).format(n)

// —— 使用情况 ——
const usageOpen = ref(false)
/** 用的是 Agent 自己登录的官方账号（不是第三方接口） */
const official = computed(() => !props.thread.account?.accountId)
const live = computed(() => props.state.live.value)
/** 收起时显示的：用得最多的那项（时间窗口，和有上限的花费上限） */
const top = computed(() => {
  const l = props.limits
  const percents = [
    ...(l?.windows.map((w) => w.usedPercent) ?? []),
    ...(l?.amounts.filter((a) => !a.unlimited && a.usedPercent !== undefined).map((a) => a.usedPercent!) ?? []),
  ]
  return percents.length ? Math.max(...percents) : undefined
})

// 这个会话一共用的 token：输入（含缓存读、缓存写）加输出；缓存命中是缓存读占输入的多少
const usage = computed(() => live.value?.usage)
const tokens = computed(() => {
  const u = usage.value
  return u ? u.input + u.cacheRead + u.cacheWrite + u.output : 0
})
const cacheHit = computed(() => {
  const u = usage.value
  const input = u ? u.input + u.cacheRead + u.cacheWrite : 0
  return u && input > 0 ? Math.round((u.cacheRead / input) * 100) : null
})
/** Agent 估算的花费：第三方接口按量计费才有意义，官方账号看限额 */
const cost = computed(() => (!official.value && live.value?.costUsd ? live.value.costUsd : 0))

// 只有用户点了才去读；读到的存进 Agent 那里、推回来，面板跟着 limits 变
const refreshing = ref(false)
const refresh = async () => {
  if (!props.refreshLimits) return
  refreshing.value = true
  try {
    await props.refreshLimits()
  } finally {
    refreshing.value = false
  }
}

// —— 最下面只列进行中的子智能体和任务 ——
const runningSubagents = computed(() =>
  props.state.subagents.value.filter((r) => r.status === AgentSubagentStatus.AGENT_SUBAGENT_STATUS_RUNNING),
)
const runningTasks = computed(() =>
  props.state.tasks.value.filter(
    (x) => x.status === AgentToolStatus.AGENT_TOOL_STATUS_BACKGROUND || x.status === AgentToolStatus.AGENT_TOOL_STATUS_RUNNING,
  ),
)
</script>

<style scoped lang="scss">
.ap {
  display: flex;
  flex: none;
  flex-direction: column;
  min-width: 0;
  overflow-y: auto;
  border-left: 1px solid var(--m-line);
  background: var(--m-s);
}

.ap__sec {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 16px 16px;

  & + & {
    border-top: 1px solid var(--m-line);
  }
}

.ap__head {
  display: flex;
  align-items: center;
  height: 28px;
  font-weight: 600;
}

// 使用情况的标题行：整行能点，收起时右边是用得最多的限额
.ap__toggle {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0;
  border: 0;
  font-weight: 600;
  text-align: left;
  color: var(--m-ink);
  cursor: pointer;
  background: none;

  &:hover .ap__chev {
    color: var(--m-ink);
  }
}

.ap__chev {
  color: var(--m-ink2);
}

.ap__row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 26px;
}

.ap__line {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 24px;

  > :first-child {
    flex: 1;
    min-width: 0;
  }
}

.ap__caption {
  margin-top: 4px;
  font-size: 12.5px;
  color: var(--m-ink2);
}

.ap__plan {
  text-transform: capitalize;
}

.ap__refresh {
  width: 24px;
  height: 24px;
}

.ap__hint {
  margin: 0;
}

.ap__num {
  flex: none;
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.ap__item {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 30px;
  margin: 0 -8px;
  padding: 0 8px;
  border: 0;
  border-radius: 8px;
  text-align: left;
  color: var(--m-ink);
  cursor: pointer;
  background: none;

  &:hover {
    background: var(--m-s2);
  }
}

.ap__state {
  flex: none;
  font-size: 12px;
}

.ap__dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 50%;

  &.is-run {
    background: var(--m-p);
    animation: ag-pulse 1.2s ease-in-out infinite;
  }
}

.ap__path {
  font-size: 12px;
}
</style>
