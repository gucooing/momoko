// 顶栏「终端」悬浮窗的窗口状态（顶栏按钮和外壳共用）：开着 / 最小化、选中的会话、位置大小、外观。
// 终端会话本身在节点上，由窗口打开时从节点读取（useDockSessions），这里不保存会话列表。
// 开着 / 最小化 / 选中项记在本标签页（刷新后接回），位置大小和外观记在本机。
import { reactive, watch } from 'vue'
import { FONT_SIZE_MAX, FONT_SIZE_MIN, sharedFontSize } from '@/components/terminal/fontSize'

export interface DockRect {
  x: number
  y: number
  w: number
  h: number
}

export interface DockLook {
  /** 背景不透明度，LOOK_OPACITY_MIN ~ 1；文字始终不透明 */
  opacity: number
  /** 背景透明时把后面的页面模糊掉 */
  blur: boolean
  fontSize: number
}

export const DOCK_MIN_W = 420
export const DOCK_MIN_H = 240
export const LOOK_OPACITY_MIN = 0.3
const EDGE = 16
const RECT_KEY = 'momoko.termDock.rect'
const LOOK_KEY = 'momoko.termDock.look'
const VIEW_KEY = 'momoko.termDock.view'

const clamp = (n: number, min: number, max: number) => Math.min(Math.max(n, min), Math.max(min, max))

/** 窗口整体留在视口内：先限制大小，再限制位置 */
export const fitRect = (r: DockRect): DockRect => {
  const vw = window.innerWidth
  const vh = window.innerHeight
  const w = clamp(Math.round(r.w), DOCK_MIN_W, vw)
  const h = clamp(Math.round(r.h), DOCK_MIN_H, vh)
  return { w, h, x: clamp(Math.round(r.x), 0, vw - w), y: clamp(Math.round(r.y), 0, vh - h) }
}

const defaultRect = (): DockRect => {
  const w = Math.min(760, window.innerWidth - EDGE * 2)
  const h = Math.min(440, window.innerHeight - EDGE * 2)
  return fitRect({ w, h, x: window.innerWidth - w - EDGE * 2, y: window.innerHeight - h - EDGE * 2 })
}

const defaultLook = (): DockLook => ({ opacity: 1, blur: true, fontSize: sharedFontSize.value })

const fitLook = (l: DockLook): DockLook => ({
  opacity: clamp(Math.round(l.opacity * 100) / 100, LOOK_OPACITY_MIN, 1),
  blur: l.blur,
  fontSize: clamp(Math.round(l.fontSize), FONT_SIZE_MIN, FONT_SIZE_MAX),
})

const read = <T>(storage: Storage, key: string): Partial<T> | null => {
  const raw = storage.getItem(key)
  return raw ? (JSON.parse(raw) as Partial<T>) : null
}

const savedRect = read<DockRect>(localStorage, RECT_KEY)
const savedLook = read<DockLook>(localStorage, LOOK_KEY)
const savedView = read<{ open: boolean; minimized: boolean; active: string }>(sessionStorage, VIEW_KEY)

export const dock = reactive({
  open: savedView?.open ?? false,
  minimized: savedView?.minimized ?? false,
  /** 选中的终端会话 id（不在列表里时窗口显示第一个） */
  active: savedView?.active ?? '',
  rect: savedRect ? fitRect({ ...defaultRect(), ...savedRect }) : defaultRect(),
  look: savedLook ? fitLook({ ...defaultLook(), ...savedLook }) : defaultLook(),
})

watch(
  () => [dock.open, dock.minimized, dock.active] as const,
  ([open, minimized, active]) => sessionStorage.setItem(VIEW_KEY, JSON.stringify({ open, minimized, active })),
)

export const saveRect = () => localStorage.setItem(RECT_KEY, JSON.stringify(dock.rect))

/** 改外观：就地改，收在范围内并记下来 */
export const setLook = (patch: Partial<DockLook>) => {
  Object.assign(dock.look, fitLook({ ...dock.look, ...patch }))
  localStorage.setItem(LOOK_KEY, JSON.stringify(dock.look))
}

export const resetLook = () => {
  localStorage.removeItem(LOOK_KEY)
  Object.assign(dock.look, defaultLook())
}

/** 顶栏按钮：没开就打开；开着就在最小化 / 还原之间切换 */
export const toggleDock = () => {
  if (!dock.open) {
    dock.rect = fitRect(dock.rect)
    dock.open = true
    dock.minimized = false
    return
  }
  dock.minimized = !dock.minimized
}

/** 打开窗口并切到这个终端会话（别的页面在终端里做事时用） */
export const showTerminal = (id: string) => {
  dock.rect = fitRect(dock.rect)
  dock.open = true
  dock.minimized = false
  dock.active = id
}

export const minimizeDock = () => {
  dock.minimized = true
}

/** 窗口关上（会话已由窗口结束） */
export const hideDock = () => {
  dock.open = false
  dock.minimized = false
  dock.active = ''
}
