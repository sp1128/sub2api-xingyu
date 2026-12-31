/**
 * Admin Campaigns API endpoints
 */

import { apiClient } from '../client'
import type { BasePaginationResponse } from '@/types'

export type CampaignStatus = 'draft' | 'active' | 'paused' | 'ended'
export type CampaignPhase = 'draft' | 'scheduled' | 'running' | 'sold_out' | 'paused' | 'ended'

export interface CampaignRules {
  signup_sources: string[]
  max_grants_per_ip: number
  email_domains: string[]
  show_banner: boolean
  banner_text: string
}

export interface CampaignPayload {
  name: string
  type: string
  starts_at: string | null
  ends_at: string | null
  bonus_amount: number
  max_grants: number
  rules: CampaignRules
}

export interface Campaign extends CampaignPayload {
  id: number
  status: CampaignStatus
  phase: CampaignPhase
  granted_count: number
  granted_amount: number
  created_at: string
  updated_at: string
}

export interface CampaignGrant {
  id: number
  user_id: number
  email: string
  signup_source: string
  ip: string
  amount: number
  status: 'granted' | 'rejected'
  reason: string
  manual: boolean
  granted_at: string | null
  created_at: string
}

export async function list(
  page: number = 1,
  pageSize: number = 20,
  filters?: { status?: string; search?: string },
  options?: { signal?: AbortSignal }
): Promise<BasePaginationResponse<Campaign>> {
  const { data } = await apiClient.get<BasePaginationResponse<Campaign>>('/admin/campaigns', {
    params: { page, page_size: pageSize, ...filters },
    signal: options?.signal
  })
  return data
}

export async function create(payload: CampaignPayload): Promise<Campaign> {
  const { data } = await apiClient.post<Campaign>('/admin/campaigns', payload)
  return data
}

export async function update(id: number, payload: CampaignPayload): Promise<Campaign> {
  const { data } = await apiClient.put<Campaign>(`/admin/campaigns/${id}`, payload)
  return data
}

export async function setStatus(id: number, status: CampaignStatus): Promise<Campaign> {
  const { data } = await apiClient.post<Campaign>(`/admin/campaigns/${id}/status`, { status })
  return data
}

export async function deleteCampaign(id: number): Promise<void> {
  await apiClient.delete(`/admin/campaigns/${id}`)
}

export async function listGrants(
  id: number,
  page: number = 1,
  pageSize: number = 20,
  filters?: { status?: string; search?: string }
): Promise<BasePaginationResponse<CampaignGrant>> {
  const { data } = await apiClient.get<BasePaginationResponse<CampaignGrant>>(
    `/admin/campaigns/${id}/grants`,
    { params: { page, page_size: pageSize, ...filters } }
  )
  return data
}

export async function grantManually(id: number, userId: number): Promise<CampaignGrant> {
  const { data } = await apiClient.post<CampaignGrant>(`/admin/campaigns/${id}/grants`, { user_id: userId })
  return data
}

const campaignsAPI = {
  list,
  create,
  update,
  setStatus,
  delete: deleteCampaign,
  listGrants,
  grantManually
}

export default campaignsAPI
