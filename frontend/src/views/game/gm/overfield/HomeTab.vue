<!-- 开放空间 · 工作台：实时状态（在线、注册、今日新增、封禁、运行时长）、服务端与依赖、待处理、常用操作（只跳转）、最近 GM 操作。 -->
<template>
  <div class="ofh">
    <PageHeader>
      <template #title>{{ t('gmData.home.title') }}</template>
      <template #description>
        <span class="ofh__status">
          <span>{{ ctx.server.value?.name || '' }}</span>
          <StatusPill v-if="status" variant="success" :label="t('gmData.home.running')" />
          <span v-if="status?.version">{{ status.version }}</span>
        </span>
      </template>
      <template #actions>
        <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('ofGm.common.refresh')" :box="32" @click="loadStatus" />
      </template>
    </PageHeader>
    <p v-if="statusError" class="ofh__error">{{ t('ofGm.home.statusFailed', { msg: statusError }) }}</p>
    <MetricStrip :columns="4">
      <MetricItem :label="t('ofGm.home.online')" :value="num(status?.online)" icon="HOutline:SignalIcon" />
      <MetricItem :label="t('ofGm.home.registered')" :value="num(status?.registered)" icon="HOutline:UserGroupIcon" />
      <MetricItem :label="t('ofGm.home.newToday')" :value="num(status?.newToday)" icon="HOutline:PlusCircleIcon" />
      <MetricItem :label="t('ofGm.home.uptime')" :value="status ? duration(status.uptimeSeconds * 1000) : '—'" icon="HOutline:ClockIcon" />
    </MetricStrip>

    <div class="ofh__grid">
      <AppPanel :title="t('ofGm.home.server')">
        <DescriptionList :items="serverItems" :columns="2" />
        <ul v-if="status?.health?.length" class="ofh__health">
          <li v-for="h in status.health" :key="h.name">
            <StatusPill :variant="h.ok ? 'success' : 'error'" :label="h.ok ? t('ofGm.home.healthy') : t('ofGm.home.unhealthy')" />
            <span class="ofh__health-name">{{ h.name }}</span>
            <span class="ofh__hint m-num">{{ h.latencyMs ? `${Math.round(h.latencyMs)} ms` : '' }}</span>
            <span v-if="h.detail" class="ofh__hint">{{ h.detail }}</span>
          </li>
        </ul>
      </AppPanel>

      <div class="ofh__side">
        <AppPanel :title="t('ofGm.home.pending')">
          <div v-if="ctx.pendingApprovals.value" class="ofh__todo">
            <span>{{ t('ofGm.home.pendingApprovals', { n: ctx.pendingApprovals.value }) }}</span>
            <UButton size="sm" :to="{ query: { tab: 'operations', view: 'logs' } }">{{ t('ofGm.home.goApprove') }}</UButton>
          </div>
          <p v-else class="ofh__hint">{{ t('ofGm.home.pendingNone') }}</p>
        </AppPanel>

        <AppPanel :title="t('ofGm.home.quick')">
          <form class="ofh__find" @submit.prevent="findPlayer">
            <input v-model="q" type="search" :placeholder="t('ofGm.home.findPlayer')" />
            <UButton type="submit" size="sm" icon="i-heroicons-magnifying-glass">{{ t('ofGm.common.search') }}</UButton>
          </form>
          <div class="ofh__links">
            <UButton v-for="l in links" :key="l.tab" size="sm" color="neutral" variant="soft" :to="{ query: { tab: l.tab } }">{{ l.label }}</UButton>
          </div>
        </AppPanel>
      </div>
    </div>

    <AppPanel v-if="recent.length" :title="t('ofGm.home.recent')">
      <ul class="ofh__recent">
        <li v-for="e in recent" :key="e.id">
          <GmRiskPill :risk="e.risk" />
          <span class="ofh__recent-title">{{ ctx.commandTitle(e.command, e.commandTitle) }}</span>
          <span class="ofh__hint">{{ e.actorName }} · {{ e.successCount }}/{{ e.successCount + e.failedCount }}</span>
          <span class="ofh__hint m-num">{{ when(e.createTime) }}</span>
        </li>
      </ul>
    </AppPanel>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import dayjs from 'dayjs'
