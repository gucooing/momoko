<template>
  <div class="pay-page">
    <PageHeader :title="t('payAdmin.pages.orders')" />
    <OrdersList @wallet="(user) => router.push({ path: '/pay/wallets', query: { user } })" />
  </div>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import OrdersList from '../components/OrdersList.vue'

defineOptions({ name: 'PayOrders' })

const { t } = useI18n()
const router = useRouter()
</script>

<style scoped>
.pay-page {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
</style>
