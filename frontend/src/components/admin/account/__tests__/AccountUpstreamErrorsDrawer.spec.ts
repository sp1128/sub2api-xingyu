import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import AccountUpstreamErrorsDrawer from '../AccountUpstreamErrorsDrawer.vue'
import { sanitizeUpstreamErrorText } from '../upstreamErrorText'

const listUpstreamErrors = vi.fn()
vi.mock('@/api/admin/ops', () => ({
  opsAPI: { listUpstreamErrors: (...args: unknown[]) => listUpstreamErrors(...args) }
}))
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

const errorItem = {
  id: 1,
  created_at: '2026-12-31T21:40:00+08:00',
  phase: 'upstream',
  status_code: 401,
  model: 'gpt-6.3-astra',
  message: 'Token revoked Bearer abcdef123456 sk-secretvalue123',
  request_id: 'req-123'
}

describe('AccountUpstreamErrorsDrawer', () => {
  beforeEach(() => listUpstreamErrors.mockReset())

  it('loads latest 20 errors for the account and sanitizes messages', async () => {
    listUpstreamErrors.mockResolvedValue({ items: [errorItem], total: 1 })
    const wrapper = mount(AccountUpstreamErrorsDrawer, {
      props: { open: true, accountId: 5, accountName: 'tykes' },
      attachTo: document.body
    })
    await flushPromises()
    expect(listUpstreamErrors).toHaveBeenCalledWith(
      expect.objectContaining({ account_id: 5, page: 1, page_size: 20 })
    )
    const item = document.body.querySelector('[data-testid="upstream-error-item"]')
    expect(item?.textContent).toContain('401')
    expect(item?.textContent).toContain('gpt-6.3-astra')
    expect(item?.textContent).toContain('req-123')
    expect(item?.textContent).not.toContain('abcdef123456')
    expect(item?.textContent).not.toContain('secretvalue123')
    wrapper.unmount()
  })

  it('shows empty state and reloads on refresh', async () => {
    listUpstreamErrors.mockResolvedValue({ items: [], total: 0 })
    const wrapper = mount(AccountUpstreamErrorsDrawer, {
      props: { open: true, accountId: 5, accountName: 'tykes' },
      attachTo: document.body
    })
    await flushPromises()
    expect(document.body.querySelector('[data-testid="upstream-errors-empty"]')).toBeTruthy()
    ;(document.body.querySelector('[data-testid="upstream-errors-refresh"]') as HTMLElement).click()
    await flushPromises()
    expect(listUpstreamErrors).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
})

describe('sanitizeUpstreamErrorText', () => {
  it('redacts keys and truncates', () => {
    expect(sanitizeUpstreamErrorText('api_key=abc123 failed')).not.toContain('abc123')
    expect(sanitizeUpstreamErrorText('x'.repeat(400), 10)).toHaveLength(11)
    expect(sanitizeUpstreamErrorText(null)).toBe('')
  })
})
