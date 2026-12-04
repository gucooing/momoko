<!-- GM 页面的页内标签（/game/gm/:serverId?tab=…）：所有游戏共用同一个标签条与切换方式，游戏只给出有哪些标签。
     标签一行放不下时横向滑动（竖向滚轮换成横向，当前标签自动滚进可见区域）；视图按需加载并保活。
     游戏服务端的数据还没读完时显示占位，读不到时显示原因。 -->
<template>
  <div class="gmt">
    <nav v-if="tabs.length" ref="tabsEl" class="gmt__tabs" :aria-label="t('gm.shell.tabsLabel')" @wheel="onTabsWheel">
      <RouterLink
        v-for="tab in tabs"
        :key="tab.key"
        :to="{ path: route.path, query: { tab: tab.key } }"
        replace
        class="gmt__tab"
        :class="{ 'is-on': current?.key === tab.key }"
        :aria-current="current?.key === tab.key ? 'page' : undefined"
      >
        <component :is="menuStore.iconComponents[tab.icon]" class="gmt__tab-icon" />
        {{ tab.label }}
        <span v-if="tab.badge" class="gmt__tab-badge m-num">{{ tab.badge }}</span>
      </RouterLink>
    </nav>
    <div v-if="loading" class="gmt__loading" aria-busy="true" />
    <EmptyState v-else-if="error" icon="HOutline:SignalSlashIcon" :title="error.title" :description="error.description" />
    <KeepAlive v-else-if="current">
      <component :is="current.view" :key="current.key" />
    </KeepAlive>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'

/** 一个页内标签：视图组件由游戏模块给出（异步组件按需加载）。 */
export interface GmTab {
  key: string
  label: string
  icon: string
  view: Component
  /** 标签上的数字（例如待审批数；0 不显示） */
  badge?: number
}

const props = defineProps<{
  tabs: GmTab[]
  /** 游戏服务端的数据还没读完 */
  loading?: boolean
  /** 读不到游戏服务端的数据：显示原因，不显示标签内容 */
  error?: { title: string; description: string }
}>()

const { t } = useI18n()
const route = useRoute()
const menuStore = useMenuStore()

const current = computed(() => {
  const wanted = typeof route.query.tab === 'string' ? route.query.tab : ''
  return props.tabs.find((tab) => tab.key === wanted) || props.tabs[0]
})

const tabsEl = ref<HTMLElement | null>(null)
const onTabsWheel = (e: WheelEvent) => {
  const el = tabsEl.value
  if (!el || el.scrollWidth <= el.clientWidth || Math.abs(e.deltaY) <= Math.abs(e.deltaX)) return
  el.scrollLeft += e.deltaY
  e.preventDefault()
}
watch(
  () => [current.value?.key, props.tabs.length],
  async () => {
    await nextTick()
    tabsEl.value?.querySelector<HTMLElement>('.is-on')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  },
  { immediate: true },
)
</script>

<style scoped lang="scss">
.gmt {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
.gmt__loading {
  min-height: 240px;
  border-radius: var(--app-radius-lg);
  background: var(--el-fill-color-light);
  opacity: 0.6;
}
.gmt__tabs {
  display: flex;
  gap: 6px;
  overflow-x: auto;
  padding: 6px;
  border-radius: 999px;
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color-light);
  align-self: flex-start;
  max-width: 100%;
  scrollbar-width: none;
}
.gmt__tabs::-webkit-scrollbar {
  display: none;
}
.gmt__tab {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 32px;
  padding: 0 14px;
  border-radius: 999px;
  color: var(--el-text-color-secondary);
  font-weight: 500;
  font-size: 13px;
  text-decoration: none;
  white-space: nowrap;
}
.gmt__tab:hover {
  color: var(--el-text-color-primary);
}
.gmt__tab.is-on {
  background: var(--m-g, var(--m-p));
  color: var(--m-gOn, var(--m-pOn));
}
.gmt__tab-icon {
  width: 16px;
  height: 16px;
}
.gmt__tab-badge {
  padding: 0 7px;
  border-radius: 999px;
  background: var(--m-bad);
  color: var(--m-s);
  font-size: 11px;
}
</style>
