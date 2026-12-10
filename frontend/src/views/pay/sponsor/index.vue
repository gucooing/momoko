<!-- 赞助（权限 sponsor:manage）：通行证「赞助」页的内容。两个标签（?tab=）：赞助渠道（玩家点开前往的地址）、每月成本（每一项与合计）。 -->
<template>
  <div class="spp">
    <PageHeader :title="t('sponsorAdmin.title')" :description="t('sponsorAdmin.description')" />

    <nav class="spp__tabs" role="tablist" :aria-label="t('sponsorAdmin.title')">
      <button
        v-for="k in TABS"
        :key="k"
        type="button"
        role="tab"
        class="spp__tab"
        :class="{ 'is-on': tab === k }"
        :aria-selected="tab === k"
        @click="setTab(k)"
      >
        {{ t(`sponsorAdmin.tabs.${k}`) }}
      </button>
    </nav>

    <ChannelsTab v-if="tab === 'channels'" />
    <CostsTab v-else />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import ChannelsTab from './ChannelsTab.vue'
import CostsTab from './CostsTab.vue'

defineOptions({ name: 'PaySponsor' })

const TABS = ['channels', 'costs'] as const
type TabKey = (typeof TABS)[number]

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const tab = computed<TabKey>(() => {
  const v = route.query.tab
  return typeof v === 'string' && (TABS as readonly string[]).includes(v) ? (v as TabKey) : 'channels'
})

const setTab = (k: TabKey) => {
  if (k === tab.value) return
  void router.replace({ query: { tab: k } })
}
</script>

<style scoped>
.spp {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.spp__tabs {
  display: flex;
  gap: 26px;
  overflow-x: auto;
  border-bottom: 1px solid var(--el-border-color-light);
  scrollbar-width: none;
}
.spp__tabs::-webkit-scrollbar {
  display: none;
}
.spp__tab {
  flex: none;
  min-height: var(--cmp-subnav-height, 44px);
  padding: 0 2px;
  border: 0;
  border-bottom: 3px solid transparent;
  margin-bottom: -1px;
  background: transparent;
  color: var(--el-text-color-secondary);
  font: inherit;
  font-size: var(--cmp-subnav-font-size, 0.9375rem);
  font-weight: 700;
  white-space: nowrap;
  cursor: pointer;
  transition:
    color 0.15s,
    border-color 0.15s;
}
.spp__tab:hover {
  color: var(--el-text-color-primary);
}
.spp__tab.is-on {
  color: var(--el-text-color-primary);
  border-bottom-color: var(--m-p);
}
</style>
