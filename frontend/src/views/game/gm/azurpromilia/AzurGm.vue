<!-- 蓝色星原的 GM 页面（/game/gm/:serverId?tab=…）：服务器能用时由外壳渲染。提供蓝色星原的上下文；标签条与切换用共用的
     GmTabsView，「操作与日志」是各游戏共用的 OperationsTab，其余标签是蓝色星原自己的功能。 -->
<template>
  <GmTabsView :tabs="tabs" />
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import OperationsTab from '../operations/OperationsTab.vue'
import { useGmServer } from '../server'
import GmTabsView, { type GmTab } from '../ui/GmTabsView.vue'
import { provideAzurContext } from './context'

const VIEWS = {
  home: defineAsyncComponent(() => import('./HomeTab.vue')),
  players: defineAsyncComponent(() => import('./PlayersTab.vue')),
  mail: defineAsyncComponent(() => import('./MailTab.vue')),
  codes: defineAsyncComponent(() => import('./CodesTab.vue')),
  prices: defineAsyncComponent(() => import('./PricesTab.vue')),
}

const { t } = useI18n()
const ctx = provideAzurContext(useGmServer())

const tabs = computed<GmTab[]>(() => [
  { key: 'home', label: t('gm.tabs.home'), icon: 'HOutline:PresentationChartLineIcon', view: VIEWS.home },
  { key: 'players', label: t('gm.tabs.players'), icon: 'HOutline:UsersIcon', view: VIEWS.players },
  { key: 'mail', label: t('gm.tabs.mail'), icon: 'HOutline:EnvelopeIcon', view: VIEWS.mail },
  { key: 'codes', label: t('gm.tabs.codes'), icon: 'HOutline:TicketIcon', view: VIEWS.codes },
  { key: 'prices', label: t('gmPay.tab'), icon: 'HOutline:BanknotesIcon', view: VIEWS.prices },
  { key: 'operations', label: t('gm.tabs.operations'), icon: 'HOutline:CommandLineIcon', view: OperationsTab, badge: ctx.pendingApprovals.value },
])
</script>
