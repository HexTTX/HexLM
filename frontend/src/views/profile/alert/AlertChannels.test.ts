/******************************************************************************
 *  File: frontend/src/views/profile/alert/AlertChannels.test.ts
 *  Description: Frontend module for AlertChannels test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-01
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import type { AxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import AlertChannels from './AlertChannels.vue'
import api from '@/lib/axios'

const toast = {
  success: vi.fn(),
  warning: vi.fn(),
  error: vi.fn()
}

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/select', () => ({
  Select: defineComponent({
    props: ['modelValue'],
    emits: ['update:modelValue'],
    provide() {
      return {
        updateSelectValue: (value: string) => this.$emit('update:modelValue', value)
      }
    },
    template: '<div data-testid="select-root"><slot /></div>'
  }),
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectContent: { template: '<div data-testid="select-content"><slot /></div>' },
  SelectItem: {
    props: ['value'],
    inject: ['updateSelectValue'],
    template: '<button type="button" @click="updateSelectValue(value)"><slot /></button>'
  },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: {
    props: ['disabled'],
    emits: ['select'],
    template: '<button type="button" :disabled="disabled" @click="$emit(\'select\', $event)"><slot /></button>'
  },
  DropdownMenuTrigger: { template: '<div><slot /></div>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open" data-testid="dialog-root"><slot /></div>'
  },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<p><slot /></p>' },
  DialogFooter: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<h2><slot /></h2>' }
}))

vi.mock('@/components/ui/tooltip', () => ({
  Tooltip: { template: '<div data-testid="tooltip-root"><slot /></div>' },
  TooltipContent: { template: '<div data-testid="tooltip-content"><slot /></div>' },
  TooltipProvider: { template: '<div><slot /></div>' },
  TooltipTrigger: { template: '<div><slot /></div>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const mockedApiDelete = vi.mocked(api.delete)

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.unstubAllGlobals()
})

const flushAsyncComponents = async () => {
  await vi.dynamicImportSettled()
  await flushPromises()
}

const listPayload = {
  total: 1,
  items: [
    {
      channel_id: 'wh_existing',
      name: '已有 Bark',
      provider: 'bark',
      enabled: true,
      status: 'active',
      min_level: 'warning',
      event_types: '["system.scheduler_panic"]',
      config: '{"bark_url":"https://api.day.app/device-key","group":"HexLM","subtitle":"运维告警","sound":"bell","level":"timeSensitive","url":"https://console.example.test","group_map_security":"HexLM Auth"}'
    }
  ]
}

const multiChannelPayload = {
  total: 2,
  items: [
    {
      ...structuredClone(listPayload.items[0]),
      channel_id: 'wh_first',
      name: '第一渠道',
      sort_order: 0
    },
    {
      channel_id: 'wh_second',
      name: '第二渠道',
      provider: 'telegram',
      enabled: true,
      status: 'active',
      min_level: 'warning',
      event_types: '["payment.verify_failed","payment.case_opened","payment.merchant_config_changed","payment.recon_failed","payment.recon_closed","system.scheduler_panic","system.slow_query"]',
      config: '{"bot_token":"****","chat_id":"-1001234567890"}',
      sort_order: 1
    }
  ]
}

const deliveryPayload = {
  total: 1,
  items: [
    {
      delivery_id: 'del_001',
      channel_id: 'wh_existing',
      event_type: 'auth.admin_login_failed',
      level: 'info',
      status: 'success',
      attempts: 1,
      request_summary: 'POST https://api.day.app/****',
      response_status: 200,
      response_body_excerpt: '{"ok":true}',
      error_message: '',
      created_at: '2026-07-01T15:30:00Z'
    }
  ]
}

const createdTelegramPayload = {
  channel_id: 'wh_created',
  name: '运维通知',
  provider: 'telegram',
  enabled: true,
  status: 'active',
  min_level: 'warning',
  event_types: '["payment.verify_failed","payment.case_opened","payment.merchant_config_changed","payment.recon_failed","payment.recon_closed","system.scheduler_panic","system.slow_query"]',
  config: '{"bot_token":"****","chat_id":"-1001234567890"}'
}

describe('AlertChannels', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockedApiGet.mockReset()
    mockedApiPost.mockReset()
    mockedApiPut.mockReset()
    mockedApiDelete.mockReset()
    document.body.innerHTML = '<div id="page-header-actions"></div>'
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: { total: 0, items: [] } })
    })
    mockedApiPost.mockResolvedValue({ data: structuredClone(createdTelegramPayload) })
    mockedApiPut.mockResolvedValue({ data: structuredClone(createdTelegramPayload) })
    mockedApiDelete.mockResolvedValue({ data: {} })
    vi.spyOn(window, 'confirm').mockReturnValue(true)
  })

  it('renders the system settings section card without restored webhook management actions', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    expect(wrapper.find('[data-testid="system-webhooks-page"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="system-webhooks-page"]').classes()).toEqual(expect.arrayContaining(['p-3', 'md:p-4']))
    const workspace = wrapper.get('[data-testid="system-webhooks-page"]').element.firstElementChild
    if (!(workspace instanceof HTMLElement)) throw new Error('Webhook workspace not found')
    expect(Array.from(workspace.classList)).toEqual(expect.arrayContaining([
      'flex-col',
      'xl:flex-row',
    ]))
    expect(wrapper.find('[data-testid="system-settings-content-card"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="webhook-channel-panel"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="webhook-channel-title"]').text()).toBe('告警渠道')
    expect(wrapper.find('[data-testid="system-settings-inner-card"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="webhook-channel-select-trigger"]').text()).toContain('Telegram')
    const providerOptions = wrapper.findAll('[data-testid^="webhook-channel-option-"]')
    expect(providerOptions).toHaveLength(10)
    expect(providerOptions.slice(0, 4).map((item) => item.text())).toEqual(['Telegram', 'Bark', 'Discord', '钉钉'])
    expect(providerOptions.map((item) => item.text())).toContain('通用钩子')
    expect(providerOptions.map((item) => item.text())).not.toContain('Gogs')
    expect(providerOptions.map((item) => item.text())).not.toContain('Packagist')
    expect(wrapper.find('[data-testid="webhook-saved-channel-empty"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="webhook-saved-channel-empty"]').text()).toContain('保存配置后显示在这里')
    expect(wrapper.find('[data-testid="webhook-saved-channel-list"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="webhook-config-panel"]').text()).toContain('渠道配置')
    expect(wrapper.find('[data-testid="webhook-config-card"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="webhook-log-panel"]').text()).toContain('告警日志')
    expect(wrapper.find('[data-testid="webhook-log-card"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="webhook-log-empty"]').text()).toContain('暂无投递日志')

    expect(document.querySelector('#page-header-actions')?.textContent).toBe('')
    expect(wrapper.text()).not.toContain('新建')
    expect(wrapper.text()).not.toContain('刷新')
    expect(wrapper.text()).not.toContain('渠道列表')
    expect(mockedApiGet).toHaveBeenCalledWith('me/alert-channels', { params: { page: 1, page_size: 100 } })
    expect(mockedApiPost).not.toHaveBeenCalled()
  })

  it('shows a retryable channel loading error instead of the saved-channel empty state', async () => {
    mockedApiGet.mockRejectedValue(new Error('channel list unavailable'))
    const wrapper = mount(AlertChannels)
    await flushPromises()

    expect(wrapper.find('[data-testid="webhook-saved-channel-load-error"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="webhook-saved-channel-empty"]').exists()).toBe(false)

    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    await wrapper.get('[data-testid="webhook-saved-channel-retry"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="webhook-saved-channel-load-error"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="webhook-saved-channel-item-wh_existing"]').text()).toContain('已有 Bark')
  })

  it('shows a retryable channel loading error when a non-final page is unexpectedly empty', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: { total: 101, items: [] } })
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    expect(wrapper.find('[data-testid="webhook-saved-channel-load-error"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="webhook-saved-channel-empty"]').exists()).toBe(false)
  })

  it('shows a retryable delivery loading error instead of the delivery empty state', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.reject(new Error('delivery list unavailable'))
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    expect(wrapper.find('[data-testid="webhook-delivery-load-error"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="webhook-log-empty"]').exists()).toBe(false)

    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: structuredClone(deliveryPayload) })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    await wrapper.get('[data-testid="webhook-delivery-retry"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="webhook-delivery-load-error"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="webhook-delivery-item-del_001"]').exists()).toBe(true)
  })

  it('loads saved webhook channels in a bounded scroll area when present', async () => {
    mockedApiGet.mockResolvedValueOnce({ data: structuredClone(listPayload) })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    expect(wrapper.find('[data-testid="webhook-saved-channel-empty"]').exists()).toBe(false)
    const trigger = wrapper.get('[data-testid="webhook-channel-select-trigger"]')
    expect(trigger.classes()).toEqual(expect.arrayContaining(['w-full', 'border-border/60']))
    const list = wrapper.get('[data-testid="webhook-saved-channel-list"]')
    expect(list.classes()).toEqual(expect.arrayContaining(['min-h-0', 'w-full', 'overflow-y-auto', 'overflow-x-hidden']))
    expect(list.classes()).not.toContain('overflow-y-scroll')
    expect(list.classes()).not.toContain('pr-1')
    const savedCard = wrapper.get('[data-testid="webhook-saved-channel-card-wh_existing"]')
    expect(savedCard.classes()).toEqual(expect.arrayContaining(['w-full', 'items-center', 'gap-1', 'overflow-hidden', 'border-primary/40']))
    const savedItem = wrapper.get('[data-testid="webhook-saved-channel-item-wh_existing"]')
    expect(savedItem.classes()).toEqual(expect.arrayContaining(['items-center', 'gap-2']))
    expect(savedItem.text()).toContain('已有 Bark')
    expect(savedItem.text()).toContain('Bark')
    expect(savedItem.attributes('aria-pressed')).toBe('true')
  })

  it('loads every saved webhook channel page so the 101st channel remains manageable', async () => {
    const firstPageItems = Array.from({ length: 100 }, (_, index) => ({
      ...structuredClone(listPayload.items[0]),
      channel_id: `wh_${index + 1}`,
      name: `渠道 ${index + 1}`,
      sort_order: index
    }))
    const secondPageItem = {
      ...structuredClone(listPayload.items[0]),
      channel_id: 'wh_101',
      name: '第 101 条渠道',
      sort_order: 100
    }
    let channelRequestCount = 0
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      channelRequestCount += 1
      if (channelRequestCount === 1) return Promise.resolve({ data: { total: 101, items: firstPageItems } })
      return Promise.resolve({ data: { total: 101, items: [secondPageItem] } })
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('me/alert-channels', { params: { page: 1, page_size: 100 } })
    expect(mockedApiGet).toHaveBeenCalledWith('me/alert-channels', { params: { page: 2, page_size: 100 } })
    const laterChannel = wrapper.get('[data-testid="webhook-saved-channel-item-wh_101"]')
    expect(laterChannel.text()).toContain('第 101 条渠道')

    await laterChannel.trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="webhook-config-inline-test-button"]').trigger('click')

    expect(mockedApiPost).toHaveBeenCalledWith('me/alert-channels/wh_101/test')
  })

  it('loads every delivery page so a later failed delivery can be replayed', async () => {
    const firstPageItems = Array.from({ length: 20 }, (_, index) => ({
      ...structuredClone(deliveryPayload.items[0]),
      delivery_id: `del_${index + 1}`
    }))
    const laterFailedDelivery = {
      ...structuredClone(deliveryPayload.items[0]),
      delivery_id: 'del_021',
      status: 'failed',
      response_status: 500,
      error_message: 'upstream failure'
    }
    mockedApiGet.mockImplementation((url: string, config?: AxiosRequestConfig) => {
      if (url === 'me/alert-channels') return Promise.resolve({ data: structuredClone(listPayload) })
      if (config?.params?.page === 1) return Promise.resolve({ data: { total: 21, items: firstPageItems } })
      return Promise.resolve({ data: { total: 21, items: [laterFailedDelivery] } })
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('me/alert-deliveries', {
      params: { page: 1, page_size: 20, channel_id: 'wh_existing' }
    })
    expect(mockedApiGet).toHaveBeenCalledWith('me/alert-deliveries', {
      params: { page: 2, page_size: 20, channel_id: 'wh_existing' }
    })
    await wrapper.get('[data-testid="webhook-delivery-item-del_021"]').trigger('click')
    await flushAsyncComponents()
    await wrapper.get('[data-testid="webhook-delivery-replay-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('me/alert-deliveries/del_021/replay')
  })

  it('persists the selected webhook channel and displays the returned item', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('运维通知')
    await wrapper.get('[data-testid="webhook-config-field-botToken"]').setValue('telegram-token')
    await wrapper.get('[data-testid="webhook-config-field-chatId"]').setValue('-1001234567890')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('me/alert-channels', expect.objectContaining({
      name: '运维通知',
      provider: 'telegram',
      enabled: true,
      status: 'active',
      min_level: 'warning',
	      event_types: expect.arrayContaining([
	        'auth.admin_login_failed', 'auth.agent_login_failed', 'auth.token_abuse',
	        'auth.disabled_account_login',
	        'payment.verify_failed', 'payment.case_opened', 'payment.merchant_config_changed',
	        'payment.recon_failed', 'payment.recon_closed',
	        'system.alert', 'system.scheduler_panic',
	      ]),
      config: expect.objectContaining({
        bot_token: 'telegram-token',
        chat_id: '-1001234567890'
      })
    }))
    expect(wrapper.get('[data-testid="webhook-saved-channel-item-wh_created"]').text()).toContain('运维通知')
    expect(wrapper.get('[data-testid="webhook-saved-channel-item-wh_created"]').text()).not.toContain('Telegram 通道 1')
    expect(wrapper.get('[data-testid="webhook-saved-channel-item-wh_created"]').attributes('aria-pressed')).toBe('true')
    expect(toast.success).toHaveBeenCalledWith('渠道配置已保存')
  })

  it('persists the selected per-channel retry policy', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-retry-settings-toggle"]').trigger('click')
    await wrapper.get('[data-testid="webhook-retry-max-retries"]').setValue('5')
    await wrapper.get('[data-testid="webhook-retry-strategy-exponential"]').trigger('click')
    await wrapper.get('[data-testid="webhook-retry-interval-seconds"]').setValue('10')
    await wrapper.get('[data-testid="webhook-retry-max-delay-seconds"]').setValue('120')
    await wrapper.get('[data-testid="webhook-config-field-botToken"]').setValue('telegram-token')
    await wrapper.get('[data-testid="webhook-config-field-chatId"]').setValue('-1001234567890')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('me/alert-channels', expect.objectContaining({
      max_retries: 5,
      retry_strategy: 'exponential',
      retry_interval_seconds: 10,
      max_retry_delay_seconds: 120
    }))
  })

  it('applies the recommended Bark notification level to new channels', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-channel-option-bark"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('Bark 告警')
    await wrapper.get('[data-testid="webhook-config-field-barkUrl"]').setValue('https://api.day.app/device-key')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('me/alert-channels', expect.objectContaining({
      provider: 'bark',
      config: expect.objectContaining({
        level: 'timeSensitive'
      })
    }))
  })

  it('persists custom webhook message templates', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('运维通知')
    await wrapper.get('[data-testid="webhook-config-field-botToken"]').setValue('telegram-token')
    await wrapper.get('[data-testid="webhook-config-field-chatId"]').setValue('-1001234567890')
    await wrapper.get('[data-testid="webhook-template-settings-toggle"]').trigger('click')
    await wrapper.get('[data-testid="webhook-template-enabled-switch"]').trigger('click')
    const desktopTemplateKindSelect = wrapper.get('[data-testid="webhook-template-kind-select-desktop"]')
    const desktopTemplateKindOptions = wrapper.get('[data-testid="webhook-template-kind-select-desktop-options"]')
    expect(desktopTemplateKindSelect.classes()).toEqual(expect.arrayContaining(['hidden', 'md:flex']))
    expect(desktopTemplateKindOptions.classes()).toEqual(expect.arrayContaining(['hidden', 'md:block']))
    expect(wrapper.get('[data-testid="webhook-template-kind-select-mobile"]').classes()).toEqual(expect.arrayContaining(['md:hidden']))
    await desktopTemplateKindOptions.findAll('button').find(button => button.text() === '安全告警')!.trigger('click')
    await wrapper.get('[data-testid="webhook-template-textarea"]').setValue('安全 {{title}}\n事件：{{event_type}}')
    await desktopTemplateKindOptions.findAll('button').find(button => button.text() === '测试模版')!.trigger('click')
    await wrapper.get('[data-testid="webhook-template-textarea"]').setValue('测试 {{title}}\n{{message}}')
    // 模板内容随渠道配置一并保存
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('me/alert-channels', expect.objectContaining({
      provider: 'telegram',
      config: expect.objectContaining({
        template_enabled: 'true',
        template_security: '安全 {{title}}\n事件：{{event_type}}',
        template_test: '测试 {{title}}\n{{message}}'
      })
    }))
  })

  it('shows default content for each webhook message template', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-template-settings-toggle"]').trigger('click')

    const defaultTemplateButton = wrapper.get('[data-testid="webhook-template-default-button"]')
    expect(defaultTemplateButton.attributes('title')).toBeUndefined()
    expect(defaultTemplateButton.attributes('aria-label')).toBe('缺省模版')

    expect((wrapper.get('[data-testid="webhook-template-textarea"]').element as HTMLTextAreaElement).value).toContain('{{title}}')
    const desktopTemplateKindOptions = wrapper.get('[data-testid="webhook-template-kind-select-desktop-options"]')
    await desktopTemplateKindOptions.findAll('button').find(button => button.text() === '安全告警')!.trigger('click')
    expect((wrapper.get('[data-testid="webhook-template-textarea"]').element as HTMLTextAreaElement).value).toContain('安全告警')
    await desktopTemplateKindOptions.findAll('button').find(button => button.text() === '测试模版')!.trigger('click')
    expect((wrapper.get('[data-testid="webhook-template-textarea"]').element as HTMLTextAreaElement).value).toContain('HexLM Webhook Test')
  })

  it('selects a saved channel, restores its config, and updates it on save', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    mockedApiPut.mockResolvedValueOnce({
      data: {
        ...structuredClone(listPayload.items[0]),
        name: 'Bark 生产告警',
        config: '{"bark_url":"https://api.day.app/device-key","group":"Prod","subtitle":"运维告警","sound":"bell","level":"timeSensitive","url":"https://console.example.test","group_map_security":"HexLM Auth"}'
      }
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-saved-channel-item-wh_existing"]').trigger('click')

    expect(wrapper.get('[data-testid="webhook-channel-select-trigger"]').text()).toContain('Bark')
    expect((wrapper.get('[data-testid="webhook-config-field-name"]').element as HTMLInputElement).value).toBe('已有 Bark')
    expect((wrapper.get('[data-testid="webhook-config-field-barkUrl"]').element as HTMLInputElement).value).toBe('https://api.day.app/device-key')
    expect(wrapper.find('[data-testid="webhook-config-field-group"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="webhook-bark-advanced-button"]').text()).toContain('更多配置')
    await wrapper.get('[data-testid="webhook-bark-advanced-button"]').trigger('click')
    await flushAsyncComponents()
    expect(wrapper.get('[data-testid="webhook-bark-advanced-dialog"]').text()).toContain('Bark 通知设置')
    expect(wrapper.get('[data-testid="webhook-bark-advanced-dialog"]').text()).toContain('常用设置')
    expect(wrapper.find('[data-testid="webhook-bark-group-settings"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="webhook-bark-expert-settings"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="webhook-bark-advanced-field-level"]').classes()).toEqual(expect.arrayContaining(['hidden', 'md:block']))
    expect(wrapper.get('[data-testid="webhook-bark-advanced-field-level-mobile"]').classes()).toEqual(expect.arrayContaining(['md:hidden']))
    expect(wrapper.get('[data-testid="webhook-bark-advanced-field-sound"]').classes()).toEqual(expect.arrayContaining(['hidden', 'md:block']))
    expect(wrapper.get('[data-testid="webhook-bark-advanced-field-sound-mobile"]').classes()).toEqual(expect.arrayContaining(['md:hidden']))
    expect(wrapper.get('#webhook-bark-advanced-level-label').attributes('for')).toBe('webhook-bark-advanced-level')
    expect(wrapper.get('#webhook-bark-advanced-level-mobile-label').attributes('for')).toBe('webhook-bark-advanced-level-mobile')
    expect(wrapper.find('#webhook-bark-advanced-level-mobile').exists()).toBe(true)
    expect(wrapper.get('#webhook-bark-advanced-sound-label').attributes('for')).toBe('webhook-bark-advanced-sound')
    expect(wrapper.get('#webhook-bark-advanced-sound-mobile-label').attributes('for')).toBe('webhook-bark-advanced-sound-mobile')
    expect(wrapper.find('#webhook-bark-advanced-sound-mobile').exists()).toBe(true)
    await wrapper.get('[data-testid="webhook-bark-advanced-field-group"]').setValue('Prod')
    await wrapper.get('[data-testid="webhook-bark-advanced-field-sound"]').setValue('alarm')
    await wrapper.get('[data-testid="webhook-bark-advanced-field-url"]').setValue('https://console.example.test/alerts')
    await wrapper.get('[data-testid="webhook-bark-group-settings-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="webhook-bark-group-settings"]').classes()).toContain('collapse-panel-transition')
    expect(wrapper.get('[data-testid="webhook-bark-group-settings"]').classes()).toContain('collapse-panel-fade')
    await wrapper.get('[data-testid="webhook-bark-advanced-field-groupMapSecurity"]').setValue('HexLM Security')
    await wrapper.get('[data-testid="webhook-bark-expert-settings-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="webhook-bark-expert-settings"]').classes()).toContain('collapse-panel-transition')
    expect(wrapper.get('[data-testid="webhook-bark-expert-settings"]').classes()).toContain('collapse-panel-fade')
    const barkExpertSettings = wrapper.get('[data-testid="webhook-bark-expert-settings"]')
    expect(barkExpertSettings.findAll('p').some((item) => item.text() === '自动复制')).toBe(true)
    expect(barkExpertSettings.get('label[for="webhook-bark-expert-3"]').text()).toContain('启用')
    expect(barkExpertSettings.get('#webhook-bark-expert-3').attributes('type')).toBe('checkbox')
    expect((wrapper.get('[data-testid="webhook-bark-advanced-field-subtitle"]').element as HTMLInputElement).value).toBe('运维告警')
    await wrapper.get('[data-testid="webhook-bark-advanced-field-subtitle"]').setValue('生产告警')
    await wrapper.get('[data-testid="webhook-bark-advanced-confirm-button"]').trigger('click')
    expect((wrapper.get('[data-testid="webhook-alert-item-system.scheduler_panic"]').element as HTMLInputElement).checked).toBe(true)

    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('Bark 生产告警')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('me/alert-channels/wh_existing', expect.objectContaining({
      name: 'Bark 生产告警',
      provider: 'bark',
      enabled: true,
      status: 'active',
      min_level: 'warning',
      event_types: ['system.scheduler_panic'],
      config: expect.objectContaining({
        bark_url: 'https://api.day.app/device-key',
        group: 'Prod',
        subtitle: '生产告警',
        sound: 'alarm',
        level: 'timeSensitive',
        url: 'https://console.example.test/alerts',
        icon: '',
        badge: '',
        copy: '',
        auto_copy: '',
        is_archive: '',
        group_map_security: 'HexLM Security',
        group_map_payment: '',
        group_map_system: ''
      })
    }))
    expect(mockedApiPost).not.toHaveBeenCalledWith('me/alert-channels', expect.anything())
    expect(wrapper.get('[data-testid="webhook-saved-channel-item-wh_existing"]').text()).toContain('Bark 生产告警')
  })

  it('updates a saved webhook channel without changing the list order', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: structuredClone(multiChannelPayload) })
    })
    mockedApiPut.mockResolvedValueOnce({
      data: {
        ...structuredClone(multiChannelPayload.items[1]),
        name: '第二渠道更新',
        config: '{"bot_token":"****","chat_id":"-1001234567890"}'
      }
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-saved-channel-item-wh_second"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('第二渠道更新')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()

    const items = wrapper.findAll('[data-testid^="webhook-saved-channel-item-"]')
    expect(items[0]?.text()).toContain('第一渠道')
    expect(items[1]?.text()).toContain('第二渠道更新')
    expect(toast.success).toHaveBeenCalledWith('渠道配置已更新')
  })

  it('moves saved webhook channels with boundary actions and persists order', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: structuredClone(multiChannelPayload) })
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    expect(wrapper.get('[data-testid="webhook-saved-channel-move-up-wh_first"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="webhook-saved-channel-move-down-wh_second"]').attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="webhook-saved-channel-move-up-wh_second"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('me/alert-channels/sort', {
      orders: [
        { id: 'wh_second', sort_order: 0 },
        { id: 'wh_first', sort_order: 1 }
      ]
    })
    const items = wrapper.findAll('[data-testid^="webhook-saved-channel-item-"]')
    expect(items[0]?.text()).toContain('第二渠道')
    expect(items[1]?.text()).toContain('第一渠道')
  })

  it('opens a delete dialog and deletes a saved webhook channel after confirmation', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: structuredClone(multiChannelPayload) })
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-saved-channel-delete-wh_first"]').trigger('click')
    await flushPromises()

    expect(window.confirm).not.toHaveBeenCalled()
    const deleteDialog = wrapper.get('[data-testid="confirm-delete-dialog"]')
    expect(deleteDialog.text()).toContain('确认删除')
    expect(deleteDialog.text()).toContain('确定要对 第一渠道 渠道执行删除操作')
    expect(deleteDialog.text()).toContain('删除后将无法恢复')
    expect(deleteDialog.get('[data-testid="confirm-delete-warning"]').classes()).toContain('sm:rounded-none')
    expect(deleteDialog.get('[data-testid="confirm-delete-actions"]').classes()).toContain('sm:ml-auto')
    expect(mockedApiDelete).not.toHaveBeenCalled()

    const cancelButton = deleteDialog.findAll('button').find(btn => btn.text() === '取消')
    expect(cancelButton).toBeTruthy()
    await cancelButton!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="confirm-delete-dialog"]').exists()).toBe(false)
    expect(mockedApiDelete).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="webhook-saved-channel-delete-wh_first"]').trigger('click')
    await flushPromises()
    const confirmDialog = wrapper.get('[data-testid="confirm-delete-dialog"]')
    const confirmButton = confirmDialog.findAll('button').find(btn => btn.text() === '确认删除')
    expect(confirmButton).toBeTruthy()
    await confirmButton!.trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('me/alert-channels/wh_first')
    expect(wrapper.find('[data-testid="webhook-saved-channel-item-wh_first"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="webhook-saved-channel-item-wh_second"]').attributes('aria-pressed')).toBe('true')
  })

  it('tests the selected saved webhook channel through the backend endpoint', async () => {
    const testDeliveryPayload = {
      total: 1,
      items: [
        {
          ...structuredClone(deliveryPayload.items[0]),
          delivery_id: 'del_after_test',
          response_status: 204
        }
      ]
    }
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: structuredClone(testDeliveryPayload) })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    mockedApiPost.mockResolvedValueOnce({ data: { success: true, status_code: 200 } })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-config-inline-test-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('me/alert-channels/wh_existing/test')
    expect(mockedApiGet).toHaveBeenCalledWith('me/alert-deliveries', {
      params: { page: 1, page_size: 20, channel_id: 'wh_existing' }
    })
    expect(wrapper.get('[data-testid="webhook-delivery-item-del_after_test"]').attributes('aria-pressed')).toBe('true')
  })

  it('refreshes logs and shows the backend localized message when a webhook test returns 404', async () => {
    const failedDeliveryPayload = {
      total: 1,
      items: [
        {
          ...structuredClone(deliveryPayload.items[0]),
          delivery_id: 'del_failed_test',
          status: 'failed',
          response_status: 404,
          error_message: 'webhook dispatch failed: status 404'
        }
      ]
    }
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: structuredClone(failedDeliveryPayload) })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    mockedApiPost.mockRejectedValueOnce({
      response: {
        status: 502,
        data: {
          error: '渠道地址不存在，请检查 Webhook 地址或 API 路径。',
          status_code: 404
        }
      }
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-config-inline-test-button"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="webhook-test-error"]').text()).toContain('渠道地址不存在，请检查 Webhook 地址或 API 路径。')
    expect(mockedApiGet).toHaveBeenCalledWith('me/alert-deliveries', {
      params: { page: 1, page_size: 20, channel_id: 'wh_existing' }
    })
    expect(wrapper.get('[data-testid="webhook-delivery-item-del_failed_test"]').attributes('aria-pressed')).toBe('true')
  })

  it('opens webhook delivery details in a dialog and clears current channel logs', async () => {
    const resizeObserverCallbacks: ResizeObserverCallback[] = []
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) {
        resizeObserverCallbacks.push(callback)
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    })

    let deliveryRequestCount = 0
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') {
        deliveryRequestCount += 1
        return Promise.resolve({ data: deliveryRequestCount > 1 ? { total: 0, items: [] } : structuredClone(deliveryPayload) })
      }
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('me/alert-deliveries', {
      params: { page: 1, page_size: 20, channel_id: 'wh_existing' }
    })
    expect(wrapper.find('[data-testid="webhook-log-empty"]').exists()).toBe(false)
    const deliveryItemText = wrapper.get('[data-testid="webhook-delivery-item-del_001"]').text()
    expect(deliveryItemText).toContain('管理员登录失败过多')
    expect(deliveryItemText).not.toContain('auth.admin_login_failed')
    expect(deliveryItemText).toContain('成功')
    expect(deliveryItemText).not.toContain('success')
    expect(deliveryItemText).toMatch(/\d{4}-\d{2}-\d{2} \d{2}:\d{2}/)
    expect(deliveryItemText).not.toContain('2026-07-01T15:30:00Z')
    expect(wrapper.find('[data-testid="webhook-delivery-detail"]').exists()).toBe(false)

    await wrapper.get('[data-testid="webhook-delivery-item-del_001"]').trigger('click')
    await flushAsyncComponents()
    resizeObserverCallbacks.forEach(callback => callback([], {} as ResizeObserver))
    await flushPromises()

    const deliveryDialogText = wrapper.get('[data-testid="webhook-delivery-detail-dialog"]').text()
    expect(deliveryDialogText).toContain('管理员登录失败过多')
    expect(deliveryDialogText).not.toContain('auth.admin_login_failed')
    expect(deliveryDialogText).toContain('发送时间')
    expect(deliveryDialogText).toMatch(/\d{4}-\d{2}-\d{2} \d{2}:\d{2}/)
    expect(deliveryDialogText).not.toContain('2026-07-01T15:30:00Z')
    expect(deliveryDialogText).toContain('POST https://api.day.app/****')
    expect(deliveryDialogText).not.toContain('test-key')
    expect(wrapper.get('[data-testid="webhook-delivery-detail-dialog"]').find('label').exists()).toBe(false)
    const detailTabs = wrapper.get('[data-testid="webhook-delivery-detail-tabs"]')
    expect(detailTabs.findAll('[role="tab"]')).toHaveLength(2)
    expect(detailTabs.find('.hexlm-tabs-indicator').exists()).toBe(true)
    expect(detailTabs.find('.webhook-delivery-detail-tabs-list').exists()).toBe(true)
    expect(detailTabs.get('[data-testid="webhook-delivery-detail-request-tab"]').classes()).toEqual(expect.arrayContaining(['h-full', 'py-0', 'leading-none']))
    expect(detailTabs.get('[data-testid="webhook-delivery-detail-response-tab"]').classes()).toEqual(expect.arrayContaining(['h-full', 'py-0', 'leading-none']))

    await wrapper.get('[data-testid="webhook-delivery-detail-response-tab"]').trigger('click')
    const responseDialog = wrapper.get('[data-testid="webhook-delivery-detail-dialog"]')
    expect(responseDialog.text()).toContain('{"ok":true}')
    expect(responseDialog.find('label').exists()).toBe(false)

    await wrapper.get('[data-testid="webhook-log-clear-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('me/alert-deliveries', {
      params: { channel_id: 'wh_existing' }
    })
    expect(wrapper.get('[data-testid="webhook-log-empty"]').text()).toContain('暂无投递日志')
  })

  it('replays a failed webhook delivery from its details dialog', async () => {
    const failedDeliveryPayload = {
      total: 1,
      items: [
        {
          ...structuredClone(deliveryPayload.items[0]),
          delivery_id: 'del_replay',
          status: 'failed',
          response_status: 500,
          error_message: 'upstream failure'
        }
      ]
    }
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: structuredClone(failedDeliveryPayload) })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    mockedApiPost.mockResolvedValueOnce({
      data: {
        ...structuredClone(failedDeliveryPayload.items[0]),
        delivery_id: 'del_replayed',
        status: 'pending',
        attempts: 0,
        error_message: ''
      }
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-delivery-item-del_replay"]').trigger('click')
    await flushAsyncComponents()

    const channelCard = wrapper.get('[data-testid="webhook-delivery-channel-card"]')
    expect(channelCard.text()).toContain('渠道 ID')
    expect(channelCard.text()).toContain('wh_existing')
    expect(channelCard.get('[data-testid="webhook-delivery-replay-button"]').classes()).toContain('ml-auto')

    await wrapper.get('[data-testid="webhook-delivery-replay-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('me/alert-deliveries/del_replay/replay')
    expect(toast.success).toHaveBeenCalledWith('投递已加入重放队列')
    expect(wrapper.find('[data-testid="webhook-delivery-detail-dialog"]').exists()).toBe(false)
  })

  it('shows a clear webhook test failure message', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    mockedApiPost.mockRejectedValueOnce({ response: { data: { error: '签名校验失败' } } })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-config-inline-test-button"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="webhook-test-error"]').text()).toContain('签名校验失败')
  })

  it('shows the backend localized webhook test failure', async () => {
    const unsafeTargetError = 'API 地址不安全，疑似劫持，请检查后重试'
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    mockedApiPost.mockRejectedValueOnce({ response: { data: { error: unsafeTargetError } } })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-config-inline-test-button"]').trigger('click')
    await flushPromises()

    const expectedMessage = 'API 地址不安全，疑似劫持，请检查后重试'
    expect(wrapper.get('[data-testid="webhook-test-error"]').text()).toBe(expectedMessage)
    expect(toast.error).toHaveBeenCalledWith(expectedMessage)
    expect(wrapper.text()).not.toContain('secret-token')
    expect(wrapper.text()).not.toContain('unsafe webhook target')
  })

  it.each([
    ['DNS', '无法解析渠道域名，请检查 DNS、域名或代理配置。'],
    ['rate limit', '渠道请求过于频繁，请稍后重试。'],
    ['server failure', '渠道服务暂时异常，请稍后重试。'],
    ['configuration', '通用钩子地址不能为空。']
  ])('shows the backend localized %s webhook failure', async (_category, backendMessage) => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    mockedApiPost.mockRejectedValueOnce({ response: { data: { error: backendMessage } } })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-config-inline-test-button"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="webhook-test-error"]').text()).toBe(backendMessage)
    expect(toast.error).toHaveBeenCalledWith(backendMessage)
  })

  it('falls back to a safe Chinese message for an unlocalized webhook test failure', async () => {
    const unsafeTargetError = 'webhook dispatch failed: Post "https://api.telegram.org/botsecret-token/sendMessage": unsafe webhook target: private address'
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    mockedApiPost.mockRejectedValueOnce({ response: { data: { error: unsafeTargetError } } })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-config-inline-test-button"]').trigger('click')
    await flushPromises()

    const expectedMessage = '测试失败，请检查渠道配置后重试'
    expect(wrapper.get('[data-testid="webhook-test-error"]').text()).toBe(expectedMessage)
    expect(toast.error).toHaveBeenCalledWith(expectedMessage)
    expect(wrapper.text()).not.toContain('secret-token')
    expect(wrapper.text()).not.toContain('unsafe webhook target')
  })

  it('displays backend-sanitized errors in non-Telegram webhook logs', async () => {
    const unsafeTargetError = 'API 地址不安全，疑似劫持，请检查后重试'
    const failedDeliveryPayload = {
      total: 1,
      items: [
        {
          ...structuredClone(deliveryPayload.items[0]),
          delivery_id: 'del_unsafe_target',
          status: 'failed',
          response_body_excerpt: '',
          error_message: unsafeTargetError
        }
      ]
    }
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: structuredClone(failedDeliveryPayload) })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-delivery-item-del_unsafe_target"]').trigger('click')
    await flushAsyncComponents()
    await wrapper.get('[data-testid="webhook-delivery-detail-response-tab"]').trigger('click')

    const deliveryDialogText = wrapper.get('[data-testid="webhook-delivery-detail-dialog"]').text()
    expect(deliveryDialogText).toContain('API 地址不安全，疑似劫持，请检查后重试')
    expect(deliveryDialogText).not.toContain('api.telegram.org')
    expect(deliveryDialogText).not.toContain('secret-token')
    expect(deliveryDialogText).not.toContain('unsafe webhook target')
  })

  it('labels sanitized third-party response excerpts in webhook logs', async () => {
    const unsafeTargetResponse = 'https://example.test/****: invalid request'
    const failedDeliveryPayload = {
      total: 1,
      items: [
        {
          ...structuredClone(deliveryPayload.items[0]),
          delivery_id: 'del_unsafe_response',
          status: 'failed',
          response_body_excerpt: unsafeTargetResponse,
          error_message: '渠道返回 HTTP 400，请检查请求参数或消息格式。'
        }
      ]
    }
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: structuredClone(failedDeliveryPayload) })
      return Promise.resolve({ data: structuredClone(listPayload) })
    })
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-delivery-item-del_unsafe_response"]').trigger('click')
    await flushAsyncComponents()
    await wrapper.get('[data-testid="webhook-delivery-detail-response-tab"]').trigger('click')

    const deliveryDialogText = wrapper.get('[data-testid="webhook-delivery-detail-dialog"]').text()
    expect(deliveryDialogText).toContain('第三方响应原文（已脱敏）')
    expect(deliveryDialogText).toContain(unsafeTargetResponse)
  })

  it('persists a generic webhook channel with a required URL', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-channel-option-generic"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('通用告警')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).not.toHaveBeenCalledWith('me/alert-channels', expect.anything())
    expect(wrapper.get('[data-testid="webhook-config-error-webhookUrl"]').text()).toContain('Webhook URL 不能为空')

    await wrapper.get('[data-testid="webhook-config-field-webhookUrl"]').setValue('https://example.test/webhook')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('me/alert-channels', expect.objectContaining({
      name: '通用告警',
      provider: 'generic',
      config: expect.objectContaining({
        url: 'https://example.test/webhook'
      })
    }))
  })

  it('mounts only the active advanced dialog and clears it on close or channel changes', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    const advancedDialogs = [
      {
        channel: 'bark',
        dialog: 'webhook-bark-advanced-dialog',
        confirm: 'webhook-bark-advanced-confirm-button',
      },
      {
        channel: 'dingtalk',
        dialog: 'webhook-dingtalk-advanced-dialog',
        confirm: 'webhook-dingtalk-advanced-confirm-button',
      },
      {
        channel: 'discord',
        dialog: 'webhook-discord-advanced-dialog',
        confirm: 'webhook-discord-advanced-confirm-button',
      },
      {
        channel: 'feishu',
        dialog: 'webhook-feishu-advanced-dialog',
        confirm: 'webhook-feishu-advanced-confirm-button',
      },
      {
        channel: 'generic',
        dialog: 'webhook-generic-advanced-dialog',
        confirm: 'webhook-generic-advanced-confirm-button',
      },
      {
        channel: 'slack',
        dialog: 'webhook-slack-advanced-dialog',
        confirm: 'webhook-slack-advanced-confirm-button',
      },
      {
        channel: 'telegram',
        dialog: 'webhook-telegram-advanced-dialog',
        confirm: 'webhook-telegram-advanced-confirm-button',
      },
    ] as const
    const mountedAdvancedDialogs = () => advancedDialogs
      .filter(({ dialog }) => wrapper.find(`[data-testid="${dialog}"]`).exists())
      .map(({ dialog }) => dialog)

    for (const { channel, dialog, confirm } of advancedDialogs) {
      await wrapper.get(`[data-testid="webhook-channel-option-${channel}"]`).trigger('click')
      await wrapper.get(`[data-testid="webhook-${channel}-advanced-button"]`).trigger('click')
      await flushAsyncComponents()

      expect(mountedAdvancedDialogs()).toEqual([dialog])

      await wrapper.get(`[data-testid="${confirm}"]`).trigger('click')
      await flushPromises()
      expect(mountedAdvancedDialogs()).toEqual([])
    }

    await wrapper.get('[data-testid="webhook-channel-option-bark"]').trigger('click')
    await wrapper.get('[data-testid="webhook-bark-advanced-button"]').trigger('click')
    await flushAsyncComponents()
    expect(mountedAdvancedDialogs()).toEqual(['webhook-bark-advanced-dialog'])

    await wrapper.get('[data-testid="webhook-channel-option-telegram"]').trigger('click')
    await flushPromises()
    expect(mountedAdvancedDialogs()).toEqual([])

    await wrapper.get('[data-testid="webhook-telegram-advanced-button"]').trigger('click')
    await flushAsyncComponents()
    expect(mountedAdvancedDialogs()).toEqual(['webhook-telegram-advanced-dialog'])
  })

  it('persists provider advanced webhook options', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    await wrapper.get('[data-testid="webhook-channel-option-generic"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('通用告警')
    await wrapper.get('[data-testid="webhook-config-field-webhookUrl"]').setValue('https://example.test/webhook')
    expect(wrapper.get('[data-testid="webhook-config-field-wrapper-webhookUrl"]').classes()).toContain('xl:col-span-2')
    expect(wrapper.find('[data-testid="webhook-config-field-headersJson"]').exists()).toBe(false)
    await wrapper.get('[data-testid="webhook-generic-advanced-button"]').trigger('click')
    await flushAsyncComponents()
    expect(wrapper.get('[data-testid="webhook-generic-advanced-dialog"]').text()).toContain('通用钩子更多配置')
    await wrapper.get('[data-testid="webhook-generic-advanced-field-headersJson"]').setValue('{"Authorization":"Bearer token"}')
    await wrapper.get('[data-testid="webhook-generic-advanced-confirm-button"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenLastCalledWith('me/alert-channels', expect.objectContaining({
      provider: 'generic',
      config: expect.objectContaining({
        headers_json: '{"Authorization":"Bearer token"}'
      })
    }))

    await wrapper.get('[data-testid="webhook-channel-option-telegram"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('Telegram 告警')
    await wrapper.get('[data-testid="webhook-config-field-botToken"]').setValue('telegram-token')
    await wrapper.get('[data-testid="webhook-config-field-chatId"]').setValue('-1001234567890')
    expect(wrapper.find('[data-testid="webhook-config-field-apiBase"]').exists()).toBe(false)
    await wrapper.get('[data-testid="webhook-telegram-advanced-button"]').trigger('click')
    await flushAsyncComponents()
    expect(wrapper.get('[data-testid="webhook-telegram-advanced-dialog"]').text()).toContain('Telegram 更多配置')
    await wrapper.get('[data-testid="webhook-telegram-advanced-field-apiBase"]').setValue('https://telegram-proxy.example.test')
    await wrapper.get('[data-testid="webhook-telegram-advanced-field-messageThreadId"]').setValue('12345')
    await wrapper.get('[data-testid="webhook-telegram-advanced-field-parseMode"]').setValue('HTML')
    await wrapper.get('[data-testid="webhook-telegram-advanced-field-disableWebPagePreview"]').setValue('true')
    await wrapper.get('[data-testid="webhook-telegram-advanced-field-disableNotification"]').setValue('true')
    await wrapper.get('[data-testid="webhook-telegram-advanced-confirm-button"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenLastCalledWith('me/alert-channels', expect.objectContaining({
      provider: 'telegram',
      config: expect.objectContaining({
        api_base: 'https://telegram-proxy.example.test',
        message_thread_id: '12345',
        parse_mode: 'HTML',
        disable_web_page_preview: 'true',
        disable_notification: 'true'
      })
    }))

    await wrapper.get('[data-testid="webhook-channel-option-discord"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('Discord 告警')
    await wrapper.get('[data-testid="webhook-config-field-webhookUrl"]').setValue('https://discord.com/api/webhooks/123/token')
    expect(wrapper.get('[data-testid="webhook-config-field-wrapper-webhookUrl"]').classes()).toContain('xl:col-span-2')
    expect(wrapper.find('[data-testid="webhook-config-field-username"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="webhook-config-field-avatarUrl"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="webhook-config-field-apiBase"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="webhook-config-field-color"]').exists()).toBe(false)
    await wrapper.get('[data-testid="webhook-discord-advanced-button"]').trigger('click')
    await flushAsyncComponents()
    expect(wrapper.get('[data-testid="webhook-discord-advanced-dialog"]').text()).toContain('Discord 更多配置')
    await wrapper.get('[data-testid="webhook-discord-advanced-field-username"]').setValue('HexLM')
    await wrapper.get('[data-testid="webhook-discord-advanced-field-avatarUrl"]').setValue('https://example.test/avatar.png')
    await wrapper.get('[data-testid="webhook-discord-advanced-field-apiBase"]').setValue('https://discord-proxy.example.test')
    await wrapper.get('[data-testid="webhook-discord-advanced-field-color"]').setValue('#ff6b35')
    await wrapper.get('[data-testid="webhook-discord-advanced-confirm-button"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenLastCalledWith('me/alert-channels', expect.objectContaining({
      provider: 'discord',
      config: expect.objectContaining({
        username: 'HexLM',
        avatar_url: 'https://example.test/avatar.png',
        api_base: 'https://discord-proxy.example.test',
        color: '#ff6b35'
      })
    }))

    await wrapper.get('[data-testid="webhook-channel-option-slack"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('Slack 告警')
    await wrapper.get('[data-testid="webhook-config-field-webhookUrl"]').setValue('https://hooks.slack.com/services/test')
    expect(wrapper.get('[data-testid="webhook-config-field-wrapper-webhookUrl"]').classes()).toContain('xl:col-span-2')
    expect(wrapper.find('[data-testid="webhook-config-field-channel"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="webhook-config-field-username"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="webhook-config-field-iconEmoji"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="webhook-config-field-iconUrl"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="webhook-config-field-color"]').exists()).toBe(false)
    await wrapper.get('[data-testid="webhook-slack-advanced-button"]').trigger('click')
    await flushAsyncComponents()
    expect(wrapper.get('[data-testid="webhook-slack-advanced-dialog"]').text()).toContain('Slack 更多配置')
    await wrapper.get('[data-testid="webhook-slack-advanced-field-channel"]').setValue('#alerts')
    await wrapper.get('[data-testid="webhook-slack-advanced-field-username"]').setValue('HexLM')
    await wrapper.get('[data-testid="webhook-slack-advanced-field-iconEmoji"]').setValue(':rotating_light:')
    await wrapper.get('[data-testid="webhook-slack-advanced-field-iconUrl"]').setValue('https://example.test/icon.png')
    await wrapper.get('[data-testid="webhook-slack-advanced-field-color"]').setValue('#ff6b35')
    await wrapper.get('[data-testid="webhook-slack-advanced-confirm-button"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenLastCalledWith('me/alert-channels', expect.objectContaining({
      provider: 'slack',
      config: expect.objectContaining({
        channel: '#alerts',
        username: 'HexLM',
        icon_emoji: ':rotating_light:',
        icon_url: 'https://example.test/icon.png',
        color: '#ff6b35'
      })
    }))

    await wrapper.get('[data-testid="webhook-channel-option-dingtalk"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('钉钉告警')
    await wrapper.get('[data-testid="webhook-config-field-webhookUrl"]').setValue('https://oapi.dingtalk.com/robot/send?access_token=test')
    expect(wrapper.get('[data-testid="webhook-config-field-wrapper-webhookUrl"]').classes()).toContain('xl:col-span-2')
    expect(wrapper.find('[data-testid="webhook-config-field-secret"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="webhook-config-field-keyword"]').exists()).toBe(false)
    await wrapper.get('[data-testid="webhook-dingtalk-advanced-button"]').trigger('click')
    await flushAsyncComponents()
    expect(wrapper.get('[data-testid="webhook-dingtalk-advanced-dialog"]').text()).toContain('钉钉更多配置')
    expect(wrapper.get('[data-testid="webhook-dingtalk-advanced-field-secret"]').attributes('type')).toBe('password')
    expect(wrapper.get('[data-testid="webhook-dingtalk-advanced-field-secret"]').attributes('autocomplete')).toBe('off')
    expect(wrapper.get('[data-testid="webhook-dingtalk-advanced-field-secret"]').classes()).not.toContain('text-security-disc')
    await wrapper.get('[data-testid="webhook-dingtalk-advanced-field-secret"]').setValue('SEC_test')
    await wrapper.get('[data-testid="webhook-dingtalk-advanced-field-keyword"]').setValue('HexLM')
    await wrapper.get('[data-testid="webhook-dingtalk-advanced-confirm-button"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenLastCalledWith('me/alert-channels', expect.objectContaining({
      provider: 'dingtalk',
      config: expect.objectContaining({
        secret: 'SEC_test',
        keyword: 'HexLM'
      })
    }))

    await wrapper.get('[data-testid="webhook-channel-option-feishu"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-field-name"]').setValue('飞书告警')
    await wrapper.get('[data-testid="webhook-config-field-webhookUrl"]').setValue('https://open.feishu.cn/open-apis/bot/v2/hook/test')
    expect(wrapper.get('[data-testid="webhook-config-field-wrapper-webhookUrl"]').classes()).toContain('xl:col-span-2')
    expect(wrapper.find('[data-testid="webhook-config-field-secret"]').exists()).toBe(false)
    await wrapper.get('[data-testid="webhook-feishu-advanced-button"]').trigger('click')
    await flushAsyncComponents()
    expect(wrapper.get('[data-testid="webhook-feishu-advanced-dialog"]').text()).toContain('飞书更多配置')
    expect(wrapper.get('[data-testid="webhook-feishu-advanced-field-secret"]').attributes('type')).toBe('password')
    expect(wrapper.get('[data-testid="webhook-feishu-advanced-field-secret"]').attributes('autocomplete')).toBe('off')
    expect(wrapper.get('[data-testid="webhook-feishu-advanced-field-secret"]').classes()).not.toContain('text-security-disc')
    await wrapper.get('[data-testid="webhook-feishu-advanced-field-secret"]').setValue('feishu-secret')
    await wrapper.get('[data-testid="webhook-feishu-advanced-confirm-button"]').trigger('click')
    await wrapper.get('[data-testid="webhook-config-inline-save-button"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenLastCalledWith('me/alert-channels', expect.objectContaining({
      provider: 'feishu',
      config: expect.objectContaining({
        secret: 'feishu-secret'
      })
    }))
  })

  it('switches webhook channel configuration fields by selected channel', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    const configCard = wrapper.get('[data-testid="webhook-config-card"]')
    expect(configCard.text()).toContain('Bot Token')
    expect(configCard.text()).toContain('Chat ID')
    expect(configCard.text()).toContain('告警条目')
    expect(configCard.text().indexOf('告警条目')).toBeGreaterThan(configCard.text().indexOf('Chat ID'))
    expect(wrapper.get('[data-testid="webhook-alert-items-toggle"]').attributes('aria-expanded')).toBe('true')
    expect(configCard.text()).toContain('资金链路')
    expect(configCard.text()).toContain('系统运行')
    expect(wrapper.find('[data-testid="webhook-alert-items"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="webhook-alert-items"]').classes()).toContain('grid-cols-1')
    expect(wrapper.get('[data-testid="webhook-alert-items"]').classes()).toContain('sm:grid-cols-3')
    expect(wrapper.get('[data-testid="webhook-alert-items"]').classes()).toContain('collapse-panel-transition')
    expect(wrapper.get('[data-testid="webhook-alert-items"]').classes()).toContain('collapse-panel-fade')
    expect(wrapper.get('[data-testid="webhook-alert-items"]').classes()).not.toContain('lg:grid-cols-3')

    expect(configCard.text()).toContain('收款差异待处理')
    expect(configCard.text()).toContain('收款回调验签失败')
    expect(configCard.text()).toContain('收款配置变更')
    expect(configCard.text()).toContain('对账没对完')
    expect(configCard.text()).toContain('对账关单')
    expect(configCard.text()).not.toContain('订单发货失败')
    expect(configCard.text()).toContain('定时任务异常')
    expect(configCard.text()).toContain('慢查询')
	    expect(configCard.text()).toContain('核心安全')
	    expect(configCard.text()).toContain('管理员登录失败过多')
	    expect(configCard.text()).toContain('系统通用告警')
	    expect(configCard.text()).toContain('触发限流阈值')
	    expect(configCard.text()).toContain('SQLite 容量告急')
	    expect(configCard.text()).toContain('后台账号已停用')
	    expect(configCard.text()).not.toContain('脚本错误上报')
	    expect(configCard.text()).not.toContain('用户注册成功')
	    expect(configCard.text()).not.toContain('Webhook 投递失败')
	    expect(wrapper.find('[data-testid="webhook-alert-item-auth.admin_login_failed"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-auth.agent_login_failed"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-auth.token_abuse"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-auth.disabled_account_login"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-user.disabled"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-payment.case_opened"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-payment.verify_failed"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-payment.merchant_config_changed"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-payment.recon_failed"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-payment.recon_closed"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-order.unpaid"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-system.alert"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-system.scheduler_panic"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-system.slow_query"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-system.rate_limited"]').exists()).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-runtime.sqlite_capacity"]').exists()).toBe(true)
	    // Events nothing sends any more are gone from the list.
	    expect(wrapper.find('[data-testid="webhook-alert-item-system.script_error"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="webhook-alert-items-textarea"]').exists()).toBe(false)
    expect((wrapper.get('[data-testid="webhook-alert-item-payment.case_opened"]').element as HTMLInputElement).checked).toBe(true)
    expect((wrapper.get('[data-testid="webhook-alert-item-payment.verify_failed"]').element as HTMLInputElement).checked).toBe(true)
    expect((wrapper.get('[data-testid="webhook-alert-item-payment.merchant_config_changed"]').element as HTMLInputElement).checked).toBe(true)
    expect((wrapper.get('[data-testid="webhook-alert-item-payment.recon_failed"]').element as HTMLInputElement).checked).toBe(true)
	    expect((wrapper.get('[data-testid="webhook-alert-item-payment.recon_closed"]').element as HTMLInputElement).checked).toBe(true)
	    expect((wrapper.get('[data-testid="webhook-alert-item-order.unpaid"]').element as HTMLInputElement).checked).toBe(true)
	    expect((wrapper.get('[data-testid="webhook-alert-item-auth.admin_login_failed"]').element as HTMLInputElement).checked).toBe(true)
	    expect((wrapper.get('[data-testid="webhook-alert-item-auth.agent_login_failed"]').element as HTMLInputElement).checked).toBe(true)
	    expect((wrapper.get('[data-testid="webhook-alert-item-auth.token_abuse"]').element as HTMLInputElement).checked).toBe(true)
	    expect((wrapper.get('[data-testid="webhook-alert-item-auth.disabled_account_login"]').element as HTMLInputElement).checked).toBe(true)
	    expect(wrapper.find('[data-testid="webhook-alert-item-auth.client_login_locked"]').exists()).toBe(false)
	    expect((wrapper.get('[data-testid="webhook-alert-item-system.alert"]').element as HTMLInputElement).checked).toBe(true)
	    expect((wrapper.get('[data-testid="webhook-alert-item-system.scheduler_panic"]').element as HTMLInputElement).checked).toBe(true)
	    expect((wrapper.get('[data-testid="webhook-alert-item-system.slow_query"]').element as HTMLInputElement).checked).toBe(false)
    expect(configCard.text()).not.toContain('备注')
    expect(wrapper.find('[data-testid="webhook-config-field-remark"]').exists()).toBe(false)
    expect(configCard.text()).not.toContain('测试消息')
    expect(wrapper.find('[data-testid="webhook-config-footer-actions"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="webhook-channel-name-field"]').text()).toContain('渠道名称')
    expect(wrapper.get('[data-testid="webhook-channel-name-field"]').text()).toContain('更多配置')
    expect(wrapper.get('[data-testid="webhook-channel-name-advanced-row"]').text()).toContain('渠道名称')
    expect(wrapper.get('[data-testid="webhook-channel-name-advanced-row"]').text()).toContain('更多配置')
    expect(wrapper.get('[data-testid="webhook-status-actions-field"]').text()).toContain('启用状态')
    expect(wrapper.get('[data-testid="webhook-status-actions-field"]').text()).toContain('测试渠道')
    expect(wrapper.get('[data-testid="webhook-status-actions-field"]').text()).toContain('保存渠道')
    expect(wrapper.get('[data-testid="webhook-status-actions-field"]').text()).not.toContain('更多配置')
    expect(wrapper.get('[data-testid="webhook-config-inline-test-button"]').attributes('aria-label')).toBe('测试渠道')
    expect(wrapper.get('[data-testid="webhook-config-inline-save-button"]').attributes('aria-label')).toBe('保存渠道')
    expect(wrapper.get('[data-testid="webhook-config-actions-label"]').text()).toBe('快捷操作')
    expect(wrapper.get('[data-testid="webhook-config-actions"]').text()).toContain('测试渠道')
    expect(wrapper.get('[data-testid="webhook-config-actions"]').text()).toContain('保存渠道')
    expect(wrapper.get('[data-testid="webhook-status-actions-field"] > div > div[aria-hidden="true"]').classes()).toContain('xl:leading-none')
    expect(wrapper.get('[data-testid="webhook-config-actions-label"]').classes()).toContain('xl:leading-none')
    expect(wrapper.get('[data-testid="webhook-config-actions"]').classes()).toContain('h-8')
    expect(wrapper.get('[data-testid="webhook-channel-name-advanced-row"] div[aria-hidden="true"]').classes()).toContain('xl:leading-none')
    expect(wrapper.get('[data-testid="webhook-status-actions-stack"]').classes()).toEqual(expect.arrayContaining(['xl:flex', 'xl:h-full', 'xl:flex-col', 'xl:justify-end']))
    expect(configCard.find('input[type="password"]').exists()).toBe(true)

    await wrapper.get('[data-testid="webhook-channel-option-discord"]').trigger('click')

    expect(wrapper.get('[data-testid="webhook-channel-select-trigger"]').text()).toContain('Discord')
    expect(configCard.text()).toContain('Webhook URL')
    expect(configCard.text()).not.toContain('用户名')
    expect(configCard.text()).not.toContain('头像 URL')
    expect(configCard.text()).not.toContain('Chat ID')

    await wrapper.get('[data-testid="webhook-discord-advanced-button"]').trigger('click')
    await flushAsyncComponents()
    expect(wrapper.get('[data-testid="webhook-discord-advanced-dialog"]').text()).toContain('用户名')
    expect(wrapper.get('[data-testid="webhook-discord-advanced-dialog"]').text()).toContain('头像 URL')
  })

  it('marks webhook configuration inputs to avoid browser password autofill', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    const channelName = wrapper.get('[data-testid="webhook-config-field-name"]')
    const botToken = wrapper.get('[data-testid="webhook-config-field-botToken"]')
    const chatId = wrapper.get('[data-testid="webhook-config-field-chatId"]')

    expect(channelName.attributes('autocomplete')).toBe('off')
    expect(chatId.attributes('autocomplete')).toBe('off')
    expect(botToken.attributes('type')).toBe('password')
    expect(botToken.attributes('autocomplete')).toBe('off')
    expect(botToken.attributes('data-lpignore')).toBe('true')
    expect(botToken.attributes('data-1p-ignore')).toBe('true')
    expect(botToken.classes()).not.toContain('text-security-disc')

    await wrapper.get('[data-testid="webhook-channel-option-discord"]').trigger('click')

    const webhookUrl = wrapper.get('[data-testid="webhook-config-field-webhookUrl"]')
    expect(webhookUrl.attributes('autocomplete')).toBe('off')
    expect(wrapper.find('[data-testid="webhook-config-field-username"]').exists()).toBe(false)

    await wrapper.get('[data-testid="webhook-discord-advanced-button"]').trigger('click')
    await flushAsyncComponents()
    const username = wrapper.get('[data-testid="webhook-discord-advanced-field-username"]')
    const avatarUrl = wrapper.get('[data-testid="webhook-discord-advanced-field-avatarUrl"]')
    expect(username.attributes('autocomplete')).toBe('off')
    expect(avatarUrl.attributes('autocomplete')).toBe('off')
  })

  it('associates webhook controls with accessible labels', async () => {
    const wrapper = mount(AlertChannels)
    await flushPromises()

    const expectLabelFor = (labelId: string, controlId: string) => {
      expect(wrapper.get(`#${labelId}`).attributes('for')).toBe(controlId)
      expect(wrapper.find(`#${controlId}`).exists()).toBe(true)
    }

    expectLabelFor('webhook-channel-select-label', 'webhook-channel-select')
    expect(wrapper.get('#webhook-channel-select-trigger').attributes('aria-labelledby')).toBe('webhook-channel-select-label')

    await wrapper.get('[data-testid="webhook-template-settings-toggle"]').trigger('click')
    expectLabelFor('webhook-template-kind-desktop-label', 'webhook-template-kind-desktop')
    expect(wrapper.get('#webhook-template-kind-desktop-trigger').attributes('aria-labelledby')).toBe('webhook-template-kind-desktop-label')
    expectLabelFor('webhook-template-kind-mobile-label', 'webhook-template-kind-mobile')
    expect(wrapper.get('#webhook-template-kind-mobile-trigger').attributes('aria-labelledby')).toBe('webhook-template-kind-mobile-label')
    expectLabelFor('webhook-template-textarea-label', 'webhook-template-textarea')

    await wrapper.get('[data-testid="webhook-retry-settings-toggle"]').trigger('click')
    expectLabelFor('webhook-retry-max-retries-label', 'webhook-retry-max-retries')
    expectLabelFor('webhook-retry-strategy-label', 'webhook-retry-strategy')
    expect(wrapper.get('#webhook-retry-strategy-trigger').attributes('aria-labelledby')).toBe('webhook-retry-strategy-label')
    expectLabelFor('webhook-retry-interval-seconds-label', 'webhook-retry-interval-seconds')
    expectLabelFor('webhook-retry-max-delay-seconds-label', 'webhook-retry-max-delay-seconds')

    expect(wrapper.find('[data-testid="webhook-status-actions-field"] label[aria-hidden="true"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="webhook-config-actions-label"]').element.tagName).toBe('DIV')
    expect(wrapper.find('[data-testid="webhook-channel-name-advanced-row"] label[aria-hidden="true"]').exists()).toBe(false)
  })
})
