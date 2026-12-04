<template>
  <div class="pod">
    <ListToolbar v-model:keyword="keyword" :placeholder="t('payAdmin.orders.search')" @search="reload">
      <AppSelect
        v-model="userId"
        :options="userOptions"
        fit
        searchable
        remote
        :search-placeholder="t('payAdmin.orders.userSearch')"
        :aria-label="t('payAdmin.orders.userLabel')"
        @search="searchUsers"
        @update:model-value="reload"
      />
      <AppSelect v-model="merchantId" :options="merchantOptions" fit :aria-label="t('payAdmin.orders.merchantLabel')" @update:model-value="reload" />
      <AppSelect v-model="status" :options="statusOptions" fit :aria-label="t('payAdmin.orders.statusLabel')" @update:model-value="reload" />
      <UButton v-if="canManage" color="neutral" variant="outline" icon="i-lucide-send" :loading="notifyingAll" @click="notifyAll">
        {{ t('payAdmin.orders.renotifyAll') }}
      </UButton>
    </ListToolbar>

    <DataTable :columns="columns" :rows="(items as unknown as Record<string, unknown>[])" :loading="loading" :empty-text="t('payAdmin.orders.empty')">
      <template #cell-order="{ row }">
        <span class="pod__stack">
          <span class="pod__name">{{ asOrder(row).subject }}</span>
          <span class="pod__sub m-mono">{{ asOrder(row).orderNo }}</span>
          <span class="pod__sub m-mono">{{ t('payAdmin.orders.merchantNo', { no: asOrder(row).merchantOrderNo }) }}</span>
        </span>
      </template>
      <template #cell-user="{ row }">
        <span class="pod__stack">
          <span>{{ asOrder(row).user?.name || asOrder(row).user?.username || asOrder(row).user?.id }}</span>
          <span class="pod__sub">{{ asOrder(row).merchantName || asOrder(row).merchantId }}</span>
        </span>
      </template>
      <template #cell-amount="{ row }">
        <span class="tnum pod__money">{{ money(asOrder(row).amount) }}</span>
      </template>
      <template #cell-status="{ row }">
        <span class="pod__stack">
          <StatusPill :variant="statusVariant(asOrder(row).status)" :label="t(`payAdmin.orders.status.${asOrder(row).status}`)" />
          <span v-if="asOrder(row).paidBy" class="pod__sub">{{ t('payAdmin.orders.paidBy', { name: asOrder(row).paidBy }) }}</span>
          <span v-if="asOrder(row).refundReason" class="pod__sub">{{ asOrder(row).refundReason }}</span>
        </span>
      </template>
      <template #cell-notify="{ row }">
        <span class="pod__stack">
          <span>{{ t(`payAdmin.orders.notify.${asOrder(row).notifyState}`) }}</span>
          <span v-if="asOrder(row).notifyAttempts" class="pod__sub">{{ t('payAdmin.orders.attempts', { n: asOrder(row).notifyAttempts }) }}</span>
          <span v-if="asOrder(row).notifyError" class="pod__sub pod__err">{{ asOrder(row).notifyError }}</span>
        </span>
      </template>
      <template #cell-time="{ row }">
        <span class="pod__stack tnum">
          <span>{{ dateTime(asOrder(row).createTime) }}</span>
          <span v-if="asOrder(row).paidTime" class="pod__sub">{{ t('payAdmin.orders.paidAt', { t: dateTime(asOrder(row).paidTime) }) }}</span>
        </span>
      </template>
      <template #cell-actions="{ row }">
        <ActionMenu v-if="menuOf(asOrder(row)).length" :items="menuOf(asOrder(row))" :label="t('payAdmin.orders.more')" @select="(key) => onMenu(key, asOrder(row))" @click.stop />
      </template>
    </DataTable>

    <Pagination v-if="total > pageSize" v-model:page="page" v-model:page-size="pageSize" :total="total" @change="load" />

    <FormDialog v-model="refundOpen" :title="t('payAdmin.refund.title')" :width="480" :loading="refunding" @confirm="refund">
      <div class="pod__form">
        <p class="pod__sub">
          {{ t(refundTarget?.paidBy ? 'payAdmin.refund.hintMarked' : 'payAdmin.refund.hint', { amount: money(refundTarget?.amount || 0), subject: refundTarget?.subject || '' }) }}
        </p>
        <UInput v-model="refundReason" :maxlength="200" :placeholder="t('payAdmin.refund.reason')" />
      </div>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { closePayOrder, listPayMerchants, listPayOrders, listPayWallets, markPayOrderPaid, notifyPayOrder, notifyUndeliveredPayOrders, refundPayOrder } from '@/api/pay'
