import { apiClient } from '../client'
import type { BasePaginationResponse } from '@/types'

export interface IndexEntry {
  id: number
  user_id: number
  api_key_id: number
  user_email: string
  model: string
  endpoint: string
  object_key: string
  line_no: number
  bytes: number
  created_at: string
}

export interface ArchiveRecord {
  ts: string
  user_id: number
  api_key_id: number
  model: string
  endpoint: string
  request_id: string
  stream: boolean
  request: string
  response: string
  status: number
  duration_ms: number
  request_truncated: boolean
  response_truncated: boolean
  response_omitted?: boolean
}

export interface ArchiveDetail {
  entry: IndexEntry
  record: ArchiveRecord
}

export interface ListFilters {
  user_id?: number
  email?: string
  model?: string
  from?: string
  to?: string
}

interface RequestOptions {
  signal?: AbortSignal
}

export async function list(
  page: number,
  pageSize: number,
  filters: ListFilters = {},
  options?: RequestOptions
): Promise<BasePaginationResponse<IndexEntry>> {
  const { data } = await apiClient.get<BasePaginationResponse<IndexEntry>>(
    '/admin/conversation-archive',
    {
      params: {
        ...filters,
        page,
        page_size: pageSize
      },
      signal: options?.signal
    }
  )

  return data
}

export async function detail(
  id: number,
  options?: RequestOptions
): Promise<ArchiveDetail> {
  const { data } = await apiClient.get<ArchiveDetail>(
    `/admin/conversation-archive/${id}`,
    {
      signal: options?.signal
    }
  )

  return data
}

export default {
  list,
  detail
}

