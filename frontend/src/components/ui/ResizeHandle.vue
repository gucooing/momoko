<!-- 两栏之间的拖动条：按住拖改一栏的宽度或高度。edge 是这一栏在拖动条的哪一边：left / right 是左右并排的两栏（改宽度：
     栏在左边往右拖变宽，栏在右边往左拖变宽），top / bottom 是上下叠着的两块（改高度：在上面往下拖变高，在下面往上拖变高）。 -->
<template>
  <div
    class="rh"
    :class="{ 'is-row': row }"
    role="separator"
    :aria-orientation="row ? 'horizontal' : 'vertical'"
    :aria-valuenow="modelValue"
    :aria-valuemin="min"
    :aria-valuemax="max"
    @pointerdown="start"
  />
</template>

<script setup lang="ts">
import { computed } from 'vue'

defineOptions({ name: 'ResizeHandle' })

const props = defineProps<{ modelValue: number; min: number; max: number; edge: 'left' | 'right' | 'top' | 'bottom' }>()
const emit = defineEmits<{ 'update:modelValue': [size: number] }>()

/** 上下叠着的（改高度） */
const row = computed(() => props.edge === 'top' || props.edge === 'bottom')

const start = (e: PointerEvent) => {
  const el = e.currentTarget as HTMLElement
  const at = (ev: PointerEvent) => (row.value ? ev.clientY : ev.clientX)
  const p0 = at(e)
  const s0 = props.modelValue
  const sign = props.edge === 'left' || props.edge === 'top' ? 1 : -1
  el.setPointerCapture(e.pointerId)
  document.body.style.cursor = row.value ? 'row-resize' : 'col-resize'
  document.body.style.userSelect = 'none'
  const move = (ev: PointerEvent) => emit('update:modelValue', Math.min(props.max, Math.max(props.min, s0 + sign * (at(ev) - p0))))
  const end = () => {
    el.removeEventListener('pointermove', move)
    el.removeEventListener('pointerup', end)
    el.removeEventListener('pointercancel', end)
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
  }
  el.addEventListener('pointermove', move)
  el.addEventListener('pointerup', end)
  el.addEventListener('pointercancel', end)
}
</script>

<style scoped lang="scss">
.rh {
  position: relative;
  z-index: 5;
  flex: none;
  width: 0;
  cursor: col-resize;

  // 能按住的范围比线宽
  &::before {
    position: absolute;
    inset: 0 -4px;
    content: '';
  }

  // 悬停、拖动时显示的一条细线
  &::after {
    position: absolute;
    inset: 0 -1px;
    content: '';
    transition: background 0.15s;
  }

  &:hover::after,
  &:active::after {
    background: var(--m-p);
  }

  &.is-row {
    width: auto;
    height: 0;
    cursor: row-resize;

    &::before {
      inset: -4px 0;
    }

    &::after {
      inset: -1px 0;
    }
  }
}
</style>
