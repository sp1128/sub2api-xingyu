<template>
  <article
    data-testid="account-card"
    :data-account-id="account.id"
    :data-status="cardStatus"
    class="rounded-xl border bg-white px-4 py-3 transition-colors dark:bg-dark-800"
    :class="selected
      ? 'border-primary-400 bg-primary-50/40 dark:border-primary-600 dark:bg-primary-900/10'
      : 'border-gray-200 hover:border-gray-300 hover:bg-gray-50/50 dark:border-dark-700 dark:hover:border-dark-600 dark:hover:bg-dark-700/40'"
  >
    <div class="flex items-start gap-3">
      <!-- 选择 -->
      <div class="shrink-0 pt-1">
        <input
          type="checkbox"
          data-testid="account-card-select"
          class="h-4 w-4 cursor-pointer rounded border-gray-300 text-primary-600 focus:ring-primary-500"
          :checked="selected"
          :aria-label="t('admin.accounts.card.selectAccount', { name: account.name })"
          @change="emit('toggle-select', account)"
        />
      </div>

      <!-- 五分区：账号状态 / 用量窗口 / 调度配置 / 今日统计 / 操作 -->
      <div
        class="grid min-w-0 flex-1 grid-cols-1 gap-3 md:grid-cols-2 md:gap-x-5 min-[1440px]:grid-cols-[minmax(0,1fr)_310px_170px_110px_190px] min-[1440px]:items-center min-[1440px]:gap-x-4"
      >
        <!-- 1. 账号与状态 -->
        <div class="min-w-0">
          <div class="flex min-w-0 items-center gap-2">
            <a
              v-if="homepageUrl"
              :href="homepageUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="min-w-0 flex-auto line-clamp-2 whitespace-normal [overflow-wrap:anywhere] border-b border-dotted border-gray-300 text-sm font-semibold text-gray-900 dark:border-dark-600 dark:text-white"
              :title="account.name"
            >{{ account.name }}</a>
            <span
              v-else
              class="min-w-0 flex-auto line-clamp-2 whitespace-normal [overflow-wrap:anywhere] text-sm font-semibold text-gray-900 dark:text-white"
              :title="account.name"
            >{{ account.name }}</span>
            <span
              data-testid="account-card-status"
              class="inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-md px-2 py-0.5 text-xs font-medium"
              :class="statusBadgeClass"
            >
              <span class="h-1.5 w-1.5 rounded-full" :class="statusDotClass" />
              {{ statusLabel }}
            </span>
            <button
              v-if="showSyncUpstreamGroup"
              type="button"
              class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded text-blue-600 hover:bg-blue-50 disabled:opacity-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
              :title="t('admin.accounts.upstreamBilling.saveGroup')"
              :aria-label="t('admin.accounts.upstreamBilling.saveGroup')"
              :disabled="syncingUpstreamGroup"
              @click.stop="emit('sync-upstream-group', account)"
            >
              <Icon name="refresh" size="xs" :class="{ 'animate-spin': syncingUpstreamGroup }" />
            </button>
          </div>
          <div class="mt-1 flex flex-wrap items-center gap-1.5">
            <PlatformTypeBadge
              :platform="account.platform"
              :type="account.type"
              :auth-mode="authMode"
              :plan-type="planType"
              :privacy-mode="privacyMode"
              :subscription-expires-at="subscriptionExpiresAt"
            />
            <!-- 模型限流 / 临时不可调度 / 配额超限等额外信号才渲染，避免与主徽章重复 -->
            <AccountStatusIndicator
              v-if="showStatusIndicator"
              :account="account"
              @show-temp-unsched="emit('show-temp-unsched', $event)"
            />
          </div>
          <div class="mt-1 truncate text-xs text-gray-400 dark:text-dark-500" :title="identityMetaTitle">
            <span v-if="displayEmail">{{ displayEmail }} · </span>#{{ account.id }} ·
            {{ account.last_used_at
              ? t('admin.accounts.card.lastUsed', { time: formatRelativeTime(account.last_used_at) })
              : t('admin.accounts.card.neverUsed') }}
          </div>
        </div>

        <!-- 2. 用量窗口 -->
        <div class="min-w-0">
          <div class="mb-1 text-[11px] font-medium uppercase tracking-wide text-gray-400 min-[1440px]:hidden">
            {{ t('admin.accounts.card.sectionUsage') }}
          </div>
          <AccountUsageCell
            wide
            :account="account"
            :today-stats="todayStats"
            :today-stats-loading="todayStatsLoading"
            :manual-refresh-token="manualRefreshToken"
            :batched-usage="batchedUsage"
            :batched-usage-error="batchedUsageError"
            :batched-usage-loading="batchedUsageLoading"
            :request-batched-usage="requestBatchedUsage"
            @account-updated="emit('account-updated', $event)"
            @account-error="emit('account-error', $event)"
            @usage-loaded="emit('usage-loaded', $event)"
          />
        </div>

        <!-- 3. 调度配置 -->
        <div class="min-w-0">
          <div class="mb-1 text-[11px] font-medium uppercase tracking-wide text-gray-400 min-[1440px]:hidden">
            {{ t('admin.accounts.card.sectionScheduling') }}
          </div>
          <template v-if="showGroups">
            <div
              v-if="groups.length > 0"
              class="cursor-pointer"
              :title="t('admin.accounts.card.bindGroups')"
              data-testid="account-card-groups"
              @click="emit('bind-groups', account)"
            >
              <AccountGroupsCell :groups="groups" :max-display="2" />
            </div>
            <button
              v-else
              type="button"
              data-testid="account-card-bind-groups-empty"
              class="inline-flex items-center rounded-md border border-dashed border-gray-300 px-2 py-0.5 text-xs text-gray-500 transition-colors hover:border-primary-400 hover:text-primary-600 dark:border-dark-600 dark:text-gray-400 dark:hover:text-primary-400"
              @click="emit('bind-groups', account)"
            >
              + {{ t('admin.accounts.card.noGroups') }}
            </button>
          </template>
          <div class="mt-1 flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-xs text-gray-500 dark:text-gray-400">
            <span class="font-medium">P</span>
            <AccountPriorityCell
              :account="account"
              @updated="emit('account-updated', $event)"
              @error="emit('priority-error', $event)"
            />
            <span class="text-gray-300 dark:text-dark-600">·</span>
            <span
              data-testid="account-card-concurrency"
              class="tabular-nums"
              :class="concurrencyFull ? 'font-medium text-orange-600 dark:text-orange-400' : ''"
            >
              {{ t('admin.accounts.card.concurrency', { current: account.current_concurrency || 0, max: account.concurrency }) }}
            </span>
          </div>
        </div>

        <!-- 4. 今日统计 -->
        <div class="min-w-0">
          <div class="mb-1 text-[11px] font-medium uppercase tracking-wide text-gray-400 min-[1440px]:hidden">
            {{ t('admin.accounts.card.sectionToday') }}
          </div>
          <div v-if="todayStatsLoading && !todayStats" class="space-y-1.5" aria-busy="true">
            <div class="h-4 w-16 animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
            <div class="h-4 w-12 animate-pulse rounded bg-gray-200 dark:bg-gray-700"></div>
          </div>
          <template v-else-if="todayStats">
            <div data-testid="account-card-today-requests" class="text-sm font-medium tabular-nums text-gray-900 dark:text-white">
              {{ t('admin.accounts.card.todayRequests', { count: formatNumber(todayStats.requests) }) }}
            </div>
            <div data-testid="account-card-today-cost" class="text-sm font-medium tabular-nums text-emerald-600 dark:text-emerald-400">
              {{ formatCurrency(todayStats.cost) }}
            </div>
            <button
              v-if="todayStats.upstream_errors != null && todayStats.upstream_errors > 0"
              type="button"
              data-testid="account-card-upstream-errors"
              class="block max-w-full text-left text-xs tabular-nums text-red-600 underline decoration-dotted underline-offset-2 hover:text-red-700 dark:text-red-400 dark:hover:text-red-300"
              :title="t('admin.accounts.card.upstreamErrorsView')"
              @click="errorsDrawerOpen = true"
            >
              {{ t('admin.accounts.stats.upstreamErrors') }} {{ formatNumber(todayStats.upstream_errors) }}
            </button>
            <div
              v-if="latestUpstreamError"
              data-testid="account-card-latest-upstream-error"
              class="mt-0.5 line-clamp-2 break-words text-[11px] leading-snug text-red-500/90 dark:text-red-400/90"
              :title="latestUpstreamError"
            >
              {{ latestUpstreamError }}
            </div>
          </template>
          <div v-else class="text-sm text-gray-400 dark:text-dark-500">—</div>
        </div>

        <!-- 5. 操作：测活/调度外露，删除弱化 -->
        <div class="flex flex-col gap-2 md:col-span-2 min-[1440px]:col-span-1">
          <div class="flex items-center gap-2">
            <button
              type="button"
              data-testid="account-card-test"
              class="inline-flex min-h-[36px] flex-1 items-center justify-center gap-1 rounded-lg border border-primary-200 bg-primary-50 px-2.5 py-1.5 text-xs font-medium text-primary-700 transition-colors hover:bg-primary-100 dark:border-primary-800 dark:bg-primary-900/20 dark:text-primary-300 dark:hover:bg-primary-900/40"
              @click="emit('test', account)"
            >
              <Icon name="play" size="xs" />
              {{ t('admin.accounts.card.test') }}
            </button>
            <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.card.scheduling') }}</span>
            <button
              type="button"
              role="switch"
              data-testid="account-card-schedulable"
              :aria-checked="account.schedulable"
              :disabled="togglingSchedulable"
              class="relative inline-flex h-5 w-9 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none focus:ring-2 focus:ring-primary-500 focus:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50 dark:focus:ring-offset-dark-800"
              :class="account.schedulable ? 'bg-primary-500 hover:bg-primary-600' : 'bg-gray-200 hover:bg-gray-300 dark:bg-dark-600 dark:hover:bg-dark-500'"
              :title="account.schedulable ? t('admin.accounts.schedulableEnabled') : t('admin.accounts.schedulableDisabled')"
              @click="emit('toggle-schedulable', account)"
            >
              <span
                class="pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out"
                :class="account.schedulable ? 'translate-x-4' : 'translate-x-0'"
              />
            </button>
          </div>
          <div class="flex items-center gap-2">
            <button
              type="button"
              data-testid="account-card-edit"
              class="inline-flex min-h-[36px] flex-1 items-center justify-center rounded-lg border border-gray-200 px-2.5 py-1.5 text-xs font-medium text-gray-700 transition-colors hover:bg-gray-50 dark:border-dark-600 dark:text-gray-200 dark:hover:bg-dark-700"
              @click="emit('edit', account)"
            >
              {{ t('common.edit') }}
            </button>
            <button
              type="button"
              data-testid="account-card-bind-groups"
              class="inline-flex min-h-[36px] flex-1 items-center justify-center rounded-lg border border-gray-200 px-2.5 py-1.5 text-xs font-medium text-gray-700 transition-colors hover:bg-gray-50 dark:border-dark-600 dark:text-gray-200 dark:hover:bg-dark-700"
              @click="emit('bind-groups', account)"
            >
              {{ t('admin.accounts.card.bindGroups') }}
            </button>
            <button
              type="button"
              data-testid="account-card-more"
              class="inline-flex min-h-[36px] items-center justify-center rounded-lg border border-gray-200 px-2 py-1.5 text-xs font-medium text-gray-700 transition-colors hover:bg-gray-50 dark:border-dark-600 dark:text-gray-200 dark:hover:bg-dark-700"
              :title="t('common.more')"
              :aria-label="t('common.more')"
              @click="emit('open-menu', account, $event)"
            >
              <Icon name="more" size="sm" />
            </button>
            <button
              type="button"
              data-testid="account-card-delete"
              class="inline-flex min-h-[36px] items-center justify-center rounded-lg px-1.5 py-1.5 text-gray-300 transition-colors hover:bg-red-50 hover:text-red-600 dark:text-dark-500 dark:hover:bg-red-900/20 dark:hover:text-red-400"
              :title="t('common.delete')"
              :aria-label="t('common.delete')"
              @click="emit('delete', account)"
            >
              <Icon name="trash" size="sm" />
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- 错误 / 限流提示条：直接展示原因，不依赖 Tooltip -->
    <div
      v-if="notice"
      data-testid="account-card-notice"
      :data-notice-kind="notice.kind"
      class="mt-2 flex items-center gap-2 rounded-lg px-3 py-2 text-xs"
      :class="notice.kind === 'error'
        ? 'bg-red-50 text-red-700 dark:bg-red-900/20 dark:text-red-300'
        : 'bg-amber-50 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300'"
    >
      <Icon name="exclamationTriangle" size="xs" class="shrink-0" />
      <span class="min-w-0 break-words" :title="noticeText">{{ noticeText }}</span>
    </div>

    <AccountUpstreamErrorsDrawer
      :open="errorsDrawerOpen"
      :account-id="account.id"
      :account-name="account.name"
      @close="errorsDrawerOpen = false"
    />
  </article>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AccountStatusIndicator from '@/components/account/AccountStatusIndicator.vue'
