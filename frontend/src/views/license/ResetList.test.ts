import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ResetList from './ResetList.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  processing: vi.fn(),
  rejected: vi.fn()
}

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    put: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return {
    ...actual,
    useDebounceFn: (fn: () => void) => fn
  }
})

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<button type="button"><slot /></button>' },
  DropdownMenuTrigger: { template: '<div><slot /></div>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPut = vi.mocked(api.put)

interface ResetRequestFixture {
  id: number
  user_id: string
  username: string
  old_device: string
  old_device_type: 'mobile' | 'desktop' | 'laptop'
  new_device: string
  new_device_type: 'mobile' | 'desktop' | 'laptop'
  reason: string
  status: 'pending' | 'approved' | 'rejected'
  created_at: string
  processed_at: string | null
  processed_by: string | null
}

const requests: ResetRequestFixture[] = [
  {
    id: 101,
    user_id: 'user-1',
    username: 'alpha',
    old_device: 'Old PC',
    old_device_type: 'desktop',
    new_device: 'New Laptop',
    new_device_type: 'laptop',
    reason: '设备损坏',
    status: 'pending',
    created_at: '2026-01-01T00:00:00Z',
    processed_at: null,
    processed_by: null
  },
  {
    id: 102,
    user_id: 'user-2',
    username: 'bravo',
    old_device: 'Old Phone',
    old_device_type: 'mobile',
    new_device: 'New Phone',
    new_device_type: 'mobile',
    reason: '更换手机',
    status: 'approved',
    created_at: '2026-01-02T00:00:00Z',
    processed_at: '2026-01-02T03:04:00Z',
    processed_by: 'admin'
  },
  {
    id: 103,
    user_id: 'user-3',
    username: 'charlie',
    old_device: 'Office PC',
    old_device_type: 'desktop',
    new_device: 'Home PC',
    new_device_type: 'desktop',
    reason: '临时切换设备',
    status: 'rejected',
    created_at: '2026-01-03T00:00:00Z',
    processed_at: '2026-01-03T03:04:00Z',
    processed_by: 'admin'
  }
]

async function mountResetList() {
  const wrapper = mount(ResetList, {
    attachTo: document.body
  })
  await flushPromises()
  return wrapper
}

function setupCurrentApp(currentAppId: string | null) {
  const appStore = useAppStore()
  appStore.setCurrentApp(currentAppId)
}

function mockResetResponses(items = requests) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'logs/unbind') {
      return Promise.resolve({ data: { items } })
    }
    return Promise.resolve({ data: {} })
  })
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#reset-search')
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (button) return button
  const teleportedButton = Array.from(document.body.querySelectorAll('button'))
    .find(item => item.textContent?.includes(text))
  if (!teleportedButton) throw new Error(`Button not found: ${text}`)
  return new DOMWrapper(teleportedButton)
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

