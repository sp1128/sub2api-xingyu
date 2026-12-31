import type { Account } from '@/types'

/**
 * 账号卡片主状态：健康状态与调度开关是两个独立维度，合并成一个可读结论。
 * 优先级：停用 > 异常 > 限流 > 未知 > 未调度 > 可用
 * （与 AccountsView.accountHealth 同源，但把 inactive 拆成「停用 / 未调度」两态。）
 */
export type AccountCardStatus =
  | 'available'
  | 'rateLimited'
  | 'error'
  | 'disabled'
  | 'unscheduled'
  | 'unknown'

type StatusFields = Pick<
  Account,
  | 'status'
  | 'schedulable'
  | 'rate_limit_reset_at'
  | 'temp_unschedulable_until'
  | 'overload_until'
>

const isFuture = (value: string | null | undefined, now: number): boolean =>
  Boolean(value) && new Date(value as string).getTime() > now

export function deriveAccountCardStatus(
  account: StatusFields,
  now: number = Date.now()
): AccountCardStatus {
  if (account.status === 'inactive') return 'disabled'
  if (account.status === 'error') return 'error'
  if (
    isFuture(account.rate_limit_reset_at, now) ||
    isFuture(account.temp_unschedulable_until, now) ||
    isFuture(account.overload_until, now)
  ) {
    return 'rateLimited'
  }
  if (account.status !== 'active') return 'unknown'
  if (!account.schedulable) return 'unscheduled'
  return 'available'
}

export type AccountCardNoticeKind = 'error' | 'rateLimited' | 'tempUnschedulable' | 'overloaded'

export interface AccountCardNotice {
  kind: AccountCardNoticeKind
  /** error 时为原始错误信息（可能为空，UI 用兜底文案）；其余为恢复时间 ISO */
  detail: string | null
}

/** 卡片底部错误/限流提示条的数据；正常账号返回 null，不预留区域。 */
export function deriveAccountCardNotice(
  account: StatusFields & Pick<Account, 'error_message'>,
  now: number = Date.now()
): AccountCardNotice | null {
  if (account.status === 'error') {
    return { kind: 'error', detail: account.error_message || null }
  }
  if (account.status === 'inactive') return null
  if (isFuture(account.rate_limit_reset_at, now)) {
    return { kind: 'rateLimited', detail: account.rate_limit_reset_at }
  }
  if (isFuture(account.temp_unschedulable_until, now)) {
    return { kind: 'tempUnschedulable', detail: account.temp_unschedulable_until }
  }
  if (isFuture(account.overload_until, now)) {
    return { kind: 'overloaded', detail: account.overload_until }
  }
  return null
}
