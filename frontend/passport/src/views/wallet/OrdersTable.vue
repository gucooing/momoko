<!-- 钱包 · 订单：我的全部订单（表格，页码分页）；点一行进付款页，待支付的显示还剩多久关闭。 -->
<template>
  <section class="pp-card wo">
    <p v-if="state.error" class="pp-error wo__err">{{ state.error }}</p>
    <PEmpty v-else-if="state.loaded && !state.items.length" compact :icon="ShoppingBagIcon" :title="t('wallet.noOrders')" />
    <div v-else-if="state.items.length" class="pp-table">
      <table>
        <thead>
          <tr>
            <th>{{ t('wallet.cols.subject') }}</th>
            <th class="is-num">{{ t('wallet.cols.amount') }}</th>
            <th>{{ t('wallet.cols.status') }}</th>
            <th>{{ t('wallet.cols.created') }}</th>
            <th>{{ t('wallet.cols.merchant') }}</th>
            <th>{{ t('wallet.cols.orderNo') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="o in state.items" :key="o.orderNo" class="wo__row" @click="open(o)">
            <td class="wo__subject">
              <RouterLink :to="payLink(o)" @click.stop>{{ o.subject }}</RouterLink>
            </td>
            <td class="is-num pp-num wo__amount">{{ fmtMoney(o.amount) }}</td>
            <td>
              <span class="wo__status">
                <PPill :tone="tones[statusOf(o)]">{{ t(`wallet.orderStatus.${statusOf(o)}`) }}</PPill>
                <span v-if="payable(o)" class="pp-hint">{{ t('wallet.expiresIn', { left: fmtLeft(o.expireTime) }) }}</span>
              </span>
            </td>
            <td class="pp-num">{{ fmtTime(o.createTime) }}</td>
            <td>{{ o.merchantName || '—' }}</td>
            <td class="pp-num wo__no">{{ o.orderNo }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <PPager v-if="state.loaded && state.total > 0" :page="state.page" :total="state.total" :page-size="PAGE" :disabled="state.loading" @update:page="(p) => void paged.load(p)" />
  </section>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ShoppingBagIcon } from '@heroicons/vue/24/outline'
import PEmpty from '@passport/components/PEmpty.vue'
import PPager from '@passport/components/PPager.vue'
import PPill from '@passport/components/PPill.vue'
import { listMyOrders } from '@passport/api/pay'
import { fmtLeft, fmtTime, toDate } from '@passport/utils/format'
import { fmtMoney } from '@passport/utils/money'
import { usePagedList } from '@passport/utils/paged'
import type { CashierOrder } from '@/types/v1/pay'

type Status = 'created' | 'paid' | 'closed' | 'expired' | 'refunded'

const PAGE = 20

const { t } = useI18n()
const router = useRouter()

const paged = usePagedList<CashierOrder>(listMyOrders, PAGE)
const state = paged.list

const tones: Record<Status, 'p' | 'ok' | 'warn' | 'off'> = {
  created: 'p',
  paid: 'ok',
  refunded: 'warn',
  closed: 'off',
  expired: 'off',
}

// 待支付但已过截止时间、还没被标为已超时的订单也按已超时显示
const payable = (o: CashierOrder) => o.status === 'created' && (toDate(o.expireTime)?.getTime() ?? 0) > Date.now()
const statusOf = (o: CashierOrder) => (o.status === 'created' && !payable(o) ? 'expired' : o.status) as Status

const payLink = (o: CashierOrder) => ({ name: 'pay', params: { orderNo: o.orderNo } })
const open = (o: CashierOrder) => void router.push(payLink(o))

onMounted(() => void paged.load())
</script>

<style scoped>
.wo {
  padding: 4px 0 10px;
}
.wo__err {
  padding: 12px 16px 0;
}
.wo__row {
  cursor: pointer;
}
.wo__row:hover td {
  background: var(--m-s2);
}
.wo__subject a {
  color: inherit;
  font-weight: 600;
  text-decoration: none;
}
.wo__no {
  color: var(--m-ink2);
  font-size: 13px;
}
.wo__amount {
  font-weight: 600;
}
.wo__status {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
</style>
