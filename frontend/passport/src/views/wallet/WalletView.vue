<!-- 钱包：上面是余额，下面是订单 / 收支明细两个表格（?tab= 切换，各自只在打开时读一次）。 -->
<template>
  <div class="wl">
    <h1 class="pp-title wl__title">{{ t('nav.wallet') }}</h1>

    <section class="pp-card wl__bal">
      <span class="wl__bal-label">{{ t('wallet.balance') }}</span>
      <span class="pp-num wl__bal-value">{{ fmtMoney(session.me?.balance ?? 0) }}</span>
      <span class="wl__bal-hint">{{ t('wallet.balanceHint') }}</span>
      <p v-if="balanceError" class="pp-error">{{ balanceError }}</p>
    </section>

    <nav class="pp-utabs" role="tablist" :aria-label="t('nav.wallet')">
      <button
        v-for="x in tabs"
        :key="x.key"
        type="button"
        role="tab"
        :aria-selected="tab === x.key"
        :class="{ 'is-on': tab === x.key }"
        @click="go(x.key)"
      >
        <component :is="x.icon" class="wl__ico" aria-hidden="true" />
        {{ x.label }}
      </button>
    </nav>

    <KeepAlive>
      <component :is="current" />
    </KeepAlive>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, type Component } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { BanknotesIcon, ShoppingBagIcon } from '@heroicons/vue/24/outline'
import { useSessionStore } from '@passport/stores/session'
import { errorText } from '@passport/utils/format'
import { fmtMoney } from '@passport/utils/money'
import OrdersTable from './OrdersTable.vue'
import TransactionsTable from './TransactionsTable.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()

const views: Record<string, Component> = {
  orders: OrdersTable,
  transactions: TransactionsTable,
}

const tab = computed(() => {
  const q = String(route.query.tab || 'orders')
  return q in views ? q : 'orders'
})
const current = computed(() => views[tab.value])

const tabs = computed(() => [
  { key: 'orders', label: t('wallet.orders'), icon: ShoppingBagIcon },
  { key: 'transactions', label: t('wallet.transactions'), icon: BanknotesIcon },
])

const go = (key: string) => {
  void router.replace({ query: { ...route.query, tab: key } })
}

// 进来时重新读一次账号信息，余额是最新的
const balanceError = ref('')
onMounted(async () => {
  try {
    await session.loadMe()
  } catch (e) {
    balanceError.value = errorText(e)
  }
})
</script>

<style scoped>
.wl {
  width: 100%;
  max-width: 1000px;
  margin: 0 auto;
  padding: 18px 20px 42px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.wl__title {
  font-size: 22px;
}
.wl__bal {
  padding: 20px 22px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.wl__bal-label {
  font-size: 13px;
  color: var(--m-ink2);
}
.wl__bal-value {
  font-size: 32px;
  font-weight: 700;
}
.wl__bal-hint {
  font-size: 12px;
  color: var(--m-ink2);
}
.wl__ico {
  width: 16px;
  height: 16px;
}
@media (max-width: 768px) {
  .wl {
    padding: 16px;
  }
  .wl__title {
    font-size: 18px;
  }
}
</style>
