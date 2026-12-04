// 学マス 的 GM 操作（管理端）：菜单信息与参数表单。风险与目标与服务端（pkg/mgp/gakumas）的操作表一致；
// 参数字段与服务端的操作参数相同，执行经 runOperation（../runOperation.ts）。
import type { JSONSchema, OperationDef } from '@/games/mgp'

const object = (properties: Record<string, JSONSchema> = {}, required: string[] = []): JSONSchema => ({
  type: 'object',
  properties,
  required,
  additionalProperties: false,
})

const messageField: JSONSchema = { type: 'string', title: '礼物箱文案', maxLength: 64 }

/** 导出的存档：detail.export 为解析后的 JSON（提供下载）。 */
const exportDetail = (data: object) => {
  const raw = (data as { archive?: string }).archive || ''
  try {
    return { export: JSON.parse(raw) }
  } catch {
    return { export: raw }
  }
}

export const gakumasOperations: OperationDef[] = [
  {
    id: 'gift.send',
    title: '发送到礼物箱',
    group: '发放',
    risk: 'medium',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object(
      {
        rewards: { type: 'array', title: '奖励', 'x-picker': 'reward', minItems: 1, maxItems: 20 },
        message: messageField,
        expireDays: { type: 'integer', title: '领取期限（天，0 不过期）', minimum: 0, maximum: 365 },
      },
      ['rewards'],
    ),
    detail: () => undefined,
  },
  {
    id: 'gift.revoke',
    title: '撤回未领取的礼物',
    group: '发放',
    risk: 'medium',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object(
      {
        sourceKind: { type: 'string', title: '来源', enum: ['gm', 'mail', 'code'] },
        sourceId: { type: 'string', title: '来源 ID' },
        giftIds: { type: 'array', title: '礼物 ID', items: { type: 'string', title: '礼物 ID' } },
      },
      ['sourceKind'],
    ),
  },
  {
    id: 'idolCard.grantAll',
    title: '全部偶像卡（含满潜能碎片）',
    group: '发放',
    risk: 'danger',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object({ message: messageField }),
  },
  {
    id: 'supportCard.grantAll',
    title: '全部支援卡（满突破）',
    group: '发放',
    risk: 'danger',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object({ message: messageField }),
  },
  {
    id: 'jewel.adjust',
    title: '调整钻石（免费 / 付费）',
    group: '资源',
    risk: 'high',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object({
      free: { type: 'integer', title: '免费钻石增减' },
      paid: { type: 'integer', title: '付费钻石增减' },
    }),
  },
  {
    id: 'item.adjust',
    title: '调整金币与道具',
    group: '资源',
    risk: 'high',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object(
      {
        itemId: { type: 'string', title: '道具', 'x-picker': 'item' },
        quantity: { type: 'integer', title: '数量增减' },
      },
      ['itemId', 'quantity'],
    ),
  },
  {
    id: 'actionPoint.refill',
    title: '回满体力',
    group: '资源',
    risk: 'low',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object(),
  },
  {
    id: 'exp.add',
    title: '制作人经验 / 等级',
    group: '养成',
    risk: 'high',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object({ exp: { type: 'integer', title: '增加的经验', minimum: 1 } }, ['exp']),
  },
  {
    id: 'player.kick',
    title: '强制下线',
    group: '账号',
    risk: 'low',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object(),
  },
  {
    id: 'player.ban',
    title: '封禁',
    group: '账号',
    risk: 'high',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object({
      until: { type: 'integer', title: '封禁到（时间）' },
      permanent: { type: 'boolean', title: '永久封禁' },
      reason: { type: 'string', title: '封禁原因', maxLength: 256 },
    }),
  },
  {
    id: 'player.unban',
    title: '解封',
    group: '账号',
    risk: 'high',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object(),
  },
  {
    id: 'player.password',
    title: '重置登录密码',
    group: '账号',
    risk: 'high',
    target: 'players',
    selfService: true,
    dryRun: false,
    params: object({ password: { type: 'string', title: '新密码', format: 'password' } }, ['password']),
  },
  {
    id: 'player.rename',
    title: '改昵称',
    group: '账号',
    risk: 'low',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object({ name: { type: 'string', title: '新昵称' } }, ['name']),
  },
  {
    id: 'supportCard.setRental',
    title: '设为援助支援卡',
    group: '账号',
    risk: 'low',
    target: 'player',
    selfService: false,
    dryRun: true,
    params: object({ supportCardId: { type: 'string', title: '支援卡 ID' } }, ['supportCardId']),
  },
  {
    id: 'memory.setRental',
    title: '设为援助回忆',
    group: '账号',
    risk: 'low',
    target: 'player',
    selfService: false,
    dryRun: true,
    params: object({ memoryId: { type: 'string', title: '回忆 ID' } }, ['memoryId']),
  },
  {
    id: 'pvp.setRate',
    title: '竞赛：调整 Rate',
    group: '玩法',
    risk: 'high',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object({ rate: { type: 'integer', title: 'Rate', minimum: 0 } }, ['rate']),
  },
  {
    id: 'pvp.resetDaily',
    title: '竞赛：重置今日次数',
    group: '玩法',
    risk: 'high',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object(),
  },
  {
    id: 'seminar.clear',
    title: '研修：标记全部通关并发放奖励',
    group: '玩法',
    risk: 'medium',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object(),
  },
  {
    id: 'seminar.reset',
    title: '研修：重置进度',
    group: '玩法',
    risk: 'medium',
    target: 'players',
    selfService: true,
    dryRun: true,
    params: object(),
  },
  {
    id: 'archive.export',
    title: '导出存档（JSON）',
    group: '存档',
    risk: 'medium',
    target: 'players',
    selfService: true,
    dryRun: false,
    params: object(),
    detail: exportDetail,
  },
  {
    id: 'archive.backup',
    title: '备份当前存档',
    group: '存档',
    risk: 'low',
    target: 'player',
    selfService: false,
    dryRun: false,
    params: object({ note: { type: 'string', title: '备注', maxLength: 256 } }),
  },
  {
    id: 'archive.restore',
    title: '回档到备份',
    group: '存档',
    risk: 'danger',
    target: 'player',
    selfService: false,
    dryRun: true,
    params: object({ backupId: { type: 'integer', title: '备份', 'x-picker': 'backup' } }, ['backupId']),
  },
  {
    id: 'maintenance.set',
    title: '维护模式 / 登录白名单',
    group: '运营',
    risk: 'high',
    target: 'server',
    selfService: false,
    dryRun: true,
    params: object(
      {
        enabled: { type: 'boolean', title: '开启维护' },
        whitelist: { type: 'array', title: '维护期间可登录的玩家', items: { type: 'string', title: '玩家 ID' } },
      },
      ['enabled'],
    ),
  },
  {
    id: 'pay.price.set',
    title: '设置付费商品价格',
    group: '支付',
    risk: 'high',
    target: 'server',
    selfService: false,
    dryRun: true,
    params: object({ id: { type: 'string', title: '商品' }, price: { type: 'integer', title: '价格（Momoko 货币最小单位）' } }, ['id', 'price']),
  },
  {
    id: 'pay.price.clear',
    title: '清除付费商品价格',
    group: '支付',
    risk: 'high',
    target: 'server',
    selfService: false,
    dryRun: true,
    params: object({ id: { type: 'string', title: '商品' } }, ['id']),
  },
]

/** 在「付费商品价格」标签里执行的操作：GM 操作页不列出。 */
export const PRICE_OPERATIONS = ['pay.price.set', 'pay.price.clear']

/** 只在玩家详情页「更多」里执行的操作（存档备份与回档）：GM 操作页不列出。 */
export const PLAYER_PAGE_OPERATIONS = ['archive.backup', 'archive.restore']

/** 在支援卡、回忆详情里对具体的一张卡或一条回忆执行的操作：不放进操作菜单，GM 操作页也不列出。 */
export const DETAIL_OPERATIONS = ['supportCard.setRental', 'memory.setRental']

/** 玩家列表勾选后在浮动工具条里直接执行的操作；其余操作带着勾选的玩家去 GM 操作页。 */
export const PLAYER_LIST_BATCH = ['gift.send', 'player.kick', 'player.ban', 'player.unban']
