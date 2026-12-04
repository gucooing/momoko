// 学マス 邮件补偿与兑换码用的奖励名称与图片（时间格式与 CSV 导出在 ../../../format.ts）。
import { resourceRef } from '@/games/gakumas/catalog'
import { i18n } from '@/locales'
import type { GameReward } from '@/types/v1/game_common'
import { useGakumasContext } from '../../context'
import { catalogLookupFor } from '../../player/shared/lookup'

export interface RewardLabel {
  name: string
  image: string
}

/**
 * 奖励的名称与图片：资源类型按 games/gakumas/catalog.ts 对应到目录，名称先查前端名称表（当前语言 → 原文），
 * 再查目录（只查列表里实际出现的奖励，同一类成批查询并缓存）；从不显示 ID。
 */
export function useRewardLabels() {
  const ctx = useGakumasContext()
  const lookup = catalogLookupFor(ctx)

  const label = (r: GameReward): RewardLabel => {
    const ref = resourceRef(r.resourceType, r.resourceId)
    if (!ref) return { name: i18n.global.t('game.unnamed'), image: '' }
    return { name: lookup.name(ref.kind, ref.id) || i18n.global.t('game.unnamed'), image: lookup.image(ref.kind, ref.id) }
  }

  /** 「钻石 ×300、AP 回复药 ×3」 */
  const summary = (rewards: GameReward[] | undefined, sep = '、') =>
    (rewards || []).map((r) => `${label(r).name} ×${Number(r.quantity).toLocaleString()}`).join(sep)

  return { label, summary }
}
