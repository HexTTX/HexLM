/******************************************************************************
 *  File: frontend/src/views/audit/CompensationRecord.test.ts
 *  Description: Frontend module for CompensationRecord test, with helpers and types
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
import CompensationRecord from './CompensationRecord.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  rejected: vi.fn()
}

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn()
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
  Select: { props: ['modelValue'], emits: ['update:modelValue'], template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>' },
  SelectContent: {
    props: ['align', 'class'],
    template: '<slot />'
  },
  SelectItem: { props: ['value'], template: '<option :value="value"><slot /></option>' },
  SelectTrigger: { template: '<div><slot /></div>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)

const records = [
  {
    record_id: 'comp-1',
    created_at: '2026-05-18T08:30:00Z',
    app_id: 'app-1',
    license_user_id: 'license-user-1',
    username: 'HexUser',
    type: 'time',
    time_value: 120,
    points_value: 0,
    reason: '服务中断补偿',
    status: 'pending',
    operator_id: 0,
    operator_name: '',
    processed_at: null,
    user_id: 'admin-1'
  },
  {
    record_id: 'comp-2',
    created_at: '2026-05-18T09:00:00Z',
    app_id: 'app-1',
    license_user_id: 'license-user-2',
    username: 'PointUser',
    type: 'points',
    time_value: 0,
    points_value: 30,
    reason: '活动补发点数',
    status: 'approved',
    operator_id: 1,
    operator_name: 'Admin',
    processed_at: '2026-05-18T09:10:00Z',
    user_id: 'admin-1'
  },
  {
    record_id: 'comp-3',
    created_at: '2026-05-18T09:30:00Z',
    app_id: 'app-1',
    license_user_id: 'license-user-3',
    username: 'RejectUser',
    type: 'refund',
    time_value: 0,
    points_value: 0,
    reason: '退款凭证不完整',
    status: 'rejected',
    operator_id: 1,
    operator_name: 'Auditor',
    processed_at: '2026-05-18T09:40:00Z',
    user_id: 'admin-1'
  }
]

const stats = {
  total: 3,
  pending: 1,
  approved: 1,
  rejected: 1,
  total_time: 120,
  total_points: 30
}

function setupCurrentApp(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function setAdminViewport(width: number) {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({
      matches:
        (query === '(min-width: 640px)' && width >= 640) ||
        (query === '(min-width: 640px) and (max-width: 1279px)' && width >= 640 && width < 1280) ||
        (query === '(min-width: 1280px)' && width >= 1280),
      media: query,
      onchange: null,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      addListener: () => undefined,
      removeListener: () => undefined,
      dispatchEvent: () => false,
    }),
  })
}

function mockCompensationResponses(items = records) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'compensations') {
      return Promise.resolve({ data: { items: items.map(item => ({ ...item })) } })
    }
    if (url === 'compensations/stats') {
      return Promise.resolve({ data: { ...stats } })
    }
    if (url === '/license/users') {
      return Promise.resolve({
        data: {
          items: [
            {
              id: 'license-user-alpha',
              app_id: 'app-1',
              username: 'AlphaUser',
              status: 'active',
              balance_time: 120,
              balance_points: 30
            }
          ],
          total: 1
        }
      })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiPut.mockResolvedValue({ data: {} })
}

async function mountCompensationRecord() {
  const wrapper = mount(CompensationRecord, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#compensation-search')
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function teleportedButtonByText(text: string) {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.includes(text))
  if (!button) throw new Error(`Teleported button not found: ${text}`)
  return button
}

function appFilterActionButton(testId: string) {
  const button = document.querySelector<HTMLButtonElement>(`#app-filter-actions [data-testid="${testId}"]`)
  if (!button) throw new Error(`App filter action not found: ${testId}`)
  return button
}

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, placeholder: string) {
  const input = wrapper.findAll('input').find(item => item.attributes('placeholder') === placeholder)
  if (!input) throw new Error(`Input not found: ${placeholder}`)
  return input
}

function recordRow(wrapper: ReturnType<typeof mount>, username: string) {
  const card = wrapper.findAll('[data-testid="compensation-desktop-card"]').find(item => item.text().includes(username))
  if (!card) throw new Error(`Compensation card not found: ${username}`)
  return card
}

function formLabels(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('label').map(item => item.text())
}

function requireWrapper<T>(item: T | undefined, message: string): T {
  if (!item) throw new Error(message)
  return item
}

describe('CompensationRecord', () => {
  let createObjectURL: ReturnType<typeof vi.fn>
  let revokeObjectURL: ReturnType<typeof vi.fn>
  let clickSpy: ReturnType<typeof vi.fn>

  beforeEach(() => {
    setListViewport(true)
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="app-filter-actions"></div><div id="page-header-actions"></div>'
    vi.clearAllMocks()
    mockCompensationResponses()
    createObjectURL = vi.fn(() => 'blob:compensation-records')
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

  it('skips compensation requests without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountCompensationRecord()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无补偿记录，请先创建应用')
    expect(wrapper.text()).not.toContain('创建第一条补偿记录')
    expect(wrapper.find('.shadow-none.border-muted').exists()).toBe(false)
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="compensation-status-filters"]').classes()).not.toContain('py-0.5')
    expect(teleportedButtonByText('刷新').hasAttribute('disabled')).toBe(true)
    expect(document.querySelector('[data-testid="compensation-mobile-export-button"]')).toBeNull()
    expect(document.querySelector('[data-testid="compensation-mobile-create-button"]')).toBeNull()
  })

  it('mounts without extraneous select content attribute warnings', async () => {
    setupCurrentApp('app-1')
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined)

    await mountCompensationRecord()

    expect(warn.mock.calls.flat().join('\n')).not.toContain('Extraneous non-props attributes')
  })

  it('aligns the desktop audit status divider to the search and filter midpoint', async () => {
    setupCurrentApp('app-1')
    setAdminViewport(1280)
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1280 })
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'compensation-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'compensation-status-filters': DOMRect.fromRect({ x: 972, y: 123, width: 291, height: 32 }),
        'compensation-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 110 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCompensationRecord()

    expect(wrapper.get('[data-testid="compensation-desktop-main"]').attributes('style')).toContain(
      'grid-template-columns: 348px 223px 333px 88px 207px;'
    )
  })

  it('uses a local grid without reading toolbar geometry below the wide desktop boundary', async () => {
    setupCurrentApp('app-1')
    setAdminViewport(1100)
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1100 })
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'compensation-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 800, height: 36 }),
        'compensation-status-filters': DOMRect.fromRect({ x: 872, y: 121, width: 291, height: 36 }),
        'compensation-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1099, height: 110 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCompensationRecord()
    const row = wrapper.get('[data-testid="compensation-desktop-main"]')

    expect(row.attributes('style') ?? '').not.toContain('grid-template-columns:')
    expect(row.classes()).toEqual(expect.arrayContaining([
      'sm:grid-cols-[minmax(190px,1.25fr)_minmax(180px,1fr)_minmax(180px,1.2fr)_72px_72px]',
      'xl:grid-cols-[minmax(260px,1.25fr)_minmax(180px,0.8fr)_minmax(260px,1.2fr)_88px_132px]'
    ]))
  })

  it('keeps the desktop portrait status filters beside the compensation search field', async () => {
    setupCurrentApp('app-1')
    setAdminViewport(990)

    const wrapper = await mountCompensationRecord()
    const searchField = wrapper.get('[data-testid="compensation-search-field"]')
    const filters = wrapper.get('[data-testid="compensation-status-filters"]')

    expect(searchField.classes()).toContain('flex-1')
    expect(searchField.classes()).not.toContain('sm:max-xl:w-full')
    expect(searchField.classes()).not.toContain('sm:max-xl:flex-none')
    expect(filters.classes()).toEqual(expect.arrayContaining([
      'w-auto',
      'shrink-0',
      'sm:w-auto',
    ]))
    expect(filters.classes()).not.toContain('sm:max-xl:w-full')
    expect(filters.classes()).not.toContain('sm:max-xl:justify-between')
  })

  it('loads compensation records and renders rows', async () => {
    setupCurrentApp()
    const wrapper = await mountCompensationRecord()

    expect(mockedApiGet).toHaveBeenCalledWith('compensations', {
      params: {
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('HexUser')
    expect(wrapper.text()).toContain('ID: license-user-1')
    expect(wrapper.text()).toContain('时长补偿')
    expect(wrapper.text()).toContain('+2 小时')
    expect(wrapper.text()).toContain('服务中断补偿')
    expect(wrapper.text()).toContain('PointUser')
    expect(wrapper.text()).toContain('点数补偿')
    expect(wrapper.text()).toContain('+30 点数')
    expect(wrapper.text()).toContain('活动补发点数')
    expect(wrapper.text()).toContain('Admin')
    expect(wrapper.text()).toContain('Auditor')

    expect(wrapper.get('[data-testid="compensation-toolbar"]').classes()).toEqual(expect.arrayContaining([
      'items-center',
      'gap-2',
      'sm:flex-row'
    ]))
    expect(wrapper.get('[data-testid="compensation-search-field"]').classes()).toEqual(expect.arrayContaining([
      'flex-1',
      'min-w-0',
      'sm:flex-1'
    ]))
    expect(wrapper.get('[data-testid="compensation-search-field"]').classes()).not.toContain('w-full')
    expect(wrapper.get('[data-testid="compensation-status-filters"]').classes()).toEqual(expect.arrayContaining([
      'w-auto',
      'shrink-0',
      'gap-2',
      'sm:gap-2',
      'sm:overflow-visible'
    ]))
    expect(wrapper.get('[data-testid="compensation-status-filters"]').classes()).not.toContain('w-full')
    const desktopExportButton = teleportedButtonByText('导出')
    expect(desktopExportButton.classList.contains('hidden')).toBe(true)
    expect(desktopExportButton.classList.contains('sm:inline-flex')).toBe(true)
    const refreshButton = teleportedButtonByText('刷新')
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)
    const desktopCreateButton = teleportedButtonByText('新建')
    expect(desktopCreateButton.classList.contains('hidden')).toBe(true)
    expect(desktopCreateButton.classList.contains('sm:inline-flex')).toBe(true)
    expect(appFilterActionButton('compensation-mobile-export-button').classList.contains('sm:hidden')).toBe(true)
    expect(appFilterActionButton('compensation-mobile-create-button').classList.contains('sm:hidden')).toBe(true)
    expect(wrapper.get('[data-testid="compensation-status-filter-select"]').classes()).toEqual(expect.arrayContaining([
      'app-control-panel',
      'w-24',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('#compensation-search').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="compensation-record-page"]').classes()).toContain('overflow-hidden')
    expect(wrapper.get('[data-testid="compensation-record-list-scroll"]').classes()).toEqual(
      expect.arrayContaining(['-mx-3', 'overflow-y-auto', 'px-3', 'md:-mx-4', 'md:px-4'])
    )
    expect(wrapper.get('[data-testid="compensation-record-content"]').classes()).toContain('space-y-3')
    expect(wrapper.get('[data-testid="compensation-status-filter-chip-approved"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="compensation-status-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="compensation-status-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    expect(wrapper.get('[data-testid="compensation-status-filters"]').classes()).toContain('[&::-webkit-scrollbar]:hidden')
    expect(wrapper.get('[data-testid="compensation-desktop-list"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'sm:block'
    ]))
    const desktopCards = wrapper.findAll('[data-testid="compensation-desktop-card"]')
    expect(desktopCards).toHaveLength(3)
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-main"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'sm:grid-cols-[minmax(190px,1.25fr)_minmax(180px,1fr)_minmax(180px,1.2fr)_72px_72px]',
      'xl:grid-cols-[minmax(260px,1.25fr)_minmax(180px,0.8fr)_minmax(260px,1.2fr)_88px_132px]',
      'sm:divide-x'
    ]))
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-user"]').classes()).toContain('sm:py-2')
    const benefitCell = desktopCards[0]!.get('[data-testid="compensation-desktop-value"]').element.parentElement
    expect(benefitCell?.classList.contains('sm:flex')).toBe(true)
    expect(benefitCell?.classList.contains('sm:justify-between')).toBe(true)
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-value"]').classes()).toContain('sm:text-foreground')
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-audit"]').classes()).toEqual(expect.arrayContaining([
      'sm:space-y-0.5',
      'sm:py-2'
    ]))
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-status"]').classes()).toContain('sm:py-2')
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-actions"]').classes()).toEqual(expect.arrayContaining([
      'justify-center',
      'sm:w-full',
      'sm:justify-self-stretch',
      'sm:py-2'
    ]))
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-user"]').text()).toContain('HexUser')
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-value"]').text()).toContain('+2 小时')
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-audit"]').text()).toContain('服务中断补偿')
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-status"]').text()).toContain('待审核')
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-actions"]').text()).toContain('通过')
    expect(desktopCards[0]!.get('[data-testid="compensation-desktop-actions"]').text()).toContain('拒绝')
    expect(desktopCards[1]!.get('[data-testid="compensation-desktop-audit"]').text()).toContain('处理人 Admin')
  })

  it('renders the desktop empty state outside the list panel', async () => {
    setupCurrentApp()
    mockCompensationResponses([])
    const wrapper = await mountCompensationRecord()

    const emptyState = wrapper.findComponent(ListEmptyState)
    expect(emptyState.exists()).toBe(true)
    expect(emptyState.text()).toContain('未找到匹配的补偿记录')
    expect(emptyState.findAll('button')).toHaveLength(0)
    expect(emptyState.element.closest('.app-content-panel')).toBeNull()
    expect(wrapper.find('[data-testid="compensation-desktop-list"]').exists()).toBe(false)
    expect(Array.from(document.querySelectorAll('#page-header-actions button')).some(button => button.textContent?.includes('新建'))).toBe(true)
    expect(document.querySelector('#app-filter-actions [data-testid="compensation-mobile-create-button"]')).not.toBeNull()
  })

  it('renders compensation cards only below the desktop breakpoint', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountCompensationRecord()

    expect(wrapper.find('[data-testid="compensation-desktop-list"]').exists()).toBe(false)
    const mobileCards = wrapper.findAll('[data-testid="compensation-mobile-card"]')
    expect(mobileCards).toHaveLength(3)
    expect(mobileCards[0]!.text()).toContain('HexUser')
    expect(mobileCards[0]!.get('[data-testid="compensation-mobile-value"]').text()).toContain('+2 小时')
    expect(mobileCards[0]!.get('[data-testid="compensation-mobile-reason"]').classes()).toContain('line-clamp-1')
    expect(mobileCards[1]!.get('[data-testid="compensation-mobile-value"]').text()).toContain('+30 点数')
    expect(mobileCards[1]!.find('[data-testid="compensation-mobile-processed-meta"]').exists()).toBe(false)

    await mobileCards[1]!.trigger('click')
    expect(mobileCards[1]!.attributes('aria-expanded')).toBe('true')
    expect(mobileCards[1]!.get('[data-testid="compensation-mobile-reason"]').classes()).not.toContain('line-clamp-1')
    expect(mobileCards[1]!.get('[data-testid="compensation-mobile-processed-meta"]').text()).toContain('处理时间')
    expect(mobileCards[1]!.get('[data-testid="compensation-mobile-processed-meta"]').text()).toContain('处理人 Admin')
  })

  it('uses the shared panel surface while mobile records are loading', async () => {
    setListViewport(false)
    setupCurrentApp()
    let resolveRecords: ((value: { data: { items: unknown[] } }) => void) | undefined
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'compensations') {
        return new Promise(resolve => {
          resolveRecords = resolve
        })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = mount(CompensationRecord, { attachTo: document.body })
    await flushPromises()

    const loadingCard = wrapper.get('[data-testid="compensation-mobile-list"]').find('.shadow-none.border-muted')
    expect(loadingCard.exists()).toBe(true)
    expect(loadingCard.classes()).toContain('app-content-panel')

    resolveRecords?.({ data: { items: [] } })
    await flushPromises()
  })

  it('reloads records with keyword and status filters', async () => {
    setupCurrentApp()
    const wrapper = await mountCompensationRecord()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('HexUser')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('compensations', {
      params: {
        app_id: 'app-1',
        keyword: 'HexUser'
      }
    })

    await wrapper.get('[data-testid="compensation-status-filter-chip-approved"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('compensations', {
      params: {
        app_id: 'app-1',
        status: 'approved',
        keyword: 'HexUser'
      }
    })
  })

  it('localizes processed compensation status', async () => {
    setupCurrentApp()
    mockCompensationResponses([
      ...records,
      {
        ...records[1]!,
        record_id: 'comp-processed',
        username: 'ProcessedUser',
        status: 'processed'
      }
    ])
    const wrapper = await mountCompensationRecord()

    const row = recordRow(wrapper, 'ProcessedUser')
    expect(row.text()).toContain('已处理')
    expect(row.text()).not.toContain('processed')
  })

  it('creates compensation and reloads data', async () => {
    setupCurrentApp()
    const wrapper = await mountCompensationRecord()

    teleportedButtonByText('新建').click()
    await flushPromises()
    expect(wrapper.get('[data-testid="compensation-create-content-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-1',
      'sm:grid-cols-[220px_minmax(0,1fr)]'
    ]))
    expect(wrapper.get('[data-testid="compensation-create-target-section"]').classes()).toEqual(expect.arrayContaining([
      'sm:rounded-none', 'sm:border-0', 'sm:bg-transparent'
    ]))
    expect(wrapper.get('[data-testid="compensation-create-content-section"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-t', 'sm:pt-5'
    ]))
    expect(wrapper.get('label[for="compensation-search"]').text()).toBe('搜索补偿记录')
    expect(wrapper.find('#compensation-status-filter').exists()).toBe(true)
    expect(wrapper.get('label[for="compensation-status-filter"]').text()).toBe('筛选补偿状态')
    expect(wrapper.get('[data-testid="compensation-status-filter-select"]').attributes('aria-labelledby')).toBe('compensation-status-filter-label')
    expect(wrapper.find('#compensation-user-search').exists()).toBe(true)
    expect(wrapper.get('label[for="compensation-user-search"]').text()).toBe('搜索用户')
    expect(wrapper.find('#compensation-type').exists()).toBe(true)
    expect(wrapper.get('label[for="compensation-type"]').text()).toBe('补偿类型')
    expect(wrapper.get('#compensation-type').attributes('aria-labelledby')).toBe('compensation-type-label')
    expect(wrapper.find('#compensation-amount').exists()).toBe(true)
    expect(wrapper.get('label[for="compensation-amount"]').text()).toContain('补偿')
    expect(wrapper.find('#compensation-reason').exists()).toBe(true)
    expect(wrapper.get('label[for="compensation-reason"]').text()).toBe('补偿原因')
    await buttonByText(wrapper, '提交').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请填写完整信息')

    const inputs = wrapper.findAll('input')
    await requireWrapper(inputs[1], 'User input not found').setValue('license-user-9')
    await requireWrapper(inputs[2], 'Amount input not found').setValue('45')
    await wrapper.get('textarea').setValue('人工补偿')
    await buttonByText(wrapper, '提交').trigger('click')
    await flushPromises()
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('compensations', {
      app_id: 'app-1',
      license_user_id: 'license-user-9',
      type: 'time',
      time_value: 45,
      points_value: 0,
      reason: '人工补偿'
    })
    expect(toast.success).toHaveBeenCalledWith('补偿申请已提交')
    expect(mockedApiGet).toHaveBeenCalledWith('compensations', {
      params: {
        app_id: 'app-1'
      }
    })
  })

  it('searches and selects a compensation user before submit', async () => {
    setupCurrentApp()
    const wrapper = await mountCompensationRecord()
    mockedApiGet.mockClear()

    teleportedButtonByText('新建').click()
    await flushPromises()

    await inputByPlaceholder(wrapper, '搜索用户名 / 用户ID').setValue('alpha')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/license/users', {
      params: {
        app_id: 'app-1',
        keyword: 'alpha',
        page_size: 8
      }
    })
    expect(wrapper.text()).toContain('正常')
    expect(wrapper.text()).not.toContain('active')

    await buttonByText(wrapper, 'AlphaUser').trigger('click')
    await inputByPlaceholder(wrapper, '例如：1440 表示 1 天').setValue('60')
    await wrapper.get('textarea').setValue('搜索选择补偿')
    await buttonByText(wrapper, '提交').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('compensations', expect.objectContaining({
      license_user_id: 'license-user-alpha',
      time_value: 60,
      reason: '搜索选择补偿'
    }))
  })

  it('labels compensation amount by selected type', async () => {
    setupCurrentApp()
    const wrapper = await mountCompensationRecord()

    teleportedButtonByText('新建').click()
    await flushPromises()

    expect(formLabels(wrapper)).toContain('补偿时长（分钟）')
    expect(formLabels(wrapper)).not.toContain('数量')

    const selects = wrapper.findAll('select')
    await requireWrapper(selects[selects.length - 1], 'Compensation type select not found').setValue('points')

    expect(formLabels(wrapper)).toContain('补偿点数')
    expect(formLabels(wrapper)).not.toContain('补偿时长（分钟）')
  })

  it('approves and rejects pending records', async () => {
    setupCurrentApp()
    const wrapper = await mountCompensationRecord()
    mockedApiGet.mockClear()

    await requireWrapper(recordRow(wrapper, 'HexUser').findAll('button')[0], 'Approve button not found').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/compensations/comp-1/approve')
    expect(toast.success).toHaveBeenCalledWith('已通过')
    expect(mockedApiGet).toHaveBeenCalledWith('compensations', {
      params: {
        app_id: 'app-1'
      }
    })

    await requireWrapper(recordRow(wrapper, 'HexUser').findAll('button')[1], 'Reject button not found').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/compensations/comp-1/reject')
    expect(toast.rejected).toHaveBeenCalledWith('已拒绝')
  })

  it('shows approve error and keeps pending actions when approve fails', async () => {
    setupCurrentApp()
    const wrapper = await mountCompensationRecord()
    mockedApiGet.mockClear()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '通过补偿失败' } } })

    await requireWrapper(recordRow(wrapper, 'HexUser').findAll('button')[0], 'Approve button not found').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/compensations/comp-1/approve')
    expect(toast.error).toHaveBeenCalledWith('通过补偿失败')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(recordRow(wrapper, 'HexUser').text()).toContain('待审核')
    expect(recordRow(wrapper, 'HexUser').text()).toContain('通过')
    expect(recordRow(wrapper, 'HexUser').text()).toContain('拒绝')
  })

  it('shows reject error and keeps pending actions when reject fails', async () => {
    setupCurrentApp()
    const wrapper = await mountCompensationRecord()
    mockedApiGet.mockClear()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '拒绝补偿失败' } } })

    await requireWrapper(recordRow(wrapper, 'HexUser').findAll('button')[1], 'Reject button not found').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/compensations/comp-1/reject')
    expect(toast.error).toHaveBeenCalledWith('拒绝补偿失败')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(recordRow(wrapper, 'HexUser').text()).toContain('待审核')
    expect(recordRow(wrapper, 'HexUser').text()).toContain('通过')
    expect(recordRow(wrapper, 'HexUser').text()).toContain('拒绝')
  })

  it('refreshes records successfully', async () => {
    setupCurrentApp()
    await mountCompensationRecord()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('compensations', {
      params: {
        app_id: 'app-1'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('补偿记录已刷新')
  })

  it('exports records as csv', async () => {
    setupCurrentApp()
    await mountCompensationRecord()
    mockedApiGet.mockClear()

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('compensations', {
      params: {
        app_id: 'app-1',
        page: 1,
        page_size: 100
      }
    })
    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob))
    expect(clickSpy).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:compensation-records')
    expect(toast.success).toHaveBeenCalledWith('已导出 3 条补偿记录')
  })

  it('shows initial load error and stale data on refresh failure', async () => {
    setupCurrentApp()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'compensations') {
        return Promise.reject({ response: { data: { message: '补偿记录失败' } } })
      }
      if (url === 'compensations/stats') {
        return Promise.resolve({ data: { ...stats } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountCompensationRecord()

    expect(wrapper.text()).toContain('补偿记录加载失败')
    expect(wrapper.text()).toContain('补偿记录失败')
    expect(toast.error).toHaveBeenCalledWith('补偿记录失败')
    wrapper.unmount()
    document.body.innerHTML = '<div id="page-header-actions"></div>'

    mockCompensationResponses()
    const cachedWrapper = await mountCompensationRecord()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'compensations') {
        return Promise.reject({ response: { data: { message: '刷新失败' } } })
      }
      if (url === 'compensations/stats') {
        return Promise.resolve({ data: { ...stats } })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(cachedWrapper.text()).toContain('当前显示的是上次成功加载的补偿记录')
    expect(cachedWrapper.text()).toContain('刷新失败')
    expect(cachedWrapper.text()).toContain('HexUser')
  })

  it('reloads compensation records when current app changes', async () => {
    setupCurrentApp()
    await mountCompensationRecord()
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('compensations', {
      params: {
        app_id: 'app-2'
      }
    })
  })

  it('clears cached compensation records and stats when current app is cleared', async () => {
    setupCurrentApp()
    const wrapper = await mountCompensationRecord()
    expect(wrapper.text()).toContain('HexUser')
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp(null)
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无补偿记录，请先创建应用')
    expect(wrapper.text()).not.toContain('HexUser')
    expect(teleportedButtonByText('刷新').hasAttribute('disabled')).toBe(true)
  })
})