import type { ActionMenuItem } from '@/components/ui/ActionMenu.vue'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import { useMenuStore } from '@/stores/menu'
import type { PayMerchant, PayOrder, PayWallet } from '@/types/v1/pay'
import { Dialog } from '@/utils/dialog'
import { feedback } from '@/utils/feedback'
import { notifyError, usePassportTime } from '@/views/game/passport/shared'
import { useMoney } from '../money'

const STATUSES = ['', 'created', 'paid', 'closed', 'expired', 'refunded'] as const

const emit = defineEmits<{ wallet: [userId: string] }>()

const { t } = useI18n()
const menuStore = useMenuStore()
const canManage = computed(() => menuStore.hasButtonPermission('pay:order'))
const { dateTime } = usePassportTime()
const money = useMoney()

const merchants = ref<PayMerchant[]>([])
const merchantId = ref('')
const keyword = ref('')
const userId = ref('')
const users = ref<PayWallet[]>([])
const picked = ref<PayWallet>()
const userLabel = (w: PayWallet) => w.user?.name || w.user?.username || ''
const userOptions = computed(() => {
  const list = users.value.slice()
  if (picked.value && !list.some((w) => w.user?.id === picked.value?.user?.id)) list.unshift(picked.value)
  return [
    { value: '', label: t('payAdmin.orders.allUsers') },
    ...list.map((w) => ({ value: w.user?.id || '', label: userLabel(w), description: '@' + (w.user?.username || '') })),
  ]
})
const searchUsers = async (q: string) => {
  try {
    users.value = (await listPayWallets({ q, page: 1, pageSize: 20 })).data.items || []
  } catch (e) {
    notifyError(e)
  }
}
const status = ref<(typeof STATUSES)[number]>('')
const page = ref(1)
const pageSize = ref(20)
const items = ref<PayOrder[]>([])
const total = ref(0)
const loading = ref(false)
let seq = 0

const merchantOptions = computed(() => [
  { value: '', label: t('payAdmin.orders.allMerchants') },
  ...merchants.value.map((m) => ({ value: m.id, label: m.name })),
])

const statusOptions = computed(() => STATUSES.map((s) => ({ value: s, label: t(`payAdmin.orders.status.${s || 'all'}`) })))
const columns = computed<DataTableColumn[]>(() => [
  { key: 'order', title: t('payAdmin.orders.cols.order'), minWidth: 240 },
  { key: 'user', title: t('payAdmin.orders.cols.user'), minWidth: 160 },
  { key: 'amount', title: t('payAdmin.orders.cols.amount'), width: 110 },
  { key: 'status', title: t('payAdmin.orders.cols.status'), width: 130 },
  { key: 'notify', title: t('payAdmin.orders.cols.notify'), minWidth: 150 },
  { key: 'time', title: t('payAdmin.orders.cols.time'), width: 170 },
  { key: 'actions', title: '', width: 60 },
])

const asOrder = (row: Record<string, unknown>) => row as unknown as PayOrder
const statusVariant = (s: string) => (s === 'paid' ? 'success' : s === 'created' ? 'info' : s === 'refunded' ? 'warning' : 'neutral')

const load = async () => {
  const id = ++seq
  loading.value = true
  try {
    picked.value = users.value.find((w) => w.user?.id === userId.value) || (userId.value ? picked.value : undefined)
    const res = await listPayOrders({
      merchantId: merchantId.value,
      userId: userId.value,
      status: status.value,
      q: keyword.value.trim(),
      page: page.value,
      pageSize: pageSize.value,
    })
    if (id !== seq) return
    items.value = res.data.items || []
    total.value = res.data.total || 0
  } catch (e) {
    if (id === seq) notifyError(e)
  } finally {
    if (id === seq) loading.value = false
  }
}

