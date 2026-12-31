import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import CampaignsView from '../CampaignsView.vue'
import CampaignFormDialog from '@/components/admin/campaign/CampaignFormDialog.vue'

const api = vi.hoisted(() => ({
  list: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
  setStatus: vi.fn(),
  delete: vi.fn()
}))
const showError = vi.hoisted(() => vi.fn())

vi.mock('@/api/admin', () => ({ adminAPI: { campaigns: api } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key })
}))

const campaign = (overrides = {}) => ({
  id: 7,
  name: '注册送 5 美元',
  type: 'signup_bonus',
  status: 'draft',
  phase: 'draft',
  starts_at: null,
  ends_at: '2027-01-15T00:00:00Z',
  bonus_amount: 5,
  max_grants: 200,
  granted_count: 0,
  granted_amount: 0,
  rules: {
    signup_sources: ['email'],
    max_grants_per_ip: 2,
    email_domains: ['qq.com'],
    show_banner: true,
    banner_text: ''
  },
  created_at: '2027-01-01T00:00:00Z',
  updated_at: '2027-01-01T00:00:00Z',
  ...overrides
})

const passthrough = { template: '<div><slot name="filters" /><slot name="table" /><slot /></div>' }
const dataTable = {
  props: ['data'],
  template: '<div><div v-for="row in data" :key="row.id"><slot name="cell-actions" :row="row" /></div></div>'
}
const confirmDialog = {
  props: ['show', 'message'],
  emits: ['confirm'],
  template: '<button v-if="show" data-testid="confirm" @click="$emit(\'confirm\')">{{ message }}</button>'
}
const baseDialog = { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' }

const render = async (items: unknown[]) => {
  api.list.mockResolvedValue({ items, total: items.length })
  const wrapper = mount(CampaignsView, {
    global: {
      stubs: {
        AppLayout: passthrough,
        TablePageLayout: passthrough,
        DataTable: dataTable,
        ConfirmDialog: confirmDialog,
        BaseDialog: baseDialog,
        CampaignGrantsDialog: true,
        Pagination: true,
        Select: true
      }
    }
  })
  await flushPromises()
  return wrapper
}

describe('CampaignsView', () => {
  beforeEach(() => {
    Object.values(api).forEach((fn) => fn.mockReset())
    showError.mockReset()
  })

  it.each([
    ['draft', 'draft', ['active']],
    ['active', 'running', ['paused', 'ended']],
    ['active', 'ended', ['ended']],
    ['paused', 'paused', ['active', 'ended']],
    ['ended', 'ended', []]
  ])('状态 %s（阶段 %s）只提供允许的操作', async (status, phase, expected) => {
    const wrapper = await render([campaign({ status, phase })])
    const shown = ['active', 'paused', 'ended'].filter((s) => wrapper.find(`[data-testid="campaign-${s}"]`).exists())
    expect(shown).toEqual(expected)
  })

  it('开始活动需要确认', async () => {
    api.setStatus.mockResolvedValue(campaign({ status: 'active' }))
    const wrapper = await render([campaign()])
    await wrapper.find('[data-testid="campaign-active"]').trigger('click')
    expect(api.setStatus).not.toHaveBeenCalled()
    await wrapper.find('[data-testid="confirm"]').trigger('click')
    await flushPromises()
    expect(api.setStatus).toHaveBeenCalledWith(7, 'active')
    expect(api.list).toHaveBeenCalledTimes(2)
  })

  it('新建时按填写内容提交，邮箱域名支持多种分隔符', async () => {
    api.create.mockResolvedValue(campaign())
    const wrapper = await render([])
    await wrapper.find('[data-testid="campaign-create"]').trigger('click')
    await wrapper.find('#campaign-start').setValue('2027-01-01T08:00')
    await wrapper.find('#campaign-end').setValue('2027-01-15T08:00')
    await wrapper.find('#campaign-domains').setValue('qq.com，gmail.com\n163.com, ')
    await wrapper.find('#campaign-form').trigger('submit')
    await flushPromises()
    const payload = api.create.mock.calls[0][0]
    expect(payload).toMatchObject({ type: 'signup_bonus', bonus_amount: 5, max_grants: 200 })
    expect(payload.starts_at).toBe(new Date(2027, 0, 1, 8, 0).toISOString())
    expect(payload.rules.signup_sources).toEqual(['email', 'xingyu-store'])
    expect(payload.rules.email_domains).toEqual(['qq.com', 'gmail.com', '163.com'])
  })

  it('结束时间早于开始时间时不提交', async () => {
    const wrapper = await render([])
    await wrapper.find('[data-testid="campaign-create"]').trigger('click')
    await wrapper.find('#campaign-start').setValue('2027-01-15T08:00')
    await wrapper.find('#campaign-end').setValue('2027-01-01T08:00')
    await wrapper.findComponent(CampaignFormDialog).find('#campaign-form').trigger('submit')
    await flushPromises()
    expect(api.create).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('admin.campaigns.form.invalidRange')
  })
})