import { listGmExecutions } from '@/api/gameGm'
import * as api from '@/api/overfield'
import type { GmExecution } from '@/types/v1/game_gm'
import type { Status } from '@/types/v1/overfield/types'
import GmRiskPill from '../components/GmRiskPill.vue'
import { useGmFormat } from '../format'
import { useOverfieldContext } from './context'
import { errorMessage, fmtTime } from './shared'

const { t } = useI18n()
const router = useRouter()
const ctx = useOverfieldContext()
const { duration } = useGmFormat()

const status = shallowRef<Status>()
const statusError = ref('')
const recent = shallowRef<GmExecution[]>([])
const q = ref('')

const num = (v: number | undefined) => (v === undefined ? '—' : new Intl.NumberFormat().format(v))
const when = (v: Date | string | undefined) => (v ? dayjs(v).format('MM-DD HH:mm') : '')

const serverItems = computed(() => {
  const s = status.value
  return [
    { label: t('ofGm.home.version'), value: s?.version || '—' },
    { label: t('ofGm.home.client'), value: s?.resource?.client || '—' },
    { label: t('ofGm.home.serverTime'), value: s?.now ? fmtTime(s.now) : '—' },
    { label: t('ofGm.home.uptime'), value: s ? duration(s.uptimeSeconds * 1000) : '—' },
  ]
})

const links = computed(() => [
  { tab: 'mail', label: t('gm.tabs.mail') },
  { tab: 'codes', label: t('gm.tabs.codes') },
  { tab: 'notices', label: t('ofGm.tabs.notices') },
  { tab: 'modules', label: t('ofGm.tabs.modules') },
  { tab: 'operations', label: t('gm.tabs.operations') },
])

// 实时状态读不到时指标显示「—」并给出原因（服务器能连上才会进到这里，读失败只是这一刻的问题）
const loadStatus = async () => {
  try {
    status.value = await api.getStatus(ctx.serverId.value)
    statusError.value = ''
  } catch (e) {
    status.value = undefined
    statusError.value = errorMessage(e)
  }
}

const loadRecent = async () => {
  try {
    const { data } = await listGmExecutions({
      serverId: ctx.serverId.value,
      actorKind: '',
      status: '',
      risk: '',
      command: '',
      pid: '',
      q: '',
      since: undefined,
      until: undefined,
      includeDryRun: false,
      page: 1,
      pageSize: 5,
      actorId: '',
    })
    recent.value = data.items
  } catch {
    recent.value = []
  }
}

const findPlayer = () => void router.push({ query: { tab: 'players', q: q.value.trim() || undefined } })

onMounted(() => {
  void loadStatus()
  void loadRecent()
})
</script>

<style scoped lang="scss">
.ofh {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.ofh__status {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.ofh__error {
  margin: 0;
  font-size: 13px;
  color: var(--m-bad);
}
.ofh__grid {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(260px, 1fr);
  gap: 14px;
  @media (max-width: 960px) {
    grid-template-columns: 1fr;
  }
}
.ofh__side {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.ofh__health {
  list-style: none;
  margin: 14px 0 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }
}
.ofh__health-name {
  font-weight: 500;
}
.ofh__hint {
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofh__todo {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.ofh__find {
  display: flex;
  gap: 8px;
  input {
    flex: 1;
    min-width: 0;
    height: 32px;
    padding: 0 10px;
    border: 1px solid var(--el-border-color-light);
    border-radius: var(--app-radius-sm);
    background: var(--el-bg-color);
    color: var(--el-text-color-primary);
  }
}
.ofh__links {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
}
.ofh__recent {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  li {
    display: flex;
    align-items: center;
    gap: 10px;
  }
}
.ofh__recent-title {
  flex: 1;
  min-width: 0;
}
</style>
