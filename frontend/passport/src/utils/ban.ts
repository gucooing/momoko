// 我在一台服务器上的封禁（通行证决定，游戏服务端没有账号封禁）：「封禁至 …」或「永久封禁」，有原因时接在后面。
import { t } from '@passport/locales'
import { fmtTime } from '@passport/utils/format'
import type { PassportBan } from '@/types/v1/passport'

export const banText = (ban: PassportBan) => {
  const head = ban.until ? t('game.ban.until', { time: fmtTime(ban.until) }) : t('game.ban.forever')
  return ban.reason ? `${head} · ${t('game.ban.reason', { reason: ban.reason })}` : head
}
