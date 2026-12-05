/******************************************************************************
 *  File: frontend/src/views/audit/OperationLog.test.ts
 *  Description: Frontend module for OperationLog test, with helpers and types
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
import { defineComponent, reactive } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import OperationLog from './OperationLog.vue'
import UserIdentity from '@/components/UserIdentity.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

const toast = {
  success: vi.fn(),
  error: vi.fn()
}

// The page reads ?org= to narrow the list to one organization.
const route = reactive<{ path: string; query: Record<string, string> }>({ path: '/audit/logs', query: {} })
const routerMocks = vi.hoisted(() => ({ replace: vi.fn(), push: vi.fn() }))

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => routerMocks
}))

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
  Select: defineComponent({
    props: ['modelValue'],
    emits: ['update:modelValue'],
    provide() {
      return {
        updateSelectValue: (value: string) => this.$emit('update:modelValue', value)
      }
    },
    template: '<div><slot /></div>'
  }),
  SelectContent: { template: '<div v-bind="$attrs"><slot /></div>' },
  SelectItem: {
    props: ['value'],
    inject: ['updateSelectValue'],
    template: '<button type="button" @click="updateSelectValue(value)"><slot /></button>'
  },
  SelectTrigger: { template: '<button type="button" v-bind="$attrs"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)

const logs = [
  {
    log_id: 'log-1',
    created_at: '2026-05-18T08:30:00Z',
    app_id: '',
    user_id: 'admin-1',
    operator_username: 'root-admin',
    operator_display_name: '系统管理员',
    operator_role: 'super_admin',
    module: 'account',
    action: 'reset_password',
    target_id: 'admin-1',
    detail: '重置账户密码',
    ip: '127.0.0.1',
    location: '广西玉林',
    carrier: '中国电信',
    user_agent: 'Mozilla/5.0 HexLM',
    success: true,
    error: ''
  },
  {
    log_id: 'log-2',
    created_at: '2026-05-18T09:00:00Z',
    app_id: 'app-1',
    user_id: 'admin-2',
    operator_username: 'operator',
    operator_display_name: '运营管理员',
    operator_role: 'admin',
    module: 'card',
    action: 'generate',
    target_id: 'batch-1',
    detail: '生成卡密 10 张',
    ip: '10.0.0.2',
    location: '未知地区',
    carrier: '',
    user_agent: 'Mozilla/5.0 Hexon',
    success: false,
    error: '权限不足'
  }
]

const todayStartDate = '2026-05-18'
const todayEndDate = '2026-05-18'

function setListViewport(isDesktop: boolean, breakpoint = 640, viewportWidth?: number) {
  const desktopQuery = `(min-width: ${breakpoint}px)`
  const mobileQuery = `(max-width: ${breakpoint - 1}px)`
  const width = viewportWidth ?? (isDesktop ? 1280 : breakpoint - 1)

  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: vi.fn((query: string) => ({
      matches:
        query === desktopQuery ? width >= breakpoint :
        query === mobileQuery ? width < breakpoint :
        query === '(min-width: 640px) and (max-width: 1279px)' ? width >= 640 && width < 1280 :
        query === '(min-width: 1280px)' ? width >= 1280 :
        false,
      media: query,
      onchange: null,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      addListener: () => undefined,
      removeListener: () => undefined,
      dispatchEvent: () => false,
    })),
  })
}

function setupCurrentApp(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function mockLogResponses(items = logs, total = 32) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'logs/operation') {
      return Promise.resolve({
        data: {
          items: items.map(item => ({ ...item })),
          total
        }
      })
    }
    return Promise.resolve({ data: {} })
  })
}

// Every test unmounts its page, so an earlier page cannot react to a later test's route change.
const mountedWrappers: Array<ReturnType<typeof mount>> = []

async function mountOperationLog() {
  const wrapper = mount(OperationLog, {
    attachTo: document.body
  })
  mountedWrappers.push(wrapper)
  await flushPromises()
  await flushPromises()
  return wrapper
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#operation-search')
}

function moduleDesktopTrigger(wrapper: ReturnType<typeof mount>) {
  return wrapper.get('[data-testid="operation-log-module-filter-select-desktop"]')
}

function scopeDesktopTrigger(wrapper: ReturnType<typeof mount>) {
  return wrapper.get('[data-testid="operation-log-scope-filter-select-desktop"]')
}

function moduleDesktopOptions(wrapper: ReturnType<typeof mount>) {
  return wrapper.get('[data-testid="operation-log-module-filter-content-desktop"]')
}

function actionGroupDesktopOptions(wrapper: ReturnType<typeof mount>) {
  return wrapper.get('[data-testid="operation-log-action-group-filter-content-desktop"]')
}

function scopeDesktopOptions(wrapper: ReturnType<typeof mount>) {
  return wrapper.get('[data-testid="operation-log-scope-filter-content-desktop"]')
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

function logRow(wrapper: ReturnType<typeof mount>, detail: string) {
  const row = wrapper.findAll('tr').find(item => item.text().includes(detail))
  if (!row) throw new Error(`Log row not found: ${detail}`)
  return row
}

describe('OperationLog', () => {
  let createObjectURL: ReturnType<typeof vi.fn>
  let revokeObjectURL: ReturnType<typeof vi.fn>
  let clickSpy: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    setListViewport(true)
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-filter-actions"></div>'
    vi.clearAllMocks()
    mockLogResponses()
    createObjectURL = vi.fn(() => 'blob:operation-logs')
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
    mountedWrappers.splice(0).forEach(wrapper => wrapper.unmount())
    vi.runOnlyPendingTimers()
    vi.useRealTimers()
    route.query = {}
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads all operation logs without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountOperationLog()

    const page = wrapper.get('[data-testid="operation-log-page"]')
    expect(page.classes()).toContain('overflow-hidden')
    expect(page.classes()).not.toContain('overflow-y-auto')
    expect(page.classes()).toEqual(expect.arrayContaining(['p-3', 'md:p-4']))

    const filters = wrapper.get('[data-testid="operation-log-filters"]')
    expect(filters.classes()).toEqual(expect.arrayContaining(['space-y-2', 'sm:flex-wrap', 'sm:items-center']))
    expect(wrapper.get('[data-testid="operation-log-search-field"]').classes()).toEqual(expect.arrayContaining(['flex-1', 'sm:min-w-[240px]']))

    const listShell = wrapper.get('[data-testid="operation-log-list-shell"]')
    expect(listShell.classes()).toEqual(expect.arrayContaining(['-mx-3', 'overflow-x-hidden', 'overflow-y-auto', 'px-3', 'md:-mx-4', 'md:px-4']))
    expect(wrapper.get('[data-testid="operation-log-list-content"]').classes()).toContain('space-y-2')

    const tableHeader = wrapper.get('[data-testid="operation-log-table-header"]')
    expect(tableHeader.classes()).not.toContain('pr-[6px]')
    expect(tableHeader.findAll('th').map(header => header.text())).toEqual(['操作人', '模块', '操作类型', '操作内容', 'IP 地址', '结果', '时间', '操作'])
    expect(tableHeader.findAll('col').map(column => column.attributes('class'))).toEqual([
      'w-[15%]',
      'w-[9%]',
      'w-[13%]',
      'w-[22%]',
      'w-[16%]',
      'w-[7%]',
      'w-[12%]',
      'w-[6%]'
    ])
    expect(wrapper.get('[data-testid="operation-log-table-body-scroll"]').findAll('col').map(column => column.attributes('class'))).toEqual([
      'w-[15%]',
      'w-[9%]',
      'w-[13%]',
      'w-[22%]',
      'w-[16%]',
      'w-[7%]',
      'w-[12%]',
      'w-[6%]'
    ])

    const tableBodyScroll = wrapper.get('[data-testid="operation-log-table-body-scroll"]')
    expect(tableBodyScroll.classes()).not.toContain('overflow-y-auto')
    const semanticDataTable = tableBodyScroll.get('table')
    expect(semanticDataTable.get('caption').text()).toBe('操作日志')
    expect(semanticDataTable.findAll('thead th').map(header => ({
      text: header.text(),
      scope: header.attributes('scope')
    }))).toEqual([
      { text: '操作人', scope: 'col' },
      { text: '模块', scope: 'col' },
      { text: '操作类型', scope: 'col' },
      { text: '操作内容', scope: 'col' },
      { text: 'IP 地址', scope: 'col' },
      { text: '结果', scope: 'col' },
      { text: '时间', scope: 'col' },
      { text: '操作', scope: 'col' }
    ])

    const operatorCell = wrapper.get('[data-testid="operation-log-operator-cell"]')
    expect(operatorCell.classes()).toContain('text-left')
    expect(operatorCell.getComponent({ name: 'UserIdentity' }).classes()).not.toContain('mx-auto')
    expect(operatorCell.getComponent({ name: 'UserIdentity' }).props('idClass')).toBe('hidden')

    const paginationBar = wrapper.get('[data-testid="operation-log-pagination-bar"]')
    expect(paginationBar.classes()).toContain('py-2')
    expect(paginationBar.classes()).not.toContain('py-3')
    const paginationButtons = wrapper.findAll('[data-testid="operation-log-pagination-button"]')
    expect(paginationButtons).toHaveLength(2)
    expect(paginationButtons[0]!.attributes('aria-label')).toBe('上一页')
    expect(paginationButtons[1]!.attributes('aria-label')).toBe('下一页')
    paginationButtons.forEach((button) => {
      expect(button.classes()).toContain('h-7')
      expect(button.classes()).toContain('px-2')
    })

    expect(mockedApiGet).toHaveBeenCalledWith('logs/operation', {
      params: {
        page: 1,
        page_size: 15,
        start_date: todayStartDate,
        end_date: todayEndDate,
        scope: 'all'
      }
    })
    expect(wrapper.text()).toContain('账户管理')
    expect(wrapper.text()).toContain('重置密码')
    expect(searchInput(wrapper).attributes('disabled')).toBeUndefined()
    expect(moduleDesktopTrigger(wrapper).attributes('disabled')).toBeUndefined()
    expect(scopeDesktopTrigger(wrapper).attributes('disabled')).toBeUndefined()
  })

  it('keeps narrow operation filters beside the search field', async () => {
    setupCurrentApp()
    setListViewport(false, 640, 320)

    const wrapper = await mountOperationLog()

    expect(wrapper.get('[data-testid="operation-log-search-row"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'max-sm:grid-cols-[minmax(0,1fr)_6rem_6rem]'
    ]))
    expect(wrapper.get('[data-testid="operation-log-search-field"]').classes()).not.toContain('max-sm:col-span-2')
  })

  it('loads operation logs and renders rows', async () => {
    setupCurrentApp()
    const wrapper = await mountOperationLog()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/operation', {
      params: {
        page: 1,
        page_size: 15,
        start_date: todayStartDate,
        end_date: todayEndDate,
        scope: 'all'
      }
    })
    expect(wrapper.text()).toContain('账户管理')
    expect(wrapper.text()).toContain('卡密管理')
    expect(wrapper.text()).toContain('超级管理')
    expect(wrapper.text()).not.toContain('管理员 #admin-1')
    expect(wrapper.findComponent(UserIdentity).props('seed')).toBe('admin-1')
    expect(wrapper.text()).toContain('重置密码')
    expect(wrapper.text()).toContain('生成')
    expect(wrapper.text()).toContain('重置账户密码')
    expect(wrapper.text()).toContain('目标ID: admin-1')
    expect(wrapper.text()).toContain('127.0.0.1 [广西玉林]')
    expect(wrapper.text()).toContain('成功')
    expect(wrapper.text()).toContain('失败')
    expect(wrapper.text()).toContain('共 32 条记录')
    expect(wrapper.text()).toContain('当前第 1 / 3 页')
    const actionType = wrapper.get('[data-testid="operation-log-action-type"]')
    expect(actionType.classes()).toEqual(expect.arrayContaining(['mx-auto', 'w-fit', 'max-w-full', 'justify-center', 'gap-1']))
    expect(actionType.get('span').classes()).toContain('text-left')
    for (const [selectId, labelId, triggerTestId] of [
      ['operation-scope-filter-mobile', 'operation-scope-filter-mobile-label', 'operation-log-scope-filter-select'],
      ['operation-scope-filter-desktop', 'operation-scope-filter-desktop-label', 'operation-log-scope-filter-select-desktop'],
      ['operation-module-filter-mobile', 'operation-module-filter-mobile-label', 'operation-log-module-filter-select'],
      ['operation-module-filter-desktop', 'operation-module-filter-desktop-label', 'operation-log-module-filter-select-desktop'],
      ['operation-action-group-filter-mobile', 'operation-action-group-filter-mobile-label', 'operation-log-action-group-filter-select'],
      ['operation-action-group-filter-desktop', 'operation-action-group-filter-desktop-label', 'operation-log-action-group-filter-select-desktop'],
      ['operation-level-filter', 'operation-level-filter-label', 'operation-log-level-filter-select'],
      ['operation-date-filter', 'operation-date-filter-label', 'operation-log-date-filter-select'],
    ]) {
      expect(wrapper.get(`#${selectId}`).attributes('id')).toBe(selectId)
      expect(wrapper.get(`label[for="${selectId}"]`).attributes('for')).toBe(selectId)
      expect(wrapper.get(`[data-testid="${triggerTestId}"]`).attributes('aria-labelledby')).toBe(labelId)
      expect(wrapper.get(`[data-testid="${triggerTestId}"]`).classes()).toContain('app-control-panel')
    }
    expect(searchInput(wrapper).classes()).toContain('app-control-panel')
    expect(wrapper.find('p[title="重置账户密码"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="operation-log-detail-tooltip"]').exists()).toBe(true)
  })

  it('shows an agent operator as 游商 with the agent name and labels his actions', async () => {
    setupCurrentApp()
    mockLogResponses([{
      ...logs[0]!,
      log_id: 'log-agent-fetch',
      module: 'supply_order',
      action: 'fetch_codes',
      detail: '取卡号 8 张：供货单 SUP-1',
      operator_role: 'agent',
      operator_username: 'east-agent',
      operator_display_name: '华东总代',
    }], 1)

    const wrapper = await mountOperationLog()

    expect(wrapper.text()).toContain('游商 华东总代')
    expect(wrapper.text()).toContain('供货订单')
    expect(wrapper.text()).toContain('取卡号')
    expect(wrapper.text()).not.toContain('fetch_codes')
  })

  it('labels price list changes as 商品定价 and filters by them', async () => {
    setupCurrentApp()
    mockLogResponses([{
      ...logs[0]!,
      log_id: 'log-pricing',
      app_id: 'app-1',
      module: 'pricing',
      action: 'update',
      detail: '修改价目 TIME Mont ¥30.00',
    }], 1)

    const wrapper = await mountOperationLog()

    expect(logRow(wrapper, '修改价目 TIME Mont ¥30.00').text()).toContain('商品定价')
    mockedApiGet.mockClear()
    await moduleDesktopOptions(wrapper).findAll('button').find(button => button.text() === '商品定价')!.trigger('click')
    await flushPromises()
    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/operation', { params: expect.objectContaining({ module: 'pricing' }) })
  })

  it('labels merchant config changes and line picks as 收款配置 and filters by them', async () => {
    setupCurrentApp()
    mockLogResponses([{
      ...logs[0]!,
      log_id: 'log-merchant-pick',
      app_id: '',
      module: 'merchant_config',
      action: 'pay_refs',
      detail: '绘图工坊 微信改挑 公司 A 微信',
    }], 1)

    const wrapper = await mountOperationLog()

    const row = logRow(wrapper, '绘图工坊 微信改挑 公司 A 微信')
    expect(row.text()).toContain('收款配置')
    expect(row.text()).toContain('各线挑用')
    expect(row.text()).not.toContain('pay_refs')
    mockedApiGet.mockClear()
    await moduleDesktopOptions(wrapper).findAll('button').find(button => button.text() === '收款配置')!.trigger('click')
    await flushPromises()
    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/operation', { params: expect.objectContaining({ module: 'merchant_config' }) })
  })

  it('labels store link changes as 专属链接 and a closed payment case as 结案', async () => {
    setupCurrentApp()
    mockLogResponses([
      { ...logs[0]!, log_id: 'log-link-open', module: 'store_link', action: 'open_link', detail: '给游商 张三 开了 绘图工坊 的专属链接' },
      { ...logs[0]!, log_id: 'log-link-rotate', module: 'store_link', action: 'rotate_link', detail: '换了会长在 绘图工坊 的专属链接' },
      { ...logs[0]!, log_id: 'log-link-retire', module: 'store_link', action: 'retire_link', detail: '收回了游商 张三 在 绘图工坊 的专属链接' },
      { ...logs[0]!, log_id: 'log-case', app_id: '', module: 'pay_case', action: 'resolve', detail: '结案收款差异：渠道已原路退回' },
    ], 4)

    const wrapper = await mountOperationLog()

    for (const [detail, label] of [
      ['给游商 张三 开了 绘图工坊 的专属链接', '开链接'],
      ['换了会长在 绘图工坊 的专属链接', '换链接'],
      ['收回了游商 张三 在 绘图工坊 的专属链接', '收回链接'],
    ] as const) {
      const row = logRow(wrapper, detail)
      expect(row.text()).toContain('专属链接')
      expect(row.text()).toContain(label)
    }
    const caseRow = logRow(wrapper, '结案收款差异：渠道已原路退回')
    expect(caseRow.text()).toContain('结案')
    expect(caseRow.text()).not.toContain('resolve')
  })

  it('narrows to one organization from its link and shows its enterprise admins', async () => {
    setupCurrentApp()
    route.query = { org: 'org-lab' }
    mockLogResponses([{
      ...logs[0]!,
      log_id: 'log-org-admin',
      module: 'enterprise',
      action: 'ungrant',
      detail: '移出名单 c-1',
      operator_role: 'org_admin',
      operator_username: 'lab_admin',
    }], 1)
    const listImplementation = mockedApiGet.getMockImplementation()!
    mockedApiGet.mockImplementation((url, config) => {
      if (url === '/license/enterprises/org-lab') return Promise.resolve({ data: { name: '星辰工作室' } })
      return listImplementation(url, config)
    })

    const wrapper = await mountOperationLog()

    const listCall = mockedApiGet.mock.calls.filter(([url]) => url === 'logs/operation').pop()
    expect((listCall?.[1] as { params: Record<string, unknown> }).params).toMatchObject({ organization_id: 'org-lab' })
    expect((listCall?.[1] as { params: Record<string, unknown> }).params.start_date).toBeUndefined()
    expect(wrapper.get('[data-testid="operation-log-organization-filter"]').text()).toContain('只看 星辰工作室 的记录')
    expect(wrapper.text()).toContain('企业管理 lab_admin')
    expect(wrapper.text()).toContain('企业用户')
    expect(wrapper.text()).toContain('移出名单')
    expect(wrapper.text()).not.toContain('ungrant')

    await wrapper.get('[data-testid="operation-log-organization-clear"]').trigger('click')
    expect(routerMocks.replace).toHaveBeenCalledWith({ query: {} })
  })

  it('renders compact mobile operation cards with a single expanded detail', async () => {
    setupCurrentApp()
    setListViewport(false)
    const wrapper = await mountOperationLog()

    const cards = wrapper.findAll('[data-testid="operation-log-mobile-card"]')
    expect(cards).toHaveLength(2)
    const firstCard = cards[0]!
    const secondCard = cards[1]!
    expect(firstCard.classes()).toContain('app-content-panel')
    expect(firstCard.classes()).toContain('xl:hidden')
    expect(firstCard.text()).toContain('重置账户密码')
    expect(firstCard.text()).toContain('超级管理')
    expect(firstCard.text()).toContain('重置密码')
    expect(firstCard.text()).toContain('成功')
    expect(firstCard.text()).not.toContain('目标 ID')
    const actions = firstCard.get('[data-testid="operation-log-mobile-actions"]')
    expect(actions.classes()).toEqual(expect.arrayContaining(['flex-col', 'items-center']))
    expect(actions.find('[data-testid="operation-log-mobile-detail-button"]').exists()).toBe(true)
    const firstCardTrigger = firstCard.get('[data-testid="operation-log-mobile-card-trigger"]')
    expect(firstCardTrigger.element.tagName).toBe('BUTTON')

    await firstCardTrigger.trigger('click')
    expect(firstCard.text()).toContain('目标 ID')
    expect(firstCard.text()).toContain('127.0.0.1')

    await secondCard.get('[data-testid="operation-log-mobile-card-trigger"]').trigger('click')
    expect(firstCard.text()).not.toContain('目标 ID')
    expect(secondCard.text()).toContain('权限不足')
  })

  it('mounts only the list structure for the active viewport', async () => {
    setupCurrentApp()
    const desktopWrapper = await mountOperationLog()

    expect(desktopWrapper.findAll('tbody tr')).toHaveLength(logs.length)
    expect(desktopWrapper.findAll('[data-testid="operation-log-mobile-card"]')).toHaveLength(0)

    desktopWrapper.unmount()
    setListViewport(false)
    const mobileWrapper = await mountOperationLog()

    expect(mobileWrapper.findAll('[data-testid="operation-log-mobile-card"]')).toHaveLength(logs.length)
    expect(mobileWrapper.findAll('tbody tr')).toHaveLength(0)
  })

  it('uses aligned operation cards on compact desktop while retaining the wide table', async () => {
    setListViewport(true, 640, 990)
    setupCurrentApp()
    const compactWrapper = await mountOperationLog()

    const compactCards = compactWrapper.findAll('[data-testid="operation-log-compact-card"]')
    expect(compactCards).toHaveLength(logs.length)
    expect(compactCards[0]!.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:block', 'xl:hidden']))
    expect(compactCards[0]!.text()).toContain('内容')
    expect(compactWrapper.get('[data-testid="operation-log-mobile-actions"]').classes()).toContain('sm:hidden')
    expect(compactWrapper.findAll('tbody tr')).toHaveLength(0)
    compactWrapper.unmount()

    setListViewport(true, 640, 1280)
    setupCurrentApp()
    const wideWrapper = await mountOperationLog()

    expect(wideWrapper.findAll('[data-testid="operation-log-compact-card"]')).toHaveLength(0)
    expect(wideWrapper.findAll('tbody tr')).toHaveLength(logs.length)
  })

  it('adapts operation log toolbar actions and filters by viewport', async () => {
    setupCurrentApp()
    const wrapper = await mountOperationLog()

    const exportButton = teleportedButtonByText('导出')
    const refreshButton = teleportedButtonByText('刷新')
    expect(exportButton.classList.contains('hidden')).toBe(true)
    expect(exportButton.classList.contains('sm:inline-flex')).toBe(true)
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)

    const mobileExportButton = filterActionButtonByLabel('导出操作日志')
    expect(mobileExportButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileExportButton.classList.contains('w-8')).toBe(true)
    expect(mobileExportButton.textContent?.trim()).toBe('')

    expect(scopeDesktopTrigger(wrapper).classes()).toEqual(expect.arrayContaining(['w-24', 'shrink-0', 'xl:w-auto']))
    expect(moduleDesktopTrigger(wrapper).classes()).toEqual(expect.arrayContaining(['w-24', 'shrink-0', 'xl:w-auto']))
    expect(wrapper.get('[data-testid="operation-log-level-filter-select"]').classes()).toEqual(expect.arrayContaining(['sm:hidden', 'w-24']))
    expect(wrapper.get('[data-testid="operation-log-date-filter-select"]').classes()).toEqual(expect.arrayContaining(['sm:hidden', 'w-24']))
    expect(wrapper.get('[data-testid="operation-log-level-filter-chip-error"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="operation-log-level-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="operation-log-level-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    expect(wrapper.get('[data-testid="operation-log-date-filter-chip-week"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="operation-log-date-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="operation-log-date-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
  })

  it('expands the mobile export action when no application exists', async () => {
    const appStore = useAppStore()
    appStore.apps = []
    appStore.setCurrentApp(null)

    await mountOperationLog()

    const mobileExportButton = filterActionButtonByLabel('导出操作日志')
    expect(mobileExportButton.classList.contains('w-full')).toBe(true)
    expect(mobileExportButton.classList.contains('w-8')).toBe(false)
  })

  it('keeps the mobile export action disabled when the current log result is empty', async () => {
    setupCurrentApp(null)
    mockLogResponses([], 0)

    await mountOperationLog()

    const mobileExportButton = filterActionButtonByLabel('导出操作日志')
    expect(mobileExportButton.disabled).toBe(true)
  })

  it('moves scope and module filters before export on compact desktop', async () => {
    setListViewport(true, 640, 990)
    setupCurrentApp()
    const wrapper = await mountOperationLog()

    const exportButton = teleportedButtonByText('导出')
    const compactScopeFilter = document.querySelector<HTMLElement>('#page-header-actions [data-testid="operation-log-compact-scope-filter-select"]')
    const compactModuleFilter = document.querySelector<HTMLElement>('#page-header-actions [data-testid="operation-log-compact-module-filter-select"]')

    expect(compactScopeFilter).not.toBeNull()
    expect(compactModuleFilter).not.toBeNull()
    expect(compactScopeFilter?.classList.contains('xl:hidden')).toBe(true)
    expect(compactModuleFilter?.classList.contains('xl:hidden')).toBe(true)
    expect(compactScopeFilter?.classList.contains('app-control-panel')).toBe(true)
    expect(compactModuleFilter?.classList.contains('app-control-panel')).toBe(true)
    expect(compactScopeFilter!.compareDocumentPosition(compactModuleFilter!) & Node.DOCUMENT_POSITION_FOLLOWING)
      .toBe(Node.DOCUMENT_POSITION_FOLLOWING)
    expect(compactModuleFilter!.compareDocumentPosition(exportButton) & Node.DOCUMENT_POSITION_FOLLOWING)
      .toBe(Node.DOCUMENT_POSITION_FOLLOWING)
    expect(scopeDesktopTrigger(wrapper).classes()).toContain('xl:flex')
    expect(moduleDesktopTrigger(wrapper).classes()).toContain('xl:flex')
  })

  it('keeps operation log mobile result and date filters beside the search field', async () => {
    setupCurrentApp()
    const wrapper = await mountOperationLog()

    expect(wrapper.get('[data-testid="operation-log-filters"]').classes()).toEqual(expect.arrayContaining([
      'space-y-2',
      'sm:flex',
      'sm:space-y-0'
    ]))
    expect(wrapper.get('[data-testid="operation-log-scope-row"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-2',
      'sm:contents'
    ]))
    expect(wrapper.get('[data-testid="operation-log-search-row"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'max-sm:grid-cols-[minmax(0,1fr)_6rem_6rem]',
      'sm:contents'
    ]))
    expect(wrapper.get('[data-testid="operation-log-search-field"]').classes()).not.toContain('max-sm:col-span-2')

    expect(wrapper.get('[data-testid="operation-log-scope-filter-select"]').classes()).toEqual(expect.arrayContaining(['w-full', 'sm:hidden']))
    expect(wrapper.get('[data-testid="operation-log-module-filter-select"]').classes()).toEqual(expect.arrayContaining(['w-full', 'sm:hidden']))
    expect(scopeDesktopTrigger(wrapper).classes()).toEqual(expect.arrayContaining(['hidden', 'xl:flex']))
    expect(moduleDesktopTrigger(wrapper).classes()).toEqual(expect.arrayContaining(['hidden', 'xl:flex']))
    expect(scopeDesktopOptions(wrapper).classes()).toEqual(expect.arrayContaining(['hidden', 'xl:block']))
    expect(moduleDesktopOptions(wrapper).classes()).toEqual(expect.arrayContaining(['hidden', 'xl:block']))
    expect(wrapper.get('[data-testid="operation-log-scope-filter-content"]').classes()).toEqual(expect.arrayContaining(['min-w-0', 'max-w-[--reka-select-trigger-width]']))
    expect(wrapper.get('[data-testid="operation-log-module-filter-content"]').classes()).toEqual(expect.arrayContaining(['min-w-0', 'max-w-[--reka-select-trigger-width]']))
  })

  it('groups operation filters into sensitive audit categories', async () => {
    setupCurrentApp()
    const wrapper = await mountOperationLog()

    expect(wrapper.get('[data-testid="operation-log-action-group-filter-select"]').classes()).toEqual(expect.arrayContaining(['w-full', 'sm:hidden']))
    expect(wrapper.get('[data-testid="operation-log-action-group-filter-select-desktop"]').classes()).toEqual(expect.arrayContaining(['hidden', 'xl:flex']))
    expect(actionGroupDesktopOptions(wrapper).findAll('button').map(button => button.text())).toEqual([
      '全部操作', '数据变更', '账号与权限', '密钥与令牌', '支付与履约', '系统与配置'
    ])
  })

  it('reloads logs with keyword module level and date filters', async () => {
    setupCurrentApp()
    const wrapper = await mountOperationLog()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('商品')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/operation', {
      params: {
        page: 1,
        page_size: 15,
        start_date: todayStartDate,
        end_date: todayEndDate,
        scope: 'all',
        keyword: '商品'
      }
    })

    await moduleDesktopOptions(wrapper).findAll('button').find(button => button.text() === '卡密管理')!.trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/operation', {
      params: expect.objectContaining({
        scope: 'all',
        module: 'card',
        keyword: '商品'
      })
    })

    await actionGroupDesktopOptions(wrapper).findAll('button').find(button => button.text() === '密钥与令牌')!.trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/operation', {
      params: expect.objectContaining({
        scope: 'all',
        module: 'card',
        action_group: 'secrets_tokens',
        keyword: '商品'
      })
    })

    await wrapper.get('[data-testid="operation-log-level-filter-chip-error"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/operation', {
      params: expect.objectContaining({
        scope: 'all',
        module: 'card',
        level: 'error',
        keyword: '商品'
      })
    })

    await wrapper.get('[data-testid="operation-log-date-filter-chip-week"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/operation', {
      params: expect.objectContaining({
        start_date: todayStartDate,
        end_date: todayEndDate,
        scope: 'all',
        module: 'card',
        level: 'error',
        keyword: '商品'
      })
    })
  })

  it('loads next page from pagination', async () => {
    setupCurrentApp()
    const wrapper = await mountOperationLog()
    mockedApiGet.mockClear()

    const buttons = wrapper.findAll('button')
    const nextButton = buttons[buttons.length - 1]
    if (!nextButton) throw new Error('Next page button not found')
    await nextButton.trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/operation', {
      params: {
        page: 2,
        page_size: 15,
        start_date: todayStartDate,
        end_date: todayEndDate,
        scope: 'all'
      }
    })
  })

  it('loads current app and global log scopes', async () => {
    setupCurrentApp()
    const wrapper = await mountOperationLog()
    mockedApiGet.mockClear()

    await scopeDesktopOptions(wrapper).findAll('button').find(button => button.text() === '当前应用')!.trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/operation', {
      params: expect.objectContaining({
        scope: 'app',
        app_id: 'app-1'
      })
    })

    await scopeDesktopOptions(wrapper).findAll('button').find(button => button.text() === '全局操作')!.trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/operation', {
      params: expect.not.objectContaining({
        app_id: expect.any(String)
      })
    })
    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/operation', {
      params: expect.objectContaining({
        scope: 'global'
      })
    })
  })

  it('refreshes logs successfully', async () => {
    setupCurrentApp()
    await mountOperationLog()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/operation', {
      params: expect.objectContaining({
        scope: 'all',
        page: 1,
        page_size: 15
      })
    })
    expect(toast.success).toHaveBeenCalledWith('操作日志已刷新')
  })

  it('shows operation detail dialog', async () => {
    setupCurrentApp()
    const wrapper = await mountOperationLog()

    await logRow(wrapper, '重置账户密码').find('button').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('操作详情')
    expect(wrapper.text()).toContain('日志ID: log-1')
    expect(wrapper.text()).toContain('操作人')
    expect(wrapper.text()).toContain('超级管理')
    expect(wrapper.text()).not.toContain('管理员 #admin-1')
    expect(wrapper.text()).toContain('所属模块')
    expect(wrapper.text()).toContain('账户管理')
    expect(wrapper.text()).toContain('操作类型')
    expect(wrapper.text()).toContain('重置密码')
    expect(wrapper.text()).toContain('IP地址')
    expect(wrapper.text()).toContain('127.0.0.1 [广西玉林]')
    expect(wrapper.text()).toContain('执行结果')
    expect(wrapper.text()).toContain('重置账户密码')
    expect(wrapper.text()).toContain('admin-1')
    expect(wrapper.text()).toContain('Mozilla/5.0 HexLM')

    const desktopOperator = wrapper.get('[data-testid="operation-log-detail-operator"]')
    expect(desktopOperator.classes()).toEqual(expect.arrayContaining(['items-center', 'gap-3']))
    expect(desktopOperator.find('div.flex-1').classes()).toEqual(expect.arrayContaining(['justify-between', 'gap-2']))
    expect(desktopOperator.text()).toContain('超级管理')
    expect(desktopOperator.text()).toContain('全局')

    const detailSection = wrapper.get('[data-testid="operation-log-detail-section"]')
    expect(detailSection.classes()).not.toContain('pt-9')
    expect(detailSection.classes()).toContain('py-3')
    expect(wrapper.get('[data-testid="operation-log-detail-value"]').classes()).toContain('pr-24')

    const targetSection = wrapper.get('[data-testid="operation-log-target-section"]')
    expect(targetSection.classes()).not.toContain('pt-9')
    expect(wrapper.get('[data-testid="operation-log-target-value"]').classes()).toContain('pr-20')

    const userAgentSection = wrapper.get('[data-testid="operation-log-user-agent-section"]')
    expect(userAgentSection.classes()).toContain('pt-9')
    expect(userAgentSection.classes()).not.toContain('py-3')
    expect(wrapper.get('[data-testid="operation-log-user-agent-value"]').classes()).not.toContain('pr-28')

    const desktopUserAgent = wrapper.get('[data-testid="operation-log-desktop-user-agent-value"]')
    expect(desktopUserAgent.classes()).toEqual(expect.arrayContaining(['max-h-24', 'overflow-y-auto', 'font-mono']))
  })

  it('exports logs as csv', async () => {
    setupCurrentApp()
    await mountOperationLog()
    mockedApiGet.mockClear()

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/operation', {
      params: {
        page: 1,
        page_size: 100,
        start_date: todayStartDate,
        end_date: todayEndDate,
        scope: 'all'
      }
    })
    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob))
    expect(clickSpy).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:operation-logs')
    expect(toast.success).toHaveBeenCalledWith('已导出 2 条操作日志')
  })

  it('shows initial load error and stale data on refresh failure', async () => {
    setupCurrentApp()
    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '日志失败' } } })

    const wrapper = await mountOperationLog()

    expect(wrapper.text()).toContain('操作日志加载失败')
    expect(wrapper.text()).toContain('日志失败')
    expect(toast.error).toHaveBeenCalledWith('日志失败')
    wrapper.unmount()
    document.body.innerHTML = '<div id="page-header-actions"></div>'

    mockLogResponses()
    const cachedWrapper = await mountOperationLog()
    mockedApiGet.mockRejectedValue({ response: { data: { message: '刷新失败' } } })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(cachedWrapper.text()).toContain('当前显示的是上次成功加载的操作日志')
    expect(cachedWrapper.text()).toContain('刷新失败')
    expect(cachedWrapper.text()).toContain('重置账户密码')
  })

  it('reloads operation logs when current app changes', async () => {
    setupCurrentApp()
    await mountOperationLog()
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/operation', {
      params: {
        page: 1,
        page_size: 15,
        start_date: todayStartDate,
        end_date: todayEndDate,
        scope: 'all'
      }
    })
  })

  it('keeps loading all operation logs when current app is cleared', async () => {
    setupCurrentApp()
    const wrapper = await mountOperationLog()
    expect(wrapper.text()).toContain('重置账户密码')
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp(null)
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/operation', {
      params: {
        page: 1,
        page_size: 15,
        start_date: todayStartDate,
        end_date: todayEndDate,
        scope: 'all'
      }
    })
    expect(wrapper.text()).toContain('重置账户密码')
    expect(teleportedButtonByText('刷新').hasAttribute('disabled')).toBe(false)
    expect(teleportedButtonByText('导出').hasAttribute('disabled')).toBe(false)
  })

  it('expands compact desktop operation cards on chevron or card click without triggering detail dialog', async () => {
    setListViewport(true, 640, 990)
    setupCurrentApp()
    const wrapper = await mountOperationLog()

    const compactCards = wrapper.findAll('[data-testid="operation-log-compact-card"]')
    expect(compactCards).toHaveLength(2)
    const firstCard = compactCards[0]!
    const secondCard = compactCards[1]!
    const firstToggle = firstCard.get('[data-testid="operation-log-compact-toggle-button"]')

    expect(firstToggle.attributes('aria-expanded')).toBe('false')
    expect(firstCard.text()).not.toContain('目标 ID')

    await firstToggle.trigger('click')
    expect(firstToggle.attributes('aria-expanded')).toBe('true')
    expect(firstCard.text()).toContain('目标 ID')
    expect(firstCard.text()).toContain('127.0.0.1')

    // Clicking the compact card's detail icon opens the dialog without collapsing the card
    await firstCard.get('button[aria-label="查看完整详情"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('日志ID: log-1')
    expect(firstToggle.attributes('aria-expanded')).toBe('true')

    // Clicking the second compact card switches expanded detail to the second entry
    await secondCard.trigger('click')
    expect(firstCard.text()).not.toContain('目标 ID')
    expect(secondCard.text()).toContain('权限不足')
  })
})
