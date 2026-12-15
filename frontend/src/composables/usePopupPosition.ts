// 浮在某个按钮旁边的弹出层（菜单、列表）的位置：弹出层放到 body 上、position: fixed，不会被外面的容器裁掉；
// 按钮下面放得下（或者比上面宽敞）就往下弹，否则往上；最多占到窗口边缘，再长由弹出层自己滚动。
// align 是和按钮的哪一边对齐（start 左边，end 右边）。打开时调 place(按钮) 记下按钮的位置。
import { computed, ref, type CSSProperties } from 'vue'

/** 离窗口边缘、离按钮留的空 */
const EDGE = 8
const GAP = 4
/** 下面至少有这么高就往下 */
const ENOUGH = 240

export function usePopupPosition(align: 'start' | 'end' = 'start') {
  const rect = ref<DOMRect | null>(null)

  const place = (anchor: HTMLElement | null | undefined) => {
    rect.value = anchor?.getBoundingClientRect() ?? null
  }

  const style = computed<CSSProperties>(() => {
    const r = rect.value
    if (!r) return {}
    const below = window.innerHeight - r.bottom - GAP - EDGE
    const above = r.top - GAP - EDGE
    const x =
      align === 'end'
        ? { right: `${Math.max(EDGE, window.innerWidth - r.right)}px` }
        : { left: `${Math.max(EDGE, Math.min(r.left, window.innerWidth - EDGE - 200))}px` }
    const y =
      below >= ENOUGH || below >= above
        ? { top: `${r.bottom + GAP}px`, maxHeight: `${below}px` }
        : { bottom: `${window.innerHeight - r.top + GAP}px`, maxHeight: `${above}px` }
    return { position: 'fixed', overflowY: 'auto', ...x, ...y }
  })

  return { place, style }
}
