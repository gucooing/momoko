// 通行证状态：正常 / 已停用 / 待注销（申请了注销、7 天内可撤销）。
import { useI18n } from 'vue-i18n'
import dayjs from 'dayjs'
import type { PassportAdminUser, PassportGameBan } from '@/types/v1/passport_admin'

export type PassportStatusVariant = 'success' | 'error' | 'warning'

export const usePassportStatus = () => {
  const { t } = useI18n()
  return (u: PassportAdminUser): { variant: PassportStatusVariant; label: string } => {
    if (u.status === 'disabled') return { variant: 'error', label: t('passportAdmin.status.disabled') }
    if (u.deletionScheduledAt) return { variant: 'warning', label: t('passportAdmin.status.deleting') }
    return { variant: 'success', label: t('passportAdmin.status.active') }
  }
}

// 通行证用户在一台服务器上的状态：能玩 / 封禁中（到什么时候） / 没加入（仅邀请）。服务器已删除时 state 为空。
export const usePassportGameState = () => {
  const { t } = useI18n()
  return (state: string, ban?: PassportGameBan): { variant: PassportStatusVariant | 'neutral'; label: string } => {
    if (state === 'banned' && ban) {
      const label = ban.until ? t('passportAdmin.gameState.bannedUntil', { time: dayjs(ban.until).format('YYYY-MM-DD HH:mm') }) : t('passportAdmin.gameState.bannedForever')
      return { variant: 'error', label }
    }
    if (state === 'ok') return { variant: 'success', label: t('passportAdmin.gameState.ok') }
    if (state === 'no_access') return { variant: 'warning', label: t('passportAdmin.gameState.noAccess') }
    return { variant: 'neutral', label: t('passportAdmin.gameState.unknown') }
  }
}
