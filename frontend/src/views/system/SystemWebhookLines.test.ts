import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SystemWebhookLines from './SystemWebhookLines.vue'
import api from '@/lib/axios'
import type { WebhookLine } from '@/types/webhookEvent'

const push = vi.fn()
const toast = { success: vi.fn(), error: vi.fn(), deleted: vi.fn() }

vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), put: vi.fn(), delete: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

const mockedGet = vi.mocked(api.get)
const mockedPut = vi.mocked(api.put)
const mockedDelete = vi.mocked(api.delete)

const configured: WebhookLine = {
  app_id: 'line-1', name: '绘图工坊',
  config: { endpoint_url: 'https://hooks.example.com/a', events: ['SessionOpened', 'PurchaseFulfilled'], enabled: true, updated_at: '2026-10-04T08:00:00Z' },
  last_delivery: { event_type: 'PurchaseFulfilled', at: '2026-10-04T08:05:00Z', status: 'Done', result: '200' },
}
const bare: WebhookLine = { app_id: 'line-2', name: '译文助手', config: null, last_delivery: null }

const mountLines = async () => {
  for (const id of ['page-header-actions', 'page-footer-actions']) {
    const target = document.createElement('div')
    target.id = id
    document.body.appendChild(target)
  }
  const wrapper = mount(SystemWebhookLines, { attachTo: document.body })
  await flushPromises()
  return wrapper
}

describe('SystemWebhookLines', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockedGet.mockResolvedValue({ data: { lines: [structuredClone(configured), structuredClone(bare)], event_types: [] } })
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('lists every line with its endpoint, state and last delivery', async () => {
    const wrapper = await mountLines()

    expect(mockedGet).toHaveBeenCalledWith('system/webhooks')
    const rows = wrapper.findAll('[data-testid="system-webhook-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.get('[data-testid="system-webhook-endpoint"]').text()).toBe('https://hooks.example.com/a')
    expect(rows[0]!.get('[data-testid="system-webhook-state"]').text()).toBe('启用')
    expect(rows[0]!.get('[data-testid="system-webhook-last"]').text()).toContain('订单履约 · 回了 200')
    expect(rows[1]!.text()).toContain('未配置')
    expect(rows[1]!.find('[data-testid="system-webhook-configure"]').exists()).toBe(true)
    expect(document.querySelector('[data-testid="system-webhooks-footer-count"]')?.textContent?.replace(/\s+/g, '')).toBe('已配1/2条线')
  })

  it('opens a line and the delivery log inside the tab', async () => {
    const wrapper = await mountLines()

    await wrapper.findAll('[data-testid="system-webhook-row"]')[1]!.get('[data-testid="system-webhook-configure"]').trigger('click')
    expect(push).toHaveBeenLastCalledWith('/system/settings?tab=webhooks&view=edit&id=line-2')
    await wrapper.get('[data-testid="system-webhook-edit"]').trigger('click')
    expect(push).toHaveBeenLastCalledWith('/system/settings?tab=webhooks&view=edit&id=line-1')
    document.querySelector<HTMLButtonElement>('[data-testid="system-webhooks-deliveries-button"]')?.click()
    expect(push).toHaveBeenLastCalledWith('/system/settings?tab=webhooks&view=deliveries')
  })

  it('switches an endpoint off keeping its address and events', async () => {
    mockedPut.mockResolvedValue({ data: { config: { ...configured.config, enabled: false } } })
    const wrapper = await mountLines()

    await wrapper.get('[data-testid="system-webhook-toggle"]').trigger('click')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('system/webhooks/line-1', {
      endpoint_url: 'https://hooks.example.com/a', events: ['SessionOpened', 'PurchaseFulfilled'], enabled: false,
    })
    expect(wrapper.get('[data-testid="system-webhook-state"]').text()).toBe('停用')
    expect(toast.success).toHaveBeenCalledWith('已停用')
  })

  it('removes an endpoint only after confirming and says what was dropped', async () => {
    mockedDelete.mockResolvedValue({ data: { dropped: 2 } })
    const wrapper = await mountLines()

    await wrapper.get('[data-testid="system-webhook-delete"]').trigger('click')
    expect(mockedDelete).not.toHaveBeenCalled()
    expect(document.body.textContent).toContain('还没投出去的一并作废')
    Array.from(document.body.querySelectorAll('button')).find(button => button.textContent?.trim() === '确认删除')?.click()
    await flushPromises()

    expect(mockedDelete).toHaveBeenCalledWith('system/webhooks/line-1')
    expect(toast.deleted).toHaveBeenCalledWith('已删除，作废了 2 条待投递')
    expect(wrapper.findAll('[data-testid="system-webhook-configure"]')).toHaveLength(2)
  })

  it('shows a retryable error', async () => {
    mockedGet.mockRejectedValueOnce({ response: { data: { error: '读取失败' } } })
    const wrapper = await mountLines()
    expect(wrapper.text()).toContain('网络钩子暂时不可用')
    expect(wrapper.text()).toContain('读取失败')
  })
})
