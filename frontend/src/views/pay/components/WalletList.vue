<!-- 支付 · 钱包列表：通行证用户与余额，按用户名、昵称或邮箱搜索，分页；点一行进这个钱包。
     有 pay:wallet 权限时可以勾选用户（或全部符合搜索的用户）一起调整余额，也可以单个调整。 -->
<template>
  <div class="pwl">
    <ListToolbar v-model:keyword="keyword" :placeholder="t('payAdmin.wallets.search')" @search="reload">
      <UButton v-if="canAdjust" color="neutral" variant="outline" icon="i-lucide-wallet" :disabled="!selected.length && !allMatching" @click="openAdjustSelected">
        {{ t('payAdmin.wallets.adjustSelected') }}
      </UButton>
    </ListToolbar>
    <div v-if="canAdjust && (selected.length || allMatching)" class="pwl__selection">
      <span>{{ selectionText }}</span>
      <UButton v-if="!allMatching && pageAllSelected && total > rows.length" size="xs" variant="link" @click="allMatching = true">
        {{ t('payAdmin.wallets.selectAll', { n: total }) }}
      </UButton>
      <UButton size="xs" variant="link" color="neutral" @click="clearSelection">{{ t('payAdmin.wallets.clear') }}</UButton>
    </div>
    <DataTable
      :columns="columns"
      :rows="rows"
      :loading="loading"
      :empty-text="t('payAdmin.wallets.empty')"
      :selectable="canAdjust"
      :model-value="selected"
      @update:model-value="onSelect"
      @row-click="(row) => emit('open', String(row.id))"
    >
      <template #cell-user="{ row }">
        <span class="pwl__user">
          <PassportAvatar :avatar="asWallet(row).user?.avatar" :avatar-asset="asWallet(row).user?.avatarAsset" :name="userName(asWallet(row))" :size="28" />
          <span class="pwl__stack">
            <span class="pwl__name">{{ userName(asWallet(row)) }}</span>
            <span class="pwl__sub">@{{ asWallet(row).user?.username }}</span>
          </span>
        </span>
      </template>
      <template #cell-balance="{ row }">
        <span class="tnum pwl__money">{{ money(asWallet(row).balance) }}</span>
      </template>
      <template #cell-actions="{ row }">
        <UButton v-if="canAdjust" size="xs" color="neutral" variant="ghost" icon="i-lucide-wallet" @click="openAdjustOne(asWallet(row))">
          {{ t('payAdmin.wallets.adjustOne') }}
        </UButton>
      </template>
    </DataTable>
    <div v-if="total" class="pwl__foot">
      <span class="tnum pwl__sub">{{ t('payAdmin.wallets.total', { n: total }) }}</span>
      <Pagination v-model:page="page" v-model:page-size="pageSize" :total="total" @change="load" />
    </div>

    <AdjustDialog v-model="adjustOpen" :user-ids="adjustIds" :all="adjustAll" :q="adjustQ" :summary="adjustSummary" @done="onAdjusted" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listPayWallets } from '@/api/pay'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import { useMenuStore } from '@/stores/menu'
import type { PayWallet } from '@/types/v1/pay'
import PassportAvatar from '@/views/game/passport/components/PassportAvatar.vue'
import { notifyError } from '@/views/game/passport/shared'
import { useMoney } from '../money'
import AdjustDialog from './AdjustDialog.vue'

const emit = defineEmits<{ open: [userId: string] }>()

const { t } = useI18n()
const menuStore = useMenuStore()
const canAdjust = computed(() => menuStore.hasButtonPermission('pay:wallet'))
const money = useMoney()

const keyword = ref('')
// 列表实际使用的搜索词（全选全部时按它调整）
const appliedQ = ref('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const loading = ref(false)
const wallets = ref<PayWallet[]>([])
let seq = 0

const columns = computed<DataTableColumn[]>(() => [
  { key: 'user', title: t('payAdmin.wallets.cols.user'), minWidth: 240 },
  { key: 'balance', title: t('payAdmin.wallets.cols.balance'), width: 180 },
  { key: 'actions', title: t('payAdmin.wallets.cols.actions'), width: 140 },
])
const rows = computed(() => wallets.value.map((w) => ({ ...w, id: w.user?.id || '' }) as unknown as Record<string, unknown>))
const asWallet = (row: Record<string, unknown>) => row as unknown as PayWallet
const userName = (w: PayWallet) => w.user?.name || w.user?.username || w.user?.id || ''

const load = async () => {
  const id = ++seq
  loading.value = true
  try {
    const res = (await listPayWallets({ q: appliedQ.value, page: page.value, pageSize: pageSize.value })).data
    if (id !== seq) return
    wallets.value = res.items || []
    total.value = res.total || 0
  } catch (e) {
    if (id === seq) notifyError(e)
  } finally {
    if (id === seq) loading.value = false
  }
}

const reload = () => {
  page.value = 1
  appliedQ.value = keyword.value.trim()
  clearSelection()
  void load()
}

// 勾选：selected 为本页勾选的用户；allMatching 为选择了全部符合搜索的用户
const selected = ref<string[]>([])
const allMatching = ref(false)
const pageAllSelected = computed(() => rows.value.length > 0 && rows.value.every((r) => selected.value.includes(String(r.id))))
const selectionText = computed(() => {
  if (!allMatching.value) return t('payAdmin.wallets.select', { n: selected.value.length })
  return appliedQ.value ? t('payAdmin.wallets.allSelectedQ', { n: total.value, q: appliedQ.value }) : t('payAdmin.wallets.allSelected', { n: total.value })
})
const onSelect = (ids: string[]) => {
  selected.value = ids
  allMatching.value = false
}
function clearSelection() {
  selected.value = []
  allMatching.value = false
}

const adjustOpen = ref(false)
const adjustIds = ref<string[]>([])
const adjustAll = ref(false)
const adjustQ = ref('')
const adjustSummary = ref('')
const openAdjustOne = (w: PayWallet) => {
  adjustIds.value = [w.user?.id || '']
  adjustAll.value = false
  adjustQ.value = ''
  adjustSummary.value = t('payAdmin.adjust.one', { name: userName(w), balance: money(w.balance) })
  adjustOpen.value = true
}
const openAdjustSelected = () => {
  adjustAll.value = allMatching.value
  adjustIds.value = allMatching.value ? [] : selected.value.slice()
  adjustQ.value = allMatching.value ? appliedQ.value : ''
  if (!allMatching.value) adjustSummary.value = t('payAdmin.adjust.some', { n: selected.value.length })
  else if (appliedQ.value) adjustSummary.value = t('payAdmin.adjust.allQ', { n: total.value, q: appliedQ.value })
  else adjustSummary.value = t('payAdmin.adjust.all', { n: total.value })
  adjustOpen.value = true
}
const onAdjusted = () => {
  clearSelection()
  void load()
}

onMounted(() => void load())
</script>

<style scoped>
.pwl {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pwl__user {
  display: flex;
  align-items: center;
  gap: 10px;
}
.pwl__stack {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.pwl__name {
  font-weight: 600;
}
.pwl__sub {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
}
.pwl__selection {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 0.8125rem;
  color: var(--el-text-color-secondary);
}
.pwl__money {
  font-weight: 600;
}
.pwl__foot {
  display: flex;
  align-items: center;
  gap: 12px;
}
.pwl__foot > :last-child {
  flex: 1;
}
</style>
