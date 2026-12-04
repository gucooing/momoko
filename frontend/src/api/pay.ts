import request from '@/utils/request'
import type {
  AdjustPayWalletsRequest,
  AdjustPayWalletsResponse,
  CreatePayMerchantRequest,
  GetPayMerchantResponse,
  ListPayMerchantsRequest,
  ListPayMerchantsResponse,
  ListPayOrdersRequest,
  ListPayOrdersResponse,
  ListPayTransactionsRequest,
  ListPayTransactionsResponse,
  ListPayWalletsRequest,
  ListPayWalletsResponse,
  NotifyUndeliveredPayOrdersResponse,
  PayMerchantKey,
  PayWallet,
  UpdatePayMerchantRequest,
} from '@/types/v1/pay'
import type { SearchGameServersRequest, SearchGameServersResponse } from '@/types/v1/game_common'

const seg = (value: string) => encodeURIComponent(value)

export const adjustPayWallets = (body: AdjustPayWalletsRequest) => request.post<AdjustPayWalletsResponse>('/pay/wallets/adjust', body)

export const listPayWallets = (params: Partial<ListPayWalletsRequest>) => request.get<ListPayWalletsResponse>('/pay/wallets', { params })
export const getPayWallet = (userId: string) => request.get<PayWallet>(`/pay/wallets/${seg(userId)}`)
export const listPayTransactions = (params: Partial<ListPayTransactionsRequest>) =>
  request.get<ListPayTransactionsResponse>('/pay/transactions', { params })

export const listPayOrders = (params: Partial<ListPayOrdersRequest>) => request.get<ListPayOrdersResponse>('/pay/orders', { params })

export const refundPayOrder = (orderNo: string, reason: string) => request.post(`/pay/orders/${seg(orderNo)}/refund`, { orderNo, reason })

export const closePayOrder = (orderNo: string) => request.post(`/pay/orders/${seg(orderNo)}/close`, { orderNo })

export const markPayOrderPaid = (orderNo: string) => request.post(`/pay/orders/${seg(orderNo)}/paid`, { orderNo })

export const notifyPayOrder = (orderNo: string) => request.post(`/pay/orders/${seg(orderNo)}/notify`, { orderNo })
export const notifyUndeliveredPayOrders = (merchantId: string) =>
  request.post<NotifyUndeliveredPayOrdersResponse>('/pay/orders/notify', { merchantId })

export const getPayMerchant = (id: string) => request.get<GetPayMerchantResponse>(`/pay/merchants/${seg(id)}`)
export const listPayMerchants = (params: Partial<ListPayMerchantsRequest>) => request.get<ListPayMerchantsResponse>('/pay/merchants', { params })

export const searchPayServers = (params: Partial<SearchGameServersRequest>) =>
  request.get<SearchGameServersResponse>('/pay/servers', { params })
export const createPayMerchant = (req: CreatePayMerchantRequest) => request.post<PayMerchantKey>('/pay/merchants', req)

export const updatePayMerchant = (req: UpdatePayMerchantRequest) => request.put(`/pay/merchants/${seg(req.id)}`, req)

export const resetPayMerchantKey = (id: string) => request.post<PayMerchantKey>(`/pay/merchants/${seg(id)}/key`, { id })
