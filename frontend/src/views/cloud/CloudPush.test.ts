/******************************************************************************
 *  File: frontend/src/views/cloud/CloudPush.test.ts
 *  Description: Frontend module for CloudPush test, with helpers and types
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
import { defineComponent, h, inject, provide, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import CloudPush from './CloudPush.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

const mockRouterPush = vi.hoisted(() => vi.fn())

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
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

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: mockRouterPush })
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
  Select: defineComponent({
    props: ['modelValue'],
    emits: ['update:modelValue'],
    setup(_props, { emit, slots }) {
      provide('selectValue', (value: string) => emit('update:modelValue', value))
      return () => h('div', slots.default?.())
    }
  }),
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: defineComponent({
    props: ['value'],
    setup(props, { slots }) {
      const selectValue = inject<(value: string) => void>('selectValue')
      return () =>
        h('button', {
          type: 'button',
          onClick: () => selectValue?.(String(props.value))
        }, slots.default?.())
      }
  }),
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
const mockedApiDelete = vi.mocked(api.delete)
let mountedCloudPushWrappers: Array<ReturnType<typeof mount>> = []

const messages = [
  {
    id: 'push-1',
    title: '版本更新',
    content: '请升级到新版本',
    data: '{"url":"https://example.test"}',
    type: 'notification',
    target_type: 'all',
    target_value: '',
    status: 'sent',
    total_count: 100,
    success_count: 90,
    read_count: 45,
    fail_count: 10,
    scheduled_at: null,
    sent_at: '2026-05-18T00:00:00Z',
    created_at: '2026-05-18T00:00:00Z'
  },
  {
    id: 'push-2',
    title: '定时公告',
    content: '计划发送',
    data: '',
    type: 'message',
    target_type: 'user',
    target_value: 'user-1',
    status: 'pending',
    total_count: 1,
    success_count: 0,
    read_count: 0,
    fail_count: 0,
    scheduled_at: '2026-05-19 10:00:00',
    sent_at: null,
    created_at: '2026-05-18T01:00:00Z'
  },
  {
    id: 'push-3',
    title: '待发送命令',
    content: '',
    data: '{"action":"refresh_config"}',
    type: 'command',
    target_type: 'device',
    target_value: 'device-1',
    status: 'pending',
    total_count: 1,
    success_count: 0,
    read_count: 0,
    fail_count: 0,
    scheduled_at: null,
    sent_at: null,
    created_at: '2026-05-18T02:00:00Z'
  },
  {
    id: 'push-4',
    title: '失败推送',
    content: '失败内容',
    data: '',
    type: 'notification',
    target_type: 'all',
    target_value: '',
    status: 'failed',
    total_count: 10,
    success_count: 0,
    read_count: 0,
    fail_count: 10,
    scheduled_at: null,
    sent_at: null,
    created_at: '2026-05-18T03:00:00Z'
  },
  {
    id: 'push-5',
    title: '未来失败计划',
    content: '未来计划',
    data: '',
    type: 'message',
    target_type: 'all',
    target_value: '',
    status: 'failed',
    total_count: 10,
    success_count: 0,
    read_count: 0,
    fail_count: 10,
    scheduled_at: '2026-05-20 10:00:00',
    sent_at: null,
    created_at: '2026-05-18T04:00:00Z'
  },
  {
    id: 'push-6',
    title: '已取消推送',
    content: '取消内容',
    data: '',
    type: 'message',
    target_type: 'all',
    target_value: '',
    status: 'cancelled',
    total_count: 10,
    success_count: 0,
    read_count: 0,
    fail_count: 0,
    scheduled_at: null,
    sent_at: null,
    created_at: '2026-05-18T05:00:00Z'
  }
]

async function mountCloudPush() {
  const wrapper = mount(CloudPush, {
    attachTo: document.body
  })
  mountedCloudPushWrappers.push(wrapper)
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

function mockPushResponses(items = messages) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'cloud/pushes') {
      return Promise.resolve({ data: { items: items.map(item => ({ ...item })) } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#push-search')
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

function lastExactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const buttons = wrapper.findAll('button').filter(item => item.text().trim() === text)
  const button = buttons[buttons.length - 1]
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, text: string) {
  const input = wrapper.findAll('input').find(item => item.attributes('placeholder') === text)
  if (!input) throw new Error(`Input not found: ${text}`)
  return input
}

function textareaByPlaceholder(wrapper: ReturnType<typeof mount>, text: string) {
  const textarea = wrapper.findAll('textarea').find(item => item.attributes('placeholder') === text)
  if (!textarea) throw new Error(`Textarea not found: ${text}`)
  return textarea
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
  const card = wrapper.findAll('.cursor-pointer')
    .filter(item => texts.every(text => item.text().includes(text)))
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!card) throw new Error(`Card not found: ${texts.join(', ')}`)
  return card
}

function menuButton(card: ReturnType<typeof cardByText>, text: string) {
  const button = card.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found in card: ${text}`)
  return button
}

describe('CloudPush', () => {
  beforeEach(() => {
    setListViewport(false)
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T00:00:00Z'))
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="app-filter-actions"></div><div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockPushResponses()
  })

  afterEach(() => {
    mountedCloudPushWrappers.forEach(wrapper => wrapper.unmount())
    mountedCloudPushWrappers = []
    vi.clearAllTimers()
    vi.useRealTimers()
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('skips push request and shows empty state without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountCloudPush()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalledWith('cloud/pushes', expect.anything())
    expect(wrapper.text()).toContain('暂无推送记录，请先创建应用')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
  })

  it('keeps create push actions when the filtered result is empty', async () => {
    setupCurrentApp()
    mockPushResponses([])
    const wrapper = await mountCloudPush()

    expect(document.querySelector('#page-header-actions [data-testid="cloud-push-desktop-create-button"]')).not.toBeNull()
    expect(document.querySelector('#app-filter-actions [data-testid="cloud-push-mobile-create-button"]')).not.toBeNull()
    expect(wrapper.findComponent(ListEmptyState).findAll('button')).toHaveLength(0)
  })

  it('loads every push page so pushes beyond the first 100 remain searchable', async () => {
    const firstPageItems = Array.from({ length: 100 }, (_, index) => ({
      ...messages[0],
      id: `push-${index + 1}`,
      title: `推送 ${index + 1}`
    }))
    const laterMessage = {
      ...messages[1],
      id: 'push-101',
      title: 'later push'
    }
    mockedApiGet.mockImplementation((url: string, config?: { params?: { page?: number } }) => {
      if (url !== 'cloud/pushes') return Promise.resolve({ data: {} })
      if (config?.params?.page === 1) return Promise.resolve({ data: { total: 101, items: firstPageItems } })
      return Promise.resolve({ data: { total: 101, items: [laterMessage] } })
    })
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    expect(mockedApiGet).toHaveBeenCalledWith('cloud/pushes', {
      params: { page: 1, page_size: 100, app_id: 'app-1' }
    })
    expect(mockedApiGet).toHaveBeenCalledWith('cloud/pushes', {
      params: { page: 2, page_size: 100, app_id: 'app-1' }
    })
    await searchInput(wrapper).setValue('later push')
    await flushPromises()

    expect(wrapper.text()).toContain('later push')
  })

  it('shows module disabled state and routes to app config', async () => {
    setupCurrentApp()
    moduleDisabled.value = true
    const wrapper = await mountCloudPush()

    expect(wrapper.text()).toContain('云端业务已禁用')
    expect(wrapper.text()).toContain('当前应用的云端业务未启用')

    await buttonByText(wrapper, '前往配置').trigger('click')

    expect(goToAppConfig).toHaveBeenCalled()
  })

  it('shows module disabled state while module gate is loading', async () => {
    setupCurrentApp()
    moduleLoading.value = true
    const wrapper = await mountCloudPush()

    expect(wrapper.find('.animate-spin').exists()).toBe(true)
    expect(checkModuleStatus).toHaveBeenCalled()
  })

  it('opens the sender tab of 系统设置 from the config button', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    await buttonByText(wrapper, '配置').trigger('click')

    expect(mockRouterPush).toHaveBeenCalledWith('/system/settings?tab=sender')
  })

  it('loads cloud pushes with current app and renders messages', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    expect(wrapper.get('[data-testid="cloud-push-page"]').classes()).toEqual(expect.arrayContaining(['overflow-hidden', 'p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="cloud-push-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      '-mx-3',
      'overflow-y-auto',
      'px-3',
      'md:-mx-4',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="cloud-push-content"]').classes()).toContain('space-y-3')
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
    expect(wrapper.get('[data-testid="cloud-push-status-filter-select"]').classes()).toEqual(expect.arrayContaining([
      'w-24',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('[data-testid="cloud-push-status-filter-chip-sent"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="cloud-push-status-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="cloud-push-status-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    expect(mockedApiGet).toHaveBeenCalledWith('cloud/pushes', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('版本更新')
    expect(wrapper.text()).toContain('通知')
    expect(wrapper.text()).toContain('全体用户')
    expect(wrapper.text()).toContain('已发送')
    expect(wrapper.text()).toContain('100目标数')
    expect(wrapper.text()).toContain('定时公告')
    expect(wrapper.text()).toContain('已计划')
    expect(wrapper.text()).toContain('待发送命令')
    expect(wrapper.text()).toContain('命令')
  })

  it('uses a single-expand mobile push card while keeping card actions isolated', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    const cards = wrapper.findAll('[data-testid="cloud-push-card"]')
    expect(cards.length).toBeGreaterThan(1)
    const firstCard = cards[0]!
    const secondCard = cards[1]!
    expect(firstCard.get('[data-testid="cloud-push-mobile-summary"]').text()).toContain('全体用户')
    expect(firstCard.get('[data-testid="cloud-push-mobile-summary"]').text()).toContain('目标数100')
    expect(firstCard.get('[data-testid="cloud-push-mobile-summary"]').text()).toContain('可拉取90')
    expect(firstCard.get('[data-testid="cloud-push-mobile-summary"]').text()).not.toContain('送达')
    expect(firstCard.get('[data-testid="cloud-push-mobile-target-row"]').get('[data-testid="cloud-push-mobile-status"]').text()).toContain('已发送')
    expect(firstCard.get('[data-testid="cloud-push-card-actions"]').classes()).toEqual(expect.arrayContaining(['absolute', 'right-3', 'top-3']))
    expect(firstCard.find('[data-testid="cloud-push-mobile-details"]').exists()).toBe(false)

    await firstCard.trigger('click')
    const firstDetails = firstCard.get('[data-testid="cloud-push-mobile-details"]')
    expect(firstDetails.text()).toContain('打开 45')
    expect(firstDetails.text()).toContain('失败 10')
    expect(firstDetails.text()).toContain('创建于')
    expect(firstDetails.text()).not.toContain('目标数')

    await secondCard.trigger('click')
    expect(firstCard.find('[data-testid="cloud-push-mobile-details"]').exists()).toBe(false)
    expect(secondCard.get('[data-testid="cloud-push-mobile-details"]').text()).toContain('user-1')
    expect(secondCard.get('[data-testid="cloud-push-mobile-details"]').text()).toContain('创建于')

    await firstCard.trigger('click')
    await firstCard.get('[data-testid="cloud-push-card-actions"]').find('button').trigger('click')
    expect(firstCard.find('[data-testid="cloud-push-mobile-details"]').exists()).toBe(true)
    expect(firstCard.get('[data-testid="cloud-push-desktop-stats"]').classes()).toEqual(expect.arrayContaining(['hidden', 'sm:flex']))
  })

  it('keeps migrated unsupported targets and failure reasons visible', async () => {
    setListViewport(false)
    setupCurrentApp()
    const historicalTagMessage = {
      id: 'push-historical-tag',
      title: '历史标签推送',
      content: '失败内容',
      data: '',
      type: 'notification',
      target_type: 'tag',
      target_value: 'vip',
      status: 'failed',
      total_count: 0,
      success_count: 0,
      read_count: 0,
      fail_count: 0,
      scheduled_at: null,
      sent_at: null,
      created_at: '2026-05-18T03:00:00Z',
      failure_reason: 'unsupported_target_type'
    }
    mockPushResponses([historicalTagMessage])

    const wrapper = await mountCloudPush()
    const card = wrapper.get('[data-testid="cloud-push-card"]')

    expect(card.text()).toContain('未支持目标 (tag)')
    expect(card.text()).toContain('不支持的目标类型')

    await card.trigger('click')
    const details = card.get('[data-testid="cloud-push-mobile-details"]')
    expect(details.text()).toContain('未支持目标 (tag)')
    expect(details.text()).toContain('不支持的目标类型')
  })

  it('uses the wide desktop action divider while preserving desktop accordion rows', async () => {
    setListViewport(true)
    setupCurrentApp()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 123, width: 200, height: 32 }),
        'cloud-push-config-button': DOMRect.fromRect({ x: 1180, y: 123, width: 83, height: 32 }),
        'cloud-push-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudPush()
    const rows = wrapper.findAll('[data-testid="cloud-push-desktop-row"]')

    expect(rows).toHaveLength(messages.length)
    expect(rows[0]!.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:grid', 'sm:py-0']))
    expect(rows[0]!.attributes('style')).toContain(
      'grid-template-columns: 503.6px 312.4px 88px 52px 52px 52px 52px 87px;'
    )
    expect(rows[0]!.get('[data-testid="cloud-push-desktop-actions"]').classes()).toContain('border-l')
    expect(rows[0]!.get('[data-testid="cloud-push-desktop-target"]').text()).toContain('全体用户')
    expect(rows[0]!.get('[data-testid="cloud-push-desktop-status"]').text()).toContain('已发送')
    expect(Array.from(rows[0]!.element.children).indexOf(rows[0]!.get('[data-testid="cloud-push-desktop-target"]').element))
      .toBeLessThan(Array.from(rows[0]!.element.children).indexOf(rows[0]!.get('[data-testid="cloud-push-desktop-status"]').element))
    expect(rows[0]!.find('[data-testid="cloud-push-desktop-details"]').exists()).toBe(false)

    await rows[0]!.trigger('click')
    const details = rows[0]!.get('[data-testid="cloud-push-desktop-details"]')
    expect(details.text()).toContain('创建时间')
    expect(details.text()).toContain('附加数据')
    expect(details.classes()).toContain(
      'sm:grid-cols-[minmax(180px,1.5fr)_minmax(120px,1fr)_70px_48px_48px_48px_48px_112px]'
    )
    expect(Array.from(details.element.children).indexOf(details.get('[data-testid="cloud-push-desktop-created-at"]').element)).toBe(1)
    expect(details.get('[data-testid="cloud-push-desktop-sent-at"]').classes()).toContain('col-span-3')
    expect(details.get('[data-testid="cloud-push-desktop-data"]').classes()).toContain('col-span-3')
    expect(details.get('[data-testid="cloud-push-desktop-sent-at"]').classes()).not.toContain('-translate-x-1/4')

    await rows[1]!.trigger('click')
    expect(rows[0]!.find('[data-testid="cloud-push-desktop-details"]').exists()).toBe(false)
    expect(rows[1]!.get('[data-testid="cloud-push-desktop-details"]').text()).toContain('计划时间')
  })

  it('uses the toolbar action divider for portrait desktop rows', async () => {
    setListViewport(true, 640, 990, 1560)
    setupCurrentApp()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 164, width: 470.8, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 542.8, y: 166, width: 344, height: 32 }),
        'cloud-push-config-button': DOMRect.fromRect({ x: 894.8, y: 166, width: 79.6, height: 32 }),
        'cloud-push-desktop-grid-container': DOMRect.fromRect({ x: 64.8, y: 216.8, width: 908.8, height: 106.8 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountCloudPush()
    const row = wrapper.get('[data-testid="cloud-push-desktop-row"]')

    expect(row.attributes('style')).toContain(
      'grid-template-columns: 245.6px 140.4px 88px 88px 88px 88px 88px 82.8px;'
    )
  })

  it('aligns compact desktop accordion details to the message grid', async () => {
    setListViewport(true, 640, 990)
    setupCurrentApp()

    const wrapper = await mountCloudPush()
    const row = wrapper.get('[data-testid="cloud-push-desktop-row"]')
    await row.trigger('click')

    const details = row.get('[data-testid="cloud-push-desktop-details"]')
    expect(details.classes()).toContain(
      'sm:grid-cols-[minmax(180px,1.5fr)_minmax(120px,1fr)_70px_48px_48px_48px_48px_112px]'
    )
    expect(details.get('[data-testid="cloud-push-desktop-sent-at"]').classes()).toContain('col-span-3')
  })

  it('places an icon-only create action after the app selector on mobile', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    const desktopCreateButton = document.querySelector<HTMLButtonElement>('#page-header-actions [data-testid="cloud-push-desktop-create-button"]')
    expect(desktopCreateButton).not.toBeNull()
    expect(desktopCreateButton?.classList.contains('hidden')).toBe(true)
    expect(desktopCreateButton?.classList.contains('sm:inline-flex')).toBe(true)

    const mobileCreateButton = filterActionButtonByLabel('新建')
    expect(mobileCreateButton.closest('#app-filter-actions')).not.toBeNull()
    expect(mobileCreateButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileCreateButton.textContent?.trim()).toBe('')

    mobileCreateButton.click()
    await flushPromises()

    expect(wrapper.text()).toContain('配置推送标题、内容和目标范围')
  })

  it('uses a compact desktop create form with collapsed optional sections', async () => {
    setListViewport(true)
    setupCurrentApp()
    await mountCloudPush()

    teleportedButtonByText('新建').click()
    await flushPromises()

    const createDialog = document.body
    const content = createDialog.querySelector('[data-testid="cloud-push-create-content"]')
    const desktopForm = createDialog.querySelector('[data-testid="cloud-push-desktop-form"]')
    const primaryGrid = createDialog.querySelector('[data-testid="cloud-push-desktop-primary-grid"]')
    const dataToggle = createDialog.querySelector<HTMLButtonElement>('[data-testid="cloud-push-desktop-data-toggle"]')
    const scheduleToggle = createDialog.querySelector<HTMLButtonElement>('[data-testid="cloud-push-desktop-schedule-toggle"]')

    expect(Array.from(content?.classList ?? [])).toEqual(expect.arrayContaining(['sm:max-w-[760px]', 'sm:gap-2']))
    expect(Array.from(desktopForm?.classList ?? [])).toEqual(expect.arrayContaining(['divide-y', 'border-y']))
    expect(Array.from(primaryGrid?.classList ?? [])).toContain('grid-cols-[minmax(0,1fr)_140px_160px]')
    expect(createDialog.querySelector('[data-testid="cloud-push-create-close"]')).not.toBeNull()
    expect(createDialog.querySelector('[data-testid="cloud-push-desktop-data-field"]')).toBeNull()
    expect(createDialog.querySelector('[data-testid="cloud-push-desktop-schedule-field"]')).toBeNull()

    dataToggle?.click()
    await flushPromises()
    expect(createDialog.querySelector('[data-testid="cloud-push-desktop-data-field"]')).not.toBeNull()

    scheduleToggle?.click()
    await flushPromises()
    expect(createDialog.querySelector('[data-testid="cloud-push-desktop-schedule-field"]')).not.toBeNull()
  })

  it('filters pushes by keyword and status', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    await searchInput(wrapper).setValue('失败')
    await flushPromises()

    expect(wrapper.text()).toContain('失败推送')
    expect(wrapper.text()).not.toContain('版本更新')

    await wrapper.get('[data-testid="cloud-push-status-filter-chip-sent"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(wrapper.text()).toContain('暂无推送记录')
  })

  it('refreshes pushes from header action', async () => {
    setupCurrentApp()
    await mountCloudPush()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('cloud/pushes', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('推送记录已刷新')
  })

  it('validates new push form fields', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    teleportedButtonByText('新建').click()
    await flushPromises()
    expect(wrapper.text()).not.toContain('标签推送')
    expect(wrapper.text()).not.toContain('用户组')
    await lastExactButtonByText(wrapper, '立即发送').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请填写推送标题')

    await inputByPlaceholder(wrapper, '输入推送标题...').setValue('新推送')
    await lastExactButtonByText(wrapper, '立即发送').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请至少填写推送内容或附加数据')

    await textareaByPlaceholder(wrapper, '输入推送内容...').setValue('新内容')
    await exactButtonByText(wrapper, '指定用户').trigger('click')
    await lastExactButtonByText(wrapper, '立即发送').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请填写推送目标')
  })

  it('creates immediate push and sends it', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()
    mockedApiPost.mockImplementation((url: string) => {
      if (url === 'cloud/pushes') {
        return Promise.resolve({ data: { id: 'new-push' } })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('新建').click()
    await flushPromises()
    await inputByPlaceholder(wrapper, '输入推送标题...').setValue('立即推送')
    await textareaByPlaceholder(wrapper, '输入推送内容...').setValue('立即内容')
    await lastExactButtonByText(wrapper, '立即发送').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('cloud/pushes', {
      app_id: 'app-1',
      title: '立即推送',
      content: '立即内容',
      data: '',
      type: 'notification',
      target_type: 'all',
      target_value: '',
      scheduled_at: null
    })
    expect(mockedApiPost).toHaveBeenCalledWith('cloud/pushes/new-push/send')
    expect(toast.success).toHaveBeenCalledWith('推送已发送')
  })

  it('exposes only supported push target types', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    teleportedButtonByText('新建').click()
    await flushPromises()

    expect(wrapper.text()).toContain('全体用户')
    expect(wrapper.text()).toContain('指定用户')
    expect(wrapper.text()).toContain('指定设备')
    expect(wrapper.text()).not.toContain('标签推送')
    expect(wrapper.findAll('button').some(button => button.text().trim() === '标签推送')).toBe(false)
  })

  it('shows create error and keeps dialog state when new push creation fails', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '创建推送失败' } } })

    teleportedButtonByText('新建').click()
    await flushPromises()
    await inputByPlaceholder(wrapper, '输入推送标题...').setValue('失败推送')
    await textareaByPlaceholder(wrapper, '输入推送内容...').setValue('失败内容')
    mockedApiGet.mockClear()

    await lastExactButtonByText(wrapper, '立即发送').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('cloud/pushes', {
      app_id: 'app-1',
      title: '失败推送',
      content: '失败内容',
      data: '',
      type: 'notification',
      target_type: 'all',
      target_value: '',
      scheduled_at: null
    })
    expect(mockedApiPost).not.toHaveBeenCalledWith(expect.stringContaining('/send'))
    expect(toast.error).toHaveBeenCalledWith('创建推送失败')
    expect(toast.success).not.toHaveBeenCalledWith('推送已发送')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('新建推送')
    expect(inputByPlaceholder(wrapper, '输入推送标题...').element.value).toBe('失败推送')
    expect(textareaByPlaceholder(wrapper, '输入推送内容...').element.value).toBe('失败内容')
  })

  it('creates scheduled push with formatted time', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    teleportedButtonByText('新建').click()
    await flushPromises()
    await inputByPlaceholder(wrapper, '输入推送标题...').setValue('定时推送')
    await textareaByPlaceholder(wrapper, '输入推送内容...').setValue('定时内容')
    await wrapper.get('#scheduled').setValue(true)
    await lastExactButtonByText(wrapper, '计划推送').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请选择定时发送时间')

    await wrapper.get('input[type="datetime-local"]').setValue('2026-05-19T10:30')
    await lastExactButtonByText(wrapper, '计划推送').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('cloud/pushes', expect.objectContaining({
      app_id: 'app-1',
      title: '定时推送',
      scheduled_at: '2026-05-19 10:30:00'
    }))
    expect(mockedApiPost).not.toHaveBeenCalledWith(expect.stringContaining('/send'))
    expect(toast.success).toHaveBeenCalledWith('推送已计划')
  })

  it('shows push detail dialog', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    await menuButton(cardByText(wrapper, '版本更新', '请升级到新版本'), '查看详情').trigger('click')

    expect(wrapper.text()).toContain('推送详情')
    expect(wrapper.text()).toContain('版本更新')
    expect(wrapper.text()).toContain('请升级到新版本')
    expect(wrapper.text()).toContain('{"url":"https://example.test"}')
    expect(wrapper.text()).toContain('可拉取')
    expect(wrapper.text()).not.toContain('成功送达')
    expect(wrapper.text()).toContain('用户打开')

    const detailText = wrapper.text()
    expect(detailText.indexOf('基本信息')).toBeLessThan(detailText.indexOf('投递统计'))
    expect(detailText.indexOf('推送内容')).toBeLessThan(detailText.indexOf('投递统计'))
    expect(detailText.indexOf('附加数据')).toBeLessThan(detailText.indexOf('时间信息'))
    expect(wrapper.get('[data-testid="cloud-push-detail-content"]').classes()).toContain('max-sm:grid-rows-[auto_minmax(0,1fr)_auto]')
    expect(wrapper.get('[data-testid="cloud-push-detail-scroll-area"]').classes()).toEqual(expect.arrayContaining([
      'min-h-0',
      'max-sm:overflow-y-auto'
    ]))
    expect(wrapper.get('[data-testid="cloud-push-detail-stats-panel"]').classes()).toContain('max-sm:pt-3')
    expect(wrapper.get('[data-testid="cloud-push-detail-stats-label"]').classes()).toContain('max-sm:hidden')
    expect(wrapper.get('[data-testid="cloud-push-detail-stats-grid"]').classes()).toContain('grid-cols-2')
    for (const stat of ['total', 'delivered', 'opened', 'failed']) {
      const statItem = wrapper.get(`[data-testid="cloud-push-detail-stat-${stat}"]`)
      expect(statItem.classes()).toEqual(expect.arrayContaining(['max-sm:flex', 'max-sm:justify-between']))
      expect(statItem.get('[data-testid="cloud-push-detail-stat-label"]').classes()).toContain('max-sm:order-1')
      expect(statItem.get('[data-testid="cloud-push-detail-stat-value"]').classes()).toContain('max-sm:order-2')
    }
    expect(wrapper.get('[data-testid="cloud-push-detail-time-grid"]').classes()).toEqual(expect.arrayContaining(['flex', 'justify-between']))
    for (const panel of ['cloud-push-detail-basic-panel', 'cloud-push-detail-message-panel', 'cloud-push-detail-data-panel']) {
      expect(wrapper.get(`[data-testid="${panel}"]`).classes()).toContain('max-sm:pt-3')
    }
    expect(wrapper.get('[data-testid="cloud-push-detail-time-label"]').classes()).toContain('max-sm:hidden')
    expect(wrapper.get('[data-testid="cloud-push-detail-footer"]').classes()).toContain('shrink-0')
  })

  it('cancels scheduled push', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    await menuButton(cardByText(wrapper, '定时公告', '计划发送'), '取消计划').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/cloud/pushes/push-2/cancel')
    expect(toast.disabled).toHaveBeenCalledWith('已取消计划推送')
  })

  it('sends pending push immediately', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    await menuButton(cardByText(wrapper, '待发送命令', 'device-1'), '立即发送').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/cloud/pushes/push-3/send')
    expect(toast.success).toHaveBeenCalledWith('推送已发送')
  })

  it('retries failed push and sends immediately when schedule is not future', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    await menuButton(cardByText(wrapper, '失败推送', '失败内容'), '重试').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/cloud/pushes/push-4/retry')
    expect(mockedApiPost).toHaveBeenCalledWith('/cloud/pushes/push-4/send')
    expect(toast.success).toHaveBeenCalledWith('已重新发送')
  })

  it('retries future scheduled failed push without sending immediately', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    await menuButton(cardByText(wrapper, '未来失败计划', '未来计划'), '重试').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/cloud/pushes/push-5/retry')
    expect(mockedApiPost).not.toHaveBeenCalledWith('/cloud/pushes/push-5/send')
    expect(toast.success).toHaveBeenCalledWith('已重新加入计划队列')
  })

  it('deletes push', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    await menuButton(cardByText(wrapper, '版本更新', '请升级到新版本'), '删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/cloud/pushes/push-1')
    expect(toast.deleted).toHaveBeenCalledWith('推送已删除')
  })

  it('shows delete error and keeps push when deletion fails', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()
    mockedApiDelete.mockRejectedValueOnce({ response: { data: { message: '推送删除失败' } } })

    await menuButton(cardByText(wrapper, '版本更新', '请升级到新版本'), '删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/cloud/pushes/push-1')
    expect(toast.error).toHaveBeenCalledWith('推送删除失败')
    expect(toast.deleted).not.toHaveBeenCalled()
    expect(cardByText(wrapper, '版本更新', '请升级到新版本').exists()).toBe(true)
  })

  it('shows error state when initial load fails', async () => {
    setupCurrentApp()
    mockedApiGet.mockRejectedValue({ response: { data: { message: '推送失败' } } })

    const wrapper = await mountCloudPush()

    expect(wrapper.text()).toContain('推送记录暂时不可用')
    expect(wrapper.text()).toContain('推送失败')
    expect(toast.error).toHaveBeenCalledWith('推送失败')
  })

  it('shows stale data alert when refresh fails with cached pushes', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()
    mockedApiGet.mockRejectedValue({ response: { data: { message: '刷新失败' } } })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的推送记录')
    expect(wrapper.text()).toContain('刷新失败')
    expect(wrapper.text()).toContain('版本更新')
    expect(toast.error).toHaveBeenCalledWith('刷新失败')
  })

  it('associates push form controls with accessible labels', async () => {
    setupCurrentApp()
    const wrapper = await mountCloudPush()

    teleportedButtonByText('新建').click()
    await flushPromises()

    const expectLabelFor = (labelId: string, controlId: string) => {
      const label = document.getElementById(labelId)
      expect(label?.getAttribute('for')).toBe(controlId)
      expect(document.getElementById(controlId)).not.toBeNull()
    }
    const expectSelectLabel = (labelId: string, selectId: string) => {
      expectLabelFor(labelId, selectId)
      expect(document.getElementById(`${selectId}-trigger`)?.getAttribute('aria-labelledby')).toBe(labelId)
    }

    expectSelectLabel('cloud-push-status-filter-label', 'cloud-push-status-filter')
    expectLabelFor('cloud-push-mobile-title-label', 'cloud-push-mobile-title')
    expectLabelFor('cloud-push-mobile-content-label', 'cloud-push-mobile-content')
    expectLabelFor('cloud-push-mobile-data-label', 'cloud-push-mobile-data')
    expectSelectLabel('cloud-push-mobile-type-label', 'cloud-push-mobile-type')
    expectSelectLabel('cloud-push-mobile-target-label', 'cloud-push-mobile-target')
    expectLabelFor('cloud-push-desktop-title-label', 'cloud-push-desktop-title')
    expectSelectLabel('cloud-push-desktop-type-label', 'cloud-push-desktop-type')
    expectSelectLabel('cloud-push-desktop-target-label', 'cloud-push-desktop-target')
    expectLabelFor('cloud-push-desktop-content-label', 'cloud-push-desktop-content')

    const targetOption = wrapper.findAll('button').find((button) => button.text().trim() === '指定用户')
    if (!targetOption) throw new Error('Push target option not found')
    await targetOption.trigger('click')
    await flushPromises()
    expectLabelFor('cloud-push-mobile-target-value-label', 'cloud-push-mobile-target-value')
    expectLabelFor('cloud-push-desktop-target-value-label', 'cloud-push-desktop-target-value')

    const desktopDataToggle = document.querySelector<HTMLButtonElement>('[data-testid="cloud-push-desktop-data-toggle"]')
    if (!desktopDataToggle) throw new Error('Desktop data toggle not found')
    desktopDataToggle.click()

    const desktopScheduleToggle = document.querySelector<HTMLButtonElement>('[data-testid="cloud-push-desktop-schedule-toggle"]')
    if (!desktopScheduleToggle) throw new Error('Desktop schedule toggle not found')
    desktopScheduleToggle.click()
    await flushPromises()

    expectLabelFor('cloud-push-desktop-data-label', 'cloud-push-desktop-data')
    expectLabelFor('cloud-push-mobile-scheduled-at-label', 'cloud-push-mobile-scheduled-at')
    expectLabelFor('cloud-push-desktop-scheduled-at-label', 'cloud-push-desktop-scheduled-at')
  })
})
