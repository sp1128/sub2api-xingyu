/**
 * Campaign endpoints for visitors and signed-in users
 */

import { apiClient } from './client'

export interface SignupCampaign {
  name: string
  bonus_amount: number
  /** null 表示不限名额 */
  remaining: number | null
  ends_at: string | null
  banner_text: string
  /** 空数组表示不限邮箱 */
  email_domains: string[]
}

export interface CampaignNotice {
  id: number
  campaign_name: string
  amount: number
  granted_at: string | null
}

export async function getSignupCampaign(): Promise<SignupCampaign | null> {
  const { data } = await apiClient.get<SignupCampaign | null>('/settings/signup-campaign')
  return data ?? null
}

export async function listCampaignNotices(): Promise<CampaignNotice[]> {
  const { data } = await apiClient.get<CampaignNotice[]>('/campaigns/notices')
  return data ?? []
}

export async function ackCampaignNotices(): Promise<void> {
  await apiClient.post('/campaigns/notices/ack')
}
