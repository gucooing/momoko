// 蓝色星原 的 GM 操作（管理端）：菜单信息。风险与目标与服务端（pkg/mgp/azurpromilia）的操作表一致；
// 参数由 ./AzurParams.vue 填写（字段与服务端的操作参数相同），执行与结果显示走共用的 GM 操作面板。
import type { OperationDef } from '@/games/mgp'

const noParams = { type: 'object' as const, properties: {} }

export const azurOperations: OperationDef[] = [
  { id: 'player.mail', title: '发送邮件（含附件）', group: '发放', risk: 'medium', target: 'players', selfService: true, dryRun: true, params: noParams },
  { id: 'item.adjust', title: '调整道具与货币', group: '资源', risk: 'high', target: 'players', selfService: true, dryRun: true, params: noParams },
  { id: 'player.kick', title: '强制下线', group: '账号', risk: 'low', target: 'players', selfService: true, dryRun: true, params: noParams },
  { id: 'player.ban', title: '封禁', group: '账号', risk: 'high', target: 'players', selfService: true, dryRun: true, params: noParams },
  { id: 'player.unban', title: '解封', group: '账号', risk: 'high', target: 'players', selfService: true, dryRun: true, params: noParams },
  { id: 'player.password', title: '重置登录密码', group: '账号', risk: 'high', target: 'players', selfService: true, dryRun: false, params: noParams },
  { id: 'player.rename', title: '改昵称', group: '账号', risk: 'low', target: 'player', selfService: true, dryRun: true, params: noParams },
  { id: 'player.gm', title: 'GM 命令权限', group: '账号', risk: 'high', target: 'players', selfService: false, dryRun: true, params: noParams },
  { id: 'hero.set', title: '修改角色', group: '养成', risk: 'high', target: 'player', selfService: false, dryRun: false, params: noParams },
  { id: 'pet.set', title: '修改奇波', group: '养成', risk: 'high', target: 'player', selfService: false, dryRun: false, params: noParams },
  { id: 'mail.send', title: '邮件补偿', group: '运营', risk: 'high', target: 'server', selfService: false, dryRun: true, params: noParams },
  { id: 'mail.revoke', title: '撤回邮件', group: '运营', risk: 'high', target: 'server', selfService: false, dryRun: false, params: noParams },
  { id: 'code.create', title: '新建兑换码', group: '运营', risk: 'medium', target: 'server', selfService: false, dryRun: false, params: noParams },
  { id: 'code.disable', title: '停用兑换码', group: '运营', risk: 'medium', target: 'server', selfService: false, dryRun: false, params: noParams },
  { id: 'code.enable', title: '恢复兑换码', group: '运营', risk: 'medium', target: 'server', selfService: false, dryRun: false, params: noParams },
  { id: 'pay.price.set', title: '设置付费商品价格', group: '支付', risk: 'high', target: 'server', selfService: false, dryRun: true, params: noParams },
  { id: 'pay.price.clear', title: '清除付费商品价格', group: '支付', risk: 'high', target: 'server', selfService: false, dryRun: true, params: noParams },
]

/** 在玩家详情里改角色、奇波的数值（点一行修改），「执行操作」里不列出。 */
export const AZUR_PLAYER_PAGE_OPERATIONS = ['hero.set', 'pet.set']

/** 在「付费商品价格」标签里执行的操作：GM 操作页不列出。 */
export const AZUR_PRICE_OPERATIONS = ['pay.price.set', 'pay.price.clear']
