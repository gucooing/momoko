<!-- 举报与订单 · 收货地址：玩家为实物填写的收货信息与要寄送的物品（默认看最近 30 天，可以改起始日期），可以导出表格寄送。 -->
<template>
  <AppPanel>
    <div class="ofe__head">
      <GmField :label="t('ofGm.reports.express.since')" :hint="t('ofGm.reports.express.sinceHint')" short>
        <UInput v-model="since" type="date" @change="load" />
      </GmField>
      <span class="ofe__spacer" />
      <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('ofGm.common.refresh')" :box="32" @click="load" />
      <UButton size="sm" color="neutral" variant="soft" icon="i-lucide-download" :disabled="!items.length" @click="exportCsv">
        {{ t('ofGm.reports.express.export') }}
      </UButton>
    </div>
    <p v-if="loadError" class="ofe__error">{{ t('ofGm.common.loadFailed', { msg: loadError }) }}</p>
    <DataTable :columns="columns" :rows="rows" row-key="orderNo" :loading="loading" :empty-text="t('ofGm.reports.express.empty')">
      <template #cell-pid="{ row }">
        <RouterLink v-prefetch="gmPlayerPath(ctx.game.value, ctx.serverId.value, String(row.pid))" class="ofe__link m-num" :to="gmPlayerPath(ctx.game.value, ctx.serverId.value, String(row.pid))">{{ row.pid }}</RouterLink>
      </template>
      <template #cell-receiver="{ row }">
        <span class="ofe__stack">
          <span>{{ row.name }}</span>
          <span class="ofe__dim m-num">{{ row.phone }}</span>
        </span>
      </template>
      <template #cell-items="{ row }">
        <ItemList :list="(row as unknown as ExpressOrder).items" />
      </template>
    </DataTable>
  </AppPanel>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs from 'dayjs'
import * as api from '@/api/overfield'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { ExpressOrder } from '@/types/v1/overfield/types'
import { downloadCsv } from '../../format'
import { gmPlayerPath } from '../../links'
import GmField from '../../ui/GmField.vue'
import { useOverfieldContext } from '../context'
import ItemList from '../ItemList.vue'
import { errorMessage, fmtTime } from '../shared'

const { t } = useI18n()
const ctx = useOverfieldContext()

const since = ref('')
const items = shallowRef<ExpressOrder[]>([])
const loading = ref(false)
const loadError = ref('')

const load = async () => {
  loading.value = true
  try {
    items.value = (await api.listExpressOrders(ctx.serverId.value, since.value ? dayjs(since.value).startOf('day').valueOf() : 0)).items
    loadError.value = ''
  } catch (e) {
    loadError.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

const columns = computed<DataTableColumn[]>(() => [
  { key: 'created', title: t('ofGm.reports.express.cols.created'), width: 150 },
  { key: 'orderNo', title: t('ofGm.reports.express.cols.orderNo'), width: 160 },
  { key: 'pid', title: t('ofGm.reports.express.cols.player'), width: 130 },
  { key: 'dispatch', title: t('ofGm.reports.express.cols.dispatch'), width: 150 },
  { key: 'receiver', title: t('ofGm.reports.express.cols.receiver'), width: 150 },
  { key: 'address', title: t('ofGm.reports.express.cols.address'), minWidth: 220, ellipsis: true },
  { key: 'items', title: t('ofGm.reports.express.cols.items'), minWidth: 200 },
])
const rows = computed(() => items.value.map((o) => ({ ...o, created: fmtTime(o.createdAt), dispatch: fmtTime(o.dispatchAt) })))

const exportCsv = () => {
  const header = [
    t('ofGm.reports.express.cols.created'),
    t('ofGm.reports.express.cols.orderNo'),
    t('ofGm.reports.express.cols.player'),
    t('ofGm.reports.express.cols.dispatch'),
    t('ofGm.reports.express.name'),
    t('ofGm.reports.express.phone'),
    t('ofGm.reports.express.cols.address'),
    t('ofGm.reports.express.cols.items'),
  ]
  const body = items.value.map((o) => [
    fmtTime(o.createdAt),
    o.orderNo,
    o.pid,
    fmtTime(o.dispatchAt),
    o.name,
    o.phone,
    o.address,
    o.items.map((it) => `${ctx.items.name(it.id)} ×${it.num}`).join('；'),
  ])
  downloadCsv(`express-${dayjs().format('YYYYMMDD-HHmm')}`, header, body)
}

void load()
</script>

<style scoped lang="scss">
.ofe__head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 8px;
  margin-bottom: 12px;
}
.ofe__spacer {
  flex: 1;
}
.ofe__error {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--m-bad);
}
.ofe__link {
  color: var(--m-link);
  text-decoration: none;
}
.ofe__stack {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.ofe__dim {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
</style>
