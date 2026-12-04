<template>
  <div class="page">
    <h1 class="pp-title page__title">{{ t('cashier.title') }}</h1>
    <p v-if="error && !order" class="pp-error">{{ error }}</p>

    <section v-if="order" class="pp-card box">
      <div class="box__amount">
        <span class="box__label">{{ t('cashier.amount') }}</span>
        <span class="pp-num box__value">{{ fmtMoney(order.amount) }}</span>
      </div>
      <dl class="box__dl">
        <div>
          <dt>{{ t('cashier.merchant') }}</dt>
          <dd>{{ order.merchantName || '—' }}</dd>
        </div>
        <div>
          <dt>{{ t('cashier.subject') }}</dt>
          <dd>{{ order.subject }}</dd>
        </div>
        <div>
          <dt>{{ t('cashier.orderNo') }}</dt>
          <dd class="pp-num">{{ order.orderNo }}</dd>
        </div>
        <div>
          <dt>{{ t('cashier.created') }}</dt>
          <dd class="pp-num">{{ fmtTime(order.createTime) }}</dd>
        </div>
        <div v-if="order.status === 'created'">
          <dt>{{ t('cashier.balance') }}</dt>
          <dd class="pp-num">{{ fmtMoney(balance) }}</dd>
        </div>
      </dl>

      <template v-if="order.status === 'created' && open">
        <p v-if="short" class="box__warn">{{ t('cashier.insufficient') }}</p>
        <p v-if="error" class="pp-error">{{ error }}</p>
        <PButton block size="lg" :disabled="short" :loading="paying" @click="pay">{{ t('cashier.confirm', { n: fmtMoney(order.amount) }) }}</PButton>
        <span class="box__hint">{{ t('cashier.expiresIn', { left: fmtLeft(order.expireTime) }) }}</span>
      </template>
      <div v-else class="box__state" :class="`is-${state}`">
        <span class="box__state-title">{{ t(`cashier.${state}`) }}</span>
        <span class="box__hint">{{ t(`cashier.${state}Hint`) }}</span>
      </div>
      <PButton block variant="ghost" :to="{ name: 'wallet' }">{{ t('cashier.toWallet') }}</PButton>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import PButton from '@passport/components/PButton.vue'
import * as api from '@passport/api/pay'
import { useSessionStore } from '@passport/stores/session'
import { errorText, fmtLeft, fmtTime, toDate } from '@passport/utils/format'
import { fmtMoney } from '@passport/utils/money'
import type { CashierOrder } from '@/types/v1/pay'

const { t } = useI18n()
const route = useRoute()

const order = ref<CashierOrder>()
const session = useSessionStore()
const balance = computed(() => session.me?.balance ?? 0)
const paying = ref(false)
const error = ref('')

const orderNo = computed(() => String(route.params.orderNo || ''))
const open = computed(() => {
  const d = toDate(order.value?.expireTime)
  return !!d && d.getTime() > Date.now()
})
const short = computed(() => !!order.value && Number(balance.value) < Number(order.value.amount))
const state = computed(() => {
  switch (order.value?.status) {
    case 'paid':
      return 'paid'
    case 'refunded':
      return order.value?.markedPaid ? 'refundedMarked' : 'refunded'
    case 'expired':
      return 'expired'
    default:
      return 'closed'
  }
})

const load = async () => {
  error.value = ''
  try {
    const [o] = await Promise.all([api.getCashierOrder(orderNo.value), session.loadMe()])
    order.value = o
  } catch (e) {
    error.value = errorText(e)
  }
}

const pay = async () => {
  paying.value = true
  error.value = ''
  try {
    order.value = await api.payCashierOrder(orderNo.value)
    await session.loadMe()
  } catch (e) {
    error.value = errorText(e)
    await load()
  } finally {
    paying.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.page {
  width: 100%;
  max-width: 520px;
  margin: 0 auto;
  padding: 18px 20px 42px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.page__title {
  font-size: 22px;
}
.box {
  padding: 22px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.box__amount {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
}
.box__label {
  font-size: 13px;
  color: var(--m-ink2);
}
.box__value {
  font-size: 34px;
  font-weight: 700;
}
.box__dl {
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 14px;
}
.box__dl > div {
  display: flex;
  justify-content: space-between;
  gap: 16px;
}
.box__dl dt {
  color: var(--m-ink2);
}
.box__dl dd {
  margin: 0;
  text-align: right;
  word-break: break-all;
}
.box__warn {
  margin: 0;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--m-warnSoft);
  color: var(--m-warn);
  font-size: 13px;
}
.box__hint {
  font-size: 12px;
  color: var(--m-ink2);
  text-align: center;
}
.box__state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  padding: 8px 0;
}
.box__state-title {
  font-size: 17px;
  font-weight: 600;
}
.box__state.is-paid .box__state-title {
  color: var(--m-ok);
}
@media (max-width: 768px) {
  .page {
    padding: 16px;
  }
  .page__title {
    font-size: 18px;
  }
}
</style>
