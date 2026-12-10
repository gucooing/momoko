<!-- 开放空间玩家详情 · 订单：这名玩家的付费订单（按下单时间倒序，最近 100 笔）；点一笔查看，待付款的可以补单或关单。 -->
<template>
  <AppPanel>
    <div class="ofpo__head">
      <p class="ofpo__hint">{{ t('ofGm.player.orders.hint', { n: LIMIT }) }}</p>
      <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('ofGm.common.refresh')" :box="32" @click="load" />
    </div>
    <p v-if="loadError" class="ofpo__error">{{ t('ofGm.common.loadFailed', { msg: loadError }) }}</p>
    <DataTable :columns="columns" :rows="rows" row-key="orderId" :loading="loading" :empty-text="t('ofGm.player.orders.empty')" @row-click="open">
      <template #cell-status="{ row }">
        <StatusPill :variant="orderStatusVariant(String(row.status))" :label="orderStatusName(String(row.status))" />
      </template>
    </DataTable>

    <FormDialog v-model="viewing" :title="t('ofGm.order.title')" :width="620" :show-footer="false">
      <PayOrderCard v-if="current" :key="current.orderId" :order="current" @update="replace" />
    </FormDialog>
  </AppPanel>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '@/api/overfield'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { PayOrder } from '@/types/v1/overfield/types'
import { useMoney } from '@/views/pay/money'
import { useOverfieldContext } from '../context'
import PayOrderCard from '../PayOrderCard.vue'
import { errorMessage, fmtTime, orderStatusName, orderStatusVariant } from '../shared'

const props = defineProps<{ pid: string }>()
const LIMIT = 100

const { t } = useI18n()
const ctx = useOverfieldContext()
const money = useMoney()

const orders = shallowRef<PayOrder[]>([])
const loading = ref(false)
const loadError = ref('')

const load = async () => {
  loading.value = true
  try {
    orders.value = (await api.listPlayerPayOrders(ctx.serverId.value, props.pid, LIMIT)).items
    loadError.value = ''
  } catch (e) {
    loadError.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

const columns = computed<DataTableColumn[]>(() => [
  { key: 'created', title: t('ofGm.order.createdAt'), width: 150 },
  { key: 'product', title: t('ofGm.order.product'), minWidth: 180, ellipsis: true },
  { key: 'amount', title: t('ofGm.order.amount'), width: 120, align: 'right' },
  { key: 'status', title: t('ofGm.order.statusTitle'), width: 130 },
  { key: 'toPid', title: t('ofGm.order.toPlayer'), width: 130 },
  { key: 'orderId', title: t('ofGm.order.orderId'), minWidth: 160, ellipsis: true },
])
const rows = computed(() =>
  orders.value.map((o) => ({
    orderId: o.orderId,
    created: fmtTime(o.createdAt),
    product: o.productName || (o.itemId ? `${ctx.items.name(o.itemId) || '…'} ×${o.itemNum}` : '—'),
    amount: money(o.amount),
    status: o.status,
    toPid: o.toPid || '—',
  })),
)

const viewing = ref(false)
const current = ref<PayOrder>()
const open = (row: Record<string, unknown>) => {
  current.value = orders.value.find((o) => o.orderId === row.orderId)
  viewing.value = !!current.value
}
const replace = (o: PayOrder) => {
  current.value = o
  orders.value = orders.value.map((x) => (x.orderId === o.orderId ? o : x))
}

void load()
</script>

<style scoped>
.ofpo__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}
.ofpo__hint {
  flex: 1;
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofpo__error {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--m-bad);
}
</style>
