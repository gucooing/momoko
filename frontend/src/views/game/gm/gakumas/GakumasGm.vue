<!-- 学マス 的 GM 页面（/game/gm/:serverId?tab=…）：服务器能用时由外壳渲染。提供学マス 的上下文（manifest、实时 status、
     操作表与玩家列表），标签按服务端 manifest 出现；标签条、切换与读不到 manifest 时的说明用共用的 GmTabsView。 -->
<template>
  <GmTabsView :tabs="tabs" :loading="!ctx.liveLoaded.value" :error="error" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useGmServer } from '../server'
import GmTabsView, { type GmTab } from '../ui/GmTabsView.vue'
import { provideGakumasContext } from './context'
import { GM_TABS, gmTabView } from './tabList'

const { t } = useI18n()
const ctx = provideGakumasContext(useGmServer())

const tabs = computed<GmTab[]>(() =>
  ctx.manifest.value
    ? GM_TABS.flatMap((tab) => {
        const view = gmTabView(tab.key)
        if (!view || !tab.visible(ctx)) return []
        return [{ key: tab.key, label: t(tab.labelKey), icon: tab.icon, view, badge: tab.key === 'operations' ? ctx.pendingApprovals.value : 0 }]
      })
    : [],
)
const error = computed(() =>
  ctx.liveLoaded.value && !ctx.manifest.value ? { title: t('gm.shell.noManifestTitle'), description: ctx.liveError.value || t('gm.shell.noManifestDesc') } : undefined,
)
</script>
