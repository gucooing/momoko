<!-- 支付 · 钱包：没有 ?user= 时是钱包列表，点一行进 ?user={id} 看这个钱包的余额与收支流水。 -->
<template>
  <div class="pay-page">
    <PageHeader :title="t('payAdmin.pages.wallets')" />
    <WalletDetail v-if="userId" :user-id="userId" @back="open('')" />
    <WalletList v-else @open="open" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import WalletDetail from '../components/WalletDetail.vue'
import WalletList from '../components/WalletList.vue'

defineOptions({ name: 'PayWallets' })

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const userId = computed(() => (typeof route.query.user === 'string' ? route.query.user : ''))

const open = (user: string) => {
  void router.push({ query: user ? { user } : {} })
}
</script>

<style scoped>
.pay-page {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
</style>
