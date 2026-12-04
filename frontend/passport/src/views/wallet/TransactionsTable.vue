<!-- 钱包 · 收支明细：余额的每一笔变化（表格，页码分页）；和订单有关的，说明里的商品名点进对应的付款页。 -->
<template>
  <section class="pp-card wt">
    <p v-if="state.error" class="pp-error wt__err">{{ state.error }}</p>
    <PEmpty v-else-if="state.loaded && !state.items.length" compact :icon="BanknotesIcon" :title="t('wallet.noTransactions')" />
    <div v-else-if="state.items.length" class="pp-table">
      <table>
        <thead>
          <tr>
            <th>{{ t('wallet.cols.time') }}</th>
            <th>{{ t('wallet.cols.type') }}</th>
            <th class="is-num">{{ t('wallet.cols.amount') }}</th>
            <th class="is-num">{{ t('wallet.cols.balance') }}</th>
            <th>{{ t('wallet.cols.detail') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="x in state.items" :key="x.id">
            <td class="pp-num">{{ fmtTime(x.createTime) }}</td>
            <td>{{ t(`wallet.types.${x.type}`) }}</td>
            <td class="is-num pp-num wt__amount" :class="{ 'is-in': x.amount > 0 }">{{ fmtDelta(x.amount) }}</td>
            <td class="is-num pp-num wt__after">{{ fmtMoney(x.balanceAfter) }}</td>
            <td>
              <span v-if="x.subject || x.note" class="wt__detail">
                <RouterLink v-if="x.orderNo && x.subject" :to="{ name: 'pay', params: { orderNo: x.orderNo } }">{{ x.subject }}</RouterLink>
                <span v-else-if="x.subject">{{ x.subject }}</span>
                <span v-if="x.note" class="pp-hint">{{ x.note }}</span>
              </span>
              <template v-else>—</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <PPager v-if="state.loaded && state.total > 0" :page="state.page" :total="state.total" :page-size="PAGE" :disabled="state.loading" @update:page="(p) => void paged.load(p)" />
  </section>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { BanknotesIcon } from '@heroicons/vue/24/outline'
import PEmpty from '@passport/components/PEmpty.vue'
import PPager from '@passport/components/PPager.vue'
import { listTransactions } from '@passport/api/pay'
import { fmtTime } from '@passport/utils/format'
import { fmtDelta, fmtMoney } from '@passport/utils/money'
import { usePagedList } from '@passport/utils/paged'
import type { WalletTransaction } from '@/types/v1/pay'

const PAGE = 20

const { t } = useI18n()

const paged = usePagedList<WalletTransaction>(listTransactions, PAGE)
const state = paged.list

onMounted(() => void paged.load())
</script>

<style scoped>
.wt {
  padding: 4px 0 10px;
}
.wt__err {
  padding: 12px 16px 0;
}
.wt__detail {
  display: inline-flex;
  align-items: baseline;
  gap: 8px;
}
.wt__detail a {
  color: inherit;
  font-weight: 600;
  text-decoration: none;
}
.wt__detail a:hover {
  color: var(--m-pInk);
}
.wt__amount {
  font-weight: 600;
}
.wt__amount.is-in {
  color: var(--m-ok);
}
.wt__after {
  color: var(--m-ink2);
}
</style>
