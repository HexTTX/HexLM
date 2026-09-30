/******************************************************************************
 *  File: frontend/src/views/agent/AgentList.test.ts
 *  Description: Frontend module for AgentList test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setListViewport } from '@/test/listViewport'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ref } from 'vue'
import AgentList from './AgentList.vue'
import IdenticonAvatar from '@/components/IdenticonAvatar.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { Agent } from '@/types'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  enabled: vi.fn(),
  disabled: vi.fn(),
  deleted: vi.fn()
}

const moduleDisabled = ref(false)
const moduleLoading = ref(false)
const checkModuleStatus = vi.fn()
const goToAppConfig = vi.fn()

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

vi.mock('@/composables/useModuleGate', () => ({
  useModuleGate: () => ({
    moduleDisabled,
    moduleLoading,
    checkModuleStatus,
    goToAppConfig
  })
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
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<button type="button"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<button type="button"><slot /></button>' },
  DropdownMenuTrigger: { template: '<div><slot /></div>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const mockedApiDelete = vi.mocked(api.delete)

const agents: Agent[] = [
  {
    id: 'agent-1',
    user_id: 'user-1',
    name: 'Gold Agent',
    contact: 'Alice',
    phone: '13800000001',
    email: 'alice@example.com',
    level: 'gold',
    status: 'active',
    discount_rate: 70,
    balance: 12345,
    total_sales: 98765,
    total_orders: 42,
    commission_rate: 15,
    authorized_apps: ['app-1', 'app-2'],
    username: 'gold_agent',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    last_active_at: '2026-01-02T03:04:00Z'
  },
  {
    id: 'agent-2',
    user_id: 'user-2',
    name: 'Pending Agent',
    contact: 'Bob',
    phone: '13800000002',
    email: 'bob@example.com',
    level: 'bronze',
    status: 'pending',
    discount_rate: 90,
    balance: 0,
    total_sales: 0,
    total_orders: 0,
    commission_rate: 5,
    authorized_apps: [],
    username: 'pending_agent',
    created_at: '2026-01-03T00:00:00Z',
    updated_at: '2026-01-03T00:00:00Z'
  }
]


async function mountAgentList() {
  const wrapper = mount(AgentList, {
    attachTo: document.body
  })
  await flushPromises()
  return wrapper
}

function setupAppStore() {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' },
    { app_id: 'app-2', name: 'Second App', status: 'active' }
  ]
  appStore.setCurrentApp('app-1')
}

function mockAgentResponses(items = agents) {
  const cloneAgents = () => items.map(item => ({
    ...item,
    authorized_apps: [...(item.authorized_apps || [])]
  }))

  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'agents') {
      return Promise.resolve({ data: { items: cloneAgents() } })
    }
    if (url === '/apps') {
      return Promise.resolve({
        data: [
          { app_id: 'app-1', name: 'Main App', status: 'active' },
          { app_id: 'app-2', name: 'Second App', status: 'active' }
        ]
      })
    }
    return Promise.resolve({ data: {} })
  })
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#agent-search')
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function exactButtonsByText(wrapper: ReturnType<typeof mount>, text: string) {
  return wrapper.findAll('button').filter(item => item.text().trim() === text)
}

function agentPasswordInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('[data-testid="agent-password-input"]')
}

function headerButtonByText(text: string) {
  const button = Array.from(document.querySelectorAll<HTMLButtonElement>('#page-header-actions button'))
    .find(item => item.textContent?.includes(text))
  if (!button) throw new Error(`Header button not found: ${text}`)
  return button
}

describe('AgentList', () => {
  beforeEach(() => {
    setListViewport(true)
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockAgentResponses()
    mockedApiPost.mockResolvedValue({ data: {} })
    mockedApiPut.mockResolvedValue({ data: {} })
    mockedApiDelete.mockResolvedValue({ data: {} })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('shows module disabled state and skips agent requests', async () => {
    setupAppStore()
    moduleDisabled.value = true
    const wrapper = await mountAgentList()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalledWith('agents', expect.anything())
    expect(wrapper.text()).toContain('游商机构已禁用')
    expect(wrapper.text()).toContain('当前应用的游商机构未启用')
  })

  it('loads agents when module is enabled', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()

    expect(mockedApiGet).toHaveBeenCalledWith('agents', { params: {} })
    expect(wrapper.text()).toContain('Gold Agent')
    expect(wrapper.text()).toContain('Alice · 13800000001')
    expect(headerButtonByText('刷新').classList.contains('hidden')).toBe(true)
    expect(headerButtonByText('刷新').classList.contains('sm:inline-flex')).toBe(true)
    expect(wrapper.get('[data-testid="list-search-field"]').classes()).toEqual(
      expect.arrayContaining(['flex-1', 'sm:min-w-[220px]'])
    )
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).toEqual(
      expect.arrayContaining(['w-auto', 'shrink-0', 'sm:w-auto', 'sm:overflow-visible'])
    )
    expect(wrapper.get('[data-testid="agent-list-page"]').classes()).toContain('overflow-hidden')
    expect(wrapper.get('[data-testid="agent-list-scroll"]').classes()).toEqual(
      expect.arrayContaining(['-mx-3', 'overflow-y-auto', 'px-3', 'md:-mx-4', 'md:px-4'])
    )
    expect(wrapper.get('[data-testid="agent-list-content"]').classes()).toContain('space-y-3')
    expect(wrapper.get('[data-testid="agent-status-filter-select"]').classes()).toEqual(
      expect.arrayContaining(['w-24', 'shrink-0', 'sm:hidden'])
    )
    expect(wrapper.get('[data-testid="agent-status-filter-chip-pending"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="agent-status-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="agent-status-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    const desktopRows = wrapper.findAll('[data-testid="agent-desktop-row"]')
    expect(desktopRows).toHaveLength(2)
    expect(desktopRows[0]!.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:grid', 'sm:py-0']))
    const actions = desktopRows[0]!.get('[data-testid="agent-desktop-actions"]')
    expect(actions.classes()).toContain('border-l')
    expect(actions.get('[data-testid="agent-desktop-detail-button"]').attributes('aria-label')).toBe('详情')
    expect(actions.get('[data-testid="agent-desktop-edit-button"]').attributes('aria-label')).toBe('编辑')
    expect(actions.text()).not.toContain('详情')
    expect(actions.text()).not.toContain('编辑')
    expect(desktopRows[0]!.find('[data-testid="agent-desktop-details"]').exists()).toBe(false)
    expect(desktopRows[0]!.getComponent(IdenticonAvatar).props('kind')).toBe('agent')
    expect(wrapper.find('[data-testid="agent-mobile-card"]').exists()).toBe(false)
  })

  it('aligns the status divider when the search and filter controls differ by two pixels', async () => {
    setupAppStore()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 120, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 122, width: 291, height: 32 }),
        'agent-desktop-row': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 56 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountAgentList()
    await flushPromises()

    expect(wrapper.get('[data-testid="agent-desktop-row"]').attributes('data-grid-template')).toBe(
      '576px 72px 76px 76px 104px 76px 219px'
    )
  })

  it('associates agent filters and editor controls with accessible labels', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()

    const expectLabelFor = (labelId: string, controlId: string) => {
      const label = document.getElementById(labelId)
      expect(label?.getAttribute('for')).toBe(controlId)
      expect(document.getElementById(controlId)).not.toBeNull()
    }
    const expectSelectLabel = (labelId: string, selectId: string) => {
      expectLabelFor(labelId, selectId)
      expect(document.getElementById(`${selectId}-trigger`)?.getAttribute('aria-labelledby')).toBe(labelId)
    }

    expectSelectLabel('agent-status-filter-label', 'agent-status-filter')

    await wrapper.get('[data-testid="agent-desktop-edit-button"]').trigger('click')
    await flushPromises()

    expectLabelFor('agent-name-label', 'agent-name')
    expectLabelFor('agent-contact-label', 'agent-contact')
    expectLabelFor('agent-phone-label', 'agent-phone')
    expectLabelFor('agent-email-label', 'agent-email')
    expectLabelFor('agent-username-label', 'agent-username')
    expectLabelFor('agent-password-label', 'agent-password')
    expectSelectLabel('agent-level-label', 'agent-level')
    expectSelectLabel('agent-status-label', 'agent-status')
    expectLabelFor('agent-commission-label', 'agent-commission')

    const authorizedAppsLabel = document.getElementById('agent-authorized-apps-label')
    expect(authorizedAppsLabel?.textContent).toContain('授权应用')
    expect(document.querySelector('fieldset[aria-labelledby="agent-authorized-apps-label"]')).not.toBeNull()
  })

  it('uses a full-width add agent action in the mobile header', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()

    const desktopAddButton = document.querySelector<HTMLButtonElement>('#page-header-actions [data-testid="agent-list-desktop-add-button"]')
    expect(desktopAddButton).not.toBeNull()
    expect(desktopAddButton?.classList.contains('hidden')).toBe(true)
    expect(desktopAddButton?.classList.contains('sm:inline-flex')).toBe(true)

    const mobileAddButton = document.querySelector<HTMLButtonElement>('#page-header-actions [data-testid="agent-list-mobile-add-button"]')
    expect(mobileAddButton).not.toBeNull()
    expect(mobileAddButton?.textContent).toContain('添加')
    expect(mobileAddButton?.classList.contains('w-full')).toBe(true)
    expect(mobileAddButton?.classList.contains('sm:hidden')).toBe(true)

    mobileAddButton?.click()
    await flushPromises()

    expect(wrapper.text()).not.toContain('配置代理商基本信息、等级和授权应用')
  })

  it('moves the add agent action after filters on compact desktop', async () => {
    setListViewport(true, 640, 990)
    setupAppStore()
    const wrapper = await mountAgentList()

    expect(document.querySelector('#page-header-actions [data-testid="agent-list-desktop-add-button"]')).toBeNull()

    const filters = wrapper.get('[data-testid="list-search-filters"]')
    const compactAddButton = wrapper.get<HTMLButtonElement>('[data-testid="agent-list-compact-add-button"]')
    expect(compactAddButton.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:inline-flex', 'xl:hidden']))
    expect(filters.element.compareDocumentPosition(compactAddButton.element) & Node.DOCUMENT_POSITION_FOLLOWING)
      .toBe(Node.DOCUMENT_POSITION_FOLLOWING)

    await compactAddButton.trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="agent-edit-dialog"]').exists()).toBe(true)
  })

  it('reloads agents with keyword and status filters', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('Gold')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('agents', {
      params: {
        keyword: 'Gold'
      }
    })

    await wrapper.get('[data-testid="agent-status-filter-chip-pending"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('agents', {
      params: {
        status: 'pending',
        keyword: 'Gold'
      }
    })
  })

  it('renders agent level status and business fields', async () => {
    setListViewport(false)
    setupAppStore()
    const wrapper = await mountAgentList()

    expect(wrapper.text()).toContain('Gold Agent')
    expect(wrapper.text()).toContain('正常')
    expect(wrapper.text()).toContain('70%')
    expect(wrapper.text()).toContain('15%')
    expect(wrapper.text()).toContain('42 单')
    expect(wrapper.text()).toContain('2 应用')
    expect(wrapper.text()).toContain('Pending Agent')
    expect(wrapper.text()).toContain('待审核')
  })

  it('shows empty state and add agent entry', async () => {
    setupAppStore()
    mockAgentResponses([])
    const wrapper = await mountAgentList()

    expect(wrapper.text()).toContain('代理商是管理级，无需创建应用')
    expect(document.querySelector('#page-header-actions [data-testid="agent-list-desktop-add-button"]')).not.toBeNull()
    expect(document.querySelector('#page-header-actions [data-testid="agent-list-mobile-add-button"]')).not.toBeNull()
    expect(wrapper.findComponent(ListEmptyState).findAll('button')).toHaveLength(0)
  })

  it('shows error state and toast when agent list fails', async () => {
    setupAppStore()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'agents') {
        return Promise.reject({ response: { data: { message: '代理商失败' } } })
      }
      if (url === '/apps') {
        return Promise.resolve({ data: [] })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountAgentList()

    expect(wrapper.text()).toContain('代理商列表暂时不可用')
    expect(wrapper.text()).toContain('代理商失败')
    expect(toast.error).toHaveBeenCalledWith('代理商失败')
  })

  it('validates and creates a new agent', async () => {
    setupAppStore()
    mockAgentResponses([])
    const wrapper = await mountAgentList()

    headerButtonByText('添加').click()
    await flushPromises()

    await exactButtonByText(wrapper, '保存').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('请输入代理商名称')

    await wrapper.get<HTMLInputElement>('input[placeholder="代理商名称"]').setValue('New Agent')
    await wrapper.get<HTMLInputElement>('input[placeholder="代理登录账号"]').setValue('new_agent')
    expect(wrapper.text()).not.toContain('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(agentPasswordInput(wrapper).attributes('placeholder')).not.toBe('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    await agentPasswordInput(wrapper).setValue('Agent123')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('agents', expect.objectContaining({
      name: 'New Agent',
      username: 'new_agent',
      password: 'Agent123',
      status: 'active',
      level: 'bronze'
    }))
    expect(toast.success).toHaveBeenCalledWith('代理商已创建')
  })

  it('rejects weak new agent password before submitting', async () => {
    setupAppStore()
    mockAgentResponses([])
    const wrapper = await mountAgentList()

    headerButtonByText('添加').click()
    await flushPromises()

    await wrapper.get<HTMLInputElement>('input[placeholder="代理商名称"]').setValue('New Agent')
    await wrapper.get<HTMLInputElement>('input[placeholder="代理登录账号"]').setValue('new_agent')
    await agentPasswordInput(wrapper).setValue('secret123')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('密码需为 8-16 位，且同时包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(mockedApiPost).not.toHaveBeenCalled()
  })

  it('toggles status and deletes an agent', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()

    const disableButtons = exactButtonsByText(wrapper, '停用')
    expect(disableButtons.length).toBeGreaterThan(1)
    const rowDisableButton = disableButtons[disableButtons.length - 1]!
    expect(rowDisableButton).toBeTruthy()
    await rowDisableButton!.trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/agents/agent-1/status', { status: 'inactive' })
    expect(toast.disabled).toHaveBeenCalledWith('代理商已停用')

    await exactButtonByText(wrapper, '删除').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确定要对 Gold Agent 代理执行删除操作')
    expect(mockedApiDelete).not.toHaveBeenCalled()

    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/agents/agent-1')
    expect(toast.deleted).toHaveBeenCalledWith('代理商已删除')
  })

  it('activates pending and inactive agents', async () => {
    setupAppStore()
    const inactiveAgent: Agent = {
      ...agents[1]!,
      id: 'agent-3',
      name: 'Inactive Agent',
      status: 'inactive'
    }
    mockAgentResponses([...agents, inactiveAgent])
    const wrapper = await mountAgentList()

    await exactButtonsByText(wrapper, '审核通过')[0]!.trigger('click')
    await flushPromises()
    expect(mockedApiPut).toHaveBeenCalledWith('/agents/agent-2/status', { status: 'active' })
    expect(toast.enabled).toHaveBeenCalledWith('代理商已启用')

    await exactButtonsByText(wrapper, '启用')[0]!.trigger('click')
    await flushPromises()
    expect(mockedApiPut).toHaveBeenCalledWith('/agents/agent-3/status', { status: 'active' })
  })

  it('shows status toggle error and keeps agent status when update fails', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '状态更新失败' } } })

    const disableButtons = exactButtonsByText(wrapper, '停用')
    expect(disableButtons.length).toBeGreaterThan(1)
    const rowDisableButton = disableButtons[disableButtons.length - 1]!
    expect(rowDisableButton).toBeTruthy()
    await rowDisableButton!.trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/agents/agent-1/status', { status: 'inactive' })
    expect(toast.error).toHaveBeenCalledWith('状态更新失败')
    expect(wrapper.text()).toContain('正常')
    expect(exactButtonsByText(wrapper, '停用').length).toBeGreaterThan(0)
  })

  it('shows delete error and keeps agent when delete fails', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()
    mockedApiGet.mockClear()
    mockedApiDelete.mockRejectedValueOnce({ response: { data: { message: '代理删除失败' } } })

    await exactButtonByText(wrapper, '删除').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确定要对 Gold Agent 代理执行删除操作')
    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/agents/agent-1')
    expect(toast.error).toHaveBeenCalledWith('代理删除失败')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Gold Agent')
  })

  it('opens agent detail dialog from card click', async () => {
    setListViewport(false)
    setupAppStore()
    const wrapper = await mountAgentList()

    const agentCard = wrapper.findAll('.cursor-pointer')
      .find(item => item.text().includes('Gold Agent') && item.text().includes('拿货折扣'))
    expect(agentCard).toBeTruthy()
    await agentCard!.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('联系信息')
    expect(wrapper.text()).toContain('经营指标')
    expect(wrapper.text()).toContain('Main App')
    expect(wrapper.text()).toContain('Second App')

    const desktopGrid = wrapper.get('[data-testid="agent-detail-desktop-grid"]')
    expect(desktopGrid.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:block']))
    expect(wrapper.get('[data-testid="agent-detail-overview-panel"]').text()).toContain('gold_agent')
    expect(wrapper.get('[data-testid="agent-detail-desktop-status"]').text()).toContain('正常')
    expect(wrapper.get('[data-testid="agent-detail-metrics-panel"]').text()).toContain('¥1.2万')
    expect(wrapper.get('[data-testid="agent-detail-records-panel"]').text()).toContain('Main App')
  })

  it('refreshes agents successfully', async () => {
    setupAppStore()
    await mountAgentList()
    mockedApiGet.mockClear()

    headerButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('agents', { params: {} })
    expect(toast.success).toHaveBeenCalledWith('代理商列表已刷新')
  })

  it('keeps cached agents and shows stale alert when refresh fails', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'agents') {
        return Promise.reject({ response: { data: { message: '刷新代理失败' } } })
      }
      if (url === '/apps') {
        return Promise.resolve({ data: [] })
      }
      return Promise.resolve({ data: {} })
    })

    headerButtonByText('刷新').click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的代理商列表')
    expect(wrapper.text()).toContain('Gold Agent')
    expect(toast.error).toHaveBeenCalledWith('刷新代理失败')
  })

  it('reloads module status and agents when current app changes', async () => {
    setupAppStore()
    await mountAgentList()
    mockedApiGet.mockClear()
    checkModuleStatus.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('agents', { params: {} })
  })

  it('edits an existing agent and updates authorized apps', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()

    await wrapper.get('[data-testid="agent-desktop-edit-button"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('编辑代理商')
    await wrapper.get<HTMLInputElement>('input[placeholder="代理商名称"]').setValue('Gold Agent Updated')
    await wrapper.get<HTMLInputElement>('input[placeholder="联系人姓名"]').setValue('Alice Updated')
    await wrapper.get<HTMLInputElement>('input[placeholder="手机号码"]').setValue('13900000001')
    await wrapper.get<HTMLInputElement>('input[placeholder="电子邮箱"]').setValue('alice.new@example.com')
    await buttonByText(wrapper, 'Second App').trigger('click')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/agents/agent-1', expect.objectContaining({
      id: 'agent-1',
      name: 'Gold Agent Updated',
      contact: 'Alice Updated',
      phone: '13900000001',
      email: 'alice.new@example.com',
      username: 'gold_agent',
      password: '',
      authorized_apps: ['app-1']
    }))
    expect(toast.success).toHaveBeenCalledWith('代理商已更新')
    expect(mockedApiGet).toHaveBeenCalledWith('agents', { params: {} })
  })

  it('adapts the agent editor dialog for mobile', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()

    await wrapper.get('[data-testid="agent-desktop-edit-button"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="agent-edit-dialog"]').classes()).toContain('max-sm:grid-rows-[auto_minmax(0,1fr)_auto]')
    expect(wrapper.get('[data-testid="agent-edit-header"]').classes()).toContain('max-sm:-mb-1')
    expect(wrapper.get('[data-testid="agent-edit-description"]').classes()).toContain('max-sm:hidden')
    expect(wrapper.get('[data-testid="agent-edit-scroll-area"]').classes()).toEqual(expect.arrayContaining([
      'min-h-0',
      'overflow-y-auto',
      'max-sm:max-h-none'
    ]))
    expect(wrapper.get('[data-testid="agent-edit-basic-panel"]').classes()).toContain('p-3')
    expect(wrapper.get('[data-testid="agent-edit-account-panel"]').classes()).toContain('p-3')
    expect(wrapper.find('[data-testid="agent-edit-basic-label"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="agent-edit-account-label"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="agent-edit-apps-label"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="agent-edit-basic-fields"]').classes()).toContain('grid-cols-2')
    expect(wrapper.get('[data-testid="agent-edit-account-fields"]').classes()).toContain('grid-cols-2')
    expect(wrapper.get('[data-testid="agent-edit-footer"]').classes()).toEqual(expect.arrayContaining([
      'shrink-0',
      'max-sm:flex-row',
      'max-sm:justify-between'
    ]))
    expect(exactButtonByText(wrapper, '保存').classes()).toContain('max-sm:order-1')
    expect(exactButtonByText(wrapper, '取消').classes()).toContain('max-sm:order-2')
  })

  it('rejects weak edited agent password before submitting', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()

    await wrapper.get('[data-testid="agent-desktop-edit-button"]').trigger('click')
    await flushPromises()

    await wrapper.get<HTMLInputElement>('input[placeholder="留空则不修改"]').setValue('secret123')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('密码需为 8-16 位，且同时包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(mockedApiPut).not.toHaveBeenCalled()
  })

  it('shows save error and keeps edit dialog state when agent update fails', async () => {
    setupAppStore()
    const wrapper = await mountAgentList()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '代理保存失败' } } })

    await wrapper.get('[data-testid="agent-desktop-edit-button"]').trigger('click')
    await flushPromises()

    await wrapper.get<HTMLInputElement>('input[placeholder="代理商名称"]').setValue('Gold Agent Failed')
    await wrapper.get<HTMLInputElement>('input[placeholder="联系人姓名"]').setValue('Alice Failed')
    mockedApiGet.mockClear()

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/agents/agent-1', expect.objectContaining({
      id: 'agent-1',
      name: 'Gold Agent Failed',
      contact: 'Alice Failed',
      username: 'gold_agent'
    }))
    expect(toast.error).toHaveBeenCalledWith('代理保存失败')
    expect(toast.success).not.toHaveBeenCalledWith('代理商已更新')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('编辑代理商')
    expect(wrapper.get<HTMLInputElement>('input[placeholder="代理商名称"]').element.value).toBe('Gold Agent Failed')
    expect(wrapper.get<HTMLInputElement>('input[placeholder="联系人姓名"]').element.value).toBe('Alice Failed')
  })

  describe('delegated grants', () => {
    function grantSwitch(wrapper: ReturnType<typeof mount>, grant: string) {
      return wrapper.get(`[data-testid="agent-grant-${grant}"]`)
    }

    it('starts a new agent with every grant off and saves the ones switched on', async () => {
      setupAppStore()
      mockAgentResponses([])
      const wrapper = await mountAgentList()

      headerButtonByText('添加').click()
      await flushPromises()

      const panel = wrapper.get('[data-testid="agent-edit-grants-panel"]')
      expect(panel.text()).toContain('委托权限')
      const labels = wrapper.findAll('[data-testid^="agent-grant-row-"]').map(item => item.text().trim())
      expect(labels).toEqual(['重置口令', '挂失补发', '解绑第三方'])
      expect(grantSwitch(wrapper, 'OAuthUnbind').attributes('aria-checked')).toBe('false')
      expect(grantSwitch(wrapper, 'UserPwdReset').attributes('aria-checked')).toBe('false')
      expect(grantSwitch(wrapper, 'DogSwap').attributes('aria-checked')).toBe('false')
      expect(grantSwitch(wrapper, 'UserPwdReset').attributes('id')).toBe('agent-grant-UserPwdReset')
      expect(wrapper.get('[data-testid="agent-grant-row-UserPwdReset"]').attributes('for')).toBe('agent-grant-UserPwdReset')

      await grantSwitch(wrapper, 'DogSwap').trigger('click')
      expect(grantSwitch(wrapper, 'DogSwap').attributes('aria-checked')).toBe('true')
      await wrapper.get<HTMLInputElement>('input[placeholder="代理商名称"]').setValue('New Agent')
      await wrapper.get<HTMLInputElement>('input[placeholder="代理登录账号"]').setValue('new_agent')
      await agentPasswordInput(wrapper).setValue('Agent123')
      await exactButtonByText(wrapper, '保存').trigger('click')
      await flushPromises()

      expect(mockedApiPost).toHaveBeenCalledWith('agents', expect.objectContaining({ granted_cfg: ['DogSwap'] }))
    })

    it("shows an agent's grants and saves them in a fixed order", async () => {
      setupAppStore()
      mockAgentResponses([{ ...agents[0]!, granted_cfg: ['DogSwap'] }])
      const wrapper = await mountAgentList()

      await wrapper.get('[data-testid="agent-desktop-edit-button"]').trigger('click')
      await flushPromises()

      expect(grantSwitch(wrapper, 'DogSwap').attributes('aria-checked')).toBe('true')
      expect(grantSwitch(wrapper, 'UserPwdReset').attributes('aria-checked')).toBe('false')
      await grantSwitch(wrapper, 'UserPwdReset').trigger('click')
      await exactButtonByText(wrapper, '保存').trigger('click')
      await flushPromises()
      expect(mockedApiPut).toHaveBeenCalledWith('/agents/agent-1', expect.objectContaining({ granted_cfg: ['UserPwdReset', 'DogSwap'] }))

      mockedApiPut.mockClear()
      await wrapper.get('[data-testid="agent-desktop-edit-button"]').trigger('click')
      await flushPromises()
      await grantSwitch(wrapper, 'DogSwap').trigger('click')
      await exactButtonByText(wrapper, '保存').trigger('click')
      await flushPromises()
      expect(mockedApiPut).toHaveBeenCalledWith('/agents/agent-1', expect.objectContaining({ granted_cfg: [] }))
    })

    it('treats an agent without the field as having no grants', async () => {
      setupAppStore()
      const wrapper = await mountAgentList()

      await wrapper.get('[data-testid="agent-desktop-edit-button"]').trigger('click')
      await flushPromises()
      await exactButtonByText(wrapper, '保存').trigger('click')
      await flushPromises()

      expect(mockedApiPut).toHaveBeenCalledWith('/agents/agent-1', expect.objectContaining({ granted_cfg: [] }))
    })
  })
})

