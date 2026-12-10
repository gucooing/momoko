import axios, { type AxiosRequestConfig, type AxiosResponseTransformer } from 'axios'
import request from '@/utils/request'
import { i18n, translate } from '@/locales'
import type { SearchGameServersRequest, SearchGameServersResponse } from '@/types/v1/game_common'
import type {
  BanPassportUserGameRequest,
  CreatePassportInvitesRequest,
  CreatePassportInvitesResponse,
  GetPassportSettingsResponse,
  ListPassportInvitesRequest,
  ListPassportInvitesResponse,
  ListPassportInviteUsesResponse,
  ListPassportServerUsersRequest,
  ListPassportServerUsersResponse,
  ListPassportUserGamesResponse,
  ListPassportUserLoginLogsResponse,
  ListPassportUserSessionsResponse,
  ListPassportUsersRequest,
  ListPassportUsersResponse,
  PassportInvite,
  PassportSettings,
  PassportUserDetail,
  ResetPassportUserPasswordResponse,
} from '@/types/v1/passport_admin'

// 用户通行证后台（主 server，权限 game:passport）：一个函数对应一个接口。改动类接口不返回数据，页面改完自己重新取。
//
// 通行证接口的错误 message 是错误代码（PASSPORT_*），这里在响应进入全局拦截器之前换成当前语言的文案，
// 全局拦截器照常弹出提示；4xx 也按统一信封处理，不再被替换成笼统的「服务器错误」。

const ERROR_CODE = /^PASSPORT_[A-Z_]+$/

/** 把通行证错误代码换成当前语言的文案（没有对应文案时原样返回）。 */
export const passportAdminErrorText = (message: string) => {
  if (!ERROR_CODE.test(message)) return message
  const key = `passportAdmin.errors.${message}`
  return i18n.global.te(key) ? translate(key) : message
}

const localizeError: AxiosResponseTransformer = (data: unknown) => {
  if (data && typeof data === 'object' && 'message' in data) {
    const body = data as { code?: number; message?: unknown }
    if (body.code !== 200 && typeof body.message === 'string') {
      body.message = passportAdminErrorText(body.message)
    }
  }
  return data
}

const defaults = axios.defaults.transformResponse
const transforms: AxiosResponseTransformer[] = [
  ...(Array.isArray(defaults) ? defaults : defaults ? [defaults] : []),
  localizeError,
]

const cfg = (extra?: AxiosRequestConfig): AxiosRequestConfig => ({
  ...extra,
  // 业务错误（400）与凭证失效（401）也交给统一信封处理（code / message），由上面的转换先本地化错误代码。
  validateStatus: (status) => status < 500,
  transformResponse: transforms,
})

const seg = (value: string) => encodeURIComponent(value)
const users = '/game/passport/users'
const invites = '/game/passport/invites'

// ---------------- 账号 ----------------

export const listPassportUsers = (params: Partial<ListPassportUsersRequest>) => request.get<ListPassportUsersResponse>(users, cfg({ params }))

export const getPassportUser = (id: string) => request.get<PassportUserDetail>(`${users}/${seg(id)}`, cfg())

export const disablePassportUser = (id: string) => request.post(`${users}/${seg(id)}/disable`, {}, cfg())

export const enablePassportUser = (id: string) => request.post(`${users}/${seg(id)}/enable`, {}, cfg())

export const resetPassportUserPassword = (id: string) =>
  request.post<ResetPassportUserPasswordResponse>(`${users}/${seg(id)}/password/reset`, {}, cfg())

export const setPassportUserEmail = (id: string, email: string, verified: boolean) =>
  request.put(`${users}/${seg(id)}/email`, { email, verified }, cfg())

export const disablePassportUserTotp = (id: string) => request.delete(`${users}/${seg(id)}/totp`, cfg())

export const cancelPassportUserDeletion = (id: string) => request.delete(`${users}/${seg(id)}/deletion`, cfg())