describe('ResetList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResetResponses()
    mockedApiPut.mockResolvedValue({ data: {} })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('does not request reset data and shows app selection empty state without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountResetList()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无换机申请，请先创建应用')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
  })

  it('loads reset requests with current app', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountResetList()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/unbind', {
      params: {
        app_id: 'app-1'
      }
    })
    const refreshButton = buttonByText(wrapper, '刷新').element
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)
    expect(searchInput(wrapper).classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="reset-status-filter-select"]').classes()).toEqual(expect.arrayContaining([
      'w-24',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('[data-testid="reset-status-filter-select"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('label[for="reset-status-filter"]').text()).toBe('筛选换机状态')
    expect(wrapper.get('[data-testid="reset-status-filter-select"]').attributes('aria-labelledby')).toBe('reset-status-filter-label')
    expect(wrapper.get('[data-testid="reset-status-filter-tabs"]').classes()).toContain('hexlm-filter-tabs-list')
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('Old PC')
    expect(wrapper.text()).toContain('New Laptop')
    expect(wrapper.text()).toContain('设备损坏')
    expect(wrapper.get('[data-testid="reset-list-page"]').classes()).toEqual(expect.arrayContaining([
      'overflow-hidden',
      'p-3',
      'md:p-4'
    ]))
    expect(wrapper.get('[data-testid="reset-list-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      '-mx-3',
      'overflow-y-auto',
      'px-3',
      'md:-mx-4',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="reset-list-content"]').classes()).toContain('space-y-3')
  })

  it('reloads reset requests with keyword and status filters', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountResetList()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('alpha')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/unbind', {
      params: {
        app_id: 'app-1',
        keyword: 'alpha'
      }
    })

    await wrapper.get('[data-testid="reset-status-filter-chip-rejected"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/unbind', {
      params: {
        app_id: 'app-1',
        status: 'rejected',
        keyword: 'alpha'
      }
    })
  })

  it('renders pending approved and rejected request states', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountResetList()

    expect(wrapper.text()).toContain('待审核')
    expect(wrapper.text()).toContain('已通过')
    expect(wrapper.text()).toContain('已拒绝')
    expect(wrapper.text()).toContain('bravo')
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('charlie')
  })

  it('opens detail and approves a pending request', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountResetList()
    mockedApiGet.mockClear()

    await buttonByText(wrapper, '查看详情').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('换机申请详情')
    expect(wrapper.text()).toContain('用户ID')
    expect(wrapper.get('[data-testid="reset-detail-fields"]').classes()).toContain('sm:grid-cols-2')
    expect(wrapper.get('[data-testid="reset-detail-footer"]').classes()).toContain('sm:border-t')

    await exactButtonByText(wrapper, '通过').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确认通过换机申请')
    expect(wrapper.text()).toContain('批准后旧设备绑定将被解除')
    expect(wrapper.get('[data-testid="reset-decision-panel"]').classes()).toContain('sm:border-0')
    expect(wrapper.get('[data-testid="reset-decision-actions"]').classes()).toEqual(expect.arrayContaining(['sm:ml-auto', 'sm:shrink-0']))

    await exactButtonByText(wrapper, '确认通过').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/logs/unbind/101/approve')
    expect(toast.success).toHaveBeenCalledWith('已批准换机申请')
    expect(mockedApiGet).toHaveBeenCalledWith('logs/unbind', {
      params: {
        app_id: 'app-1'
      }
    })
  })

  it('rejects a pending request', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountResetList()
    mockedApiGet.mockClear()

    await exactButtonByText(wrapper, '拒绝').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确认拒绝换机申请')
    expect(wrapper.text()).toContain('拒绝后用户仍会保留当前设备绑定')
    expect(mockedApiPut).not.toHaveBeenCalled()

    await exactButtonByText(wrapper, '确认拒绝').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/logs/unbind/101/reject')
    expect(toast.rejected).toHaveBeenCalledWith('已拒绝换机申请')
    expect(mockedApiGet).toHaveBeenCalledWith('logs/unbind', {
      params: {
        app_id: 'app-1'
      }
    })
  })

  it('shows error and does not reload when approving a request fails', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountResetList()
    mockedApiGet.mockClear()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '通过失败' } } })

    await exactButtonByText(wrapper, '通过').trigger('click')
    await flushPromises()
    await exactButtonByText(wrapper, '确认通过').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/logs/unbind/101/approve')
    expect(toast.error).toHaveBeenCalledWith('通过失败')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('确认通过换机申请')
    expect(exactButtonByText(wrapper, '确认通过').attributes('disabled')).toBeUndefined()
  })

  it('shows error and does not reload when rejecting a request fails', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountResetList()
    mockedApiGet.mockClear()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '拒绝失败' } } })

    await exactButtonByText(wrapper, '拒绝').trigger('click')
    await flushPromises()
    await exactButtonByText(wrapper, '确认拒绝').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/logs/unbind/101/reject')
    expect(toast.error).toHaveBeenCalledWith('拒绝失败')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('确认拒绝换机申请')
    expect(exactButtonByText(wrapper, '确认拒绝').attributes('disabled')).toBeUndefined()
  })

  it('disables reset decision confirmation while request is pending and prevents duplicate submissions', async () => {
    setupCurrentApp('app-1')
    let resolveApprove: (value: { data: Record<string, never> }) => void = () => undefined
    mockedApiPut.mockReturnValue(new Promise(resolve => {
      resolveApprove = resolve
    }))
    const wrapper = await mountResetList()

    await exactButtonByText(wrapper, '通过').trigger('click')
    await flushPromises()

    await exactButtonByText(wrapper, '确认通过').trigger('click')
    await exactButtonByText(wrapper, '确认通过').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledTimes(1)
    expect(exactButtonByText(wrapper, '取消').attributes('disabled')).toBeDefined()
    expect(exactButtonByText(wrapper, '确认通过').attributes('disabled')).toBeDefined()

    resolveApprove({ data: {} })
    await flushPromises()

    expect(wrapper.text()).not.toContain('确认通过换机申请')
  })

  it('shows error state and toast when request list fails', async () => {
    setupCurrentApp('app-1')
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'logs/unbind') {
        return Promise.reject({ response: { data: { message: '换机申请失败' } } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountResetList()

    expect(wrapper.text()).toContain('换机申请暂时不可用')
    expect(wrapper.text()).toContain('换机申请失败')
    expect(toast.error).toHaveBeenCalledWith('换机申请失败')
  })

  it('shows empty state when request list is empty', async () => {
    setupCurrentApp('app-1')
    mockResetResponses([])
    const wrapper = await mountResetList()

    expect(wrapper.text()).toContain('暂无换机申请')
  })

  it('refreshes requests successfully', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountResetList()
    mockedApiGet.mockClear()

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/unbind', {
      params: {
        app_id: 'app-1'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('换机申请已刷新')
  })

  it('keeps cached requests and shows stale alert when refresh fails', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountResetList()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'logs/unbind') {
        return Promise.reject({ response: { data: { message: '刷新换机失败' } } })
      }
      return Promise.resolve({ data: {} })
    })

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的换机申请')
    expect(wrapper.text()).toContain('alpha')
    expect(toast.error).toHaveBeenCalledWith('刷新换机失败')
  })

  it('reloads requests when current app changes', async () => {
    setupCurrentApp('app-1')
    await mountResetList()
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/unbind', {
      params: {
        app_id: 'app-2'
      }
    })
  })
})
