import type { AxiosRequestConfig } from 'axios'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SystemWebhookDeliveries from './SystemWebhookDeliveries.vue'
import api from '@/lib/axios'
import type { WebhookDelivery } from '@/types/webhookEvent'

const push = vi.fn()
const toast = { success: vi.fn(), error: vi.fn(), deleted: vi.fn() }

vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)

const dead: WebhookDelivery = {
  event_id: 'evt_dead', app_id: 'line-1', event_type: 'PurchaseFulfilled', status: 'Dead', attempts: 8,
  last_attempt_at: '2026-10-04T08:00:00Z', last_result: '连不上对方', created_at: '2026-10-03T08:00:00Z',
}
const done: WebhookDelivery = { ...dead, event_id: 'evt_done', status: 'Done', attempts: 1, last_result: '200', event_type: 'SessionOpened' }

function answer(next = '') {
  mockedGet.mockImplementation((url: string, config?: AxiosRequestConfig) => {
    if (url === 'system/webhook-deliveries' && config?.params?.cursor) {
      return Promise.resolve({ data: { items: [{ ...done, event_id: 'evt_older_1' }, { ...done, event_id: 'evt_older_2' }], next_cursor: '' } })
    }
    if (url === 'system/webhooks') return Promise.resolve({ data: { lines: [{ app_id: 'line-1', name: '绘图工坊', config: null, last_delivery: null }], event_types: [] } })
    if (url === 'system/webhook-deliveries') return Promise.resolve({ data: { items: [structuredClone(dead), structuredClone(done)], next_cursor: next } })
    return Promise.resolve({ data: { ...dead, payload: '{"DisplayCode":"7KQ2M9XA","SchemaVer":"1"}' } })
  })
}

const mountLog = async () => {
  const footer = document.createElement('div')
  footer.id = 'page-footer-actions'
  document.body.appendChild(footer)
  const wrapper = mount(SystemWebhookDeliveries, { attachTo: document.body })
  await flushPromises()
  return wrapper
}

describe('SystemWebhookDeliveries', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    answer()
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('lists the events with their line, state and last result', async () => {
    const wrapper = await mountLog()

    expect(mockedGet).toHaveBeenCalledWith('system/webhook-deliveries', { params: { app_id: undefined, event_type: undefined, status: undefined, q: undefined, cursor: undefined } })
    const rows = wrapper.findAll('[data-testid="system-webhook-delivery-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.get('[data-testid="system-webhook-delivery-event"]').text()).toBe('订单履约')
    expect(rows[0]!.get('[data-testid="system-webhook-delivery-meta"]').text()).toContain('绘图工坊')
    expect(rows[0]!.get('[data-testid="system-webhook-delivery-status"]').text()).toBe('已死信')
    expect(rows[0]!.get('[data-testid="system-webhook-delivery-when"]').text()).toBe('投了 8 次')
    expect(rows[1]!.find('[data-testid="system-webhook-delivery-redeliver"]').exists()).toBe(false)
  })

  it('opens an event with its payload and puts a dead one back after confirming', async () => {
    mockedPost.mockResolvedValue({ data: { ...dead, status: 'Pending', attempts: 0 } })
    const wrapper = await mountLog()

    await wrapper.findAll('[data-testid="system-webhook-delivery-row"]')[0]!.trigger('click')
    await flushPromises()
    expect(mockedGet).toHaveBeenCalledWith('system/webhook-deliveries/evt_dead')
    expect(document.querySelector('[data-testid="system-webhook-delivery-payload"]')?.textContent).toContain('"DisplayCode": "7KQ2M9XA"')

    await wrapper.get('[data-testid="system-webhook-delivery-redeliver"]').trigger('click')
    expect(mockedPost).not.toHaveBeenCalled()
    Array.from(document.body.querySelectorAll('button')).find(button => button.textContent?.trim() === '重投')?.click()
    await flushPromises()
    expect(mockedPost).toHaveBeenCalledWith('system/webhook-deliveries/evt_dead/redeliver')
    expect(wrapper.findAll('[data-testid="system-webhook-delivery-status"]')[0]!.text()).toBe('待投递')
  })

  it('loads the next page from the cursor', async () => {
    answer('2026-10-03T08:00:00Z|evt_done')
    const wrapper = await mountLog()

    expect(document.querySelector('[data-testid="system-webhook-deliveries-count"]')?.textContent).toContain('还有更多')
    await wrapper.get('[data-testid="system-webhook-deliveries-more"]').trigger('click')
    await flushPromises()
    expect(mockedGet).toHaveBeenLastCalledWith('system/webhook-deliveries', { params: expect.objectContaining({ cursor: '2026-10-03T08:00:00Z|evt_done' }) })
    expect(wrapper.findAll('[data-testid="system-webhook-delivery-row"]')).toHaveLength(4)
  })
})
