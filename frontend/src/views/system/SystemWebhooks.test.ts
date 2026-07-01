import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SystemWebhooks from './SystemWebhooks.vue'
import api from '@/lib/axios'

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn()
  }
}))

const mockedApiGet = vi.mocked(api.get)

function mockWebhookResponses() {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/system/webhooks') {
      return Promise.resolve({
        data: {
          total: 2,
          items: [
            {
              channel_id: 'api-dingtalk',
              name: 'API 运维群',
              provider: 'dingtalk',
              enabled: true,
              status: 'active',
              min_level: 'warning',
              event_types: '["payment.failed"]',
              config: '{"webhook_url":"https://****"}',
              updated_at: '2026-07-01T12:00:00Z'
            },
            {
              channel_id: 'api-bark',
              name: 'API 移动提醒',
              provider: 'bark',
              enabled: true,
              status: 'active',
              min_level: 'critical',
              event_types: '["system.alert"]',
              config: '{"server_url":"https://****","device_key":"de****ey"}',
              updated_at: '2026-07-01T12:05:00Z'
            }
          ]
        }
      })
    }
    if (url === '/system/webhook-deliveries') {
      return Promise.resolve({
        data: {
          total: 1,
          items: [
            {
              delivery_id: 'del-api-1',
              channel_id: 'api-dingtalk',
              event_type: 'payment.failed',
              level: 'critical',
              status: 'success',
              attempts: 1,
              created_at: '2026-07-01T12:06:00Z'
            }
          ]
        }
      })
    }
    return Promise.resolve({ data: {} })
  })
}

describe('SystemWebhooks', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockWebhookResponses()
  })

  it('loads webhook channels and delivery logs from the API', async () => {
    const wrapper = mount(SystemWebhooks)
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/system/webhooks')
    expect(mockedApiGet).toHaveBeenCalledWith('/system/webhook-deliveries')

    expect(wrapper.text()).toContain('网络钩子')
    expect(wrapper.text()).toContain('统一管理系统级外部通知')
    expect(wrapper.text()).toContain('钉钉')
    expect(wrapper.text()).toContain('API 运维群')
    expect(wrapper.text()).toContain('API 移动提醒')
    expect(wrapper.text()).toContain('Bark')
    expect(wrapper.text()).toContain('投递健康')
    expect(wrapper.text()).toContain('投递日志')
  })

  it('switches selected channel detail when clicking a channel row', async () => {
    const wrapper = mount(SystemWebhooks)
    await flushPromises()

    expect(wrapper.text()).toContain('API 运维群')
    await wrapper.get('[data-testid="webhook-channel-Bark"]').trigger('click')

    expect(wrapper.text()).toContain('API 移动提醒')
    expect(wrapper.text()).toContain('server_url')
  })

  it('refreshes channel data from the header action', async () => {
    const wrapper = mount(SystemWebhooks)
    await flushPromises()

    mockedApiGet.mockClear()
    await wrapper.get('[data-testid="webhook-refresh"]').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/system/webhooks')
    expect(mockedApiGet).toHaveBeenCalledWith('/system/webhook-deliveries')
  })

  it('shows an empty state when no channels exist', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/system/webhooks') return Promise.resolve({ data: { total: 0, items: [] } })
      if (url === '/system/webhook-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: {} })
    })

    const wrapper = mount(SystemWebhooks)
    await flushPromises()

    expect(wrapper.text()).toContain('暂无网络钩子渠道')
  })

  it('shows an error state when initial loading fails', async () => {
    mockedApiGet.mockRejectedValue(new Error('network down'))

    const wrapper = mount(SystemWebhooks)
    await flushPromises()

    expect(wrapper.text()).toContain('网络钩子暂时不可用')
  })
})
