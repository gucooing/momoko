<!-- 顶栏「终端」悬浮窗：可拖动（按住标签栏空白处）、四边四角调大小，位置大小记在本机。
     标签是节点上正在运行的终端会话（打开窗口时从节点读取）。只挂当前标签的终端视图：切换标签、最小化只断开视图，
     程序在节点上继续运行，切回来时先回放最近的输出。关标签结束这个会话，关窗口结束全部会话。 -->
<template>
  <div
    class="td"
    :class="{ 'is-moving': moving, 'is-clear': clear, 'is-blur': clear && dock.look.blur }"
    :style="rectStyle"
    role="dialog"
    :aria-label="t('termDock.title')"
    @keydown.stop
  >
    <header class="td-head" @pointerdown="startMove" @dblclick="onHeadDblClick">
      <TabStrip
        v-if="sessions.length"
        class="td-tabs"
        :items="tabItems"
        :active="active?.id"
        :label="t('termDock.title')"
        @select="(id) => (dock.active = id)"
        @close="close"
      >
        <div v-for="s in sessions" :key="s.id" class="td-tab" :class="{ 'is-on': s.id === active?.id }">
          <button
            type="button"
            role="tab"
            class="td-tab__btn"
            :aria-selected="s.id === active?.id"
            :title="titleOf(s)"
            @click="dock.active = s.id"
          >
            <UIcon :name="iconOf(s)" class="td-tab__ic" />
            <span class="td-tab__t td-ellipsis">{{ labelOf(s) }}</span>
          </button>
          <button
            type="button"
            class="td-tab__x"
            :aria-label="t('termDock.closeTab', { name: labelOf(s) })"
            :title="t('termDock.closeTab', { name: labelOf(s) })"
            @click="close(s.id)"
          >
            <UIcon name="i-lucide-x" />
          </button>
        </div>
      </TabStrip>
      <span v-else class="td-title"><UIcon name="i-lucide-square-terminal" />{{ t('termDock.title') }}</span>

      <div v-if="sessions.length" ref="addRef" class="td-pop">
        <button
          type="button"
          class="td-ib"
          :class="{ 'is-on': menuOpen }"
          :aria-label="t('termDock.new')"
          :title="t('termDock.new')"
          :aria-expanded="menuOpen"
          @click="toggleMenu"
        >
          <UIcon name="i-lucide-plus" />
        </button>
        <div v-if="menuOpen" class="td-menu">
          <TerminalPicker @shell="pickShell" @ssh="pickSsh" @done="menuOpen = false" />
        </div>
      </div>

      <span class="td-grow" />
      <div ref="lookRef" class="td-pop">
        <button
          type="button"
          class="td-ib"
          :class="{ 'is-on': lookOpen }"
          :aria-label="t('termDock.settings')"
          :title="t('termDock.settings')"
          :aria-expanded="lookOpen"
          @click="toggleLook"
        >
          <UIcon name="i-lucide-sliders-horizontal" />
        </button>
        <div v-if="lookOpen" class="td-menu td-menu--end" role="group" :aria-label="t('termDock.settings')">
          <DockLook />
        </div>
      </div>
      <button type="button" class="td-ib" :aria-label="t('termDock.minimize')" :title="t('termDock.minimize')" @click="minimizeDock">
        <UIcon name="i-lucide-minus" />
      </button>
      <button type="button" class="td-ib td-ib--x" :aria-label="t('termDock.close')" :title="t('termDock.close')" @click="closeWindow">
        <UIcon name="i-lucide-x" />
      </button>
    </header>

    <div class="td-body">
      <DockSession v-if="active" :key="active.id" ref="sessionRef" :session="active" @dropped="load" />
      <div v-else-if="loaded" class="td-empty">
        <div class="td-menu td-empty__list">
          <TerminalPicker @shell="pickShell" @ssh="pickSsh" />
        </div>
      </div>
    </div>

    <span
      v-for="dir in HANDLES"
      :key="dir"
      class="td-rz"
      :class="`td-rz--${dir}`"
      aria-hidden="true"
      @pointerdown.stop="startResize($event, dir)"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onClickOutside } from '@vueuse/core'
