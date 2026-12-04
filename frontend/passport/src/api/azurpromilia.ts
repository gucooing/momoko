// 蓝色星原 的游戏空间（AzurPromiliaPassportService，api/proto/v1/azurpromilia/passport.proto）：我在这台服务器上的号的数据；
// 自助操作统一经 ./passport.ts 的 runSelfService。
import { http } from './request'
import type { HeroPage, ItemPage, LoginPage, MailPage, PetPage, PlayerDetail } from '@/types/v1/azurpromilia/types'

const base = (serverId: string) => `/azurpromilia/games/${encodeURIComponent(serverId)}`

// ids：只取这些道具 / 英雄 / 奇波 ID（为空时不筛选）
const page = (cursor: string, limit: number, ids: number[] = []) => {
  const query: Record<string, unknown> = { limit }
  if (cursor) query.cursor = cursor
  if (ids.length) query.ids = ids
  return query
}

export const getMyPlayer = (serverId: string) => http.get<PlayerDetail>(`${base(serverId)}/player`)
export const listMyLogins = (serverId: string, cursor: string, limit: number) => http.get<LoginPage>(`${base(serverId)}/logins`, page(cursor, limit))
export const listMyItems = (serverId: string, cursor: string, limit: number, ids: number[] = []) =>
  http.get<ItemPage>(`${base(serverId)}/items`, page(cursor, limit, ids))
export const listMyCurrencies = (serverId: string) => http.get<ItemPage>(`${base(serverId)}/currencies`)
export const listMyHeroes = (serverId: string, cursor: string, limit: number, ids: number[] = []) =>
  http.get<HeroPage>(`${base(serverId)}/heroes`, page(cursor, limit, ids))
export const listMyPets = (serverId: string, cursor: string, limit: number, ids: number[] = []) =>
  http.get<PetPage>(`${base(serverId)}/pets`, page(cursor, limit, ids))
export const listMyMails = (serverId: string, cursor: string, limit: number) => http.get<MailPage>(`${base(serverId)}/mails`, page(cursor, limit))
