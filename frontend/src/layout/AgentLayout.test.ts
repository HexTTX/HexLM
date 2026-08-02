import { readFileSync } from 'node:fs'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { markRaw } from 'vue'
import AgentLayout from './AgentLayout.vue'
import api from '@/lib/axios'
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
    expect(wrapper.find('.app-shell').exists()).toBe(true)
    expect(wrapper.find('.layout-background').exists()).toBe(true)
    expect(wrapper.find('.floating-hexagon').exists()).toBe(true)
    expect(wrapper.find('.app-shell-panel').exists()).toBe(true)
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
    expect(mobileFooterBrand.text()).toContain('HEXLM')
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

  it('exposes a phone portrait navigation entry without desktop sidebar dependency', async () => {
    const wrapper = await mountAgentLayout()

    const shell = wrapper.get('[data-testid="agent-layout-shell"]')
    expect(shell.classes()).toContain('h-dvh')

    const header = wrapper.get('[data-testid="agent-layout-header"]')
    expect(header.classes()).toContain('min-h-12')
    expect(header.classes()).toContain('h-auto')
    expect(header.get(':scope > div > div:first-child').classes()).toContain('md:gap-2')
    expect(header.get(':scope > div > div:first-child').classes()).not.toContain('md:space-x-2')

    const mobileMenu = wrapper.get('[data-testid="agent-mobile-menu-trigger"]')
    expect(mobileMenu.classes()).toContain('md:hidden')
    expect(mobileMenu.attributes('aria-label')).toBe('打开移动端导航')
    expect(wrapper.find('[data-testid="agent-mobile-menu-panel"]').exists()).toBe(false)

    const footerBadge = wrapper.get('[data-testid="agent-layout-footer-badge"]')
    expect(footerBadge.classes()).toContain('hidden')
    expect(footerBadge.classes()).toContain('sm:flex')
  })

  it('hides the mobile navigation trigger on compact desktop viewports', async () => {
    stubCompactDesktopViewport()
    const wrapper = await mountAgentLayout()

    expect(wrapper.find('[data-testid="agent-mobile-menu-trigger"]').exists()).toBe(false)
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

  it('opens and closes the agent mobile navigation panel', async () => {
    const wrapper = await mountAgentLayout()
    const trigger = wrapper.get('[data-testid="agent-mobile-menu-trigger"]')

    await trigger.trigger('click')
    expect(wrapper.find('[data-testid="agent-mobile-menu-panel"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="agent-mobile-menu-panel"]').classes()).toContain('app-control-panel')
    expect(trigger.attributes('aria-label')).toBe('关闭移动端导航')

    await trigger.trigger('click')
    expect(wrapper.find('[data-testid="agent-mobile-menu-panel"]').exists()).toBe(false)
    expect(trigger.attributes('aria-label')).toBe('打开移动端导航')
  })

  it('renders agent mobile navigation items from the shared agent menu definition', async () => {
    const wrapper = await mountAgentLayout()

    await wrapper.get('[data-testid="agent-mobile-menu-trigger"]').trigger('click')

    const panel = wrapper.get('[data-testid="agent-mobile-menu-panel"]')
    expect(panel.findAll('[data-testid="agent-mobile-menu-item"]')).toHaveLength(5)
    expect(panel.text()).toContain('授权体系')
    expect(panel.text()).toContain('营销商城')
    expect(panel.text()).toContain('系统维护')
  })

  it('closes the agent mobile navigation after selecting a menu item', async () => {
    const wrapper = await mountAgentLayout()

    await wrapper.get('[data-testid="agent-mobile-menu-trigger"]').trigger('click')
    const marketItem = wrapper.get('[data-testid="agent-mobile-menu-panel"]').findAll('[data-testid="agent-mobile-menu-item"]').find(item => item.text().includes('营销商城'))
    if (!marketItem) throw new Error('Mobile menu item not found: 营销商城')

    await marketItem.trigger('click')

    expect(routerMocks.push).toHaveBeenCalledWith('/agent-portal/products')
    expect(wrapper.find('[data-testid="agent-mobile-menu-panel"]').exists()).toBe(false)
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
    expect(source).toContain(':key="routeRecord.fullPath"')
  })

  it('navigates through agent sidebar parent items and child tabs', async () => {
    const wrapper = await mountAgentLayout()

    await wrapper.get('button[aria-label="营销商城"]').trigger('click')
    await flushPromises()
    expect(routerMocks.push).toHaveBeenCalledWith('/agent-portal/products')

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
  })
})
