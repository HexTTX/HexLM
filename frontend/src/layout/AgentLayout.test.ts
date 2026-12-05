/******************************************************************************
 *  File: frontend/src/layout/AgentLayout.test.ts
 *  Description: Frontend module for AgentLayout test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { readFileSync } from 'node:fs'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { markRaw } from 'vue'
import AgentLayout from './AgentLayout.vue'
import api from '@/lib/axios'
import { consumeExplicitLogout } from '@/lib/session'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'

const routerMocks = vi.hoisted(() => ({
  route: {
    path: '/agent-portal/users',
    meta: { title: '用户档案' } as Record<string, unknown>
  },
  push: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRoute: () => routerMocks.route,
  useRouter: () => ({
    push: routerMocks.push
  })
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn()
  },
  publicApi: {
    get: vi.fn()
  }
}))

vi.mock('@/components/IdenticonAvatar.vue', () => ({
  default: {
    props: ['label'],
    template: '<span>{{ label }}</span>'
  }
}))

vi.mock('@/components/ThemeToggle.vue', () => ({
  default: {
    props: ['surface'],
    template: '<button type="button">theme:{{ surface }}</button>'
  }
}))

vi.mock('@/views/Profile.vue', () => ({
  default: {
    template: '<section>代理资料内容</section>'
  }
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open" data-dialog><button type="button" data-close-dialog @click="$emit(\'update:open\', false)">关闭弹窗</button><slot /></div>'
  },
  DialogScrollContent: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<button type="button"><slot /></button>' },
  DropdownMenuSeparator: { template: '<hr />' },
  DropdownMenuTrigger: { template: '<div><slot /></div>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: {
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<div data-select><slot /><button type="button" data-select-app @click="$emit(\'update:modelValue\', \'app-2\')">select-app</button></div>'
  },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], template: '<button type="button" :data-value="value"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/tabs', () => ({
  Tabs: { props: ['modelValue'], template: '<div data-tabs="true"><slot /></div>' },
  TabsList: { template: '<div><slot /></div>' },
  TabsTrigger: { props: ['value'], template: '<button type="button" :data-value="value"><slot /></button>' }
}))

vi.mock('@/components/ui/tooltip', () => ({
  Tooltip: { template: '<div><slot /></div>' },
  TooltipContent: { template: '<span><slot /></span>' },
  TooltipProvider: { template: '<div><slot /></div>' },
  TooltipTrigger: { template: '<div><slot /></div>' }
}))

const mockedApiGet = vi.mocked(api.get)
const TestRouteComponent = {
  template: '<section data-agent-route-content>agent page content</section>'
}

async function mountAgentLayout() {
  const wrapper = mount(AgentLayout, {
    attachTo: document.body,
    global: {
      stubs: {
        RouterView: {
          data: () => ({
            route: { fullPath: '/agent-portal/users' },
            routeComponent: markRaw(TestRouteComponent)
          }),
          template: '<main data-router-view><slot v-bind="{ Component: routeComponent, route }" /></main>'
        },
        transition: {
          props: ['name', 'mode'],
          template: '<div data-testid="agent-route-transition" :data-name="name" :data-mode="mode"><slot /></div>'
        }
      }
    }
  })
  await flushPromises()
  return wrapper
}

function setupStores() {
  const userStore = useUserStore()
  userStore.setLogin('agent-token', {
    id: 'agent-1',
    username: 'agent',
    role: 'agent',
    email: 'agent@example.com'
  })
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function stubPhoneViewport() {
  vi.stubGlobal('matchMedia', vi.fn((query: string) => ({
    matches: query === '(max-width: 639px)',
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  })))
}

function stubCompactDesktopViewport() {
  vi.stubGlobal('matchMedia', vi.fn((query: string) => ({
    matches: query === '(min-width: 640px) and (max-width: 1279px)',
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  })))
}

function dispatchTouchEvent(target: HTMLElement, type: 'touchstart' | 'touchend', touches: { clientX: number, clientY: number }[]) {
  const event = new Event(type, { bubbles: true, cancelable: true })
  Object.defineProperties(event, {
    touches: { value: type === 'touchstart' ? touches : [] },
    changedTouches: { value: type === 'touchend' ? touches : [] },
  })
  target.dispatchEvent(event)
  return event
}

describe('AgentLayout', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = ''
    routerMocks.route.path = '/agent-portal/users'
    routerMocks.route.meta = { title: '用户档案' }
    routerMocks.push.mockClear()
    mockedApiGet.mockResolvedValue({
      data: [
        { app_id: 'app-1', name: 'Agent App', status: 'active' },
        { app_id: 'app-2', name: 'Second Agent App', status: 'inactive' }
      ]
    })
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true }))
    setupStores()
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('renders agent navigation tabs app selector and layout action targets', async () => {
    const wrapper = await mountAgentLayout()
    const appStore = useAppStore()

    expect(wrapper.get('[data-testid="agent-profile-menu"]').classes()).toContain('w-40')
    expect(wrapper.get('[data-testid="agent-layout-header"]').classes()).toEqual(expect.arrayContaining(['min-h-12', 'md:h-12']))
    expect(wrapper.find('.app-shell').exists()).toBe(true)
    const visualBackdrop = wrapper.get('[data-testid="agent-layout-shell"] > .app-shell-visual-backdrop')
    expect(visualBackdrop.classes()).toEqual(expect.arrayContaining(['z-background', 'pointer-events-none']))
    expect(wrapper.get('[data-testid="agent-layout-shell"] > main').classes()).toEqual(expect.arrayContaining(['relative', 'z-content']))
    expect(wrapper.find('.layout-background').exists()).toBe(true)
    expect(wrapper.find('.floating-hexagon').exists()).toBe(true)
    expect(wrapper.get('aside').classes()).toContain('z-navigation')
    expect(wrapper.get('[data-testid="agent-layout-header"]').classes()).toContain('z-navigation')
    expect(mockedApiGet).toHaveBeenCalledWith('/agent/apps')
    expect(wrapper.text()).toContain('授权体系')
    expect(wrapper.text()).toContain('用户档案')
    expect(wrapper.text()).toContain('卡密管理')
    expect(wrapper.text()).toContain('Agent App')
    expect(wrapper.text()).toContain('Agent Portal Active')
    expect(wrapper.find('#app-filter-actions').exists()).toBe(true)
    expect(wrapper.find('#page-header-actions').exists()).toBe(true)
    expect(wrapper.find('#page-footer-actions').exists()).toBe(true)
    expect(wrapper.get('#page-footer-actions').classes()).not.toContain('peer')
    const mobileFooterBrand = wrapper.get('[data-testid="agent-layout-mobile-footer-brand"]')
    expect(mobileFooterBrand.text()).toContain('HexLM')
    expect(mobileFooterBrand.classes()).toContain('sm:hidden')
    expect(mobileFooterBrand.classes()).not.toContain('peer-[&:not(:empty)]:hidden')
    expect(mobileFooterBrand.find('svg').classes()).toEqual(expect.arrayContaining(['w-7', 'h-7', 'animate-heartbeat']))
    expect(wrapper.get('[data-app-filter-row]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'max-w-full',
      'xl:w-auto'
    ]))
    expect(wrapper.get('[data-app-select-shell]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'flex-1',
      'xl:flex-none'
    ]))
    expect(wrapper.get('[data-app-select-shell] label').attributes('for')).toBe('agent-app-selector')
    expect(wrapper.get('[data-app-select-shell] label').attributes('id')).toBe('agent-app-selector-label')
    expect(wrapper.get('[data-app-select-shell] button').attributes('id')).toBe('agent-app-selector')
    expect(wrapper.get('[data-app-select-shell] button').attributes('aria-labelledby')).toBe('agent-app-selector-label')
    expect(wrapper.get('[data-app-select-shell] button').classes()).toEqual(expect.arrayContaining([
      'app-control-panel',
      'h-8',
      'text-xs',
    ]))
    expect(wrapper.get('#app-filter-actions').classes()).toEqual(expect.arrayContaining([
      'empty:hidden',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('[data-page-tabs-list]').classes()).toEqual(expect.arrayContaining([
      'app-control-panel',
      'grid',
      'w-full',
      'grid-cols-2',
      'p-[3px]',
      'sm:max-xl:grid',
      'sm:max-xl:w-full',
      'xl:inline-flex',
      'xl:w-auto',
      'xl:min-w-max'
    ]))
    expect(wrapper.text()).toContain('theme:agent')
    expect(appStore.currentAppId).toBe('app-1')

    await wrapper.get('[data-select-app]').trigger('click')
    expect(appStore.currentAppId).toBe('app-2')
  })

  it('exposes a phone portrait module dropdown without a hamburger', async () => {
    const wrapper = await mountAgentLayout()

    const shell = wrapper.get('[data-testid="agent-layout-shell"]')
    expect(shell.classes()).toContain('h-dvh')

    const header = wrapper.get('[data-testid="agent-layout-header"]')
    expect(header.classes()).toContain('min-h-12')
    expect(header.classes()).toContain('h-auto')
    expect(header.get(':scope > div > div:first-child').classes()).toContain('md:gap-2')
    expect(header.get(':scope > div > div:first-child').classes()).not.toContain('md:space-x-2')

    expect(wrapper.find('button[aria-label="切换到授权体系"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="agent-mobile-menu-trigger"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="agent-mobile-menu-panel"]').exists()).toBe(false)

    const footerBadge = wrapper.get('[data-testid="agent-layout-footer-badge"]')
    expect(footerBadge.classes()).toContain('hidden')
    expect(footerBadge.classes()).toContain('sm:flex')
  })

  it('fills the remaining compact desktop width with agent page tabs', async () => {
    stubCompactDesktopViewport()
    const wrapper = await mountAgentLayout()
    const tabs = wrapper.get('[data-page-tabs-list]')

    expect(tabs.classes()).toEqual(expect.arrayContaining([
      'sm:max-xl:grid',
      'sm:max-xl:w-full',
      'xl:inline-flex',
      'xl:w-auto',
      'xl:min-w-max'
    ]))
    expect(tabs.classes()).not.toContain('sm:inline-flex')
    expect(tabs.classes()).not.toContain('sm:w-auto')
    expect(tabs.classes()).not.toContain('sm:min-w-max')
  })

  it('keeps the desktop agent sidebar hidden below md without changing its md layout', async () => {
    const wrapper = await mountAgentLayout()
    const sidebar = wrapper.get('aside')

    expect(sidebar.classes()).toEqual(expect.arrayContaining(['hidden', 'md:flex']))
  })

  it('uses a shared sliding indicator for the active desktop agent sidebar item', async () => {
    const wrapper = await mountAgentLayout()
    const indicator = wrapper.get('[data-testid="agent-sidebar-indicator"]')
    const activeItem = wrapper.get('button[aria-label="授权体系"]')

    expect(indicator.classes()).toEqual(expect.arrayContaining(['hexlm-sidebar-indicator', 'rounded-md', 'shadow-sm']))
    expect(indicator.attributes('style')).toMatch(/--hexlm-sidebar-active-index:\s*1/)
    expect(activeItem.classes()).toContain('hexlm-sidebar-trigger')
    expect(activeItem.classes()).toContain('text-primary-foreground')
    expect(activeItem.classes()).not.toContain('bg-primary')
    expect(wrapper.get('nav.hexlm-sidebar-nav').get('[aria-hidden="true"]').element).toBe(indicator.element)
  })

  it('uses the shared route transition with a desktop fade on first entry', async () => {
    const wrapper = await mountAgentLayout()
    const transition = wrapper.get('[data-testid="agent-route-transition"]')
    const routeLayer = wrapper.get('[data-testid="agent-route-layer"]')
    const source = readFileSync('src/layout/AgentLayout.vue', 'utf8')

    expect(transition.attributes('data-name')).toBe('page-fade')
    expect(transition.attributes('data-mode')).toBe('out-in')
    expect(routeLayer.classes()).toEqual(expect.arrayContaining([
      'absolute', 'inset-0', 'flex', 'min-h-0', 'flex-col'
    ]))
    expect(source).toContain(':key="routeRecord.meta?.preserveQueryState ? routeRecord.path : routeRecord.fullPath"')
  })

  it('drops the app selector and the control row on a paused page', async () => {
    // A page that would read a line, paused: the selector goes with it.
    routerMocks.route.path = '/agent-portal/sales'
    routerMocks.route.meta = { title: '销售流水', paused: true }
    const wrapper = await mountAgentLayout()

    expect(wrapper.find('[data-app-filter-row]').exists()).toBe(false)
    expect(wrapper.get('#page-header-actions').element.parentElement?.classList).toContain('hidden')
  })

  it('keeps the line selector on the sales ledger and leaves it off the commissions, which span lines', async () => {
    routerMocks.route.path = '/agent-portal/sales'
    routerMocks.route.meta = { title: '销售流水' }
    const sales = await mountAgentLayout()
    expect(sales.find('[data-app-filter-row]').exists()).toBe(true)
    expect(sales.text()).toContain('我的佣金')
    expect(sales.text()).not.toContain('资金明细')
    sales.unmount()

    routerMocks.route.path = '/agent-portal/commissions'
    routerMocks.route.meta = { title: '我的佣金' }
    const commissions = await mountAgentLayout()
    expect(commissions.find('[data-app-filter-row]').exists()).toBe(false)
    expect(commissions.find('[data-page-tabs-list]').exists()).toBe(true)
  })

  it('shows the wholesale price list to wholesalers only, and wholesale orders to every agent', async () => {
    routerMocks.route.path = '/agent-portal/wholesale'
    routerMocks.route.meta = { title: '批发订单' }
    const promoter = await mountAgentLayout()
    // One page left in the section: no tabs, but the line selector stays.
    expect(promoter.find('[data-page-tabs-list]').exists()).toBe(false)
    expect(promoter.text()).not.toContain('批发价目')
    expect(promoter.find('[data-app-filter-row]').exists()).toBe(true)
    promoter.unmount()

    useUserStore().setLogin('agent-token', { id: 'agent-1', username: 'agent', role: 'agent', agent_kind: 'Wholesaler' })
    const wholesaler = await mountAgentLayout()
    expect(wholesaler.text()).toContain('批发订单')
    expect(wholesaler.text()).toContain('批发价目')
  })

  it('shows the appeals page only to agents granted appeal intake', async () => {
    const plain = await mountAgentLayout()
    expect(plain.text()).not.toContain('申诉处理')
    expect(plain.get('[data-page-tabs-list]').classes()).toContain('grid-cols-2')
    plain.unmount()

    useUserStore().setLogin('agent-token', { id: 'agent-1', username: 'agent', role: 'agent', granted_cfg: ['AppealIntake'] })
    const granted = await mountAgentLayout()
    expect(granted.text()).toContain('申诉处理')
    expect(granted.get('[data-page-tabs-list]').classes()).toContain('grid-cols-3')
  })

  it('loads apps and renders the line selector when opening /agent-portal/appeals directly', async () => {
    routerMocks.route.path = '/agent-portal/appeals'
    routerMocks.route.meta = { title: '申诉处理' }
    useUserStore().setLogin('agent-token', { id: 'agent-1', username: 'agent', role: 'agent', granted_cfg: ['AppealIntake'] })
    mockedApiGet.mockClear()

    const wrapper = await mountAgentLayout()
    const appStore = useAppStore()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/apps')
    expect(wrapper.find('[data-app-filter-row]').exists()).toBe(true)
    expect(appStore.currentAppId).toBe('app-1')
  })

  it('navigates through agent sidebar parent items and child tabs', async () => {
    const wrapper = await mountAgentLayout()

    await wrapper.get('button[aria-label="营销商城"]').trigger('click')
    await flushPromises()
    expect(routerMocks.push).toHaveBeenCalledWith('/agent-portal/wholesale')

    await buttonByText(wrapper, '卡密管理').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/agent-portal/cards')
  })

  it('navigates to the adjacent child tab after a phone content-area right swipe', async () => {
    routerMocks.route.path = '/agent-portal/cards'
    routerMocks.route.meta = { title: '卡密管理' }
    stubPhoneViewport()
    const wrapper = await mountAgentLayout()
    const routeStage = wrapper.get('[data-testid="agent-route-stage"]').element as HTMLElement

    const startEvent = dispatchTouchEvent(routeStage, 'touchstart', [{ clientX: 100, clientY: 90 }])
    const endEvent = dispatchTouchEvent(routeStage, 'touchend', [{ clientX: 200, clientY: 102 }])

    expect(routerMocks.push).toHaveBeenCalledWith('/agent-portal/users')
    expect(startEvent.defaultPrevented).toBe(false)
    expect(endEvent.defaultPrevented).toBe(false)
  })

  it('opens agent profile dialog and returns to agent dashboard when closed', async () => {
    routerMocks.route.path = '/agent-portal/profile'
    routerMocks.route.meta = { title: '个人资料' }
    const wrapper = await mountAgentLayout()

    expect(wrapper.text()).toContain('代理资料内容')

    await wrapper.get('[data-close-dialog]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/agent-portal/dashboard')
  })

  it('clears local agent session when the logout request remains pending', async () => {
    localStorage.setItem('csrf_token', 'agent-csrf')
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise(() => undefined)))
    const wrapper = await mountAgentLayout()
    const userStore = useUserStore()
    const appStore = useAppStore()

    await buttonByText(wrapper, '退出登录').trigger('click')
    await flushPromises()

    expect(fetch).toHaveBeenCalledWith('/auth/logout', expect.objectContaining({
      method: 'POST',
      credentials: 'include',
      headers: expect.objectContaining({
        Authorization: 'Bearer agent-token',
        'X-CSRF-Token': 'agent-csrf'
      })
    }))
    expect(userStore.token).toBe('')
    expect(userStore.user).toBeNull()
    expect(appStore.apps).toEqual([])
    expect(routerMocks.push).toHaveBeenCalledWith('/login')
    expect(consumeExplicitLogout()).toBe(true)
  })
})
