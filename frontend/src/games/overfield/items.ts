// 开放空间的物品名称：游戏没有前端素材与名称表，名称取自游戏服务端的物品接口（管理端与用户通行证各自的接口）。
// createItemNames 由页面创建一份、随页面销毁；同一轮里要显示的物品 ID 攒成一批按 ids 查询，搜索直接交给服务端。
import { reactive } from 'vue'
import type { Item, ItemPage } from '@/types/v1/overfield/types'

/** 查物品：ids 不为空时只取这些物品，否则按名称的一部分或 ID 查找。 */
export type ItemQuery = (q: string, ids: number[], limit: number) => Promise<ItemPage>

export interface ItemNames {
  /** 物品（响应式）：undefined 为还在查询，null 为查不到 */
  item: (id: number) => Item | null | undefined
  /** 名称（响应式）：还在查询时为空串，查不到时为「#ID」 */
  name: (id: number) => string
  /** 按名称的一部分或 ID 查找（结果也记下，之后显示名称不再查询） */
  search: (q: string, limit?: number) => Promise<Item[]>
}

// 服务端一次最多收 500 个 ID
const BATCH = 500

export function createItemNames(query: ItemQuery): ItemNames {
  const known = reactive(new Map<number, Item | null>())
  const requested = new Set<number>()
  let wanted: number[] = []

  const flush = () => {
    const ids = wanted
    wanted = []
    for (let i = 0; i < ids.length; i += BATCH) {
      const part = ids.slice(i, i + BATCH)
      query('', part, part.length)
        .then((page) => {
          const byId = new Map(page.items.map((it) => [it.id, it]))
          for (const id of part) known.set(id, byId.get(id) ?? null)
        })
        .catch(() => {
          for (const id of part) known.set(id, null)
        })
    }
  }

  const item = (id: number): Item | null | undefined => {
    if (!id) return null
    if (known.has(id)) return known.get(id)
    if (!requested.has(id)) {
      requested.add(id)
      if (!wanted.length) queueMicrotask(flush)
      wanted.push(id)
    }
    return undefined
  }

  const name = (id: number) => {
    const it = item(id)
    if (it === undefined) return ''
    return it?.name || `#${id}`
  }

  const search = async (q: string, limit = 20) => {
    const page = await query(q.trim(), [], limit)
    for (const it of page.items) {
      requested.add(it.id)
      known.set(it.id, it)
    }
    return page.items
  }

  return { item, name, search }
}
