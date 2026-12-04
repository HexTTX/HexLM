import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import StoreNotice from './StoreNotice.vue'
import StoreNoticeEditor from './components/StoreNoticeEditor.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { StoreNoticeResponse } from '@/types/storeNotice'

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }
const confirm = vi.fn(async () => true)
const routeGuards = vi.hoisted(() => ({ leave: null as null | (() => Promise<boolean> | boolean) }))

vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), put: vi.fn(), post: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
vi.mock('@/composables/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
vi.mock('vue-router', () => ({ onBeforeRouteLeave: (guard: () => Promise<boolean> | boolean) => { routeGuards.leave = guard } }))

const mockedGet = vi.mocked(api.get)
const mockedPut = vi.mocked(api.put)
const mockedPost = vi.mocked(api.post)

function savedNotice(overrides: Partial<StoreNoticeResponse> = {}): StoreNoticeResponse {
  return {
    enabled: true,
    title: '售后说明',
    content: '<p>七天内可退</p>',
    contact_enabled: true,
    contact_mode: 'link',
    contact_label: '',
    contact_value: 'https://example.com/help',
    updated_at: '2026-10-03T08:00:00Z',
    market_enabled: true,
    ...overrides,
  }
}

function setupStores(appId: string | null) {
  useUserStore().setLogin('admin-token', { username: 'owner', role: 'admin' })
  const store = useAppStore()
  store.apps = appId ? [{ app_id: appId, name: 'Line', status: 'active' }] : []
  store.setCurrentApp(appId)
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(StoreNotice, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function footerButton(testId: string) {
  const button = document.querySelector<HTMLButtonElement>(`[data-testid="${testId}"]`)
  if (!button) throw new Error(`Button not found: ${testId}`)
  return button
}

describe('StoreNotice', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    routeGuards.leave = null
    mockedGet.mockResolvedValue({ data: savedNotice() })
    setupStores('app-1')
    URL.createObjectURL = vi.fn(() => 'blob:local-picture')
    URL.revokeObjectURL = vi.fn()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
  })

  it('reads the line notice and previews it in a dialog on click', async () => {
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/lines/app-1/store-notice')
    expect((wrapper.get('[data-testid="store-notice-title-input"]').element as HTMLInputElement).value).toBe('售后说明')
    expect(wrapper.get('[data-testid="store-notice-title-count"]').text()).toBe('4 / 200')
    expect(wrapper.get('[data-testid="store-notice-text-count"]').text()).toBe('已写 5 / 5000 字')
    expect(document.querySelector('[data-testid="store-notice-preview"]')).toBeNull()

    footerButton('store-notice-preview-open').click()
    await flushPromises()
    const preview = document.querySelector('[data-testid="store-notice-preview"]')!
    expect(preview.querySelector('[data-testid="store-notice-title"]')?.textContent).toBe('售后说明')
    expect(preview.querySelector('[data-testid="store-notice-body"]')?.textContent).toBe('七天内可退')
    expect(preview.querySelector('[data-testid="store-contact-link"]')?.textContent?.trim()).toBe('联系客服')
    expect(wrapper.find('[data-testid="store-notice-store-off"]').exists()).toBe(false)
    expect(footerButton('store-notice-save').disabled).toBe(true)
    expect(footerButton('store-notice-discard').disabled).toBe(true)
  })

  it('keeps nothing until saved, then sends the whole notice', async () => {
    mockedPut.mockResolvedValue({ data: savedNotice({ title: '新标题', contact_label: '加入群聊' }) })
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="store-notice-title-input"]').setValue(' 新标题 ')
    await wrapper.get('[data-testid="store-notice-label"]').setValue('加入群聊')
    footerButton('store-notice-preview-open').click()
    await flushPromises()
    expect(document.querySelector('[data-testid="store-notice-preview"] [data-testid="store-contact-link"]')?.textContent?.trim()).toBe('加入群聊')
    expect(mockedPut).not.toHaveBeenCalled()
    expect(footerButton('store-notice-save').disabled).toBe(false)

    footerButton('store-notice-save').click()
    await flushPromises()
    expect(mockedPut).toHaveBeenCalledWith('/lines/app-1/store-notice', {
      enabled: true, title: '新标题', content: '<p>七天内可退</p>', contact_enabled: true, contact_mode: 'link',
      contact_label: '加入群聊', contact_value: 'https://example.com/help',
    })
    expect(toast.success).toHaveBeenCalledWith('商城公告已保存')
    expect(footerButton('store-notice-save').disabled).toBe(true)
  })

  it('says what stops a save before sending it', async () => {
    const wrapper = await mountPage()

    wrapper.findComponent(StoreNoticeEditor).vm.$emit('update:modelValue', '')
    await wrapper.get('[data-testid="store-notice-contact-enabled"]').trigger('click')
    await flushPromises()
    footerButton('store-notice-save').click()
    await flushPromises()
    expect(toast.warning).toHaveBeenCalledWith('公告开着要有正文或客服入口')
    expect(mockedPut).not.toHaveBeenCalled()
    footerButton('store-notice-preview-open').click()
    await flushPromises()
    expect(document.querySelector('[data-testid="store-notice-preview-empty"]')?.textContent).toBe('还没有正文或客服入口')

    await wrapper.get('[data-testid="store-notice-contact-enabled"]').trigger('click')
    await wrapper.get('[data-testid="store-notice-value"]').setValue('javascript:alert(1)')
    expect(wrapper.get('[data-testid="store-notice-contact-problem"]').text()).toBe('地址要以 http:// 或 https:// 开头')

    await wrapper.get('[data-testid="store-notice-title-input"]').setValue('标'.repeat(201))
    expect(wrapper.get('[data-testid="store-notice-title-count"]').classes()).toContain('text-destructive')
  })

  it('uploads a contact picture and previews it from the browser until saved', async () => {
    mockedPost.mockResolvedValue({ data: { url: '/api/store/notice-image/0123456789abcdef0123456789abcdef.png' } })
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="store-notice-mode-upload"]').trigger('click')
    expect(wrapper.find('[data-testid="store-notice-upload-thumb"]').exists()).toBe(false)
    const input = wrapper.get('[data-testid="store-notice-file"]')
    const picture = new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], 'qr.png', { type: 'image/png' })
    Object.defineProperty(input.element, 'files', { value: [picture], configurable: true })
    await input.trigger('change')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/lines/app-1/store-notice/image', expect.any(FormData))
    expect(wrapper.get('[data-testid="store-notice-upload-thumb"]').attributes('src')).toBe('blob:local-picture')
    expect(toast.success).toHaveBeenCalledWith('图片已上传，保存后买家才看得到')

    const gif = new File(['GIF89a'], 'qr.gif', { type: 'image/gif' })
    Object.defineProperty(input.element, 'files', { value: [gif], configurable: true })
    await input.trigger('change')
    expect(toast.warning).toHaveBeenCalledWith('只收 png、jpg、webp 图片')
    expect(mockedPost).toHaveBeenCalledTimes(1)
  })

  it('confirms before leaving with changes and before throwing them away', async () => {
    const wrapper = await mountPage()
    expect(await routeGuards.leave?.()).toBe(true)
    expect(confirm).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="store-notice-title-input"]').setValue('改了')
    confirm.mockResolvedValueOnce(false)
    expect(await routeGuards.leave?.()).toBe(false)

    footerButton('store-notice-discard').click()
    await flushPromises()
    expect((wrapper.get('[data-testid="store-notice-title-input"]').element as HTMLInputElement).value).toBe('售后说明')
  })

  it('asks before switching lines with changes and stays on the line when told to', async () => {
    const store = useAppStore()
    store.apps = [{ app_id: 'app-1', name: 'Line', status: 'active' }, { app_id: 'app-2', name: 'Other', status: 'active' }]
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="store-notice-title-input"]').setValue('改了')

    confirm.mockResolvedValueOnce(false)
    store.setCurrentApp('app-2')
    await flushPromises()
    expect(confirm).toHaveBeenCalledWith(expect.objectContaining({ title: '切换软件线' }))
    expect(store.currentAppId).toBe('app-1')
    expect(mockedGet).not.toHaveBeenCalledWith('/lines/app-2/store-notice')
    expect((wrapper.get('[data-testid="store-notice-title-input"]').element as HTMLInputElement).value).toBe('改了')

    confirm.mockResolvedValueOnce(true)
    store.setCurrentApp('app-2')
    await flushPromises()
    expect(mockedGet).toHaveBeenCalledWith('/lines/app-2/store-notice')
    expect((wrapper.get('[data-testid="store-notice-title-input"]').element as HTMLInputElement).value).toBe('售后说明')

    // Without changes the switch just loads the other line.
    confirm.mockClear()
    store.setCurrentApp('app-1')
    await flushPromises()
    expect(confirm).not.toHaveBeenCalled()
    expect(mockedGet).toHaveBeenLastCalledWith('/lines/app-1/store-notice')
  })

  it('warns about a closed store and covers the empty and failed states', async () => {
    mockedGet.mockResolvedValueOnce({ data: savedNotice({ market_enabled: false }) })
    expect((await mountPage()).get('[data-testid="store-notice-store-off"]').text()).toContain('买家看不到公告')

    mockedGet.mockRejectedValueOnce(new Error('down'))
    expect((await mountPage()).text()).toContain('商城公告暂时不可用')

    setupStores(null)
    expect((await mountPage()).get('[data-testid="store-notice-empty-lines"]').text()).toContain('还没有软件线，请先创建应用')
  })
})