import AccountUsageCell from '@/components/account/AccountUsageCell.vue'
import AccountGroupsCell from '@/components/account/AccountGroupsCell.vue'
import AccountPriorityCell from '@/components/account/AccountPriorityCell.vue'
import PlatformTypeBadge from '@/components/common/PlatformTypeBadge.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatCurrency, formatDateTime, formatNumber, formatRelativeTime } from '@/utils/format'
import type { Account, AccountListItem, AccountUsageInfo, AdminGroup, WindowStats } from '@/types'
import {
  deriveAccountCardNotice,
  deriveAccountCardStatus,
  type AccountCardStatus
} from './accountCardStatus'
import AccountUpstreamErrorsDrawer from './AccountUpstreamErrorsDrawer.vue'
import { opsAPI } from '@/api/admin/ops'
import { sanitizeUpstreamErrorText, todayStartISO } from './upstreamErrorText'

const props = withDefaults(
  defineProps<{
    account: AccountListItem
    groups?: AdminGroup[]
    selected?: boolean
    showGroups?: boolean
    todayStats?: WindowStats | null
    todayStatsLoading?: boolean
    togglingSchedulable?: boolean
    planType?: string
    authMode?: string
    displayEmail?: string
    homepageUrl?: string
    showSyncUpstreamGroup?: boolean
    syncingUpstreamGroup?: boolean
    manualRefreshToken?: number
    batchedUsage?: AccountUsageInfo | null
    batchedUsageError?: string | null
    batchedUsageLoading?: boolean
    requestBatchedUsage?: ((account: Account, options?: { force?: boolean }) => void) | null
  }>(),
  {
    groups: () => [],
    selected: false,
    showGroups: true,
    todayStats: null,
    todayStatsLoading: false,
    togglingSchedulable: false,
    planType: undefined,
    authMode: undefined,
    displayEmail: '',
    homepageUrl: '',
    showSyncUpstreamGroup: false,
    syncingUpstreamGroup: false,
    manualRefreshToken: 0,
    batchedUsage: null,
    batchedUsageError: null,
    batchedUsageLoading: false,
    requestBatchedUsage: null
  }
)

