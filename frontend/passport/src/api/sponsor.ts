import { http } from './request'
import type { SponsorPage } from '@/types/v1/sponsor'

/** 赞助页：赞助渠道、每月成本与合计 */
export const getSponsorPage = () => http.get<SponsorPage>('/sponsor')
