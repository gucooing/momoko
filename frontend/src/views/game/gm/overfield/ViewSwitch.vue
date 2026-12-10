<!-- 开放空间 GM 标签里的子页（如「公告与消息」的滚动公告 / 立即发送 / 推荐频道 / 问卷）：上面是分段按钮，当前子页记在 ?view=
     （第一个子页不写）；切换就新建那一页、重新读数据。 -->
<template>
  <div class="ofv">
    <div class="ofv__head">
      <h2 class="ofv__h">{{ title }}</h2>
      <nav class="ofv__seg" role="tablist">
        <button
          v-for="v in views"
          :key="v.key"
          type="button"
          role="tab"
          class="ofv__seg-btn"
          :class="{ 'is-on': current.key === v.key }"
          :aria-selected="current.key === v.key"
          @click="setView(v.key)"
        >
          {{ v.label }}
        </button>
      </nav>
    </div>
    <component :is="current.view" :key="current.key" />
  </div>
</template>

<script setup lang="ts">
import { computed, type Component } from 'vue'
import { useRoute, useRouter } from 'vue-router'

export interface OfView {
  key: string
  label: string
  view: Component
}

const props = defineProps<{ title: string; views: OfView[] }>()
const route = useRoute()
const router = useRouter()

const current = computed(() => props.views.find((v) => v.key === route.query.view) || props.views[0]!)
const setView = (key: string) => void router.replace({ query: { ...route.query, view: key === props.views[0]?.key ? undefined : key } })
</script>

<style scoped>
.ofv {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}
.ofv__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px 16px;
}
.ofv__h {
  margin: 0;
  font-family: var(--app-font-display);
  font-size: 20px;
  font-weight: 600;
}
.ofv__seg {
  display: inline-flex;
  gap: 4px;
  padding: 3px;
  border-radius: var(--app-radius-pill);
  background: var(--el-fill-color-light);
  overflow-x: auto;
  max-width: 100%;
}
.ofv__seg-btn {
  flex: none;
  padding: 5px 14px;
  border: 0;
  border-radius: var(--app-radius-pill);
  background: transparent;
  color: var(--el-text-color-secondary);
  font: inherit;
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
}
.ofv__seg-btn.is-on {
  background: var(--el-bg-color);
  color: var(--el-text-color-primary);
  box-shadow: var(--el-box-shadow-lighter);
}
</style>
