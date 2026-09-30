import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import EndUserDetailDialog from './EndUserDetailDialog.vue'
import { agentEndUserPortal, type EndUserPortal } from './endUserPortal'
import api from '@/lib/axios'
import type { EndUserProfile } from '@/types/endUser'

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }
const clipboard = vi.hoisted(() => ({ copy: vi.fn() }))

vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn(), delete: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return { ...actual, useClipboard: () => clipboard }
})
vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { name: 'DialogContent', template: '<div v-bind="$attrs"><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<h2><slot /></h2>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))
vi.mock('@/components/ui/tabs', () => ({
  Tabs: { name: 'Tabs', props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot /></div>' },
  TabsContent: { props: ['value'], template: '<section :data-tab="value"><slot /></section>' },
  TabsList: { template: '<div v-bind="$attrs"><slot /></div>' },
  TabsTrigger: { props: ['value'], template: '<button type="button" v-bind="$attrs"><slot /></button>' }
}))
// Menu items emit select like the real ones, so a handler can keep the menu open with preventDefault.
vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: {
    emits: ['select', 'click'],
    template: '<button type="button" v-bind="$attrs" @click="$emit(\'select\', { preventDefault() {} }); $emit(\'click\', $event)"><slot /></button>',
    inheritAttrs: false
  },
  DropdownMenuSeparator: { template: '<hr />' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)

const pure: EndUserProfile = {
  id: 'eu-9', app_id: 'app-1', mode: 'oauthid', user_name: null, email_masked: '', phone_masked: '', dog_serial: null,
  dog_id: null, dog_key_ver: null, level: 0, created_at: '2026-09-01T00:00:00Z', last_seen_at: null, state: 'active', held: false,
  oauth_bindings: [
    { issuer: 'wechat', bound_at: '2026-10-01T02:00:00Z' },
    { issuer: 'qq', bound_at: '2026-10-03T02:00:00Z' }
  ],
  account_login_open: true,
  entitlement: { expires_at: null, active_tier: '', permanent: false, coin_balance: 0, freeze_until: null, trial_grant: false, active_edition_id: null },
  organization_id: null, has_password: false, contact_verified_at: null, level_points: 0, promo_opt_out: false, hold: null, active_edition_name: null
}

async function mountWith(profile: EndUserProfile, portal?: EndUserPortal) {
  const base = portal?.apiBase ?? '/license/users'
  mockedApiGet.mockImplementation(async (url: string) => {
    if (url === `${base}/eu-9`) return { data: profile }
    return { data: { items: [] } }
  })
  const wrapper = mount(EndUserDetailDialog, { props: { userId: 'eu-9', tab: 'profile', ...(portal ? { portal } : {}) }, attachTo: document.body })
  await flushPromises()
  return wrapper
}

describe('third-party keys on the user profile', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockedApiPost.mockResolvedValue({ data: {} })
  })

  it('names the bound platforms in the profile', async () => {
    const wrapper = await mountWith(pure)
    expect(wrapper.get('[data-testid="end-user-detail-oauth"]').text()).toBe('微信、QQ')
    wrapper.unmount()

    const none = await mountWith({ ...pure, mode: 'account', user_name: 'alice', has_password: true, oauth_bindings: [] })
    expect(none.get('[data-testid="end-user-detail-oauth"]').text()).toBe('—')
    expect(none.find('[data-testid="end-user-action-unbind-oauth"]').exists()).toBe(false)
    expect(none.find('[data-testid="end-user-action-set-account"]').exists()).toBe(false)
    none.unmount()
  })

  it('makes the owner pick which key to unbind', async () => {
    const wrapper = await mountWith(pure)
    await wrapper.get('[data-testid="end-user-action-unbind-oauth"]').trigger('click')
    const dialog = wrapper.get('[data-testid="end-user-unbind-oauth-dialog"]')
    expect(dialog.text()).toContain('解绑后他不能再用这个账号登录')
    expect(dialog.text()).toContain('绑定设备')
    const confirm = dialog.findAll('button').find(button => button.text() === '解绑')!
    expect(confirm.attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="end-user-unbind-oauth-qq"]').trigger('click')
    expect(wrapper.get('[data-testid="end-user-unbind-oauth-qq"]').attributes('aria-checked')).toBe('true')
    expect(confirm.attributes('disabled')).toBeUndefined()
    await confirm.trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-9/unbind-oauth', { issuer: 'qq' })
    expect(toast.success).toHaveBeenCalledWith('已解绑QQ')
    wrapper.unmount()
  })

  it('keeps the last key and offers setting an account instead', async () => {
    const lastKey = { ...pure, oauth_bindings: [pure.oauth_bindings[0]!] }
    const wrapper = await mountWith(lastKey)
    await wrapper.get('[data-testid="end-user-action-unbind-oauth"]').trigger('click')
    const dialog = wrapper.get('[data-testid="end-user-unbind-oauth-dialog"]')
    expect(dialog.text()).toContain('这是他唯一的登录方式，先设置账密再解绑')
    expect(dialog.findAll('button').find(button => button.text() === '解绑')!.attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="end-user-unbind-oauth-set-account"]').trigger('click')
    expect(wrapper.find('[data-testid="end-user-unbind-oauth-dialog"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="end-user-account-dialog"]').exists()).toBe(true)
    wrapper.unmount()

    const closed = await mountWith({ ...lastKey, account_login_open: false })
    await closed.get('[data-testid="end-user-action-unbind-oauth"]').trigger('click')
    expect(closed.get('[data-testid="end-user-unbind-oauth-set-account"]').attributes('disabled')).toBeDefined()
    closed.unmount()
  })

  it('sets an account once and shows it one time', async () => {
    const wrapper = await mountWith(pure)
    await wrapper.get('[data-testid="end-user-action-set-account"]').trigger('click')
    expect(wrapper.get('[data-testid="end-user-account-dialog"]').text()).toContain('给他一套账密，用来登录后换绑')
    const generated = (wrapper.get('[data-testid="end-user-account-password"]').element as HTMLInputElement).value
    expect(generated).not.toBe('')

    await wrapper.get('[data-testid="end-user-account-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('用户名不能为空，也不能有空格')
    expect(mockedApiPost).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="end-user-account-name"]').setValue('zhangsan')
    await wrapper.get('[data-testid="end-user-account-submit"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-9/set-account', { user_name: 'zhangsan', password: generated })
    const result = wrapper.get('[data-testid="end-user-account-result"]')
    expect(result.get('[data-testid="end-user-account-result-name"]').text()).toBe('zhangsan')
    expect(result.get('[data-testid="end-user-account-result-password"]').text()).toBe(generated)
    expect(result.text()).toContain('我已保存，关闭')
    wrapper.unmount()
  })

  it('greys setting an account out on a line without account sign-in', async () => {
    const wrapper = await mountWith({ ...pure, account_login_open: false })
    const item = wrapper.get('[data-testid="end-user-action-set-account"]')
    expect(item.attributes('aria-disabled')).toBe('true')
    await item.trigger('click')
    expect(toast.info).toHaveBeenCalledWith('这条线没开账密登录')
    expect(wrapper.find('[data-testid="end-user-account-dialog"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('lets an agent act only as the owner granted and never points him to devices', async () => {
    const readOnly = await mountWith(pure, agentEndUserPortal())
    expect(readOnly.find('[data-testid="end-user-action-unbind-oauth"]').exists()).toBe(false)
    expect(readOnly.find('[data-testid="end-user-action-set-account"]').exists()).toBe(false)
    readOnly.unmount()

    const granted = await mountWith(pure, agentEndUserPortal(['OAuthUnbind']))
    expect(granted.find('[data-testid="end-user-action-set-account"]').exists()).toBe(false)
    await granted.get('[data-testid="end-user-action-unbind-oauth"]').trigger('click')
    expect(granted.get('[data-testid="end-user-unbind-oauth-dialog"]').text()).not.toContain('绑定设备')
    await granted.get('[data-testid="end-user-unbind-oauth-wechat"]').trigger('click')
    await granted.get('[data-testid="end-user-unbind-oauth-dialog"]').findAll('button').find(button => button.text() === '解绑')!.trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/agent/license/users/eu-9/unbind-oauth', { issuer: 'wechat' })
    granted.unmount()
  })
})
