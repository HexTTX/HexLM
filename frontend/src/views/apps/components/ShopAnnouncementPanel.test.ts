/******************************************************************************
 *  File: frontend/src/views/apps/components/ShopAnnouncementPanel.test.ts
 *  Description: Frontend module for ShopAnnouncementPanel test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ShopAnnouncementPanel from './ShopAnnouncementPanel.vue'
import api from '@/lib/axios'

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
  },
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  TooltipDropdownMenuTriggerButton: {
    inheritAttrs: false,
    template: '<button type="button" v-bind="$attrs"><slot /></button>',
  },
}))

const toastMocks = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
}

vi.mock('@/composables/useToast', () => ({
  useToast: () => toastMocks,
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const wrappers: ReturnType<typeof mount>[] = []

async function mountPanel() {
  const wrapper = mount(ShopAnnouncementPanel, {
    props: { appId: 'app-1' },
    attachTo: document.body,
  })
  wrappers.push(wrapper)
  await flushPromises()
  await flushPromises()
  return wrapper
}

function mockConfigResponse(data: Record<string, unknown>) {
  mockedApiGet.mockResolvedValue({ data })
}

beforeEach(() => {
  vi.clearAllMocks()
  mockConfigResponse({})
  mockedApiPost.mockResolvedValue({ data: { url: '/api/shop/announcement/asset/app-1/qr_1.png' } })
  mockedApiPut.mockResolvedValue({ data: {} })
})

afterEach(() => {
  for (const wrapper of wrappers.splice(0)) wrapper.unmount()
  vi.clearAllTimers()
  vi.useRealTimers()
  document.body.innerHTML = ''
})

describe('ShopAnnouncementPanel', () => {
  it('loads configuration and renders toolbar controls without preview or save button', async () => {
    const wrapper = await mountPanel()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1/shop-announcement')
    expect(wrapper.find('[data-testid="shop-announcement-form"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="shop-announcement-group-button"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="shop-announcement-contact-button"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="shop-announcement-enabled-button"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="shop-announcement-live-preview"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="shop-announcement-save-button"]').exists()).toBe(false)
  })

  it('loads enabled content and contact configuration', async () => {
    mockConfigResponse({
      enabled: true,
      title: '店铺公告',
      content: '今晚维护',
      contact_enabled: true,
      contact_mode: 'link',
      contact_label: '联系客服',
      contact_value: 'https://example.com/support',
    })
    const wrapper = await mountPanel()

    expect(wrapper.get('[data-testid="shop-announcement-enabled-button"]').attributes('aria-pressed')).toBe('true')
    const content = wrapper.get('[data-testid="shop-announcement-rich-editor-input"]').element as HTMLElement
    expect(content.innerHTML).toContain('今晚维护')
    expect(wrapper.get('[data-testid="shop-announcement-contact-value-input"]').element).toHaveProperty('value', 'https://example.com/support')
  })

  it('automatically saves a valid enabled announcement after editing pauses', async () => {
    vi.useFakeTimers()
    const wrapper = await mountPanel()

    await wrapper.get('[data-testid="shop-announcement-enabled-button"]').trigger('click')
    const editor = wrapper.get('[data-testid="shop-announcement-rich-editor-input"]')
    editor.element.innerHTML = '<p><strong>实时公告</strong></p>'
    await editor.trigger('input')

    await vi.advanceTimersByTimeAsync(700)
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/apps/app-1/shop-announcement', {
      enabled: true,
      title: '',
      content: '<p><strong>实时公告</strong></p>',
      contact_enabled: false,
      contact_mode: 'link',
      contact_label: '联系客服',
      contact_value: '',
    })
  })

  it('does not save an enabled announcement before it has valid content or contact information', async () => {
    vi.useFakeTimers()
    const wrapper = await mountPanel()

    await wrapper.get('[data-testid="shop-announcement-enabled-button"]').trigger('click')
    await vi.advanceTimersByTimeAsync(700)

    expect(mockedApiPut).not.toHaveBeenCalled()
  })

  it('renders upload controls and uploads the configured contact image', async () => {
    mockConfigResponse({ contact_enabled: true, contact_mode: 'upload' })
    const wrapper = await mountPanel()

    expect(wrapper.find('[data-testid="shop-announcement-upload-row"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="shop-announcement-url-row"]').exists()).toBe(false)

    const file = new File(['fake-png'], 'qr.png', { type: 'image/png' })
    Object.defineProperty(wrapper.get('[data-testid="shop-announcement-upload-input"]').element, 'files', {
      value: [file],
    })
    await wrapper.get('[data-testid="shop-announcement-upload-input"]').trigger('change')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith(
      '/apps/app-1/shop-announcement/qr',
      expect.any(FormData),
      expect.objectContaining({ headers: { 'Content-Type': 'multipart/form-data' } }),
    )
    expect(toastMocks.success).toHaveBeenCalledWith('图片已上传')
  })

  it('shows the embedded load error state', async () => {
    mockedApiGet.mockRejectedValue({ response: { data: { error: '读取失败' } } })
    const wrapper = await mountPanel()

    expect(wrapper.text()).toContain('商城公告配置暂时不可用')
    expect(wrapper.find('[data-testid="shop-announcement-form"]').exists()).toBe(false)
  })
})
