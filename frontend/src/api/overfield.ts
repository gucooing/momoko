// 开放空间 的管理端接口（OverfieldGMService，权限 game:gm）：数据查询，每个函数对应一个接口，筛选与分页由服务端完成。
// 改动数据的 GM 操作（含邮件补偿、兑换码、公告、功能开关、订单与活动）经 src/api/gameGm.ts 的 runGmOperation 执行。
import request from '@/utils/request'
import type { ItemFilter } from '@/games/overfield/items'
import type { GetPlayerResponse, ListCodesRequest, ListPlayersRequest, ListPlayersResponse } from '@/types/v1/overfield/gm'
import type {
  ClosedModulePage,
  CodePage,
  CodeUsePage,
  ExpressOrderPage,
  GlobalMailPage,
  ItemPage,
  PayOrder,
  PayOrderPage,
  QuestionnairePage,
  RecommendChannelPage,
  ReportPage,
  RollNoticePage,
  Status,
} from '@/types/v1/overfield/types'

const seg = (value: string) => encodeURIComponent(value)
const base = (serverId: string) => `/overfield/gm/${seg(serverId)}`

/** GET 参数：去掉空值，列表参数重复给出。 */
const clean = (params: Record<string, unknown>) => {
  const out: Record<string, unknown> = {}
  for (const [k, v] of Object.entries(params)) {
    if (v === undefined || v === null || v === '' || v === 0) continue
    if (Array.isArray(v) && v.length === 0) continue
    out[k] = v
  }
  return out
}

const get = async <T>(url: string, params: Record<string, unknown> = {}, silent = false) =>
  (await request.get<T>(url, { params: clean(params), paramsSerializer: { indexes: null }, silent })).data

// ---------------- 服务器 ----------------

// 实时状态由工作台自己显示读取失败，不弹全局提示
export const getStatus = (serverId: string) => get<Status>(`${base(serverId)}/status`, {}, true)
/** 物品：ids 不为空时只取这些物品，否则按名称的一部分或 ID、种类查找。 */
export const searchItems = (serverId: string, filter: ItemFilter) => get<ItemPage>(`${base(serverId)}/items`, { ...filter })

// ---------------- 玩家 ----------------

export const listPlayers = (req: Partial<ListPlayersRequest> & { serverId: string }) => {
  const { serverId, ...params } = req
  return get<ListPlayersResponse>(`${base(serverId)}/players`, params)
}
export const getPlayer = (serverId: string, pid: string) => get<GetPlayerResponse>(`${base(serverId)}/players/${seg(pid)}`)
export const listPlayerPayOrders = (serverId: string, pid: string, limit: number) =>
  get<PayOrderPage>(`${base(serverId)}/players/${seg(pid)}/pay-orders`, { limit })

// ---------------- 邮件与兑换码 ----------------

export const listMails = (serverId: string, cursor: string, limit: number) => get<GlobalMailPage>(`${base(serverId)}/mails`, { cursor, limit })
export const listCodes = (req: ListCodesRequest) => {
  const { serverId, ...params } = req
  return get<CodePage>(`${base(serverId)}/codes`, params)
}
export const listCodeUses = (serverId: string, code: string, limit: number) => get<CodeUsePage>(`${base(serverId)}/codes/${seg(code)}/uses`, { limit })

// ---------------- 运营 ----------------

export const listRollNotices = (serverId: string) => get<RollNoticePage>(`${base(serverId)}/notices/roll`)
export const listRecommendChannels = (serverId: string) => get<RecommendChannelPage>(`${base(serverId)}/chat/recommend`)
export const listClosedModules = (serverId: string) => get<ClosedModulePage>(`${base(serverId)}/modules`)
export const listQuestionnaires = (serverId: string) => get<QuestionnairePage>(`${base(serverId)}/questionnaires`)
export const listReports = (serverId: string, cursor: string, limit: number) => get<ReportPage>(`${base(serverId)}/reports`, { cursor, limit })
/** since 起填写的收货地址（Unix 毫秒，0 为 30 天前）。 */
export const listExpressOrders = (serverId: string, since: number) => get<ExpressOrderPage>(`${base(serverId)}/express-orders`, { since })
// 按订单号查订单：查不到时由页面显示原因，不弹全局提示
export const getPayOrder = (serverId: string, orderId: string) => get<PayOrder>(`${base(serverId)}/pay-orders/${seg(orderId)}`, {}, true)
