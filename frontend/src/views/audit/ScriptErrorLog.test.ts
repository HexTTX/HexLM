/******************************************************************************
 *  File: frontend/src/views/audit/ScriptErrorLog.test.ts
 *  Description: Frontend module for ScriptErrorLog test, with helpers and types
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
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ScriptErrorLog from './ScriptErrorLog.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn()
}

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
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
  DialogFooter: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<div><slot /></div>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)

const logs = [
  {
    id: 1,
    created_at: '2026-05-18T08:30:00Z',
    app_id: 'app-1',
    license_user_id: 'license-user-1',
    username: 'HexUser',
    session_id: 'session-1',
    device_id: 'HEX-DEVICE-1',
    device_info: 'Windows 11',
    client_version: '1.0.0',
    ip: '127.0.0.1',
    location: '广西玉林',
    carrier: '中国电信',
    user_agent: 'HexLM/1.0',
    level: 'error',
    module: 'payment',
    error_code: 'PAY-500',
    message: '支付脚本异常',
    stack: 'Error: 支付失败\n    at pay.js:42:7',
    file_name: 'pay.js',
    line_no: 42,
    column_no: 7,
    extra_data: '{"order_no":"ORD-001"}'
  },
  {
    id: 2,
    created_at: '2026-05-18T09:00:00Z',
    app_id: 'app-1',
    license_user_id: 'license-user-2',
    username: 'WarnUser',
    session_id: 'session-2',
    device_id: 'HEX-DEVICE-2',
    device_info: 'Windows 10',
    client_version: '1.0.1',
    ip: '10.0.0.2',
    location: '未知地区',
    carrier: '',
    user_agent: 'HexLM/1.0.1',
    level: 'warning',
    module: 'license',
    error_code: 'LIC-WARN',
    message: '授权脚本告警',
    stack: '',
    file_name: 'license.js',
    line_no: 0,
    column_no: 0,
    extra_data: ''
  }
]

const stats = {
  total: 28,
  error_count: 10,
  fatal_count: 2,
  warn_count: 16,
  today_count: 4,
  affected_users: 3
}

function setupCurrentApp(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function mockScriptErrorResponses(items = logs, total = 42) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'logs/script-errors') {
      return Promise.resolve({
        data: {
          items: items.map(item => ({ ...item })),
          total
        }
      })
    }
    if (url === 'logs/script-errors/stats') {
      return Promise.resolve({ data: { ...stats } })
    }
    return Promise.resolve({ data: {} })
  })
}

async function mountScriptErrorLog() {
  const wrapper = mount(ScriptErrorLog, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('[aria-label="搜索脚本错误日志"]')
}

function moduleInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('[aria-label="按模块筛选"]')
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) {
    const teleportedButton = Array.from(document.body.querySelectorAll('button'))
      .find(item => item.textContent?.includes(text))
    if (teleportedButton) return new DOMWrapper(teleportedButton)
    throw new Error(`Button not found: ${text}`)
  }
  return button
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

function logRow(wrapper: ReturnType<typeof mount>, message: string) {
  const row = wrapper.findAll('tr').find(item => item.text().includes(message))
  if (!row) throw new Error(`Script error row not found: ${message}`)
  return row
}

function requireWrapper<T>(item: T | undefined, message: string): T {
  if (!item) throw new Error(message)
  return item
}

describe('ScriptErrorLog', () => {
  let createObjectURL: ReturnType<typeof vi.fn>
  let revokeObjectURL: ReturnType<typeof vi.fn>
  let clickSpy: ReturnType<typeof vi.fn>

  beforeEach(() => {
    setListViewport(true)
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-filter-actions"></div>'
    vi.clearAllMocks()
    mockScriptErrorResponses()
    createObjectURL = vi.fn(() => 'blob:script-errors')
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
  })

  it('skips script error requests without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountScriptErrorLog()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无数据，请先创建应用')
    expect(wrapper.find('.shadow-none.border-muted').exists()).toBe(false)
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
    expect(moduleInput(wrapper).attributes('disabled')).toBeDefined()
    expect(buttonByText(wrapper, '刷新').attributes('disabled')).toBeDefined()
    expect(teleportedButtonByText('导出').hasAttribute('disabled')).toBe(true)
    expect(document.querySelector('[data-testid="script-error-mobile-export-button"]')).toBeNull()
  })

  it('loads script error logs and renders rows and pagination', async () => {
    setupCurrentApp()
    const wrapper = await mountScriptErrorLog()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/script-errors', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('PAY-500')
    expect(wrapper.text()).toContain('支付脚本异常')
    expect(wrapper.text()).toContain('HexUser')
    expect(wrapper.text()).toContain('HEX-DEVICE-1')
    expect(wrapper.text()).toContain('pay.js')
    expect(wrapper.text()).toContain('42:7')
    expect(wrapper.text()).toContain('LIC-WARN')
    expect(wrapper.text()).toContain('授权脚本告警')
    expect(wrapper.text()).toContain('警告')
    expect(wrapper.text()).not.toContain('warning')
    expect(wrapper.text()).toContain('共 42 条记录')
    expect(wrapper.text()).toContain('当前第 1 / 3 页')
    expect(wrapper.get('[data-testid="script-error-desktop-table"]').findAll('th').map(header => header.text())).toEqual(['用户', '模块 / 错误', '设备', '位置', '级别', '时间', '操作'])
    const paginationBar = wrapper.get('[data-testid="script-error-pagination-bar"]')
    expect(paginationBar.classes()).toContain('py-2')
    expect(paginationBar.classes()).not.toContain('py-3')
    const paginationButtons = wrapper.findAll('[data-testid="script-error-pagination-button"]')
    expect(paginationButtons).toHaveLength(2)
    paginationButtons.forEach((button) => {
      expect(button.classes()).toContain('h-7')
      expect(button.classes()).toContain('px-2')
    })
    expect(wrapper.find('#script-error-search').exists()).toBe(true)
    expect(wrapper.get('label[for="script-error-search"]').text()).toBe('搜索脚本错误日志')
    expect(searchInput(wrapper).classes()).toContain('app-control-panel')
    expect(wrapper.find('#script-error-module').exists()).toBe(true)
    expect(wrapper.get('label[for="script-error-module"]').text()).toBe('按模块筛选')
    expect(moduleInput(wrapper).classes()).toContain('app-control-panel')
    expect(wrapper.find('#script-error-level-filter').exists()).toBe(true)
    expect(wrapper.get('label[for="script-error-level-filter"]').text()).toBe('筛选错误级别')
    expect(wrapper.get('[data-testid="script-error-level-filter-select"]').attributes('aria-labelledby')).toBe('script-error-level-filter-label')
    expect(wrapper.get('[data-testid="script-error-level-filter-select"]').classes()).toContain('app-control-panel')
    expect(wrapper.find('[title="payment"]').exists()).toBe(false)
    expect(wrapper.find('[title="支付脚本异常"]').exists()).toBe(false)
    expect(wrapper.find('[title="1.0.0"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="script-error-module-tooltip-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="script-error-message-tooltip-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="script-error-client-tooltip-1"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="script-error-page"]').classes()).toEqual(
      expect.arrayContaining(['overflow-hidden', 'p-3', 'md:p-4'])
    )
    expect(wrapper.get('[data-testid="script-error-list-scroll"]').classes()).toEqual(
      expect.arrayContaining(['-mx-3', 'overflow-y-auto', 'px-3', 'md:-mx-4', 'md:px-4'])
    )
    expect(wrapper.get('[data-testid="script-error-content"]').classes()).toContain('space-y-3')
  })

  it('renders compact mobile error cards with a single expanded detail', async () => {
    setupCurrentApp()
    setListViewport(false)
    const wrapper = await mountScriptErrorLog()

    const cards = wrapper.findAll('[data-testid="script-error-mobile-card"]')
    expect(cards).toHaveLength(2)
    const firstCard = cards[0]!
    const secondCard = cards[1]!
    expect(firstCard.classes()).toContain('app-content-panel')
    expect(firstCard.classes()).toContain('xl:hidden')
    expect(firstCard.text()).toContain('支付脚本异常')
    expect(firstCard.text()).toContain('异常')
    expect(firstCard.text()).toContain('payment')
    expect(wrapper.text()).not.toContain('Error: 支付失败')
    const summaryRow = firstCard.get('[data-testid="script-error-mobile-summary-row"]')
    expect(summaryRow.text()).toContain('支付脚本异常')
    const actions = firstCard.get('[data-testid="script-error-mobile-actions"]')
    expect(actions.classes()).toEqual(expect.arrayContaining(['flex-col', 'items-center']))
    expect(actions.find('[data-testid="script-error-mobile-detail-button"]').exists()).toBe(true)

    await firstCard.trigger('click')
    expect(wrapper.text()).toContain('Error: 支付失败')
    expect(wrapper.text()).toContain('pay.js:42:7')

    await secondCard.trigger('click')
    expect(wrapper.text()).not.toContain('Error: 支付失败')
    expect(secondCard.text()).toContain('license.js')
  })

  it('uses aligned error cards on compact desktop while retaining the wide table', async () => {
    setListViewport(true, 640, 990)
    setupCurrentApp()
    const compactWrapper = await mountScriptErrorLog()

    const compactCards = compactWrapper.findAll('[data-testid="script-error-compact-card"]')
    expect(compactCards).toHaveLength(logs.length)
    expect(compactCards[0]!.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:block', 'xl:hidden']))
    expect(compactCards[0]!.text()).toContain('错误')
    expect(compactWrapper.find('[data-testid="script-error-desktop-table"]').exists()).toBe(false)
    compactWrapper.unmount()

    setListViewport(true, 640, 1280)
    setupCurrentApp()
    const wideWrapper = await mountScriptErrorLog()

    expect(wideWrapper.findAll('[data-testid="script-error-compact-card"]')).toHaveLength(0)
    expect(wideWrapper.find('[data-testid="script-error-desktop-table"]').exists()).toBe(true)
  })

  it('keeps the wide table with its empty row when no script errors are returned', async () => {
    setListViewport(true, 640, 1280)
    setupCurrentApp()
    mockScriptErrorResponses([], 0)
    const wrapper = await mountScriptErrorLog()

    const table = wrapper.get('[data-testid="script-error-desktop-table"]')
    expect(table.text()).toContain('暂无脚本错误日志')
    expect(wrapper.find('[data-testid="script-error-pagination-bar"]').exists()).toBe(false)
  })

  it('adapts script error toolbar actions and filters for mobile only', async () => {
    setupCurrentApp()
    const wrapper = await mountScriptErrorLog()

    const exportButton = teleportedButtonByText('导出')
    const refreshButton = teleportedButtonByText('刷新')
    expect(exportButton.classList.contains('hidden')).toBe(true)
    expect(exportButton.classList.contains('sm:inline-flex')).toBe(true)
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)

    const mobileExportButton = filterActionButtonByLabel('导出脚本错误')
    expect(mobileExportButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileExportButton.classList.contains('w-8')).toBe(true)
    expect(mobileExportButton.textContent?.trim()).toBe('')

    expect(wrapper.get('[data-testid="script-error-level-filter-select"]').classes()).toEqual(expect.arrayContaining(['sm:hidden', 'w-24']))
    expect(wrapper.get('[data-testid="script-error-level-filter-select"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="script-error-level-filter-chip-fatal"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="script-error-level-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="script-error-level-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    expect(moduleInput(wrapper).classes()).toEqual(expect.arrayContaining(['w-24', 'shrink-0', 'sm:w-36']))
    expect(searchInput(wrapper).classes()).toContain('app-control-panel')
    expect(moduleInput(wrapper).classes()).toContain('app-control-panel')
  })

  it('reloads logs with keyword module level and page filters', async () => {
    setupCurrentApp()
    const wrapper = await mountScriptErrorLog()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('支付')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/script-errors', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1',
        keyword: '支付'
      }
    })

    await moduleInput(wrapper).setValue('payment')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/script-errors', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1',
        keyword: '支付',
        module: 'payment'
      }
    })

    await wrapper.get('[data-testid="script-error-level-filter-chip-fatal"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/script-errors', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1',
        keyword: '支付',
        level: 'fatal',
        module: 'payment'
      }
    })

    const pageButtons = wrapper.findAll('button')
    await requireWrapper(pageButtons[pageButtons.length - 1], 'Next page button not found').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/script-errors', {
      params: {
        page: 2,
        page_size: 20,
        app_id: 'app-1',
        keyword: '支付',
        level: 'fatal',
        module: 'payment'
      }
    })
  })

  it('refreshes logs successfully', async () => {
    setupCurrentApp()
    const wrapper = await mountScriptErrorLog()
    mockedApiGet.mockClear()

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/script-errors', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('脚本错误日志已刷新')
  })

  it('shows script error detail dialog', async () => {
    setupCurrentApp()
    const wrapper = await mountScriptErrorLog()

    await logRow(wrapper, '支付脚本异常').find('button').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('脚本错误详情')
    expect(wrapper.text()).toContain('日志 ID: 1')
    expect(wrapper.text()).toContain('错误时间')
    expect(wrapper.text()).toContain('错误级别')
    expect(wrapper.text()).toContain('所属模块')
    expect(wrapper.text()).toContain('payment')
    expect(wrapper.text()).toContain('错误码')
    expect(wrapper.text()).toContain('PAY-500')
    expect(wrapper.text()).toContain('license-user-1')
    expect(wrapper.text()).toContain('Error: 支付失败')

    expect(wrapper.get('[data-testid="script-error-detail-message-compact"]').text()).toContain('支付脚本异常')
    expect(wrapper.find('[data-testid="script-error-detail-message-expanded"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="script-error-detail-stack"]').classes()).toEqual(expect.arrayContaining(['max-h-52', 'overflow-y-auto']))

    const contextToggle = wrapper.get('[data-testid="script-error-detail-context-toggle"]')
    expect(contextToggle.text()).toContain('诊断上下文')
    expect(wrapper.find('[data-testid="script-error-detail-context"]').exists()).toBe(false)

    await contextToggle.trigger('click')

    const context = wrapper.get('[data-testid="script-error-detail-context"]')
    expect(context.text()).toContain('设备 ID')
    expect(context.text()).toContain('HEX-DEVICE-1')
    expect(context.text()).toContain('127.0.0.1 [广西玉林]')
    expect(context.text()).toContain('{"order_no":"ORD-001"}')
    expect(context.text()).toContain('HexLM/1.0')
  })

  it('exports all matching logs as csv', async () => {
    setupCurrentApp()
    await mountScriptErrorLog()
    mockedApiGet.mockClear()

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/script-errors', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob))
    expect(clickSpy).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:script-errors')
    expect(toast.success).toHaveBeenCalledWith('已导出 2 条错误日志')
  })

  it('shows export error and restores export action when export fails', async () => {
    setupCurrentApp()
    await mountScriptErrorLog()
    mockedApiGet.mockClear()
    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '脚本错误日志导出失败' } } })

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/script-errors', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(toast.error).toHaveBeenCalledWith('脚本错误日志导出失败')
    expect(createObjectURL).not.toHaveBeenCalled()
    expect(clickSpy).not.toHaveBeenCalled()
    expect(teleportedButtonByText('导出')).toBeTruthy()
  })

  it('shows initial load error and stale data on refresh failure', async () => {
    setupCurrentApp()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'logs/script-errors') {
        return Promise.reject({ response: { data: { message: '脚本日志失败' } } })
      }
      if (url === 'logs/script-errors/stats') {
        return Promise.resolve({ data: { ...stats } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountScriptErrorLog()

    expect(wrapper.text()).toContain('脚本错误日志加载失败')
    expect(wrapper.text()).toContain('脚本日志失败')
    expect(wrapper.findAll('button').filter(button => button.text().includes('重新加载'))).toHaveLength(0)
    expect(toast.error).toHaveBeenCalledWith('脚本日志失败')
    wrapper.unmount()
    document.body.innerHTML = '<div id="page-header-actions"></div>'

    mockScriptErrorResponses()
    const cachedWrapper = await mountScriptErrorLog()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'logs/script-errors') {
        return Promise.reject({ response: { data: { message: '刷新失败' } } })
      }
      if (url === 'logs/script-errors/stats') {
        return Promise.resolve({ data: { ...stats } })
      }
      return Promise.resolve({ data: {} })
    })

    await buttonByText(cachedWrapper, '刷新').trigger('click')
    await flushPromises()

    expect(cachedWrapper.text()).toContain('当前显示的是上次成功加载的脚本错误日志')
    expect(cachedWrapper.text()).toContain('刷新失败')
    expect(cachedWrapper.text()).toContain('支付脚本异常')
  })

  it('keeps mobile initial load errors free of inline retry actions', async () => {
    setListViewport(false)
    setupCurrentApp()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'logs/script-errors') {
        return Promise.reject({ response: { data: { message: '移动端脚本日志失败' } } })
      }
      if (url === 'logs/script-errors/stats') {
        return Promise.resolve({ data: { ...stats } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountScriptErrorLog()

    expect(wrapper.findAll('button').filter(button => button.text().includes('重新加载'))).toHaveLength(0)
    expect(teleportedButtonByText('刷新')).toBeTruthy()
  })

  it('reloads script error logs when current app changes', async () => {
    setupCurrentApp()
    await mountScriptErrorLog()
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/script-errors', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-2'
      }
    })
  })

  it('clears cached script error logs and stats when current app is cleared', async () => {
    setupCurrentApp()
    const wrapper = await mountScriptErrorLog()
    expect(wrapper.text()).toContain('支付脚本异常')
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp(null)
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无数据，请先创建应用')
    expect(wrapper.text()).not.toContain('支付脚本异常')
    expect(buttonByText(wrapper, '刷新').attributes('disabled')).toBeDefined()
    expect(teleportedButtonByText('导出').hasAttribute('disabled')).toBe(true)
  })

  it('queries script error logs globally without app_id for auditors lacking app:view', async () => {
    const userStore = useUserStore()
    userStore.setLogin('auditor-token', { id: 'aud-1', username: 'auditor', role: 'auditor' })
    const appStore = useAppStore()
    appStore.apps = []
    appStore.setCurrentApp(null)

    const wrapper = await mountScriptErrorLog()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/script-errors', {
      params: {
        page: 1,
        page_size: 20
      }
    })
    expect(wrapper.text()).not.toContain('暂无数据，请先创建应用')
    expect(wrapper.text()).toContain('支付脚本异常')
    expect(searchInput(wrapper).attributes('disabled')).toBeUndefined()
    expect(buttonByText(wrapper, '刷新').attributes('disabled')).toBeUndefined()
    expect(teleportedButtonByText('导出').hasAttribute('disabled')).toBe(false)
  })

  it('renders working pagination controls on viewports below xl', async () => {
    for (const [isDesktop, breakpoint, width] of [[false, 640, 390], [true, 640, 990]] as const) {
      setListViewport(isDesktop, breakpoint, width)
      setupCurrentApp()
      mockedApiGet.mockClear()
      const wrapper = await mountScriptErrorLog()

      const paginationBar = wrapper.get('[data-testid="script-error-pagination-bar"]')
      expect(paginationBar.text()).toContain('共 42 条记录')
      expect(paginationBar.text()).toContain('当前第 1 / 3 页')
      const buttons = paginationBar.findAll('[data-testid="script-error-pagination-button"]')
      expect(buttons).toHaveLength(2)
      expect(buttons[0]!.attributes('disabled')).toBeDefined()
      expect(buttons[1]!.attributes('disabled')).toBeUndefined()

      await buttons[1]!.trigger('click')
      await flushPromises()

      expect(mockedApiGet).toHaveBeenLastCalledWith('logs/script-errors', {
        params: {
          page: 2,
          page_size: 20,
          app_id: 'app-1'
        }
      })
      wrapper.unmount()
    }
  })
})
