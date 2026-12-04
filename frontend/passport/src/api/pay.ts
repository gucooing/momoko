import { http } from './request'
import type { CashierOrder, ListMyPayOrdersResponse, ListWalletTransactionsResponse } from '@/types/v1/pay'

const seg = encodeURIComponent

export const listTransactions = (page = 1, pageSize = 20) => http.get<ListWalletTransactionsResponse>('/wallet/transactions', { page, pageSize })
export const listMyOrders = (page = 1, pageSize = 20) => http.get<ListMyPayOrdersResponse>('/wallet/orders', { page, pageSize })
export const getCashierOrder = (orderNo: string) => http.get<CashierOrder>(`/pay/orders/${seg(orderNo)}`)
export const payCashierOrder = (orderNo: string) => http.post<CashierOrder>(`/pay/orders/${seg(orderNo)}/pay`)