import type { SSHHostInfo } from '@/types/v1/openssh'
import { TerminalKind, type TerminalSession, type TerminalShell } from '@/types/v1/terminal'
import DockSession from './DockSession.vue'
import TerminalPicker from '@/components/terminal/TerminalPicker.vue'
import TabStrip from '@/components/ui/TabStrip.vue'
import DockLook from './DockLook.vue'
import { DOCK_MIN_H, DOCK_MIN_W, dock, fitRect, hideDock, minimizeDock, saveRect, type DockRect } from './state'
import { useDockSessions } from './useDockSessions'

defineOptions({ name: 'TermDock' })

type Dir = 'n' | 's' | 'e' | 'w' | 'ne' | 'nw' | 'se' | 'sw'
const HANDLES: Dir[] = ['n', 's', 'e', 'w', 'ne', 'nw', 'se', 'sw']
// 标签栏上按住这些不算拖窗口、双击不算铺满
const NO_DRAG = 'button, a, input, label, .td-menu'

const { t } = useI18n()
const { sessions, loaded, load, openShell, openSsh, close, closeAll } = useDockSessions()

// 选中的会话已经不在了（结束了、换了节点）就显示第一个
const active = computed(() => sessions.value.find((s) => s.id === dock.active) ?? sessions.value[0])

// 「+」菜单和设置面板，同时只开一个
const menuOpen = ref(false)
const lookOpen = ref(false)
const addRef = useTemplateRef<HTMLElement>('addRef')
const lookRef = useTemplateRef<HTMLElement>('lookRef')
onClickOutside(addRef, () => (menuOpen.value = false))
onClickOutside(lookRef, () => (lookOpen.value = false))
const toggleMenu = () => {
  menuOpen.value = !menuOpen.value
  lookOpen.value = false
}
const toggleLook = () => {
  lookOpen.value = !lookOpen.value
  menuOpen.value = false
}

const pickShell = async (shell: TerminalShell) => {
  menuOpen.value = false
  dock.active = (await openShell(shell.id)).id
}
const pickSsh = async (host: SSHHostInfo) => {
  menuOpen.value = false
  dock.active = (await openSsh(host.id)).id
}

const closeWindow = async () => {
  await closeAll()
  hideDock()
}

