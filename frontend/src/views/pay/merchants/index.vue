<template>
  <div class="pay-page">
    <PageHeader :title="t('payAdmin.pages.merchants')" />
    <MerchantsList />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import MerchantsList from '../components/MerchantsList.vue'

defineOptions({ name: 'PayMerchants' })

const { t } = useI18n()
</script>

<style scoped>
.pay-page {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
</style>
