/******************************************************************************
 *  File: frontend/src/layout/MainLayout.test.ts
 *  Description: Frontend module for MainLayout test, with helpers and types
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
import MainLayout from './MainLayout.vue'
import api from '@/lib/axios'
import { consumeExplicitLogout } from '@/lib/session'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'

const prefetchMocks = vi.hoisted(() => ({
  prefetchAdminRoute: vi.fn(),
  preloadAdminRouteComponents: vi.fn(),
  cancelAdminRoutePrefetch: vi.fn(),
  clearAdminRoutePrefetch: vi.fn()
}))

const routerMocks = vi.hoisted(() => ({
  route: {
    path: '/license/users',
    meta: { title: '用户档案' } as Record<string, unknown>
  },
  push: vi.fn(),
  replace: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRoute: () => routerMocks.route,
  useRouter: () => ({
    push: routerMocks.push,
    replace: routerMocks.replace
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

vi.mock('@/lib/adminRoutePrefetch', () => prefetchMocks)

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
    template: '<section>个人资料内容</section>'
  }
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open" data-dialog><button type="button" data-close-dialog @click="$emit(\'update:open\', false)">关闭弹窗</button><slot /></div>'
  },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogScrollContent: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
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
  template: '<section data-route-content>page content</section>'
}
const mountedLayouts: ReturnType<typeof mount>[] = []

async function mountMainLayout() {
  const wrapper = mount(MainLayout, {
    attachTo: document.body,
    global: {
      stubs: {
        RouterView: {
          data: () => ({
            route: { fullPath: '/license/users' },
            routeComponent: markRaw(TestRouteComponent)
          }),
          template: '<main data-router-view><slot v-bind="{ Component: routeComponent, route }" /></main>'
        },
        transition: {
          props: ['name', 'mode'],
          template: '<div data-testid="admin-route-transition" :data-name="name" :data-mode="mode"><slot /></div>'
        }
      }
    }
  })
  mountedLayouts.push(wrapper)
  await flushPromises()
  return wrapper
}

function setupStores() {
  const userStore = useUserStore()
  userStore.setLogin('admin-token', {
    id: 'admin-1',
    username: 'admin',
    role: 'admin',
    email: 'admin@example.com'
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

function dispatchTouchEvent(target: HTMLElement, type: 'touchstart' | 'touchend', touches: { clientX: number, clientY: number }[]) {
  const event = new Event(type, { bubbles: true, cancelable: true })
  Object.defineProperties(event, {
    touches: { value: type === 'touchstart' ? touches : [] },
    changedTouches: { value: type === 'touchend' ? touches : [] },
  })
  target.dispatchEvent(event)
  return event
}

describe('MainLayout', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = ''
    routerMocks.route.path = '/license/users'
    routerMocks.route.meta = { title: '用户档案' }
    routerMocks.push.mockClear()
    prefetchMocks.prefetchAdminRoute.mockClear()
    prefetchMocks.preloadAdminRouteComponents.mockClear()
    prefetchMocks.cancelAdminRoutePrefetch.mockClear()
    prefetchMocks.clearAdminRoutePrefetch.mockClear()
    mockedApiGet.mockResolvedValue({
      data: [
        { app_id: 'app-1', name: 'Main App', status: 'active' },
        { app_id: 'app-2', name: 'Second App', status: 'inactive' }
      ]
    })
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true }))
    setupStores()
  })

  afterEach(() => {
    mountedLayouts.splice(0).forEach(wrapper => wrapper.unmount())
    vi.useRealTimers()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('renders admin navigation tabs app selector and layout action targets', async () => {
    const wrapper = await mountMainLayout()
    const appStore = useAppStore()

    expect(wrapper.find('.app-shell-visual-backdrop').exists()).toBe(true)
    expect(wrapper.get('[data-testid="admin-layout-shell"] > main').classes()).toEqual(expect.arrayContaining(['relative', 'z-content']))
    expect(wrapper.get('[data-testid="admin-layout-header"]').classes()).toEqual(expect.arrayContaining(['min-h-12', 'md:h-12']))
    expect(wrapper.get('[data-testid="admin-profile-menu"]').classes()).toContain('w-40')
    expect(mockedApiGet).toHaveBeenCalledWith('/apps')
    expect(wrapper.text()).toContain('授权体系')
    expect(wrapper.text()).toContain('用户档案')
    expect(wrapper.text()).toContain('卡密管理')
    expect(wrapper.text()).toContain('会话监控')
    expect(wrapper.text()).toContain('Main App')
    expect(wrapper.text()).not.toContain('Security Sync Active')
    expect(wrapper.find('#app-filter-actions').exists()).toBe(true)
    expect(wrapper.find('#page-header-actions').exists()).toBe(true)
    expect(wrapper.find('#page-footer-actions').exists()).toBe(true)
    expect(wrapper.get('#page-footer-actions').classes()).not.toContain('peer')
    // One centred brand on every width; the footer has no status slogan.
    const footerBrand = wrapper.get('[data-testid="admin-layout-footer-brand"]')
    expect(footerBrand.text()).toContain('HexLM')
    expect(footerBrand.classes()).not.toContain('sm:hidden')
    expect(footerBrand.classes()).not.toContain('peer-[&:not(:empty)]:hidden')
    expect(footerBrand.find('svg').classes()).toEqual(expect.arrayContaining(['w-7', 'h-7', 'animate-heartbeat']))
    expect(wrapper.get('[data-app-filter-row]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'max-w-full',
      'min-w-0',
      'sm:flex-1',
      'xl:w-auto',
      'xl:flex-none',
    ]))
    expect(wrapper.get('[data-app-select-shell]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'flex-1',
      'xl:flex-none'
    ]))
    expect(wrapper.get('[data-app-select-shell] label').attributes('for')).toBe('app-selector')
    expect(wrapper.get('[data-app-select-shell] label').attributes('id')).toBe('app-selector-label')
    expect(wrapper.get('[data-app-select-shell] button').attributes('id')).toBe('app-selector')
    expect(wrapper.get('[data-app-select-shell] button').attributes('aria-labelledby')).toBe('app-selector-label')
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
      'grid-cols-5',
      'p-[3px]',
      'sm:max-xl:grid',
      'sm:max-xl:w-full',
      'xl:inline-flex',
      'xl:w-auto',
      'xl:min-w-max'
    ]))
    expect(appStore.currentAppId).toBe('app-1')

    prefetchMocks.clearAdminRoutePrefetch.mockClear()
    await wrapper.get('[data-select-app]').trigger('click')
    expect(appStore.currentAppId).toBe('app-2')
    expect(prefetchMocks.clearAdminRoutePrefetch).toHaveBeenCalledTimes(1)
  })

  it('uses one non-interactive visual backdrop beneath admin content', async () => {
    const wrapper = await mountMainLayout()
    const backdrop = wrapper.get('[data-testid="admin-layout-shell"] > .app-shell-visual-backdrop')

    expect(wrapper.findAll('[data-testid="admin-layout-shell"] > .app-shell-visual-backdrop')).toHaveLength(1)
    expect(backdrop.attributes('aria-hidden')).toBe('true')
    expect(backdrop.classes()).toEqual(expect.arrayContaining([
      'absolute',
      'inset-0',
      'z-background',
      'pointer-events-none',
    ]))
    expect(wrapper.findAll('.layout-background')).toHaveLength(0)
    expect(wrapper.findAll('.floating-hexagon')).toHaveLength(0)
    expect(wrapper.get('[data-testid="admin-layout-shell"] > main').classes()).toContain('z-content')
    expect(wrapper.get('aside').classes()).toContain('z-navigation')
  })

  it('collapses the mobile user-profile control row when no application exists', async () => {
    mockedApiGet.mockResolvedValue({ data: [] })

    const wrapper = await mountMainLayout()
    const mobileControls = wrapper.get('#app-filter-actions').element.parentElement?.parentElement

    expect(mobileControls?.classList).toContain('max-sm:hidden')
  })

  it('collapses the mobile session-monitor control row when no application exists', async () => {
    routerMocks.route.path = '/license/monitor'
    routerMocks.route.meta = { title: '会话监控' }
    mockedApiGet.mockResolvedValue({ data: [] })

    const wrapper = await mountMainLayout()
    const mobileControls = wrapper.get('#app-filter-actions').element.parentElement?.parentElement

    expect(mobileControls?.classList).toContain('max-sm:hidden')
  })

  it('keeps a full-width mobile operation-log action row when no application exists', async () => {
    routerMocks.route.path = '/audit/logs'
    routerMocks.route.meta = { title: '操作日志' }
    mockedApiGet.mockResolvedValue({ data: [] })

    const wrapper = await mountMainLayout()
    const filterActions = wrapper.get('#app-filter-actions')
    const mobileControls = filterActions.element.parentElement?.parentElement

    expect(filterActions.classes()).toContain('w-full')
    expect(mobileControls?.classList).not.toContain('max-sm:hidden')
  })

  it('drops the app selector and the empty phone control row on a paused page', async () => {
    // No page is paused now; a made-up one under 营销商城 stands in for the next.
    routerMocks.route.path = '/market/retired'
    routerMocks.route.meta = { title: '旧页面', paused: true }

    const wrapper = await mountMainLayout()
    const controls = wrapper.get('#page-header-actions').element.parentElement

    expect(wrapper.find('[data-app-filter-row]').exists()).toBe(false)
    expect(controls?.classList).toContain('max-sm:hidden')
    expect(wrapper.text()).toContain('商品定价')
    expect(wrapper.text()).toContain('优惠活动')
  })

  it('hides the empty mobile operation-log page action row to keep the lower spacing aligned', async () => {
    routerMocks.route.path = '/audit/logs'
    routerMocks.route.meta = { title: '操作日志' }
    mockedApiGet.mockResolvedValue({ data: [] })

    const wrapper = await mountMainLayout()
    const mobileControls = wrapper.get('#app-filter-actions').element.parentElement?.parentElement

    expect(mobileControls?.classList).toContain('max-sm:[&:has(#app-filter-actions:empty)]:hidden')
  })

  it('keeps tabs stacked while placing the app selector and commands on a compact desktop row', async () => {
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

    const wrapper = await mountMainLayout()

    expect(wrapper.get('[data-testid="admin-page-toolbar"]').attributes('data-compact-desktop')).toBe('true')
    expect(wrapper.get('[data-testid="admin-page-toolbar"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'xl:flex-row',
      // The 32px header controls sit centred against the 40px page tabs, not hung from their top.
      'xl:items-center',
    ]))
    expect(wrapper.get('[data-page-tabs-list]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'sm:max-xl:grid',
      'sm:max-xl:w-full',
      'xl:inline-flex',
      'xl:w-auto',
      'xl:min-w-max',
    ]))
    expect(wrapper.get('[data-app-filter-row]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'max-w-full',
      'min-w-0',
      'sm:flex-1',
      'xl:w-auto',
      'xl:flex-none',
    ]))
    expect(wrapper.get('[data-app-select-shell]').classes()).toEqual(expect.arrayContaining([
      'flex-1',
      'xl:flex-none',
    ]))
    expect(wrapper.get('[data-app-select-shell]').find('button').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'xl:w-36',
    ]))
    expect(wrapper.get('#page-header-actions').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'sm:w-auto',
      'xl:w-auto',
      'xl:justify-end',
    ]))
  })

  it('removes compact empty-toolbar spacing for the API docs page', async () => {
    routerMocks.route.path = '/docs/api'
    routerMocks.route.meta = { title: '接口文档' }

    const wrapper = await mountMainLayout()

    expect(wrapper.get('[data-testid="admin-page-toolbar"]').classes()).toContain('max-xl:gap-0')
  })

  it('keeps the API docs compact spacing collapsed when an app is selected', async () => {
    routerMocks.route.path = '/docs/api'
    routerMocks.route.meta = { title: '接口文档' }
    mockedApiGet.mockResolvedValue({ data: [{ app_id: 'app-1', name: '主应用', status: 'active' }] })

    const appStore = useAppStore()
    appStore.setCurrentApp('app-1')
    const wrapper = await mountMainLayout()

    expect(wrapper.get('[data-testid="admin-page-toolbar"]').classes()).toContain('max-xl:gap-0')
  })

  it('lets a no-app-filter page action slot fill compact desktop toolbar space', async () => {
    routerMocks.route.path = '/system/status'
    routerMocks.route.meta = { title: '系统状态' }

    const wrapper = await mountMainLayout()

    expect(wrapper.get('#page-header-actions').classes()).toEqual(expect.arrayContaining([
      'sm:flex-1',
      'xl:flex-none',
    ]))
  })

  it('uses the active module switcher as the phone portrait navigation entry without a hamburger', async () => {
    const wrapper = await mountMainLayout()

    const shell = wrapper.get('[data-testid="admin-layout-shell"]')
    expect(shell.classes()).toContain('h-dvh')

    const header = wrapper.get('[data-testid="admin-layout-header"]')
    expect(header.classes()).toContain('min-h-12')
    expect(header.classes()).toContain('h-auto')
    expect(header.get(':scope > div > div:first-child').classes()).toContain('md:gap-2')
    expect(header.get(':scope > div > div:first-child').classes()).not.toContain('md:space-x-2')

    expect(wrapper.find('button[aria-label="切换到授权体系"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="admin-mobile-menu-trigger"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="admin-mobile-menu-panel"]').exists()).toBe(false)

    expect(wrapper.find('[data-testid="admin-layout-footer-badge"]').exists()).toBe(false)
  })

  it('keeps the desktop admin sidebar hidden below md without changing its md layout', async () => {
    const wrapper = await mountMainLayout()
    const sidebar = wrapper.get('aside')

    expect(sidebar.classes()).toEqual(expect.arrayContaining(['hidden', 'md:flex']))
  })

  it('uses a shared sliding indicator for the active desktop sidebar item', async () => {
    const wrapper = await mountMainLayout()
    const indicator = wrapper.get('[data-testid="admin-sidebar-indicator"]')
    const activeItem = wrapper.get('button[aria-label="授权体系"]')

    expect(indicator.classes()).toEqual(expect.arrayContaining(['hexlm-sidebar-indicator', 'rounded-md', 'shadow-sm']))
    expect(indicator.attributes('style')).toMatch(/--hexlm-sidebar-active-index:\s*1/)
    expect(activeItem.classes()).toContain('hexlm-sidebar-trigger')
    expect(activeItem.classes()).toContain('text-primary-foreground')
    expect(activeItem.classes()).not.toContain('bg-primary')
    expect(wrapper.get('nav.hexlm-sidebar-nav').get('[aria-hidden="true"]').element).toBe(indicator.element)
  })

  it('uses a keyed route layer without caching child pages', async () => {
    const wrapper = await mountMainLayout()
    const source = readFileSync('src/layout/MainLayout.vue', 'utf8')

    expect(wrapper.get('[data-testid="admin-route-stage"]').classes()).toEqual(expect.arrayContaining([
      'relative', 'flex-1', 'min-h-0', 'overflow-hidden'
    ]))
    expect(wrapper.get('[data-testid="admin-route-layer"]').classes()).toEqual(expect.arrayContaining([
      'absolute', 'inset-0', 'flex', 'min-h-0', 'flex-col'
    ]))
    expect(source).toContain(':key="routeRecord.meta?.preserveQueryState ? routeRecord.path : routeRecord.fullPath"')
    expect(source).not.toContain('<KeepAlive')
  })

  it('uses the shared route transition with a desktop fade on first entry', async () => {
    const wrapper = await mountMainLayout()
    const transition = wrapper.get('[data-testid="admin-route-transition"]')
    const source = readFileSync('src/layout/MainLayout.vue', 'utf8')

    expect(transition.attributes('data-name')).toBe('page-fade')
    expect(transition.attributes('data-mode')).toBe('out-in')
    expect(source).toContain('<Transition')
    expect(source).toContain(':name="adminRouteTransition"')
  })

  it('navigates to the adjacent child tab after a phone content-area left swipe', async () => {
    stubPhoneViewport()
    const wrapper = await mountMainLayout()
    const routeStage = wrapper.get('[data-testid="admin-route-stage"]').element as HTMLElement

    const startEvent = dispatchTouchEvent(routeStage, 'touchstart', [{ clientX: 220, clientY: 100 }])
    const endEvent = dispatchTouchEvent(routeStage, 'touchend', [{ clientX: 120, clientY: 112 }])

    expect(routerMocks.push).toHaveBeenCalledWith('/license/cards')
    expect(startEvent.defaultPrevented).toBe(false)
    expect(endEvent.defaultPrevented).toBe(false)
  })

  it('navigates through sidebar parent items and child tabs', async () => {
    const wrapper = await mountMainLayout()

    await wrapper.get('button[aria-label="营销商城"]').trigger('click')
    await flushPromises()
    expect(routerMocks.push).toHaveBeenCalledWith('/market/products')

    await buttonByText(wrapper, '卡密管理').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/license/cards')
  })

  it('classifies management navigation intent without delaying tab navigation', async () => {
    const wrapper = await mountMainLayout()
    const cardTab = buttonByText(wrapper, '卡密管理')
    const marketSidebarItem = wrapper.get('button[aria-label="营销商城"]')

    await cardTab.trigger('pointerenter')
    await cardTab.trigger('focus')
    await cardTab.trigger('pointerdown')
    await cardTab.trigger('pointerleave')
    await marketSidebarItem.trigger('pointerenter')
    await marketSidebarItem.trigger('pointerleave')

    expect(prefetchMocks.prefetchAdminRoute).toHaveBeenNthCalledWith(1, '/license/cards', 'app-1', 'immediate')
    expect(prefetchMocks.prefetchAdminRoute).toHaveBeenNthCalledWith(2, '/license/cards', 'app-1', 'immediate')
    expect(prefetchMocks.prefetchAdminRoute).toHaveBeenNthCalledWith(3, '/license/cards', 'app-1', 'immediate')
    expect(prefetchMocks.cancelAdminRoutePrefetch).toHaveBeenNthCalledWith(1, '/license/cards', 'app-1')
    expect(prefetchMocks.prefetchAdminRoute).toHaveBeenNthCalledWith(4, '/market/products', 'app-1', 'immediate')
    expect(prefetchMocks.cancelAdminRoutePrefetch).toHaveBeenNthCalledWith(2, '/market/products', 'app-1')

    await cardTab.trigger('click')

    expect(routerMocks.push).toHaveBeenCalledWith('/license/cards')
  })

  it('does not prefetch the active child route', async () => {
    const wrapper = await mountMainLayout()
    const usersTab = buttonByText(wrapper, '用户档案')

    await usersTab.trigger('pointerenter')
    await usersTab.trigger('focus')
    await usersTab.trigger('pointerdown')
    await usersTab.trigger('pointerleave')

    expect(prefetchMocks.prefetchAdminRoute).not.toHaveBeenCalled()
    expect(prefetchMocks.cancelAdminRoutePrefetch).not.toHaveBeenCalled()
  })

  it('classifies mobile module switcher intent without delaying navigation', async () => {
    const wrapper = await mountMainLayout()
    const marketModuleItem = wrapper.findAll('button').find(item => item.text() === '营销商城')
    if (!marketModuleItem) throw new Error('Mobile module item not found')

    await marketModuleItem.trigger('pointerenter')
    await marketModuleItem.trigger('focus')
    await marketModuleItem.trigger('pointerdown')
    await marketModuleItem.trigger('pointerleave')

    expect(prefetchMocks.prefetchAdminRoute).toHaveBeenNthCalledWith(1, '/market/products', 'app-1', 'immediate')
    expect(prefetchMocks.prefetchAdminRoute).toHaveBeenNthCalledWith(2, '/market/products', 'app-1', 'immediate')
    expect(prefetchMocks.prefetchAdminRoute).toHaveBeenNthCalledWith(3, '/market/products', 'app-1', 'immediate')
    expect(prefetchMocks.cancelAdminRoutePrefetch).toHaveBeenCalledWith('/market/products', 'app-1')

    await marketModuleItem.trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/market/products')
  })

  it('preloads sibling route components after the current module becomes idle', async () => {
    vi.useFakeTimers()
    await mountMainLayout()

    expect(prefetchMocks.preloadAdminRouteComponents).not.toHaveBeenCalled()

    vi.runOnlyPendingTimers()

    expect(prefetchMocks.preloadAdminRouteComponents).toHaveBeenCalledWith([
      '/license/cards',
      '/license/enterprises',
      '/license/monitor',
      '/license/appeals'
    ])
  })

  it('cancels an idle sibling preload when the layout unmounts', async () => {
    vi.useFakeTimers()
    const wrapper = await mountMainLayout()

    wrapper.unmount()
    vi.runOnlyPendingTimers()

    expect(prefetchMocks.preloadAdminRouteComponents).not.toHaveBeenCalled()
  })

  it('opens the profile dialog from a profile link and puts the dashboard back behind it', async () => {
    routerMocks.route.path = '/profile'
    routerMocks.route.meta = { title: '个人资料' }
    routerMocks.replace.mockClear()
    const wrapper = await mountMainLayout()

    expect(wrapper.text()).toContain('个人资料内容')
    expect(routerMocks.replace).toHaveBeenCalledWith('/dashboard/overview')
  })

  it('opens the profile dialog over the current page from the avatar menu', async () => {
    routerMocks.push.mockClear()
    const wrapper = await mountMainLayout()
    expect(wrapper.text()).not.toContain('个人资料内容')

    await buttonByText(wrapper, '个人资料').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('个人资料内容')
    expect(routerMocks.push).not.toHaveBeenCalledWith('/profile')
  })

  it('clears local session when the logout request remains pending', async () => {
    localStorage.setItem('csrf_token', 'csrf-1')
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise(() => undefined)))
    const wrapper = await mountMainLayout()
    const userStore = useUserStore()
    const appStore = useAppStore()

    prefetchMocks.clearAdminRoutePrefetch.mockClear()
    await buttonByText(wrapper, '退出登录').trigger('click')
    await flushPromises()

    expect(fetch).toHaveBeenCalledWith('/auth/logout', expect.objectContaining({
      method: 'POST',
      credentials: 'include',
      headers: expect.objectContaining({
        Authorization: 'Bearer admin-token',
        'X-CSRF-Token': 'csrf-1'
      })
    }))
    expect(userStore.token).toBe('')
    expect(userStore.user).toBeNull()
    expect(appStore.apps).toEqual([])
    expect(prefetchMocks.clearAdminRoutePrefetch).toHaveBeenCalled()
    expect(routerMocks.push).toHaveBeenCalledWith('/login')
    expect(consumeExplicitLogout()).toBe(true)
  })

  it('places the dashboard tabs inside the top header on desktop viewports', async () => {
    vi.stubGlobal('matchMedia', vi.fn((query: string) => ({
      matches: query === '(min-width: 768px)',
      media: query,
      onchange: null,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      addListener: () => undefined,
      removeListener: () => undefined,
      dispatchEvent: () => false,
    })))
    routerMocks.route.path = '/dashboard/overview'
    routerMocks.route.meta = { title: '运行概况' }

    const wrapper = await mountMainLayout()
    const header = wrapper.get('[data-testid="admin-layout-header"]')

    expect(header.find('[data-page-tabs-list]').exists()).toBe(true)
    expect(header.text()).toContain('运行概况')
    expect(header.text()).toContain('经营看板')
    expect(header.text()).toContain('企业看板')
    expect(wrapper.find('[data-testid="admin-page-toolbar"]').exists()).toBe(false)
  })

  it('places the app selector in the header alongside dashboard tabs on the enterprise board', async () => {
    vi.stubGlobal('matchMedia', vi.fn((query: string) => ({
      matches: query === '(min-width: 768px)',
      media: query,
      onchange: null,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      addListener: () => undefined,
      removeListener: () => undefined,
      dispatchEvent: () => false,
    })))
    routerMocks.route.path = '/dashboard/enterprise'
    routerMocks.route.meta = { title: '企业看板' }

    const wrapper = await mountMainLayout()
    const header = wrapper.get('[data-testid="admin-layout-header"]')

    expect(header.find('[data-page-tabs-list]').exists()).toBe(true)
    expect(header.find('#header-app-selector').exists()).toBe(true)
    expect(wrapper.find('[data-testid="admin-page-toolbar"]').exists()).toBe(false)
  })

  it('keeps the dashboard tabs in the lower toolbar below the md breakpoint', async () => {
    stubPhoneViewport()
    routerMocks.route.path = '/dashboard/overview'
    routerMocks.route.meta = { title: '运行概况' }

    const wrapper = await mountMainLayout()
    const header = wrapper.get('[data-testid="admin-layout-header"]')

    expect(header.find('[data-page-tabs-list]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="admin-page-toolbar"]').find('[data-page-tabs-list]').exists()).toBe(true)
  })
})