/** 路径的最后一段；Windows 和 Unix 的分隔符都认 */
const folderName = (path: string) => {
  const p = path.replace(/[\\/]+$/, '')
  return p.slice(Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\')) + 1) || path
}
const labelOf = (s: TerminalSession) =>
  s.kind === TerminalKind.TERMINAL_KIND_SSH
    ? s.hostLabel
    : t('termDock.shellAt', { shell: s.shellName || t('termDock.local'), name: folderName(s.cwd) })
const titleOf = (s: TerminalSession) => (s.kind === TerminalKind.TERMINAL_KIND_SSH ? s.hostLabel : s.cwd)
const iconOf = (s: TerminalSession) => (s.kind === TerminalKind.TERMINAL_KIND_SSH ? 'i-lucide-server' : 'i-lucide-square-terminal')
/** 放不下时「全部标签」列表里的 */
const tabItems = computed(() => sessions.value.map((s) => ({ key: s.id, label: labelOf(s), title: titleOf(s), icon: iconOf(s) })))

const clear = computed(() => dock.look.opacity < 1)
const rectStyle = computed(() => ({
  left: `${dock.rect.x}px`,
  top: `${dock.rect.y}px`,
  width: `${dock.rect.w}px`,
  height: `${dock.rect.h}px`,
  // 背景的不透明度：窗口、标签栏、终端底色都按它画
  '--td-alpha': `${Math.round(dock.look.opacity * 100)}%`,
}))

const sessionRef = useTemplateRef<InstanceType<typeof DockSession>>('sessionRef')
watch(
  () => active.value?.id,
  async () => {
    await nextTick()
    sessionRef.value?.focus()
  },
)

// —— 拖动 / 调大小 ——
const moving = ref(false)
let stopTracking: (() => void) | null = null

const track = (onMove: (e: PointerEvent) => void) => {
  moving.value = true
  menuOpen.value = false
  lookOpen.value = false
  const up = () => {
    window.removeEventListener('pointermove', onMove)
    window.removeEventListener('pointerup', up)
    window.removeEventListener('pointercancel', up)
    stopTracking = null
    moving.value = false
    saveRect()
    sessionRef.value?.fit()
  }
  window.addEventListener('pointermove', onMove)
  window.addEventListener('pointerup', up)
  window.addEventListener('pointercancel', up)
  stopTracking = up
}

const startMove = (e: PointerEvent) => {
  if (e.button !== 0 || (e.target as HTMLElement).closest(NO_DRAG)) return
  e.preventDefault()
  const sx = e.clientX
  const sy = e.clientY
  const start = { ...dock.rect }
  track((ev) => {
    dock.rect = fitRect({ ...start, x: start.x + ev.clientX - sx, y: start.y + ev.clientY - sy })
  })
}

const clamp = (n: number, min: number, max: number) => Math.min(Math.max(n, min), Math.max(min, max))

const startResize = (e: PointerEvent, dir: Dir) => {
  if (e.button !== 0) return
  e.preventDefault()
  const sx = e.clientX
  const sy = e.clientY
  const s: DockRect = { ...dock.rect }
  track((ev) => {
    const dx = ev.clientX - sx
    const dy = ev.clientY - sy
    let left = s.x
    let top = s.y
    let right = s.x + s.w
    let bottom = s.y + s.h
    if (dir.includes('w')) left = clamp(s.x + dx, 0, right - DOCK_MIN_W)
    if (dir.includes('e')) right = clamp(s.x + s.w + dx, left + DOCK_MIN_W, window.innerWidth)
    if (dir.includes('n')) top = clamp(s.y + dy, 0, bottom - DOCK_MIN_H)
    if (dir.includes('s')) bottom = clamp(s.y + s.h + dy, top + DOCK_MIN_H, window.innerHeight)
    dock.rect = { x: left, y: top, w: right - left, h: bottom - top }
  })
}

// 双击标签栏空白处：在「铺满窗口」和上一次的位置大小之间切换
let restoreRect: DockRect | null = null
const onHeadDblClick = async (e: MouseEvent) => {
  if ((e.target as HTMLElement).closest(NO_DRAG)) return
  const full = { x: 0, y: 0, w: window.innerWidth, h: window.innerHeight }
  const isFull = dock.rect.x === 0 && dock.rect.y === 0 && dock.rect.w === full.w && dock.rect.h === full.h
  if (isFull && restoreRect) {
    dock.rect = fitRect(restoreRect)
    restoreRect = null
  } else {
    restoreRect = { ...dock.rect }
    dock.rect = full
  }
  saveRect()
  await nextTick()
  sessionRef.value?.fit()
}

const onViewportResize = () => {
  dock.rect = fitRect(dock.rect)
}

onMounted(() => {
  // 打开窗口时按节点上现在的会话刷新一次
  void load()
  window.addEventListener('resize', onViewportResize)
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', onViewportResize)
  stopTracking?.()
})
</script>

<style lang="scss">
// 窗口里各部分共用的小控件（菜单项、图标按钮、分隔线），只在 .td 里生效
.td {
  .td-ellipsis {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .td-ib {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    border: 0;
    border-radius: 8px;
    background: transparent;
    color: var(--m-ink2);
    cursor: pointer;
    .iconify {
      width: 15px;
      height: 15px;
    }
    &:hover:not(:disabled),
    &.is-on {
      background: var(--m-s2);
      color: var(--m-ink);
    }
    &:disabled {
      opacity: 0.45;
      cursor: default;
    }
  }
  .td-ib--x:hover {
    background: var(--m-badSoft);
    color: var(--m-bad);
  }
  .td-btn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 30px;
    padding: 0 14px;
    border: 0;
    border-radius: 999px;
    background: var(--m-s2);
    color: var(--m-ink);
    font-size: 12.5px;
    font-weight: 600;
    cursor: pointer;
  }
  .td-btn--p {
    background: var(--m-p);
    color: var(--m-pOn);
  }
  .td-menu {
    position: absolute;
    top: calc(100% + 6px);
    left: 0;
    z-index: 5;
    width: 280px;
    padding: 6px;
    border: 1px solid var(--m-line);
    border-radius: 12px;
    background: var(--m-s);
    box-shadow: 0 16px 40px -16px rgba(20, 10, 30, 0.4);
  }
  .td-menu--end {
    left: auto;
    right: 0;
  }
  .td-mi {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    min-height: 30px;
    padding: 0 10px;
    border: 0;
    border-radius: 8px;
    background: transparent;
    color: var(--m-ink);
    font-size: 12.5px;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
    .iconify {
      flex: none;
      width: 15px;
      height: 15px;
      color: var(--m-ink2);
    }
    &:hover {
      background: var(--m-s2);
    }
  }
  .td-sep {
    height: 1px;
    margin: 4px 6px;
    background: var(--m-line);
  }
  .td-label {
    padding: 6px 10px 2px;
    font-size: 11.5px;
    font-weight: 600;
    color: var(--m-ink2);
  }
}
</style>

<style scoped lang="scss">
.td {
  position: fixed;
  z-index: 2100;
  display: flex;
  flex-direction: column;
  min-width: 0;
  background: var(--m-s);
  border: 1px solid var(--m-line);
  border-radius: 14px;
  box-shadow: 0 24px 60px -18px rgba(20, 10, 30, 0.45);
}
// 半透明：窗口本身不画底，标签栏、终端、空窗口各自按 --td-alpha 画，叠起来才不会变深变浅
.td.is-clear {
  background: transparent;
}
.td.is-clear .td-head {
  background: color-mix(in srgb, var(--m-s) var(--td-alpha), transparent);
  border-radius: 13px 13px 0 0;
}
.td.is-clear .td-empty {
  background: color-mix(in srgb, var(--m-bg) var(--td-alpha), transparent);
}
.td.is-blur {
  -webkit-backdrop-filter: blur(14px) saturate(1.2);
  backdrop-filter: blur(14px) saturate(1.2);
}
.td.is-moving {
  user-select: none;
}
// 拖动、调大小时不让终端吃掉指针事件
.td.is-moving .td-body {
  pointer-events: none;
}

// —— 标签栏（也是拖动把手）——
.td-head {
  display: flex;
  align-items: center;
  gap: 4px;
  min-height: 38px;
  padding: 4px 6px;
  border-bottom: 1px solid var(--m-line);
  cursor: grab;
  touch-action: none;
}
.td.is-moving .td-head {
  cursor: grabbing;
}
.td-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 0 6px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--m-ink);
  white-space: nowrap;
  .iconify {
    width: 15px;
    height: 15px;
    color: var(--m-ink2);
  }
}
.td-tabs {
  --ts-gap: 4px;
}
.td-tab {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 1px;
  height: 28px;
  max-width: 220px;
  padding: 0 2px 0 8px;
  border-radius: 8px;
  color: var(--m-ink2);
  font-size: 12.5px;
  font-weight: 500;
  &:hover {
    background: var(--m-s2);
  }
  &.is-on,
  &.is-on:hover {
    background: var(--m-ink);
    color: var(--m-bg);
    font-weight: 600;
  }
}
.td-tab__btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  height: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
}
.td-tab__ic {
  flex: none;
  width: 14px;
  height: 14px;
}
.td-tab__x {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: inherit;
  cursor: pointer;
  opacity: 0.7;
  .iconify {
    width: 13px;
    height: 13px;
  }
  &:hover {
    opacity: 1;
    background: color-mix(in srgb, currentColor 16%, transparent);
  }
}
.td-pop {
  position: relative;
  flex: none;
}
.td-grow {
  flex: 1;
}

