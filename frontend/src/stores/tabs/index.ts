import { defineStore } from 'pinia'
import type { RouteLocationNormalizedLoaded } from 'vue-router'
import { MenuType, type MenuInfo } from '@/types/v1/system'
import { translate as t } from '@/locales'
import { pageKeyOf } from '@/router/pageKey'

export interface TabItem {
  path: string
  fullPath: string
  title: string
  icon?: string
  closable: boolean
  name?: string | symbol
}

export const useTabsStore = defineStore('tabs', () => {
  const tabs = ref<TabItem[]>([])
  const activePath = ref<string>('')

  const findMenuByPath = (menus: MenuInfo[], path: string): MenuInfo | null => {
    for (const item of menus) {
      if (item.type === MenuType.MenuType_Menu && item.path === path) {
        return item
      }
      if (item.children?.length) {
        const child = findMenuByPath(item.children, path)
        if (child) return child
      }
    }
    return null
  }

  const addTab = (route: RouteLocationNormalizedLoaded) => {
    // 只有声明了 meta.tab 的页面进标签栏（菜单页和外壳里的详情页）
    if (!route.meta?.tab) return

    if (!tabs.value.some((tab) => tab.path === '/dashboard/home')) {
      const menuStore = useMenuStore()
      const homeMenu = findMenuByPath(menuStore.menuList, '/dashboard/home')
      if (homeMenu) {
        tabs.value.unshift({
          path: homeMenu.path,
          fullPath: homeMenu.path,
          title: homeMenu.title,
          icon: homeMenu.icon,
          closable: false,
          name: 'HomeView',
        })
      }
    }

    // 同一页面（只是页内参数不同，见 router/pageKey.ts）是同一个标签，只更新地址
    const existTab = tabs.value.find((tab) => pageKeyOf(tab.fullPath) === pageKeyOf(route.fullPath))
    if (existTab) {
      existTab.fullPath = route.fullPath
      activePath.value = route.fullPath
      return
    }

    const rawTitle = route.query?.tabTitle
    const queryTitle =
      typeof rawTitle === 'string'
        ? rawTitle.trim()
        : Array.isArray(rawTitle) && typeof rawTitle[0] === 'string'
          ? rawTitle[0].trim()
          : ''

    tabs.value.push({
      path: route.path,
      fullPath: route.fullPath,
      title: queryTitle || (route.meta?.title as string) || route.name?.toString() || t('utils.tabs.unnamed'),
      icon: route.meta?.icon as string | undefined,
      closable: route.path !== '/home' && route.path !== '/',
      name: route.name,
    })

    activePath.value = route.fullPath
    if (tabs.value.length === 1) {
      tabs.value[0]!.closable = false
    }
  }

  const removeTab = (fullPath: string) => {
    const index = tabs.value.findIndex((tab) => tab.fullPath === fullPath)
    if (index === -1) return

    const isActive = tabs.value[index]?.fullPath === activePath.value
    tabs.value.splice(index, 1)

    if (isActive && tabs.value.length > 0) {
      const nextTab = tabs.value[index] || tabs.value[index - 1]
      if (nextTab) {
        activePath.value = nextTab.fullPath
      }
    }

    if (tabs.value.length === 1) {
      tabs.value[0]!.closable = false
    }
  }

  const clearTabs = () => {
    tabs.value = []
    activePath.value = ''
  }

  return {
    tabs,
    activePath,
    addTab,
    removeTab,
    clearTabs,
  }
})
