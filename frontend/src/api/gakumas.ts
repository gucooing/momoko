// 学マス 的管理端接口（GakumasGMService，权限 game:gm）：数据查询、邮件补偿、兑换码。每个函数对应一个接口，筛选与分页由服务端完成。
// 改动玩家数据的 GM 操作经 src/api/gameGm.ts 的 runGmOperation 执行；配置文档也在那里。
import request from '@/utils/request'
import type {
  CreateGiftCodeBatchRequest,
  DeleteMailResponse,
  DryRunMailResponse,
  GetDashboardRequest,
  GetGiftCodeBatchResponse,
  GetPlayerResponse,
  GiftCodeBatch,
  ListGashaDrawsRequest,
  ListGiftCodeBatchesRequest,
  ListGiftCodeBatchesResponse,
  ListGiftCodeRedeemsRequest,
  ListGiftCodeRedeemsResponse,
  ListGiftCodesRequest,
  ListGiftCodesResponse,
  ListGiftsRequest,
  ListIdolCardsRequest,
  ListItemsRequest,
  ListMailsRequest,
  ListMailsResponse,
  ListMemoriesRequest,
  ListPlayersRequest,
  ListPlayersResponse,
  ListProducesRequest,
  ListSupportCardsRequest,
  Mail,
  MemoryPhotoRequest,
  PageRequest,
  PlayerMemoryRequest,
  RankingRequest,
  RevokeMailRequest,
  SaveMailRequest,
  SendMailRequest,
  TowerRankingRequest,
  UpdateGiftCodeBatchRequest,
} from '@/types/v1/gakumas/gm'
import type {
  BackupList,
  Dashboard,
  GashaDrawPage,
  GashaStatList,
  PayPricePage,
  GiftPage,
  IdolCardPage,
  ItemPage,
  Manifest,
  MeishiImage,
  MemoryDetail,
  MemoryPage,
  MemoryPhoto,
  PlayerPvp,
  PlayerSeminar,
  ProducePage,
  PvpRankingPage,
  SeminarStatList,
  SessionPage,
  Status,
  SupportCardPage,
  TowerRankingPage,
} from '@/types/v1/gakumas/types'

const seg = (value: string) => encodeURIComponent(value)
const base = (serverId: string) => `/gakumas/gm/${seg(serverId)}`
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
const post = async <T>(url: string, body: unknown) => (await request.post<T>(url, body)).data
const put = async <T>(url: string, body: unknown) => (await request.put<T>(url, body)).data
const del = async <T>(url: string) => (await request.delete<T>(url)).data

// ---------------- 服务器 ----------------

// manifest 与实时状态由 GM 页面自己显示读取失败，不弹全局提示
export const getManifest = (serverId: string) => get<Manifest>(`${base(serverId)}/manifest`, undefined, true)
export const getStatus = (serverId: string) => get<Status>(`${base(serverId)}/status`, undefined, true)
export const getDashboard = (req: GetDashboardRequest) => get<Dashboard>(`${base(req.serverId)}/dashboard`, query(req, 'serverId'))

// ---------------- 玩家 ----------------

export const listPlayers = (req: ListPlayersRequest) => get<ListPlayersResponse>(`${base(req.serverId)}/players`, query(req, 'serverId'))
export const getPlayer = (serverId: string, pid: string) => get<GetPlayerResponse>(player(serverId, pid))
export const listPlayerSessions = (req: PageRequest) => get<SessionPage>(`${player(req.serverId, req.pid)}/sessions`, query(req, 'serverId', 'pid'))
export const listPlayerIdolCards = (req: ListIdolCardsRequest) =>
  get<IdolCardPage>(`${player(req.serverId, req.pid)}/idol-cards`, query(req, 'serverId', 'pid'))
export const listPlayerSupportCards = (req: ListSupportCardsRequest) =>
  get<SupportCardPage>(`${player(req.serverId, req.pid)}/support-cards`, query(req, 'serverId', 'pid'))
export const listPlayerItems = (req: ListItemsRequest) => get<ItemPage>(`${player(req.serverId, req.pid)}/items`, query(req, 'serverId', 'pid'))
export const listPlayerGifts = (req: ListGiftsRequest) => get<GiftPage>(`${player(req.serverId, req.pid)}/gifts`, query(req, 'serverId', 'pid'))
export const listPlayerGashaDraws = (req: ListGashaDrawsRequest) =>
  get<GashaDrawPage>(`${player(req.serverId, req.pid)}/gasha-draws`, query(req, 'serverId', 'pid'))
export const listPlayerMemories = (req: ListMemoriesRequest) =>
  get<MemoryPage>(`${player(req.serverId, req.pid)}/memories`, query(req, 'serverId', 'pid'))
export const getMemoryPhoto = (req: MemoryPhotoRequest) => get<MemoryPhoto>(`${base(req.serverId)}/memory-photo`, query(req, 'serverId'))
export const getPlayerMemory = (req: PlayerMemoryRequest) =>
  get<MemoryDetail>(`${player(req.serverId, req.pid)}/memories/${seg(req.memoryId)}`)
