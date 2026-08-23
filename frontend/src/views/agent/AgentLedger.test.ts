/******************************************************************************
 *  File: frontend/src/views/agent/AgentLedger.test.ts
 *  Description: Frontend module for AgentLedger test, with helpers and types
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
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ref } from 'vue'
import AgentLedger from './AgentLedger.vue'
import UserIdentity from '@/components/UserIdentity.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
}

const moduleDisabled = ref(false)
const moduleLoading = ref(false)
const isDesktopListViewport = ref(true)
const checkModuleStatus = vi.fn()
const goToAppConfig = vi.fn()

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
  },
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast,
}))

vi.mock('@/composables/useModuleGate', () => ({
  useModuleGate: () => ({
    moduleDisabled,
    moduleLoading,
    checkModuleStatus,
    goToAppConfig,
  }),
}))

vi.mock('@vueuse/core', async importOriginal => {
  const actual = await importOriginal<typeof import('@vueuse/core')>()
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
}))

vi.mock('@/composables/useListViewport', () => ({
  useListViewport: () => ({ isDesktopListViewport })
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<button type="button"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)

const records = [
  {
    log_id: 'ledger-1',
    created_at: '2026-05-18T10:00:00Z',
    app_id: '',
    license_user_id: 'agent-1',
    username: 'Alpha Agent',
    type: 'recharge',
    money_change: 100,
    before_money: 20,
    after_money: 120,
    related_type: '',
    related_id: '',
    remark: '后台充值',
  },
  {
    log_id: 'ledger-2',
    created_at: '2026-05-18T09:00:00Z',
    app_id: 'app-1',
    license_user_id: 'agent-1',
    username: 'Alpha Agent',
    type: 'consume',
    money_change: -35,
    before_money: 120,
    after_money: 85,
    related_type: 'agent_supply_order',
    related_id: 'SUP-001',
    remark: '代理自助创建供货订单',
  },
]

function setupApp(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' },
  ]
  appStore.setCurrentApp(currentAppId)
}

function mockLedgerResponses(items = records) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/agents/ledger') {
      return Promise.resolve({ data: { total: items.length, items: items.map(item => ({ ...item })) } })
    }
    return Promise.resolve({ data: {} })
  })
}

async function mountAgentLedger() {
  const wrapper = mount(AgentLedger, {
    attachTo: document.body,
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#agent-ledger-search')
}

function teleportedButtonByText(text: string) {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.includes(text))
  if (!button) throw new Error(`Teleported button not found: ${text}`)
  return button
}

function filterActionButtonByLabel(label: string) {
  const button = document.querySelector<HTMLButtonElement>(`#app-filter-actions button[aria-label="${label}"]`)
  if (!button) throw new Error(`Filter action button not found: ${label}`)
  return button
}

describe('AgentLedger', () => {
  let createObjectURL: ReturnType<typeof vi.fn>
  let revokeObjectURL: ReturnType<typeof vi.fn>
  let clickSpy: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    setActivePinia(createPinia())
    moduleDisabled.value = false
    moduleLoading.value = false
    isDesktopListViewport.value = true
    checkModuleStatus.mockResolvedValue(undefined)
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-filter-actions"></div>'
    vi.clearAllMocks()
    mockLedgerResponses()
    setupApp()
    createObjectURL = vi.fn(() => 'blob:agent-ledger')
    revokeObjectURL = vi.fn()
    clickSpy = vi.fn()
    Object.defineProperty(URL, 'createObjectURL', { value: createObjectURL, writable: true })
    Object.defineProperty(URL, 'revokeObjectURL', { value: revokeObjectURL, writable: true })
    vi.spyOn(document, 'createElement').mockImplementation((tagName: string) => {
      const element = document.createElementNS('http://www.w3.org/1999/xhtml', tagName) as HTMLElement
      if (tagName === 'a') {
        Object.defineProperty(element, 'click', { value: clickSpy })
      }
      return element
    })
  })

  afterEach(() => {
    vi.runOnlyPendingTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('loads current app agent money ledger', async () => {
    const wrapper = await mountAgentLedger()

    expect(mockedApiGet).toHaveBeenCalledWith('/agents/ledger', { params: { app_id: 'app-1' } })
    expect(wrapper.text()).toContain('Alpha Agent')
    expect(wrapper.text()).toContain('+100.00')
    expect(wrapper.text()).toContain('-35.00')
    expect(wrapper.text()).toContain('供货单 SUP-001')
    expect(teleportedButtonByText('导出').classList.contains('hidden')).toBe(true)
    expect(teleportedButtonByText('导出').classList.contains('sm:inline-flex')).toBe(true)
    const mobileExportButton = filterActionButtonByLabel('导出代理流水')
    expect(mobileExportButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileExportButton.classList.contains('w-8')).toBe(true)
    expect(mobileExportButton.textContent?.trim()).toBe('')
    expect(teleportedButtonByText('刷新').classList.contains('hidden')).toBe(true)
    expect(teleportedButtonByText('刷新').classList.contains('sm:inline-flex')).toBe(true)
    expect(wrapper.get('[data-testid="agent-ledger-desktop-row"]').getComponent(UserIdentity).props('kind')).toBe('agent')
    expect(wrapper.get('[data-testid="list-search-field"]').classes()).toEqual(
      expect.arrayContaining(['flex-1', 'sm:min-w-[220px]'])
    )
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).toEqual(
      expect.arrayContaining(['w-auto', 'shrink-0', 'sm:w-auto', 'sm:overflow-visible'])
    )
    expect(wrapper.get('[data-testid="agent-ledger-page"]').classes()).toContain('overflow-hidden')
    expect(wrapper.get('[data-testid="agent-ledger-list-scroll"]').classes()).toEqual(
      expect.arrayContaining(['-mx-3', 'overflow-y-auto', 'px-3', 'md:-mx-4', 'md:px-4'])
    )
    expect(wrapper.get('[data-testid="agent-ledger-content"]').classes()).toContain('space-y-3')
    expect(wrapper.get('[data-testid="agent-ledger-type-filter-select"]').classes()).toEqual(
      expect.arrayContaining(['w-24', 'shrink-0', 'sm:hidden'])
    )
    expect(wrapper.get('#agent-ledger-type-filter-label').attributes('for')).toBe('agent-ledger-type-filter')
    expect(wrapper.get('[data-testid="agent-ledger-type-filter-select"]').attributes('id')).toBe('agent-ledger-type-filter-trigger')
    expect(wrapper.get('[data-testid="agent-ledger-type-filter-select"]').attributes('aria-labelledby')).toBe('agent-ledger-type-filter-label')
    expect(wrapper.get('[data-testid="agent-ledger-type-filter-chip-consume"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="agent-ledger-type-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="agent-ledger-type-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)

    await wrapper.get('[data-testid="agent-ledger-desktop-row"]').trigger('click')
    expect(wrapper.get('[data-testid="agent-ledger-desktop-details"]').text()).toContain('后台充值')
  })

  it('shows the related object before balance before, money change, and balance after in desktop ledger rows', async () => {
    const wrapper = await mountAgentLedger()

    const fields = wrapper.get('[data-testid="agent-ledger-desktop-row"]').findAll(':scope > div')
    expect(fields[1]!.text()).toBe('-')
    expect(fields[2]!.text()).toContain('20.00')
    expect(fields[3]!.text()).toContain('+100.00')
    expect(fields[4]!.text()).toContain('120.00')
  })

  it('uses the theme content surface for mobile ledger cards', async () => {
    isDesktopListViewport.value = false
    const wrapper = await mountAgentLedger()

    const cards = wrapper.findAll('.app-content-panel.rounded-lg.border.border-border.p-3')
    expect(cards).toHaveLength(2)
  })

  it('shows the ledger type immediately before time in desktop ledger rows', async () => {
    const wrapper = await mountAgentLedger()

    const fields = wrapper.get('[data-testid="agent-ledger-desktop-row"]').findAll(':scope > div')
    expect(fields[5]!.text()).toContain('充值')
    expect(fields[6]!.text()).toContain('2026')
  })

  it('does not trigger recursive updates when desktop grid measurements are unchanged', async () => {
    const observerCallbacks: ResizeObserverCallback[] = []
    class ResizeObserverStub {
      constructor(callback: ResizeObserverCallback) {
        observerCallbacks.push(callback)
      }

      observe() {}
      disconnect() {}
    }
    vi.stubGlobal('ResizeObserver', ResizeObserverStub)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const testId = this.getAttribute('data-testid')
      if (testId === 'list-search-field') return { top: 0, left: 0, right: 700, width: 700 } as DOMRect
      if (testId === 'list-search-filters') return { top: 0, left: 700, right: 860, width: 160 } as DOMRect
      if (testId === 'agent-ledger-desktop-row') return { top: 0, left: 0, right: 1000, width: 1000 } as DOMRect
      return { top: 0, left: 0, right: 0, width: 0 } as DOMRect
    })
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const consoleWarn = vi.spyOn(console, 'warn').mockImplementation(() => undefined)

    const wrapper = await mountAgentLedger()
    observerCallbacks.forEach(callback => callback([], {} as ResizeObserver))
    await flushPromises()

    const messages = [...consoleError.mock.calls, ...consoleWarn.mock.calls].flat().join(' ')
    expect(messages).not.toContain('Maximum recursive updates exceeded')
    wrapper.unmount()
  })

  it('skips ledger request and shows unframed empty state without current app', async () => {
    setupApp(null)
    const wrapper = await mountAgentLedger()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无代理流水，请先创建应用')
    expect(wrapper.find('.bg-card.border.border-border').exists()).toBe(false)
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
    expect(document.querySelector('[data-testid="agent-ledger-mobile-export-button"]')).toBeNull()
  })

  it('filters ledger by keyword and type within current app', async () => {
    const wrapper = await mountAgentLedger()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('SUP-001')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/agents/ledger', {
      params: {
        app_id: 'app-1',
        keyword: 'SUP-001',
      },
    })

    await wrapper.get('[data-testid="agent-ledger-type-filter-chip-consume"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/agents/ledger', {
      params: {
        app_id: 'app-1',
        type: 'consume',
        keyword: 'SUP-001',
      },
    })
  })

  it('refreshes and exports ledger records', async () => {
    await mountAgentLedger()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/agents/ledger', { params: { app_id: 'app-1' } })
    expect(toast.success).toHaveBeenCalledWith('代理流水已刷新')

    mockedApiGet.mockClear()
    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/agents/ledger', {
      params: {
        app_id: 'app-1',
        page: 1,
        page_size: 100,
      },
    })
    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob))
    expect(clickSpy).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:agent-ledger')
    expect(toast.success).toHaveBeenCalledWith('已导出 2 条代理流水')
  })

  it('shows initial and stale load errors', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/agents/ledger') {
        return Promise.reject({ response: { data: { message: '代理流水失败' } } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountAgentLedger()

    expect(wrapper.text()).toContain('代理流水暂时不可用')
    expect(wrapper.text()).toContain('代理流水失败')
    expect(toast.error).toHaveBeenCalledWith('代理流水失败')
    wrapper.unmount()
    document.body.innerHTML = '<div id="page-header-actions"></div>'

    mockLedgerResponses()
    const cachedWrapper = await mountAgentLedger()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/agents/ledger') {
        return Promise.reject({ response: { data: { message: '刷新失败' } } })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(cachedWrapper.text()).toContain('当前显示的是上次成功加载的代理流水')
    expect(cachedWrapper.text()).toContain('刷新失败')
    expect(cachedWrapper.text()).toContain('Alpha Agent')
  })
})
