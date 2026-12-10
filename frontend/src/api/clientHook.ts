import request from '@/utils/request'
import type { UploadInfo } from '@/types/v1/file'
import type {
  ClientHook,
  ListClientHookAccessesRequest,
  ListClientHookAccessesResponse,
  ListClientHooksResponse,
} from '@/types/v1/client_hook_admin'

// 客户端 Hook（主 server，权限 game:hook）：一个函数对应一个接口。

const seg = (value: string) => encodeURIComponent(value)

/** 已上传的 Hook 包（每个游戏、平台一个） */
export const listClientHooks = () => request.get<ListClientHooksResponse>('/game/client-hooks')

/** 玩家下载 Hook 包、申请版本密钥的记录（从新到旧，分页） */
export const listClientHookAccesses = (params: Partial<ListClientHookAccessesRequest>) =>
  request.get<ListClientHookAccessesResponse>('/game/client-hooks/accesses', { params })

/** 申请上传一个明文包（标准分片上传）；上传队列自己记错误 */
export const createClientHookUpload = (data: { fileName: string; fileSize: number; hash: string }) =>
  request.post<UploadInfo>('/game/client-hooks/uploads', data, { silent: true })

/** 用传完的明文包替换包里写明的游戏、平台现在的 Hook 包 */
export const saveClientHook = (uploadId: string) => request.post<ClientHook>('/game/client-hooks', { uploadId })

export const deleteClientHook = (game: string, platform: string) =>
  request.delete(`/game/client-hooks/${seg(game)}/${seg(platform)}`)
