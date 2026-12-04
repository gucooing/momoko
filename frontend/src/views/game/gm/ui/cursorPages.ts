// 游标分页（所有游戏的 GM 列表共用）：记着每一页的起始游标，只能逐页前后翻；load 读第 page 页。
import { computed, ref, shallowRef, type Ref } from 'vue'

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e))

/**
 * 游标分页：pages 里记着每一页的起始游标，只能逐页前后翻；load 读第 page 页。
 * fetch 返回 items、nextCursor、total。
 */
export function useCursorPages<T>(fetch: (cursor: string) => Promise<{ items: T[]; nextCursor: string; total: number }>) {
  const items = shallowRef<T[]>([])
  const total = ref(0)
  const page = ref(1)
  const loading = ref(false)
  const error = ref('')
  const cursors: Ref<string[]> = ref([''])
  const next = ref('')
  let seq = 0

  const load = async (n = page.value) => {
    const my = ++seq
    loading.value = true
    error.value = ''
    try {
      const res = await fetch(cursors.value[n - 1] || '')
      if (my !== seq) return
      items.value = res.items
      total.value = res.total
      next.value = res.nextCursor
      page.value = n
      if (res.nextCursor) cursors.value[n] = res.nextCursor
    } catch (e) {
      if (my === seq) error.value = errorText(e)
    } finally {
      if (my === seq) loading.value = false
    }
  }
  const reset = () => {
    cursors.value = ['']
    return load(1)
  }
  return {
    items,
    total,
    page,
    loading,
    error,
    hasPrev: computed(() => page.value > 1),
    hasNext: computed(() => !!next.value),
    load,
    reset,
    prev: () => load(page.value - 1),
    next: () => load(page.value + 1),
  }
}

