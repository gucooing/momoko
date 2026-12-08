// 终端字号：各终端页共用一个字号（记在浏览器里），顶栏悬浮终端没设过自己的字号时从它开始。
// 单独一个文件：悬浮终端的状态（挂在外壳上）要用字号范围，不能因此把 xterm 带进外壳。
import { ref } from 'vue'

export const FONT_SIZE_MIN = 10
export const FONT_SIZE_MAX = 22
const FONT_SIZE_DEFAULT = 13
const STORAGE_KEY = 'momoko.terminalFontSize'

export const clampFontSize = (n: number) => Math.min(FONT_SIZE_MAX, Math.max(FONT_SIZE_MIN, Math.round(n)))

const readStored = (): number => {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return FONT_SIZE_DEFAULT
    const n = Number(raw)
    return Number.isFinite(n) ? clampFontSize(n) : FONT_SIZE_DEFAULT
  } catch {
    return FONT_SIZE_DEFAULT
  }
}

/** 各终端页共用的字号 */
export const sharedFontSize = ref(readStored())

/** 改共用字号并记下来 */
export const saveSharedFontSize = (size: number) => {
  sharedFontSize.value = clampFontSize(size)
  try {
    localStorage.setItem(STORAGE_KEY, String(sharedFontSize.value))
  } catch {
    /* 隐私模式等写不进去就算了 */
  }
}