const emit = defineEmits<{
  'toggle-select': [account: AccountListItem]
  test: [account: AccountListItem]
  edit: [account: AccountListItem]
  'bind-groups': [account: AccountListItem]
  delete: [account: AccountListItem]
  'toggle-schedulable': [account: AccountListItem]
  'open-menu': [account: AccountListItem, event: MouseEvent]
  'show-temp-unsched': [account: Account]
  'sync-upstream-group': [account: AccountListItem]
  'account-updated': [account: Account]
  'account-error': [failure: { id: number; message: string }]
  'usage-loaded': [usage: AccountUsageInfo]
  'priority-error': [message: string]
}>()

const { t } = useI18n()

const cardStatus = computed<AccountCardStatus>(() => deriveAccountCardStatus(props.account))
const privacyMode = computed<string | undefined>(() => {
  const value = props.account.extra?.privacy_mode || props.account.parent_privacy_mode
  return typeof value === 'string' ? value : undefined
})
const subscriptionExpiresAt = computed<string | undefined>(() => {
  const value = props.account.credentials?.subscription_expires_at || props.account.parent_subscription_expires_at
  return typeof value === 'string' ? value : undefined
})
const notice = computed(() => deriveAccountCardNotice(props.account))

const STATUS_META: Record<AccountCardStatus, { labelKey: string; badge: string; dot: string }> = {
  available: {
    labelKey: 'admin.accounts.card.statusAvailable',
    badge: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300',
    dot: 'bg-emerald-500'
  },
  rateLimited: {
    labelKey: 'admin.accounts.card.statusRateLimited',
    badge: 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300',
    dot: 'bg-amber-500'
  },
  error: {
    labelKey: 'admin.accounts.card.statusError',
    badge: 'bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-300',
    dot: 'bg-red-500'
  },
  disabled: {
    labelKey: 'admin.accounts.card.statusDisabled',
    badge: 'bg-slate-100 text-slate-500 dark:bg-dark-700 dark:text-gray-400',
    dot: 'bg-slate-400'
  },
  unscheduled: {
    labelKey: 'admin.accounts.card.statusUnscheduled',
    badge: 'bg-slate-100 text-slate-600 dark:bg-dark-700 dark:text-gray-300',
    dot: 'bg-slate-400'
  },
  unknown: {
    labelKey: 'admin.accounts.card.statusUnknown',
    badge: 'bg-slate-50 text-slate-400 dark:bg-dark-700 dark:text-gray-500',
    dot: 'bg-slate-300'
  }
}
const statusLabel = computed(() => t(STATUS_META[cardStatus.value].labelKey))
const statusBadgeClass = computed(() => STATUS_META[cardStatus.value].badge)
const statusDotClass = computed(() => STATUS_META[cardStatus.value].dot)

