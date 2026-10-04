import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SystemWebhookForm from './SystemWebhookForm.vue'
import api from '@/lib/axios'
import type { WebhookLine } from '@/types/webhookEvent'

const push = vi.fn()
const toast = { success: vi.fn(), error: vi.fn(), deleted: vi.fn() }

vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), put: vi.fn(), post: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

const mockedGet = vi.mocked(api.get)
const mockedPut = vi.mocked(api.put)
const mockedPost = vi.mocked(api.post)

const bare: WebhookLine = { app_id: 'line-1', name: '绘图工坊', config: null, last_delivery: null }
const configured: WebhookLine = {
  ...bare,
  config: { endpoint_url: 'https://hooks.example.com/a', events: ['PurchaseFulfilled'], enabled: true, updated_at: '2026-10-04T08:00:00Z' },
}

const mountForm = async (line: WebhookLine) => {
  mockedGet.mockResolvedValue({ data: { lines: [structuredClone(line)], event_types: [] } })
  const footer = document.createElement('div')
  footer.id = 'page-footer-actions'
  document.body.appendChild(footer)
  const wrapper = mount(SystemWebhookForm, { props: { appId: 'line-1' }, attachTo: document.body })
  await flushPromises()
  return wrapper
}

const saveButton = () => document.querySelector<HTMLButtonElement>('[data-testid="system-webhook-form-save"]')!

describe('SystemWebhookForm', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('makes an endpoint and shows its secret once', async () => {
    mockedPut.mockResolvedValue({
      data: { config: { endpoint_url: 'https://hooks.example.com/hexlm', events: ['SessionOpened', 'PurchaseFulfilled'], enabled: true, updated_at: '' }, signing_secret: 'a'.repeat(64) },
    })
    const wrapper = await mountForm(bare)

    expect(wrapper.get('[data-testid="system-webhook-form-line"]').text()).toBe('绘图工坊')
    expect(wrapper.find('[data-testid="system-webhook-form-secret"]').exists()).toBe(false)
    expect(saveButton().disabled).toBe(true)
    await wrapper.get('[data-testid="system-webhook-form-endpoint"]').setValue('http://hooks.example.com/hexlm')
    expect(wrapper.get('[data-testid="system-webhook-form-endpoint-error"]').text()).toBe('只收 https 地址')
    await wrapper.get('[data-testid="system-webhook-form-endpoint"]').setValue('https://hooks.example.com/hexlm')
    // Ticked out of order, the events go in the catalog's order.
    await wrapper.get('[data-testid="system-webhook-form-event-PurchaseFulfilled"] input').setValue(true)
    await wrapper.get('[data-testid="system-webhook-form-event-SessionOpened"] input').setValue(true)
    expect(saveButton().textContent?.trim()).toBe('保存并生成密钥')
    saveButton().click()
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('system/webhooks/line-1', {
      endpoint_url: 'https://hooks.example.com/hexlm', events: ['SessionOpened', 'PurchaseFulfilled'], enabled: true,
    })
    expect(document.querySelector('[data-testid="enterprise-secret-value"]')?.textContent).toBe('a'.repeat(64))
    expect(wrapper.find('[data-testid="system-webhook-form-secret"]').exists()).toBe(true)
  })

  it('replaces the secret only after confirming and sends a test event', async () => {
    mockedPost.mockImplementation((url: string) => url.endsWith('/secret')
      ? Promise.resolve({ data: { signing_secret: 'b'.repeat(64) } })
      : Promise.resolve({ data: { event_id: 'test-1', status_code: 502, elapsed_ms: 40, error: '对方回了 502' } }))
    const wrapper = await mountForm(configured)

    expect(wrapper.get('[data-testid="system-webhook-form-endpoint"]').element).toHaveProperty('value', 'https://hooks.example.com/a')
    expect(saveButton().textContent?.trim()).toBe('保存')
    await wrapper.get('[data-testid="system-webhook-form-rotate"]').trigger('click')
    expect(mockedPost).not.toHaveBeenCalled()
    Array.from(document.body.querySelectorAll('button')).find(button => button.textContent?.trim() === '重置')?.click()
    await flushPromises()
    expect(mockedPost).toHaveBeenCalledWith('system/webhooks/line-1/secret')
    expect(document.querySelector('[data-testid="enterprise-secret-value"]')?.textContent).toBe('b'.repeat(64))

    await wrapper.get('[data-testid="system-webhook-form-test"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenCalledWith('system/webhooks/line-1/test', { event_type: 'PurchaseFulfilled' })
    expect(wrapper.get('[data-testid="system-webhook-form-test-result"]').text()).toBe('对方回了 502（40 毫秒）')
  })

  it('goes back to the list and says when the line is not the owner\'s', async () => {
    mockedGet.mockResolvedValue({ data: { lines: [], event_types: [] } })
    const footer = document.createElement('div')
    footer.id = 'page-footer-actions'
    document.body.appendChild(footer)
    const wrapper = mount(SystemWebhookForm, { props: { appId: 'line-9' }, attachTo: document.body })
    await flushPromises()
    expect(wrapper.text()).toContain('这条软件线不存在，或不归你管')
    Array.from(document.body.querySelectorAll('button')).find(button => button.textContent?.trim() === '返回列表')?.click()
    expect(push).toHaveBeenCalledWith('/system/settings?tab=webhooks')
  })
})
