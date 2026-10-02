import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import StoreLinks from './StoreLinks.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { StoreLinkList } from '@/types/storeLink'

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }

vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
vi.mock('qrcode', () => ({ default: { toDataURL: vi.fn(async () => 'data:image/png;base64,UVI=') } }))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogDescription: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)

const OWNER_ID = 'stOwner7xKp2mQ9wRt'
const ZHANG_ID = 'stZhang4tYb8NcD3f'

function linkList(overrides: Partial<StoreLinkList> = {}): StoreLinkList {
  return {
    items: [
      { store_id: OWNER_ID, agent_id: '', agent_name: '', url: `/store/${OWNER_ID}`, created_at: '2026-09-01T08:00:00Z' },
      { store_id: ZHANG_ID, agent_id: 'agent-zhang', agent_name: '张三', url: `https://store.example.com/store/${ZHANG_ID}`, created_at: '2026-09-20T08:00:00Z' }
    ],
    unlinked_agents: [{ agent_id: 'agent-li', name: '李四' }],
    store_enabled: true,
    ...overrides
  }
}

function mockList(list: StoreLinkList = linkList()) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/lines/app-1/store-links') return { data: structuredClone(list) }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedPost.mockResolvedValue({ data: {} })
}

function setupStores(appId: string | null) {
  useUserStore().setLogin('admin-token', { username: 'owner', role: 'admin' })
  const store = useAppStore()
  store.apps = appId ? [{ app_id: appId, name: 'Line', status: 'active' }] : []
  store.setCurrentApp(appId)
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(StoreLinks, {
    attachTo: document.body,
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } }
  })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function bodyButton(text: string) {
  const button = Array.from(document.querySelectorAll('button')).find(item => item.textContent?.trim() === text)
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

describe('StoreLinks', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockList()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('lists the owner first, then the agents with links, then the agents without one', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/lines/app-1/store-links')
    const rows = wrapper.findAll('[data-testid="store-link-row"]')
    expect(rows.map(row => row.get('[data-testid="store-link-name"]').text())).toEqual(['会长（我）', '张三', '李四'])

    // A bare path gets the console's origin; a public base URL is kept as is.
    expect(rows[0]!.get('[data-testid="store-link-url"]').text()).toBe(`${window.location.origin}/store/${OWNER_ID}`)
    expect(rows[1]!.get('[data-testid="store-link-url"]').text()).toBe(`https://store.example.com/store/${ZHANG_ID}`)
    expect(rows[1]!.get('[data-testid="middle-ellipsis-head"]').classes()).toContain('truncate')

    // The owner's link is only replaced: the take-back slot stays empty so the buttons line up.
    expect(rows[0]!.find('[data-testid="store-link-retire"]').exists()).toBe(false)
    expect(rows[0]!.find('[data-testid="store-link-retire-slot"]').exists()).toBe(true)
    expect(rows[1]!.find('[data-testid="store-link-retire"]').exists()).toBe(true)

    expect(rows[2]!.get('[data-testid="store-link-unopened"]').text()).toBe('未开')
    expect(rows[2]!.get('[data-testid="store-link-open"]').text()).toContain('开链接')
    expect(rows[2]!.find('[data-testid="store-link-copy"]').exists()).toBe(false)

    expect(document.querySelector('[data-testid="store-links-footer-count"]')?.textContent?.replace(/\s+/g, '')).toBe('共2条在用链接')
    expect(wrapper.find('[data-testid="store-links-store-off"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="store-links-no-agents"]').exists()).toBe(false)
  })

  it('opens a link for an agent at once, without a confirmation', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="store-link-open"]').trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/lines/app-1/store-links', { agent_id: 'agent-li' })
    expect(toast.success).toHaveBeenCalledWith('已给李四开了链接')
    expect(mockedGet).toHaveBeenCalledTimes(2)
  })

  it('replaces a link after saying the old one moves to the new', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()
    const rows = wrapper.findAll('[data-testid="store-link-row"]')

    await rows[0]!.get('[data-testid="store-link-rotate"]').trigger('click')
    await flushPromises()
    const dialog = document.querySelector('[data-testid="store-link-rotate-dialog"]')
    expect(dialog?.textContent).toContain('换掉你自己的链接')
    expect(dialog?.textContent).toContain('旧链接仍能打开，会自动跳到新链接；已带来的客户与佣金不受影响')
    bodyButton('取消').click()
    await flushPromises()

    await rows[1]!.get('[data-testid="store-link-rotate"]').trigger('click')
    await flushPromises()
    expect(document.querySelector('[data-testid="store-link-rotate-dialog"]')?.textContent).toContain('换掉「张三」的链接')
    bodyButton('换链接').click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith(`/lines/app-1/store-links/${ZHANG_ID}/rotate`)
    expect(toast.success).toHaveBeenCalledWith('已换成新链接')
    expect(document.querySelector('[data-testid="store-link-rotate-dialog"]')).toBeNull()
  })

  it('takes back a link, and refreshes with a notice when someone changed it meanwhile', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="store-link-retire"]').trigger('click')
    await flushPromises()
    const dialog = document.querySelector('[data-testid="store-link-retire-dialog"]')
    expect(dialog?.textContent).toContain('收回「张三」的链接')
    expect(dialog?.textContent).toContain('从他的链接进来的单不再记给他，旧链接跳到你的链接；已带来的客户与佣金照算')

    mockedPost.mockRejectedValueOnce({ response: { status: 409, data: { error: '这条链接已经换过或收回了' } } })
    bodyButton('收回').click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith(`/lines/app-1/store-links/${ZHANG_ID}/retire`)
    expect(toast.warning).toHaveBeenCalledWith('这条链接刚被改过')
    expect(toast.success).not.toHaveBeenCalledWith('已收回张三的链接')
    expect(mockedGet).toHaveBeenCalledTimes(2)
    expect(document.querySelector('[data-testid="store-link-retire-dialog"]')).toBeNull()

    await wrapper.get('[data-testid="store-link-retire"]').trigger('click')
    await flushPromises()
    bodyButton('收回').click()
    await flushPromises()
    expect(toast.success).toHaveBeenCalledWith('已收回张三的链接')
  })

  it('shows the QR code with the full address to copy or save', async () => {
    setupStores('app-1')
    const writeText = vi.fn(async () => undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    const wrapper = await mountPage()

    await wrapper.findAll('[data-testid="store-link-qr"]')[1]!.trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="store-link-qr-owner"]').text()).toContain('张三')
    expect(wrapper.get('[data-testid="store-link-qr-image"]').attributes('src')).toBe('data:image/png;base64,UVI=')
    expect(wrapper.get('[data-testid="store-link-qr-url"]').text()).toBe(`https://store.example.com/store/${ZHANG_ID}`)
    await wrapper.get('[data-testid="store-link-qr-copy"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(`https://store.example.com/store/${ZHANG_ID}`)
    expect(toast.success).toHaveBeenCalledWith('已复制链接')
    expect(wrapper.get('[data-testid="store-link-qr-download"]').attributes('disabled')).toBeUndefined()
  })

  it('says when the store is closed and when there are no agents yet', async () => {
    setupStores('app-1')
    mockList(linkList({ items: linkList().items.slice(0, 1), unlinked_agents: [], store_enabled: false }))
    const wrapper = await mountPage()

    expect(wrapper.findAll('[data-testid="store-link-row"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="store-links-store-off"]').text()).toContain('这条线的商城没开，买家打开链接看不到商品')
    expect(wrapper.get('[data-testid="store-links-no-agents"]').text()).toBe('还没有游商，可到游商管理开账号')
    expect(wrapper.get('[data-testid="store-links-no-agents"] a').attributes('href')).toBe('/agent/list')
  })

  it('asks for a line first when there is none', async () => {
    setupStores(null)
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="store-links-empty-lines"]').text()).toContain('还没有软件线，请先创建应用')
    expect(mockedGet).not.toHaveBeenCalled()
  })

  it('shows only the error on a failed first load and keeps the last list when a refresh fails', async () => {
    setupStores('app-1')
    mockedGet.mockRejectedValueOnce({ response: { status: 500, data: { error: '数据库忙' } } })
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="store-links-card"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('专属链接暂时不可用')

    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="store-link-row"]')).toHaveLength(3)

    mockedGet.mockRejectedValueOnce({ response: { status: 500, data: { error: '数据库忙' } } })
    const refresh = Array.from(document.querySelectorAll('button')).find(button => button.textContent?.trim() === '刷新')!
    refresh.click()
    await flushPromises()
    expect(wrapper.findAll('[data-testid="store-link-row"]')).toHaveLength(3)
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的专属链接')
  })
})
