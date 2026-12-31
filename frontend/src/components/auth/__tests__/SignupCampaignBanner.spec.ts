import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import SignupCampaignBanner from '../SignupCampaignBanner.vue'

const getSignupCampaign = vi.hoisted(() => vi.fn())
vi.mock('@/api/campaigns', () => ({ getSignupCampaign }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => `${key} ${JSON.stringify(params ?? {})}` })
}))

const campaign = {
  name: '活动',
  bonus_amount: 5,
  remaining: 12,
  ends_at: '2027-01-15T00:00:00Z',
  banner_text: '每人一次',
  email_domains: ['qq.com', 'yahoo.co.jp']
}

const render = async (email = '') => {
  const wrapper = mount(SignupCampaignBanner, { props: { email } })
  await flushPromises()
  return wrapper
}

describe('SignupCampaignBanner', () => {
  beforeEach(() => {
    getSignupCampaign.mockReset()
  })

  it('显示金额、名额和补充说明', async () => {
    getSignupCampaign.mockResolvedValue(campaign)
    const text = (await render()).text()
    expect(text).toContain('"amount":"5"')
    expect(text).toContain('"count":12')
    expect(text).toContain('每人一次')
  })

  it.each([
    ['没有活动', () => getSignupCampaign.mockResolvedValue(null)],
    ['接口失败', () => getSignupCampaign.mockRejectedValue(new Error('down'))]
  ])('%s时不显示', async (_name, setup) => {
    vi.spyOn(console, 'warn').mockImplementation(() => {})
    setup()
    expect((await render()).find('[data-testid="signup-campaign-banner"]').exists()).toBe(false)
  })

  it.each([
    ['a@tempmail.dev', true],
    ['a@QQ.com', false],
    ['a@yahoo.co', false],
    ['a@temp', false],
    ['', false]
  ])('邮箱 %s 是否提示不参与：%s', async (email, shown) => {
    getSignupCampaign.mockResolvedValue(campaign)
    expect((await render(email)).find('[data-testid="signup-campaign-ineligible"]').exists()).toBe(shown)
  })
})
