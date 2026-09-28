/******************************************************************************
 *  File: frontend/src/views/market/ProductList.test.ts
 *  Description: Frontend module for ProductList test, with helpers and types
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
import { nextTick, ref } from 'vue'
import ProductList from './ProductList.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'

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
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<button type="button"><slot /></button>' },
  DropdownMenuTrigger: { template: '<div><slot /></div>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { name: 'Select', props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<div><slot /></div>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const mockedApiDelete = vi.mocked(api.delete)

const products = [
  {
    id: 'product-1',
    app_id: 'app-1',
    name: '月卡套餐',
    type: 'time',
    price: 90,
    original_price: 120,
    time_value: 43200,
    points_value: 0,
    stock: 99,
    sold: 12,
    max_quantity_per_order: 1,
    status: 'active',
    description: '30 天使用时长',
    sort_order: 1,
    created_at: '2026-05-18T00:00:00Z',
    updated_at: '2026-05-18T00:00:00Z'
  },
  {
    id: 'product-2',
    app_id: 'app-1',
    name: '点数包',
    type: 'points',
    price: 30,
    original_price: 30,
    time_value: 0,
    points_value: 100,
    stock: 0,
    sold: 5,
    max_quantity_per_order: 2,
    status: 'inactive',
    description: '100 点额度',
    sort_order: 2,
    created_at: '2026-05-18T01:00:00Z',
    updated_at: '2026-05-18T01:00:00Z'
  }
]

function setupCurrentApp(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function setupUser(role: 'admin' | 'agent' = 'admin') {
  const userStore = useUserStore()
  userStore.setLogin('token', {
    id: 'u-1',
    username: role === 'agent' ? 'agent-user' : 'admin-user',
    role
  })
}

function mockProductResponses(items = products) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/market/products' || url === '/agent/products') {
      return Promise.resolve({ data: { items: items.map(item => ({ ...item })) } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

async function mountProductList() {
  const wrapper = mount(ProductList, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#product-search')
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

function productCard(wrapper: ReturnType<typeof mount>, text: string) {
  const card = wrapper.findAll('div')
    .filter(item => item.text().includes(text) && item.text().includes('已售'))
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!card) throw new Error(`Product card not found: ${text}`)
  return card
}

function dialogInputs(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('input').filter(input => input.attributes('id') !== 'product-search')
}

describe('ProductList', () => {
  beforeEach(() => {
    setListViewport(true)
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="app-filter-actions"></div><div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockProductResponses()
    setupUser('admin')
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('skips product requests without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountProductList()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalledWith('/market/products', expect.anything())
    expect(wrapper.text()).toContain('暂无商品，请先创建应用')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
  })

  it('shows market disabled and loading states', async () => {
    setupCurrentApp()
    moduleDisabled.value = true
    const wrapper = await mountProductList()

    expect(wrapper.text()).toContain('商城功能已禁用')
    expect(wrapper.text()).toContain('当前应用的商城功能未启用')

    await buttonByText(wrapper, '前往配置').trigger('click')
    expect(goToAppConfig).toHaveBeenCalled()

    moduleDisabled.value = false
    moduleLoading.value = true
    const loadingWrapper = await mountProductList()
    expect(loadingWrapper.find('.animate-spin').exists()).toBe(true)
  })

  it('loads admin products with current app', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    expect(wrapper.get('[data-testid="product-list-page"]').classes()).toEqual(expect.arrayContaining(['overflow-hidden', 'p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="product-list-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      '-mx-3',
      'overflow-y-auto',
      'px-3',
      'md:-mx-4',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="product-list-content"]').classes()).toContain('space-y-3')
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
    expect(wrapper.get('[data-testid="product-status-filter-select"]').classes()).toEqual(expect.arrayContaining([
      'w-24',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('label[for="product-status-filter"]').text()).toContain('筛选商品状态')
    expect(wrapper.get('[data-testid="product-status-filter-select"]').attributes('id')).toBe('product-status-filter-trigger')
    expect(wrapper.get('[data-testid="product-status-filter-select"]').attributes('aria-labelledby')).toBe('product-status-filter-label')
    expect(wrapper.get('[data-testid="product-status-filter-chip-inactive"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="product-status-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="product-status-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    expect(mockedApiGet).toHaveBeenCalledWith('/market/products', {
      params: { app_id: 'app-1' }
    })
    expect(wrapper.text()).toContain('月卡套餐')
    expect(wrapper.text()).toContain('时长卡')
    expect(wrapper.text()).toContain('¥90.00')
    expect(wrapper.text()).toContain('¥120.00')
    expect(wrapper.text()).toContain('在售')
    expect(wrapper.text()).toContain('1月')
    expect(wrapper.text()).toContain('12')
    expect(wrapper.text()).toContain('点数包')
    expect(wrapper.text()).toContain('100 点')

    const desktopRows = wrapper.findAll('[data-testid="product-desktop-row"]')
    expect(desktopRows).toHaveLength(2)
    expect(desktopRows[0]!.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:grid', 'sm:py-0']))
    expect(desktopRows[0]!.classes()).toContain('sm:grid-cols-[minmax(0,1.6fr)_72px_minmax(100px,.7fr)_minmax(120px,.8fr)_64px_72px_94px]')
    expect(desktopRows[0]!.get('[data-testid="product-desktop-type"]').classes()).toContain('border-l')
    expect(desktopRows[0]!.get('[data-testid="product-desktop-actions"]').classes()).toContain('border-l')
    expect(desktopRows[0]!.find('[data-testid="product-desktop-details"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="product-mobile-card"]').exists()).toBe(false)

    await desktopRows[0]!.trigger('click')
    expect(desktopRows[0]!.get('[data-testid="product-desktop-details"]').text()).toContain('库存')
  })

  it('aligns desktop sales and action dividers to the toolbar midpoint anchors', async () => {
    setupCurrentApp()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 123, width: 200, height: 32 }),
        'product-desktop-manage-button': DOMRect.fromRect({ x: 1180, y: 123, width: 83, height: 32 }),
        'product-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountProductList()

    expect(wrapper.get('[data-testid="product-desktop-row"]').attributes('style')).toContain(
      'grid-template-columns: 429.42px 72px 187.87px 214.71px 136px 72px 87px;'
    )
  })

  it('aligns portrait desktop action divider to the filter and manage midpoint', async () => {
    setListViewport(true, 640, 935, 1568)
    setupCurrentApp()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 18, y: 188, width: 560, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 590, y: 188, width: 220, height: 36 }),
        'product-desktop-manage-button': DOMRect.fromRect({ x: 828, y: 188, width: 88, height: 36 }),
        'product-desktop-grid-container': DOMRect.fromRect({ x: 18, y: 248, width: 899, height: 186 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountProductList()

    expect(wrapper.get('[data-testid="product-desktop-row"]').attributes('style')).toContain(
      'grid-template-columns: 254.97px 72px 111.55px 127.48px 163px 72px 98px;'
    )
  })

  it('places an icon-only add action after the app selector on mobile', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    const desktopAddButton = document.querySelector<HTMLButtonElement>('#page-header-actions [data-testid="product-desktop-add-button"]')
    expect(desktopAddButton).not.toBeNull()
    expect(desktopAddButton?.classList.contains('hidden')).toBe(true)
    expect(desktopAddButton?.classList.contains('sm:inline-flex')).toBe(true)

    const mobileAddButton = filterActionButtonByLabel('添加')
    expect(mobileAddButton.closest('#app-filter-actions')).not.toBeNull()
    expect(mobileAddButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileAddButton.textContent?.trim()).toBe('')

    mobileAddButton.click()
    await flushPromises()

    expect(wrapper.text()).toContain('配置商品的基本信息、价格和库存')

    const description = document.body.querySelector('[data-testid="market-product-edit-description"]')
    const header = document.body.querySelector('[data-testid="market-product-edit-header"]')
    expect(Array.from(description?.classList ?? [])).toContain('max-sm:hidden')
    expect(Array.from(header?.classList ?? [])).toEqual(expect.arrayContaining(['flex-row', 'items-center', 'justify-between']))
    expect(document.body.querySelector('[data-testid="market-product-edit-close"]')).not.toBeNull()
  })

  it('keeps product add actions when the filtered result is empty', async () => {
    setupCurrentApp()
    mockProductResponses([])
    const wrapper = await mountProductList()

    expect(document.querySelector('#page-header-actions [data-testid="product-desktop-add-button"]')).not.toBeNull()
    expect(document.querySelector('#app-filter-actions [data-testid="product-mobile-add-button"]')).not.toBeNull()
    expect(wrapper.findComponent(ListEmptyState).findAll('button')).toHaveLength(0)
  })

  it('uses agent endpoints and hides admin product actions for agent user', async () => {
    setupUser('agent')
    setupCurrentApp()
    const wrapper = await mountProductList()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/products', {
      params: { app_id: 'app-1' }
    })
    expect(productCard(wrapper, '月卡套餐').text()).not.toContain('编辑')
    expect(productCard(wrapper, '月卡套餐').text()).not.toContain('下架')
    expect(document.querySelector('#page-header-actions [data-testid="product-desktop-add-button"]')).toBeNull()
    expect(wrapper.find('[data-testid="product-desktop-manage-button"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="product-mobile-manage-button"]').exists()).toBe(false)
  })

  it('enters product manage mode and supports row selection and select all', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    await wrapper.get('[data-testid="product-desktop-manage-button"]').trigger('click')
    await flushPromises()

    const rows = wrapper.findAll('[data-testid="product-desktop-row"]')
    expect(document.body.querySelector('[data-testid="product-manage-action-rail"]')).not.toBeNull()
    expect(document.body.textContent).toContain('已选 0 个商品')
    expect(rows[0]!.text()).not.toContain('编辑')
    expect(rows[0]!.find('button[aria-label="上移"]').attributes('disabled')).toBeDefined()

    await rows[0]!.trigger('click')
    expect(rows[0]!.classes()).toEqual(expect.arrayContaining(['border-l-4', 'border-l-primary', 'bg-primary/5']))
    expect(document.body.textContent).toContain('已选 1 个商品')

    const selectAllButton = document.querySelector<HTMLButtonElement>('[data-testid="product-manage-action-rail"] button')
    if (!selectAllButton) throw new Error('Select all button not found')
    selectAllButton.click()
    await flushPromises()

    expect(document.body.textContent).toContain('已选 2 个商品')
    expect(rows.every(row => row.classes().includes('border-l-primary'))).toBe(true)
  })

  it('moves products up and down in manage mode and persists the full order', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()
    mockedApiPut.mockClear()

    await wrapper.get('[data-testid="product-desktop-manage-button"]').trigger('click')
    await flushPromises()

    const rows = wrapper.findAll('[data-testid="product-desktop-row"]')
    await rows[0]!.get('button[aria-label="下移"]').trigger('click')
    await flushPromises()

    const reorderedRows = wrapper.findAll('[data-testid="product-desktop-row"]')
    expect(reorderedRows[0]!.text()).toContain('点数包')
    expect(reorderedRows[1]!.text()).toContain('月卡套餐')
    expect(mockedApiPut).toHaveBeenCalledWith('/market/products/product-2', { sort_order: 0 })
    expect(mockedApiPut).toHaveBeenCalledWith('/market/products/product-1', { sort_order: 1 })
    expect(toast.success).toHaveBeenCalledWith('商品排序已保存')
  })

  it('refreshes products and retains failed selections after batch deletion', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()
    mockedApiGet.mockClear()
    mockedApiDelete.mockImplementation((url: string) => {
      if (url === '/market/products/product-2') {
        return Promise.reject({ response: { data: { message: '商品删除失败' } } })
      }
      return Promise.resolve({ data: {} })
    })
    mockedApiGet.mockResolvedValue({ data: { items: [{ ...products[1] }] } })

    await wrapper.get('[data-testid="product-desktop-manage-button"]').trigger('click')
    await flushPromises()

    const rows = wrapper.findAll('[data-testid="product-desktop-row"]')
    await rows[0]!.trigger('click')
    await rows[1]!.trigger('click')
    const deleteButton = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-testid="product-manage-action-rail"] button'))
      .find(button => button.textContent?.includes('删除'))
    if (!deleteButton) throw new Error('Batch delete button not found')
    deleteButton.click()
    await flushPromises()

    expect(wrapper.text()).toContain('确定要删除已选 2 个商品吗？')
    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/market/products/product-1')
    expect(mockedApiDelete).toHaveBeenCalledWith('/market/products/product-2')
    expect(mockedApiGet).toHaveBeenCalledWith('/market/products', { params: { app_id: 'app-1' } })
    expect(toast.deleted).toHaveBeenCalledWith('已删除 1 个商品')
    expect(toast.error).toHaveBeenCalledWith('1 个商品删除失败，列表已刷新')
    expect(document.body.textContent).toContain('已选 1 个商品')
    expect(wrapper.text()).not.toContain('月卡套餐')
    expect(wrapper.text()).toContain('点数包')
  })

  it('filters by keyword and status', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('月卡')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/products', {
      params: {
        app_id: 'app-1',
        keyword: '月卡'
      }
    })

    mockedApiGet.mockClear()
    await wrapper.get('[data-testid="product-status-filter-chip-inactive"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/products', {
      params: {
        app_id: 'app-1',
        status: 'inactive',
        keyword: '月卡'
      }
    })
  })

  it('refreshes products successfully', async () => {
    setupCurrentApp()
    await mountProductList()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(toast.success).toHaveBeenCalledWith('商品列表已刷新')
  })

  it('validates and creates a product', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    teleportedButtonByText('添加').click()
    await flushPromises()

    await exactButtonByText(wrapper, '保存').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('请输入商品名称')

    const inputs = dialogInputs(wrapper)
    await inputs[0]!.setValue('季度套餐')
    await inputs[1]!.setValue('66')
    await inputs[2]!.setValue('20')
    await inputs[3]!.setValue('88')
    await inputs[4]!.setValue('1')
    await inputs[5]!.setValue('129600')

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('market/products', expect.objectContaining({
      app_id: 'app-1',
      name: '季度套餐',
      type: 'time',
      price: 66,
      original_price: 88,
      stock: 20,
      time_value: 129600
    }))
    expect(toast.success).toHaveBeenCalledWith('商品已创建')
  })

  it('applies named time presets and saves a permanent entitlement explicitly', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    teleportedButtonByText('添加').click()
    await flushPromises()

    const timePreset = wrapper.findAllComponents({ name: 'Select' }).find(select => select.attributes('id') === 'market-product-time-preset')
    if (!timePreset) throw new Error('Time preset select not found')
    const timeInput = wrapper.get<HTMLInputElement>('#market-product-time-only-value')

    timePreset.vm.$emit('update:modelValue', 'year')
    await nextTick()
    expect(timeInput.element.value).toBe('525600')

    timePreset.vm.$emit('update:modelValue', 'permanent')
    await nextTick()
    const permanentTimeInput = wrapper.get<HTMLInputElement>('#market-product-time-only-value')
    expect(permanentTimeInput.element.value).toBe('∞')
    expect(permanentTimeInput.attributes('disabled')).toBeDefined()

    await wrapper.get<HTMLInputElement>('#market-product-name').setValue('永久授权')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('market/products', expect.objectContaining({
      name: '永久授权',
      type: 'time',
      is_permanent: true,
      time_value: 0
    }))
  })

  it('applies named points presets and saves only point benefits', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    teleportedButtonByText('添加').click()
    await flushPromises()
    await wrapper.get('[data-testid="market-product-type-points"]').trigger('click')
    await nextTick()

    const pointsPreset = wrapper.findAllComponents({ name: 'Select' }).find(select => select.attributes('id') === 'market-product-points-preset')
    if (!pointsPreset) throw new Error('Points preset select not found')
    const pointsInput = wrapper.get<HTMLInputElement>('#market-product-points-only-value')

    pointsPreset.vm.$emit('update:modelValue', '512')
    await nextTick()
    expect(pointsInput.element.value).toBe('512')

    await wrapper.get<HTMLInputElement>('#market-product-name').setValue('512点数包')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('market/products', expect.objectContaining({
      name: '512点数包',
      type: 'points',
      is_permanent: false,
      time_value: 0,
      points_value: 512
    }))
  })

  it('saves the supreme points preset as an unlimited entitlement', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    teleportedButtonByText('添加').click()
    await flushPromises()
    await wrapper.get('[data-testid="market-product-type-points"]').trigger('click')
    await nextTick()

    const pointsPreset = wrapper.findAllComponents({ name: 'Select' }).find(select => select.attributes('id') === 'market-product-points-preset')
    if (!pointsPreset) throw new Error('Points preset select not found')
    pointsPreset.vm.$emit('update:modelValue', 'supreme')
    await nextTick()
    const unlimitedPointsInput = wrapper.get<HTMLInputElement>('#market-product-points-only-value')
    expect(unlimitedPointsInput.element.value).toBe('∞')
    expect(unlimitedPointsInput.attributes('disabled')).toBeDefined()

    await wrapper.get<HTMLInputElement>('#market-product-name').setValue('无上点数权益')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('market/products', expect.objectContaining({
      name: '无上点数权益',
      type: 'points',
      is_permanent: false,
      is_unlimited_points: true,
      time_value: 0,
      points_value: 0,
    }))
  })

  it('keeps combo permanent and unlimited entitlements independent', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    teleportedButtonByText('添加').click()
    await flushPromises()
    await wrapper.get('[data-testid="market-product-type-combo"]').trigger('click')
    await nextTick()

    const comboTimePreset = wrapper.findAllComponents({ name: 'Select' }).find(select => select.attributes('id') === 'market-product-combo-time-preset')
    const comboPointsPreset = wrapper.findAllComponents({ name: 'Select' }).find(select => select.attributes('id') === 'market-product-combo-points-preset')
    if (!comboTimePreset || !comboPointsPreset) throw new Error('Combo entitlement presets not found')

    comboTimePreset.vm.$emit('update:modelValue', 'permanent')
    comboPointsPreset.vm.$emit('update:modelValue', '512')
    await nextTick()
    expect(wrapper.get<HTMLInputElement>('#market-product-combo-time-value').element.value).toBe('∞')
    expect(wrapper.get<HTMLInputElement>('#market-product-combo-points-value').element.value).toBe('512')

    await wrapper.get<HTMLInputElement>('#market-product-name').setValue('永久套餐')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('market/products', expect.objectContaining({
      type: 'combo',
      is_permanent: true,
      is_unlimited_points: false,
      time_value: 0,
      points_value: 512
    }))

    mockedApiPost.mockClear()
    teleportedButtonByText('添加').click()
    await flushPromises()
    await wrapper.get('[data-testid="market-product-type-combo"]').trigger('click')
    await nextTick()
    const secondComboPointsPreset = wrapper.findAllComponents({ name: 'Select' }).find(select => select.attributes('id') === 'market-product-combo-points-preset')
    if (!secondComboPointsPreset) throw new Error('Combo points preset not found')
    secondComboPointsPreset.vm.$emit('update:modelValue', 'supreme')
    await nextTick()
    expect(wrapper.get<HTMLInputElement>('#market-product-combo-points-value').element.value).toBe('∞')
    expect(wrapper.get<HTMLInputElement>('#market-product-combo-time-value').element.value).not.toBe('∞')
  })

  it('locks unbind products to positive unbind-only benefits without replacing the scroll area', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    teleportedButtonByText('添加').click()
    await flushPromises()

    const scrollArea = wrapper.get('[data-testid="market-product-edit-scroll-area"]').element
    expect(wrapper.get('[data-testid="market-product-edit-types"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'sm:grid-cols-4'
    ]))

    await wrapper.get('[data-testid="market-product-type-unbind"]').trigger('click')
    await nextTick()

    const usageSelect = wrapper.findAllComponents({ name: 'Select' })
      .find(select => select.attributes('id') === 'market-product-card-usage-type')
    if (!usageSelect) throw new Error('Product card usage select not found')
    expect(usageSelect.props('modelValue')).toBe('unbind')
    expect(wrapper.get('#market-product-card-usage-type-trigger').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="market-product-edit-scroll-area"]').element).toBe(scrollArea)

    await wrapper.get<HTMLInputElement>('#market-product-name').setValue('三次换绑卡')
    await wrapper.get<HTMLInputElement>('#market-product-unbind-quota').setValue('3')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('market/products', expect.objectContaining({
      name: '三次换绑卡',
      type: 'unbind',
      card_usage_type: 'unbind',
      unbind_quota: 3,
      time_value: 0,
      points_value: 0,
      is_permanent: false,
      is_unlimited_points: false
    }))
  })

  it('allows regular products to choose login or recharge usage', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    teleportedButtonByText('添加').click()
    await flushPromises()

    const usageSelect = wrapper.findAllComponents({ name: 'Select' })
      .find(select => select.attributes('id') === 'market-product-card-usage-type')
    if (!usageSelect) throw new Error('Product card usage select not found')
    usageSelect.vm.$emit('update:modelValue', 'recharge')
    await nextTick()

    await wrapper.get<HTMLInputElement>('#market-product-name').setValue('月卡充值卡')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('market/products', expect.objectContaining({
      type: 'time',
      card_usage_type: 'recharge',
      unbind_quota: 0
    }))
  })

  it('associates product editor labels with controls and keeps benefit IDs unique', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    teleportedButtonByText('添加').click()
    await flushPromises()

    expect(wrapper.get('label[for="market-product-name"]').text()).toContain('商品名称')
    expect(wrapper.get('#market-product-name').attributes('placeholder')).toBe('输入商品名称...')
    expect(wrapper.get('label[for="market-product-status"]').text()).toContain('销售状态')
    expect(wrapper.get('label[for="market-product-status"]').attributes('id')).toBe('market-product-status-label')
    expect(wrapper.get('#market-product-status').attributes('id')).toBe('market-product-status')
    expect(wrapper.get('#market-product-status-trigger').attributes('aria-labelledby')).toBe('market-product-status-label')
    expect(wrapper.get('label[for="market-product-description"]').text()).toContain('商品描述')
    expect(wrapper.get('#market-product-description').element.tagName).toBe('TEXTAREA')
    expect(wrapper.get('[data-testid="market-product-edit-basic-title"]').find('label').exists()).toBe(false)
    expect(wrapper.get('#market-product-time-preset-label').text()).toBe('时长方案')
    expect(wrapper.get('label[for="market-product-time-only-value"]').text()).toContain('时长')
    expect(wrapper.findAll('[id="market-product-time-only-value"]')).toHaveLength(1)

    const scrollArea = wrapper.get('[data-testid="market-product-edit-scroll-area"]').element
    expect(wrapper.get('[data-testid="market-product-benefit-transition"]').classes()).toEqual(expect.arrayContaining([
      'min-h-[58px]',
      'sm:min-w-0',
      'sm:col-span-1'
    ]))
    expect(wrapper.get('[data-testid="market-product-benefit-time"]').classes()).toContain('sm:w-full')

    await wrapper.get('[data-testid="market-product-type-combo"]').trigger('click')

    expect(wrapper.get('label[for="market-product-combo-time-value"]').text()).toContain('时长')
    expect(wrapper.get('label[for="market-product-combo-points-value"]').text()).toContain('点数')
    expect(wrapper.findAll('[id="market-product-combo-time-value"]')).toHaveLength(1)
    expect(wrapper.findAll('[id="market-product-combo-points-value"]')).toHaveLength(1)
    const basicFields = wrapper.get('[data-testid="market-product-basic-fields"]')
    const basicFieldElements = Array.from(basicFields.element.children)
    expect(basicFieldElements.indexOf(wrapper.get('[data-testid="market-product-combo-time-preset-field"]').element))
      .toBeLessThan(basicFieldElements.indexOf(wrapper.get('#market-product-name').element.parentElement!))
    expect(basicFieldElements.indexOf(wrapper.get('[data-testid="market-product-combo-points-preset-field"]').element))
      .toBeLessThan(basicFieldElements.indexOf(wrapper.get('#market-product-name').element.parentElement!))
    expect(wrapper.get('[data-testid="market-product-benefit-combo"]').text()).not.toContain('时长方案')
    expect(wrapper.get('[data-testid="market-product-benefit-combo"]').text()).not.toContain('点数方案')
    expect(wrapper.get('[data-testid="market-product-benefit-transition"]').classes()).toContain('sm:col-span-2')
    expect(wrapper.get('[data-testid="market-product-benefit-combo"]').classes()).toContain('sm:w-full')
    expect(wrapper.get('[data-testid="market-product-edit-scroll-area"]').element).toBe(scrollArea)
  })

  it('shows the newly created product after reloading the list', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    teleportedButtonByText('添加').click()
    await flushPromises()

    const inputs = dialogInputs(wrapper)
    await inputs[0]!.setValue('季度套餐')
    await inputs[1]!.setValue('66')
    await inputs[2]!.setValue('20')
    await inputs[3]!.setValue('88')
    await inputs[4]!.setValue('1')
    await inputs[5]!.setValue('129600')

    mockedApiPost.mockResolvedValueOnce({
      data: {
        id: 'product-3',
        app_id: 'app-1',
        name: '季度套餐'
      }
    })
    mockedApiGet.mockResolvedValueOnce({
      data: {
        items: [
          {
            id: 'product-3',
            app_id: 'app-1',
            name: '季度套餐',
            type: 'time',
            price: 66,
            original_price: 88,
            time_value: 129600,
            points_value: 0,
            stock: 20,
            sold: 0,
            max_quantity_per_order: 1,
            status: 'active',
            description: '',
            sort_order: 0,
            created_at: '2026-05-29T00:00:00Z',
            updated_at: '2026-05-29T00:00:00Z'
          },
          ...products.map(item => ({ ...item }))
        ]
      }
    })

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/products', {
      params: { app_id: 'app-1' }
    })
    expect(wrapper.text()).toContain('季度套餐')
  })

  it('shows the newly created product immediately without reloading the list', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()
    mockedApiGet.mockClear()

    teleportedButtonByText('添加').click()
    await flushPromises()

    const inputs = dialogInputs(wrapper)
    await inputs[0]!.setValue('半年套餐')
    await inputs[1]!.setValue('128')
    await inputs[2]!.setValue('12')
    await inputs[3]!.setValue('168')
    await inputs[4]!.setValue('1')
    await inputs[5]!.setValue('259200')

    mockedApiPost.mockResolvedValueOnce({
      data: {
        id: 'product-4',
        app_id: 'app-1',
        name: '半年套餐',
        type: 'time',
        price: 128,
        original_price: 168,
        time_value: 259200,
        points_value: 0,
        stock: 12,
        sold: 0,
        max_quantity_per_order: 1,
        status: 'active',
        description: '',
        sort_order: 0,
        created_at: '2026-05-29T02:00:00Z',
        updated_at: '2026-05-29T02:00:00Z'
      }
    })

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('半年套餐')
  })

  it('shows create error and keeps dialog open when product save fails', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    teleportedButtonByText('添加').click()
    await flushPromises()

    const inputs = dialogInputs(wrapper)
    await inputs[0]!.setValue('故障套餐')
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '保存商品失败' } } })
    mockedApiGet.mockClear()

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('market/products', expect.objectContaining({
      app_id: 'app-1',
      name: '故障套餐'
    }))
    expect(toast.error).toHaveBeenCalledWith('保存商品失败')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('添加商品')
    expect(dialogInputs(wrapper)[0]!.element.value).toBe('故障套餐')
    expect(exactButtonByText(wrapper, '保存').attributes('disabled')).toBeUndefined()
  })

  it('edits a product', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    await buttonByText(productCard(wrapper, '月卡套餐'), '编辑').trigger('click')
    await flushPromises()

    const nameInput = dialogInputs(wrapper)[0]
    if (!nameInput) throw new Error('Name input not found')
    await nameInput.setValue('月卡套餐 Pro')

    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/market/products/product-1', expect.objectContaining({
      id: 'product-1',
      name: '月卡套餐 Pro',
      type: 'time',
      time_value: 43200,
      points_value: 0
    }))
    expect(toast.success).toHaveBeenCalledWith('商品已更新')
  })

  it('uses a compact desktop product editor while preserving the mobile layout', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    await buttonByText(productCard(wrapper, '月卡套餐'), '编辑').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="market-product-edit-dialog"]').classes()).toContain('max-sm:grid-rows-[auto_minmax(0,1fr)_auto]')
    expect(wrapper.get('[data-testid="market-product-edit-dialog"]').classes()).toContain('sm:max-w-[680px]')
    expect(wrapper.get('[data-testid="market-product-edit-scroll-area"]').classes()).toEqual(expect.arrayContaining([
      'min-h-0',
      'overflow-y-auto',
      'max-sm:max-h-none'
    ]))
    expect(wrapper.get('[data-testid="market-product-edit-basic-section"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-0',
      'sm:bg-transparent',
      'sm:p-0'
    ]))
    expect(wrapper.get('[data-testid="market-product-edit-basic-title"]').classes()).toContain('sm:hidden')
    expect(wrapper.get('[data-testid="market-product-edit-sales-title"]').classes()).toContain('sm:hidden')
    expect(wrapper.get('[data-testid="market-product-edit-benefit-title"]').classes()).toContain('sm:hidden')
    expect(wrapper.get('[data-testid="market-product-edit-types"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'sm:grid-cols-4'
    ]))
    expect(wrapper.get('[data-testid="market-product-sales-fields"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'sm:grid-cols-4'
    ]))
    expect(wrapper.get('[data-testid="market-product-sales-fields"]').element.children).toHaveLength(4)
    expect(wrapper.find('textarea').classes()).toEqual(expect.arrayContaining([
      'sm:h-[58px]',
      'sm:min-h-[58px]'
    ]))
    expect(wrapper.get('[data-testid="market-product-benefit-time"]').classes()).toContain('max-sm:max-w-none')
    expect(wrapper.get('[data-testid="market-product-benefit-time"]').classes()).toContain('sm:w-full')
    await wrapper.get('[data-testid="market-product-type-points"]').trigger('click')
    expect(wrapper.get('#market-product-points-preset-label').text()).toBe('点数方案')
    await wrapper.get('[data-testid="market-product-type-combo"]').trigger('click')
    expect(wrapper.get('[data-testid="market-product-benefit-combo"]').classes()).toEqual(expect.arrayContaining([
      'max-sm:grid-cols-2',
      'max-sm:max-w-none',
      'sm:w-full',
      'sm:grid-cols-2',
      'sm:max-w-none'
    ]))
    expect(wrapper.get('[data-testid="market-product-edit-footer"]').classes()).toEqual(expect.arrayContaining([
      'shrink-0',
      'max-sm:flex-row',
      'max-sm:justify-between',
      'sm:hidden'
    ]))
    expect(wrapper.get('[data-testid="market-product-edit-desktop-footer"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'sm:flex',
      'sm:col-span-1'
    ]))
    expect(wrapper.get('[data-testid="market-product-edit-benefit-section"]').classes()).toEqual(expect.arrayContaining([
      'sm:grid',
      'sm:grid-cols-4',
      'sm:border-t'
    ]))
    expect(exactButtonByText(wrapper, '保存').classes()).toContain('max-sm:order-1')
    expect(exactButtonByText(wrapper, '取消').classes()).toContain('max-sm:order-2')
  })

  it('toggles product status', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    await buttonByText(productCard(wrapper, '月卡套餐'), '下架').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/market/products/product-1/status', { status: 'inactive' })
    expect(toast.disabled).toHaveBeenCalledWith('商品已下架')
    expect(productCard(wrapper, '月卡套餐').text()).toContain('下架')

    await buttonByText(productCard(wrapper, '点数包'), '上架').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/market/products/product-2/status', { status: 'active' })
    expect(toast.enabled).toHaveBeenCalledWith('商品已上架')
  })

  it('disables product status toggle while request is in flight', async () => {
    setupCurrentApp()
    let resolveToggle: (value: unknown) => void = () => undefined
    mockedApiPut.mockImplementationOnce(() => new Promise(resolve => {
      resolveToggle = resolve
    }))
    const wrapper = await mountProductList()

    const toggleButton = buttonByText(productCard(wrapper, '月卡套餐'), '下架')
    await toggleButton.trigger('click')
    await flushPromises()

    expect(toggleButton.attributes('disabled')).toBeDefined()

    resolveToggle({ data: {} })
    await flushPromises()

    expect(productCard(wrapper, '月卡套餐').text()).toContain('下架')
  })

  it('removes product from the current filtered list when status update no longer matches the filter', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()

    await wrapper.get('[data-testid="product-status-filter-chip-active"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(wrapper.text()).toContain('月卡套餐')

    await buttonByText(productCard(wrapper, '月卡套餐'), '下架').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/market/products/product-1/status', { status: 'inactive' })
    expect(wrapper.text()).not.toContain('月卡套餐')
  })

  it('shows toggle error and keeps product status when status update fails', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '状态更新失败' } } })

    await buttonByText(productCard(wrapper, '月卡套餐'), '下架').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/market/products/product-1/status', { status: 'inactive' })
    expect(toast.error).toHaveBeenCalledWith('状态更新失败')
    expect(productCard(wrapper, '月卡套餐').text()).toContain('在售')
    expect(productCard(wrapper, '月卡套餐').text()).toContain('下架')
  })

  it('deletes product after confirmation', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()
    mockedApiGet.mockClear()

    await buttonByText(productCard(wrapper, '月卡套餐'), '删除').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确认删除')
    expect(wrapper.text()).toContain('确定要对 月卡套餐 商品执行删除操作')
    expect(wrapper.text()).toContain('删除后将无法恢复')
    expect(wrapper.get('[data-testid="confirm-delete-dialog"]').classes()).toContain('sm:p-6')
    expect(wrapper.get('[data-testid="confirm-delete-warning"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-0',
      'sm:bg-transparent',
      'sm:py-0'
    ]))

    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/market/products/product-1')
    expect(toast.deleted).toHaveBeenCalledWith('商品已删除')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).not.toContain('月卡套餐')
  })

  it('disables product delete confirmation while request is in flight', async () => {
    setupCurrentApp()
    let resolveDelete: (value: unknown) => void = () => undefined
    mockedApiDelete.mockImplementationOnce(() => new Promise(resolve => {
      resolveDelete = resolve
    }))
    const wrapper = await mountProductList()

    await buttonByText(productCard(wrapper, '月卡套餐'), '删除').trigger('click')
    await flushPromises()

    const confirmButton = exactButtonByText(wrapper, '确认删除')
    await confirmButton.trigger('click')
    await flushPromises()

    expect(confirmButton.attributes('disabled')).toBeDefined()

    resolveDelete({ data: {} })
    await flushPromises()

    expect(wrapper.text()).not.toContain('月卡套餐')
  })

  it('shows delete error and keeps product when deletion fails', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()
    mockedApiGet.mockClear()
    mockedApiDelete.mockRejectedValueOnce({ response: { data: { message: '商品删除失败' } } })

    await buttonByText(productCard(wrapper, '月卡套餐'), '删除').trigger('click')
    await flushPromises()
    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/market/products/product-1')
    expect(toast.error).toHaveBeenCalledWith('商品删除失败')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(productCard(wrapper, '月卡套餐').text()).toContain('在售')
    expect(productCard(wrapper, '月卡套餐').text()).toContain('删除')
  })

  it('refreshes stale products when deletion returns 404', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()
    mockedApiGet.mockClear()

    await buttonByText(productCard(wrapper, '月卡套餐'), '删除').trigger('click')
    await flushPromises()

    mockedApiDelete.mockRejectedValueOnce({ response: { status: 404, data: { message: '商品不存在' } } })
    mockedApiGet.mockResolvedValueOnce({
      data: {
        items: products.filter(item => item.id !== 'product-1').map(item => ({ ...item }))
      }
    })

    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/market/products/product-1')
    expect(mockedApiGet).toHaveBeenCalledWith('/market/products', {
      params: { app_id: 'app-1' }
    })
    expect(toast.deleted).toHaveBeenCalledWith('商品已不存在，列表已刷新')
    expect(wrapper.text()).not.toContain('月卡套餐')
  })

  it('shows initial load error and stale data on refresh failure', async () => {
    setupCurrentApp()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/market/products') {
        return Promise.reject({ response: { data: { message: '商品失败' } } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountProductList()

    expect(wrapper.text()).toContain('商品列表暂时不可用')
    expect(wrapper.text()).toContain('商品失败')
    expect(toast.error).toHaveBeenCalledWith('商品失败')
    wrapper.unmount()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'

    mockProductResponses()
    const cachedWrapper = await mountProductList()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/market/products') {
        return Promise.reject({ response: { data: { message: '刷新失败' } } })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(cachedWrapper.text()).toContain('当前显示的是上次成功加载的商品列表')
    expect(cachedWrapper.text()).toContain('刷新失败')
    expect(cachedWrapper.text()).toContain('月卡套餐')
  })

  it('reloads products when current app changes', async () => {
    setupCurrentApp()
    await mountProductList()
    mockedApiGet.mockClear()
    checkModuleStatus.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('/market/products', {
      params: { app_id: 'app-2' }
    })
  })

  it('clears cached products when current app is cleared', async () => {
    setupCurrentApp()
    const wrapper = await mountProductList()
    expect(wrapper.text()).toContain('月卡套餐')
    mockedApiGet.mockClear()
    checkModuleStatus.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp(null)
    await flushPromises()
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无商品，请先创建应用')
    expect(wrapper.text()).not.toContain('月卡套餐')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
    expect(teleportedButtonByText('刷新').hasAttribute('disabled')).toBe(true)
  })
})
