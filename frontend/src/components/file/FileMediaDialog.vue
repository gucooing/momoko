<!-- 媒体查看层（图片 / 视频 / 音频）：铺满窗口的暗底，顶栏是名称、缩放、在新标签页打开、下载、关闭，下面是显示区
     （FileMediaStage：适应窗口、点图切换原始大小、滚轮缩放、拖动平移）。点空白处或按 Esc 关闭。给了 downloadUrl 才有下载按钮（外站图片下载不了，只能新标签页打开）。 -->
<template>
  <Teleport to="body">
    <Transition name="fmd">
      <div v-if="modelValue" class="fmd" role="dialog" aria-modal="true" :aria-label="name">
        <header class="fmd__bar" @click.self="zoomMenu = false">
          <span class="fmd__pill fmd__title">
            <UIcon :name="kindIcon" class="fmd__ico" />
            <span class="fmd__name">{{ name }}</span>
          </span>
          <span class="fmd__gap" @click="zoomMenu = false" />
          <div v-if="kind === 'image'" class="fmd__zoom">
            <button
              type="button"
              class="fmd__pill fmd__btn"
              aria-haspopup="menu"
              :aria-expanded="zoomMenu"
              :aria-label="t('fileManager.mediaZoom')"
              @click="zoomMenu = !zoomMenu"
            >
              <span class="fmd__num">{{ stage?.pct ?? 100 }}%</span>
              <UIcon name="i-lucide-chevron-down" class="fmd__ico" />
            </button>
            <div v-if="zoomMenu" class="fmd__menu" role="menu">
              <button type="button" class="fmd__mi" role="menuitemradio" :aria-checked="stage?.fit" @click="setFit">
                {{ t('fileManager.mediaFit') }}
              </button>
              <button
                v-for="z in ZOOMS"
                :key="z"
                type="button"
                class="fmd__mi"
                role="menuitemradio"
                :aria-checked="!stage?.fit && stage?.zoom === z"
                @click="pickZoom(z)"
              >
                {{ z * 100 }}%
              </button>
            </div>
          </div>
          <button type="button" class="fmd__pill fmd__btn" @click="openNew">
            <UIcon name="i-lucide-external-link" class="fmd__ico" />
            <span class="fmd__label">{{ t('fileManager.mediaOpen') }}</span>
          </button>
          <button
            v-if="downloadUrl"
            type="button"
            class="fmd__pill fmd__btn fmd__btn--icon"
            :aria-label="t('fileManager.download')"
            :title="t('fileManager.download')"
            @click="download"
          >
            <UIcon name="i-lucide-download" class="fmd__ico" />
          </button>
          <button
            type="button"
            class="fmd__pill fmd__btn fmd__btn--icon"
            :aria-label="t('common.close')"
            :title="t('common.close')"
            @click="close"
          >
            <UIcon name="i-lucide-x" class="fmd__ico" />
          </button>
        </header>

        <FileMediaStage ref="stage" :name="name" :kind="kind" :url="url" autoplay class="fmd__stage" @blank="onBlank" />
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { downloadFileFromUrl, type FilePreviewKind } from '@/utils/file'
import FileMediaStage from './FileMediaStage.vue'

const props = defineProps<{
  modelValue: boolean
  name: string
  kind: FilePreviewKind
  url: string
  /** 下载地址；不给就没有下载按钮 */
  downloadUrl?: string
}>()

const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()

const { t } = useI18n()

const ZOOMS = [0.5, 1, 2] as const

const stage = ref<InstanceType<typeof FileMediaStage> | null>(null)
const zoomMenu = ref(false)

const kindIcon = computed(
  () => ({ image: 'i-lucide-image', video: 'i-lucide-film', audio: 'i-lucide-music' })[props.kind] ?? 'i-lucide-file',
)