.td-body {
  position: relative;
  flex: 1;
  min-height: 0;
  border-radius: 0 0 13px 13px;
  overflow: hidden;
}
.td-empty {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: var(--m-bg);
}
.td-empty .td-empty__list {
  position: static;
  max-height: 100%;
  overflow-y: auto;
  box-shadow: none;
}

// —— 调大小的把手 ——
.td-rz {
  position: absolute;
  z-index: 3;
}
.td-rz--n,
.td-rz--s {
  left: 10px;
  right: 10px;
  height: 6px;
  cursor: ns-resize;
}
.td-rz--n {
  top: -3px;
}
.td-rz--s {
  bottom: -3px;
}
.td-rz--e,
.td-rz--w {
  top: 10px;
  bottom: 10px;
  width: 6px;
  cursor: ew-resize;
}
.td-rz--e {
  right: -3px;
}
.td-rz--w {
  left: -3px;
}
.td-rz--ne,
.td-rz--nw,
.td-rz--se,
.td-rz--sw {
  width: 12px;
  height: 12px;
}
.td-rz--ne {
  top: -4px;
  right: -4px;
  cursor: nesw-resize;
}
.td-rz--sw {
  bottom: -4px;
  left: -4px;
  cursor: nesw-resize;
}
.td-rz--nw {
  top: -4px;
  left: -4px;
  cursor: nwse-resize;
}
.td-rz--se {
  right: -4px;
  bottom: -4px;
  cursor: nwse-resize;
}
</style>
