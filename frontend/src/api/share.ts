import QRCode from 'qrcode'
import request from '@/utils/request'
import { ShareKind } from '@/types/v1/file'
import type {
  CreateShareRequest,
  DeleteShareResponse,
  ListShareDirResponse,
  ListSharesRequest,
  ListSharesResponse,
  Share,
  ShareMeta,
  ShareSession,
  UpdateShareRequest,
} from '@/types/v1/file'

// 文件分享：创建者管理（要登录）+ 分享页（凭令牌，提取码换访问会话）。

export const createShareRequest = (data: CreateShareRequest) => request.post<Share>('/file/shares', data)

export const listSharesRequest = (params: Partial<ListSharesRequest>) =>
  request.get<ListSharesResponse>('/file/shares', { params })

export const updateShareRequest = (data: UpdateShareRequest) => request.put<Share>(`/file/shares/${data.id}`, data)

export const deleteShareRequest = (id: string) => request.delete<DeleteShareResponse>(`/file/shares/${id}`)

export const getShareMetaRequest = (token: string) => request.get<ShareMeta>(`/public/shares/${token}`)

export const createShareSessionRequest = (token: string, code = '') =>
  request.post<ShareSession>(`/public/shares/${token}/session`, { token, code })

export const listShareDirRequest = (token: string, session: string, subPath = '') =>
  request.get<ListShareDirResponse>(`/public/shares/${token}/dir`, { params: { session, subPath } })

// 分享链接：开了直链时是直链（文件 /s/{令牌}/{文件名}，文件夹 /s/{令牌}/），否则是分享页 /public/share/{令牌}。
// site 为对外地址（常量接口 getPublicLoginConfig 的 externalUrl），没设置时拼不出，返回空。
export const shareLinkOf = (share: { token: string; direct: boolean; kind: ShareKind; path: string }, site: string): string => {
  const base = site.trim().replace(/\/+$/, '')
  if (!base) return ''
  if (!share.direct) return `${base}/public/share/${share.token}`
  if (share.kind === ShareKind.SHARE_KIND_FOLDER) return `${base}/s/${share.token}/`
  const name = share.path.split(/[\\/]/).filter(Boolean).pop() || ''
  return `${base}/s/${share.token}/${encodeURIComponent(name)}`
}

// 分享链接的二维码 PNG（data URL）。
export const shareQrCode = (link: string) => QRCode.toDataURL(link, { width: 320, margin: 2 })

// 分享页里的下载、预览地址：/s/{令牌}/{相对路径}?session=…；文件夹根上可带多个 path 一起打包。
export const shareDownloadUrl = (
  token: string,
  session: string,
  options: { path?: string; paths?: string[]; inline?: boolean } = {},
): string => {
  const rel = (options.path || '').split('/').filter(Boolean).map(encodeURIComponent).join('/')
  const params = new URLSearchParams({ session })
  for (const p of options.paths || []) if (p) params.append('path', p)
  if (options.inline) params.set('inline', '1')
  return `/s/${token}/${rel}?${params.toString()}`
}
