// 学マス 的游戏空间（GakumasPassportService，api/proto/v1/gakumas/passport.proto）：我在这台服务器上的号的数据与援助设置，
// 每个函数对应一个接口；自助操作统一经 ./passport.ts 的 runSelfService。
import { http } from './request'
import type {
  MyGashaDrawsRequest,
  MyGiftsRequest,
  MyIdolCardsRequest,
  MyMemoriesRequest,
  MyMemoryPhotoRequest,
  MyMemoryRequest,
  MyRentalMemoryRequest,
  MyRentalSupportCardRequest,
  MySupportCardsRequest,
  PlayerGame,
} from '@/types/v1/gakumas/passport'
import type {
  GashaDrawPage,
  GashaEntryPage,
  GiftPage,
  IdolCardPage,
  MemoryDetail,
  MemoryPage,
  MeishiImage,
  MemoryPhoto,
  PlayerDetail,
  PlayerPvp,
  PlayerSeminar,
  RentalChange,
  SupportCardPage,
} from '@/types/v1/gakumas/types'

const base = (serverId: string) => `/gakumas/games/${encodeURIComponent(serverId)}`

/** GET 参数：去掉 serverId 与空值。 */
const query = (req: object) => {
  const out: Record<string, unknown> = {}
  for (const [k, v] of Object.entries(req)) {
    if (k === 'serverId' || v === undefined || v === null || v === '' || v === 0 || v === false) continue
    if (Array.isArray(v) && v.length === 0) continue
    out[k] = v
  }
  return out
}

const get = <T>(req: { serverId: string }, path: string) => http.get<T>(`${base(req.serverId)}${path}`, query(req))
const post = <T>(req: { serverId: string }, path: string) => http.post<T>(`${base(req.serverId)}${path}`, req)

// ---------------- 我的数据 ----------------

export const getGame = (serverId: string) => http.get<PlayerGame>(`${base(serverId)}/game`)
export const getMyPlayer = (serverId: string) => http.get<PlayerDetail>(`${base(serverId)}/player`)
export const listMyIdolCards = (req: MyIdolCardsRequest) => get<IdolCardPage>(req, '/idol-cards')
export const listMySupportCards = (req: MySupportCardsRequest) => get<SupportCardPage>(req, '/support-cards')
export const listMyGifts = (req: MyGiftsRequest) => get<GiftPage>(req, '/gifts')
export const listMyGashaDraws = (req: MyGashaDrawsRequest) => get<GashaDrawPage>(req, '/gasha-draws')
export const listMyMemories = (req: MyMemoriesRequest) => get<MemoryPage>(req, '/memories')
export const getMyMemory = (req: MyMemoryRequest) => http.get<MemoryDetail>(`${base(req.serverId)}/memories/${encodeURIComponent(req.memoryId)}`)
export const getMemoryPhoto = (req: MyMemoryPhotoRequest) => get<MemoryPhoto>(req, '/memory-photo')
export const setMyRentalMemory = (req: MyRentalMemoryRequest) => post<RentalChange>(req, '/rental-memory')
export const setMyRentalSupportCard = (req: MyRentalSupportCardRequest) => post<RentalChange>(req, '/rental-support-card')
export const getMyMeishiImage = (serverId: string) => http.get<MeishiImage>(`${base(serverId)}/meishi-image`)
export const getMyPvp = (serverId: string) => http.get<PlayerPvp>(`${base(serverId)}/pvp`)
export const getMySeminar = (serverId: string) => http.get<PlayerSeminar>(`${base(serverId)}/seminar`)
export const listOngoingGashas = (serverId: string) => http.get<GashaEntryPage>(`${base(serverId)}/gashas/ongoing`)
