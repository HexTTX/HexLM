/******************************************************************************
 *  File: frontend/src/views/cloud/CloudStorage.test.ts
 *  Description: Frontend module for CloudStorage test, with helpers and types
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
import CloudStorage from './CloudStorage.vue'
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

const moduleDisabled = ref(false)
const moduleLoading = ref(false)
const checkModuleStatus = vi.fn()
const goToAppConfig = vi.fn()
const writeText = vi.fn()
const openWindow = vi.fn()
const createObjectURL = vi.fn(() => 'blob:metadata')
const revokeObjectURL = vi.fn()
const anchorClick = vi.fn()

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
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { props: ['id'], template: '<div :id="id"><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<button type="button"><slot /></button>' },
  SelectTrigger: { props: ['id'], template: '<button :id="id" type="button"><slot /></button>' },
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

const files = [
  {
    id: 'file-1',
    app_id: 'app-1',
    name: 'logo.png',
    path: '/public/logo.png',
    url: 'https://cdn.example.test/logo.png',
    type: 'image/png',
    size: 2048,
    hash: 'hash-logo',
    category: 'image',
    is_public: true,
    download_count: 12,
    created_at: '2026-05-17T00:00:00Z',
    updated_at: '2026-05-17T01:00:00Z'
  },
  {
    id: 'file-2',
    app_id: 'app-1',
    name: 'manual.pdf',
    path: '/docs/manual.pdf',
    url: '',
    type: 'application/pdf',
    size: 1024 * 1024,
    hash: 'hash-manual',
    category: 'document',
    is_public: false,
    download_count: 3,
    created_at: '2026-05-10T00:00:00Z',
    updated_at: '2026-05-10T02:00:00Z'
  }
]

async function mountCloudStorage() {
  const wrapper = mount(CloudStorage, {
    attachTo: document.body
  })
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

function mockStorageResponses(items = files) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'cloud/storage') {
      return Promise.resolve({ data: { items: items.map(item => ({ ...item })) } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#storage-search')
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

function appFilterActionButton(testId: string) {
  const button = document.querySelector<HTMLButtonElement>(`#app-filter-actions [data-testid="${testId}"]`)
  if (!button) throw new Error(`App filter action not found: ${testId}`)
  return button
}

function rowByText(wrapper: ReturnType<typeof mount>, ...texts: string[]) {
  const row = wrapper.findAll('tr, [data-testid="cloud-storage-desktop-row"]')
    .find(item => texts.every(text => item.text().includes(text)))
  if (!row) throw new Error(`Row not found: ${texts.join(', ')}`)
  return row
}

function menuButton(row: ReturnType<typeof rowByText>, text: string) {
  const button = row.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Menu button not found: ${text}`)
  return button
}

describe('CloudStorage', () => {
  beforeEach(() => {
    setListViewport(true)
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
    vi.spyOn(window, 'open').mockImplementation(openWindow)
    Object.defineProperty(URL, 'createObjectURL', {
      configurable: true,
      value: createObjectURL
    })
    Object.defineProperty(URL, 'revokeObjectURL', {
      configurable: true,
      value: revokeObjectURL
    })
    vi.spyOn(document, 'createElement').mockImplementation((tagName: string) => {
      const element = document.createElementNS('http://www.w3.org/1999/xhtml', tagName) as HTMLElement
      if (tagName.toLowerCase() === 'a') {
        Object.defineProperty(element, 'click', {
          configurable: true,
          value: anchorClick
        })
      }
      return element
    })
    mockStorageResponses()
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('skips storage request and shows empty state without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountCloudStorage()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalledWith('cloud/storage', expect.anything())
    expect(wrapper.text()).toContain('暂无云文件，请先创建应用')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
    expect(document.querySelector('[data-testid="cloud-storage-mobile-sync-button"]')).toBeNull()
  })

  it('loads every storage page so files beyond the first 100 remain searchable', async () => {
    const firstPageItems = Array.from({ length: 100 }, (_, index) => ({
      ...files[0],
      id: `file-${index + 1}`,
      name: `文件 ${index + 1}`
    }))
    const laterFile = {
      ...files[1],
      id: 'file-101',
      name: 'archived-contract.pdf'
    }
    mockedApiGet.mockImplementation((url: string, config?: { params?: { page?: number } }) => {
      if (url !== 'cloud/storage') return Promise.resolve({ data: {} })
      if (config?.params?.page === 1) return Promise.resolve({ data: { total: 101, items: firstPageItems } })
      return Promise.resolve({ data: { total: 101, items: [laterFile] } })
    })
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    expect(mockedApiGet).toHaveBeenCalledWith('cloud/storage', {
      params: { page: 1, page_size: 100, app_id: 'app-1' }
    })
    expect(mockedApiGet).toHaveBeenCalledWith('cloud/storage', {
      params: { page: 2, page_size: 100, app_id: 'app-1' }
    })
    await searchInput(wrapper).setValue('archived-contract')
    await flushPromises()

    expect(wrapper.text()).toContain('archived-contract.pdf')
  })

  it('does not synchronize when the application scope clears before the next render', async () => {
    setupCurrentApp()
    mockStorageResponses([])
    const wrapper = await mountCloudStorage()
    const syncButton = teleportedButtonByText('同步')
    const appStore = useAppStore()

    expect(wrapper.findComponent(ListEmptyState).findAll('button')).toHaveLength(0)

    appStore.setCurrentApp(null)
    mockedApiPost.mockClear()

    syncButton.click()
    await flushPromises()

    expect(mockedApiPost).not.toHaveBeenCalled()
  })

  it('shows module disabled state and routes to app config', async () => {
    setupCurrentApp()
    moduleDisabled.value = true
    const wrapper = await mountCloudStorage()

    expect(wrapper.text()).toContain('云端业务已禁用')
    expect(wrapper.text()).toContain('当前应用的云端业务未启用')

    await buttonByText(wrapper, '前往配置').trigger('click')

    expect(goToAppConfig).toHaveBeenCalled()
  })

  it('loads cloud storage with current app and renders files', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    expect(wrapper.get('[data-testid="cloud-storage-page"]').classes()).toEqual(expect.arrayContaining(['overflow-hidden', 'p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="cloud-storage-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      '-mx-3',
      'overflow-y-auto',
      'px-3',
      'md:-mx-4',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="cloud-storage-content"]').classes()).toContain('space-y-3')
    const syncButton = teleportedButtonByText('同步')
    expect(syncButton.classList.contains('hidden')).toBe(true)
    expect(syncButton.classList.contains('sm:inline-flex')).toBe(true)
    const refreshButton = teleportedButtonByText('刷新')
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)
    expect(appFilterActionButton('cloud-storage-mobile-sync-button').classList.contains('sm:hidden')).toBe(true)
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
    expect(wrapper.get('[data-testid="cloud-storage-category-filter-select"]').classes()).toEqual(expect.arrayContaining([
      'w-24',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('label[for="cloud-storage-category-filter"]').text()).toBe('筛选文件分类')
    expect(wrapper.get('[data-testid="cloud-storage-category-filter-select"]').attributes('aria-labelledby')).toBe('cloud-storage-category-filter-label')
    expect(wrapper.get('[data-testid="cloud-storage-category-filter-chip-image"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="cloud-storage-category-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="cloud-storage-category-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    expect(mockedApiGet).toHaveBeenCalledWith('cloud/storage', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('logo.png')
    expect(wrapper.text()).toContain('图片')
    expect(wrapper.text()).toContain('2.0 KB')
    expect(wrapper.text()).toContain('image/png')
    expect(wrapper.text()).toContain('/public/logo.png')
    expect(wrapper.text()).toContain('公开')
    expect(wrapper.text()).toContain('下载 12')
    expect(wrapper.text()).toContain('manual.pdf')
    expect(wrapper.get('[data-testid="cloud-storage-desktop-row"]').classes()).toContain(
      'sm:grid-cols-[minmax(200px,1.4fr)_80px_minmax(160px,1fr)_64px_64px_90px_56px]'
    )
    expect(wrapper.get('[data-testid="cloud-storage-desktop-row"]').classes()).toContain(
      'xl:grid-cols-[320px_140px_minmax(180px,1fr)_70px_74px_122px_76px]'
    )
  })

  it('aligns the desktop storage size divider to the search and filter midpoint', async () => {
    setupCurrentApp()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 123, width: 291, height: 32 }),
        'cloud-storage-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudStorage()

    expect(wrapper.get('[data-testid="cloud-storage-desktop-row"]').attributes('style')).toContain(
      'grid-template-columns: 320px 140px 374px 70px 74px 122px 99px;'
    )
  })

  it('aligns the portrait storage category divider to the toolbar midpoint', async () => {
    setListViewport(true, 640, 935, 1568)
    setupCurrentApp()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 164, width: 551.2, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 623.2, y: 166, width: 296, height: 32 }),
        'cloud-storage-desktop-grid-container': DOMRect.fromRect({ x: 64.8, y: 216.8, width: 853.6, height: 106.8 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudStorage()

    expect(wrapper.get('[data-testid="cloud-storage-desktop-row"]').attributes('style')).toContain(
      'grid-template-columns: 280px 80px 194.4px 64px 64px 90px 81.2px;'
    )
  })

  it('reapplies the desktop grid after the wide viewport becomes available', async () => {
    let wideViewport = false
    const wideViewportListeners = new Set<(event: MediaQueryListEvent) => void>()
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      writable: true,
      value: (query: string) => ({
        matches: query === '(min-width: 1280px)' ? wideViewport : query === '(min-width: 640px)',
        media: query,
        onchange: null,
        addEventListener: (event: string, listener: (event: MediaQueryListEvent) => void) => {
          if (query === '(min-width: 1280px)' && event === 'change') wideViewportListeners.add(listener)
        },
        removeEventListener: (event: string, listener: (event: MediaQueryListEvent) => void) => {
          if (query === '(min-width: 1280px)' && event === 'change') wideViewportListeners.delete(listener)
        },
        addListener: () => undefined,
        removeListener: () => undefined,
        dispatchEvent: () => false,
      })
    })
    setupCurrentApp()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 123, width: 291, height: 32 }),
        'cloud-storage-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudStorage()
    expect(wrapper.get('[data-testid="cloud-storage-desktop-row"]').attributes('style')).toBeUndefined()

    wideViewport = true
    wideViewportListeners.forEach(listener => listener({ matches: true, media: '(min-width: 1280px)' } as MediaQueryListEvent))
    await nextTick()
    await flushPromises()

    expect(wrapper.get('[data-testid="cloud-storage-desktop-row"]').attributes('style')).toContain(
      'grid-template-columns: 320px 140px 374px 70px 74px 122px 99px;'
    )
  })

  it('reapplies the desktop grid after the module gate reveals loaded files', async () => {
    moduleLoading.value = true
    setupCurrentApp()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 123, width: 291, height: 32 }),
        'cloud-storage-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudStorage()
    expect(wrapper.find('[data-testid="cloud-storage-desktop-row"]').exists()).toBe(false)

    moduleLoading.value = false
    await nextTick()
    await flushPromises()

    expect(wrapper.get('[data-testid="cloud-storage-desktop-row"]').attributes('style')).toContain(
      'grid-template-columns: 320px 140px 374px 70px 74px 122px 99px;'
    )
  })

  it('uses single-expand file cards on mobile without replacing the desktop table', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    const cards = wrapper.findAll('[data-testid="cloud-storage-mobile-card"]')
    expect(cards).toHaveLength(2)
    const firstCard = cards[0]!
    const secondCard = cards[1]!
    expect(firstCard.get('[data-testid="cloud-storage-mobile-summary"]').text()).toContain('图片')
    expect(firstCard.get('[data-testid="cloud-storage-mobile-summary"]').text()).toContain('下载 12')
    expect(firstCard.find('[data-testid="cloud-storage-mobile-details"]').exists()).toBe(false)

    await firstCard.trigger('click')
    expect(firstCard.get('[data-testid="cloud-storage-mobile-details"]').text()).toContain('/public/logo.png')
    expect(firstCard.get('[data-testid="cloud-storage-mobile-details"]').text()).toContain('hash-logo')

    await secondCard.trigger('click')
    expect(firstCard.find('[data-testid="cloud-storage-mobile-details"]').exists()).toBe(false)
    expect(secondCard.get('[data-testid="cloud-storage-mobile-details"]').text()).toContain('application/pdf')

    await firstCard.trigger('click')
    await firstCard.get('[data-testid="cloud-storage-mobile-actions"]').find('button').trigger('click')
    expect(firstCard.find('[data-testid="cloud-storage-mobile-details"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="cloud-storage-desktop-table"]').exists()).toBe(false)
  })

  it('filters files by keyword and category', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    await searchInput(wrapper).setValue('manual')
    await flushPromises()

    expect(wrapper.text()).toContain('manual.pdf')
    expect(wrapper.text()).not.toContain('logo.png')

    await wrapper.get('[data-testid="cloud-storage-category-filter-chip-image"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(wrapper.text()).toContain('暂无云文件记录')
  })

  it('includes legacy categories in the other filter', async () => {
    setupCurrentApp()
    mockStorageResponses([
      ...files,
      {
        id: 'file-legacy',
        app_id: 'app-1',
        name: 'legacy.log',
        path: '/logs/legacy.log',
        url: '',
        type: 'text/plain',
        size: 512,
        hash: 'hash-legacy',
        category: 'legacy',
        is_public: false,
        download_count: 0,
        created_at: '2026-05-09T00:00:00Z',
        updated_at: '2026-05-09T00:00:00Z'
      }
    ])
    const wrapper = await mountCloudStorage()

    await wrapper.get('[data-testid="cloud-storage-category-filter-chip-other"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(wrapper.text()).toContain('legacy.log')
    expect(wrapper.text()).not.toContain('logo.png')
    expect(wrapper.text()).not.toContain('manual.pdf')
  })

  it('refreshes files from header action', async () => {
    setupCurrentApp()
    await mountCloudStorage()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('cloud/storage', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('云文件已刷新')
  })

  it('syncs file index and refreshes list', async () => {
    setupCurrentApp()
    await mountCloudStorage()
    mockedApiGet.mockClear()

    teleportedButtonByText('同步').click()
    await flushPromises()

    expect(toast.processing).toHaveBeenCalledWith('正在同步文件索引...')
    expect(mockedApiPost).toHaveBeenCalledWith('cloud/storage/sync', {}, {
      params: { app_id: 'app-1' }
    })
    expect(mockedApiGet).toHaveBeenCalledWith('cloud/storage', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('同步完成')
  })

  it('opens detail dialog with file metadata', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    await menuButton(rowByText(wrapper, 'logo.png', '/public/logo.png'), '查看详情').trigger('click')

    expect(wrapper.text()).toContain('查看云文件索引和元信息')
    expect(wrapper.text()).toContain('分类')
    expect(wrapper.text()).toContain('大小')
    expect(wrapper.text()).toContain('image/png')
    expect(wrapper.text()).toContain('公开状态')
    expect(wrapper.text()).toContain('https://cdn.example.test/logo.png')
    expect(wrapper.text()).toContain('hash-logo')
  })

  it('keeps mobile detail cards and uses compact desktop field-value rows', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    await menuButton(rowByText(wrapper, 'logo.png', '/public/logo.png'), '查看详情').trigger('click')

    const detailDialog = document.body
    const detailContent = detailDialog.querySelector('[data-testid="cloud-storage-detail-content"]')
    expect(Array.from(detailContent?.classList ?? [])).toEqual(expect.arrayContaining(['sm:max-w-[720px]', 'sm:gap-3']))

    const description = detailDialog.querySelector('[data-testid="cloud-storage-detail-description"]')
    expect(Array.from(description?.classList ?? [])).toContain('max-sm:hidden')

    const metadataGrid = detailDialog.querySelector('[data-testid="cloud-storage-detail-metadata-grid"]')
    expect(Array.from(metadataGrid?.classList ?? [])).toEqual(expect.arrayContaining(['grid-cols-2', 'sm:gap-x-6', 'sm:gap-y-0']))

    for (const testId of [
      'cloud-storage-detail-category',
      'cloud-storage-detail-size',
      'cloud-storage-detail-type',
      'cloud-storage-detail-public'
    ]) {
      const metadataRow = detailDialog.querySelector(`[data-testid="${testId}"]`)
      expect(Array.from(metadataRow?.classList ?? [])).toEqual(expect.arrayContaining([
        'flex',
        'items-baseline',
        'justify-between',
        'rounded-lg',
        'p-3',
        'sm:items-center',
        'sm:rounded-none',
        'sm:border-0',
        'sm:px-0',
        'sm:py-2'
      ]))
    }

    const typeValue = detailDialog.querySelector('[data-testid="cloud-storage-detail-type-value"]')
    expect(Array.from(typeValue?.classList ?? [])).toEqual(expect.arrayContaining(['min-w-0', 'truncate']))
    expect(detailContent?.querySelectorAll('label') ?? []).toHaveLength(0)

    const pathRow = detailDialog.querySelector('[data-testid="cloud-storage-detail-path-row"]')
    expect(Array.from(pathRow?.classList ?? [])).toEqual(expect.arrayContaining(['sm:grid', 'sm:grid-cols-[72px_minmax(0,1fr)_auto]', 'sm:space-y-0']))

    const timeGrid = detailDialog.querySelector('[data-testid="cloud-storage-detail-time-grid"]')
    expect(Array.from(timeGrid?.classList ?? [])).toEqual(expect.arrayContaining(['sm:grid', 'sm:grid-cols-2', 'sm:gap-6', 'sm:space-y-0']))
  })

  it('keeps the mobile edit panel and uses a compact unframed desktop form', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    await menuButton(rowByText(wrapper, 'logo.png', '/public/logo.png'), '编辑信息').trigger('click')

    const editDialog = document.body
    const editContent = editDialog.querySelector('[data-testid="cloud-storage-edit-content"]')
    const description = editDialog.querySelector('[data-testid="cloud-storage-edit-description"]')
    const formSection = editDialog.querySelector('[data-testid="cloud-storage-edit-form-section"]')
    const formGrid = editDialog.querySelector('[data-testid="cloud-storage-edit-form-grid"]')
    const footer = editDialog.querySelector('[data-testid="cloud-storage-edit-footer"]')

    expect(Array.from(editContent?.classList ?? [])).toEqual(expect.arrayContaining(['sm:max-w-[560px]', 'sm:gap-2']))
    expect(Array.from(description?.classList ?? [])).toEqual(expect.arrayContaining(['max-sm:hidden', 'text-xs', 'whitespace-nowrap']))
    expect(editDialog.querySelector('[data-testid="cloud-storage-edit-close"]')).not.toBeNull()
    expect(Array.from(formSection?.classList ?? [])).toEqual(expect.arrayContaining([
      'rounded-lg',
      'border',
      'px-3',
      'pb-3',
      'pt-3',
      'sm:rounded-none',
      'sm:border-x-0',
      'sm:border-y',
      'sm:bg-transparent',
      'sm:px-0',
      'sm:py-2'
    ]))
    expect(Array.from(formGrid?.classList ?? [])).toEqual(expect.arrayContaining(['sm:grid-cols-[minmax(0,1fr)_160px]', 'sm:gap-3']))
    expect(footer).not.toBeNull()
    expect(editDialog.querySelector('[data-testid="cloud-storage-edit-section-label"]')).toBeNull()
    expect(editDialog.querySelector('label[for="cloud-storage-edit-name"]')?.textContent).toContain('文件名称')
    expect(editDialog.querySelector('#cloud-storage-edit-name')).not.toBeNull()
    expect(editDialog.querySelector('label[for="cloud-storage-edit-category"]')?.textContent).toContain('文件分类')
    expect(editDialog.querySelector('#cloud-storage-edit-category')).not.toBeNull()
    expect(editDialog.querySelector('#cloud-storage-edit-category-trigger')?.getAttribute('aria-labelledby')).toBe('cloud-storage-edit-category-label')
  })

  it('validates and updates file metadata', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    await menuButton(rowByText(wrapper, 'logo.png', '/public/logo.png'), '编辑信息').trigger('click')
    await inputByPlaceholder(wrapper, '输入文件名称').setValue('')
    await exactButtonByText(wrapper, '保存').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请输入文件名称')
    expect(mockedApiPut).not.toHaveBeenCalledWith('/cloud/storage/file-1', expect.anything())

    await inputByPlaceholder(wrapper, '输入文件名称').setValue('logo-new.png')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/cloud/storage/file-1', {
      name: 'logo-new.png',
      category: 'image'
    })
    expect(toast.success).toHaveBeenCalledWith('文件信息已更新')
  })

  it('shows save error and keeps edit dialog when file metadata update fails', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    await menuButton(rowByText(wrapper, 'logo.png', '/public/logo.png'), '编辑信息').trigger('click')
    await inputByPlaceholder(wrapper, '输入文件名称').setValue('logo-broken.png')
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '文件保存失败' } } })
    mockedApiGet.mockClear()

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/cloud/storage/file-1', {
      name: 'logo-broken.png',
      category: 'image'
    })
    expect(toast.error).toHaveBeenCalledWith('文件保存失败')
    expect(toast.success).not.toHaveBeenCalledWith('文件信息已更新')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('编辑文件信息')
    expect((inputByPlaceholder(wrapper, '输入文件名称').element as HTMLInputElement).value).toBe('logo-broken.png')
  })

  it('copies file path and hash', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    await menuButton(rowByText(wrapper, 'logo.png', '/public/logo.png'), '复制路径').trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledWith('/public/logo.png')
    expect(toast.success).toHaveBeenCalledWith('已复制文件路径')

    await menuButton(rowByText(wrapper, 'logo.png', '/public/logo.png'), '复制哈希').trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledWith('hash-logo')
    expect(toast.success).toHaveBeenCalledWith('已复制文件哈希')
  })

  it('opens file url and hides open action when url is missing', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    await menuButton(rowByText(wrapper, 'logo.png', '/public/logo.png'), '打开链接').trigger('click')

    expect(openWindow).toHaveBeenCalledWith('https://cdn.example.test/logo.png', '_blank', 'noopener,noreferrer')
    expect(rowByText(wrapper, 'manual.pdf', '/docs/manual.pdf').text()).not.toContain('打开链接')
  })

  it('exports file metadata', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    await menuButton(rowByText(wrapper, 'logo.png', '/public/logo.png'), '导出记录').trigger('click')

    expect(createObjectURL).toHaveBeenCalled()
    expect(anchorClick).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:metadata')
    expect(toast.success).toHaveBeenCalledWith('文件记录已导出')
  })

  it('deletes file', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()

    await menuButton(rowByText(wrapper, 'logo.png', '/public/logo.png'), '删除').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确定要对 logo.png 文件执行删除操作')
    expect(mockedApiDelete).not.toHaveBeenCalled()

    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/cloud/storage/file-1')
    expect(toast.deleted).toHaveBeenCalledWith('文件已删除')
  })

  it('shows delete error and keeps file when deletion fails', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()
    mockedApiDelete.mockRejectedValueOnce({ response: { data: { message: '文件删除失败' } } })

    await menuButton(rowByText(wrapper, 'logo.png', '/public/logo.png'), '删除').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确定要对 logo.png 文件执行删除操作')
    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/cloud/storage/file-1')
    expect(toast.error).toHaveBeenCalledWith('文件删除失败')
    expect(toast.deleted).not.toHaveBeenCalled()
    expect(rowByText(wrapper, 'logo.png', '/public/logo.png').exists()).toBe(true)
  })

  it('shows error state when initial load fails', async () => {
    setupCurrentApp()
    mockedApiGet.mockRejectedValue({ response: { data: { message: '文件失败' } } })

    const wrapper = await mountCloudStorage()

    expect(wrapper.text()).toContain('云文件暂时不可用')
    expect(wrapper.text()).toContain('文件失败')
    expect(toast.error).toHaveBeenCalledWith('文件失败')
  })

  it('shows stale data alert when refresh fails with cached files', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudStorage()
    mockedApiGet.mockRejectedValue({ response: { data: { message: '刷新失败' } } })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的云文件')
    expect(wrapper.text()).toContain('刷新失败')
    expect(wrapper.text()).toContain('logo.png')
    expect(toast.error).toHaveBeenCalledWith('刷新失败')
  })
})
