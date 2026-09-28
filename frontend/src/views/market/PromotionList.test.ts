/******************************************************************************
 *  File: frontend/src/views/market/PromotionList.test.ts
 *  Description: Frontend module for PromotionList test, with helpers and types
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
import { nextTick, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setListViewport } from '@/test/listViewport'
import PromotionList from './PromotionList.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  enabled: vi.fn(),
  paused: vi.fn(),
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

vi.mock('@vueuse/core', async importOriginal => {
  const actual = await importOriginal<typeof import('@vueuse/core')>()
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
  DialogFooter: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuCheckboxItem: {
    props: ['modelValue'],
    emits: ['update:modelValue', 'select'],
    template: '<button type="button" :data-checked="modelValue"><slot /></button>'
  },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<button type="button"><slot /></button>' },
  DropdownMenuTrigger: { template: '<div><slot /></div>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<div><slot /></div>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const mockedApiDelete = vi.mocked(api.delete)

const promotions = [
  {
    channel_id: 'promo-1',
    app_id: 'app-1',
    name: '春季限时折扣',
    description: '商城商品八折活动',
    banner: '',
    type: 'discount',
    discount_type: 'percent',
    discount_value: 20,
    gift_time: 0,
    gift_points: 0,
    min_purchase: 100,
    max_usage_total: 500,
    max_usage_user: 1,
    apply_to_products: 'all',
    apply_to_users: 'all',
    start_at: '2026-05-01T00:00:00Z',
    end_at: '2026-05-31T00:00:00Z',
    status: 'active',
    usage_count: 1280,
    total_saving: 15600,
    created_at: '2026-05-01T00:00:00Z',
    updated_at: '2026-05-01T00:00:00Z',
    user_id: 'admin-1'
  },
  {
    channel_id: 'promo-2',
    app_id: 'app-1',
    name: '新人优惠券',
    description: '新用户满减券',
    banner: '',
    type: 'coupon',
    discount_type: 'fixed',
    discount_value: 10,
    gift_time: 0,
    gift_points: 0,
    min_purchase: 50,
    max_usage_total: 200,
    max_usage_user: 1,
    apply_to_products: 'all',
    apply_to_users: 'new',
    start_at: '2026-06-01T00:00:00Z',
    end_at: '2026-06-30T00:00:00Z',
    status: 'draft',
    usage_count: 12,
    total_saving: 120,
    created_at: '2026-05-18T00:00:00Z',
    updated_at: '2026-05-18T00:00:00Z',
    user_id: 'admin-1'
  }
]

function setupCurrentApp(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function mockPromotionResponses(items = promotions) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'promotions') {
      return Promise.resolve({ data: { items: items.map(item => ({ ...item })) } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

async function mountPromotionList() {
  const wrapper = mount(PromotionList, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#promotion-search')
}

type TextButtonContainer = Pick<ReturnType<typeof mount>, 'findAll'>

function buttonByText(wrapper: TextButtonContainer, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
  if (!button) throw new Error(`Button not found: ${text}`)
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

function promotionCard(wrapper: ReturnType<typeof mount>, text: string) {
  const card = wrapper.findAll('div')
    .filter(item => item.text().includes(text) && item.text().includes('使用次数'))
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!card) throw new Error(`Promotion card not found: ${text}`)
  return card
}

function dialogInputs(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('input').filter(input => input.attributes('id') !== 'promotion-search')
}

describe('PromotionList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="app-filter-actions"></div><div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockPromotionResponses()
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('skips promotion requests without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountPromotionList()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalledWith('promotions', expect.anything())
    expect(wrapper.text()).toContain('暂无优惠活动，请先创建应用')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
  })

  it('shows promotion disabled and loading states', async () => {
    setupCurrentApp()
    moduleDisabled.value = true
    const wrapper = await mountPromotionList()

    expect(wrapper.text()).toContain('优惠活动已禁用')
    expect(wrapper.text()).toContain('当前应用的优惠活动功能未启用')

    await buttonByText(wrapper, '前往配置').trigger('click')
    expect(goToAppConfig).toHaveBeenCalled()

    moduleDisabled.value = false
    moduleLoading.value = true
    const loadingWrapper = await mountPromotionList()
    expect(loadingWrapper.find('.animate-spin').exists()).toBe(true)
  })

  it('loads promotions with current app', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()

    expect(wrapper.get('[data-testid="promotion-list-page"]').classes()).toEqual(expect.arrayContaining(['overflow-hidden', 'p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="promotion-list-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      '-mx-3',
      'overflow-y-auto',
      'px-3',
      'md:-mx-4',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="promotion-list-content"]').classes()).toContain('space-y-3')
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
    expect(wrapper.get('[data-testid="promotion-status-filter-select"]').classes()).toEqual(expect.arrayContaining([
      'w-24',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('label[for="promotion-status-filter"]').text()).toContain('筛选活动状态')
    expect(wrapper.get('[data-testid="promotion-status-filter-select"]').attributes('id')).toBe('promotion-status-filter-trigger')
    expect(wrapper.get('[data-testid="promotion-status-filter-select"]').attributes('aria-labelledby')).toBe('promotion-status-filter-label')
    expect(wrapper.get('[data-testid="promotion-status-filter-chip-draft"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="promotion-status-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="promotion-status-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    expect(mockedApiGet).toHaveBeenCalledWith('promotions', {
      params: { app_id: 'app-1' }
    })
    expect(wrapper.text()).toContain('春季限时折扣')
    expect(wrapper.text()).toContain('限时折扣')
    expect(wrapper.text()).toContain('进行中')
    expect(wrapper.text()).toContain('商城商品八折活动')
    expect(wrapper.text()).toContain('2026-05-01 ~ 2026-05-31')
    expect(wrapper.text()).toContain('满¥100减20%')
    expect(wrapper.text()).toContain('1,280')
    expect(wrapper.text()).toContain('¥1.6万')
    expect(wrapper.text()).toContain('500')
    expect(wrapper.text()).toContain('新人优惠券')
    expect(wrapper.text()).toContain('优惠券')
    expect(wrapper.text()).toContain('草稿')
    const desktopCards = wrapper.findAll('[data-testid="promotion-desktop-card"]')
    expect(desktopCards.length).toBeGreaterThan(1)
    const firstDesktopCard = desktopCards[0]!
    expect(firstDesktopCard.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:grid', 'sm:rounded-lg', 'sm:py-0']))
    expect(firstDesktopCard.get('[data-testid="promotion-desktop-primary"]').classes()).toEqual(expect.arrayContaining(['min-w-0', 'px-3']))
    expect(firstDesktopCard.get('[data-testid="promotion-desktop-actions"]').classes()).toEqual(expect.arrayContaining(['shrink-0', 'border-l']))
    const desktopColumns = Array.from(firstDesktopCard.element.children)
    const scopeColumn = firstDesktopCard.get('[data-testid="promotion-desktop-scope"]')
    const typeColumn = firstDesktopCard.get('[data-testid="promotion-desktop-type"]')
    const ruleColumn = firstDesktopCard.get('[data-testid="promotion-desktop-rule"]')
    expect(scopeColumn.text()).toContain('全场狂欢')
    expect(scopeColumn.get('span').classes()).toContain('text-[#c21f30]')
    expect(scopeColumn.classes()).toContain('self-stretch')
    expect(typeColumn.text()).toContain('限时折扣')
    expect(desktopColumns.indexOf(scopeColumn.element)).toBeLessThan(desktopColumns.indexOf(typeColumn.element))
    expect(desktopColumns.indexOf(typeColumn.element)).toBeLessThan(desktopColumns.indexOf(ruleColumn.element))
    expect(firstDesktopCard.find('[data-testid="promotion-desktop-details"]').exists()).toBe(false)
    await firstDesktopCard.trigger('click')
    expect(firstDesktopCard.get('[data-testid="promotion-desktop-details"]').text()).toContain('总次数')
    const minPurchase = firstDesktopCard.get('[data-testid="promotion-desktop-min-purchase"]')
    expect(minPurchase.text()).toContain('最低消费')
    expect(minPurchase.classes()).toContain('col-span-2')
    const promotionProducts = firstDesktopCard.get('[data-testid="promotion-desktop-products"]')
    expect(promotionProducts.text()).toContain('全部商品')
    expect(promotionProducts.classes()).toContain('col-span-3')
    const cards = wrapper.findAll('[data-testid="promotion-mobile-card"]')
    expect(cards.length).toBeGreaterThan(1)
    const firstCard = cards[0]!
    expect(firstCard.get('[data-testid="promotion-mobile-summary"]').text()).toContain('使用次数')
    expect(firstCard.get('[data-testid="promotion-mobile-summary"]').text()).toContain('优惠金额')
    expect(firstCard.find('[data-testid="promotion-mobile-details"]').exists()).toBe(false)

    await firstCard.trigger('click')
    expect(firstCard.get('[data-testid="promotion-mobile-details"]').text()).toContain('总次数')
    const secondCard = cards[1]!
    await secondCard.trigger('click')
    expect(firstCard.find('[data-testid="promotion-mobile-details"]').exists()).toBe(false)
    expect(secondCard.find('[data-testid="promotion-mobile-details"]').exists()).toBe(true)
    expect(firstCard.get('[data-testid="promotion-mobile-actions"]').classes()).toContain('shrink-0')
  })

  it('labels product-scoped promotions separately from full-scope promotions', async () => {
    setupCurrentApp()
    mockPromotionResponses([
      { ...promotions[0]!, apply_to_products: '["product-1"]' },
      promotions[1]!
    ])

    const wrapper = await mountPromotionList()
    const partialScope = wrapper.findAll('[data-testid="promotion-desktop-scope"]')
      .find(scope => scope.text().includes('部分商品'))

    expect(partialScope).toBeDefined()
    expect(partialScope?.get('span').classes()).toContain('text-[#ed5126]')
  })

  it('shows selected product names in expanded promotion details', async () => {
    setupCurrentApp()
    const partialPromotion = { ...promotions[0]!, apply_to_products: '["product-1", "product-2"]' }
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'promotions') {
        return Promise.resolve({ data: { items: [partialPromotion] } })
      }
      if (url === '/market/products') {
        return Promise.resolve({
          data: {
            total: 2,
            items: [
              { id: 'product-1', name: '月卡套餐示例' },
              { id: 'product-2', name: '点数包示例' }
            ]
          }
        })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountPromotionList()
    const card = wrapper.get('[data-testid="promotion-desktop-card"]')
    await card.trigger('click')
    await flushPromises()

    expect(card.get('[data-testid="promotion-desktop-products"]').text()).toContain('月卡套餐示例#点数包示例')
  })

  it('loads product options for partial-scope promotion selection', async () => {
    setupCurrentApp()
    const partialPromotion = { ...promotions[0]!, apply_to_products: '["product-1"]' }
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'promotions') {
        return Promise.resolve({ data: { items: [partialPromotion] } })
      }
      if (url === '/market/products') {
        return Promise.resolve({
          data: {
            total: 2,
            items: [
              { id: 'product-1', name: '月卡套餐' },
              { id: 'product-2', name: '点数包' }
            ]
          }
        })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountPromotionList()
    await buttonByText(promotionCard(wrapper, '春季限时折扣'), '编辑').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/products', { params: { app_id: 'app-1', page_size: 100 } })
    expect(wrapper.get('[data-testid="market-promotion-edit-usage-fields"]').classes()).toContain('sm:grid-cols-3')
    expect(wrapper.get('#market-promotion-selected-products').text()).toContain('月卡套餐')
    expect(wrapper.get('[data-testid="market-promotion-selected-products-menu"]').classes()).toContain('w-[--reka-dropdown-menu-trigger-width]')
    expect(wrapper.findAll('[data-checked="true"]')).toHaveLength(1)
    expect(wrapper.text()).toContain('点数包')
  })

  it('aligns the desktop promotion amount divider to the search and filter midpoint', async () => {
    setupCurrentApp()
    setListViewport(true)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 123, width: 291, height: 32 }),
        'promotion-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 }),
        'promotion-desktop-card': DOMRect.fromRect({ x: 80, y: 190, width: 1168, height: 56 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountPromotionList()
    await flushPromises()

    expect(wrapper.get('[data-testid="promotion-desktop-card"]').attributes('style')).toContain(
      'grid-template-columns: 312px 80px 72px 150px 190px 84px 104px 76px 100px;'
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
        'promotion-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 }),
        'promotion-desktop-card': DOMRect.fromRect({ x: 80, y: 190, width: 1168, height: 56 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountPromotionList()
    expect(wrapper.get('[data-testid="promotion-desktop-card"]').attributes('style')).toBeUndefined()

    wideViewport = true
    wideViewportListeners.forEach(listener => listener({ matches: true, media: '(min-width: 1280px)' } as MediaQueryListEvent))
    await nextTick()
    await flushPromises()

    expect(wrapper.get('[data-testid="promotion-desktop-card"]').attributes('style')).toContain(
      'grid-template-columns: 312px 80px 72px 150px 190px 84px 104px 76px 100px;'
    )
  })

  it('places an icon-only create action after the app selector on mobile', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()

    const desktopCreateButton = document.querySelector<HTMLButtonElement>('#page-header-actions [data-testid="promotion-desktop-create-button"]')
    expect(desktopCreateButton).not.toBeNull()
    expect(desktopCreateButton?.classList.contains('hidden')).toBe(true)
    expect(desktopCreateButton?.classList.contains('sm:inline-flex')).toBe(true)

    const mobileCreateButton = filterActionButtonByLabel('创建')
    expect(mobileCreateButton.closest('#app-filter-actions')).not.toBeNull()
    expect(mobileCreateButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileCreateButton.textContent?.trim()).toBe('')

    mobileCreateButton.click()
    await flushPromises()

    expect(wrapper.text()).not.toContain('配置优惠活动的基本信息和优惠规则')
  })

  it('keeps promotion create actions when the filtered result is empty', async () => {
    setupCurrentApp()
    mockPromotionResponses([])
    const wrapper = await mountPromotionList()

    expect(document.querySelector('#page-header-actions [data-testid="promotion-desktop-create-button"]')).not.toBeNull()
    expect(document.querySelector('#app-filter-actions [data-testid="promotion-mobile-create-button"]')).not.toBeNull()
    expect(wrapper.findComponent(ListEmptyState).findAll('button')).toHaveLength(0)
  })

  it('filters by keyword and status', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('春季')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('promotions', {
      params: {
        app_id: 'app-1',
        keyword: '春季'
      }
    })

    mockedApiGet.mockClear()
    await wrapper.get('[data-testid="promotion-status-filter-chip-draft"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('promotions', {
      params: {
        app_id: 'app-1',
        status: 'draft',
        keyword: '春季'
      }
    })
  })

  it('refreshes promotions successfully', async () => {
    setupCurrentApp()
    await mountPromotionList()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(toast.success).toHaveBeenCalledWith('优惠活动已刷新')
  })

  it('validates and creates a promotion', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()

    teleportedButtonByText('创建').click()
    await flushPromises()

    await exactButtonByText(wrapper, '保存').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('请输入活动名称')

    await wrapper.get('#market-promotion-name').setValue('夏日活动')
    await wrapper.get('#market-promotion-max-usage-total').setValue('300')
    await wrapper.get('#market-promotion-max-usage-user').setValue('2')
    await wrapper.get('#market-promotion-discount-value').setValue('30')
    await wrapper.get('#market-promotion-discount-min-purchase').setValue('50')

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('promotions', expect.objectContaining({
      app_id: 'app-1',
      name: '夏日活动',
      type: 'discount',
      discount_type: 'percent',
      discount_value: 30,
      min_purchase: 50,
      max_usage_total: 300,
      max_usage_user: 2,
      status: 'draft'
    }))
    expect(toast.success).toHaveBeenCalledWith('活动已创建')
  })

  it('associates promotion editor controls with their labels', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()

    teleportedButtonByText('创建').click()
    await flushPromises()

    expect(wrapper.get('label[for="market-promotion-name"]').text()).toContain('活动名称')
    expect(wrapper.get('#market-promotion-name').attributes('placeholder')).toBe('输入活动名称...')
    const headerFields = wrapper.get('[data-testid="market-promotion-edit-header-fields"]')
    const productField = headerFields.get('#market-promotion-apply-products')
    const typeField = headerFields.get('#market-promotion-type')
    expect(productField.element.compareDocumentPosition(typeField.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(wrapper.get('label[for="market-promotion-type"]').text()).toContain('活动类型')
    expect(wrapper.get('label[for="market-promotion-type"]').attributes('id')).toBe('market-promotion-type-label')
    expect(wrapper.get('#market-promotion-type').attributes('id')).toBe('market-promotion-type')
    expect(wrapper.get('#market-promotion-type-trigger').attributes('aria-labelledby')).toBe('market-promotion-type-label')
    expect(wrapper.get('label[for="market-promotion-apply-products"]').text()).toContain('活动商品')
    expect(wrapper.get('#market-promotion-apply-products-trigger').attributes('aria-labelledby')).toBe('market-promotion-apply-products-label')
    expect(wrapper.get('label[for="market-promotion-discount-type"]').attributes('id')).toBe('market-promotion-discount-type-label')
    expect(wrapper.get('#market-promotion-discount-type-trigger').attributes('aria-labelledby')).toBe('market-promotion-discount-type-label')
    expect(wrapper.get('label[for="market-promotion-start-at"]').text()).toContain('开始时间')
    expect(wrapper.get('#market-promotion-start-at').attributes('type')).toBe('date')
    const discountType = wrapper.get('#market-promotion-discount-type')
    const startAt = wrapper.get('#market-promotion-start-at')
    expect(discountType.element.compareDocumentPosition(startAt.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(wrapper.get('label[for="market-promotion-discount-min-purchase"]').text()).toContain('最低消费')
    expect(wrapper.get('#market-promotion-discount-min-purchase').element.tagName).toBe('INPUT')
    expect(wrapper.get('label[for="market-promotion-description"]').classes()).toContain('sr-only')
    expect(wrapper.get('#market-promotion-description').element.tagName).toBe('TEXTAREA')
  })

  it('generates fixed-format coupon codes and copies them', async () => {
    setupCurrentApp()
    const getRandomValues = vi.spyOn(globalThis.crypto, 'getRandomValues')
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText }
    })
    const wrapper = await mountPromotionList()

    await buttonByText(promotionCard(wrapper, '新人优惠券'), '编辑').trigger('click')
    await flushPromises()

    const codeInput = wrapper.get<HTMLInputElement>('#market-promotion-code')
    const randomizeButton = wrapper.get<HTMLButtonElement>('[data-testid="market-promotion-code-randomize"]')
    const copyButton = wrapper.get<HTMLButtonElement>('[data-testid="market-promotion-code-copy"]')
    expect(copyButton.attributes('disabled')).toBeDefined()

    await randomizeButton.trigger('click')
    const generatedCode = codeInput.element.value
    expect(generatedCode).toMatch(/^[A-Z0-9]{4}(-[A-Z0-9]{4}){2}$/)
    expect(getRandomValues).toHaveBeenCalled()
    expect(copyButton.attributes('disabled')).toBeUndefined()

    await copyButton.trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(generatedCode)
    expect(toast.success).toHaveBeenCalledWith('优惠代码已复制')
  })

  it('shows create error and keeps dialog open when promotion save fails', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()

    teleportedButtonByText('创建').click()
    await flushPromises()

    const inputs = dialogInputs(wrapper)
    await inputs[0]!.setValue('故障活动')
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '保存活动失败' } } })
    mockedApiGet.mockClear()

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('promotions', expect.objectContaining({
      app_id: 'app-1',
      name: '故障活动'
    }))
    expect(toast.error).toHaveBeenCalledWith('保存活动失败')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('创建活动')
    expect(dialogInputs(wrapper)[0]!.element.value).toBe('故障活动')
  })

  it('edits a promotion', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()

    await buttonByText(promotionCard(wrapper, '春季限时折扣'), '编辑').trigger('click')
    await flushPromises()

    const nameInput = dialogInputs(wrapper)[0]
    if (!nameInput) throw new Error('Name input not found')
    await nameInput.setValue('春季限时折扣 Pro')
    await wrapper.get('#market-promotion-start-at').setValue('2026-06-01')

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/promotions/promo-1', expect.objectContaining({
      name: '春季限时折扣 Pro',
      type: 'discount',
      start_at: '2026-06-01'
    }))
    expect(mockedApiPut.mock.calls[mockedApiPut.mock.calls.length - 1]?.[1]).not.toHaveProperty('app_id')
    expect(toast.success).toHaveBeenCalledWith('活动已更新')
  })

  it('adapts the promotion editor dialog for mobile', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()

    await buttonByText(promotionCard(wrapper, '春季限时折扣'), '编辑').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="market-promotion-edit-dialog"]').classes()).toContain('max-sm:grid-rows-[auto_minmax(0,1fr)_auto]')
    expect(wrapper.get('[data-testid="market-promotion-edit-dialog"]').classes()).toContain('sm:max-w-[580px]')
    expect(wrapper.get('[data-testid="market-promotion-edit-description"]').classes()).toContain('max-sm:hidden')
    expect(wrapper.get('[data-testid="market-promotion-edit-scroll-area"]').classes()).toEqual(expect.arrayContaining([
      'min-h-0',
      'overflow-y-auto',
      'max-sm:max-h-none'
    ]))
    expect(wrapper.get('[data-testid="market-promotion-edit-basic-fields"]').classes()).toContain('space-y-2')
    expect(wrapper.get('[data-testid="market-promotion-edit-usage-fields"]').classes()).toEqual(expect.arrayContaining(['grid-cols-1', 'sm:grid-cols-2']))
    const dateInputs = wrapper.get('[data-testid="market-promotion-edit-date-fields"]').findAll('input[type="date"]')
    const endDateInput = dateInputs[1]
    expect(endDateInput).toBeDefined()
    if (!endDateInput) throw new Error('expected promotion end date input')
    expect(endDateInput.element.parentElement?.className).not.toContain('sm:col-span-2')
    expect(wrapper.get('[data-testid="market-promotion-edit-basic-panel"]').classes()).toContain('p-3')
    expect(wrapper.get('[data-testid="market-promotion-edit-rules-panel"]').classes()).toContain('p-3')
    expect(wrapper.get('[data-testid="market-promotion-edit-description-panel"]').classes()).toContain('p-3')
    expect(wrapper.find('[data-testid="market-promotion-edit-basic-label"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="market-promotion-edit-rules-label"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="market-promotion-edit-description-label"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="market-promotion-edit-rules"]').classes()).toContain('grid-cols-2')
    expect(wrapper.get('[data-testid="market-promotion-edit-footer"]').classes()).toEqual(expect.arrayContaining([
      'shrink-0',
      'max-sm:flex-row',
      'max-sm:justify-between'
    ]))
    expect(exactButtonByText(wrapper, '保存').classes()).toContain('max-sm:order-1')
    expect(exactButtonByText(wrapper, '取消').classes()).toContain('max-sm:order-2')
  })

  it('toggles promotion status', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()

    await buttonByText(promotionCard(wrapper, '春季限时折扣'), '暂停').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/promotions/promo-1/status', { status: 'paused' })
    expect(toast.paused).toHaveBeenCalledWith('活动已暂停')
    expect(promotionCard(wrapper, '春季限时折扣').text()).toContain('已暂停')

    await buttonByText(promotionCard(wrapper, '新人优惠券'), '启动').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/promotions/promo-2/status', { status: 'active' })
    expect(toast.enabled).toHaveBeenCalledWith('活动已启动')
  })

  it('disables promotion status toggle while request is in flight', async () => {
    setupCurrentApp()
    let resolveToggle: (value: unknown) => void = () => undefined
    mockedApiPut.mockImplementationOnce(() => new Promise(resolve => {
      resolveToggle = resolve
    }))
    const wrapper = await mountPromotionList()

    const toggleButton = buttonByText(promotionCard(wrapper, '春季限时折扣'), '暂停')
    await toggleButton.trigger('click')
    await flushPromises()

    expect(toggleButton.attributes('disabled')).toBeDefined()

    resolveToggle({ data: {} })
    await flushPromises()

    expect(promotionCard(wrapper, '春季限时折扣').text()).toContain('已暂停')
  })

  it('removes promotion from the current filtered list when status update no longer matches the filter', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()

    await wrapper.get('[data-testid="promotion-status-filter-chip-active"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(wrapper.text()).toContain('春季限时折扣')

    await buttonByText(promotionCard(wrapper, '春季限时折扣'), '暂停').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/promotions/promo-1/status', { status: 'paused' })
    expect(wrapper.text()).not.toContain('春季限时折扣')
  })

  it('shows toggle error and keeps promotion status when status update fails', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '活动状态失败' } } })

    await buttonByText(promotionCard(wrapper, '春季限时折扣'), '暂停').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/promotions/promo-1/status', { status: 'paused' })
    expect(toast.error).toHaveBeenCalledWith('活动状态失败')
    expect(promotionCard(wrapper, '春季限时折扣').text()).toContain('进行中')
    expect(promotionCard(wrapper, '春季限时折扣').text()).toContain('暂停')
  })

  it('confirms promotion deletion with impact text and removes it from the visible list', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()
    mockedApiGet.mockClear()

    await buttonByText(promotionCard(wrapper, '春季限时折扣'), '删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('确认删除')
    expect(wrapper.text()).toContain('确定要对 春季限时折扣 活动执行删除操作')
    expect(wrapper.text()).toContain('删除后将无法恢复')

    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/promotions/promo-1')
    expect(toast.deleted).toHaveBeenCalledWith('活动已删除')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).not.toContain('春季限时折扣')
  })

  it('disables promotion delete confirmation while request is in flight', async () => {
    setupCurrentApp()
    let resolveDelete: (value: unknown) => void = () => undefined
    mockedApiDelete.mockImplementationOnce(() => new Promise(resolve => {
      resolveDelete = resolve
    }))
    const wrapper = await mountPromotionList()

    await buttonByText(promotionCard(wrapper, '春季限时折扣'), '删除').trigger('click')
    await flushPromises()

    const confirmButton = exactButtonByText(wrapper, '确认删除')
    await confirmButton.trigger('click')
    await flushPromises()

    expect(confirmButton.attributes('disabled')).toBeDefined()

    resolveDelete({ data: {} })
    await flushPromises()

    expect(wrapper.text()).not.toContain('春季限时折扣')
  })

  it('shows delete error and keeps promotion when deletion fails', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()
    mockedApiGet.mockClear()
    mockedApiDelete.mockRejectedValueOnce({ response: { data: { message: '活动删除失败' } } })

    await buttonByText(promotionCard(wrapper, '春季限时折扣'), '删除').trigger('click')
    await flushPromises()
    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/promotions/promo-1')
    expect(toast.error).toHaveBeenCalledWith('活动删除失败')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(promotionCard(wrapper, '春季限时折扣').text()).toContain('进行中')
    expect(promotionCard(wrapper, '春季限时折扣').text()).toContain('删除')
  })

  it('shows initial load error and stale data on refresh failure', async () => {
    setupCurrentApp()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'promotions') {
        return Promise.reject({ response: { data: { message: '活动失败' } } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountPromotionList()

    expect(wrapper.text()).toContain('优惠活动暂时不可用')
    expect(wrapper.text()).toContain('活动失败')
    expect(toast.error).toHaveBeenCalledWith('活动失败')
    wrapper.unmount()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'

    mockPromotionResponses()
    const cachedWrapper = await mountPromotionList()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'promotions') {
        return Promise.reject({ response: { data: { message: '刷新失败' } } })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(cachedWrapper.text()).toContain('当前显示的是上次成功加载的优惠活动')
    expect(cachedWrapper.text()).toContain('刷新失败')
    expect(cachedWrapper.text()).toContain('春季限时折扣')
  })

  it('reloads promotions when current app changes', async () => {
    setupCurrentApp()
    await mountPromotionList()
    mockedApiGet.mockClear()
    checkModuleStatus.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('promotions', {
      params: { app_id: 'app-2' }
    })
  })

  it('clears cached promotions when current app is cleared', async () => {
    setupCurrentApp()
    const wrapper = await mountPromotionList()
    expect(wrapper.text()).toContain('春季限时折扣')
    mockedApiGet.mockClear()
    checkModuleStatus.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp(null)
    await flushPromises()
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无优惠活动，请先创建应用')
    expect(wrapper.text()).not.toContain('春季限时折扣')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
    expect(teleportedButtonByText('刷新').hasAttribute('disabled')).toBe(true)
  })
})
