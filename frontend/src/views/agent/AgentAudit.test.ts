/******************************************************************************
 *  File: frontend/src/views/agent/AgentAudit.test.ts
 *  Description: Frontend module for AgentAudit test, with helpers and types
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
import AgentAudit from './AgentAudit.vue'
import IdenticonAvatar from '@/components/IdenticonAvatar.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { AgentAuditRecord } from '@/types'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn()
}

const moduleDisabled = ref(false)
const moduleLoading = ref(false)
const checkModuleStatus = vi.fn()
const goToAppConfig = vi.fn()

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn()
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

const mockedApiGet = vi.mocked(api.get)
let createObjectURL: ReturnType<typeof vi.fn>
let revokeObjectURL: ReturnType<typeof vi.fn>
let clickSpy: ReturnType<typeof vi.spyOn>
let exportedBlob: Blob | null
const mountedWrappers: Array<ReturnType<typeof mount>> = []

const records: AgentAuditRecord[] = [
  {
    record_id: 'record-1',
    card_code: 'CARD-USED-001',
    app_id: 'app-1',
    agent_id: 'agent-1',
    agent_name: 'Gold Agent',
    product_name: '月度会员',
    supply_order: 'SUP-20260517-0001',
    fetch_time: '2026-05-17T10:05:00Z',
    use_time: '2026-05-17T10:20:00Z',
    use_user: 'alice',
    status: 'used'
  },
  {
    record_id: 'record-2',
    card_code: 'CARD-UNUSED-002',
    app_id: 'app-1',
    agent_id: 'agent-2',
    agent_name: 'Silver Agent',
    product_name: '季度会员',
    supply_order: 'SUP-20260517-0002',
    fetch_time: '2026-05-17T11:05:00Z',
    use_time: null,
    use_user: null,
    status: 'unused'
  }
]


async function mountAgentAudit() {
  const wrapper = mount(AgentAudit, {
    attachTo: document.body
  })
  mountedWrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

function setupAppStore(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function mockAuditResponses(items = records) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'agents/audit') {
      return Promise.resolve({ data: { items } })
    }
    if (url === 'agents/audit/export') {
      return Promise.resolve({
        data: {
          count: items.length,
          limit: 10000,
          truncated: false,
          records: items.map(item => ({
            card_code: item.card_code,
            agent_name: item.agent_name,
            product_name: item.product_name,
            fetch_time: item.fetch_time,
            status: item.status,
            use_user: item.use_user || ''
          }))
        }
      })
    }
    return Promise.resolve({ data: {} })
  })
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#audit-search')
}

function teleportedButtonByText(text: string) {
  const buttons = Array.from(document.body.querySelectorAll('button'))
  const button = buttons.find(item => item.textContent?.trim() === text)
  if (!button) throw new Error(`Teleported button not found: ${text}`)
  return button
}

function headerButtonByText(text: string) {
  const button = Array.from(document.querySelectorAll<HTMLButtonElement>('#page-header-actions button'))
    .find(item => item.textContent?.includes(text))
  if (!button) throw new Error(`Header button not found: ${text}`)
  return button
}

function filterActionButtonByLabel(label: string) {
  const button = document.querySelector<HTMLButtonElement>(`#app-filter-actions button[aria-label="${label}"]`)
  if (!button) throw new Error(`Filter action button not found: ${label}`)
  return button
}

function readBlobText(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.addEventListener('load', () => resolve(String(reader.result)))
    reader.addEventListener('error', () => reject(reader.error))
    reader.readAsText(blob)
  })
}

describe('AgentAudit', () => {
  beforeEach(() => {
    setListViewport(true)
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-filter-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    exportedBlob = null
    createObjectURL = vi.fn((blob: Blob) => {
      exportedBlob = blob
      return 'blob:audit'
    })
    revokeObjectURL = vi.fn()
    Object.defineProperty(URL, 'createObjectURL', { value: createObjectURL, writable: true })
    Object.defineProperty(URL, 'revokeObjectURL', { value: revokeObjectURL, writable: true })
    clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    mockAuditResponses()
  })

  afterEach(() => {
    mountedWrappers.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('shows module disabled state and skips audit requests', async () => {
    setupAppStore()
    moduleDisabled.value = true
    const wrapper = await mountAgentAudit()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalledWith('agents/audit', expect.anything())
    expect(wrapper.text()).toContain('代理商系统已禁用')
    expect(wrapper.text()).toContain('当前应用的代理商系统未启用')
  })

  it('shows empty state and skips requests when no app is selected', async () => {
    const appStore = useAppStore()
    appStore.apps = []
    appStore.setCurrentApp(null)
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps') return Promise.resolve({ data: [] })
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountAgentAudit()

    expect(useAppStore().currentAppId).toBeNull()
    expect(mockedApiGet).not.toHaveBeenCalledWith('agents/audit', expect.anything())
    expect(wrapper.text()).toContain('暂无提卡审计，请先创建应用')
    expect(wrapper.find('.shadow-none.border-muted').exists()).toBe(false)
    expect(document.querySelector('[data-testid="agent-audit-mobile-export-button"]')).toBeNull()
  })

  it('loads apps before querying audit records when the page opens without an app list', async () => {
    const appStore = useAppStore()
    appStore.apps = []
    appStore.setCurrentApp(null)
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps') {
        return Promise.resolve({ data: [{ app_id: 'app-1', name: 'Main App', status: 'active' }] })
      }
      if (url === 'agents/audit') {
        return Promise.resolve({ data: { items: records } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountAgentAudit()

    expect(appStore.currentAppId).toBe('app-1')
    expect(mockedApiGet).toHaveBeenCalledWith('/apps')
    expect(mockedApiGet).toHaveBeenCalledWith('agents/audit', { params: { app_id: 'app-1' } })
    expect(wrapper.text()).not.toContain('暂无提卡审计，请先创建应用')
  })

  it('loads audit records when module is enabled', async () => {
    setupAppStore()
    const wrapper = await mountAgentAudit()

    expect(mockedApiGet).toHaveBeenCalledWith('agents/audit', { params: { app_id: 'app-1' } })
    expect(wrapper.text()).toContain('CARD-USED-001')
    expect(wrapper.text()).toContain('Gold Agent')
    expect(wrapper.text()).toMatch(/\d{4}-\d{2}-\d{2} \d{2}:\d{2}/)
    expect(wrapper.text()).not.toContain('2026-05-17T10:05:00Z')
    expect(wrapper.text()).not.toContain('2026-05-17T10:20:00Z')
    expect(headerButtonByText('导出').classList.contains('hidden')).toBe(true)
    expect(headerButtonByText('导出').classList.contains('sm:inline-flex')).toBe(true)
    const mobileExportButton = filterActionButtonByLabel('导出提卡审计')
    expect(mobileExportButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileExportButton.classList.contains('w-8')).toBe(true)
    expect(mobileExportButton.textContent?.trim()).toBe('')
    expect(headerButtonByText('刷新').classList.contains('hidden')).toBe(true)
    expect(headerButtonByText('刷新').classList.contains('sm:inline-flex')).toBe(true)
    expect(wrapper.get('[data-testid="list-search-field"]').classes()).toEqual(
      expect.arrayContaining(['flex-1', 'sm:min-w-[220px]'])
    )
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).toEqual(
      expect.arrayContaining(['w-auto', 'shrink-0', 'sm:w-auto', 'sm:overflow-visible'])
    )
    expect(wrapper.get('[data-testid="agent-audit-page"]').classes()).toContain('overflow-hidden')
    expect(wrapper.get('[data-testid="agent-audit-list-scroll"]').classes()).toEqual(
      expect.arrayContaining(['-mx-3', 'overflow-y-auto', 'px-3', 'md:-mx-4', 'md:px-4'])
    )
    expect(wrapper.get('[data-testid="agent-audit-content"]').classes()).toContain('space-y-3')
    expect(wrapper.get('[data-testid="agent-audit-status-filter-select"]').classes()).toEqual(
      expect.arrayContaining(['w-24', 'shrink-0', 'sm:hidden'])
    )
    expect(wrapper.get('#agent-audit-status-filter-label').attributes('for')).toBe('agent-audit-status-filter')
    expect(wrapper.get('[data-testid="agent-audit-status-filter-select"]').attributes('id')).toBe('agent-audit-status-filter-trigger')
    expect(wrapper.get('[data-testid="agent-audit-status-filter-select"]').attributes('aria-labelledby')).toBe('agent-audit-status-filter-label')
    expect(wrapper.get('[data-testid="agent-audit-status-filter-chip-expired"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="agent-audit-status-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="agent-audit-status-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
  })

  it('reloads audit records with keyword and status filters', async () => {
    setupAppStore()
    const wrapper = await mountAgentAudit()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('CARD')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('agents/audit', {
      params: {
        app_id: 'app-1',
        keyword: 'CARD'
      }
    })

    await wrapper.get('[data-testid="agent-audit-status-filter-chip-expired"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('agents/audit', {
      params: {
        app_id: 'app-1',
        status: 'expired',
        keyword: 'CARD'
      }
    })
  })

  it('renders audit record business fields', async () => {
    setupAppStore()
    const wrapper = await mountAgentAudit()

    expect(wrapper.text()).toContain('CARD-USED-001')
    expect(wrapper.text()).toContain('Gold Agent')
    expect(wrapper.text()).toContain('月度会员')
    expect(wrapper.text()).toMatch(/\d{4}-\d{2}-\d{2} \d{2}:\d{2}/)
    expect(wrapper.text()).not.toContain('2026-05-17T10:05:00Z')
    expect(wrapper.text()).not.toContain('当前筛选条件下没有提卡审计记录')
    await wrapper.get('[data-testid="agent-audit-desktop-row"]').trigger('click')
    expect(wrapper.get('[data-testid="agent-audit-desktop-details"]').text()).toContain('alice')
    expect(wrapper.text()).not.toContain('2026-05-17T10:20:00Z')
    expect(wrapper.text()).toContain('已使用')
    expect(wrapper.text()).toContain('CARD-UNUSED-002')
    expect(wrapper.text()).toContain('未使用')
  })

  it('aligns the fetch-time left edge to the search and filter midpoint', async () => {
    setListViewport(true, 640, 1024)
    setupAppStore()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 120, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 124, width: 291, height: 28 }),
        'agent-audit-desktop-row': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 56 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountAgentAudit()
    await flushPromises()

    expect(wrapper.get('[data-testid="agent-audit-desktop-row"]').attributes('data-grid-template')).toBe(
      '394.7px 254.65px 254.65px 128px 68px 99px'
    )
  })

  it('shows status in the desktop row and usage details after expansion', async () => {
    setupAppStore()
    const wrapper = await mountAgentAudit()

    const unusedRow = wrapper.findAll('[data-testid="agent-audit-desktop-row"]')[1]
    if (!unusedRow) throw new Error('Expected an unused audit record row')
    const cells = Array.from(unusedRow.element.children) as HTMLElement[]
    const fetchTimeCell = cells[3]
    const statusCell = cells[4]
    if (!statusCell || !fetchTimeCell) throw new Error('Expected status and fetch-time cells')

    expect(cells[0]?.textContent).toContain('Silver Agent')
    expect(cells[1]?.textContent).toContain('CARD-UNUSED-002')
    expect(unusedRow.get('[data-testid="agent-audit-desktop-agent"]').getComponent(IdenticonAvatar).props('kind')).toBe('agent')
    expect(statusCell.textContent).toContain('未使用')
    expect(fetchTimeCell.textContent).toMatch(/\d{4}-\d{2}-\d{2} \d{2}:\d{2}/)

    await unusedRow.trigger('click')
    const detailCells = Array.from(wrapper.get('[data-testid="agent-audit-desktop-details"]').element.children) as HTMLElement[]
    expect(detailCells[1]?.textContent).toContain('使用用户')
    expect(detailCells[1]?.textContent).toContain('-')
    expect(detailCells[3]?.textContent).toContain('使用时间')
  })

  it('shows empty state when audit list is empty', async () => {
    setupAppStore()
    mockAuditResponses([])
    const wrapper = await mountAgentAudit()

    expect(wrapper.text()).toContain('暂无提卡审计记录')
    expect(wrapper.text()).toContain('当前筛选条件下没有提卡审计记录')
  })

  it('shows error state and toast when audit list fails', async () => {
    setupAppStore()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'agents/audit') {
        return Promise.reject({ response: { data: { message: '审计失败' } } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountAgentAudit()

    expect(wrapper.text()).toContain('提卡审计加载失败')
    expect(wrapper.text()).toContain('审计失败')
    expect(toast.error).toHaveBeenCalledWith('审计失败')
  })

  it('exports audit records from header action', async () => {
    setupAppStore()
    await mountAgentAudit()
    mockedApiGet.mockClear()

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('agents/audit/export', {
      params: { app_id: 'app-1' }
    })
    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob))
    expect(clickSpy).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:audit')
    expect(toast.success).toHaveBeenCalledWith('已导出 2 条提卡审计记录')
  })

  it('exports audit records with status filter', async () => {
    setupAppStore()
    const wrapper = await mountAgentAudit()

    await wrapper.get('[data-testid="agent-audit-status-filter-chip-used"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()
    mockedApiGet.mockClear()

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('agents/audit/export', {
      params: {
        app_id: 'app-1',
        status: 'used'
      }
    })
  })

  it('warns when the audit export is truncated and keeps the server-masked card code', async () => {
    setupAppStore()
    await mountAgentAudit()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'agents/audit') {
        return Promise.resolve({ data: { items: records } })
      }
      if (url === 'agents/audit/export') {
        return Promise.resolve({
          data: {
            count: 10000,
            limit: 10000,
            truncated: true,
            records: [{
              card_code: 'CARD****1234',
              agent_name: 'Gold Agent',
              product_name: '月度会员',
              fetch_time: '2026-05-17T10:05:00Z',
              status: 'used',
              use_user: 'alice'
            }]
          }
        })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(exportedBlob).not.toBeNull()
    if (!exportedBlob) throw new Error('Expected export blob')
    const csv = await readBlobText(exportedBlob)
    expect(csv).toContain('CARD****1234')
    expect(csv).not.toContain('CARD-CODE-1234')
    expect(toast.warning).toHaveBeenCalledWith('已导出前 10000 条提卡审计记录，结果已截断')
    expect(toast.success).not.toHaveBeenCalledWith(expect.stringContaining('已导出'))
  })

  it('shows export error when audit export fails', async () => {
    setupAppStore()
    await mountAgentAudit()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'agents/audit/export') {
        return Promise.reject({ response: { data: { message: '导出审计失败' } } })
      }
      if (url === 'agents/audit') {
        return Promise.resolve({ data: { items: records } })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('导出审计失败')
    expect(createObjectURL).not.toHaveBeenCalled()
  })

  it('disables export action when audit list is empty', async () => {
    setupAppStore()
    mockAuditResponses([])
    await mountAgentAudit()

    const exportButton = teleportedButtonByText('导出')
    expect(exportButton.disabled).toBe(true)
    exportButton.click()
    await flushPromises()

    expect(mockedApiGet).not.toHaveBeenCalledWith('agents/audit/export', expect.anything())
  })

  it('opens audit detail dialog from row action', async () => {
    setupAppStore()
    const wrapper = await mountAgentAudit()

    await wrapper.get('button[aria-label="查看详情"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('卡密详情')
    expect(wrapper.text()).toContain('卡密信息')
    expect(wrapper.text()).toContain('提取记录')
    expect(wrapper.text()).toContain('使用信息')
    expect(wrapper.text()).toContain('SUP-20260517-0001')
    expect(wrapper.text()).toContain('CARD-USED-001')
    expect(wrapper.text()).toContain('alice')
  })

  it('refreshes audit records successfully', async () => {
    setupAppStore()
    await mountAgentAudit()
    mockedApiGet.mockClear()

    headerButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('agents/audit', { params: { app_id: 'app-1' } })
    expect(useAppStore().currentAppId).toBe('app-1')
    expect(toast.success).toHaveBeenCalledWith('提卡审计已刷新')
  })

  it('keeps cached audit records and shows stale alert when refresh fails', async () => {
    setupAppStore()
    const wrapper = await mountAgentAudit()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'agents/audit') {
        return Promise.reject({ response: { data: { message: '刷新审计失败' } } })
      }
      return Promise.resolve({ data: {} })
    })

    headerButtonByText('刷新').click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的提卡审计')
    expect(wrapper.text()).toContain('CARD-USED-001')
    expect(toast.error).toHaveBeenCalledWith('刷新审计失败')
  })

  it('reloads module status and audit records when current app changes', async () => {
    setupAppStore()
    await mountAgentAudit()
    mockedApiGet.mockClear()
    checkModuleStatus.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('agents/audit', { params: { app_id: 'app-2' } })
  })
})