export const deletePassportUser = (id: string) => request.delete(`${users}/${seg(id)}`, cfg())

// ---------------- 登录设备 ----------------

export const listPassportUserSessions = (id: string) => request.get<ListPassportUserSessionsResponse>(`${users}/${seg(id)}/sessions`, cfg())

export const revokePassportUserSessions = (id: string) => request.delete(`${users}/${seg(id)}/sessions`, cfg())

export const revokePassportUserSession = (id: string, sessionId: string) =>
  request.delete(`${users}/${seg(id)}/sessions/${seg(sessionId)}`, cfg())

// ---------------- 登录记录 ----------------

export const listPassportUserLoginLogs = (id: string, page: number, pageSize: number) =>
  request.get<ListPassportUserLoginLogsResponse>(`${users}/${seg(id)}/login-logs`, cfg({ params: { page, pageSize } }))

// ---------------- 他在用的服务器 ----------------

export const listPassportUserGames = (id: string) => request.get<ListPassportUserGamesResponse>(`${users}/${seg(id)}/games`, cfg())

/** 把他加进一台仅邀请的服务器（不用邀请码）。 */
export const addPassportUserGame = (userId: string, serverId: string) =>
  request.put(`${users}/${seg(userId)}/games/${seg(serverId)}`, { userId, serverId }, cfg())

/** 把他移出一台仅邀请的服务器：之后打不开它，正在玩的被踢下线；游戏里的号和数据保留。 */
export const removePassportUserGame = (userId: string, serverId: string) => request.delete(`${users}/${seg(userId)}/games/${seg(serverId)}`, cfg())

/** 封禁：禁止他使用一台服务器到 until（不填为永久），正在玩的被踢下线；已经封禁的改成这次的截止时间与原因。 */
export const banPassportUserGame = (req: BanPassportUserGameRequest) =>
  request.put(`${users}/${seg(req.userId)}/games/${seg(req.serverId)}/ban`, req, cfg())

/** 解除他在一台服务器上的封禁。 */
export const unbanPassportUserGame = (userId: string, serverId: string) => request.delete(`${users}/${seg(userId)}/games/${seg(serverId)}/ban`, cfg())

// ---------------- 服务器的用户 ----------------

/** 用过一台服务器的通行证用户与各自在这台服务器上的状态（最近使用的在前）；加入、移出、封禁、解封用上面的接口。 */
export const listPassportServerUsers = (params: ListPassportServerUsersRequest) => {
  const { serverId, ...rest } = params
  return request.get<ListPassportServerUsersResponse>(`/game/passport/servers/${seg(serverId)}/users`, cfg({ params: rest }))
}

// ---------------- 邀请 ----------------

export const listPassportInvites = (params: Partial<ListPassportInvitesRequest>) =>
  request.get<ListPassportInvitesResponse>(invites, cfg({ params }))

export const getPassportInvite = (id: string) => request.get<PassportInvite>(`${invites}/${seg(id)}`, cfg())

export const listPassportInviteUses = (id: string) => request.get<ListPassportInviteUsesResponse>(`${invites}/${seg(id)}/uses`, cfg())

export const createPassportInvites = (req: Partial<CreatePassportInvitesRequest>) =>
  request.post<CreatePassportInvitesResponse>(invites, req, cfg())

export const revokePassportInvite = (id: string) => request.post(`${invites}/${seg(id)}/revoke`, {}, cfg())

export const sendPassportInvite = (id: string) => request.post(`${invites}/${seg(id)}/send`, {}, cfg())

// ---------------- 选服务器 ----------------

export const searchPassportServers = (params: Partial<SearchGameServersRequest>) =>
  request.get<SearchGameServersResponse>('/game/passport/servers', cfg({ params }))

// ---------------- 设置 ----------------

export const getPassportSettings = () => request.get<GetPassportSettingsResponse>('/game/passport/settings', cfg())

export const updatePassportSettings = (settings: PassportSettings) => request.put('/game/passport/settings', settings, cfg())
