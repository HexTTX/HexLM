/******************************************************************************
 *  File: frontend/src/views/apps/AppInfo.test.ts
 *  Description: Frontend module for AppInfo test, with helpers and types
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
import AppInfo from './AppInfo.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

const routerMocks = vi.hoisted(() => ({
  route: { query: {} as Record<string, string> },
  push: vi.fn(),
  replace: vi.fn()
}))

const copy = vi.hoisted(() => vi.fn())
const confirm = vi.hoisted(() => vi.fn())

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  enabled: vi.fn(),
  disabled: vi.fn(),
  info: vi.fn(),
  deleted: vi.fn(),
  processing: vi.fn()
}
let triggerVersionSortMode: (() => void) | undefined

vi.mock('vue-router', () => ({
  useRoute: () => routerMocks.route,
  useRouter: () => ({
    push: routerMocks.push,
    replace: routerMocks.replace
  })
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
    delete: vi.fn()
  }
}))

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return {
    ...actual,
    useClipboard: () => ({ copy })
  }
})

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/composables/useConfirm', () => ({
  useConfirm: () => ({ confirm })
}))

vi.mock('@/composables/useLongPressSort', () => ({
  useLongPressSort: (options: { onTrigger: () => void }) => {
    triggerVersionSortMode = options.onTrigger
    return {
      handlers: {}
    }
  }
}))

vi.mock('@/components/DecryptedText.vue', () => ({
  default: {
    props: ['text'],
    template: '<span>{{ text }}</span>'
  }
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/tabs', () => ({
  Tabs: { template: '<div><slot /></div>' },
  TabsContent: { template: '<section><slot /></section>' },
  TabsList: { template: '<div><slot /></div>' },
  TabsTrigger: { template: '<button type="button"><slot /></button>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<button type="button"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const mockedApiDelete = vi.mocked(api.delete)
const mockedApiPatch = vi.mocked(api.patch)

const lineSignupPolicy = {
  oauth_signup: 'full',
  signup_mode: 'scan',
  scan_issuers: 'wechat,qq',
  account_kinds: 'email,phone',
  idle_purge_days: 0,
  agreement_url: '',
  gift_enabled: true,
  gift_minutes: 60,
  gift_coin: 10,
  gift_start: '',
  gift_end: ''
}

const lineDeviceSession = {
  line: {
    software_id: 'app-1',
    name: 'Dragon App',
    login_mode: 'account,card',
    device_quota: 2,
    session_quota: null,
    reissue_ttl_seconds: 604800,
    rate_limit_rate: null,
    grace_window_seconds: 0,
    pin_policy: 'strict',
    free_rebind_quota: 0,
    rebind_reset_count: 1,
    rebind_reset_unit: 'month',
    rebind_overflow: 'purchase',
    rebind_cost_points: 0,
    rebind_cost_seconds: 0,
    device_overflow: 'reject',
    device_switch_count: 0,
    device_switch_unit: 'day',
    rebind_strategy: 'paid'
  },
  limits: {
    rate_limit_rate_default: 60,
    rate_limit_rate_max: 600,
    grace_window_max_seconds: 2592000,
    reissue_ttl_min_seconds: 3600,
    reissue_ttl_max_seconds: 31536000
  },
  enforced: false
}

const appInfo = {
  name: 'Dragon App',
  description: 'Main app config',
  encryption_mode: 'lightweight',
  secret_key: '',
  obfuscation_key: '',
  x25519_public_key: '',
  mlkem_public_key: '',
  ed_public_key: '',
  login_mode: 'account,card',
  billing_mode: 'time',
  market_enabled: true,
  shop_key: 'shop-public-key',
  app_id: 'app-1',
  updated_at: '2026-05-17T00:00:00Z',
  market_allow_refund: false,
  promotion_enabled: true,
  agent_enabled: true,
  cloud_enabled: true
}

const secrets = {
  secret_key: 'lightweight-secret-key',
  x25519_public_key: 'x25519-public-key',
  mlkem_public_key: 'mlkem-public-key',
  ed_public_key: 'ed-public-key'
}

const versions = [
  {
    id: 'version-1',
    app_id: 'app-1',
    version: '1.0.0',
    version_code: 1,
    version_key: 'version-key-1',
    title: 'v1',
    description: 'first',
    download_url: 'https://example.test/app.zip',
    file_size: 1024,
    file_hash: 'hash',
    platform: 'all',
    force_update: false,
    min_version: '',
    status: 'active',
    published_at: '2026-05-17T00:00:00Z',
    created_at: '2026-05-17T00:00:00Z'
  },
  {
    id: 'version-2',
    app_id: 'app-1',
    version: '0.9.0',
    version_code: 0,
    version_key: 'version-key-2',
    title: 'v0.9',
    description: 'previous',
    download_url: 'https://example.test/app-old.zip',
    file_size: 512,
    file_hash: 'old-hash',
    platform: 'windows',
    force_update: false,
    min_version: '',
    status: 'inactive',
    published_at: '2026-05-16T00:00:00Z',
    created_at: '2026-05-16T00:00:00Z'
  }
]

function createVersions() {
  return versions.map(version => ({ ...version }))
}

async function mountAppInfo() {
  const wrapper = mount(AppInfo, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function mockAppInfoResponses() {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/apps/app-1') {
      return Promise.resolve({ data: { ...appInfo } })
    }
    if (url === '/apps/app-1/versions') {
      return Promise.resolve({ data: { items: createVersions() } })
    }
    if (url === '/lines/app-1') {
      return Promise.resolve({ data: structuredClone(lineDeviceSession) })
    }
    if (url === '/lines/app-1/signup') {
      return Promise.resolve({ data: { ...lineSignupPolicy } })
    }
    if (url === '/lines/app-1/store') {
      return Promise.resolve({ data: { refund_window_hours: 24 } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPatch.mockImplementation((_url: string, body: unknown) => Promise.resolve({
    data: { ...structuredClone(lineDeviceSession), line: { ...lineDeviceSession.line, ...(body as object) } }
  }))
  mockedApiPost.mockImplementation((url: string) => {
    if (url === '/apps/app-1/secrets') {
      return Promise.resolve({ data: secrets })
    }
    if (url === '/apps/app-1/shop-key/regenerate') {
      return Promise.resolve({ data: { app: { ...appInfo, shop_key: 'mora-8567' } } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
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

function titleButtons(wrapper: ReturnType<typeof mount>, title: string, scope: Pick<ReturnType<typeof mount>, 'findAll'> = wrapper) {
  return scope.findAll('button')
    .filter(button => button.attributes('aria-label') === title || button.attributes('title') === title)
}

function firstTitleButton(wrapper: ReturnType<typeof mount>, title: string, scope: Pick<ReturnType<typeof mount>, 'findAll'> = wrapper) {
  const button = titleButtons(wrapper, title, scope)[0]
  if (!button) throw new Error(`Button not found: ${title}`)
  return button
}

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, placeholder: string) {
  const input = wrapper.find(`input[placeholder="${placeholder}"]`)
  if (!input.exists()) throw new Error(`Input not found: ${placeholder}`)
  return input
}

function inputByAriaLabel(wrapper: ReturnType<typeof mount>, label: string) {
  const input = wrapper.find(`input[aria-label="${label}"]`)
  if (!input.exists()) throw new Error(`Input not found: ${label}`)
  return input
}

function elementByAriaLabel(wrapper: ReturnType<typeof mount>, label: string) {
  const element = wrapper.find(`[aria-label="${label}"]`)
  if (!element.exists()) throw new Error(`Element not found: ${label}`)
  return element
}

function versionCardByText(wrapper: ReturnType<typeof mount>, text: string) {
  const card = wrapper.findAll('[draggable="true"]').find(item => item.text().includes(text))
  if (!card) throw new Error(`Version card not found: ${text}`)
  return card
}

function versionSection(wrapper: ReturnType<typeof mount>) {
  return sectionByText(wrapper, '版本历史', 'v1.0.0', '发布版本')
}

function sectionByText(wrapper: ReturnType<typeof mount>, ...texts: string[]) {
  const section = wrapper.findAll('div')
    .filter(item => texts.every(text => item.text().includes(text)))
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!section) throw new Error(`Section not found: ${texts.join(', ')}`)
  return section
}

describe('AppInfo', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.useFakeTimers()
    document.body.innerHTML = ''
    routerMocks.route.query = { id: 'app-1' }
    vi.clearAllMocks()
    triggerVersionSortMode = undefined
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    confirm.mockResolvedValue(true)
    mockAppInfoResponses()
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  describe('authorization modes', () => {
    it('adds hardware and enterprise tiles next to card and account', async () => {
      const wrapper = await mountAppInfo()

      for (const id of ['card', 'account', 'hardkey', 'enterprise']) {
        expect(wrapper.find(`[data-testid="app-business-login-${id}"]`).exists()).toBe(true)
      }
      expect(wrapper.get('[data-testid="app-business-login-card"]').attributes('aria-pressed')).toBe('true')
      expect(wrapper.get('[data-testid="app-business-login-hardkey"]').attributes('aria-pressed')).toBe('false')
    })

    it('saves hardware login in login_mode and enterprise as its own flag', async () => {
      const wrapper = await mountAppInfo()

      await wrapper.get('[data-testid="app-business-login-hardkey"]').trigger('click')
      await wrapper.get('[data-testid="app-business-login-enterprise"]').trigger('click')

      await buttonByText(wrapper, '保存配置').trigger('click')
      await flushPromises()

      expect(mockedApiPut).toHaveBeenCalledWith('/apps/app-1', expect.objectContaining({
        login_mode: 'account,card,hardkey',
        enterprise_enabled: true
      }))
      expect(toast.enabled).toHaveBeenCalledWith('已开启「硬件」授权')
      expect(toast.enabled).toHaveBeenCalledWith('已开启「企业」授权')
    })

    it('shows the risk level slider under billing and authorization and saves the choice', async () => {
      const wrapper = await mountAppInfo()

      expect(wrapper.get('[data-testid="app-business-risk-level-standard"]').attributes('aria-checked')).toBe('true')
      expect(wrapper.get('[data-testid="app-business-risk-hint"]').text()).toBe('使用平台默认阈值')

      await wrapper.get('[data-testid="app-business-risk-level-strict"]').trigger('click')
      expect(wrapper.get('[data-testid="app-business-risk-hint"]').text()).toBe('判定阈值收紧，拦截更积极')
      await buttonByText(wrapper, '保存配置').trigger('click')
      await flushPromises()

      expect(toast.success).toHaveBeenCalledWith('已切换为「严格」风控档位')
      expect(mockedApiPut).toHaveBeenCalledWith('/apps/app-1', expect.objectContaining({ risk_level: 'strict' }))
    })

    it('unlocks the offline grace window as soon as hardware login is turned on', async () => {
      const wrapper = await mountAppInfo()
      expect(wrapper.get('[data-testid="device-session-grace-window"]').attributes('disabled')).toBeDefined()

      await wrapper.get('[data-testid="app-business-login-hardkey"]').trigger('click')

      expect(wrapper.get('[data-testid="device-session-grace-window"]').attributes('disabled')).toBeUndefined()
      // An unset grace window starts at the 3-day default once hardware login is on.
      expect((wrapper.get('[data-testid="device-session-grace-window"]').element as HTMLInputElement).value).toBe('3')

      await buttonByText(wrapper, '保存配置').trigger('click')
      await flushPromises()
      expect(mockedApiPatch).toHaveBeenCalledWith('/lines/app-1', expect.objectContaining({ grace_window_seconds: 3 * 86400 }))
    })

    it('keeps account or card on during the protocol transition', async () => {
      const wrapper = await mountAppInfo()

      await wrapper.get('[data-testid="app-business-login-hardkey"]').trigger('click')
      await wrapper.get('[data-testid="app-business-login-card"]').trigger('click')
      await wrapper.get('[data-testid="app-business-login-account"]').trigger('click')

      expect(toast.warning).toHaveBeenCalledWith('过渡期内至少保留账密或卡密其中一种')
      expect(wrapper.get('[data-testid="app-business-login-account"]').attributes('aria-pressed')).toBe('true')
    })

    it('resets the unsaved grace window when hardware login is turned off again', async () => {
      const wrapper = await mountAppInfo()

      await wrapper.get('[data-testid="app-business-login-hardkey"]').trigger('click')
      await wrapper.get('[data-testid="device-session-grace-window"]').setValue('2')
      await wrapper.get('[data-testid="app-business-login-hardkey"]').trigger('click')

      expect((wrapper.get('[data-testid="device-session-grace-window"]').element as HTMLInputElement).value).toBe('0')
    })
  })

  describe('device & session tab', () => {
    it('shows the device & session card beside business config and loads the line settings', async () => {
      const wrapper = await mountAppInfo()

      expect(wrapper.text()).not.toContain('安全防御')
      expect(mockedApiGet).toHaveBeenCalledWith('/lines/app-1')
      const side = wrapper.get('[data-testid="app-config-basic-side"]')
      expect(side.find('[data-testid="device-session-card"]').exists()).toBe(true)
      expect(side.text()).toContain('设备会话')
      expect((wrapper.get('[data-testid="device-session-reissue-ttl"]').element as HTMLInputElement).value).toBe('7')
    })

    it('names the former device tab 阶梯分级 with user tiers left and product lines right', async () => {
      const wrapper = await mountAppInfo()

      expect(wrapper.get('[data-testid="app-config-tabs-list"]').text()).toContain('阶梯分级')
      expect(wrapper.get('[data-testid="app-config-tabs-list"]').text()).not.toContain('正在设计')
      const tier = wrapper.get('[data-testid="app-config-device-layout"]')
      expect(tier.classes()).toEqual(expect.arrayContaining(['grid', 'lg:grid-cols-2']))
      const cards = tier.element.children
      expect(cards).toHaveLength(2)
      expect(cards[0]!.getAttribute('data-testid')).toBe('app-tier-user-card')
      expect(cards[0]!.textContent).toContain('用户分级')
      expect(cards[1]!.getAttribute('data-testid')).toBe('app-tier-product-card')
      expect(cards[1]!.textContent).toContain('产品分线')
      // User tiers has the reward inputs; product lines starts with the main line selected.
      expect(cards[0]!.querySelector('[data-testid="app-user-tier-normal-task-cost"]')).not.toBeNull()
      expect(cards[1]!.textContent).not.toContain('正在设计中')
      expect(cards[1]!.querySelectorAll('[data-testid="app-product-line-item"]')).toHaveLength(1)
      expect(cards[1]!.querySelector('[data-testid="app-product-line-badge"]')!.textContent).toBe('主线')
      expect(tier.find('[data-testid="device-session-card"]').exists()).toBe(false)
    })

    it('shares the tier count between the user tier card and the product line card', async () => {
      const wrapper = await mountAppInfo()
      const tierOptions = () => wrapper.get('[data-testid="app-tier-product-card"]').findAll('[data-testid="app-product-line-discount-group"] button')
        .map(option => option.text())
        .filter(text => text.startsWith('V'))

      expect(tierOptions()).toEqual(['V2 起', 'V3 起', 'V4 起', 'V5 起'])

      await wrapper.get('[data-testid="app-user-tier-count"]').setValue('3')

      expect(tierOptions()).toEqual(['V2 起', 'V3 起'])
    })

    it('maps old ?tab=security links to the device tab', async () => {
      routerMocks.route.query = { id: 'app-1', tab: 'security' }
      const wrapper = await mountAppInfo()

      // The Tabs stub has no props, so the bound modelValue falls through as an attribute.
      expect(wrapper.get('[modelvalue]').attributes('modelvalue')).toBe('device')
    })

    it('saves only the changed device settings through the line endpoint', async () => {
      const wrapper = await mountAppInfo()

      await wrapper.get('[data-testid="device-session-rate-limit"]').setValue('120')
      await wrapper.get('[data-testid="device-session-pin-permit"]').trigger('click')
      await buttonByText(wrapper, '保存配置').trigger('click')
      await flushPromises()

      expect(mockedApiPatch).toHaveBeenCalledTimes(1)
      expect(mockedApiPatch).toHaveBeenCalledWith('/lines/app-1', { rate_limit_rate: 120, pin_policy: 'permit' })
      expect(toast.success).toHaveBeenCalledWith('配置已成功保存')
    })

    it('does not call the line endpoint when device settings are unchanged', async () => {
      const wrapper = await mountAppInfo()

      await buttonByText(wrapper, '保存配置').trigger('click')
      await flushPromises()

      expect(mockedApiPatch).not.toHaveBeenCalled()
    })

    it('counts unsaved device settings as changes when discarding', async () => {
      const wrapper = await mountAppInfo()

      await wrapper.get('[data-testid="device-session-rate-limit"]').setValue('90')
      await buttonByText(wrapper, '放弃更改').trigger('click')
      await flushPromises()

      expect(confirm).toHaveBeenCalled()
      expect(toast.info).not.toHaveBeenCalledWith('配置没有更改，无需放弃')
    })

    it('saves the sign-up and store policies as whole rows only when they changed', async () => {
      const wrapper = await mountAppInfo()
      await buttonByText(wrapper, '营销策略').trigger('click')
      await flushPromises()

      await exactButtonByText(wrapper, '保存配置').trigger('click')
      await flushPromises()
      expect(mockedApiPut).not.toHaveBeenCalledWith('/lines/app-1/signup', expect.anything())
      expect(mockedApiPut).not.toHaveBeenCalledWith('/lines/app-1/store', expect.anything())

      // Like the server: line policies answer with the saved row, the app update with the saved app.
      mockedApiPut.mockImplementation((url: string, body: unknown) =>
        Promise.resolve({ data: url.startsWith('/lines/') ? body : { app: { ...(body as object) } } }))
      await wrapper.get('[data-testid="signup-agreement-url"]').setValue('https://example.com/terms')
      await wrapper.get('[data-testid="signup-scan-douyin"]').trigger('click')
      // The window is locked while refunds are off, so turn them on first.
      await wrapper.get('[data-testid="market-refund-control"]').trigger('click')
      await wrapper.get('[data-testid="market-refund-window"]').setValue('48')
      await exactButtonByText(wrapper, '保存配置').trigger('click')
      await flushPromises()

      expect(mockedApiPut).toHaveBeenCalledWith('/lines/app-1/signup', {
        ...lineSignupPolicy,
        scan_issuers: 'wechat,qq,douyin',
        agreement_url: 'https://example.com/terms'
      })
      expect(mockedApiPut).toHaveBeenCalledWith('/lines/app-1/store', { refund_window_hours: 48 })

      // Once saved, nothing is left to discard.
      await buttonByText(wrapper, '放弃更改').trigger('click')
      await flushPromises()
      expect(toast.info).toHaveBeenCalledWith('配置没有更改，无需放弃')
    })

    it('saves the sign-up switch and gift with the sign-up settings, not the app', async () => {
      const wrapper = await mountAppInfo()
      await buttonByText(wrapper, '营销策略').trigger('click')
      await flushPromises()
      mockedApiPut.mockImplementation((url: string, body: unknown) =>
        Promise.resolve({ data: url.startsWith('/lines/') ? body : { app: { ...(body as object) } } }))

      await wrapper.get('[data-testid="signup-register-toggle"]').trigger('click')
      await exactButtonByText(wrapper, '保存配置').trigger('click')
      await flushPromises()

      // Closing sign-up keeps binding open for existing identities.
      expect(mockedApiPut).toHaveBeenCalledWith('/lines/app-1/signup', { ...lineSignupPolicy, oauth_signup: 'bind_only' })
      const appSave = mockedApiPut.mock.calls.find(([url]) => url === '/apps/app-1')
      expect(appSave?.[1]).not.toHaveProperty('allow_register')
      expect(appSave?.[1]).not.toHaveProperty('trial_time')
    })

    it('saves the user level settings as a whole row', async () => {
      const wrapper = await mountAppInfo()
      await buttonByText(wrapper, '阶梯分级').trigger('click')
      await flushPromises()
      mockedApiPut.mockImplementation((url: string, body: unknown) =>
        Promise.resolve({ data: url.startsWith('/lines/') ? body : { app: { ...(body as object) } } }))

      await wrapper.get('[data-testid="app-user-tier-hold-days"]').setValue('45')
      await wrapper.get('[data-testid="app-user-tier-monitoring"]').trigger('click')
      await exactButtonByText(wrapper, '保存配置').trigger('click')
      await flushPromises()

      expect(mockedApiPut).toHaveBeenCalledWith('/lines/app-1/level', expect.objectContaining({
        level_count: 5,
        strategy: 'gentle',
        telemetry_scoring: false,
        hold_days: 45,
        main_discount_level: 3
      }))
    })

    it('saves product lines as one list and the main line discount with the level settings', async () => {
      const wrapper = await mountAppInfo()
      await buttonByText(wrapper, '阶梯分级').trigger('click')
      await flushPromises()
      mockedApiPut.mockImplementation((url: string, body: unknown) =>
        Promise.resolve({ data: url.startsWith('/lines/') ? body : { app: { ...(body as object) } } }))

      await wrapper.get('[data-testid="app-product-line-discount-rate"]').setValue('90')
      await wrapper.get('[data-testid="app-product-line-add"]').trigger('click')
      await wrapper.get('[data-testid="app-product-line-feature-input"]').setValue('batch')
      await wrapper.get('[data-testid="app-product-line-feature-add"]').trigger('click')
      await exactButtonByText(wrapper, '保存配置').trigger('click')
      await flushPromises()

      expect(mockedApiPut).toHaveBeenCalledWith('/lines/app-1/level', expect.objectContaining({ main_discount_rate: 90 }))
      expect(mockedApiPut).toHaveBeenCalledWith('/lines/app-1/editions', {
        base_feat_codes: [],
        editions: [expect.objectContaining({ edition_id: '', code: 'line-1', kind: 'sale', feat_codes: ['batch'] })]
      })
      const order = mockedApiPut.mock.calls.map(call => call[0])
      expect(order.indexOf('/lines/app-1/level')).toBeLessThan(order.indexOf('/lines/app-1/editions'))
    })

    it('shows a retryable error state when the sign-up settings fail to load', async () => {
      const baseGet = mockedApiGet.getMockImplementation()
      mockedApiGet.mockImplementation((url: string, ...rest: unknown[]) => {
        if (url === '/lines/app-1/signup') return Promise.reject({ response: { data: { error: '注册配置读取失败' } } })
        return (baseGet as (u: string, ...r: unknown[]) => Promise<unknown>)(url, ...rest)
      })
      const wrapper = await mountAppInfo()
      await buttonByText(wrapper, '营销策略').trigger('click')
      await flushPromises()

      expect(wrapper.text()).toContain('营销策略配置暂时不可用')
      expect(wrapper.text()).toContain('注册配置读取失败')
    })

    it('shows a retryable error state when the line settings fail to load', async () => {
      const baseGet = mockedApiGet.getMockImplementation()
      mockedApiGet.mockImplementation((url: string, ...rest: unknown[]) => {
        if (url === '/lines/app-1') return Promise.reject({ response: { data: { error: '服务暂不可用' } } })
        return (baseGet as (u: string, ...r: unknown[]) => Promise<unknown>)(url, ...rest)
      })
      const wrapper = await mountAppInfo()

      expect(wrapper.text()).toContain('设备会话配置暂时不可用')
      expect(wrapper.text()).toContain('服务暂不可用')
    })
  })

  it('uses the selected app when app id is missing', async () => {
    routerMocks.route.query = {}
    const appStore = useAppStore()
    appStore.setCurrentApp('app-1')

    await mountAppInfo()

    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { id: 'app-1' } })
    expect(routerMocks.push).not.toHaveBeenCalledWith('/dashboard/overview')
    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1')
  })

  it('loads app info and versions without fetching per-app secrets', async () => {
    const wrapper = await mountAppInfo()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1')
    expect(mockedApiPost).not.toHaveBeenCalledWith('/apps/app-1/secrets', {})
    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1/versions')
    expect(wrapper.text()).toContain('配置管理: Dragon App')
    expect(wrapper.text()).toContain('Main app config')
    expect(wrapper.text()).toContain('app-1')
    expect(wrapper.text()).toContain('业务配置')
    // The per-line encryption mode card is gone: the protocol has a single fixed suite.
    expect(wrapper.text()).not.toContain('通信加密')
    expect(wrapper.text()).not.toContain('明文模式')
  })

  it('keeps the tabs on their own row when the application has no description', async () => {
    const defaultGet = mockedApiGet.getMockImplementation()
    if (!defaultGet) throw new Error('app info responses are not mocked')
    mockedApiGet.mockImplementation((url: string, ...rest) => {
      if (url === '/apps/app-1') return Promise.resolve({ data: { ...appInfo, description: '' } })
      return defaultGet(url, ...rest)
    })
    const wrapper = await mountAppInfo()

    expect(wrapper.find('[data-testid="app-config-description"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="app-config-tabs-scroll"]').classes()).toEqual(expect.arrayContaining(['xl:col-start-1', 'xl:row-start-2']))
  })

  it('keeps app configuration usable in phone portrait layout', async () => {
    const wrapper = await mountAppInfo()

    expect(wrapper.get('[data-testid="app-config-scroll"]').classes()).toEqual(expect.arrayContaining([
      'overflow-x-hidden',
      // Top gap matches the 8px between the title row and the tabs below it.
      'pt-2'
    ]))
    // xl: title+id and the tabs list share column 1 (sized by the tabs), so the id badge's
    // right edge lines up with the tabs row's right edge; description fills column 2 to the full width.
    expect(wrapper.get('[data-testid="app-config-heading-group"]').classes()).toEqual(expect.arrayContaining([
      'xl:grid',
      'xl:w-full',
      'xl:grid-cols-[auto_1fr]',
      'xl:gap-y-2'
    ]))
    expect(wrapper.get('[data-testid="app-config-identity"]').classes()).toEqual(expect.arrayContaining([
      'flex-row'
    ]))
    expect(wrapper.get('[data-testid="app-config-title-row"]').classes()).toEqual(expect.arrayContaining([
      'flex-1',
      'min-w-0'
    ]))
    expect(wrapper.get('[data-testid="app-config-app-id"]').classes()).toEqual(expect.arrayContaining([
      'shrink-0'
    ]))
    // Plain text, right-aligned, no border; shown only in desktop landscape (xl).
    const description = wrapper.get('[data-testid="app-config-description"]')
    expect(description.classes()).toEqual(expect.arrayContaining(['truncate', 'text-right', 'hidden', 'xl:block']))
    expect(description.classes().some(name => name.includes('border'))).toBe(false)
    expect(wrapper.get('[data-testid="app-config-tabs-scroll"]').classes()).toEqual(expect.arrayContaining([
      'overflow-x-auto',
      'xl:overflow-visible'
    ]))
    // Every block is pinned to its cell, so an empty description never pulls the tabs up beside the title.
    expect(wrapper.get('[data-testid="app-config-identity"]').classes()).toEqual(expect.arrayContaining(['xl:col-start-1', 'xl:row-start-1']))
    expect(description.classes()).toEqual(expect.arrayContaining(['xl:col-start-2', 'xl:row-start-1']))
    expect(wrapper.get('[data-testid="app-config-tabs-scroll"]').classes()).toEqual(expect.arrayContaining(['xl:col-start-1', 'xl:row-start-2']))
    expect(wrapper.get('[data-testid="app-config-tabs-list"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'w-full',
      'grid-cols-4',
      'xl:inline-flex',
      'xl:w-auto'
    ]))
    expect(wrapper.get('[data-testid="app-config-basic-layout"]').classes()).toContain('lg:grid-cols-2')
    // Left column stacks business config and the guide; the right column holds the device & session card.
    const basicMain = wrapper.get('[data-testid="app-config-basic-main"]')
    expect(basicMain.text()).toContain('业务配置')
    expect(basicMain.text()).toContain('配置向导')
    expect(basicMain.find('[data-testid="device-session-card"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="app-line-summary-card"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="app-business-fields-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-1',
      'sm:grid-cols-2'
    ]))
    expect(wrapper.get('[data-testid="app-business-billing-options"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'sm:grid-cols-1'
    ]))
    // Four authorization tiles stay 2x2 at every width; billing : authorization is 35 : 65 from sm up.
    expect(wrapper.get('[data-testid="app-business-login-options"]').classes()).toContain('grid-cols-2')
    expect(wrapper.get('[data-testid="app-business-login-options"]').classes()).not.toContain('sm:grid-cols-1')
    expect(wrapper.get('[data-testid="app-business-modes-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-1',
      'sm:grid-cols-[minmax(0,35fr)_minmax(0,65fr)]'
    ]))
    expect(wrapper.get('[data-testid="app-info-footer-bar"]').classes()).toEqual(expect.arrayContaining([
      'px-3',
      'sm:px-6'
    ]))
    expect(wrapper.get('[data-testid="app-info-footer-status"]').classes()).toContain('hidden')
    const mobileFooterBrand = wrapper.get('[data-testid="app-info-mobile-footer-brand"]')
    expect(mobileFooterBrand.text()).toContain('HEXLM')
    expect(mobileFooterBrand.classes()).toEqual(expect.arrayContaining(['sm:hidden', 'text-primary']))
    expect(mobileFooterBrand.find('svg').classes()).toEqual(expect.arrayContaining(['w-7', 'h-7', 'animate-heartbeat']))
  })

  it('saves app configuration', async () => {
    const wrapper = await mountAppInfo()

    await exactButtonByText(wrapper, '保存配置').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/apps/app-1', expect.objectContaining({
      name: 'Dragon App',
      app_id: 'app-1',
      encryption_mode: 'lightweight'
    }))
    expect(toast.success).toHaveBeenCalledWith('配置已成功保存')
  })

  it('shows save error and restores action when app configuration update fails', async () => {
    const wrapper = await mountAppInfo()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '保存配置失败' } } })
    mockedApiGet.mockClear()

    await exactButtonByText(wrapper, '保存配置').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/apps/app-1', expect.objectContaining({
      name: 'Dragon App',
      app_id: 'app-1',
      encryption_mode: 'lightweight'
    }))
    expect(toast.error).toHaveBeenCalledWith('保存失败: 保存配置失败')
    expect(toast.success).not.toHaveBeenCalledWith('配置已成功保存')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(exactButtonByText(wrapper, '保存配置').attributes('disabled')).toBeUndefined()
  })

  it('shows toast when app info loading fails', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps/app-1') {
        return Promise.reject({ response: { data: { message: '应用不存在' } } })
      }
      return Promise.resolve({ data: {} })
    })

    await mountAppInfo()

    expect(toast.error).toHaveBeenCalledWith('加载失败: 应用不存在')
  })

  it('shows an explicit shared loading message while app configuration is loading', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps/app-1') {
        return new Promise(() => undefined)
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = mount(AppInfo, {
      attachTo: document.body
    })
    await flushPromises()

    expect(wrapper.text()).toContain('正在加载应用配置...')
  })

  it('toggles market cloud and agent modules', async () => {
    const wrapper = await mountAppInfo()

    await sectionByText(wrapper, '在线商城', '销售链接', '允许退款')
      .findAll('div')
      .find(item => item.text().trim() === '已启用')!
      .trigger('click')
    await sectionByText(wrapper, '云端业务', '云配置', '云函数')
      .findAll('div')
      .find(item => item.text().trim() === '已启用')!
      .trigger('click')
    await sectionByText(wrapper, '游商机构', '代理商管理', '代理进货')
      .findAll('div')
      .find(item => item.text().trim() === '已启用')!
      .trigger('click')

    expect(toast.disabled).toHaveBeenCalledWith('已关闭支持自购')
    expect(toast.disabled).toHaveBeenCalledWith('已关闭云端业务')
    expect(toast.disabled).toHaveBeenCalledWith('已关闭游商机构')

    await exactButtonByText(wrapper, '保存配置').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/apps/app-1', expect.objectContaining({
      market_enabled: false,
      cloud_enabled: false,
      agent_enabled: false
    }))
  })

  it('copies public shop link without exposing app id or role source', async () => {
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { origin: 'https://HexLM.test' }
    })
    const wrapper = await mountAppInfo()

    await firstTitleButton(wrapper, '复制链接').trigger('click')

    expect(copy).toHaveBeenCalledWith('https://HexLM.test/shop/shop-public-key')
    const copiedUrl = copy.mock.calls[copy.mock.calls.length - 1]?.[0] as string
    expect(copiedUrl).not.toContain('app_id=')
    expect(copiedUrl).not.toContain('from=admin')
    expect(copiedUrl).not.toContain('from=agent')
  })

  it('opens the public shop link without exposing the opener', async () => {
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { origin: 'https://HexLM.test' }
    })
    const open = vi.spyOn(window, 'open').mockImplementation(() => null)
    const wrapper = await mountAppInfo()

    await firstTitleButton(wrapper, '打开链接').trigger('click')

    expect(open).toHaveBeenCalledWith(
      'https://HexLM.test/shop/shop-public-key',
      '_blank',
      'noopener,noreferrer'
    )
  })

  it('shows pending shop link text when shop key is missing', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps/app-1') {
        return Promise.resolve({ data: { ...appInfo, shop_key: '' } })
      }
      if (url === '/apps/app-1/versions') {
        return Promise.resolve({ data: { items: createVersions() } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountAppInfo()

    expect(wrapper.text()).toContain('销售链接生成中，请刷新后重试')
  })

  it('edits public sales link code', async () => {
    mockedApiPut.mockImplementation((url: string, payload: unknown) => {
      if (url === '/apps/app-1/shop-alias') {
        expect(payload).toEqual({ alias: 'nuka-2048' })
        return Promise.resolve({ data: { app: { ...appInfo, shop_key: 'nuka-2048' } } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountAppInfo()

    await firstTitleButton(wrapper, '编辑链接').trigger('click')
    await flushPromises()

    const prefixText = elementByAriaLabel(wrapper, '销售链接固定前缀')
    const codeInput = inputByAriaLabel(wrapper, '销售链接短码')
    expect(wrapper.get('#shop-link-short-code').attributes('id')).toBe('shop-link-short-code')
    expect(wrapper.get('label[for="shop-link-short-code"]').attributes('for')).toBe('shop-link-short-code')
    expect(prefixText.text()).toBe('https://HexLM.test/shop/')
    expect((codeInput.element as HTMLInputElement).value).toBe('shop-public-key')

    await codeInput.setValue('nuka-2048')
    await exactButtonByText(wrapper, '确认').trigger('click')
    await flushPromises()

    expect(mockedApiPut).not.toHaveBeenCalledWith('/apps/app-1/shop-alias', { alias: 'nuka-2048' })
    expect(wrapper.text()).toContain('https://HexLM.test/shop/nuka-2048')
    expect(wrapper.text()).not.toContain('https://HexLM.test/shop/shop-public-key')

    await exactButtonByText(wrapper, '保存配置').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/apps/app-1/shop-alias', { alias: 'nuka-2048' })
    expect(wrapper.text()).toContain('https://HexLM.test/shop/nuka-2048')
    expect(wrapper.text()).not.toContain('https://HexLM.test/shop/shop-public-key')
    expect(toast.success).toHaveBeenCalledWith('配置已成功保存')
  })

  it('regenerates public sales link code', async () => {
    const wrapper = await mountAppInfo()

    await firstTitleButton(wrapper, '重置链接').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/apps/app-1/shop-key/regenerate')
    expect(wrapper.text()).toContain('https://HexLM.test/shop/mora-8567')
    expect(toast.success).toHaveBeenCalledWith('销售链接已重新生成')
  })

  it('switches to versions tab and requests version list', async () => {
    const wrapper = await mountAppInfo()
    mockedApiGet.mockClear()

    await buttonByText(wrapper, '版本管理').trigger('click')

    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { id: 'app-1', tab: 'versions' } })
    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1/versions')
  })

  it('toggles version status and force update flags', async () => {
    const wrapper = await mountAppInfo()
    const versionsArea = versionSection(wrapper)
    mockedApiPost.mockImplementation((url: string) => {
      if (url === '/apps/versions/version-1/toggle') {
        return Promise.resolve({ data: { status: 'inactive' } })
      }
      return Promise.resolve({ data: {} })
    })

    await firstTitleButton(wrapper, '禁用版本', versionsArea).trigger('click')
    await firstTitleButton(wrapper, '开启强制更新', versionsArea).trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/apps/versions/version-1/toggle')
    expect(mockedApiPut).toHaveBeenCalledWith('/apps/versions/version-1', { force_update: true })
    expect(toast.disabled).toHaveBeenCalledWith('版本已禁用')
    expect(toast.enabled).toHaveBeenCalledWith('已开启强制更新')
  })

  it('edits and saves an existing version key', async () => {
    const wrapper = await mountAppInfo()
    const versionsArea = versionSection(wrapper)

    await firstTitleButton(wrapper, '编辑密钥', versionsArea).trigger('click')
    expect(wrapper.get('#app-version-key').attributes('id')).toBe('app-version-key')
    expect(wrapper.get('label[for="app-version-key"]').attributes('for')).toBe('app-version-key')
    await firstTitleButton(wrapper, '复制密钥').trigger('click')
    const getRandomValues = vi.spyOn(globalThis.crypto, 'getRandomValues')

    await firstTitleButton(wrapper, '随机生成').trigger('click')
    const generatedKey = (inputByPlaceholder(wrapper, '输入版本密钥').element as HTMLInputElement).value
    await exactButtonByText(wrapper, '确认').trigger('click')
    await flushPromises()

    expect(copy).toHaveBeenCalledWith('version-key-1')
    expect(toast.success).toHaveBeenCalledWith('已复制版本密钥')
    expect(mockedApiPut).toHaveBeenCalledWith('/apps/versions/version-1', {
      version_key: generatedKey
    })
    expect(toast.success).toHaveBeenCalledWith('版本密钥已更新')
    expect(generatedKey).toHaveLength(44)
    expect(getRandomValues).toHaveBeenCalled()
    expect(wrapper.text()).toContain(generatedKey)
  })

  it('resets copies and deletes a version key flow item', async () => {
    const wrapper = await mountAppInfo()
    const versionsArea = versionSection(wrapper)

    await firstTitleButton(wrapper, '重置密钥', versionsArea).trigger('click')
    await flushPromises()
    await firstTitleButton(wrapper, '复制密钥', versionsArea).trigger('click')
    await triggerVersionSortMode?.()
    await flushPromises()
    await versionCardByText(wrapper, 'v1.0.0').find('button.text-destructive').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确定要对 1.0.0 版本执行删除操作')
    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(confirm).toHaveBeenCalledWith(expect.objectContaining({ title: '重置版本密钥' }))
    expect(mockedApiPut).toHaveBeenCalledWith('/apps/versions/version-1', {
      version_key: expect.any(String)
    })
    expect(copy).toHaveBeenCalled()
    expect(mockedApiDelete).toHaveBeenCalledWith('/apps/versions/version-1')
    expect(toast.success).toHaveBeenCalledWith('版本密钥已重置')
    expect(toast.success).toHaveBeenCalledWith('已复制版本密钥')
    expect(toast.deleted).toHaveBeenCalledWith('版本已删除')
    expect(wrapper.text()).not.toContain('version-key-1')
  })

  it('disables version delete while request is pending and prevents duplicate submissions', async () => {
    let resolveDelete: (value: { data: Record<string, never> }) => void = () => undefined
    mockedApiDelete.mockReturnValue(new Promise(resolve => {
      resolveDelete = resolve
    }))
    const wrapper = await mountAppInfo()

    await triggerVersionSortMode?.()
    await flushPromises()
    const deleteButton = versionCardByText(wrapper, 'v1.0.0').find('button.text-destructive')

    await deleteButton.trigger('click')
    await flushPromises()
    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    // pending 期间再次点击列表删除按钮不应重复提交
    await deleteButton.trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledTimes(1)
    expect(versionCardByText(wrapper, 'v1.0.0').find('button.text-destructive').attributes('disabled')).toBeDefined()

    resolveDelete({ data: {} })
    await flushPromises()

    expect(wrapper.text()).not.toContain('v1.0.0')
  })

  it('disables version key reset while request is pending and prevents duplicate submissions', async () => {
    let resolveReset: (value: { data: Record<string, never> }) => void = () => undefined
    mockedApiPut.mockReturnValue(new Promise(resolve => {
      resolveReset = resolve
    }))
    const wrapper = await mountAppInfo()
    const versionsArea = versionSection(wrapper)

    await firstTitleButton(wrapper, '重置密钥', versionsArea).trigger('click')
    await flushPromises()
    await firstTitleButton(wrapper, '重置密钥', versionsArea).trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledTimes(1)
    expect(firstTitleButton(wrapper, '重置密钥', versionsArea).attributes('disabled')).toBeDefined()

    resolveReset({ data: {} })
    await flushPromises()

    expect(firstTitleButton(wrapper, '重置密钥', versionsArea).attributes('disabled')).toBeUndefined()
  })

  it('keeps app id readable and copyable without a regeneration path', async () => {
    const wrapper = await mountAppInfo()
    const businessArea = sectionByText(wrapper, '业务配置', '软件标识', '收费模式')
    mockedApiPost.mockClear()

    expect(businessArea.get('#app-business-name').attributes('id')).toBe('app-business-name')
    expect(businessArea.get('label[for="app-business-name"]').attributes('for')).toBe('app-business-name')
    expect(businessArea.get('#app-business-id').attributes('id')).toBe('app-business-id')
    expect(businessArea.get('label[for="app-business-id"]').text()).toBe('软件标识')
    // Shown as a read-only value, not an input, so it never looks editable.
    const idValue = businessArea.get('#app-business-id')
    expect(idValue.element.tagName).toBe('OUTPUT')
    expect(idValue.text()).toBe('app-1')
    // Same surface as the risk level track, with a dashed border to read as read-only.
    expect(idValue.classes()).toEqual(expect.arrayContaining(['border-dashed', 'border-border/60', 'bg-background/40', 'text-muted-foreground', 'cursor-default']))

    expect(titleButtons(wrapper, '复制', businessArea)).toHaveLength(1)
    expect(titleButtons(wrapper, '重置', businessArea)).toHaveLength(0)

    await firstTitleButton(wrapper, '复制', businessArea).trigger('click')
    await flushPromises()

    expect(copy).toHaveBeenCalledWith('app-1')
    expect(toast.success).toHaveBeenCalledWith('已复制软件标识')
    expect(mockedApiPost).not.toHaveBeenCalledWith('/apps/app-1/regenerate', { type: 'app_id' })
  })

  it('saves version drag sort order', async () => {
    const wrapper = await mountAppInfo()
    const dataTransfer = {
      effectAllowed: '',
      dropEffect: '',
      setData: vi.fn()
    }

    triggerVersionSortMode?.()
    await flushPromises()
    await versionCardByText(wrapper, 'v1.0.0').trigger('dragstart', { dataTransfer })
    await versionCardByText(wrapper, 'v0.9.0').trigger('drop', {
      dataTransfer,
      preventDefault: vi.fn()
    })
    await flushPromises()

    expect(toast.processing).toHaveBeenCalledWith('进入排序模式，拖拽调整顺序，点击右上角删除')
    expect(mockedApiPost).toHaveBeenCalledWith('apps/versions/sort', {
      orders: [
        { id: 'version-2', sort_order: 0 },
        { id: 'version-1', sort_order: 1 }
      ]
    })
    expect(toast.success).toHaveBeenCalledWith('排序已保存')
  })
})
