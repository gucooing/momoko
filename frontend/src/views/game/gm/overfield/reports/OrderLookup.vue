<!-- 举报与订单 · 订单：按订单号查付费订单（游戏服务端的订单号），待付款或已付款未发货的可以补单，待付款的可以关单。 -->
<template>
  <AppPanel>
    <form class="ofol__find" @submit.prevent="lookup">
      <UInput v-model="orderId" :placeholder="t('ofGm.order.orderIdPh')" class="ofol__input" />
      <UButton type="submit" :loading="loading" icon="i-heroicons-magnifying-glass">{{ t('ofGm.common.search') }}</UButton>
    </form>
    <p class="ofol__hint">{{ t('ofGm.order.lookupHint') }}</p>
    <p v-if="error" class="ofol__error">{{ error }}</p>
    <PayOrderCard v-if="order" :key="order.orderId" :order="order" class="ofol__card" @update="(o) => (order = o)" />
  </AppPanel>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '@/api/overfield'
import type { PayOrder } from '@/types/v1/overfield/types'
import { useOverfieldContext } from '../context'
import PayOrderCard from '../PayOrderCard.vue'
import { errorMessage } from '../shared'

const { t } = useI18n()
const ctx = useOverfieldContext()

const orderId = ref('')
const order = ref<PayOrder>()
const loading = ref(false)
const error = ref('')

const lookup = async () => {
  const id = orderId.value.trim()
  if (!id) return
  loading.value = true
  error.value = ''
  order.value = undefined
  try {
    order.value = await api.getPayOrder(ctx.serverId.value, id)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.ofol__find {
  display: flex;
  gap: 8px;
}
.ofol__input {
  width: 360px;
  max-width: 100%;
}
.ofol__hint {
  margin: 10px 0 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofol__error {
  margin: 10px 0 0;
  font-size: 13px;
  color: var(--m-bad);
}
.ofol__card {
  margin-top: 16px;
}
</style>
