<!-- 客户端 Hook（权限 game:hook）：两个标签（?tab=）：Hook 包（已上传的包，上传与删除）、访问记录（玩家下载包与申请密钥的记录）。
     页面挂着时把文件拖进窗口就能上传：松手后切到 Hook 包标签，交给它逐个上传。 -->
<template>
  <div class="chp">
    <PageHeader :title="t('clientHook.title')" :description="t('clientHook.description')">
      <template #actions>
        <UButton icon="i-lucide-upload" @click="openUpload">{{ t('clientHook.upload.button') }}</UButton>
      </template>
    </PageHeader>

    <nav class="chp__tabs" role="tablist" :aria-label="t('clientHook.title')">
      <button
        v-for="k in TABS"
        :key="k"
        type="button"
        role="tab"
        class="chp__tab"
        :class="{ 'is-on': tab === k }"
        :aria-selected="tab === k"
        @click="setTab(k)"
      >
        {{ t(`clientHook.tabs.${k}`) }}
      </button>
    </nav>

    <HooksTab v-if="tab === 'hooks'" v-model:upload-open="uploadOpen" v-model:dropped="dropped" />
    <AccessesTab v-else />

    <div v-if="dropActive" class="chp__drop" aria-hidden="true">
      <UIcon name="i-lucide-upload" />
      <span>{{ t('clientHook.upload.dropRelease') }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import HooksTab from './HooksTab.vue'
import AccessesTab from './AccessesTab.vue'

defineOptions({ name: 'GameClientHooks' })

const TABS = ['hooks', 'accesses'] as const
type TabKey = (typeof TABS)[number]

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const uploadOpen = ref(false)

const tab = computed<TabKey>(() => {
  const v = route.query.tab
  return typeof v === 'string' && (TABS as readonly string[]).includes(v) ? (v as TabKey) : 'hooks'
})

const setTab = (k: TabKey) => {
  if (k === tab.value) return
  const query: Record<string, string> = { tab: k }
  void router.replace({ query })
}

// 上传在 Hook 包标签里进行（上传完那里刷新列表）
const openUpload = () => {
  setTab('hooks')
  uploadOpen.value = true
}

// —— 拖放上传：整个窗口都能放，页面卸载时停掉监听 ——
const dropped = ref<File[]>([])
const dropActive = ref(false)
let dragDepth = 0
const hasFiles = (e: DragEvent) => Array.from(e.dataTransfer?.types ?? []).includes('Files')
const onDragEnter = (e: DragEvent) => {
  if (!hasFiles(e)) return
  e.preventDefault()
  dragDepth += 1
  dropActive.value = true
}
const onDragOver = (e: DragEvent) => {
  if (!hasFiles(e)) return
  e.preventDefault()
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy'
}
const onDragLeave = (e: DragEvent) => {
  if (!hasFiles(e)) return
  dragDepth = Math.max(0, dragDepth - 1)
  if (!dragDepth) dropActive.value = false
}
const onDrop = (e: DragEvent) => {
  if (!hasFiles(e)) return
  e.preventDefault()
  dragDepth = 0
  dropActive.value = false
  const files = Array.from(e.dataTransfer?.files ?? [])
  if (!files.length) return
  setTab('hooks')
  dropped.value = files
}
onMounted(() => {
  window.addEventListener('dragenter', onDragEnter)
  window.addEventListener('dragover', onDragOver)
  window.addEventListener('dragleave', onDragLeave)
  window.addEventListener('drop', onDrop)
})
onBeforeUnmount(() => {
  window.removeEventListener('dragenter', onDragEnter)
  window.removeEventListener('dragover', onDragOver)
  window.removeEventListener('dragleave', onDragLeave)
  window.removeEventListener('drop', onDrop)
})
</script>

<style scoped>
.chp {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.chp__tabs {
  display: flex;
  gap: 26px;
  overflow-x: auto;
  border-bottom: 1px solid var(--el-border-color-light);
  scrollbar-width: none;
}
.chp__tabs::-webkit-scrollbar {
  display: none;
}
.chp__tab {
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
.chp__tab:hover {
  color: var(--el-text-color-primary);
}
.chp__tab.is-on {
  color: var(--el-text-color-primary);
  border-bottom-color: var(--m-p);
}
.chp__drop {
  position: fixed;
  inset: 12px;
  z-index: 2000;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  border: 2px dashed var(--m-p);
  border-radius: var(--app-radius-lg);
  background: color-mix(in srgb, var(--m-pSoft) 85%, transparent);
  color: var(--m-pInk);
  font-size: 1rem;
  font-weight: 600;
  pointer-events: none;
}
.chp__drop :deep(svg),
.chp__drop :deep(.iconify) {
  width: 36px;
  height: 36px;
}
</style>
