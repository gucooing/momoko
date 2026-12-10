<!-- 开放空间 · 举报与订单：玩家的举报（含照片审核）、玩家为实物填写的收货地址、按订单号查付费订单并补单或关单，当前子页记在 ?view=。 -->
<template>
  <ViewSwitch :title="t('ofGm.tabs.reports')" :views="views" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ExpressOrders from './reports/ExpressOrders.vue'
import OrderLookup from './reports/OrderLookup.vue'
import ReportList from './reports/ReportList.vue'
import ViewSwitch, { type OfView } from './ViewSwitch.vue'

const { t } = useI18n()

const views = computed<OfView[]>(() => [
  { key: 'reports', label: t('ofGm.reports.views.reports'), view: ReportList },
  { key: 'express', label: t('ofGm.reports.views.express'), view: ExpressOrders },
  { key: 'orders', label: t('ofGm.reports.views.orders'), view: OrderLookup },
])
</script>
