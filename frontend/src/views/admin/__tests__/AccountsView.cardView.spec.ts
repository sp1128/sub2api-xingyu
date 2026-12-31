import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'

import AccountsView from '../AccountsView.vue'

const { listAccounts, getById, getBatchTodayStats, getAllProxies, getAllGroups } = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  getById: vi.fn(),
  getBatchTodayStats: vi.fn(),
  getAllProxies: vi.fn(),
  getAllGroups: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      list: listAccounts,
      getById,
      listWithEtag: vi.fn().mockResolvedValue({ notModified: true, etag: 'e', data: null }),
      getBatchTodayStats,
      getBatchUsage: vi.fn().mockResolvedValue({ usage: {} }),
      getUpstreamBillingProbeSettings: vi.fn().mockResolvedValue({ enabled: false }),
      delete: vi.fn(),
      toggleSchedulable: vi.fn(),
      setSchedulable: vi.fn(),
      refreshCredentials: vi.fn(),
      previewUpstreamGroup: vi.fn(),
      update: vi.fn()
    },
    proxies: { getAllWithCount: getAllProxies },
    groups: { getAll: getAllGroups }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError: vi.fn(), showWarning: vi.fn(), showSuccess: vi.fn(), showInfo: vi.fn() })
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ token: 'test-token', isSimpleMode: false })
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const DataTableStub = defineComponent({
  props: { data: { type: Array, default: () => [] } },
  template: '<div data-test="data-table"><div v-for="row in data" :key="row.id">{{ row.name }}</div></div>'
})

const listRow = {
  id: 42,
  name: 'PLUS-01',
  platform: 'openai',
  type: 'oauth',
  status: 'active',
  schedulable: true,
  concurrency: 5,
  current_concurrency: 1,
  priority: 1,
  group_ids: [7],
  extra: {},
  credentials: { plan_type: 'plus' },
  error_message: null,
  last_used_at: null,
  rate_limit_reset_at: null,
  overload_until: null,
  temp_unschedulable_until: null,
  temp_unschedulable_reason: null
}

function mountView() {
  return mount(AccountsView, {
    attachTo: document.body,
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        TablePageLayout: { template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>' },
        DataTable: DataTableStub,
        AccountTableActions: { template: '<div><slot name="after" /></div>' },
        AccountTableFilters: true,
        AccountBulkActionsBar: true,
        Pagination: true,
        ConfirmDialog: true,
        AccountActionMenu: true,
        ImportDataModal: true,
        ReAuthAccountModal: true,
        AccountTestModal: true,
        AccountStatsModal: true,
        ScheduledTestsPanel: true,
        SyncFromCrsModal: true,
        TempUnschedStatusModal: true,
        ErrorPassthroughRulesModal: true,
        TLSFingerprintProfilesModal: true,
        CreateAccountModal: true,
        EditAccountModal: true,
        BulkEditAccountModal: true,
        PlatformTypeBadge: true,
        AccountCapacityCell: true,
        AccountStatusIndicator: true,
        AccountTodayStatsCell: true,
        AccountGroupsCell: { props: ['groups'], template: '<span>{{ groups.map(g => g.name).join(",") }}</span>' },
        AccountUsageCell: { props: { wide: Boolean }, template: '<div data-test="usage-cell" :data-wide="String(wide)" />' },
        AccountPriorityCell: { props: ['account'], template: '<span>{{ account.priority }}</span>' },
        UpstreamBillingRateCell: true,
        HelpTooltip: true,
        Icon: true,
        Teleport: true
      }
    }
  })
}

describe('admin AccountsView card view', () => {
  beforeEach(() => {
    localStorage.clear()
    document.body.innerHTML = ''
    listAccounts.mockReset().mockResolvedValue({ items: [listRow], total: 1, page: 1, page_size: 20, pages: 1 })
    getById.mockReset().mockResolvedValue(listRow)
    getBatchTodayStats.mockReset().mockResolvedValue({
      stats: { '42': { requests: 10, tokens: 100, cost: 1.5, standard_cost: 1.5, user_cost: 0.15 } }
    })
    getAllProxies.mockReset().mockResolvedValue([])
    getAllGroups.mockReset().mockResolvedValue([{ id: 7, name: 'codex', platform: 'openai' }])
  })

  it('defaults to card view with wide usage cell and today stats', async () => {
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.find('[data-testid="account-card-list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-card"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="data-table"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="usage-cell"]').attributes('data-wide')).toBe('true')
    expect(wrapper.get('[data-testid="account-card-today-cost"]').text()).toContain('1.50')
    expect(getBatchTodayStats).toHaveBeenCalledWith([42])
    wrapper.unmount()
  })

  it('fetches today stats in card view even when table columns are hidden', async () => {
    localStorage.setItem('account-hidden-columns', JSON.stringify(['today_stats', 'usage']))
    localStorage.setItem('account-hidden-columns-version', 'compact-columns-v2')
    const wrapper = mountView()
    await flushPromises()
    expect(getBatchTodayStats).toHaveBeenCalledWith([42])
    wrapper.unmount()
  })

  it('switches to table view and remembers the choice', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('[data-testid="account-view-table"]').trigger('click')
    await flushPromises()
    expect(localStorage.getItem('account-list-view')).toBe('table')
    expect(wrapper.find('[data-test="data-table"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-card-list"]').exists()).toBe(false)
    wrapper.unmount()

    const remounted = mountView()
    await flushPromises()
    expect(remounted.find('[data-test="data-table"]').exists()).toBe(true)
    remounted.unmount()
  })

  it('card sort dropdown reuses server-side sorting', async () => {
    const wrapper = mountView()
    await flushPromises()
    listAccounts.mockClear()
    await wrapper.get('[data-testid="account-card-sort"]').setValue('priority:asc')
    await flushPromises()
    expect(listAccounts).toHaveBeenCalled()
    const lastCall = listAccounts.mock.calls.at(-1)?.[2] as Record<string, unknown>
    expect(lastCall).toMatchObject({ sort_by: 'priority', sort_order: 'asc' })
    wrapper.unmount()
  })
})