export const getPlayerMeishiImage = (serverId: string, pid: string) => get<MeishiImage>(`${player(serverId, pid)}/meishi-image`)
export const getPlayerPvp = (serverId: string, pid: string) => get<PlayerPvp>(`${player(serverId, pid)}/pvp`)
export const getPlayerSeminar = (serverId: string, pid: string) => get<PlayerSeminar>(`${player(serverId, pid)}/seminar`)
export const listPlayerBackups = (serverId: string, pid: string) => get<BackupList>(`${player(serverId, pid)}/backups`)

// ---------------- 全服 ----------------

export const getGashaStats = (serverId: string) => get<GashaStatList>(`${base(serverId)}/gashas/stats`)
export const listPayPrices = (serverId: string) => get<PayPricePage>(`${base(serverId)}/pay-prices`)
export const listProduces = (req: ListProducesRequest) => get<ProducePage>(`${base(req.serverId)}/produces`, query(req, 'serverId'))
export const getPvpRanking = (req: RankingRequest) => get<PvpRankingPage>(`${base(req.serverId)}/pvp/ranking`, query(req, 'serverId'))
export const getSeminarStats = (serverId: string) => get<SeminarStatList>(`${base(serverId)}/seminar/stats`)
export const getTowerRanking = (req: TowerRankingRequest) =>
  get<TowerRankingPage>(`${base(req.serverId)}/towers/${seg(req.towerId)}/ranking`, query(req, 'serverId', 'towerId'))

// ---------------- 邮件补偿 ----------------

/** 邮件列表（含各组数量与本月投递完的邮件数）。 */
export const listMails = (req: ListMailsRequest) => get<ListMailsResponse>(`${base(req.serverId)}/mails`, query(req, 'serverId'))
export const getMail = (serverId: string, id: string) => get<Mail>(`${base(serverId)}/mails/${seg(id)}`)
/** 保存草稿（新邮件的 id 由前端生成），或修改还没开始投递的定时邮件。 */
export const saveMail = (req: SaveMailRequest) => put<Mail>(`${base(req.serverId)}/mails/${seg(req.id)}`, req)
export const deleteMail = (serverId: string, id: string) => del<DeleteMailResponse>(`${base(serverId)}/mails/${seg(id)}`)
/** 试运行发送：现在匹配的人数（不投递，写进 GM 记录）。 */
export const dryRunMail = (serverId: string, id: string) =>
  post<DryRunMailResponse>(`${base(serverId)}/mails/${seg(id)}/dry-run`, { serverId, id })
/** 发送草稿：立即，或从 startTime 起定时投递。 */
export const sendMail = (req: SendMailRequest) => post<Mail>(`${base(req.serverId)}/mails/${seg(req.id)}/send`, req)
/** 取消定时，回到草稿。 */
export const cancelMail = (serverId: string, id: string) => post<Mail>(`${base(serverId)}/mails/${seg(id)}/cancel`, { serverId, id })
/** 撤回：之后不再投递，并撤回尚未领取的礼物（在后台执行）。 */
export const revokeMail = (req: RevokeMailRequest) => post<Mail>(`${base(req.serverId)}/mails/${seg(req.id)}/revoke`, req)

// ---------------- 兑换码 ----------------

/** 兑换码批次列表（含统计卡片的数据）。 */
export const listGiftCodeBatches = (req: ListGiftCodeBatchesRequest) =>
  get<ListGiftCodeBatchesResponse>(`${base(req.serverId)}/code-batches`, query(req, 'serverId'))
/** 批次详情与最近兑换。 */
export const getGiftCodeBatch = (serverId: string, id: string) => get<GetGiftCodeBatchResponse>(`${base(serverId)}/code-batches/${seg(id)}`)
export const createGiftCodeBatch = (req: CreateGiftCodeBatchRequest) => post<GiftCodeBatch>(`${base(req.serverId)}/code-batches`, req)
/** 编辑批次（名称、结束时间、次数、兑换入口；码、类型与奖励不能改）。 */
export const updateGiftCodeBatch = (req: UpdateGiftCodeBatchRequest) =>
  put<GiftCodeBatch>(`${base(req.serverId)}/code-batches/${seg(req.id)}`, req)
export const disableGiftCodeBatch = (serverId: string, id: string) =>
  post<GiftCodeBatch>(`${base(serverId)}/code-batches/${seg(id)}/disable`, { serverId, id })
/** 一次性码列表（导出用）。 */
export const listGiftCodes = (req: ListGiftCodesRequest) =>
  get<ListGiftCodesResponse>(`${base(req.serverId)}/code-batches/${seg(req.batchId)}/codes`, query(req, 'serverId', 'batchId'))
/** 兑换记录（可按批次与结果筛选，导出用）。 */
export const listGiftCodeRedeems = (req: ListGiftCodeRedeemsRequest) =>
  get<ListGiftCodeRedeemsResponse>(`${base(req.serverId)}/code-redeems`, query(req, 'serverId'))
