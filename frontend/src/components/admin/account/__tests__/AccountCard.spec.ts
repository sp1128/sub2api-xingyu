import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import AccountCard from '../AccountCard.vue'
import { deriveAccountCardNotice, deriveAccountCardStatus } from '../accountCardStatus'
import type { AccountListItem, AdminGroup, WindowStats } from '@/types'

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key}|${Object.values(params).join('|')}` : key
    })
  }
})

const future = (ms: number) => new Date(Date.now() + ms).toISOString()
const past = (ms: number) => new Date(Date.now() - ms).toISOString()

const makeAccount = (overrides: Partial<AccountListItem> = {}): AccountListItem =>
  ({
    id: 11,
    name: 'PLUS-01',
    platform: 'openai',
    type: 'oauth',
    credentials: { plan_type: 'plus' },
    extra: {},
    proxy_id: null,
    concurrency: 5,
    current_concurrency: 2,
    priority: 1,
    status: 'active',
    error_message: null,
    last_used_at: past(2 * 60_000),
    expires_at: null,
    auto_pause_on_expired: false,
    created_at: past(86_400_000),
    updated_at: past(60_000),
    group_ids: [1, 2],
    schedulable: true,
    rate_limited_at: null,
    rate_limit_reset_at: null,
    overload_until: null,
    temp_unschedulable_until: null,
    temp_unschedulable_reason: null,
    session_window_start: null,
    session_window_end: null,
    session_window_status: null,
    ...overrides
  }) as AccountListItem

const groups = [
  { id: 1, name: '默认组', platform: 'openai' },
  { id: 2, name: 'VIP组', platform: 'openai' }
] as unknown as AdminGroup[]

const todayStats: WindowStats = {
  requests: 1028,
  tokens: 123456,
  cost: 6.82,
  standard_cost: 6.82,
  user_cost: 0.68
}

const UsageStub = defineComponent({
  name: 'AccountUsageCell',
  props: { wide: Boolean, account: Object },
  setup: (props) => () => h('div', { 'data-test': 'usage-cell', 'data-wide': String(props.wide) })
})
const GroupsStub = defineComponent({
  name: 'AccountGroupsCell',
  props: { groups: Array, maxDisplay: Number },
  setup: (props) => () =>
    h('span', { 'data-test': 'groups-cell' }, (props.groups as AdminGroup[]).map(g => g.name).join(','))
})

const mountCard = (account = makeAccount(), extraProps: Record<string, unknown> = {}) =>
  mount(AccountCard, {
    props: { account, groups, todayStats, planType: 'plus', ...extraProps },
    global: {
      stubs: {
        AccountUsageCell: UsageStub,
        AccountGroupsCell: GroupsStub,
        AccountPriorityCell: { props: ['account'], template: '<span data-test="priority">{{ account.priority }}</span>' },
        AccountStatusIndicator: { template: '<span data-test="status-indicator" />' },
        PlatformTypeBadge: { props: ['platform', 'type'], template: '<span data-test="platform">{{ platform }}/{{ type }}</span>' },
        Icon: true
      }
    }
  })

describe('deriveAccountCardStatus', () => {
  it('可用：active + 参与调度 + 无限流', () => {
    expect(deriveAccountCardStatus(makeAccount())).toBe('available')
  })

  it('未调度：健康但关闭调度，与停用区分', () => {
    expect(deriveAccountCardStatus(makeAccount({ schedulable: false }))).toBe('unscheduled')
  })

  it('停用优先于未调度/限流', () => {
    expect(
      deriveAccountCardStatus(
        makeAccount({ status: 'inactive', schedulable: false, rate_limit_reset_at: future(60_000) })
      )
    ).toBe('disabled')
  })

  it('异常优先于限流', () => {
    expect(
      deriveAccountCardStatus(
        makeAccount({ status: 'error', error_message: '401', rate_limit_reset_at: future(60_000) })
      )
    ).toBe('error')
  })

  it('限流：rate_limit / temp_unschedulable / overload 任一未到期', () => {
    expect(deriveAccountCardStatus(makeAccount({ rate_limit_reset_at: future(60_000) }))).toBe('rateLimited')
    expect(deriveAccountCardStatus(makeAccount({ temp_unschedulable_until: future(60_000) }))).toBe('rateLimited')
    expect(deriveAccountCardStatus(makeAccount({ overload_until: future(60_000) }))).toBe('rateLimited')
    // 限流但调度开关开启：仍显示限流，不改调度配置
    expect(
      deriveAccountCardStatus(makeAccount({ rate_limit_reset_at: future(60_000), schedulable: true }))
    ).toBe('rateLimited')
  })

  it('限流已到期恢复可用；未知状态兜底 unknown', () => {
    expect(deriveAccountCardStatus(makeAccount({ rate_limit_reset_at: past(60_000) }))).toBe('available')
    expect(
      deriveAccountCardStatus(makeAccount({ status: 'weird' as AccountListItem['status'] }))
    ).toBe('unknown')
  })
})

describe('deriveAccountCardNotice', () => {
  it('正常/停用账号无提示条', () => {
    expect(deriveAccountCardNotice(makeAccount())).toBeNull()
    expect(deriveAccountCardNotice(makeAccount({ status: 'inactive' }))).toBeNull()
  })

  it('异常带原始错误信息，限流带恢复时间', () => {
    expect(
      deriveAccountCardNotice(makeAccount({ status: 'error', error_message: 'HTTP 401' }))
    ).toEqual({ kind: 'error', detail: 'HTTP 401' })
    const reset = future(42 * 60_000)
    expect(deriveAccountCardNotice(makeAccount({ rate_limit_reset_at: reset }))).toEqual({
      kind: 'rateLimited',
      detail: reset
    })
  })
})

describe('AccountCard', () => {
  it('渲染关键信息：名称/状态/平台/分组/并发/今日请求与成本，用量走 wide', () => {
    const wrapper = mountCard()
    expect(wrapper.get('[data-testid="account-card"]').attributes('data-status')).toBe('available')
    expect(wrapper.text()).toContain('PLUS-01')
    expect(wrapper.get('[data-testid="account-card-status"]').text()).toContain(
      'admin.accounts.card.statusAvailable'
    )
    expect(wrapper.get('[data-test="platform"]').text()).toBe('openai/oauth')
    expect(wrapper.get('[data-test="groups-cell"]').text()).toBe('默认组,VIP组')
    expect(wrapper.get('[data-testid="account-card-concurrency"]').text()).toContain('2|5')
    expect(wrapper.get('[data-testid="account-card-today-requests"]').text()).toContain('1,028')
    expect(wrapper.get('[data-testid="account-card-today-cost"]').text()).toContain('6.82')
    expect(wrapper.get('[data-test="usage-cell"]').attributes('data-wide')).toBe('true')
    expect(wrapper.find('[data-testid="account-card-notice"]').exists()).toBe(false)
    // 正常账号不重复渲染 AccountStatusIndicator
    expect(wrapper.find('[data-test="status-indicator"]').exists()).toBe(false)
  })

  it('异常账号底部红条直接显示错误原因', () => {
    const wrapper = mountCard(makeAccount({ status: 'error', error_message: 'HTTP 401 token expired' }))
    const notice = wrapper.get('[data-testid="account-card-notice"]')
    expect(notice.attributes('data-notice-kind')).toBe('error')
    expect(notice.text()).toContain('HTTP 401 token expired')
    expect(wrapper.get('[data-testid="account-card-status"]').text()).toContain(
      'admin.accounts.card.statusError'
    )
  })

  it('限流账号显示限流徽章与恢复提示，调度开关保持开启', () => {
    const wrapper = mountCard(makeAccount({ rate_limit_reset_at: future(42 * 60_000) }))
    expect(wrapper.get('[data-testid="account-card"]').attributes('data-status')).toBe('rateLimited')
    expect(wrapper.get('[data-testid="account-card-notice"]').attributes('data-notice-kind')).toBe('rateLimited')
    expect(wrapper.get('[data-testid="account-card-schedulable"]').attributes('aria-checked')).toBe('true')
  })

  it('无分组显示虚线绑定按钮；今日无数据显 —', () => {
    const wrapper = mountCard(makeAccount({ group_ids: [] }), { groups: [], todayStats: null })
    expect(wrapper.find('[data-testid="account-card-bind-groups-empty"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('—')
  })

  it('操作 emit：测活/编辑/绑组/删除/调度/更多/选择', async () => {
    const account = makeAccount()
    const wrapper = mountCard(account)
    await wrapper.get('[data-testid="account-card-test"]').trigger('click')
    await wrapper.get('[data-testid="account-card-edit"]').trigger('click')
    await wrapper.get('[data-testid="account-card-bind-groups"]').trigger('click')
    await wrapper.get('[data-testid="account-card-delete"]').trigger('click')
    await wrapper.get('[data-testid="account-card-schedulable"]').trigger('click')
    await wrapper.get('[data-testid="account-card-more"]').trigger('click')
    await wrapper.get('[data-testid="account-card-select"]').setValue(true)

    expect(wrapper.emitted('test')?.[0]?.[0]).toMatchObject({ id: 11 })
    expect(wrapper.emitted('edit')?.[0]?.[0]).toMatchObject({ id: 11 })
    expect(wrapper.emitted('bind-groups')?.[0]?.[0]).toMatchObject({ id: 11 })
    expect(wrapper.emitted('delete')?.[0]?.[0]).toMatchObject({ id: 11 })
    expect(wrapper.emitted('toggle-schedulable')?.[0]?.[0]).toMatchObject({ id: 11 })
    expect(wrapper.emitted('open-menu')?.[0]?.[0]).toMatchObject({ id: 11 })
    expect(wrapper.emitted('toggle-select')?.[0]?.[0]).toMatchObject({ id: 11 })
  })

  it('点击分组标签打开绑组；并发满载变橙', async () => {
    const wrapper = mountCard(makeAccount({ current_concurrency: 5, concurrency: 5 }))
    await wrapper.get('[data-testid="account-card-groups"]').trigger('click')
    expect(wrapper.emitted('bind-groups')).toHaveLength(1)
    expect(wrapper.get('[data-testid="account-card-concurrency"]').classes()).toContain('text-orange-600')
  })
})
