import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import AppAnnouncement from './AppAnnouncement.vue'
import api from '@/lib/axios'

const routerMocks = vi.hoisted(() => ({
  route: { query: {} as Record<string, string> },
  push: vi.fn()
}))

const toast = { success: vi.fn(), error: vi.fn() }

vi.mock('vue-router', () => ({
  useRoute: () => routerMocks.route,
  useRouter: () => ({ push: routerMocks.push })
}))

vi.mock('@/lib/axios', () => ({ default: { get: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

vi.mock('./components/ShopAnnouncementPanel.vue', () => ({
  default: { name: 'ShopAnnouncementPanel', props: ['appId'], template: '<div data-testid="shop-panel">{{ appId }}</div>' }
}))

const mockedGet = vi.mocked(api.get)

describe('AppAnnouncement', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    routerMocks.route.query = {}
  })

  it('shows the store notice of the line in the address', async () => {
    routerMocks.route.query = { id: 'app-1' }
    mockedGet.mockResolvedValue({ data: { app_id: 'app-1', name: '绘图工坊' } })
    const wrapper = mount(AppAnnouncement)
    await flushPromises()

    expect(mockedGet).toHaveBeenCalledWith('/apps/app-1')
    expect(wrapper.get('[data-testid="announcement-title"]').text()).toBe('商城公告: 绘图工坊')
    expect(wrapper.get('[data-testid="shop-panel"]').text()).toBe('app-1')
    // In-client messages moved to the message push page: nothing here sends them any more.
    expect(wrapper.text()).not.toContain('发布公告')
  })

  it('goes back to the overview without a line', async () => {
    mount(AppAnnouncement)
    await flushPromises()

    expect(routerMocks.push).toHaveBeenCalledWith('/dashboard/overview')
    expect(mockedGet).not.toHaveBeenCalled()
  })

  it('says so when the line cannot be read', async () => {
    routerMocks.route.query = { id: 'app-1' }
    mockedGet.mockRejectedValue(new Error('down'))
    const wrapper = mount(AppAnnouncement)
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('获取应用信息失败')
    expect(wrapper.find('[data-testid="shop-panel"]').exists()).toBe(false)
  })
})
