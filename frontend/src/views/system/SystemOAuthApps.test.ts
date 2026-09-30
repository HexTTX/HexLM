import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SystemOAuthApps from './SystemOAuthApps.vue'
import api from '@/lib/axios'
import type { OAuthAppView } from '@/types/oauthApp'

const push = vi.fn()
const toast = { success: vi.fn(), error: vi.fn(), deleted: vi.fn() }
const copy = vi.fn()

vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), delete: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
vi.mock('@vueuse/core', async importOriginal => ({ ...(await importOriginal<object>()), useClipboard: () => ({ copy }) }))

const mockedGet = vi.mocked(api.get)
const mockedDelete = vi.mocked(api.delete)

const empty = (issuer: OAuthAppView['issuer']): OAuthAppView => ({
  issuer, configured: false, app_id: '', secret_set: false, enabled: false, callback_url: '', updated_at: null, bound_count: 0
})
const wechat: OAuthAppView = {
  issuer: 'wechat', configured: true, app_id: 'wx123456', secret_set: true, enabled: true,
  callback_url: '/api/oauth/callback/wechat', updated_at: '2026-09-25T08:00:00Z', bound_count: 0
}
const qq: OAuthAppView = { ...wechat, issuer: 'qq', app_id: '101010', enabled: false, callback_url: 'https://hex.example/api/oauth/callback/def' }

const mountList = async () => {
  // The add button teleports into the layout's header actions.
  const headerActions = document.createElement('div')
  headerActions.id = 'page-header-actions'
  document.body.appendChild(headerActions)
  const wrapper = mount(SystemOAuthApps, { attachTo: document.body })
  await flushPromises()
  return wrapper
}

const addButton = () => document.querySelector<HTMLButtonElement>('[data-testid="system-oauth-apps-add-button"]')

describe('SystemOAuthApps', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockedGet.mockResolvedValue({ data: { items: [wechat, empty('qq'), empty('douyin')] } })
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('lists only the platforms that have an app, with status and a full callback URL', async () => {
    mockedGet.mockResolvedValue({ data: { items: [wechat, qq, empty('douyin')] } })
    const wrapper = await mountList()

    expect(mockedGet).toHaveBeenCalledWith('system/oauth-apps')
    expect(wrapper.findAll('[data-testid^="system-oauth-app-row-"]').map(row => row.attributes('data-testid')))
      .toEqual(['system-oauth-app-row-wechat', 'system-oauth-app-row-qq'])
    expect(wrapper.get('[data-testid="system-oauth-app-wechat-status"]').text()).toBe('已启用')
    expect(wrapper.get('[data-testid="system-oauth-app-qq-status"]').text()).toBe('已停用')
    // The server path is completed with the console's own origin.
    expect(wrapper.get('[data-testid="system-oauth-app-wechat-callback"]').text()).toBe(`${window.location.origin}/api/oauth/callback/wechat`)
    expect(wrapper.get('[data-testid="system-oauth-app-qq-callback"]').text()).toBe('https://hex.example/api/oauth/callback/def')
  })

  it('opens the add and edit forms inside the tab', async () => {
    const wrapper = await mountList()

    addButton()?.click()
    expect(push).toHaveBeenLastCalledWith('/system/settings?tab=oauth&view=add')
    await wrapper.get('[data-testid="system-oauth-app-wechat-edit"]').trigger('click')
    expect(push).toHaveBeenLastCalledWith('/system/settings?tab=oauth&view=edit&id=wechat')
  })

  it('hides add once every platform has its app, and shows an empty state before any', async () => {
    mockedGet.mockResolvedValueOnce({ data: { items: [wechat, qq, { ...qq, issuer: 'douyin' }] } })
    const full = await mountList()
    expect(addButton()).toBeNull()
    full.unmount()
    document.body.innerHTML = ''

    mockedGet.mockResolvedValueOnce({ data: { items: [empty('wechat'), empty('qq'), empty('douyin')] } })
    const none = await mountList()
    expect(none.text()).toContain('暂无登录应用')
    expect(addButton()).not.toBeNull()
  })

  it('deletes an app only after confirming', async () => {
    mockedDelete.mockResolvedValue({ data: { message: '已清除' } })
    const wrapper = await mountList()

    await wrapper.get('[data-testid="system-oauth-app-wechat-delete"]').trigger('click')
    expect(mockedDelete).not.toHaveBeenCalled()
    expect(document.body.textContent).toContain('确定要删除「微信」登录应用')
    Array.from(document.body.querySelectorAll('button')).find(button => button.textContent?.trim() === '确认删除')?.click()
    await flushPromises()

    expect(mockedDelete).toHaveBeenCalledWith('system/oauth-apps/wechat')
    expect(wrapper.find('[data-testid="system-oauth-app-row-wechat"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('暂无登录应用')
  })

  it('says how many people a deleted app leaves without its sign-in', async () => {
    mockedGet.mockResolvedValue({ data: { items: [{ ...wechat, bound_count: 5 }, empty('qq'), empty('douyin')] } })
    const wrapper = await mountList()

    await wrapper.get('[data-testid="system-oauth-app-wechat-delete"]').trigger('click')
    expect(document.body.textContent).toContain('已有 5 人绑定了微信，删除后他们暂时不能用微信登录，重新配回同一个应用即可恢复。')
  })

  it('shows a retryable error when the list cannot be loaded', async () => {
    mockedGet.mockRejectedValueOnce({ response: { data: { error: '读取失败' } } })
    const wrapper = await mountList()

    expect(wrapper.text()).toContain('登录应用暂时不可用')
    expect(wrapper.text()).toContain('读取失败')
  })
})
