<!-- 媒体的显示区（图片 / 视频 / 音频），占满外面给的地方：图片默认适应显示区，点图片在适应和原始大小之间切换，
     滚轮以指针为中心缩放，放大后按住拖动平移；视频、音频用浏览器自带的播放器。点空白处发 blank。
     媒体查看层（FileMediaDialog）和 Agent IDE 的标签页都用它；缩放状态和操作给外面的缩放菜单用。 -->
<template>
  <div
    ref="stage"
    class="fms"
    :class="{ 'is-pan': pannable, 'is-drag': dragging }"
    @click="onStageClick"
    @wheel="onWheel"
    @pointerdown="onDown"
    @pointermove="onMove"
    @pointerup="onUp"
    @pointercancel="onUp"
  >
    <img
      v-if="kind === 'image'"
      ref="img"
      :src="url"
      :alt="name"
      class="fms__img"
      :class="{ 'is-sized': nat.w > 0, 'can-in': fit && fitScale < 1, 'can-out': !fit }"
      :style="imgStyle"
      draggable="false"
      @load="onLoad"
    />
    <video v-else-if="kind === 'video'" :src="url" class="fms__video" controls :autoplay="autoplay" />
    <audio v-else :src="url" class="fms__audio" controls :autoplay="autoplay" />
  </div>
</template>

<script setup lang="ts">
import type { FilePreviewKind } from '@/utils/file'

const props = defineProps<{
  name: string
  kind: FilePreviewKind
  url: string
  /** 视频、音频打开就播放 */
  autoplay?: boolean
}>()

const emit = defineEmits<{ blank: [] }>()

const MIN = 0.05
const MAX = 8
/** 适应显示区时四周留的空 */
const PAD = 48

const stage = ref<HTMLElement | null>(null)
const img = ref<HTMLImageElement | null>(null)
const nat = reactive({ w: 0, h: 0 })
const box = reactive({ w: 0, h: 0 })
const fit = ref(true)
const zoom = ref(1)
const dragging = ref(false)

const fitScale = computed(() => {
  if (!nat.w || !nat.h || !box.w || !box.h) return 1
  return Math.max(MIN, Math.min(1, (box.w - PAD) / nat.w, (box.h - PAD) / nat.h))
})
const scale = computed(() => (fit.value ? fitScale.value : zoom.value))
const pct = computed(() => Math.round(scale.value * 100))
const imgStyle = computed(() =>
  nat.w ? { width: `${Math.round(nat.w * scale.value)}px`, height: `${Math.round(nat.h * scale.value)}px` } : undefined,
)
const pannable = computed(() => nat.w * scale.value > box.w - PAD || nat.h * scale.value > box.h - PAD)

const measure = () => {
  const el = stage.value
  if (!el) return
  box.w = el.clientWidth
  box.h = el.clientHeight
}
const onLoad = () => {
  const el = img.value
  if (!el) return
  nat.w = el.naturalWidth
  nat.h = el.naturalHeight
  measure()
}

/** 缩放到 next，并让 at（屏幕坐标，默认画面中心）下的那一点留在原处。 */
const zoomTo = async (next: number, at?: { x: number; y: number }) => {
  const el = stage.value
  const im = img.value
  if (!el || !im || !nat.w) return
  const r = el.getBoundingClientRect()
  const x = at?.x ?? r.left + r.width / 2
  const y = at?.y ?? r.top + r.height / 2
  const before = im.getBoundingClientRect()
  const rx = before.width ? Math.min(1, Math.max(0, (x - before.left) / before.width)) : 0.5
  const ry = before.height ? Math.min(1, Math.max(0, (y - before.top) / before.height)) : 0.5
  fit.value = false
  zoom.value = Math.min(MAX, Math.max(MIN, next))
  await nextTick()
  const after = im.getBoundingClientRect()
  el.scrollLeft += after.left + rx * after.width - x
  el.scrollTop += after.top + ry * after.height - y
}
const setFit = () => {
  fit.value = true
}
const onWheel = (e: WheelEvent) => {
  if (props.kind !== 'image' || !nat.w) return
  e.preventDefault()
  void zoomTo(scale.value * Math.exp(-e.deltaY * 0.002), { x: e.clientX, y: e.clientY })
}
/** 点图片：适应显示区且图被缩小了就放到原始大小（点哪放大哪），已经放大过就回到适应。 */
const toggleZoom = (e: MouseEvent) => {
  if (!fit.value) setFit()
  else if (fitScale.value < 1) void zoomTo(1, { x: e.clientX, y: e.clientY })
}

// 拖动平移：动了几像素才算拖，这时才捕获指针；拖完松手的那次点击不算点空白。
let drag: { id: number; x: number; y: number; left: number; top: number; moved: boolean } | null = null
let skipClick = false
const onDown = (e: PointerEvent) => {
  const el = stage.value
  if (e.button !== 0 || !el || props.kind !== 'image' || !pannable.value) return
  drag = { id: e.pointerId, x: e.clientX, y: e.clientY, left: el.scrollLeft, top: el.scrollTop, moved: false }
}
const onMove = (e: PointerEvent) => {
  const el = stage.value
  if (!drag || !el) return
  const dx = e.clientX - drag.x
  const dy = e.clientY - drag.y
  if (!drag.moved) {
    if (Math.hypot(dx, dy) < 4) return
    drag.moved = true
    dragging.value = true
    el.setPointerCapture(drag.id)
  }
  el.scrollLeft = drag.left - dx
  el.scrollTop = drag.top - dy
}
const onUp = () => {
  skipClick = drag?.moved ?? false
  drag = null
  dragging.value = false
}
const onStageClick = (e: MouseEvent) => {
  if (skipClick) {
    skipClick = false
    return
  }
  if (e.target === img.value) toggleZoom(e)
  else if (e.target === e.currentTarget) emit('blank')
}

// 换了文件回到适应显示区
watch(
  () => props.url,
  () => {
    fit.value = true
    zoom.value = 1
    nat.w = 0
    nat.h = 0
    void nextTick(measure)
  },
  { immediate: true },
)

// 显示区大小变了（窗口、拖宽面板）重新量
let observer: ResizeObserver | null = null
onMounted(() => {
  observer = new ResizeObserver(measure)
  if (stage.value) observer.observe(stage.value)
})
onBeforeUnmount(() => observer?.disconnect())

defineExpose({ pct, fit, zoom, setFit, zoomTo })
</script>

<style scoped>
.fms {
  display: flex;
  overflow: auto;
  padding: 12px 16px 16px;
  scrollbar-width: thin;
}
.fms.is-pan {
  cursor: grab;
}
.fms.is-drag {
  cursor: grabbing;
}
.fms__img {
  flex: none;
  margin: auto;
  display: block;
  max-width: 100%;
  max-height: 100%;
  border-radius: 4px;
  box-shadow: 0 24px 60px rgba(0, 0, 0, 0.5);
  user-select: none;
}
.fms__img.is-sized {
  max-width: none;
  max-height: none;
}
.fms:not(.is-pan) .fms__img.can-in {
  cursor: zoom-in;
}
.fms:not(.is-pan) .fms__img.can-out {
  cursor: zoom-out;
}
.fms__video {
  margin: auto;
  max-width: 100%;
  max-height: 100%;
  border-radius: 8px;
}
.fms__audio {
  margin: auto;
  width: min(560px, 90%);
}
</style>
