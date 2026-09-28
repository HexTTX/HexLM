/******************************************************************************
 *  File: frontend/src/views/cloud/CloudFunctions.test.ts
 *  Description: Frontend module for CloudFunctions test, with helpers and types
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
import { nextTick, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import CloudFunctions from './CloudFunctions.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  enabled: vi.fn(),
  disabled: vi.fn(),
  deleted: vi.fn(),
  processing: vi.fn()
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

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div role="dialog"><slot /></div>' },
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
let mountedCloudFunctionWrappers: Array<ReturnType<typeof mount>> = []

const functions = [
  {
    id: 'func-1',
    name: 'syncUser',
    description: 'Sync user data',
    runtime: 'javascript',
    trigger_type: 'manual',
    status: 'active',
    code: 'function main() { return true }',
    timeout: 30,
    invoke_count: 1200,
    avg_duration: 250,
    last_invoked_at: '2026-05-17T00:00:00Z',
    created_at: '2026-05-16T00:00:00Z'
  },
  {
    id: 'func-2',
    name: 'nightlyJob',
    description: 'Nightly schedule',
    runtime: 'lua',
    trigger_type: 'manual',
    status: 'inactive',
    code: 'return true',
    timeout: 60,
    invoke_count: 4,
    avg_duration: 1500,
    last_invoked_at: null,
    created_at: '2026-05-15T00:00:00Z'
  }
]

async function mountCloudFunctions() {
  const wrapper = mount(CloudFunctions, {
    attachTo: document.body
  })
  mountedCloudFunctionWrappers.push(wrapper)
  await flushPromises()
  await flushPromises()
  return wrapper
}

function setupCurrentApp(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function mockFunctionResponses(items = functions) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'cloud/functions') {
      return Promise.resolve({ data: { items: items.map(item => ({ ...item })) } })
    }
    if (url === 'cloud/functions/reconciliation-cases') {
      return Promise.resolve({ data: { items: [] } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#function-search')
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

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, text: string) {
  const input = wrapper.findAll('input').find(item => item.attributes('placeholder') === text)
  if (!input) throw new Error(`Input not found: ${text}`)
  return input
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

function cardByText(wrapper: ReturnType<typeof mount>, ...texts: string[]) {
  const card = wrapper.findAll('div')
    .filter(item =>
      texts.every(text => item.text().includes(text)) &&
      item.text().includes('总调用') &&
      item.findAll('button').length >= 5
    )
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!card) throw new Error(`Card not found: ${texts.join(', ')}`)
  return card
}

function menuButton(card: ReturnType<typeof cardByText>, text: string) {
  const button = card.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Menu button not found: ${text}`)
  return button
}

describe('CloudFunctions', () => {
  beforeEach(() => {
    setListViewport(false)
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-17T00:00:00Z'))
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="app-filter-actions"></div><div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockFunctionResponses()
  })

  afterEach(() => {
    mountedCloudFunctionWrappers.forEach(wrapper => wrapper.unmount())
    mountedCloudFunctionWrappers = []
    vi.clearAllTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('skips function request and shows empty state without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountCloudFunctions()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalledWith('cloud/functions', expect.anything())
    expect(wrapper.text()).toContain('暂无云函数，请先创建应用')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
  })

  it('keeps create function actions when the filtered result is empty', async () => {
    setupCurrentApp()
    mockFunctionResponses([])
    const wrapper = await mountCloudFunctions()

    expect(document.querySelector('#page-header-actions [data-testid="cloud-functions-desktop-create-button"]')).not.toBeNull()
    expect(document.querySelector('#app-filter-actions [data-testid="cloud-functions-mobile-create-button"]')).not.toBeNull()
    expect(wrapper.findComponent(ListEmptyState).findAll('button')).toHaveLength(0)
  })

  it('loads every function page so functions beyond the first 100 remain searchable', async () => {
    const firstPageItems = Array.from({ length: 100 }, (_, index) => ({
      ...functions[0],
      id: `func-${index + 1}`,
      name: `function${index + 1}`
    }))
    const laterFunction = {
      ...functions[1],
      id: 'func-101',
      name: 'laterFunction'
    }
    mockedApiGet.mockImplementation((url: string, config?: { params?: { page?: number } }) => {
      if (url !== 'cloud/functions') return Promise.resolve({ data: {} })
      if (config?.params?.page === 1) return Promise.resolve({ data: { total: 101, items: firstPageItems } })
      return Promise.resolve({ data: { total: 101, items: [laterFunction] } })
    })
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    expect(mockedApiGet).toHaveBeenCalledWith('cloud/functions', {
      params: { page: 1, page_size: 100, app_id: 'app-1' }
    })
    expect(mockedApiGet).toHaveBeenCalledWith('cloud/functions', {
      params: { page: 2, page_size: 100, app_id: 'app-1' }
    })
    await searchInput(wrapper).setValue('laterFunction')
    await flushPromises()

    expect(wrapper.text()).toContain('laterFunction')
  })

  it('shows module disabled state and routes to app config', async () => {
    setupCurrentApp()
    moduleDisabled.value = true
    const wrapper = await mountCloudFunctions()

    expect(wrapper.text()).toContain('云端业务已禁用')
    expect(wrapper.text()).toContain('当前应用的云端业务未启用')

    await buttonByText(wrapper, '前往配置').trigger('click')

    expect(goToAppConfig).toHaveBeenCalled()
  })

  it('loads cloud functions with current app and renders cards', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    expect(wrapper.get('[data-testid="cloud-functions-page"]').classes()).toEqual(expect.arrayContaining(['overflow-hidden', 'p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="cloud-functions-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      '-mx-3',
      'overflow-y-auto',
      'px-3',
      'md:-mx-4',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="cloud-functions-content"]').classes()).toContain('space-y-3')
    const refreshButton = teleportedButtonByText('刷新')
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)
    expect(wrapper.get('[data-testid="list-search-field"]').classes()).toEqual(expect.arrayContaining([
      'flex-1',
      'sm:min-w-[220px]'
    ]))
    expect(wrapper.get('[data-testid="list-search-field"]').classes()).not.toContain('w-full')
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).toEqual(expect.arrayContaining([
      'w-auto',
      'shrink-0',
      'sm:w-auto',
      'sm:overflow-visible'
    ]))
    expect(wrapper.get('[data-testid="cloud-functions-status-filter-select"]').classes()).toEqual(expect.arrayContaining([
      'w-24',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('[data-testid="cloud-functions-status-filter-chip-active"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="cloud-functions-status-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="cloud-functions-status-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    expect(mockedApiGet).toHaveBeenCalledWith('cloud/functions', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('syncUser')
    expect(wrapper.text()).toContain('Sync user data')
    expect(wrapper.text()).toContain('JavaScript')
    expect(wrapper.text()).toContain('手动运行')
    expect(wrapper.text()).toContain('运行中')
    expect(wrapper.text()).toContain('1.2K')
    expect(wrapper.text()).toContain('nightlyJob')
    expect(wrapper.text()).toContain('暂不支持')
    expect(wrapper.text()).not.toContain('Lua')
  })

  it('only exposes manual cloud function triggering in the editor', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    teleportedButtonByText('创建').click()
    await nextTick()

    expect(wrapper.text()).toContain('手动运行')
    expect(wrapper.text()).not.toContain('HTTP触发')
    expect(wrapper.text()).not.toContain('定时触发')
    expect(wrapper.text()).not.toContain('事件触发')
  })

  it('shows pending legacy trigger reconciliation snapshots', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'cloud/functions') return Promise.resolve({ data: { items: [] } })
      if (url === 'cloud/functions/reconciliation-cases') {
        return Promise.resolve({ data: { items: [{
          cloud_function_id: 'func-legacy',
          original_trigger_type: 'schedule',
          original_trigger_config: '{"cron":"0 * * * *"}',
          reason: 'unsupported_trigger_type',
          status: 'pending'
        }] } })
      }
      return Promise.resolve({ data: {} })
    })
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    expect(wrapper.get('[data-testid="cloud-function-reconciliation-cases"]').text()).toContain('待对账')
    expect(wrapper.text()).toContain('schedule')
    expect(wrapper.text()).toContain('{"cron":"0 * * * *"}')
  })

  it('uses a single-expand mobile summary card without toggling from actions', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    const cards = wrapper.findAll('[data-testid="cloud-function-card"]')
    expect(cards).toHaveLength(2)
    const firstCard = cards[0]!
    const secondCard = cards[1]!
    expect(firstCard.get('[data-testid="cloud-function-mobile-summary"]').text()).toContain('JavaScript')
    expect(firstCard.get('[data-testid="cloud-function-mobile-summary"]').text()).toContain('总调用')
    expect(firstCard.classes()).toContain('overflow-hidden')
    expect(firstCard.get('[data-testid="cloud-function-card-content"]').classes()).toContain('overflow-hidden')
    expect(firstCard.get('[data-testid="cloud-function-mobile-status"]').classes()).toContain('whitespace-nowrap')
    expect(firstCard.get('[data-testid="cloud-function-card-actions"]').classes()).toContain('shrink-0')
    const runtimeTrigger = firstCard.get('[data-testid="cloud-function-mobile-runtime-trigger"]')
    expect(runtimeTrigger.classes()).toEqual(expect.arrayContaining([
      'justify-between',
      'min-w-0'
    ]))
    expect(runtimeTrigger.get('[data-testid="cloud-function-mobile-status"]').text()).toContain('运行中')
    expect(firstCard.get('[data-testid="cloud-function-card-actions"]').find('[data-testid="cloud-function-mobile-status"]').exists()).toBe(false)
    expect(firstCard.get('[data-testid="cloud-function-mobile-stat-total"]').text()).toContain('总调用1.2K')
    expect(firstCard.get('[data-testid="cloud-function-mobile-stat-total"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'justify-between'
    ]))
    expect(firstCard.find('[data-testid="cloud-function-mobile-details"]').exists()).toBe(false)

    await firstCard.trigger('click')
    expect(firstCard.get('[data-testid="cloud-function-mobile-details"]').text()).toContain('超时 30s')
    expect(firstCard.get('[data-testid="cloud-function-mobile-details"]').text()).toContain('最后执行')

    await secondCard.trigger('click')
    expect(firstCard.find('[data-testid="cloud-function-mobile-details"]').exists()).toBe(false)
    expect(secondCard.get('[data-testid="cloud-function-mobile-details"]').text()).toContain('超时 60s')

    await secondCard.get('[data-testid="cloud-function-run-button"]').trigger('click')
    expect(secondCard.find('[data-testid="cloud-function-mobile-details"]').exists()).toBe(true)
    expect(mockedApiPost).not.toHaveBeenCalledWith('/cloud/functions/func-2/run')

    expect(firstCard.get('[data-testid="cloud-function-desktop-stats"]').classes()).toContain('hidden')
    expect(firstCard.get('[data-testid="cloud-function-desktop-stats"]').classes()).toContain('sm:grid')
  })

  it('uses the wide desktop action divider while preserving desktop accordion rows', async () => {
    setListViewport(true)
    setupCurrentApp()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 121, width: 291, height: 36 }),
        'cloud-functions-list-scroll': DOMRect.fromRect({ x: 48, y: 174, width: 1231, height: 96 }),
        'cloud-functions-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudFunctions()
    const rows = wrapper.findAll('[data-testid="cloud-function-desktop-row"]')

    expect(rows).toHaveLength(2)
    expect(rows[0]!.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:grid', 'sm:py-0']))
    expect(rows[0]!.classes()).toContain('sm:grid-cols-[minmax(200px,1.6fr)_80px_96px_70px_76px_72px_120px]')
    expect(rows[0]!.attributes('style')).toContain(
      'grid-template-columns: 298.68px 126.64px 144.16px 121.26px 125.26px 88px 295px;'
    )
    expect(rows[0]!.get('[data-testid="cloud-function-desktop-actions"]').classes()).toEqual(expect.arrayContaining(['border-l', 'min-w-[120px]']))
    const actionButtons = rows[0]!.get('[data-testid="cloud-function-desktop-actions"]').findAll('button')
      .filter(button => button.classes().includes('h-8'))
    expect(actionButtons).toHaveLength(3)
    expect(actionButtons.every(button => button.classes().includes('shrink-0'))).toBe(true)
    expect(rows[0]!.find('[data-testid="cloud-function-desktop-details"]').exists()).toBe(false)

    await rows[0]!.trigger('click')
    expect(rows[0]!.get('[data-testid="cloud-function-desktop-details"]').text()).toContain('函数 ID')
    expect(rows[0]!.get('[data-testid="cloud-function-desktop-details"]').text()).toContain('最后执行')
    const desktopCells = Array.from(rows[0]!.element.children)
    expect(desktopCells.findIndex(cell => cell.textContent?.includes('JavaScript')))
      .toBeLessThan(desktopCells.findIndex(cell => cell.textContent?.includes('运行中')))
    const details = rows[0]!.get('[data-testid="cloud-function-desktop-details"]')
    expect(details.element.children[1]?.textContent).toContain('创建时间')
    expect(rows[0]!.get('[data-testid="cloud-function-desktop-details"]').attributes('style')).toContain(
      'grid-template-columns: 298.68px 126.64px 144.16px 121.26px 125.26px 88px 295px;'
    )

    await rows[1]!.trigger('click')
    expect(rows[0]!.find('[data-testid="cloud-function-desktop-details"]').exists()).toBe(false)
    expect(rows[1]!.get('[data-testid="cloud-function-desktop-details"]').text()).toContain('创建')
  })

  it('aligns the compact function status divider to the search and filter midpoint', async () => {
    setListViewport(true, 640, 990)
    setupCurrentApp()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 74, y: 192, width: 667, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 751, y: 192, width: 220, height: 36 }),
        'cloud-functions-list-scroll': DOMRect.fromRect({ x: 58, y: 248, width: 930, height: 96 }),
        'cloud-functions-desktop-grid-container': DOMRect.fromRect({ x: 74, y: 248, width: 898, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudFunctions()
    const row = wrapper.get('[data-testid="cloud-function-desktop-row"]')

    expect(row.attributes('style')).toContain(
      'grid-template-columns: 350px 80px 96px 70px 76px 72px 154px;'
    )
  })

  it('keeps portrait desktop function details on the shared row grid when dynamic sizing falls back', async () => {
    setListViewport(true, 640, 990, 1600)
    setupCurrentApp()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 74, y: 192, width: 667, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 751, y: 192, width: 220, height: 36 }),
        'cloud-functions-list-scroll': DOMRect.fromRect({ x: 58, y: 248, width: 930, height: 96 }),
        'cloud-functions-desktop-grid-container': DOMRect.fromRect({ x: 74, y: 248, width: 898, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudFunctions()
    const row = wrapper.get('[data-testid="cloud-function-desktop-row"]')

    await row.trigger('click')

    const details = row.get('[data-testid="cloud-function-desktop-details"]')
    expect(details.classes()).toContain('sm:grid-cols-[minmax(200px,1.6fr)_80px_96px_70px_76px_72px_120px]')
    expect(details.element.children).toHaveLength(7)
    expect(details.element.children[1]?.textContent).toContain('创建时间')
    expect(details.element.children[3]?.textContent).toContain('最后执行')
    expect(details.element.children[5]?.textContent).toContain('超时')
  })

  it('places an icon-only create action after the app selector on mobile', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    const desktopCreateButton = document.querySelector<HTMLButtonElement>('#page-header-actions [data-testid="cloud-functions-desktop-create-button"]')
    expect(desktopCreateButton).not.toBeNull()
    expect(desktopCreateButton?.classList.contains('hidden')).toBe(true)
    expect(desktopCreateButton?.classList.contains('sm:inline-flex')).toBe(true)

    const mobileCreateButton = filterActionButtonByLabel('创建')
    expect(mobileCreateButton.closest('#app-filter-actions')).not.toBeNull()
    expect(mobileCreateButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileCreateButton.textContent?.trim()).toBe('')

    mobileCreateButton.click()
    await flushPromises()

    expect(wrapper.get('[data-testid="cloud-function-edit-description"]').classes()).toContain('max-sm:hidden')
    const editHeader = wrapper.get('[data-testid="cloud-function-edit-header"]')
    expect(editHeader.classes()).toEqual(expect.arrayContaining(['flex-row', 'justify-between', 'items-center']))
    expect(editHeader.find('[data-testid="cloud-function-edit-close"]').exists()).toBe(true)
    expect(wrapper.get('[role="dialog"]').attributes('show-close')).toBe('false')
    expect(wrapper.get('[data-testid="cloud-function-edit-description"]').classes()).toEqual(expect.arrayContaining(['text-xs', 'whitespace-nowrap']))
    expect(wrapper.get('[data-testid="cloud-function-edit-basic-panel"]').classes()).toContain('max-sm:p-3')
    expect(wrapper.get('[data-testid="cloud-function-edit-runtime-panel"]').classes()).toContain('max-sm:p-3')
    expect(wrapper.get('[data-testid="cloud-function-edit-basic-fields"]').classes()).toContain('sm:grid-cols-2')
    expect(wrapper.get('[data-testid="cloud-function-edit-runtime-fields"]').classes()).toContain('sm:grid-cols-4')
    expect(wrapper.get('[data-testid="cloud-function-edit-basic-heading"]').classes()).toContain('sm:flex')
    expect(wrapper.get('[data-testid="cloud-function-edit-runtime-heading"]').classes()).toContain('sm:flex')
  })

  it('associates function filters and editor controls with accessible labels', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    const expectLabelFor = (labelId: string, controlId: string) => {
      const label = document.getElementById(labelId)
      expect(label?.getAttribute('for')).toBe(controlId)
      expect(document.getElementById(controlId)).not.toBeNull()
    }
    const expectSelectLabel = (labelId: string, selectId: string) => {
      expectLabelFor(labelId, selectId)
      expect(document.getElementById(`${selectId}-trigger`)?.getAttribute('aria-labelledby')).toBe(labelId)
    }

    expectSelectLabel('cloud-functions-status-filter-label', 'cloud-functions-status-filter')

    teleportedButtonByText('创建').click()
    await flushPromises()

    expectLabelFor('cloud-function-name-label', 'cloud-function-name')
    expectLabelFor('cloud-function-description-label', 'cloud-function-description')
    expectSelectLabel('cloud-function-runtime-label', 'cloud-function-runtime')
    expectSelectLabel('cloud-function-trigger-label', 'cloud-function-trigger')
    expectLabelFor('cloud-function-timeout-label', 'cloud-function-timeout')
    expectSelectLabel('cloud-function-status-label', 'cloud-function-status')

    await menuButton(cardByText(wrapper, 'syncUser', 'Sync user data'), '编辑代码').trigger('click')
    await flushPromises()
    expectLabelFor('cloud-function-code-label', 'cloud-function-code')
  })

  it('filters functions by keyword and status', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    await searchInput(wrapper).setValue('nightly')
    await flushPromises()

    expect(wrapper.text()).toContain('nightlyJob')
    expect(wrapper.text()).not.toContain('syncUser')

    await wrapper.get('[data-testid="cloud-functions-status-filter-chip-active"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(wrapper.text()).toContain('暂无云函数')
    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('cloud/functions', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1',
        status: 'active'
      }
    })
  })

  it('refreshes functions from header action', async () => {
    setupCurrentApp()
    await mountCloudFunctions()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('cloud/functions', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('云函数已刷新')
  })

  it('validates and creates cloud function', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    teleportedButtonByText('创建').click()
    await flushPromises()

    expect(wrapper.text()).toContain('JavaScript')
    expect(wrapper.text()).not.toContain('Lua')

    await exactButtonByText(wrapper, '保存').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请输入函数名称')
    expect(mockedApiPost).not.toHaveBeenCalledWith('cloud/functions', expect.anything())

    await inputByPlaceholder(wrapper, 'myFunction').setValue('newFunction')
    await inputByPlaceholder(wrapper, '函数功能描述...').setValue('New function')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('cloud/functions', expect.objectContaining({
      app_id: 'app-1',
      name: 'newFunction',
      description: 'New function',
      runtime: 'javascript',
      trigger_type: 'manual',
      timeout: 30,
      status: 'inactive'
    }))
    expect(toast.success).toHaveBeenCalledWith('函数已创建')
  })

  it('updates existing function config', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    await menuButton(cardByText(wrapper, 'syncUser', 'Sync user data'), '配置').trigger('click')
    await inputByPlaceholder(wrapper, '函数功能描述...').setValue('Updated function')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/cloud/functions/func-1', {
      name: 'syncUser',
      description: 'Updated function',
      runtime: 'javascript',
      trigger_type: 'manual',
      code: 'function main() { return true }',
      timeout: 30,
      status: 'active'
    })
    expect(toast.success).toHaveBeenCalledWith('函数已更新')
  })

  it('validates function timeout before saving', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    await menuButton(cardByText(wrapper, 'nightlyJob', 'Nightly schedule'), '配置').trigger('click')
    const timeoutInput = wrapper.findAll('input').find(item => item.attributes('type') === 'number')
    if (!timeoutInput) throw new Error('Timeout input not found')

    expect(timeoutInput.attributes('max')).toBe('30')
    await timeoutInput.setValue('31')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('超时时间不能超过 30 秒')
    expect(mockedApiPut).not.toHaveBeenCalledWith('/cloud/functions/func-2', expect.anything())
  })

  it('saves function code only', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    await menuButton(cardByText(wrapper, 'syncUser', 'Sync user data'), '编辑代码').trigger('click')
    await wrapper.get('textarea').setValue('function main() { return "ok" }')
    await exactButtonByText(wrapper, '保存代码').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/cloud/functions/func-1', {
      code: 'function main() { return "ok" }'
    })
    expect(toast.success).toHaveBeenCalledWith('代码已保存')
  })

  it('keeps code editor actions inside the dialog', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    await menuButton(cardByText(wrapper, 'syncUser', 'Sync user data'), '编辑代码').trigger('click')
    await flushPromises()

    const dialog = document.body.querySelector('[role="dialog"]')
    expect(dialog).toBeTruthy()
    expect(dialog?.textContent).toContain('编辑代码 - syncUser')
    expect(Array.from(document.body.querySelectorAll('button')).some(item => item.textContent?.trim() === '保存代码')).toBe(true)
    expect(Array.from(document.body.querySelectorAll('button')).some(item => item.textContent?.trim() === '取消')).toBe(true)
  })

  it('validates function code size before saving', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    await menuButton(cardByText(wrapper, 'syncUser', 'Sync user data'), '编辑代码').trigger('click')
    await wrapper.get('textarea').setValue('a'.repeat(64 * 1024 + 1))
    await exactButtonByText(wrapper, '保存代码').trigger('click')
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('代码体积不能超过 65536 bytes')
    expect(mockedApiPut).not.toHaveBeenCalledWith('/cloud/functions/func-1', expect.anything())
  })

  it('shows save error and keeps code editor when function code save fails', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    await menuButton(cardByText(wrapper, 'syncUser', 'Sync user data'), '编辑代码').trigger('click')
    await wrapper.get('textarea').setValue('function main() { throw new Error("broken") }')
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '代码保存失败' } } })
    mockedApiGet.mockClear()

    await exactButtonByText(wrapper, '保存代码').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/cloud/functions/func-1', {
      code: 'function main() { throw new Error("broken") }'
    })
    expect(toast.error).toHaveBeenCalledWith('代码保存失败')
    expect(toast.success).not.toHaveBeenCalledWith('代码已保存')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('编辑代码 - syncUser')
    expect((wrapper.get('textarea').element as HTMLTextAreaElement).value).toBe('function main() { throw new Error("broken") }')
  })

  it('toggles function status', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    await menuButton(cardByText(wrapper, 'syncUser', 'Sync user data'), '停用').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/cloud/functions/func-1/status', { status: 'inactive' })
    expect(toast.disabled).toHaveBeenCalledWith('函数已停用')

    await menuButton(cardByText(wrapper, 'nightlyJob', 'Nightly schedule'), '启用').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/cloud/functions/func-2/status', { status: 'active' })
    expect(toast.enabled).toHaveBeenCalledWith('函数已启用')
  })

  it('runs active function and disables inactive function execution', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    expect(cardByText(wrapper, 'nightlyJob', 'Nightly schedule')
      .findAll('button')
      .find(item => item.text().includes('执行'))!
      .attributes('disabled')).toBeDefined()

    expect(mockedApiPost).not.toHaveBeenCalledWith('/cloud/functions/func-2/run')

    await cardByText(wrapper, 'syncUser', 'Sync user data').findAll('button').find(item => item.text().includes('执行'))!.trigger('click')
    await flushPromises()

    expect(toast.processing).toHaveBeenCalledWith('正在执行 syncUser...')
    expect(mockedApiPost).toHaveBeenCalledWith('/cloud/functions/func-1/run')
    expect(toast.success).toHaveBeenCalledWith('执行完成')
  })

  it('shows resource limit error when function run is rejected', async () => {
    setupCurrentApp()
    mockedApiPost.mockResolvedValueOnce({
      data: {
        success: false,
        code: 'CLOUD_FUNCTION_CONCURRENCY_EXCEEDED',
        error: '云函数并发执行已达上限'
      }
    })
    const wrapper = await mountCloudFunctions()

    await cardByText(wrapper, 'syncUser', 'Sync user data').findAll('button').find(item => item.text().includes('执行'))!.trigger('click')
    await flushPromises()

    expect(toast.processing).toHaveBeenCalledWith('正在执行 syncUser...')
    expect(mockedApiPost).toHaveBeenCalledWith('/cloud/functions/func-1/run')
    expect(toast.error).toHaveBeenCalledWith('云函数并发执行已达上限')
    expect(toast.success).not.toHaveBeenCalledWith('执行完成')
  })

  it('deletes function', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()

    await menuButton(cardByText(wrapper, 'syncUser', 'Sync user data'), '删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/cloud/functions/func-1')
    expect(toast.deleted).toHaveBeenCalledWith('函数已删除')
  })

  it('shows delete error and keeps function when deletion fails', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()
    mockedApiDelete.mockRejectedValueOnce({ response: { data: { message: '函数删除失败' } } })

    await menuButton(cardByText(wrapper, 'syncUser', 'Sync user data'), '删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/cloud/functions/func-1')
    expect(toast.error).toHaveBeenCalledWith('函数删除失败')
    expect(toast.deleted).not.toHaveBeenCalled()
    expect(cardByText(wrapper, 'syncUser', 'Sync user data').exists()).toBe(true)
  })

  it('shows error state when initial load fails', async () => {
    setupCurrentApp()
    mockedApiGet.mockRejectedValue({ response: { data: { message: '函数失败' } } })

    const wrapper = await mountCloudFunctions()

    expect(wrapper.text()).toContain('云函数暂时不可用')
    expect(wrapper.text()).toContain('函数失败')
    expect(toast.error).toHaveBeenCalledWith('函数失败')
  })

  it('shows stale data alert when refresh fails with cached functions', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudFunctions()
    mockedApiGet.mockRejectedValue({ response: { data: { message: '刷新失败' } } })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的云函数')
    expect(wrapper.text()).toContain('刷新失败')
    expect(wrapper.text()).toContain('syncUser')
    expect(toast.error).toHaveBeenCalledWith('刷新失败')
  })
})
