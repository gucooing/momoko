// 开放空间 的游戏空间（OverfieldPassportService，api/proto/v1/overfield/passport.proto）：我在这台服务器上的号的数据；
// 自助操作统一经 ./passport.ts 的 runSelfService。
import { http } from './request'
import type { ItemFilter } from '@/games/overfield/items'
import type { ItemPage, PayOrderPage, PlayerDetail } from '@/types/v1/overfield/types'

const base = (serverId: string) => `/overfield/games/${encodeURIComponent(serverId)}`

export const getMyPlayer = (serverId: string) => http.get<PlayerDetail>(`${base(serverId)}/player`)
export const listMyPayOrders = (serverId: string, limit: number) => http.get<PayOrderPage>(`${base(serverId)}/pay-orders`, { limit })
/** 物品：ids 不为空时只取这些物品，否则按名称的一部分或 ID、种类查找。 */
export const listItems = (serverId: string, { q, ids, types, cursor, limit }: ItemFilter) => {
  const query: Record<string, unknown> = { limit }
  if (q) query.q = q
  if (ids?.length) query.ids = ids
  if (types?.length) query.types = types
  if (cursor) query.cursor = cursor
  return http.get<ItemPage>(`${base(serverId)}/items`, query)
}
