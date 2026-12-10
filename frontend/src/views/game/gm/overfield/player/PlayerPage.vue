<!-- 开放空间玩家详情的内容（外壳 ./index.vue 判断服务器能用后渲染；这里提供游戏上下文）。
     玩家卡（昵称、ID、在线与通行证的封禁、常用操作，「⋯」里是其余操作）→ 分页：概览、限制（禁言、加好友、上排行，含已过期的；生效中的可以解除）、
     订单（待付款的可以补单或关单）、GM 记录、客户端日志。切到哪一页就新建那一页、重新读数据。 -->
<template>
  <GmPlayerLayout
    ref="layout"
    :player="row"
    :error="error"
    :tabs="tabItems"
    :current="tab"
    :quick="OF_PLAYER_QUICK"
    @refresh="load"
    @done="load"
  >
    <AppPanel v-if="tab === 'overview'">
      <DescriptionList :items="overviewItems" :columns="3" />
      <p v-if="!overview" class="ofd__hint">{{ t('ofGm.player.noCharacter') }}</p>
      <p v-else-if="overview.sign" class="ofd__sign">{{ overview.sign }}</p>
    </AppPanel>

    <AppPanel v-else-if="tab === 'limits'">
      <div class="ofd__head">
        <p class="ofd__hint">{{ t('ofGm.player.limits.hint') }}</p>
        <UButton size="sm" icon="i-lucide-plus" @click="layout?.run('player.forbid')">{{ t('ofGm.player.limits.add') }}</UButton>
      </div>
      <DataTable :columns="limitColumns" :rows="limitRows" row-key="key" :empty-text="t('ofGm.player.limits.none')">
        <template #cell-state="{ row }">
          <StatusPill :variant="row.active ? 'warning' : 'neutral'" :label="row.active ? t('ofGm.player.limits.active') : t('ofGm.player.limits.expired')" />
        </template>
        <template #cell-op="{ row }">
          <UButton v-if="row.active" size="xs" color="neutral" variant="soft" @click="layout?.run('player.unforbid', { type: row.type })">
            {{ t('ofGm.player.limits.lift') }}
          </UButton>
        </template>
      </DataTable>
    </AppPanel>

    <OrdersView v-else-if="tab === 'orders'" :pid="pid" />
    <GmLogsView v-else-if="tab === 'logs'" :pid="pid" />
    <ClientLogsView v-else :user-id="detail?.passport?.passportUserId || ''" />
  </GmPlayerLayout>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import * as api from '@/api/overfield'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { GetPlayerResponse } from '@/types/v1/overfield/gm'
import { useGmServer } from '../../server'
import GmPlayerLayout, { type GmPlayerTab } from '../../ui/GmPlayerLayout.vue'
import { ofPlayerRow, provideOverfieldContext } from '../context'
import { OF_PLAYER_QUICK } from '../operations'
import { banText } from '../../passportBan'
import { errorMessage, fmtTime, forbidName } from '../shared'
import ClientLogsView from './ClientLogsView.vue'
import GmLogsView from './GmLogsView.vue'
import OrdersView from './OrdersView.vue'

defineOptions({ name: 'OverfieldGmPlayerPage' })

const TABS = ['overview', 'limits', 'orders', 'logs', 'clientLogs'] as const
type Tab = (typeof TABS)[number]

const { t } = useI18n()
const route = useRoute()

// 服务器与玩家编号在页面创建时取定：编号变了就是另一个页面，会重新创建
const serverId = String(route.params.serverId || '')
const pid = String(route.params.pid || '')
provideOverfieldContext(useGmServer())

const layout = ref<InstanceType<typeof GmPlayerLayout>>()
const tab = computed<Tab>(() => ((TABS as readonly string[]).includes(String(route.query.tab)) ? (route.query.tab as Tab) : 'overview'))

const detail = shallowRef<GetPlayerResponse>()
const error = ref('')
const player = computed(() => detail.value?.player)
const overview = computed(() => detail.value?.overview)
const row = computed(() => (player.value ? ofPlayerRow(player.value, detail.value?.passport) : undefined))
const activeLimits = computed(() => (detail.value?.forbiddens || []).filter((f) => f.active).length)
const tabItems = computed<GmPlayerTab[]>(() =>
  TABS.map((k) => ({ key: k, label: t(`ofGm.player.tabs.${k}`), count: k === 'limits' ? activeLimits.value || undefined : undefined })),
)

const load = async () => {
  if (!serverId || !pid) return
  try {
    detail.value = await api.getPlayer(serverId, pid)
    error.value = ''
  } catch (e) {
    error.value = errorMessage(e)
  }
}

const overviewItems = computed(() => {
  const p = player.value
  const o = overview.value
  if (!p) return []
  const items: { label: string; value?: string | number | null }[] = [
    { label: t('ofGm.player.fields.pid'), value: p.pid },
    { label: t('ofGm.player.fields.account'), value: p.account || '—' },
    { label: t('ofGm.player.fields.sdkUid'), value: p.sdkUid || '—' },
    { label: t('ofGm.player.fields.passport'), value: detail.value?.passport?.username || t('ofGm.player.noPassport') },
    { label: t('ofGm.player.fields.level'), value: p.level || '—' },
    { label: t('ofGm.player.fields.worldLevel'), value: p.worldLevel || '—' },
    { label: t('ofGm.player.fields.created'), value: fmtTime(p.createdAt) },
    { label: t('ofGm.player.fields.lastLogin'), value: fmtTime(p.lastLoginAt) },
    { label: t('ofGm.player.fields.gmExecutions'), value: detail.value?.gmExecutions ?? 0 },
  ]
  const ban = detail.value?.passport?.ban
  if (ban) items.push({ label: t('ofGm.player.fields.ban'), value: banText(ban, true) })
  if (o) {
    items.push(
      { label: t('ofGm.player.fields.exp'), value: o.exp.toLocaleString() },
      { label: t('ofGm.player.fields.birthday'), value: o.birthday || '—' },
      { label: t('ofGm.player.fields.gardenLikes'), value: o.gardenLikes.toLocaleString() },
      { label: t('ofGm.player.fields.tags'), value: o.tags },
    )
  }
  return items
})

// ---------- 限制 ----------
const limitColumns = computed<DataTableColumn[]>(() => [
  { key: 'name', title: t('ofGm.player.limits.type'), minWidth: 160 },
  { key: 'state', title: t('ofGm.player.limits.state'), width: 110 },
  { key: 'until', title: t('ofGm.player.limits.until'), width: 170 },
  { key: 'reason', title: t('ofGm.player.limits.reason'), minWidth: 180, ellipsis: true },
  { key: 'op', title: t('ofGm.common.actions'), width: 100 },
])
const limitRows = computed(() =>
  (detail.value?.forbiddens || []).map((f, i) => ({
    key: `${f.type}:${i}`,
    type: f.type,
    active: f.active,
    name: forbidName(f.type),
    until: f.until ? fmtTime(f.until) : t('ofGm.player.limits.forever'),
    reason: f.reason || '—',
  })),
)

void load()
</script>

<style scoped lang="scss">
.ofd__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}
.ofd__hint {
  flex: 1;
  margin: 10px 0 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofd__head .ofd__hint {
  margin: 0;
}
.ofd__sign {
  margin: 12px 0 0;
  white-space: pre-wrap;
  color: var(--el-text-color-secondary);
}
</style>
