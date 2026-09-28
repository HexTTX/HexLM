/******************************************************************************
 *  File: frontend/src/views/cloud/CloudConfig.test.ts
 *  Description: Frontend module for CloudConfig test, with helpers and types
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
import { ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setListViewport } from '@/test/listViewport'
import CloudConfig from './CloudConfig.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  deleted: vi.fn(),
  processing: vi.fn()
}

const confirm = vi.hoisted(() => vi.fn())

const moduleDisabled = ref(false)
const moduleLoading = ref(false)
const checkModuleStatus = vi.fn()
const goToAppConfig = vi.fn()
const writeText = vi.fn()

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

vi.mock('@/composables/useConfirm', () => ({
  useConfirm: () => ({ confirm })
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
  DropdownMenuSeparator: { template: '<hr>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const mockedApiDelete = vi.mocked(api.delete)

const configs = [
  {
    id: 'config-1',
    key: 'feature.flag',
    value: 'true',
    type: 'boolean',
    status: 'active',
    description: 'Feature flag',
    updated_at: '2026-05-17T00:00:00Z',
    version: 2
  },
  {
    id: 'config-2',
    key: 'welcome.text',
    value: 'hello cloud config',
    type: 'string',
    status: 'inactive',
    description: 'Welcome message',
    updated_at: '2026-05-10T00:00:00Z',
    version: 1
  }
]

let mountedCloudConfigWrappers: Array<ReturnType<typeof mount>> = []

async function mountCloudConfig() {
  const wrapper = mount(CloudConfig, {
    attachTo: document.body
  })
  mountedCloudConfigWrappers.push(wrapper)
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

function mockConfigResponses(items = configs) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'cloud/configs') {
      return Promise.resolve({ data: { items: items.map(item => ({ ...item })) } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#config-search')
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

function rowByText(wrapper: ReturnType<typeof mount>, ...texts: string[]) {
  const row = wrapper.findAll('div')
    .filter(item => texts.every(text => item.text().includes(text)) && item.findAll('button').length >= 3)
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!row) throw new Error(`Row not found: ${texts.join(', ')}`)
  return row
}

function iconButtons(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('button').filter(item =>
    item.text().trim() === '' &&
    !item.attributes('data-testid')?.endsWith('filter-select')
  )
}

describe('CloudConfig', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-17T00:00:00Z'))
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="app-filter-actions"></div><div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText }
    })
    setListViewport(false)
    mockConfigResponses()
  })

  afterEach(() => {
    mountedCloudConfigWrappers.forEach(wrapper => wrapper.unmount())
    mountedCloudConfigWrappers = []
    vi.clearAllTimers()
    vi.useRealTimers()
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('skips config request and shows empty state without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountCloudConfig()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalledWith('cloud/configs', expect.anything())
    expect(wrapper.text()).toContain('暂无配置项，请先创建应用')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
  })

  it('keeps add config actions when the filtered result is empty', async () => {
    setupCurrentApp()
    mockConfigResponses([])
    const wrapper = await mountCloudConfig()

    expect(document.querySelector('#page-header-actions [data-testid="cloud-config-desktop-add-button"]')).not.toBeNull()
    expect(document.querySelector('#app-filter-actions [data-testid="cloud-config-mobile-add-button"]')).not.toBeNull()
    expect(wrapper.findComponent(ListEmptyState).findAll('button')).toHaveLength(0)
  })

  it('loads every config page so configurations beyond the first 100 remain searchable', async () => {
    const firstPageItems = Array.from({ length: 100 }, (_, index) => ({
      ...configs[0],
      id: `config-${index + 1}`,
      key: `feature.flag.${index + 1}`
    }))
    const laterConfig = {
      ...configs[1],
      id: 'config-101',
      key: 'later.config'
    }
    mockedApiGet.mockImplementation((url: string, config?: { params?: { page?: number } }) => {
      if (url !== 'cloud/configs') return Promise.resolve({ data: {} })
      if (config?.params?.page === 1) return Promise.resolve({ data: { total: 101, items: firstPageItems } })
      return Promise.resolve({ data: { total: 101, items: [laterConfig] } })
    })
    setupCurrentApp()
    const wrapper = await mountCloudConfig()

    expect(mockedApiGet).toHaveBeenCalledWith('cloud/configs', {
      params: { page: 1, page_size: 100, app_id: 'app-1' }
    })
    expect(mockedApiGet).toHaveBeenCalledWith('cloud/configs', {
      params: { page: 2, page_size: 100, app_id: 'app-1' }
    })
    await searchInput(wrapper).setValue('later.config')
    await flushPromises()

    expect(wrapper.text()).toContain('later.config')
  })

  it('shows each legacy key conflict and resolves the explicitly selected configuration', async () => {
    const conflictingConfigs = [
      { ...configs[0], id: 'config-1', key: 'feature.flag', value: 'first value', status: 'inactive' },
      { ...configs[1], id: 'config-2', key: 'feature.flag', value: 'second value', status: 'inactive' }
    ]
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'cloud/configs/reconciliation-cases') {
        return Promise.resolve({
          data: { items: [{ app_id: 'app-1', key: 'feature.flag', config_ids: 'config-1,config-2', status: 'pending' }] }
        })
      }
      if (url === 'cloud/configs') return Promise.resolve({ data: { items: conflictingConfigs } })
      return Promise.resolve({ data: {} })
    })
    confirm.mockResolvedValue(true)
    setupCurrentApp()
    const wrapper = await mountCloudConfig()

    expect(wrapper.text()).toContain('历史配置键冲突')
    expect(wrapper.get('[data-testid="cloud-config-reconciliation-case-feature.flag"]').text()).toContain('feature.flag')
    expect(wrapper.text()).toContain('first value')
    expect(wrapper.text()).toContain('second value')

    await wrapper.get('[data-testid="cloud-config-reconciliation-resolve-config-2"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('cloud/configs/reconciliation-cases/resolve', {
      app_id: 'app-1', key: 'feature.flag', config_id: 'config-2'
    })
    expect(toast.success).toHaveBeenCalledWith('已启用选定的云配置')
  })

  it('shows module disabled state and routes to app config', async () => {
    setupCurrentApp()
    moduleDisabled.value = true
    const wrapper = await mountCloudConfig()

    expect(wrapper.text()).toContain('云端业务已禁用')
    expect(wrapper.text()).toContain('当前应用的云端业务未启用')

    await buttonByText(wrapper, '前往配置').trigger('click')

    expect(goToAppConfig).toHaveBeenCalled()
  })

  it('loads cloud configs with current app and renders rows', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudConfig()

    expect(wrapper.get('[data-testid="cloud-config-page"]').classes()).toEqual(expect.arrayContaining(['overflow-hidden', 'p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="cloud-config-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      '-mx-3',
      'overflow-y-auto',
      'px-3',
      'md:-mx-4',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="cloud-config-content"]').classes()).toContain('space-y-3')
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
    expect(wrapper.get('[data-testid="cloud-config-status-filter-select"]').classes()).toEqual(expect.arrayContaining([
      'w-24',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('[data-testid="cloud-config-status-filter-chip-active"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="cloud-config-status-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="cloud-config-status-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    expect(searchInput(wrapper).attributes('placeholder')).toBe('搜索配置...')
    const rows = wrapper.findAll('[data-testid="cloud-config-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'pr-11',
      'sm:grid',
      'sm:p-0'
    ]))
    expect(rows[0]!.classes()).toContain('sm:grid-cols-[minmax(170px,1.25fr)_minmax(120px,1fr)_minmax(140px,0.75fr)_72px_72px_120px]')
    expect(rows[0]!.classes()).toContain('xl:grid-cols-[minmax(260px,1.25fr)_minmax(200px,1fr)_minmax(180px,0.75fr)_88px_88px_120px]')
    expect(rows[0]!.get('[data-testid="cloud-config-mobile-header"]').classes()).toEqual(expect.arrayContaining([
      'justify-between'
    ]))
    expect(rows[0]!.get('[data-testid="cloud-config-mobile-status"]').text()).toContain('启用')
    expect(rows[0]!.get('[data-testid="cloud-config-mobile-status"]').classes()).toContain('sm:hidden')
    expect(rows[0]!.get('[data-testid="cloud-config-mobile-description"]').text()).toBe('Feature flag')
    expect(rows[0]!.get('[data-testid="cloud-config-mobile-description"]').classes()).toEqual(expect.arrayContaining([
      'line-clamp-1',
      'sm:hidden'
    ]))
    expect(rows[0]!.get('[data-testid="cloud-config-mobile-meta"]').text()).toContain('v2')
    expect(rows[0]!.get('[data-testid="cloud-config-mobile-meta"]').text()).toContain('布尔')
    expect(rows[0]!.get('[data-testid="cloud-config-mobile-actions"]').classes()).toEqual(expect.arrayContaining([
      'absolute',
      'right-2.5',
      'top-2.5',
      'sm:hidden'
    ]))
    expect(rows[0]!.get('[data-testid="cloud-config-desktop-edit-button"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'sm:inline-flex'
    ]))
    expect(rows[0]!.get('[data-testid="cloud-config-desktop-key"]').classes()).toEqual(expect.arrayContaining([
      'hidden', 'sm:flex', 'sm:py-[5px]'
    ]))
    expect(rows[0]!.get('[data-testid="cloud-config-desktop-status"]').classes()).toEqual(expect.arrayContaining([
      'hidden', 'sm:flex', 'border-l', 'sm:py-[5px]'
    ]))
    expect(rows[0]!.get('[data-testid="cloud-config-desktop-type"]').classes()).toEqual(expect.arrayContaining([
      'hidden', 'sm:flex', 'border-l', 'sm:py-[5px]'
    ]))
    expect(Array.from(rows[0]!.element.children).indexOf(rows[0]!.get('[data-testid="cloud-config-desktop-type"]').element))
      .toBeLessThan(Array.from(rows[0]!.element.children).indexOf(rows[0]!.get('[data-testid="cloud-config-desktop-status"]').element))
    expect(rows[0]!.get('[data-testid="cloud-config-desktop-actions"]').classes()).toEqual(expect.arrayContaining([
      'hidden', 'min-w-[120px]', 'sm:flex', 'border-l', 'justify-end', 'sm:py-[5px]'
    ]))
    const actionButtons = rows[0]!.findAll('[data-testid^="cloud-config-desktop-"]')
      .filter(item => {
        const testId = item.attributes('data-testid')
        return testId === 'cloud-config-desktop-copy-button' || testId === 'cloud-config-desktop-edit-button' || testId === 'cloud-config-desktop-delete-button'
      })
    expect(actionButtons.map(item => item.attributes('data-testid') ?? '')).toEqual([
      'cloud-config-desktop-copy-button', 'cloud-config-desktop-edit-button', 'cloud-config-desktop-delete-button'
    ])
    expect(actionButtons.every(button => button.classes().includes('shrink-0'))).toBe(true)
    expect(mockedApiGet).toHaveBeenCalledWith('cloud/configs', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('feature.flag')
    expect(wrapper.text()).toContain('布尔')
    expect(wrapper.text()).toContain('启用')
    expect(wrapper.text()).toContain('Feature flag')
    expect(wrapper.text()).toContain('是')
    expect(wrapper.text()).toContain('welcome.text')
  })

  it('aligns the desktop config type divider to the search and filter midpoint', async () => {
    setupCurrentApp()
    setListViewport(true)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 121, width: 291, height: 36 }),
        'cloud-config-list-scroll': DOMRect.fromRect({ x: 48, y: 174, width: 1231, height: 96 }),
        'cloud-config-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudConfig()

    expect(wrapper.get('[data-testid="cloud-config-row"]').attributes('style')).toContain(
      'grid-template-columns: 303px 243px 182px 88px 88px 295px;'
    )
  })

  it('aligns the compact config status divider to the search and filter midpoint', async () => {
    setupCurrentApp()
    setListViewport(true, 640, 990)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 74, y: 192, width: 695, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 779, y: 192, width: 192, height: 36 }),
        'cloud-config-list-scroll': DOMRect.fromRect({ x: 58, y: 248, width: 930, height: 96 }),
        'cloud-config-desktop-grid-container': DOMRect.fromRect({ x: 74, y: 248, width: 898, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudConfig()

    const row = wrapper.get('[data-testid="cloud-config-row"]')
    expect(row.attributes('style')).toContain(
      'grid-template-columns: 262px 209px 157px 72px 72px 126px;'
    )
  })

  it('keeps the compact local grid stable when the toolbar wraps', async () => {
    setupCurrentApp()
    setListViewport(true, 640, 900)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 20, y: 121, width: 630, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 658, y: 169, width: 222, height: 36 }),
        'cloud-config-list-scroll': DOMRect.fromRect({ x: 4, y: 174, width: 892, height: 96 }),
        'cloud-config-desktop-grid-container': DOMRect.fromRect({ x: 20, y: 174, width: 860, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudConfig()

    expect(wrapper.get('[data-testid="cloud-config-row"]').attributes('style')).toBeUndefined()
  })

  it('resyncs the desktop grid when the toolbar finishes laying out', async () => {
    setupCurrentApp()
    setListViewport(true)
    let controlsShareARow = false
    const observers: Array<{ callback: ResizeObserverCallback, observedElements: Element[] }> = []
    class MockResizeObserver {
      readonly observedElements: Element[] = []
      readonly callback: ResizeObserverCallback

      constructor(callback: ResizeObserverCallback) {
        this.callback = callback
        observers.push(this)
      }

      observe = vi.fn((element: Element) => this.observedElements.push(element))
      disconnect = vi.fn()
      unobserve = vi.fn()
    }
    vi.stubGlobal('ResizeObserver', MockResizeObserver)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: controlsShareARow ? 121 : 169, width: 291, height: 36 }),
        'cloud-config-list-scroll': DOMRect.fromRect({ x: 48, y: 174, width: 1231, height: 96 }),
        'cloud-config-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudConfig()

    expect(wrapper.get('[data-testid="cloud-config-row"]').attributes('style')).toBeUndefined()
    const gridObservers = observers.filter(observer => observer.observedElements.length === 3)
    expect(gridObservers).toHaveLength(1)
    const gridObserver = gridObservers[0]!

    controlsShareARow = true
    gridObserver.callback([], {} as ResizeObserver)
    await flushPromises()

    expect(wrapper.get('[data-testid="cloud-config-row"]').attributes('style')).toContain(
      'grid-template-columns: 303px 243px 182px 88px 88px 295px;'
    )
  })

  it('keeps the last valid desktop grid while the toolbar briefly wraps', async () => {
    setupCurrentApp()
    setListViewport(true)
    let controlsShareARow = true
    const observers: Array<{ callback: ResizeObserverCallback }> = []
    class MockResizeObserver {
      readonly callback: ResizeObserverCallback

      constructor(callback: ResizeObserverCallback) {
        this.callback = callback
        observers.push(this)
      }

      observe = vi.fn()
      disconnect = vi.fn()
      unobserve = vi.fn()
    }
    vi.stubGlobal('ResizeObserver', MockResizeObserver)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: controlsShareARow ? 121 : 169, width: 291, height: 36 }),
        'cloud-config-list-scroll': DOMRect.fromRect({ x: 48, y: 174, width: 1231, height: 96 }),
        'cloud-config-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudConfig()
    const gridStyle = wrapper.get('[data-testid="cloud-config-row"]').attributes('style')
    expect(gridStyle).toContain('grid-template-columns: 303px 243px 182px 88px 88px 295px;')

    controlsShareARow = false
    observers[0]!.callback([], {} as ResizeObserver)
    await flushPromises()

    expect(wrapper.get('[data-testid="cloud-config-row"]').attributes('style')).toBe(gridStyle)
  })

  it('syncs the desktop grid after the module gate reveals loaded configs', async () => {
    setupCurrentApp()
    moduleLoading.value = true
    setListViewport(true)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 121, width: 291, height: 36 }),
        'cloud-config-list-scroll': DOMRect.fromRect({ x: 48, y: 174, width: 1231, height: 96 }),
        'cloud-config-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudConfig()
    expect(wrapper.find('[data-testid="cloud-config-row"]').exists()).toBe(false)

    moduleLoading.value = false
    await flushPromises()
    await flushPromises()

    expect(wrapper.get('[data-testid="cloud-config-row"]').attributes('style')).toContain(
      'grid-template-columns: 303px 243px 182px 88px 88px 295px;'
    )
  })

  it('places an icon-only add action after the app selector on mobile', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudConfig()

    const desktopAddButton = document.querySelector<HTMLButtonElement>('#page-header-actions [data-testid="cloud-config-desktop-add-button"]')
    expect(desktopAddButton).not.toBeNull()
    expect(desktopAddButton?.classList.contains('hidden')).toBe(true)
    expect(desktopAddButton?.classList.contains('sm:inline-flex')).toBe(true)

    const mobileAddButton = filterActionButtonByLabel('添加')
    expect(mobileAddButton.closest('#app-filter-actions')).not.toBeNull()
    expect(mobileAddButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileAddButton.textContent?.trim()).toBe('')

    mobileAddButton.click()
    await flushPromises()

    expect(wrapper.get('[data-testid="cloud-config-edit-description"]').classes()).toEqual(expect.arrayContaining(['text-xs', 'whitespace-nowrap', 'max-sm:hidden']))
    expect(wrapper.get('[data-testid="cloud-config-edit-basic-panel"]').classes()).toContain('max-sm:p-3')
    expect(wrapper.get('[data-testid="cloud-config-edit-content-panel"]').classes()).toContain('max-sm:p-3')
    expect(wrapper.get('[data-testid="cloud-config-edit-basic-fields"]').classes()).toContain('grid-cols-2')
  })

  it('uses unframed form sections in the desktop config editor', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudConfig()

    await rowByText(wrapper, 'feature.flag', 'Feature flag').get('[data-testid="cloud-config-desktop-edit-button"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="cloud-config-edit-form"]').classes()).toEqual(expect.arrayContaining([
      'sm:divide-y', 'sm:border-y'
    ]))
    expect(wrapper.get('[data-testid="cloud-config-edit-basic-panel"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-0', 'sm:bg-transparent', 'sm:px-0', 'sm:py-2'
    ]))
    expect(wrapper.get('[data-testid="cloud-config-edit-content-panel"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-0', 'sm:bg-transparent', 'sm:px-0', 'sm:py-2'
    ]))
    expect(wrapper.get('[data-testid="cloud-config-edit-basic-layout"]').classes()).toEqual(expect.arrayContaining([
      'sm:grid', 'sm:grid-cols-[1.35fr_1fr]'
    ]))
    expect(wrapper.get('[data-testid="cloud-config-edit-content-layout"]').classes()).toEqual(expect.arrayContaining([
      'sm:grid', 'sm:grid-cols-2'
    ]))
    expect(wrapper.find('[data-testid="cloud-config-edit-basic-heading"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="cloud-config-edit-content-heading"]').exists()).toBe(false)
    const editForm = wrapper.get('[data-testid="cloud-config-edit-form"]')
    for (const id of ['cloud-config-key', 'cloud-config-type', 'cloud-config-status', 'cloud-config-value', 'cloud-config-description']) {
      expect(editForm.find(`label[for="${id}"]`).exists()).toBe(true)
      expect(editForm.find(`#${id}`).exists()).toBe(true)
    }
    expect(editForm.get('#cloud-config-type-trigger').attributes('aria-labelledby')).toBe('cloud-config-type-label')
    expect(editForm.get('#cloud-config-status-trigger').attributes('aria-labelledby')).toBe('cloud-config-status-label')
  })

  it('filters configs by keyword and status', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudConfig()

    await searchInput(wrapper).setValue('welcome')
    await flushPromises()

    expect(wrapper.text()).toContain('welcome.text')
    expect(wrapper.text()).not.toContain('feature.flag')

    await wrapper.get('[data-testid="cloud-config-status-filter-chip-active"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(wrapper.text()).toContain('暂无配置项')
    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('cloud/configs', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1',
        status: 'active',
        keyword: 'welcome'
      }
    })
  })

  it('refreshes configs from header action', async () => {
    setupCurrentApp()
    await mountCloudConfig()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('cloud/configs', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('云配置已刷新')
  })

  it('validates and creates cloud config', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudConfig()

    teleportedButtonByText('添加').click()
    await flushPromises()

    await exactButtonByText(wrapper, '保存').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请输入配置键名')
    expect(mockedApiPost).not.toHaveBeenCalledWith('cloud/configs', expect.anything())

    await inputByPlaceholder(wrapper, '如: app_name').setValue('new.config')
    await inputByPlaceholder(wrapper, '配置项用途说明...').setValue('New config')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('cloud/configs', {
      app_id: 'app-1',
      key: 'new.config',
      value: '',
      type: 'string',
      description: 'New config',
      status: 'active'
    })
    expect(toast.success).toHaveBeenCalledWith('配置已创建')
  })

  it('updates existing config', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudConfig()

    await rowByText(wrapper, 'feature.flag', 'Feature flag').get('[data-testid="cloud-config-desktop-edit-button"]').trigger('click')
    await inputByPlaceholder(wrapper, '配置项用途说明...').setValue('Updated flag')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/cloud/configs/config-1', {
      key: 'feature.flag',
      value: 'true',
      type: 'boolean',
      description: 'Updated flag',
      status: 'active'
    })
    expect(toast.success).toHaveBeenCalledWith('配置已更新')
  })

  it('shows save error and keeps edit dialog when config update fails', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudConfig()

    await rowByText(wrapper, 'feature.flag', 'Feature flag').get('[data-testid="cloud-config-desktop-edit-button"]').trigger('click')
    await inputByPlaceholder(wrapper, '配置项用途说明...').setValue('Broken flag')
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '配置保存失败' } } })
    mockedApiGet.mockClear()

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/cloud/configs/config-1', {
      key: 'feature.flag',
      value: 'true',
      type: 'boolean',
      description: 'Broken flag',
      status: 'active'
    })
    expect(toast.error).toHaveBeenCalledWith('配置保存失败')
    expect(toast.success).not.toHaveBeenCalledWith('配置已更新')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('编辑配置')
    expect((inputByPlaceholder(wrapper, '配置项用途说明...').element as HTMLInputElement).value).toBe('Broken flag')
  })

  it('deletes config', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudConfig()

    await rowByText(wrapper, 'feature.flag', 'Feature flag').get('[data-testid="cloud-config-desktop-delete-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/cloud/configs/config-1')
    expect(toast.deleted).toHaveBeenCalledWith('配置已删除')
  })

  it('shows delete error and keeps config when deletion fails', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudConfig()
    mockedApiDelete.mockRejectedValueOnce({ response: { data: { message: '配置删除失败' } } })

    await rowByText(wrapper, 'feature.flag', 'Feature flag').get('[data-testid="cloud-config-desktop-delete-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/cloud/configs/config-1')
    expect(toast.error).toHaveBeenCalledWith('配置删除失败')
    expect(toast.deleted).not.toHaveBeenCalled()
    expect(rowByText(wrapper, 'feature.flag', 'Feature flag').exists()).toBe(true)
  })

  it('copies config key to clipboard', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudConfig()

    await iconButtons(wrapper)[0]!.trigger('click')

    expect(writeText).toHaveBeenCalledWith('feature.flag')
    expect(toast.success).toHaveBeenCalledWith('已复制配置键')
  })

  it('shows error state when initial load fails', async () => {
    setupCurrentApp()
    mockedApiGet.mockRejectedValue({ response: { data: { message: '配置失败' } } })

    const wrapper = await mountCloudConfig()

    expect(wrapper.text()).toContain('云配置暂时不可用')
    expect(wrapper.text()).toContain('配置失败')
    expect(toast.error).toHaveBeenCalledWith('配置失败')
  })

  it('shows stale data alert when refresh fails with cached configs', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudConfig()
    mockedApiGet.mockRejectedValue({ response: { data: { message: '刷新失败' } } })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的云配置')
    expect(wrapper.text()).toContain('刷新失败')
    expect(wrapper.text()).toContain('feature.flag')
    expect(toast.error).toHaveBeenCalledWith('刷新失败')
  })
})
