import type { Directive } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { prefetchPage } from '@/router/prefetch'

/**
 * v-prefetch="地址"：用户要去这个页面的迹象一出现就预取它的代码（见 router/prefetch.ts）——
 * 指针在入口上停一小会儿（只是划过不算）、键盘聚焦到入口、手指按下。
 */
const HOVER_DELAY = 60

type PrefetchElement = HTMLElement & { __prefetch?: { to?: RouteLocationRaw; stop: () => void } }

export const prefetchDirective: Directive<PrefetchElement, RouteLocationRaw | undefined> = {
  mounted(el, binding) {
    let timer = 0
    const state: NonNullable<PrefetchElement['__prefetch']> = { to: binding.value, stop: () => {} }
    const cancel = () => window.clearTimeout(timer)
    const now = () => {
      cancel()
      if (state.to) prefetchPage(state.to)
    }
    const soon = () => {
      cancel()
      timer = window.setTimeout(now, HOVER_DELAY)
    }
    el.addEventListener('pointerenter', soon)
    el.addEventListener('pointerleave', cancel)
    el.addEventListener('focusin', now)
    el.addEventListener('touchstart', now, { passive: true })
    state.stop = () => {
      cancel()
      el.removeEventListener('pointerenter', soon)
      el.removeEventListener('pointerleave', cancel)
      el.removeEventListener('focusin', now)
      el.removeEventListener('touchstart', now)
    }
    el.__prefetch = state
  },
  updated(el, binding) {
    if (el.__prefetch) el.__prefetch.to = binding.value
  },
  unmounted(el) {
    el.__prefetch?.stop()
    delete el.__prefetch
  },
}
