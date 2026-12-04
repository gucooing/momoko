// 蓝色星原 GM 的上下文：只有共用上下文（../context.ts），蓝色星原给出操作表、参数表单、玩家列表与结果换算。
// AzurGm.vue 与玩家详情页提供，页面与组件用 useGmContext() 取用。
import * as api from '@/api/azurpromilia'
import { azurpromilia } from '@/games'
import type { Player } from '@/types/v1/azurpromilia/types'
import type { GmPlayerPassport } from '@/types/v1/game_gm'
import { provideGmContext, type GmContext, type GmPlayerRow } from '../context'
import type { GmServer } from '../server'
import AzurParams from './AzurParams.vue'
import { AZUR_PLAYER_PAGE_OPERATIONS, AZUR_PRICE_OPERATIONS, azurOperations } from './operations'
import { outcomeOf } from './shared'

export const AZUR = 'azurpromilia'

/** 玩家头像：名片头像部件与性别（创角前为空）。 */
export const azurAvatar = (p: Pick<Player, 'head' | 'sex'>) => (p.sex ? azurpromilia.headImage(p.head, p.sex) : '')

/** 玩家条目 → GM 页面共用的玩家摘要（passport 为列表里给出的他属于的通行证）。 */
export const azurPlayerRow = (p: Player, passport?: GmPlayerPassport): GmPlayerRow => ({
  pid: p.pid,
  name: p.name,
  displayId: p.displayId,
  account: p.account,
  avatar: azurAvatar(p),
  level: p.level,
  online: p.online,
  banned: p.banned,
  lastLoginAt: p.lastLoginAt,
  passport,
  raw: p,
})

/** 创建并提供蓝色星原的上下文（服务器能用时调用）。 */
export function provideAzurContext(gm: GmServer): GmContext {
  return provideGmContext(gm, {
    operations: azurOperations,
    paramsForm: AzurParams,
    hiddenFromRun: [...AZUR_PLAYER_PAGE_OPERATIONS, ...AZUR_PRICE_OPERATIONS],
    playerFilters: ['all', 'online', 'banned'],
    listPlayers: async (q, filter, cursor, limit) => {
      const page = await api.listPlayers({ serverId: gm.serverId.value, q, filter, cursor, limit })
      const passports = new Map(page.passports.map((x) => [x.pid, x]))
      return {
        items: page.items.map((p) => azurPlayerRow(p, passports.get(p.pid))),
        nextCursor: page.nextCursor,
        total: page.total,
        counts: page.summary ? { ...page.summary } : undefined,
      }
    },
    outcomeOf: (e) => outcomeOf(e),
  })
}
