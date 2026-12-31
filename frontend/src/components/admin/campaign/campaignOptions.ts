import type { CampaignPhase } from '@/api/admin/campaigns'

/** 与后端 users.signup_source 的取值一致；xingyu-store 为机场账号首次登录建号。 */
export const CAMPAIGN_SIGNUP_SOURCES = [
  'email',
  'xingyu-store',
  'google',
  'github',
  'wechat',
  'dingtalk',
  'linuxdo',
  'oidc'
] as const

/** 新建活动时预填的常见邮箱域名，管理员可改。 */
export const DEFAULT_CAMPAIGN_EMAIL_DOMAINS = [
  'qq.com',
  'foxmail.com',
  '163.com',
  '126.com',
  'yeah.net',
  'sina.com',
  'gmail.com',
  'outlook.com',
  'hotmail.com',
  'live.com',
  'icloud.com',
  'me.com',
  'yahoo.com',
  'yahoo.co.jp',
  'proton.me'
]

export const CAMPAIGN_PHASE_BADGES: Record<CampaignPhase, string> = {
  draft: 'badge-gray',
  scheduled: 'badge-primary',
  running: 'badge-success',
  sold_out: 'badge-warning',
  paused: 'badge-warning',
  ended: 'badge-gray'
}
