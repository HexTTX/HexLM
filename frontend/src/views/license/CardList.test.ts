/******************************************************************************
 *  File: frontend/src/views/license/CardList.test.ts
 *  Description: Frontend module for CardList test, with helpers and types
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
import { nextTick, ref } from 'vue'
import { setListViewport } from '@/test/listViewport'
import CardList from './CardList.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { Card } from '@/types'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  enabled: vi.fn(),
  disabled: vi.fn(),
  deleted: vi.fn(),
  expired: vi.fn()
}

const moduleDisabled = ref(false)
const moduleLoading = ref(false)
const checkModuleStatus = vi.fn()
const goToAppConfig = vi.fn()
const moduleGateMocks = vi.hoisted(() => ({
  useModuleGate: vi.fn()
}))
const prefetchMocks = vi.hoisted(() => ({
  takeAdminRoutePrefetch: vi.fn()
}))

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
  useModuleGate: moduleGateMocks.useModuleGate
}))

vi.mock('@/lib/adminRoutePrefetch', () => prefetchMocks)

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return {
    ...actual,
    useClipboard: () => ({ copy: vi.fn() }),
    useDebounceFn: (fn: () => void) => fn
  }
})

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: {
    name: 'Select',
    props: ['id', 'modelValue'],
    emits: ['update:modelValue'],
    provide(this: { $emit: (event: string, value: string) => void }) {
      return {
        updateSelectValue: (value: string) => this.$emit('update:modelValue', value)
      }
    },
    template: '<div :id="id"><slot /></div>'
  },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: {
    props: ['value'],
    inject: ['updateSelectValue'],
    template: '<button type="button" @click="updateSelectValue(value)"><slot /></button>'
  },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)

const cards: Card[] = [
  {
    id: 'card-1',
    app_id: 'app-1',
    code: 'HEXLM-AAAA-BBBB-CCCC',
    type: 'time',
    usage_type: 'login',
    status: 'unused',
    time_value: 43200,
    points_value: 0,
    unbind_quota: 1,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    expires_at: '2026-02-01T00:00:00Z',
    batch_no: 'batch-1'
  },
  {
    id: 'card-2',
    app_id: 'app-1',
    code: 'HEXLM-DDDD-EEEE-FFFF',
    type: '100点数',
    usage_type: 'recharge',
    status: 'recharged',
    time_value: 0,
    points_value: 100,
    unbind_quota: 0,
    used_by_name: 'alpha',
    used_at: '2026-01-02T03:04:00Z',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-02T03:04:00Z'
  }
]

const mountedWrappers: Array<ReturnType<typeof mount>> = []

async function mountCardList() {
  const wrapper = mount(CardList, {
    attachTo: document.body
  })
  mountedWrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

function setupStores(role: 'admin' | 'agent', currentAppId: string | null) {
  const userStore = useUserStore()
  userStore.setLogin(`${role}-token`, { username: role, role })
  const appStore = useAppStore()
  appStore.setCurrentApp(currentAppId)
}

function mockCardsResponse(items = cards, total = items.length) {
  mockedApiGet.mockResolvedValue({ data: { items: items.map(item => ({ ...item })), total } })
  mockedApiPost.mockResolvedValue({ data: {} })
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#card-search')
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
  if (!button) throw new Error(`Exact button not found: ${text}`)
  return button
}

function selectById(wrapper: ReturnType<typeof mount>, id: string) {
  const select = wrapper.findAllComponents({ name: 'Select' })
    .find(item => item.attributes('id') === id)
  if (!select) throw new Error(`Select not found: ${id}`)
  return select
}

function headerButtonByText(text: string) {
  const buttons = Array.from(document.querySelectorAll<HTMLButtonElement>('#page-header-actions button'))
  const button = buttons.find(item => item.textContent?.trim().includes(text))
  if (!button) throw new Error(`Header button not found: ${text}`)
  return button
}

function appFilterActionButton(testId: string) {
  const button = document.querySelector<HTMLButtonElement>(`#app-filter-actions [data-testid="${testId}"]`)
  if (!button) throw new Error(`App filter action not found: ${testId}`)
  return button
}

function setMobileViewport(isMobile: boolean) {
  setListViewport(!isMobile)
}

function manageActionRail() {
  const rail = document.querySelector<HTMLElement>('[data-testid="card-manage-action-rail"]')
  if (!rail) throw new Error('Card manage action rail not found')
  return rail
}

function manageActionRailTransition() {
  const transition = document.querySelector<HTMLElement>('[data-testid="card-manage-action-rail-transition"]')
  if (!transition) throw new Error('Card manage action rail transition not found')
  return transition
}

function manageActionButtonByText(text: string) {
  const buttons = Array.from(manageActionRail().querySelectorAll<HTMLButtonElement>('button'))
  const button = buttons.find(item => item.textContent?.trim() === text)
  if (!button) throw new Error(`Card manage action button not found: ${text}`)
  return button
}

describe('CardList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="app-filter-actions"></div><div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    moduleGateMocks.useModuleGate.mockReturnValue({
      moduleDisabled,
      moduleLoading,
      checkModuleStatus,
      goToAppConfig
    })
    prefetchMocks.takeAdminRoutePrefetch.mockReturnValue(null)
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    setMobileViewport(false)
    mockCardsResponse()
  })

  afterEach(() => {
    while (mountedWrappers.length > 0) {
      mountedWrappers.pop()?.unmount()
    }
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('does not request cards and shows app selection empty state without current app', async () => {
    setupStores('admin', null)
    const wrapper = await mountCardList()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('未找到匹配的卡密，请先创建应用')
    expect(wrapper.find('.shadow-none.border-muted').exists()).toBe(false)
    expect(document.querySelector('[data-testid="card-mobile-export-button"]')).toBeNull()
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
  })

  it('uses one matching card prefetch bundle for the module gate and initial list', async () => {
    setupStores('admin', 'app-1')
    prefetchMocks.takeAdminRoutePrefetch.mockReturnValue({
      list: { items: cards.map(card => ({ ...card })), total: cards.length },
      appConfig: { login_mode: 'card' }
    })

    const wrapper = await mountCardList()

    expect(prefetchMocks.takeAdminRoutePrefetch).toHaveBeenCalledWith('/license/cards', 'app-1')
    expect(moduleGateMocks.useModuleGate).toHaveBeenCalledWith(expect.objectContaining({
      initialAppConfig: { login_mode: 'card' }
    }))
    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.findAll('[data-testid="license-card-row"]')).toHaveLength(2)
  })

  it('loads admin cards with current app and renders list rows', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountCardList()

    expect(mockedApiGet).toHaveBeenCalledWith('/license/cards', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('HEXLM-AAAA-BBBB-CCCC')
    expect(wrapper.text()).not.toContain('HEXLM-****-****-CCCC')
    expect(wrapper.text()).not.toContain('batch-1')
    expect(wrapper.find('button[title="显示卡密"]').exists()).toBe(false)
    expect(wrapper.find('button[title="复制卡密"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('时卡')
    expect(wrapper.text()).toContain('1月')
    expect(wrapper.text()).toContain('未使用')
    expect(wrapper.text()).toContain('点卡')
    expect(wrapper.text()).toContain('100 点')
    expect(wrapper.text()).toContain('已充值')
    expect(wrapper.text()).toContain('alpha')

    const rows = wrapper.findAll('[data-testid="license-card-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.classes()).toEqual(expect.arrayContaining([
      'sm:px-0',
      'sm:py-0'
    ]))
    expect(rows[0]!.get('[data-testid="card-row-grid"]').classes()).toEqual(expect.arrayContaining([
      'sm:grid-cols-[minmax(190px,1.45fr)_minmax(110px,0.8fr)_minmax(120px,0.85fr)_minmax(150px,1fr)_80px]',
      'xl:grid-cols-[minmax(260px,1.45fr)_minmax(150px,0.8fr)_minmax(160px,0.85fr)_minmax(200px,1fr)_88px]',
      'sm:divide-x',
      'max-sm:items-start',
      'max-sm:gap-y-2'
    ]))
    expect(wrapper.find('[data-testid="card-desktop-column-header"]').exists()).toBe(false)
    expect(rows[0]!.get('[data-testid="card-desktop-identity"]').text()).toContain('HEXLM-AAAA-BBBB-CCCC')
    expect(rows[0]!.get('[data-testid="card-desktop-identity"]').classes()).toContain('sm:py-[5px]')
    const lifecycleCell = rows[0]!.get('[data-testid="card-desktop-lifecycle"]')
    expect(lifecycleCell.classes()).toEqual(expect.arrayContaining(['sm:space-y-0.5', 'sm:py-[5px]']))
    expect(lifecycleCell.get('p').classes()).toContain('sm:leading-[14px]')
    expect(rows[0]!.get('[data-testid="card-desktop-benefit"]').classes()).toEqual(expect.arrayContaining([
      'sm:flex',
      'sm:justify-between',
      'sm:space-y-0'
    ]))
    expect(rows[0]!.get('[data-testid="card-desktop-benefit"]').get('p').classes()).toContain('shrink-0')
    expect(rows[0]!.get('[data-testid="card-desktop-benefit"]').get('p').classes()).toContain('sm:leading-[14px]')
    expect(rows[0]!.get('[data-testid="card-desktop-status"]').classes()).toEqual(expect.arrayContaining([
      'sm:flex',
      'sm:justify-center',
      'sm:px-2'
    ]))
    expect(rows[0]!.get('[data-testid="card-actions-cell"]').classes()).toContain('sm:py-[5px]')
    expect(rows[0]!.get('[data-testid="card-desktop-benefit"]').text()).toContain('1月')
    expect(rows[0]!.get('[data-testid="card-desktop-status"]').text()).toBe('未使用')
    expect(rows[0]!.find('[data-testid="card-code-cell"]').text()).toContain('HEXLM-AAAA-BBBB-CCCC')
    expect(rows[0]!.get('[data-testid="card-code-cell"]').classes()).toEqual(expect.arrayContaining([
      'max-sm:col-span-2'
    ]))
    expect(rows[0]!.find('[data-testid="card-type-cell"]').text()).toContain('时卡')
    expect(rows[0]!.find('[data-testid="card-mobile-type-label"]').text()).toContain('时卡')
    expect(rows[1]!.find('[data-testid="card-mobile-type-label"]').text()).toContain('点卡')
    expect(rows[0]!.find('[data-testid="card-mobile-usage-label"]').text()).toContain('登录卡')
    expect(rows[0]!.get('[data-testid="card-type-cell"]').classes()).toEqual(expect.arrayContaining([
      'max-sm:col-span-2',
      'max-sm:flex'
    ]))
    expect(rows[0]!.find('[data-testid="card-status-cell"]').text()).toContain('未使用')
    expect(rows[0]!.find('[data-testid="card-usage-cell"]').exists()).toBe(false)
    expect(rows[0]!.find('[data-testid="card-time-cell"]').exists()).toBe(false)
    expect(rows[0]!.find('[data-testid="card-points-cell"]').exists()).toBe(false)
    expect(rows[0]!.get('[data-testid="card-mobile-benefit-cell"]').classes()).toEqual(expect.arrayContaining([
      'max-sm:inline-flex'
    ]))
    expect(rows[0]!.find('[data-testid="card-mobile-benefit-cell"]').text()).toContain('1月')
    expect(rows[0]!.find('[data-testid="card-mobile-benefit-cell"]').text()).not.toContain('权益')
    expect(rows[0]!.find('[data-testid="card-target-cell"]').text()).toContain('有效期至')
    expect(rows[0]!.get('[data-testid="card-target-cell"]').classes()).toEqual(expect.arrayContaining([
      'max-sm:col-span-3',
      'sm:hidden'
    ]))
    expect(rows[0]!.find('[data-testid="card-actions-cell"]').exists()).toBe(true)
    expect(rows[0]!.get('[data-testid="card-actions-cell"]').classes()).toEqual(expect.arrayContaining([
      'max-sm:col-start-3',
      'max-sm:row-start-1',
      'sm:justify-self-stretch',
      'sm:w-full',
      'items-center',
    ]))
    expect(rows[0]!.get('[data-testid="card-actions-cell"]').classes()).not.toContain('sm:justify-self-end')
    expect(rows[0]!.get('[data-testid="card-view-detail-button"]').attributes('aria-label')).toBe('查看详情')
    expect(rows[0]!.get('[data-testid="card-toggle-status-button"]').attributes('aria-label')).toBe('禁用卡密')
    expect(rows[0]!.find('[data-testid="card-delete-button"]').exists()).toBe(false)
    expect(
      rows[0]!.get('[data-testid="card-view-detail-button"]').element
        .compareDocumentPosition(rows[0]!.get('[data-testid="card-toggle-status-button"]').element)
        & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(rows[0]!.find('[data-testid="card-mobile-summary-panel"]').exists()).toBe(false)
    await rows[0]!.trigger('click')
    expect(rows[0]!.find('[data-testid="card-mobile-summary-panel"]').exists()).toBe(false)
    setMobileViewport(true)
    await rows[0]!.trigger('click')
    expect(rows[0]!.get('[data-testid="card-mobile-summary-panel"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'max-sm:block',
      'max-sm:col-span-3',
      'border-t'
    ]))
    expect(rows[0]!.get('[data-testid="card-mobile-summary-panel"]').classes()).not.toContain('bg-background/45')
    expect(rows[0]!.get('[data-testid="card-mobile-summary-usage"]').text()).toContain('登录卡')
    expect(rows[0]!.get('[data-testid="card-mobile-summary-usage"]').classes()).not.toContain('bg-background/35')
    expect(rows[0]!.get('[data-testid="card-mobile-summary-benefit"]').text()).toContain('时长')
    expect(rows[0]!.get('[data-testid="card-mobile-summary-benefit"]').text()).toContain('1月')
    expect(rows[0]!.find('[data-testid="card-mobile-summary-time"]').exists()).toBe(false)
    expect(rows[0]!.find('[data-testid="card-mobile-summary-points"]').exists()).toBe(false)
    expect(rows[0]!.get('[data-testid="card-mobile-summary-target"]').text()).toContain('有效期至')
    await rows[1]!.trigger('click')
    expect(rows[0]!.find('[data-testid="card-mobile-summary-panel"]').exists()).toBe(false)
    expect(rows[1]!.get('[data-testid="card-mobile-summary-benefit"]').text()).toContain('点数')
    expect(rows[1]!.get('[data-testid="card-mobile-summary-benefit"]').text()).toContain('100 点')
    expect(rows[1]!.find('[data-testid="card-mobile-summary-time"]').exists()).toBe(false)
    expect(rows[1]!.find('[data-testid="card-mobile-summary-points"]').exists()).toBe(false)
    await rows[1]!.trigger('click')

    await rows[0]!.get('[data-testid="card-actions-cell"]').trigger('click')
    expect(rows[0]!.find('[data-testid="card-mobile-summary-panel"]').exists()).toBe(false)
    expect(rows[0]!.get('[data-testid="card-view-detail-button"]').attributes('aria-label')).toBe('查看详情')
    expect(rows[0]!.get('[data-testid="card-toggle-status-button"]').attributes('aria-label')).toBe('禁用卡密')
    expect(rows[0]!.find('[data-testid="card-delete-button"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="license-card-page"]').classes()).toEqual(expect.arrayContaining([
      'overflow-hidden',
      'p-3',
      'md:p-4'
    ]))
    expect(wrapper.get('[data-testid="license-card-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      '-mx-3',
      'overflow-y-auto',
      'px-3',
      'md:-mx-4',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="license-card-content"]').classes()).toContain('space-y-3')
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
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).not.toContain('w-full')
    const desktopExportButton = headerButtonByText('导出')
    expect(desktopExportButton.classList.contains('hidden')).toBe(true)
    expect(desktopExportButton.classList.contains('sm:inline-flex')).toBe(true)
    const refreshButton = headerButtonByText('刷新')
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)
    const mobileExportButton = appFilterActionButton('card-mobile-export-button')
    expect(mobileExportButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileExportButton.classList.contains('!flex-none')).toBe(true)
    expect(wrapper.get('[data-testid="card-status-filter-select"]').classes()).toEqual(expect.arrayContaining([
      'w-24',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('label[for="card-status-filter"]').text()).toBe('筛选卡密状态')
    expect(wrapper.get('[data-testid="card-status-filter-select"]').attributes('aria-labelledby')).toBe('card-status-filter-label')
    expect(wrapper.get('[data-testid="card-status-filter-chip-disabled"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="card-status-filter-tabs"]').classes()).toContain('hexlm-filter-tabs-list')
    expect(wrapper.get('[data-testid="card-mobile-manage-button"]').classes()).toEqual(expect.arrayContaining([
      'app-control-panel',
      'h-9',
      'w-9',
      'sm:hidden'
    ]))
    expect(wrapper.get('[data-testid="card-desktop-manage-button"]').classes()).toEqual(expect.arrayContaining([
      'app-control-panel',
      'hidden',
      'sm:inline-flex'
    ]))
    expect(wrapper.get('[data-testid="card-desktop-manage-button"]').classes()).not.toContain('bg-primary/5')
  })

  it('names card pagination controls for compact icon-only buttons', async () => {
    setupStores('admin', 'app-1')
    mockCardsResponse(cards, 40)

    const wrapper = await mountCardList()

    expect(wrapper.get('[data-testid="card-pagination-previous"]').attributes('aria-label')).toBe('上一页')
    expect(wrapper.get('[data-testid="card-pagination-next"]').attributes('aria-label')).toBe('下一页')
  })

  it('aligns desktop card dividers to the toolbar midpoint anchors', async () => {
    setupStores('admin', 'app-1')
    setListViewport(true)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 706, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 778, y: 121, width: 398, height: 36 }),
        'card-desktop-manage-button': DOMRect.fromRect({ x: 1185, y: 121, width: 78, height: 36 }),
        'card-list-rows': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCardList()

    expect(wrapper.get('[data-testid="card-row-grid"]').attributes('style')).toContain(
      'grid-template-columns: 411px 227px 72px 406.5px 82.5px;'
    )
  })

  it('aligns the compact card type divider to the search and filter midpoint', async () => {
    setupStores('admin', 'app-1')
    setListViewport(true, 640, 990)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 74, y: 192, width: 333, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 415, y: 192, width: 456, height: 36 }),
        'card-desktop-manage-button': DOMRect.fromRect({ x: 880, y: 192, width: 91, height: 36 }),
        'card-list-rows': DOMRect.fromRect({ x: 74, y: 248, width: 898, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCardList()

    expect(wrapper.get('[data-testid="card-row-grid"]').attributes('style')).toContain(
      'grid-template-columns: 337px 120px 72px 272.5px 96.5px;'
    )
  })

  it('reserves a wider benefit column for compact desktop portrait cards', async () => {
    setupStores('admin', 'app-1')
    setListViewport(true, 640, 990, 1600)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 74, y: 192, width: 333, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 415, y: 192, width: 456, height: 36 }),
        'card-desktop-manage-button': DOMRect.fromRect({ x: 880, y: 192, width: 91, height: 36 }),
        'card-list-rows': DOMRect.fromRect({ x: 74, y: 248, width: 898, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCardList()

    expect(wrapper.get('[data-testid="card-row-grid"]').attributes('style')).toContain(
      'grid-template-columns: 337px 144px 72px 248.5px 96.5px;'
    )
    expect(wrapper.get('[data-testid="card-desktop-benefit"]').get('div').classes()).toEqual(expect.arrayContaining([
      'shrink-0',
      'whitespace-nowrap'
    ]))
  })

  it('reserves a wide desktop action rail when toolbar controls leave too little space', async () => {
    setupStores('admin', 'app-1')
    setListViewport(true)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 800, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 872, y: 121, width: 328, height: 36 }),
        'card-desktop-manage-button': DOMRect.fromRect({ x: 1222, y: 121, width: 41, height: 36 }),
        'card-list-rows': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCardList()

    expect(wrapper.get('[data-testid="card-row-grid"]').attributes('style')).toContain(
      'grid-template-columns: 472px 260px 72px 315px 80px;'
    )
  })

  it('wraps card list management inline controls in transitions', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountCardList()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="card-manage-selection-hint-transition"]').exists()).toBe(false)
    const manageFooter = document.querySelector<HTMLElement>('[data-testid="card-manage-footer"]')
    expect(manageFooter?.classList.contains('w-full')).toBe(true)
    expect(manageFooter?.classList.contains('justify-between')).toBe(true)
    expect(manageFooter?.classList.contains('sm:w-auto')).toBe(true)
    expect(manageFooter?.classList.contains('sm:justify-start')).toBe(true)
    const manageRail = manageActionRail()
    expect(manageRail.classList.contains('max-h-[calc(100dvh-7rem)]')).toBe(true)
    expect(manageRail.classList.contains('overflow-y-auto')).toBe(true)
    expect(manageRail.classList.contains('overflow-x-hidden')).toBe(true)
    expect(wrapper.find('[data-testid="card-desktop-manage-actions"]').exists()).toBe(false)

    const firstRow = wrapper.findAll('[data-testid="license-card-row"]')[0]!
    expect(firstRow.find('[data-testid="card-row-select-transition-card-1"]').exists()).toBe(false)

    await firstRow.trigger('click')
    await flushPromises()

    expect(firstRow.find('[data-testid="card-selection-icon-card-1"]').exists()).toBe(false)
    expect(firstRow.classes()).toContain('border-l-primary')
    expect(firstRow.classes()).toEqual(expect.arrayContaining(['first:rounded-tl-xl', 'last:rounded-bl-xl']))

    const actionsTransition = firstRow.find('[data-testid="card-row-actions-transition-card-1"]')
    expect(actionsTransition.exists()).toBe(true)
    expect(actionsTransition.classes()).toContain('list-row-actions-transition')
    expect(actionsTransition.classes()).toContain('list-row-actions-fade')
  })

  it('reloads cards with keyword and status filters', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountCardList()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('HEXLM')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/license/cards', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1',
        keyword: 'HEXLM'
      }
    })

    await wrapper.get('[data-testid="card-status-filter-chip-disabled"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/license/cards', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1',
        status: 'disabled',
        keyword: 'HEXLM'
      }
    })
  })

  it('loads cards from agent endpoint', async () => {
    setupStores('agent', 'app-1')
    const wrapper = await mountCardList()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/cards', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('HEXLM-AAAA-BBBB-CCCC')
  })

  it('hides direct card creation actions for agents', async () => {
    setupStores('agent', 'app-1')
    const wrapper = await mountCardList()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()

    const footerText = document.querySelector('#page-footer-actions')?.textContent || ''
    expect(footerText).not.toContain('新建')
    expect(footerText).not.toContain('批建')
    const railText = manageActionRail().textContent || ''
    expect(railText).not.toContain('新建')
    expect(railText).not.toContain('批建')
    expect(mockedApiPost).not.toHaveBeenCalledWith('/agent/cards/batch', expect.anything())
  })

  it('shows module disabled state and skips card request', async () => {
    setupStores('admin', 'app-1')
    moduleDisabled.value = true
    const wrapper = await mountCardList()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('卡密授权模式未启用')
    expect(wrapper.text()).toContain('当前应用未开启卡密授权模式')
  })

  it('shows error state and toast when request fails', async () => {
    setupStores('admin', 'app-1')
    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '卡密列表失败' } } })
    const wrapper = await mountCardList()

    expect(wrapper.text()).toContain('卡密列表暂时不可用')
    expect(wrapper.text()).toContain('卡密列表失败')
    expect(toast.error).toHaveBeenCalledWith('卡密列表失败')
  })

  it('shows empty state when list is empty', async () => {
    setupStores('admin', 'app-1')
    mockCardsResponse([], 0)
    const wrapper = await mountCardList()

    expect(wrapper.text()).toContain('未找到匹配的卡密')
    const emptyState = wrapper.findComponent(ListEmptyState)
    expect(emptyState.exists()).toBe(true)
    expect(emptyState.element.closest('.app-content-panel')).toBeNull()
  })

  it('creates a single card and shows one-time code result', async () => {
    setupStores('admin', 'app-1')
    mockedApiPost.mockResolvedValueOnce({ data: { card: { code: 'HEXLM-1111-2222-3333' } } })
    const wrapper = await mountCardList()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()
    manageActionButtonByText('新建').click()
    await flushPromises()
    expect(wrapper.get('[data-testid="card-create-dialog"]').classes()).toEqual(expect.arrayContaining([
      'sm:max-w-[680px]',
      'sm:p-6'
    ]))
    expect(wrapper.get('[data-testid="card-create-fields"]').classes()).toContain('sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_132px]')
    expect(wrapper.get('[data-testid="card-create-expiry-field"]').text()).toContain('有效期（天）')
    expect(wrapper.get('[data-testid="card-create-dialog"]').text()).not.toContain('有效期设置')
    for (const id of [
      'license-card-create-code',
      'license-card-create-type',
      'license-card-create-usage-type',
      'license-card-create-expires-days'
    ]) {
      expect(wrapper.find(`#${id}`).exists()).toBe(true)
      expect(wrapper.find(`label[for="${id}"]`).exists()).toBe(true)
    }
    expect(wrapper.get('#license-card-create-type-trigger').attributes('aria-labelledby')).toBe('license-card-create-type-label')
    expect(wrapper.get('#license-card-create-usage-type-trigger').attributes('aria-labelledby')).toBe('license-card-create-usage-type-label')

    await wrapper.get<HTMLInputElement>('input[placeholder="请输入卡密码"]').setValue('HEXLM-1111-2222-3333')
    await exactButtonByText(wrapper, '创建').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards', {
      app_id: 'app-1',
      code: 'HEXLM-1111-2222-3333',
      type: '月卡',
      usage_type: 'login',
      time_value: 43200,
      points_value: 0,
      expires_at: expect.any(String)
    })
    expect(wrapper.text()).toContain('卡密创建成功')
    expect(wrapper.text()).toContain('HEXLM-1111-2222-3333')
    expect(wrapper.get('[data-testid="card-created-result-dialog"]').classes()).toEqual(expect.arrayContaining([
      'sm:max-w-[560px]',
      'sm:p-6'
    ]))
    expect(wrapper.get('[data-testid="card-created-result-panel"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-border/60',
      'sm:bg-muted/20'
    ]))
    expect(mockedApiGet).toHaveBeenCalledTimes(2)
  })

  it('creates a positive-quota unbind card without replacing the dialog scroll area', async () => {
    setupStores('admin', 'app-1')
    mockedApiPost.mockResolvedValueOnce({ data: { card: { code: 'HEXLM-1111-2222-3333' } } })
    const wrapper = await mountCardList()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()
    manageActionButtonByText('新建').click()
    await flushPromises()

    const scrollArea = wrapper.get('[data-testid="card-create-scroll-area"]').element
    selectById(wrapper, 'license-card-create-usage-type').vm.$emit('update:modelValue', 'unbind')
    await nextTick()

    expect(wrapper.text()).toContain('换绑卡')
    expect(wrapper.get('label[for="license-card-create-unbind-quota"]').text()).toContain('换绑次数')
    await wrapper.get<HTMLInputElement>('#license-card-create-unbind-quota').setValue('3')
    expect(wrapper.get('[data-testid="card-create-scroll-area"]').element).toBe(scrollArea)

    await wrapper.get<HTMLInputElement>('#license-card-create-code').setValue('HEXLM-1111-2222-3333')
    await exactButtonByText(wrapper, '创建').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards', expect.objectContaining({
      type: 'unbind',
      usage_type: 'unbind',
      time_value: 0,
      points_value: 0,
      unbind_quota: 3
    }))
  })

  it('uses Web Crypto to suggest a single-card code', async () => {
    setupStores('admin', 'app-1')
    const getRandomValues = vi.spyOn(globalThis.crypto, 'getRandomValues')
    const wrapper = await mountCardList()
    getRandomValues.mockClear()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()
    manageActionButtonByText('新建').click()
    await flushPromises()

    const code = wrapper.get<HTMLInputElement>('input[placeholder="请输入卡密码"]').element.value
    expect(getRandomValues).toHaveBeenCalled()
    expect(code).toMatch(/^HEXLM-(?:[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{4}-){2}[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{4}$/)
  })

  it('batch generates cards from admin endpoint', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountCardList()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()
    manageActionButtonByText('批建').click()
    await flushPromises()
    expect(wrapper.get('[data-testid="card-batch-generate-dialog"]').classes()).toEqual(expect.arrayContaining([
      'sm:max-w-[680px]',
      'sm:p-6'
    ]))
    expect(wrapper.get('#license-card-generate-type-trigger').attributes('aria-labelledby')).toBe('license-card-generate-type-label')
    expect(wrapper.get('#license-card-generate-usage-type-trigger').attributes('aria-labelledby')).toBe('license-card-generate-usage-type-label')
    await exactButtonByText(wrapper, '生成').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/generate', {
      app_id: 'app-1',
      type: '月卡',
      usage_type: 'login',
      count: 10,
      time_value: 43200,
      points_value: 0,
      prefix: 'HEXLM',
      expires_at: expect.any(String)
    })
    expect(toast.success).toHaveBeenCalledWith('成功生成 10 张卡密')
    expect(mockedApiGet).toHaveBeenCalledTimes(2)
  })

  it('batch generates unbind cards with a stable positive-quota field', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountCardList()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()
    manageActionButtonByText('批建').click()
    await flushPromises()

    const scrollArea = wrapper.get('[data-testid="card-batch-generate-scroll-area"]').element
    selectById(wrapper, 'license-card-generate-usage-type').vm.$emit('update:modelValue', 'unbind')
    await nextTick()

    expect(wrapper.text()).toContain('换绑卡')
    expect(wrapper.get('label[for="license-card-generate-unbind-quota"]').text()).toContain('换绑次数')
    await wrapper.get<HTMLInputElement>('#license-card-generate-unbind-quota').setValue('5')
    expect(wrapper.get('[data-testid="card-batch-generate-scroll-area"]').element).toBe(scrollArea)

    await exactButtonByText(wrapper, '生成').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/generate', expect.objectContaining({
      type: 'unbind',
      usage_type: 'unbind',
      time_value: 0,
      points_value: 0,
      unbind_quota: 5
    }))
  })

  it('runs batch disable action for selected cards', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountCardList()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()
    const rail = manageActionRail()
    const transition = manageActionRailTransition()
    expect(transition.classList.contains('manage-rail-transition-host')).toBe(true)
    expect(transition.classList.contains('manage-rail-slide')).toBe(true)
    expect(transition.classList.contains('z-page-action')).toBe(true)
    expect(transition.classList.contains('sm:hidden')).toBe(false)
    expect(wrapper.find('[data-testid="card-manage-action-rail"]').exists()).toBe(false)
    for (const cardClass of ['rounded-lg', 'border', 'bg-background/95', 'p-2', 'shadow-lg', 'backdrop-blur']) {
      expect(rail.classList.contains(cardClass)).toBe(false)
    }
    const railButtons = Array.from(rail.querySelectorAll('button'))
    expect(railButtons.map(button => button.textContent?.trim()))
      .toEqual(['全选', '新建', '批建', '过期', '禁用', '删除'])
    expect(rail.querySelectorAll('.manage-action-button-shell--peek')).toHaveLength(6)
    expect(rail.querySelectorAll('.manage-action-button-label')).toHaveLength(6)
    expect(rail.querySelectorAll('[data-testid="card-manage-action-separator"]')).toHaveLength(2)
    const footerText = document.querySelector('#page-footer-actions')?.textContent || ''
    expect(footerText).not.toContain('新建')
    expect(footerText).not.toContain('禁用')
    manageActionButtonByText('全选').click()
    await flushPromises()
    manageActionButtonByText('禁用').click()
    await flushPromises()
    expect(wrapper.get('[data-testid="card-batch-confirm-dialog"]').classes()).toEqual(expect.arrayContaining([
      'sm:max-w-[560px]',
      'sm:p-6'
    ]))
    expect(wrapper.get('[data-testid="card-batch-confirm-panel"]').classes()).toEqual(expect.arrayContaining([
      'sm:bg-transparent',
      'sm:px-0'
    ]))
    expect(wrapper.get('[data-testid="card-batch-confirm-panel"]').classes()).not.toContain('sm:border-t')
    expect(wrapper.get('[data-testid="card-batch-confirm-actions"]').classes()).toEqual(expect.arrayContaining([
      'sm:ml-auto',
      'sm:shrink-0'
    ]))
    await exactButtonByText(wrapper, '确认禁用').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/batch', {
      action: 'disable',
      card_ids: ['card-1', 'card-2']
    })
    expect(toast.disabled).toHaveBeenCalledWith('已禁用 2 张卡密')
  })

  it('runs single card status actions from the row icon buttons', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountCardList()

    await wrapper.get('[data-testid="card-toggle-status-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/batch', {
      action: 'disable',
      card_ids: ['card-1']
    })
    expect(toast.disabled).toHaveBeenCalledWith('已禁用 1 张卡密')
  })

  it('does not offer a status action for recharged cards', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountCardList()

    const rows = wrapper.findAll('[data-testid="license-card-row"]')
    expect(rows[1]!.find('[data-testid="card-toggle-status-button"]').exists()).toBe(false)
  })

  it('opens card detail from the row icon buttons', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountCardList()

    await wrapper.get('[data-testid="card-view-detail-button"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('卡密详情')
    expect(wrapper.text()).toContain('HEXLM-AAAA-BBBB-CCCC')
    expect(wrapper.get('[data-testid="card-detail-type-value"]').text()).toBe('时卡')
    expect(wrapper.text()).toContain('登录卡')
    expect(wrapper.text()).toContain('未使用')
    expect(wrapper.text()).toContain('有效期')
    expect(wrapper.get('[data-testid="card-detail-description"]').classes()).toContain('max-sm:hidden')
    expect(wrapper.get('[data-testid="card-detail-code-row"]').classes()).toEqual(expect.arrayContaining([
      'flex', 'items-baseline', 'justify-between', 'sm:flex', 'sm:items-center', 'sm:justify-between', 'sm:py-1.5'
    ]))
    expect(wrapper.get('[data-testid="card-detail-target-row"]').classes()).toEqual(expect.arrayContaining([
      'flex', 'items-baseline', 'justify-between', 'sm:flex', 'sm:items-center', 'sm:justify-between', 'sm:py-1'
    ]))
    expect(wrapper.get('[data-testid="card-detail-scroll-area"]').classes()).toEqual(expect.arrayContaining([
      'min-h-0',
      'max-sm:overflow-y-auto'
    ]))
    expect(wrapper.get('[data-testid="card-detail-content"]').classes()).toEqual(expect.arrayContaining([
      'sm:max-w-[640px]',
      'sm:px-5',
      'sm:py-5',
      'sm:gap-0',
      'max-sm:grid-rows-[auto_minmax(0,1fr)_auto]'
    ]))
    expect(wrapper.get('[data-testid="card-detail-mode-transition"]').classes()).toEqual(expect.arrayContaining([
      'space-y-3', 'sm:space-y-0'
    ]))
    expect(wrapper.get('[data-testid="card-detail-summary-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'max-sm:gap-2',
      'sm:grid-cols-3',
      'sm:border-b'
    ]))
    const detailSummaryItems = wrapper.findAll('[data-testid="card-detail-summary-item"]')
    expect(detailSummaryItems).toHaveLength(6)
    detailSummaryItems.forEach(item => {
      expect(item.classes()).toEqual(expect.arrayContaining([
        'flex', 'items-center', 'justify-between', 'sm:flex', 'sm:justify-between'
      ]))
    })
    expect(wrapper.get('[data-testid="card-detail-footer"]').classes()).toContain('shrink-0')
    expect(wrapper.get('[data-testid="card-detail-code-row"]').classes()).toEqual(expect.arrayContaining([
      'sm:rounded-none', 'sm:border-x-0', 'sm:border-t-0', 'sm:bg-transparent'
    ]))
    detailSummaryItems.forEach(item => {
      expect(item.classes()).toEqual(expect.arrayContaining([
        'sm:rounded-none', 'sm:border-0', 'sm:bg-transparent', 'sm:px-3', 'sm:py-2'
      ]))
    })
    expect(wrapper.get('[data-testid="card-detail-target-row"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-t-0', 'sm:py-1'
    ]))
    expect(wrapper.get('[data-testid="card-detail-footer"]').classes()).toContain('sm:pt-3')
  })

  it('edits an unused card from the detail dialog', async () => {
    setupStores('admin', 'app-1')
    mockedApiPut.mockResolvedValueOnce({
      data: {
        card: {
          ...cards[0],
          code: 'HEXLM-ZZZZ-BBBB-CCCC',
          points_value: 25,
          remark: 'edited card'
        }
      }
    })
    const wrapper = await mountCardList()

    await wrapper.get('[data-testid="card-view-detail-button"]').trigger('click')
    await flushPromises()
    await exactButtonByText(wrapper, '编辑').trigger('click')
    await flushPromises()

    const contentTransition = wrapper.find('[data-testid="card-detail-mode-transition"]')
    expect(contentTransition.exists()).toBe(true)
    expect(contentTransition.classes()).toContain('detail-mode-transition')
    expect(contentTransition.classes()).toContain('detail-mode-fade')
    expect(wrapper.get('[data-testid="card-detail-edit-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-1',
      'sm:grid-cols-3',
      'sm:gap-x-4',
      'sm:gap-y-3'
    ]))
    expect(wrapper.get('[data-testid="card-detail-mode-transition"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-0',
      'sm:py-0'
    ]))
    expect(wrapper.get('#license-card-detail-usage-type-trigger').attributes('aria-labelledby')).toBe('license-card-detail-usage-type-label')
    expect(wrapper.get('[data-testid="card-detail-description"]').text()).toContain('编辑当前卡密的权益和有效期')
    const footerTransition = wrapper.find('[data-testid="card-detail-footer-transition"]')
    expect(footerTransition.exists()).toBe(true)
    expect(footerTransition.classes()).toContain('detail-footer-transition')
    expect(footerTransition.classes()).toContain('detail-mode-fade')
    expect(footerTransition.classes()).toContain('flex-row-reverse')
    expect(footerTransition.classes()).not.toContain('flex-col-reverse')

    await wrapper.get<HTMLInputElement>('input[placeholder="请输入卡密码"]').setValue('HEXLM-ZZZZ-BBBB-CCCC')
    await wrapper.get<HTMLInputElement>('input[placeholder="0 点"]').setValue('25')
    await wrapper.get<HTMLTextAreaElement>('textarea[placeholder="备注"]').setValue('edited card')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/license/cards/card-1', {
      code: 'HEXLM-ZZZZ-BBBB-CCCC',
      type: 'time',
      usage_type: 'login',
      time_value: 43200,
      points_value: 25,
      is_permanent: false,
      is_unlimited_points: false,
      unbind_quota: 0,
      expires_at: '2026-02-01',
      remark: 'edited card'
    })
    expect(toast.success).toHaveBeenCalledWith('卡密信息已更新')
    expect(wrapper.text()).toContain('HEXLM-ZZZZ-BBBB-CCCC')
    expect(wrapper.text()).toContain('25 点')
  })

  it('edits an unused card into a positive-quota unbind card without replacing the scroll area', async () => {
    setupStores('admin', 'app-1')
    mockedApiPut.mockResolvedValueOnce({ data: {} })
    const wrapper = await mountCardList()

    await wrapper.get('[data-testid="card-view-detail-button"]').trigger('click')
    await flushPromises()
    await exactButtonByText(wrapper, '编辑').trigger('click')
    await flushPromises()

    const scrollArea = wrapper.get('[data-testid="card-detail-scroll-area"]').element
    selectById(wrapper, 'license-card-detail-usage-type').vm.$emit('update:modelValue', 'unbind')
    await nextTick()

    expect(wrapper.text()).toContain('换绑卡')
    expect(wrapper.get('label[for="license-card-detail-unbind-quota"]').text()).toContain('换绑次数')
    await wrapper.get<HTMLInputElement>('#license-card-detail-unbind-quota').setValue('4')
    expect(wrapper.get('[data-testid="card-detail-scroll-area"]').element).toBe(scrollArea)

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/license/cards/card-1', expect.objectContaining({
      type: 'unbind',
      usage_type: 'unbind',
      time_value: 0,
      points_value: 0,
      is_permanent: false,
      is_unlimited_points: false,
      unbind_quota: 4
    }))
  })

  it('canonicalizes both directions when switching detail usage type', async () => {
    setupStores('admin', 'app-1')
    mockedApiPut.mockResolvedValue({ data: {} })
    const wrapper = await mountCardList()

    await wrapper.get('[data-testid="card-view-detail-button"]').trigger('click')
    await flushPromises()
    await exactButtonByText(wrapper, '编辑').trigger('click')
    await flushPromises()

    selectById(wrapper, 'license-card-detail-usage-type').vm.$emit('update:modelValue', 'unbind')
    await nextTick()
    await wrapper.get<HTMLInputElement>('#license-card-detail-unbind-quota').setValue('2')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenLastCalledWith('/license/cards/card-1', expect.objectContaining({
      type: 'unbind',
      usage_type: 'unbind',
      time_value: 0,
      points_value: 0,
      is_permanent: false,
      is_unlimited_points: false,
      unbind_quota: 2
    }))

    await exactButtonByText(wrapper, '编辑').trigger('click')
    await flushPromises()
    selectById(wrapper, 'license-card-detail-usage-type').vm.$emit('update:modelValue', 'recharge')
    await nextTick()
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenLastCalledWith('/license/cards/card-1', expect.objectContaining({
      usage_type: 'recharge',
      type: expect.not.stringMatching(/^unbind$/),
      is_permanent: false,
      is_unlimited_points: false,
      unbind_quota: 0
    }))
  })

  it('keeps card deletion in manage mode instead of row icon actions', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountCardList()

    expect(wrapper.find('[data-testid="card-delete-button"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-testid="card-view-detail-button"]').length).toBeGreaterThan(0)
    expect(wrapper.findAll('[data-testid="card-toggle-status-button"]').length).toBeGreaterThan(0)

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()

    expect(manageActionButtonByText('删除').textContent?.trim()).toBe('删除')
    expect(wrapper.find('[data-testid="card-delete-button"]').exists()).toBe(false)
  })

  it('exports cards through backend export endpoint', async () => {
    setupStores('admin', 'app-1')
    Object.defineProperty(URL, 'createObjectURL', {
      configurable: true,
      value: vi.fn(() => 'blob:cards')
    })
    Object.defineProperty(URL, 'revokeObjectURL', {
      configurable: true,
      value: vi.fn()
    })
    const createObjectURL = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:cards')
    const revokeObjectURL = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined)
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/license/cards/export') {
        return Promise.resolve({ data: { codes: ['HEXLM-AAAA-BBBB-CCCC', 'HEXLM-DDDD-EEEE-FFFF'] } })
      }
      return Promise.resolve({ data: { items: cards, total: cards.length } })
    })
    const wrapper = await mountCardList()

    headerButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/license/cards/export', {
      params: {
        app_id: 'app-1'
      }
    })
    expect(createObjectURL).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:cards')
    expect(toast.success).toHaveBeenCalledWith('已导出 2 条卡密数据')
    expect(wrapper.text()).toContain('HEXLM-AAAA-BBBB-CCCC')
  })

  it('shows export error when backend export fails', async () => {
    setupStores('admin', 'app-1')
    const createObjectURL = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:cards')
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/license/cards/export') {
        return Promise.reject({ response: { data: { message: '卡密导出失败' } } })
      }
      return Promise.resolve({ data: { items: cards, total: cards.length } })
    })
    await mountCardList()

    headerButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/license/cards/export', {
      params: {
        app_id: 'app-1'
      }
    })
    expect(toast.error).toHaveBeenCalledWith('卡密导出失败')
    expect(createObjectURL).not.toHaveBeenCalled()
  })

  it('keeps cached cards and shows stale alert when refresh fails', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountCardList()
    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '刷新卡密失败' } } })

    headerButtonByText('刷新').click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的卡密列表')
    expect(wrapper.text()).toContain('HEXLM-AAAA-BBBB-CCCC')
    expect(toast.error).toHaveBeenCalledWith('刷新卡密失败')
  })
})
