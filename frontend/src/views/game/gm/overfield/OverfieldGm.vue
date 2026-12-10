<!-- 开放空间的 GM 页面（/game/gm/:serverId?tab=…）：服务器能用时由外壳渲染。提供开放空间的上下文；标签条与切换用共用的
     GmTabsView，「操作与日志」是各游戏共用的 OperationsTab，其余标签是开放空间自己的功能（按 GM 文档组织）。 -->
<template>
  <GmTabsView :tabs="tabs" />
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import OperationsTab from '../operations/OperationsTab.vue'
import { useGmServer } from '../server'
import GmTabsView, { type GmTab } from '../ui/GmTabsView.vue'
import { provideOverfieldContext } from './context'

const VIEWS = {
  home: defineAsyncComponent(() => import('./HomeTab.vue')),
  players: defineAsyncComponent(() => import('./PlayersTab.vue')),
  mail: defineAsyncComponent(() => import('./MailTab.vue')),
  codes: defineAsyncComponent(() => import('./CodesTab.vue')),
  notices: defineAsyncComponent(() => import('./NoticesTab.vue')),
  modules: defineAsyncComponent(() => import('./ModulesTab.vue')),
  reports: defineAsyncComponent(() => import('./ReportsTab.vue')),
  activities: defineAsyncComponent(() => import('./ActivitiesTab.vue')),
}

const { t } = useI18n()
const ctx = provideOverfieldContext(useGmServer())

const tabs = computed<GmTab[]>(() => [
  { key: 'home', label: t('gm.tabs.home'), icon: 'HOutline:PresentationChartLineIcon', view: VIEWS.home },
  { key: 'players', label: t('gm.tabs.players'), icon: 'HOutline:UsersIcon', view: VIEWS.players },
  { key: 'mail', label: t('gm.tabs.mail'), icon: 'HOutline:EnvelopeIcon', view: VIEWS.mail },
  { key: 'codes', label: t('gm.tabs.codes'), icon: 'HOutline:TicketIcon', view: VIEWS.codes },
  { key: 'notices', label: t('ofGm.tabs.notices'), icon: 'HOutline:MegaphoneIcon', view: VIEWS.notices },
  { key: 'modules', label: t('ofGm.tabs.modules'), icon: 'HOutline:AdjustmentsHorizontalIcon', view: VIEWS.modules },
  { key: 'reports', label: t('ofGm.tabs.reports'), icon: 'HOutline:ClipboardDocumentListIcon', view: VIEWS.reports },
  { key: 'activities', label: t('ofGm.tabs.activities'), icon: 'HOutline:SparklesIcon', view: VIEWS.activities },
  { key: 'operations', label: t('gm.tabs.operations'), icon: 'HOutline:CommandLineIcon', view: OperationsTab, badge: ctx.pendingApprovals.value },
])
</script>
