<!-- 内容区：当前页面 + 内边距/限宽。
     页面不缓存：离开就卸载（定时刷新、连接随之停掉），再进来重新创建、重新读数据。一个页面一个实例，
     键是 router/pageKey.ts 的 pageKeyOf：只改 ?tab= 这类页内参数时页面不重建，路径或其他参数变了就新建。
     新页面一到就挂上，只有一个不占等待的淡入（不等旧页面淡出）；换页回到顶部。 -->
<template>
  <main ref="mainRef" class="app-content" :class="{ 'app-content--bleed': isBleed }">
    <RouterView v-slot="{ Component, route: r }">
      <div :key="pageKeyOf(r.fullPath)" class="app-page">
        <component :is="Component" />
      </div>
    </RouterView>
  </main>
</template>

<script setup lang="ts">
import { pageKeyOf } from '@/router/pageKey'
import { useContentFullBleed } from '@/composables/useAppLayout'

const route = useRoute()

const mainRef = useTemplateRef<HTMLElement>('mainRef')
watch(
  () => pageKeyOf(route.fullPath),
  () => {
    if (mainRef.value) mainRef.value.scrollTop = 0
  },
  { flush: 'post' },
)

// 全出血：静态路由用 meta.fullBleed（终端页）；动态菜单页由页面自身声明（见 useFullBleed）。
const contentFullBleed = useContentFullBleed()
const isBleed = computed(() => !!route.meta?.fullBleed || contentFullBleed.value)
</script>

<style scoped lang="scss">
.app-content {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  background: var(--app-surface-page);
  padding: 14px 12px calc(24px + env(safe-area-inset-bottom));
}
@media (width >= 992px) {
  .app-content {
    /* 页面边距跟随主题的组件尺寸（theme/sizeTokens.ts · layout） */
    padding: var(--cmp-page-padding-top) var(--cmp-page-padding-x) 40px;
  }
}
.app-page {
  display: flex;
  flex-direction: column;
  min-height: 100%;
  min-width: 0;
  max-width: 1600px;
  margin: 0 auto;
  width: 100%;
  animation: app-page-in 0.16s ease-out;
}
@keyframes app-page-in {
  from {
    opacity: 0;
    transform: translateY(4px);
  }
}
@media (prefers-reduced-motion: reduce) {
  .app-page {
    animation: none;
  }
}
/* 全出血工具页（文件管理/终端）：内容区自身不滚，由页内双栏/终端主体各自滚，避免树变高把整页（含列表）一起拖走。 */
.app-content--bleed {
  padding: 0 0 env(safe-area-inset-bottom);
  overflow: hidden;
}
.app-content--bleed .app-page {
  max-width: none;
  height: 100%;
  min-height: 0;
}
</style>
