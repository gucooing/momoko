// 开放空间 GM 的上下文：共用上下文（../context.ts，开放空间给出操作表、参数表单、玩家列表与结果换算）加上物品名称。
// 物品名称取自游戏服务端（没有前端名称表），随页面创建、随页面销毁。
// OverfieldGm.vue 与玩家详情页提供，开放空间的标签、玩家详情与组件用 useOverfieldContext() 取用。
import { inject, provide, type InjectionKey } from 'vue'
import * as api from '@/api/overfield'
import { createItemNames, type ItemNames } from '@/games/overfield/items'
import type { Player } from '@/types/v1/overfield/types'
import type { GmPlayerPassport } from '@/types/v1/game_gm'
import { provideGmContext, type GmContext, type GmPlayerRow } from '../context'
import type { GmServer } from '../server'
import OverfieldParams from './OverfieldParams.vue'
import { overfieldOperations } from './operations'
import { outcomeOf } from './shared'

export interface OverfieldContext extends GmContext {
  /** 物品名称与搜索 */
  items: ItemNames
}

const OVERFIELD_CONTEXT: InjectionKey<OverfieldContext> = Symbol('overfield-gm-context')

/** 玩家条目 → GM 页面共用的玩家摘要（passport 为列表里给出的他属于的通行证）。开放空间没有头像素材，显示昵称首字。 */
export const ofPlayerRow = (p: Player, passport?: GmPlayerPassport): GmPlayerRow => ({
  pid: p.pid,
  name: p.name,
  displayId: p.pid,
  account: p.account,
  avatar: '',
  level: p.level,
  online: p.online,
  lastLoginAt: p.lastLoginAt,
  passport,
  raw: p,
})

/** 创建并提供开放空间的上下文（服务器能用时调用）。 */
export function provideOverfieldContext(gm: GmServer): OverfieldContext {
  const items = createItemNames((q, ids, limit) => api.searchItems(gm.serverId.value, q, ids, limit))
  const base = provideGmContext(gm, {
    operations: overfieldOperations,
    paramsForm: OverfieldParams,
    playerFilters: ['all', 'online'],
    listPlayers: async (q, filter, cursor, limit) => {
      const page = await api.listPlayers({ serverId: gm.serverId.value, q, filter, cursor, limit })
      const passports = new Map(page.passports.map((x) => [x.pid, x]))
      return {
        items: page.items.map((p) => ofPlayerRow(p, passports.get(p.pid))),
        nextCursor: page.nextCursor,
        total: page.total,
        counts: page.summary ? { ...page.summary } : undefined,
      }
    },
    outcomeOf: (e) => outcomeOf(e),
  })
  const ctx: OverfieldContext = { ...base, items }
  provide(OVERFIELD_CONTEXT, ctx)
  return ctx
}

/** 取开放空间的上下文（只能在开放空间的 GM 页面或玩家详情页的子组件里用）。 */
export function useOverfieldContext(): OverfieldContext {
  const ctx = inject(OVERFIELD_CONTEXT)
  if (!ctx) throw new Error('useOverfieldContext() must be used inside the Overfield GM page')
  return ctx
}