const close = () => emit('update:modelValue', false)
// 浏览器不让直接打开 data: 地址：先换成 blob: 地址再开（同步做完，免得被当成弹窗拦掉）。
const openNew = () => {
  if (!props.url.startsWith('data:')) {
    window.open(props.url, '_blank', 'noopener')
    return
  }
  const comma = props.url.indexOf(',')
  const head = props.url.slice(5, comma)
  const body = props.url.slice(comma + 1)
  const type = head.split(';')[0] || 'application/octet-stream'
  let blob: Blob
  if (head.endsWith(';base64')) {
    const raw = atob(body)
    const bytes = new Uint8Array(raw.length)
    for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i)
    blob = new Blob([bytes], { type })
  } else {
    blob = new Blob([decodeURIComponent(body)], { type })
  }
  const blobUrl = URL.createObjectURL(blob)
  window.open(blobUrl, '_blank', 'noopener')
  setTimeout(() => URL.revokeObjectURL(blobUrl), 60_000)
}
const download = () => {
  if (props.downloadUrl) downloadFileFromUrl(props.downloadUrl, props.name)
}

const setFit = () => {
  stage.value?.setFit()
  zoomMenu.value = false
}
const pickZoom = (z: number) => {
  zoomMenu.value = false
  void stage.value?.zoomTo(z)
}
/** 点空白处：开着缩放菜单时先收起菜单 */
const onBlank = () => {
  if (zoomMenu.value) zoomMenu.value = false
  else close()
}

const onKey = (e: KeyboardEvent) => {
  if (!props.modelValue || e.key !== 'Escape') return
  if (zoomMenu.value) zoomMenu.value = false
  else close()
}

watch(
  () => [props.modelValue, props.url] as const,
  ([open]) => {
    if (open) zoomMenu.value = false
  },
  { immediate: true },
)

onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<style scoped>
.fmd {
  position: fixed;
  inset: 0;
  z-index: 3000;
  background: rgba(12, 10, 16, 0.9);
  backdrop-filter: blur(6px);
  color: #f2f0f5;
}
.fmd__bar {
  position: absolute;
  inset: 0 0 auto;
  z-index: 1;
  display: flex;
  align-items: center;
  gap: 8px;
  height: 60px;
  padding: 0 14px;
}
.fmd__gap {
  flex: 1;
  align-self: stretch;
}
.fmd__pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 30px;
  padding: 0 13px;
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 12px;
  background: rgba(38, 36, 44, 0.92);
  color: inherit;
  font: inherit;
  font-size: 13px;
  white-space: nowrap;
}
.fmd__title {
  min-width: 0;
  max-width: 42vw;
}
.fmd__name {
  overflow: hidden;
  text-overflow: ellipsis;
}
.fmd__ico {
  flex: none;
  width: 16px;
  height: 16px;
}
.fmd__btn {
  cursor: pointer;
}
.fmd__btn:hover,
.fmd__btn[aria-expanded='true'] {
  background: rgba(58, 55, 66, 0.96);
}
.fmd__btn--icon {
  width: 36px;
  padding: 0;
  justify-content: center;
}
.fmd__num {
  font-variant-numeric: tabular-nums;
}
.fmd__zoom {
  position: relative;
}
.fmd__menu {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  min-width: 140px;
  padding: 4px;
  display: flex;
  flex-direction: column;
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 12px;
  background: rgba(38, 36, 44, 0.98);
  box-shadow: 0 16px 40px rgba(0, 0, 0, 0.45);
}
.fmd__mi {
  height: 32px;
  padding: 0 10px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}
.fmd__mi:hover {
  background: rgba(255, 255, 255, 0.08);
}
.fmd__mi[aria-checked='true'] {
  font-weight: 600;
}
.fmd__stage {
  position: absolute;
  inset: 60px 0 0;
  scrollbar-color: rgba(255, 255, 255, 0.25) transparent;
}
.fmd-enter-active,
.fmd-leave-active {
  transition: opacity 0.15s ease;
}
.fmd-enter-from,
.fmd-leave-to {
  opacity: 0;
}
@media (width < 640px) {
  .fmd__label {
    display: none;
  }
  .fmd__title {
    max-width: 36vw;
  }
}
</style>
