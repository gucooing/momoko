<!-- 开放空间 游戏空间 · 我的订单：我在这台服务器上的付费订单（按下单时间倒序，最近 100 笔）。 -->
<template>
  <div class="ofo">
    <p class="pp-hint">{{ t('game.of.orders.hint', { n: LIMIT }) }}</p>
    <p v-if="error" class="pp-error">{{ t('game.loadFailed', { msg: error }) }}</p>
    <div class="pp-card pp-table">
      <table>
        <thead>
          <tr>
            <th>{{ t('game.of.orders.cols.product') }}</th>
            <th class="is-num">{{ t('game.of.orders.cols.amount') }}</th>
            <th>{{ t('game.of.orders.cols.status') }}</th>
            <th>{{ t('game.of.orders.cols.created') }}</th>
            <th>{{ t('game.of.orders.cols.done') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="o in orders" :key="o.orderId">
            <td>
              <span class="ofo__product">{{ productOf(o) }}</span>
              <span v-if="o.toPid" class="pp-hint ofo__gift">{{ t('game.of.orders.giftTo', { pid: o.toPid }) }}</span>
            </td>
            <td class="is-num pp-num">{{ fmtMoney(o.amount) }}</td>
            <td>
              <span class="pp-tag" :class="{ 'pp-tag--g': o.status === 'delivered', 'pp-tag--p': o.status === 'created' || o.status === 'paid' }">
                {{ statusOf(o.status) }}
              </span>
            </td>
            <td class="pp-num">{{ o.createdAt ? fmtTime(o.createdAt) : '—' }}</td>
            <td class="pp-num">{{ doneOf(o) }}</td>
          </tr>
          <tr v-if="!orders.length && !loading">
            <td colspan="5" class="pp-hint ofo__empty">{{ t('game.of.orders.empty') }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import * as of from '@passport/api/overfield'
import { errorText, fmtTime } from '@passport/utils/format'
import { fmtMoney } from '@passport/utils/money'
import type { ItemNames } from '@/games/overfield/items'
import type { PayOrder } from '@/types/v1/overfield/types'

const props = defineProps<{ serverId: string; itemNames: ItemNames }>()
const { t, te } = useI18n()
const LIMIT = 100

const orders = shallowRef<PayOrder[]>([])
const loading = ref(false)
const error = ref('')

const productOf = (o: PayOrder) => o.productName || (o.itemId ? `${props.itemNames.name(o.itemId) || '…'} ×${o.itemNum}` : '—')
const statusOf = (s: string) => (te(`game.of.orders.status.${s}`) ? t(`game.of.orders.status.${s}`) : s || '—')
const doneOf = (o: PayOrder) => [o.paidAt, o.deliveredAt].filter(Boolean).map((ms) => fmtTime(ms)).join(' / ') || '—'

const load = async () => {
  loading.value = true
  try {
    orders.value = (await of.listMyPayOrders(props.serverId, LIMIT)).items
    error.value = ''
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loading.value = false
  }
}

void load()
</script>

<style scoped>
.ofo {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.ofo > .pp-hint,
.ofo > .pp-error {
  margin: 0;
}
.ofo__product {
  display: block;
}
.ofo__gift {
  display: block;
  font-size: 12px;
}
.ofo__empty {
  text-align: center;
}
</style>