const reload = () => {
  page.value = 1
  void load()
}


const menuOf = (o: PayOrder): ActionMenuItem[] =>
  [
    { key: 'tx', label: t('payAdmin.orders.toTx'), icon: 'i-lucide-list', hidden: o.status === 'created' || o.status === 'closed' },
    { key: 'notify', label: t('payAdmin.orders.renotify'), icon: 'i-lucide-send', hidden: !canManage.value || (o.status !== 'paid' && o.status !== 'refunded') },
    { key: 'refund', label: t('payAdmin.orders.refund'), icon: 'i-lucide-undo-2', hidden: !canManage.value || o.status !== 'paid' },
    { key: 'paid', label: t('payAdmin.orders.markPaid'), icon: 'i-lucide-badge-check', hidden: !canManage.value || o.status !== 'created' },
    { key: 'close', label: t('payAdmin.orders.close'), icon: 'i-lucide-ban', hidden: !canManage.value || o.status !== 'created' },
  ].filter((i) => !i.hidden)

const notifyingAll = ref(false)
const notifyAll = async () => {
  notifyingAll.value = true
  try {
    const { count } = (await notifyUndeliveredPayOrders(merchantId.value)).data
    feedback.success(t('payAdmin.orders.renotifiedAll', { n: count }))
    await load()
  } catch (e) {
    notifyError(e)
  } finally {
    notifyingAll.value = false
  }
}

const refundOpen = ref(false)
const refunding = ref(false)
const refundTarget = ref<PayOrder>()
const refundReason = ref('')

const onMenu = (key: string, o: PayOrder) => {
  switch (key) {
    case 'tx':
      emit('wallet', o.user?.id || '')
      break
    case 'notify':
      void (async () => {
        try {
          await notifyPayOrder(o.orderNo)
          feedback.success(t('payAdmin.orders.renotified'))
          await load()
        } catch (e) {
          notifyError(e)
        }
      })()
      break
    case 'refund':
      refundTarget.value = o
      refundReason.value = ''
      refundOpen.value = true
      break
    case 'paid':
      Dialog.confirm({
        title: t('payAdmin.orders.markPaidTitle'),
        content: t('payAdmin.orders.markPaidConfirm', { subject: o.subject, amount: money(o.amount) }),
        confirmText: t('payAdmin.orders.markPaid'),
        cancelText: t('payAdmin.orders.cancel'),
        onConfirm: async () => {
          try {
            await markPayOrderPaid(o.orderNo)
            feedback.success(t('payAdmin.orders.markedPaid'))
            await load()
          } catch (e) {
            notifyError(e)
          }
        },
      })
      break
    case 'close':
      Dialog.confirm({
        title: t('payAdmin.orders.closeTitle'),
        content: t('payAdmin.orders.closeConfirm', { subject: o.subject }),
        confirmText: t('payAdmin.orders.close'),
        cancelText: t('payAdmin.orders.cancel'),
        onConfirm: async () => {
          try {
            await closePayOrder(o.orderNo)
            feedback.success(t('payAdmin.orders.closed'))
            await load()
          } catch (e) {
            notifyError(e)
          }
        },
      })
      break
  }
}

const refund = async () => {
  if (!refundTarget.value) return
  refunding.value = true
  try {
    await refundPayOrder(refundTarget.value.orderNo, refundReason.value.trim())
    feedback.success(t('payAdmin.refund.done'))
    refundOpen.value = false
    await load()
  } catch (e) {
    notifyError(e)
  } finally {
    refunding.value = false
  }
}

onMounted(async () => {
  void load()
  void searchUsers('')
  try {
    merchants.value = (await listPayMerchants({ page: 1, pageSize: 100 })).data.items || []
  } catch (e) {
    notifyError(e)
  }
})
</script>

<style scoped>
.pod {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pod__stack {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.pod__name {
  font-weight: 600;
}
.pod__sub {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
}
.pod__err {
  color: var(--m-bad);
}
.pod__money {
  font-weight: 600;
}
.pod__form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
</style>
