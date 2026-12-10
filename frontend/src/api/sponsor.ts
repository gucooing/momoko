import request from '@/utils/request'
import type {
  CreateSponsorChannelRequest,
  CreateSponsorCostRequest,
  ListSponsorChannelsResponse,
  ListSponsorCostsResponse,
  SponsorChannel,
  SponsorCost,
  UpdateSponsorChannelRequest,
  UpdateSponsorCostRequest,
} from '@/types/v1/sponsor_admin'

// 赞助（主 server，权限 sponsor:manage）：通行证赞助页上的赞助渠道和每月成本，一个函数对应一个接口。

const seg = (value: string) => encodeURIComponent(value)

/** 全部赞助渠道，按排序 */
export const listSponsorChannels = () => request.get<ListSponsorChannelsResponse>('/sponsor/channels')

export const createSponsorChannel = (data: CreateSponsorChannelRequest) => request.post<SponsorChannel>('/sponsor/channels', data)

export const updateSponsorChannel = (data: UpdateSponsorChannelRequest) =>
  request.put<SponsorChannel>(`/sponsor/channels/${seg(data.id)}`, data)

export const deleteSponsorChannel = (id: string) => request.delete(`/sponsor/channels/${seg(id)}`)

/** 全部成本，按排序，带每月合计 */
export const listSponsorCosts = () => request.get<ListSponsorCostsResponse>('/sponsor/costs')

export const createSponsorCost = (data: CreateSponsorCostRequest) => request.post<SponsorCost>('/sponsor/costs', data)

export const updateSponsorCost = (data: UpdateSponsorCostRequest) => request.put<SponsorCost>(`/sponsor/costs/${seg(data.id)}`, data)

export const deleteSponsorCost = (id: string) => request.delete(`/sponsor/costs/${seg(id)}`)
