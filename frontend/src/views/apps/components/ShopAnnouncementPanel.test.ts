import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import ShopAnnouncementPanel from './ShopAnnouncementPanel.vue'
import api from '@/lib/axios'

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn()
  }
}))

const toastMocks = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  enabled: vi.fn(),
  disabled: vi.fn()
}

vi.mock('@/composables/useToast', () => ({
  useToast: () => toastMocks
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPut = vi.mocked(api.put)
const mockedApiPost = vi.mocked(api.post)

async function mountPanel() {
  const wrapper = mount(ShopAnnouncementPanel, {
    props: { appId: 'app-1' },
    attachTo: document.body
  })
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
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiPost.mockResolvedValue({ data: { url: '/api/shop/announcement/asset/app-1/qr_1.png' } })
})

describe('ShopAnnouncementPanel', () => {
  it('loads config and renders disabled state by default', async () => {
    const wrapper = await mountPanel()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1/shop-announcement')
    expect(wrapper.find('[data-testid="shop-announcement-live-preview"]').exists()).toBe(true)
    expect(wrapper.find('form[data-testid="shop-announcement-form"]').exists()).toBe(true)
  })

  it('renders loaded enabled config with contact fields', async () => {
    mockConfigResponse({
      enabled: true,
      title: '店铺公告',
      content: '今晚维护',
      contact_enabled: true,
      contact_mode: 'link',
      contact_label: '联系客服',
      contact_value: 'https://example.com/support'
    })
    const wrapper = await mountPanel()

    expect(wrapper.get('[data-testid="shop-announcement-preview-status"]').text()).toBe('游客可见')
    const content = wrapper.get('[data-testid="shop-announcement-rich-editor-input"]').element as HTMLElement
    expect(content.innerHTML).toContain('今晚维护')
    expect(wrapper.find('[data-testid="shop-announcement-contact-mode-row"]').exists()).toBe(true)
    const value = wrapper.get('[data-testid="shop-announcement-contact-value-input"]').element as HTMLInputElement
    expect(value.value).toBe('https://example.com/support')
  })

  it('renders a full-width live preview and updates rich text locally', async () => {
    const wrapper = await mountPanel()

    expect(wrapper.find('[data-testid="shop-announcement-live-preview"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="shop-announcement-content-card"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="shop-announcement-contact-card"]').exists()).toBe(true)

    await wrapper.get('[data-testid="shop-announcement-enabled-switch"]').trigger('click')
    const editor = wrapper.get('[data-testid="shop-announcement-rich-editor-input"]')
    editor.element.innerHTML = '<p><strong>实时预览</strong></p>'
    await editor.trigger('input')
    await flushPromises()

    expect(wrapper.get('[data-testid="shop-announcement-preview-body"] strong').text()).toBe('实时预览')
    expect(mockedApiPut).not.toHaveBeenCalled()
  })

  it('blocks save when enabled but content and contact are both empty', async () => {
    const wrapper = await mountPanel()

    await wrapper.get('[data-testid="shop-announcement-enabled-switch"]').trigger('click')
    await wrapper.get('form[data-testid="shop-announcement-form"]').trigger('submit')
    await flushPromises()

    expect(toastMocks.warning).toHaveBeenCalledWith('启用时至少填写公告正文或有效联系方式')
    expect(mockedApiPut).not.toHaveBeenCalled()
  })

  it('saves payload and reports enabled toast', async () => {
    const wrapper = await mountPanel()

    await wrapper.get('[data-testid="shop-announcement-enabled-switch"]').trigger('click')
    const editor = wrapper.get('[data-testid="shop-announcement-rich-editor-input"]')
    editor.element.innerHTML = '维护通知：今晚 22:00'
    await editor.trigger('input')
    await wrapper.get('form[data-testid="shop-announcement-form"]').trigger('submit')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/apps/app-1/shop-announcement', {
      enabled: true,
      title: '',
      content: '维护通知：今晚 22:00',
      contact_enabled: false,
      contact_mode: 'link',
      contact_label: '',
      contact_value: ''
    })
    expect(toastMocks.enabled).toHaveBeenCalledWith('商城公告已启用')
  })

  it('shows error toast when save fails', async () => {
    mockedApiPut.mockRejectedValue({ response: { data: { error: '公告内容或联系方式无效' } } })
    const wrapper = await mountPanel()

    await wrapper.get('[data-testid="shop-announcement-enabled-switch"]').trigger('click')
    const editor = wrapper.get('[data-testid="shop-announcement-rich-editor-input"]')
    editor.element.innerHTML = '正文'
    await editor.trigger('input')
    await wrapper.get('form[data-testid="shop-announcement-form"]').trigger('submit')
    await flushPromises()

    expect(toastMocks.error).toHaveBeenCalled()
  })

  it('toggles contact block and switches modes', async () => {
    const wrapper = await mountPanel()

    // 默认联系客服关闭：方式选择不可见
    expect(wrapper.find('[data-testid="shop-announcement-contact-mode-row"]').exists()).toBe(false)

    await wrapper.get('[data-testid="shop-announcement-contact-switch"]').trigger('click')
    expect(wrapper.find('[data-testid="shop-announcement-contact-mode-row"]').exists()).toBe(true)
    // 默认 link 模式 → URL 输入
    expect(wrapper.find('[data-testid="shop-announcement-url-row"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="shop-announcement-upload-row"]').exists()).toBe(false)

    // 切换到上传模式 → 上传按钮，无 URL 输入
    await wrapper.get('[data-testid="shop-announcement-contact-mode-upload"]').trigger('click')
    expect(wrapper.find('[data-testid="shop-announcement-upload-row"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="shop-announcement-url-row"]').exists()).toBe(false)
  })

  it('uploads QR image and stores returned url', async () => {
    const wrapper = await mountPanel()

    await wrapper.get('[data-testid="shop-announcement-contact-switch"]').trigger('click')
    await wrapper.get('[data-testid="shop-announcement-contact-mode-upload"]').trigger('click')

    const file = new File(['fake-png'], 'qr.png', { type: 'image/png' })
    Object.defineProperty(wrapper.get('[data-testid="shop-announcement-upload-input"]').element, 'files', {
      value: [file]
    })
    await wrapper.get('[data-testid="shop-announcement-upload-input"]').trigger('change')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith(
      '/apps/app-1/shop-announcement/qr',
      expect.any(FormData),
      expect.objectContaining({ headers: { 'Content-Type': 'multipart/form-data' } })
    )
    expect(toastMocks.success).toHaveBeenCalledWith('图片已上传')
  })

  it('shows load error state', async () => {
    mockedApiGet.mockRejectedValue({ response: { data: { error: '读取失败' } } })
    const wrapper = await mountPanel()

    expect(wrapper.text()).toContain('商城公告配置暂时不可用')
    expect(wrapper.find('form[data-testid="shop-announcement-form"]').exists()).toBe(false)
  })
})
