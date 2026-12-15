<!-- 一排标签（开着的终端、文件、页面……）放不下时也看得到、管得了：标签由用的地方放进来（样子各用各的），这里负责
     横向滚动（滚轮也能左右滚）、切到或新开的标签（aria-selected 为 true 的那个）自动滚到看得见的地方；放不下时右边多一个「⌄」，
     点开列出全部标签，点一个切过去、能关掉（列表浮在最上层，不被放它的地方裁掉，下面放不下就往上弹，太长就滚动）。
     间距、对齐用 --ts-gap（默认 4px）、--ts-align（默认 center）调。 -->
<template>
  <div class="ts">
    <div ref="scroller" class="ts__scroll" role="tablist" :aria-label="label" @wheel="onWheel" @scroll="measure">
      <slot />
    </div>
    <button
      v-if="overflowing"
      ref="moreRef"
      type="button"
      class="ts__more"
      :class="{ 'is-on': listOpen }"
      :aria-expanded="listOpen"
      :title="t('tabStrip.all', { n: items.length })"
      :aria-label="t('tabStrip.all', { n: items.length })"
      @click="toggleList"
    >
      <UIcon name="i-lucide-chevron-down" />
    </button>
    <Teleport to="body">
      <div v-if="listOpen" ref="listRef" class="ts__list" role="menu" :style="listStyle" @keydown.esc="listOpen = false">
        <div
          v-for="item in items"
          :key="item.key"
          class="ts__row"
          :class="{ 'is-on': item.key === active }"
          role="menuitemradio"
          tabindex="0"
          :aria-checked="item.key === active"
          :title="item.title ?? item.label"
          @click="pick(item.key)"
          @keydown.enter="pick(item.key)"
        >
          <UIcon v-if="item.icon" :name="item.icon" class="ts__icon" />
          <span class="ts__label">{{ item.label }}</span>
          <button
            v-if="item.closable !== false"
            type="button"
            class="ts__x"
            :aria-label="t('tabStrip.close', { name: item.label })"
            :title="t('tabStrip.close', { name: item.label })"
            @click.stop="emit('close', item.key)"
          >
            <UIcon name="i-lucide-x" />
          </button>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts" generic="K extends string | number">
import { nextTick, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onClickOutside, useResizeObserver } from '@vueuse/core'
import { usePopupPosition } from '@/composables/usePopupPosition'

defineOptions({ name: 'TabStrip' })

interface TabStripItem<T> {
  key: T
  label: string
  /** 列表里鼠标停留时显示的（默认是 label） */
  title?: string
  icon?: string
  /** 能不能关（默认能） */
  closable?: boolean
}

const props = defineProps<{
  items: TabStripItem<K>[]
  active: K | undefined
  /** 这排标签是什么（读屏用） */
  label: string
}>()
const emit = defineEmits<{ select: [key: K]; close: [key: K] }>()

const { t } = useI18n()
const scroller = ref<HTMLElement>()
const moreRef = ref<HTMLElement>()
const listRef = ref<HTMLElement>()
const overflowing = ref(false)
const listOpen = ref(false)
const { place, style: listStyle } = usePopupPosition('end')

const measure = () => {
  const el = scroller.value
  overflowing.value = !!el && el.scrollWidth > el.clientWidth + 1
}
useResizeObserver(scroller, measure)

/** 当前的标签滚到看得见的地方 */
const reveal = async () => {
  await nextTick()
  scroller.value?.querySelector<HTMLElement>('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  measure()
}
watch(() => props.active, reveal)
watch(() => props.items.map((x) => `${x.key}:${x.label}`).join('|'), reveal)
onMounted(reveal)

// 竖着滚的滚轮在放不下时换成左右滚
const onWheel = (e: WheelEvent) => {
  const el = scroller.value
  if (!el || !overflowing.value || Math.abs(e.deltaX) >= Math.abs(e.deltaY)) return
  e.preventDefault()
  el.scrollLeft += e.deltaY
}

const toggleList = () => {
  place(moreRef.value)
  listOpen.value = !listOpen.value
}
onClickOutside(listRef, () => (listOpen.value = false), { ignore: [moreRef] })
// 没东西可列了（关到只剩放得下的）就收起
watch(overflowing, (v) => !v && (listOpen.value = false))

const pick = (key: K) => {
  listOpen.value = false
  emit('select', key)
}
</script>

<style scoped lang="scss">
.ts {
  display: flex;
  flex: 0 1 auto;
  align-items: center;
  align-self: stretch;
  min-width: 0;
}

.ts__scroll {
  display: flex;
  flex: 0 1 auto;
  align-items: var(--ts-align, center);
  align-self: stretch;
  gap: var(--ts-gap, 4px);
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: none;

  &::-webkit-scrollbar {
    display: none;
  }
}

.ts__more {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  margin-left: 2px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;

  &:hover,
  &.is-on {
    color: var(--m-ink);
    background: var(--m-s2);
  }
}

.ts__list {
  z-index: 3000;
  display: flex;
  flex-direction: column;
  gap: 2px;
  width: 280px;
  padding: 6px;
  border: 1px solid var(--m-line);
  border-radius: 12px;
  color: var(--m-ink);
  background: var(--m-s);
  box-shadow: 0 16px 40px -16px rgb(20 10 30 / 40%);
}

.ts__row {
  display: flex;
  flex: none;
  align-items: center;
  gap: 8px;
  min-height: 30px;
  padding: 0 4px 0 10px;
  border-radius: 8px;
  font-size: 12.5px;
  cursor: pointer;

  &:hover {
    background: var(--m-s2);
  }

  &.is-on {
    font-weight: 600;
    background: var(--m-s2);
  }
}

.ts__icon {
  flex: none;
  width: 15px;
  height: 15px;
  color: var(--m-ink2);
}

.ts__label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.ts__x {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;

  &:hover {
    color: var(--m-ink);
    background: var(--m-s);
  }
}
</style>
