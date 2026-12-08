<!-- 标签页分组的页面壳：一个菜单路由（如 /docker）里按 ?tab= 显示对应子视图。
     换标签就换一个子视图：新标签重新创建、重新读数据，离开的标签卸载（定时刷新、连接随之停掉）。
     子视图的代码第一次用到时才下载（入口上悬停时已预取，见 router/prefetch.ts）。没有任何可见标签时显示无权限提示。 -->
<template>
  <component :is="pageTabComponent(current)" v-if="current" :key="current.key" />
  <EmptyState
    v-else
    icon="HOutline:LockClosedIcon"
    :title="t('pageGroup.noAccessTitle')"
    :description="t('pageGroup.noAccessDesc')"
  />
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { pageTabComponent, usePageGroupTabs, type PageGroupKey } from '@/config/pageGroups'

const props = defineProps<{ group: PageGroupKey }>()
const { t } = useI18n()
const { current } = usePageGroupTabs(props.group)
</script>
