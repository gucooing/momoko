<!-- 支付 · 一个钱包：用户与余额（有 pay:wallet 权限时可以调整余额），下面是收支流水，按类型筛选、分页。 -->
<template>
  <div class="pwd">
    <section class="pwd__head">
      <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-arrow-left" @click="emit('back')">{{ t('payAdmin.wallets.back') }}</UButton>
      <span class="pwd__who">
        <PassportAvatar :avatar="wallet?.user?.avatar" :avatar-asset="wallet?.user?.avatarAsset" :name="name" :size="36" />
        <span class="pwd__stack">
          <span class="pwd__name">{{ name }}</span>
          <span v-if="wallet?.user?.username" class="pwd__sub">@{{ wallet.user.username }}</span>
        </span>
        <span class="tnum pwd__balance">{{ money(wallet?.balance ?? 0) }}</span>
        <UButton v-if="canAdjust && wallet" color="neutral" variant="soft" icon="i-lucide-wallet" @click="adjustOpen = true">
          {{ t('payAdmin.wallets.adjustOne') }}
        </UButton>
      </span>
    </section>

    <div class="pwd__bar">
      <AppSelect v-model="type" :options="typeOptions" fit :aria-label="t('payAdmin.tx.typeLabel')" @update:model-value="reload" />
    </div>
    <DataTable :columns="columns" :rows="(txs as unknown as Record<string, unknown>[])" :loading="loading" :empty-text="t('payAdmin.tx.empty')">
      <template #cell-type="{ row }">
        <span class="pwd__stack">
          <span>{{ t(`payAdmin.tx.types.${asTx(row).type}`) }}</span>
          <span v-if="asTx(row).subject" class="pwd__sub">{{ asTx(row).subject }}</span>
          <span v-if="asTx(row).orderNo" class="pwd__sub m-mono">{{ asTx(row).orderNo }}</span>
        </span>
      </template>
      <template #cell-amount="{ row }">
        <span class="tnum pwd__money" :class="Number(asTx(row).amount) < 0 ? 'is-out' : 'is-in'">{{ signed(asTx(row).amount) }}</span>
      </template>
      <template #cell-balance="{ row }">
        <span class="tnum pwd__sub">{{ money(asTx(row).balanceBefore) }} → {{ money(asTx(row).balanceAfter) }}</span>
      </template>
      <template #cell-note="{ row }">
        <span class="pwd__stack">
          <span>{{ asTx(row).note }}</span>
          <span v-if="asTx(row).operator" class="pwd__sub">{{ t('payAdmin.tx.by', { name: asTx(row).operator }) }}</span>
        </span>
      </template>
      <template #cell-time="{ row }">
        <span class="tnum">{{ dateTime(asTx(row).createTime) }}</span>
      </template>
    </DataTable>
    <div v-if="total" class="pwd__foot">
      <span class="tnum pwd__sub">{{ t('payAdmin.tx.total', { n: total }) }}</span>
      <Pagination v-model:page="page" v-model:page-size="pageSize" :total="total" @change="loadTx" />
    </div>

    <AdjustDialog
      v-if="wallet"
      v-model="adjustOpen"
      :user-ids="[userId]"
      :all="false"
      q=""
      :summary="t('payAdmin.adjust.one', { name, balance: money(wallet.balance) })"
      @done="onAdjusted"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getPayWallet, listPayTransactions } from '@/api/pay'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import { useMenuStore } from '@/stores/menu'
import type { PayTransaction, PayWallet } from '@/types/v1/pay'
import PassportAvatar from '@/views/game/passport/components/PassportAvatar.vue'
import { notifyError, usePassportTime } from '@/views/game/passport/shared'
import { useMoney } from '../money'
import AdjustDialog from './AdjustDialog.vue'

const TYPES = ['', 'adjust', 'pay', 'refund'] as const

const props = defineProps<{ userId: string }>()
const emit = defineEmits<{ back: [] }>()

const { t } = useI18n()
const menuStore = useMenuStore()
const canAdjust = computed(() => menuStore.hasButtonPermission('pay:wallet'))
const { dateTime } = usePassportTime()
const money = useMoney()

const wallet = ref<PayWallet>()
const name = computed(() => wallet.value?.user?.name || wallet.value?.user?.username || props.userId)

const loadWallet = async () => {
  const id = props.userId
  try {
    const w = (await getPayWallet(id)).data
    if (id === props.userId) wallet.value = w
  } catch (e) {
    notifyError(e)
  }
}

const type = ref<(typeof TYPES)[number]>('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const loading = ref(false)
const txs = ref<PayTransaction[]>([])
let seq = 0

const typeOptions = computed(() => TYPES.map((v) => ({ value: v, label: t(`payAdmin.tx.types.${v || 'all'}`) })))
const columns = computed<DataTableColumn[]>(() => [
  { key: 'type', title: t('payAdmin.tx.cols.type'), minWidth: 220 },
  { key: 'amount', title: t('payAdmin.tx.cols.amount'), width: 120 },
  { key: 'balance', title: t('payAdmin.tx.cols.balance'), width: 200 },
  { key: 'note', title: t('payAdmin.tx.cols.note'), minWidth: 160 },
  { key: 'time', title: t('payAdmin.tx.cols.time'), width: 160 },
])
const asTx = (row: Record<string, unknown>) => row as unknown as PayTransaction
const signed = (v: number | string) => (Number(v) > 0 ? '+' : '') + money(v)

const loadTx = async () => {
  const id = ++seq
  loading.value = true
  try {
    const res = (await listPayTransactions({ userId: props.userId, type: type.value, page: page.value, pageSize: pageSize.value })).data
    if (id !== seq) return
    txs.value = res.items || []
    total.value = res.total || 0
  } catch (e) {
    if (id === seq) notifyError(e)
  } finally {
    if (id === seq) loading.value = false
  }
}

const reload = () => {
  page.value = 1
  void loadTx()
}

const adjustOpen = ref(false)
const onAdjusted = () => {
  void loadWallet()
  reload()
}

// 换了用户：清掉上一个钱包，从全部类型、第一页重新读
watch(
  () => props.userId,
  () => {
    wallet.value = undefined
    txs.value = []
    total.value = 0
    type.value = ''
    void loadWallet()
    reload()
  },
  { immediate: true },
)
</script>

<style scoped>
.pwd {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pwd__head {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
}
.pwd__who {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
}
.pwd__stack {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.pwd__name {
  font-weight: 600;
}
.pwd__sub {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
}
.pwd__balance {
  margin-left: auto;
  font-size: 1.5rem;
  font-weight: 700;
}
.pwd__bar {
  display: flex;
  justify-content: flex-end;
}
.pwd__money {
  font-weight: 600;
}
.pwd__money.is-in {
  color: var(--el-color-success);
}
.pwd__money.is-out {
  color: var(--el-color-danger);
}
.pwd__foot {
  display: flex;
  align-items: center;
  gap: 12px;
}
.pwd__foot > :last-child {
  flex: 1;
}
</style>
