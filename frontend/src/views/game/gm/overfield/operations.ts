// 开放空间 的 GM 操作（管理端）：菜单信息。标题、分组、风险、目标与能否自助与服务端（pkg/mgp/overfield）的操作表一致；
// 对玩家的操作由 ./OverfieldParams.vue 填参数，执行与结果显示走共用的 GM 操作面板；作用于服务器的操作在各自的标签里执行。
import type { OperationDef } from '@/games/mgp'

const noParams = { type: 'object' as const, properties: {} }

const op = (id: string, title: string, group: string, risk: OperationDef['risk'], target: OperationDef['target'], selfService = false): OperationDef => ({
  id,
  title,
  group,
  risk,
  target,
  selfService,
  dryRun: true,
  params: noParams,
})

export const overfieldOperations: OperationDef[] = [
  op('player.mail', '发送邮件（含附件）', '发放', 'medium', 'players', true),
  op('player.buff', '添加增益效果', '发放', 'medium', 'players', true),
  op('player.items.character', '获取角色', '获取物品', 'high', 'players', true),
  op('player.items.equip', '获取装备', '获取物品', 'high', 'players', true),
  op('player.items.outfit', '获取时装与外观', '获取物品', 'high', 'players', true),
  op('player.items.currency', '获取货币与经验', '获取物品', 'high', 'players', true),
  op('player.items.material', '获取材料与道具', '获取物品', 'high', 'players', true),
  op('player.items.life', '获取料理与配方', '获取物品', 'high', 'players', true),
  op('player.items.furniture', '获取家具', '获取物品', 'high', 'players', true),
  op('player.items.collection', '获取收集品', '获取物品', 'high', 'players', true),
  op('player.items.pet', '获取宠物', '获取物品', 'high', 'players', true),
  op('player.items.card', '获取月卡与通行证卡', '获取物品', 'high', 'players', true),
  op('player.items.unlock', '解锁功能与能力', '获取物品', 'high', 'players', true),
  op('player.kick', '强制下线', '账号', 'low', 'players', true),
  op('player.forbid', '限制（禁言、加好友、上排行）', '账号', 'medium', 'players', true),
  op('player.unforbid', '解除限制', '账号', 'medium', 'players', true),
  op('player.freeze', '冻结操作（输入校验码后解除）', '账号', 'medium', 'players'),
  op('player.speech.recycle', '撤回发言', '账号', 'medium', 'players', true),
  op('player.tags', '玩家标签', '账号', 'high', 'player'),
  op('player.timeOffset', '玩家时间偏移', '玩法', 'high', 'player'),
  op('player.conditions', '上报任务与成就进度', '玩法', 'high', 'player'),
  op('player.questionnaire.submit', '记为已提交问卷', '运营', 'low', 'players'),
  op('mail.send', '邮件补偿', '运营', 'high', 'server'),
  op('code.create', '新建兑换码', '运营', 'medium', 'server'),
  op('code.disable', '停用兑换码', '运营', 'medium', 'server'),
  op('code.enable', '恢复兑换码', '运营', 'medium', 'server'),
  op('notice.roll.set', '设置定时滚动公告', '运营', 'medium', 'server'),
  op('notice.roll.send', '立即发送滚动公告', '运营', 'medium', 'server'),
  op('notice.roll.delete', '删除定时滚动公告', '运营', 'medium', 'server'),
  op('chat.system', '发送系统消息', '运营', 'medium', 'server'),
  op('chat.recommend', '设置推荐频道', '运营', 'medium', 'server'),
  op('module.close', '关闭功能', '运营', 'high', 'server'),
  op('module.open', '开放功能', '运营', 'high', 'server'),
  op('client.hotfix', '推送客户端热修', '运营', 'danger', 'server'),
  op('questionnaire.set', '发布问卷', '运营', 'medium', 'server'),
  op('questionnaire.delete', '撤下问卷', '运营', 'medium', 'server'),
  op('photo.audit', '照片审核', '运营', 'low', 'server'),
  op('activity.progress', '设置活动全服进度', '活动', 'high', 'server'),
  op('activity.koi', '锦鲤开奖', '活动', 'high', 'server'),
  op('pay.order.confirm', '确认订单已付款（补单）', '支付', 'danger', 'server'),
  op('pay.order.close', '关闭订单', '支付', 'high', 'server'),
]

/** 玩家列表勾选后直接执行的操作。 */
export const OF_PLAYER_BATCH = ['player.mail', 'player.kick', 'player.ban', 'player.unban', 'player.forbid']

/** 玩家详情卡上直接显示的操作（第一个为主按钮）。 */
export const OF_PLAYER_QUICK = ['player.mail', 'player.kick', 'player.ban', 'player.unban', 'player.forbid']