const noticeText = computed(() => {
  const n = notice.value
  if (!n) return ''
  if (n.kind === 'error') return n.detail || t('admin.accounts.card.errorFallback')
  const time = n.detail ? formatDateTime(n.detail) : ''
  if (n.kind === 'rateLimited') return t('admin.accounts.card.rateLimitedUntil', { time })
  if (n.kind === 'tempUnschedulable') {
    const reason = props.account.temp_unschedulable_reason
    const base = t('admin.accounts.card.tempUnschedulableUntil', { time })
    return reason ? `${base} · ${reason}` : base
  }
  return t('admin.accounts.card.overloadedUntil', { time })
})

const identityMetaTitle = computed(() => {
  const parts = [props.account.name, `#${props.account.id}`]
  if (props.displayEmail) parts.push(props.displayEmail)
  if (props.account.parent_chatgpt_account_id) parts.push(props.account.parent_chatgpt_account_id)
  return parts.join(' · ')
})

const concurrencyFull = computed(() => {
  const max = props.account.concurrency
  return max > 0 && (props.account.current_concurrency || 0) >= max
})

// 上游错误详情：点击计数打开抽屉；卡片直显最近一条摘要（仅有错误时拉取）。
const errorsDrawerOpen = ref(false)
const latestUpstreamError = ref('')
watch(
  () => props.todayStats?.upstream_errors,
  async (count) => {
    if (!count || count <= 0) {
      latestUpstreamError.value = ''
      return
    }
    try {
      const result = await opsAPI.listUpstreamErrors({
        account_id: props.account.id,
        page: 1,
        page_size: 1,
        start_time: todayStartISO()
      })
      const latest = result.items?.[0]
      latestUpstreamError.value = latest
        ? sanitizeUpstreamErrorText(
            [latest.status_code, latest.model, latest.message].filter(Boolean).join(' · '),
            120
          )
        : ''
    } catch {
      latestUpstreamError.value = ''
    }
  },
  { immediate: true }
)

// AccountStatusIndicator 只在有主徽章表达不了的额外信号时出现：
// 模型级限流、临时不可调度（可点开详情）、配额超限。
const showStatusIndicator = computed(() => {
  const a = props.account
  const now = Date.now()
  if (a.temp_unschedulable_until && new Date(a.temp_unschedulable_until).getTime() > now) return true
  const modelLimits = a.extra?.model_rate_limits
  if (modelLimits && Object.values(modelLimits).some(info => new Date(info.rate_limit_reset_at).getTime() > now)) {
    return true
  }
  const exceeded = (used?: number | null, limit?: number | null) =>
    typeof limit === 'number' && limit > 0 && typeof used === 'number' && used >= limit
  return (
    exceeded(a.quota_used, a.quota_limit) ||
    exceeded(a.quota_daily_used, a.quota_daily_limit) ||
    exceeded(a.quota_weekly_used, a.quota_weekly_limit)
  )
})
</script>
