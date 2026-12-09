// 蓝色星原 的管理端接口（AzurPromiliaGMService，权限 game:gm）：数据查询，每个函数对应一个接口，筛选与分页由服务端完成。
// 改动数据的 GM 操作（含邮件补偿与兑换码）经 src/api/gameGm.ts 的 runGmOperation 执行。
import request from '@/utils/request'
import type {
  DailyStatsRequest,
  GetPlayerResponse,
  IDPageRequest,
  ListByIDsRequest,
  ListPageRequest,
  ListPlayersRequest,
  ListPlayersResponse,
  PageRequest,
} from '@/types/v1/azurpromilia/gm'
import type {
  CodeBatch,
  CodeBatchPage,
  CodePage,
  DailyStats,
  GmMail,
  GmMailPage,
  HeroPage,
  ItemPage,
  LoginPage,
  MailPage,
  Manifest,
  PayPricePage,
  PetPage,
  PlayerGm,
  RedemptionPage,
  Status,
} from '@/types/v1/azurpromilia/types'

const seg = (value: string) => encodeURIComponent(value)
const base = (serverId: string) => `/azurpromilia/gm/${seg(serverId)}`
const player = (serverId: string, pid: string) => `${base(serverId)}/players/${seg(pid)}`

/** GET 参数：去掉路径里的字段与空值，列表参数重复给出。 */
const query = <T extends object>(req: T, ...path: (keyof T)[]) => {
  const out: Record<string, unknown> = {}
  for (const [k, v] of Object.entries(req)) {
    if (path.includes(k as keyof T) || v === undefined || v === null || v === '' || v === 0 || v === false) continue
    if (Array.isArray(v) && v.length === 0) continue
    out[k] = v
  }
  return out
}

const get = async <T>(url: string, params?: Record<string, unknown>, silent = false) =>
  (await request.get<T>(url, { params, paramsSerializer: { indexes: null }, silent })).data

// ---------------- 服务器 ----------------

export const getManifest = (serverId: string) => get<Manifest>(`${base(serverId)}/manifest`)
// 实时状态由 GM 页面自己显示读取失败，不弹全局提示
export const getStatus = (serverId: string) => get<Status>(`${base(serverId)}/status`, undefined, true)
export const getDailyStats = (req: DailyStatsRequest) => get<DailyStats>(`${base(req.serverId)}/stats/daily`, query(req, 'serverId'))

// ---------------- 玩家 ----------------

export const listPlayers = (req: Partial<ListPlayersRequest> & { serverId: string }) =>
  get<ListPlayersResponse>(`${base(req.serverId)}/players`, query(req, 'serverId'))
export const getPlayer = (serverId: string, pid: string) => get<GetPlayerResponse>(player(serverId, pid))
export const getPlayerGm = (serverId: string, pid: string) => get<PlayerGm>(`${player(serverId, pid)}/gm`)
export const listPlayerLogins = (req: PageRequest) => get<LoginPage>(`${player(req.serverId, req.pid)}/logins`, query(req, 'serverId', 'pid'))
export const listPlayerItems = (req: ListByIDsRequest) => get<ItemPage>(`${player(req.serverId, req.pid)}/items`, query(req, 'serverId', 'pid'))
export const listPlayerCurrencies = (serverId: string, pid: string) => get<ItemPage>(`${player(serverId, pid)}/currencies`)
export const listPlayerHeroes = (req: ListByIDsRequest) => get<HeroPage>(`${player(req.serverId, req.pid)}/heroes`, query(req, 'serverId', 'pid'))
export const listPlayerPets = (req: ListByIDsRequest) => get<PetPage>(`${player(req.serverId, req.pid)}/pets`, query(req, 'serverId', 'pid'))
export const listPlayerMails = (req: PageRequest) => get<MailPage>(`${player(req.serverId, req.pid)}/mails`, query(req, 'serverId', 'pid'))

// ---------------- 邮件补偿 ----------------

export const listMails = (req: ListPageRequest) => get<GmMailPage>(`${base(req.serverId)}/mails`, query(req, 'serverId'))
export const getMail = (serverId: string, id: string) => get<GmMail>(`${base(serverId)}/mails/${seg(id)}`)

// ---------------- 兑换码 ----------------

export const listCodeBatches = (req: ListPageRequest) => get<CodeBatchPage>(`${base(req.serverId)}/codes`, query(req, 'serverId'))
export const listPayPrices = (serverId: string) => get<PayPricePage>(`${base(serverId)}/pay-prices`)
export const getCodeBatch = (serverId: string, id: string) => get<CodeBatch>(`${base(serverId)}/codes/${seg(id)}`)
export const listBatchCodes = (req: IDPageRequest) => get<CodePage>(`${base(req.serverId)}/codes/${seg(req.id)}/codes`, query(req, 'serverId', 'id'))
export const listBatchRedemptions = (req: IDPageRequest) =>
  get<RedemptionPage>(`${base(req.serverId)}/codes/${seg(req.id)}/redemptions`, query(req, 'serverId', 'id'))
