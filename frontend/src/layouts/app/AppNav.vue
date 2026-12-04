<!-- 导航容器：读 menuStore.sidebarMenuList（已按启用状态、当前节点权限与隐藏设置过滤），递归渲染 AppNavItem。
     当前所在的入口：路径等于当前页面、或是当前页面上级路径的菜单里路径最长的那个（服务器详情 /game/servers/:id 落在「游戏服务器」，
     GM 的任何页面落在「GM 运营」）。 -->
<template>
  <nav class="app-nav" :class="{ 'is-collapsed': collapsed }" :aria-label="t('shell.nav.main')">
    <AppNavItem
      v-for="item in items"
      :key="item.id"
      :item="item"
      :depth="0"
      :collapsed="collapsed"
    />
  </nav>
</template>

<script setup lang="ts">
import AppNavItem, { NAV_ACTIVE_PATH } from './AppNavItem.vue'
import { useI18n } from 'vue-i18n'
import type { MenuInfo } from '@/types/v1/system'

defineProps<{ collapsed?: boolean }>()
const menuStore = useMenuStore()
const { t } = useI18n()
const route = useRoute()
const items = computed(() => menuStore.sidebarMenuList)

const paths = computed(() => {
  const out: string[] = []
  const walk = (list: MenuInfo[]) => {
    for (const m of list) {
      if (m.path) out.push(m.path)
      if (m.children?.length) walk(m.children)
    }
  }
  walk(items.value)
  return out
})
const activePath = computed(() => {
  const here = route.path
  let best = ''
  for (const p of paths.value) {
    if ((here === p || (p !== '/' && here.startsWith(`${p}/`))) && p.length > best.length) best = p
  }
  return best
})
provide(NAV_ACTIVE_PATH, activePath)
</script>

<style scoped lang="scss">
.app-nav {
  display: flex;
  flex-direction: column;
  padding: 0 16px 8px;
}
.app-nav.is-collapsed {
  padding: 0 10px 8px;
}
</style>
