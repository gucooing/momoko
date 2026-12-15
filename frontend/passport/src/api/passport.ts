// 用户通行证接口（只在通行证 server 上）：账号、游戏（使用权限与邀请）与游戏空间的通用部分；游戏数据见各游戏的模块（学マス：./gakumas.ts）。
import { http } from './request'
import type {
  ChangePassportEmailRequest,
  GetPassportConfigResponse,
  ListPassportActivityResponse,
  ListPassportDevicesResponse,
  ListPassportGameRecordsResponse,
  ListPassportGamesRequest,
  ListPassportGamesResponse,
  ListPassportMessagesResponse,
  ListPassportSelfServiceResponse,
  PassportGameResponse,
  PassportClientAuth,
  PassportInviteInfo,
  PassportLoginRequest,
  PassportLoginResponse,
  PassportMe,
  PassportRecoveryCodes,
  PassportRegisterRequest,
  PresignPassportAvatarResponse,
  ReadPassportMessagesResponse,
  RedeemPassportGiftCodeResponse,
  RunPassportSelfServiceResponse,
  SendPassportEmailCodeResponse,
  SetupPassportTotpResponse,
  UpdatePassportProfileRequest,
} from '@/types/v1/passport'

const seg = encodeURIComponent

// ---------- 客户端浏览器授权（授权页） ----------
export const getClientAuth = (userCode: string) => http.get<PassportClientAuth>('/auth/client/pending', { userCode })
export const approveClientAuth = (userCode: string, serverId: string) => http.post<unknown>('/auth/client/approve', { userCode, serverId })
export const denyClientAuth = (userCode: string) => http.post<unknown>('/auth/client/deny', { userCode })

// ---------- 公开 ----------
export const getConfig = () => http.get<GetPassportConfigResponse>('/config')
export const sendRegisterCode = (email: string) =>
  http.post<SendPassportEmailCodeResponse>('/auth/register/email-code', { email })
export const register = (req: Partial<PassportRegisterRequest>) => http.post<PassportLoginResponse>('/auth/register', req)
export const sendLoginCode = (email: string) => http.post<SendPassportEmailCodeResponse>('/auth/login/email-code', { email })
export const login = (req: Partial<PassportLoginRequest>) => http.post<PassportLoginResponse>('/auth/login', req)
export const loginMfa = (mfaToken: string, code: string, recoveryCode = '') =>
  http.post<PassportLoginResponse>('/auth/login/mfa', { mfaToken, code, recoveryCode })
export const sendResetCode = (email: string) =>
  http.post<SendPassportEmailCodeResponse>('/auth/password/reset/email-code', { email })
export const resetPassword = (email: string, code: string, password: string) =>
  http.post<unknown>('/auth/password/reset', { email, code, password })

// ---------- 账号 ----------
export const logout = () => http.post<unknown>('/auth/logout')
export const getMe = () => http.get<PassportMe>('/me')
export const updateProfile = (req: Partial<UpdatePassportProfileRequest>) => http.put<PassportMe>('/me/profile', req)
export const presignAvatar = (contentType: string, size: number) =>
  http.post<PresignPassportAvatarResponse>('/me/avatar/presign', { contentType, size })
export const completeAvatar = (token: string) => http.post<PassportMe>('/me/avatar/complete', { token })
export const changePassword = (oldPassword: string, newPassword: string) =>
  http.put<unknown>('/me/password', { oldPassword, newPassword })
export const sendEmailChangeCode = (email: string) => http.post<SendPassportEmailCodeResponse>('/me/email/code', { email })
export const changeEmail = (req: ChangePassportEmailRequest) => http.put<PassportMe>('/me/email', req)
export const setEmailLogin = (enabled: boolean) => http.put<PassportMe>('/me/email-login', { enabled })
export const setupTotp = () => http.post<SetupPassportTotpResponse>('/me/totp/setup')
export const enableTotp = (password: string, code: string) =>
  http.post<PassportRecoveryCodes>('/me/totp/enable', { password, code })
export const disableTotp = (password: string, code: string) => http.post<PassportMe>('/me/totp/disable', { password, code })
export const regenerateRecoveryCodes = (code: string) => http.post<PassportRecoveryCodes>('/me/totp/recovery-codes', { code })
export const listDevices = () => http.get<ListPassportDevicesResponse>('/me/devices')
export const revokeDevice = (sessionId: string) => http.del<unknown>(`/me/devices/${seg(sessionId)}`)
export const logoutOthers = () => http.post<unknown>('/me/devices/logout-others')
export const requestDeletion = (password: string) => http.post<PassportMe>('/me/deletion', { password })
export const cancelDeletion = () => http.del<PassportMe>('/me/deletion')
export const listMessages = (page = 1, pageSize = 20, unreadOnly = false) =>
  http.get<ListPassportMessagesResponse>('/me/messages', { page, pageSize, unreadOnly })
export const readMessages = (ids: string[], all = false) =>
  http.post<ReadPassportMessagesResponse>('/me/messages/read', { ids, all })
export const listActivity = (limit = 10) => http.get<ListPassportActivityResponse>('/me/activity', { limit })

// ---------- 游戏与邀请 ----------
/** 我现在能用的游戏（服务器）：玩过的在前。 */
export const listGames = (req: Partial<ListPassportGamesRequest> = {}) => http.get<ListPassportGamesResponse>('/games', req)
/** 邀请页：不用登录也能看邀请的服务器与状态。 */
export const getInvite = (code: string) => http.get<PassportInviteInfo>(`/invites/${seg(code)}`)
/** 邀请页（已登录）：带上我能不能接受（status）。 */
export const checkInvite = (code: string) => http.get<PassportInviteInfo>(`/me/invites/${seg(code)}`)
export const acceptInvite = (code: string) => http.post<PassportInviteInfo>(`/invites/${seg(code)}/accept`)

// ---------- 游戏空间 ----------
const gbase = (serverId: string) => `/games/${seg(serverId)}`

export const getGame = (serverId: string) => http.get<PassportGameResponse>(gbase(serverId))
export const getGameBrief = (serverId: string) => http.get<PassportGameResponse>(`${gbase(serverId)}/brief`)

export const listSelfService = (serverId: string) =>
  http.get<ListPassportSelfServiceResponse>(`${gbase(serverId)}/self-service`)

/**
 * 对我在这台服务器上的号执行一个自助操作：params 为这款游戏这个操作的参数（与管理端相同）；reason 为写给管理员的理由（需要审批时），
 * totpCode 为两步验证码（操作要求时）。回复里 data 是游戏服务端结果的 JSON 文本（失败与待审批时为空）。
 */
export const runSelfService = (serverId: string, command: string, params: Record<string, unknown>, reason = '', totpCode = '') =>
  http.post<RunPassportSelfServiceResponse>(`${gbase(serverId)}/self-service/${seg(command)}`, { params, reason, totpCode })

export const listGameRequests = (serverId: string, page = 1, pageSize = 10) =>
  http.get<ListPassportGameRecordsResponse>(`${gbase(serverId)}/requests`, { page, pageSize })
export const listGameRecords = (serverId: string, page = 1, pageSize = 10) =>
  http.get<ListPassportGameRecordsResponse>(`${gbase(serverId)}/records`, { page, pageSize })
export const redeemGiftCode = (serverId: string, code: string) =>
  http.post<RedeemPassportGiftCodeResponse>(`${gbase(serverId)}/redeem`, { code })
