// 封禁、解封：Momoko 自己执行的玩家操作（每款游戏都有，服务端 biz.gmPassportOps），作用于玩家属于的通行证在这台服务器上的
// 使用权限，与通行证页面的封禁是同一份；游戏服务端没有账号封禁。参数 { until: Unix 毫秒（0 为永久）, reason } 由 GmBanParams 填写。
// 被封禁的人用不了游戏空间与自助，所以不开放给玩家自助。
import dayjs from 'dayjs'
import { i18n } from '@/locales'
import type { OperationDef } from '@/games/mgp'
import type { GmPassportBan } from '@/types/v1/game_gm'

const noParams = { type: 'object' as const, properties: {} }

export const GM_PASSPORT_OPERATIONS: OperationDef[] = [
  { id: 'player.ban', title: '封禁', group: '账号', risk: 'high', target: 'players', selfService: false, dryRun: true, params: noParams },
  { id: 'player.unban', title: '解封', group: '账号', risk: 'high', target: 'players', selfService: false, dryRun: true, params: noParams },
]

export const isPassportOperation = (id: string) => GM_PASSPORT_OPERATIONS.some((op) => op.id === id)

/** 封禁原因最多多少字（服务端 passportBanReasonMax）。 */
export const BAN_REASON_MAX = 200

/** 封禁的说明：「封禁至 …」或「永久封禁」；withReason 时接上原因。 */
export const banText = (ban: GmPassportBan, withReason = false) => {
  const t = i18n.global.t
  const head = ban.until ? t('gm.ban.until', { time: dayjs(ban.until).format('YYYY-MM-DD HH:mm') }) : t('gm.ban.forever')
  return withReason && ban.reason ? `${head} · ${ban.reason}` : head
}
