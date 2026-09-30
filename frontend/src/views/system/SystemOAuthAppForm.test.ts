import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SystemOAuthAppForm from './SystemOAuthAppForm.vue'
import api from '@/lib/axios'
import type { OAuthAppView } from '@/types/oauthApp'

const push = vi.fn()
const replace = vi.fn()
const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn() }

vi.mock('vue-router', () => ({ useRouter: () => ({ push, replace }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), put: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

const mockedGet = vi.mocked(api.get)
const mockedPut = vi.mocked(api.put)

const empty = (issuer: OAuthAppView['issuer']): OAuthAppView => ({
  issuer, configured: false, app_id: '', secret_set: false, enabled: false, callback_url: '', updated_at: null, bound_count: 0
})
const wechat: OAuthAppView = {
  issuer: 'wechat', configured: true, app_id: 'wx123456', secret_set: true, enabled: true,
  callback_url: '/api/oauth/callback/wechat', updated_at: '2026-09-25T08:00:00Z', bound_count: 0
}

const mountForm = async (issuer?: string) => {
  const wrapper = mount(SystemOAuthAppForm, { props: issuer === undefined ? {} : { issuer }, global: { stubs: { teleport: true } } })
  await flushPromises()
  return wrapper
}

const saveButton = (wrapper: Awaited<ReturnType<typeof mountForm>>) => wrapper.get('[data-testid="system-oauth-app-form-save"]')

describe('SystemOAuthAppForm', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockedGet.mockResolvedValue({ data: { items: [wechat, empty('qq'), empty('douyin')] } })
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('adds an app for a platform that has none, then opens its edit form to show the callback URL', async () => {
    mockedPut.mockResolvedValue({ data: { ...empty('qq'), configured: true, app_id: '101010', secret_set: true, enabled: true, callback_url: '/api/oauth/callback/q1' } })
    const wrapper = await mountForm()

    // A platform that already has an app cannot be added twice.
    expect(wrapper.get('[data-testid="system-oauth-app-form-issuer-wechat"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-testid="system-oauth-app-form-app-id"]').exists()).toBe(false)

    await wrapper.get('[data-testid="system-oauth-app-form-issuer-qq"]').trigger('click')
    await wrapper.get('[data-testid="system-oauth-app-form-app-id"]').setValue('101010')
    // The first save needs a secret.
    expect(saveButton(wrapper).attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="system-oauth-app-form-secret"]').setValue('qq-secret')
    await saveButton(wrapper).trigger('click')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('system/oauth-apps/qq', { app_id: '101010', enabled: true, app_secret: 'qq-secret' })
    expect(replace).toHaveBeenCalledWith('/system/settings?tab=oauth&view=edit&id=qq')
  })

  it('edits an app, keeping the stored secret when the field is left empty', async () => {
    mockedPut.mockResolvedValue({ data: { ...wechat, enabled: false, app_id: 'wx999999' } })
    const wrapper = await mountForm('wechat')

    expect(wrapper.find('[data-testid="system-oauth-app-edit-page"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="system-oauth-app-form-issuer-qq"]').attributes('disabled')).toBeDefined()
    expect((wrapper.get('[data-testid="system-oauth-app-form-app-id"]').element as HTMLInputElement).value).toBe('wx123456')
    const secret = wrapper.get('[data-testid="system-oauth-app-form-secret"]')
    expect((secret.element as HTMLInputElement).value).toBe('')
    expect(secret.attributes('placeholder')).toBe('已设置，留空则不修改')
    expect((wrapper.get('[data-testid="system-oauth-app-form-callback"]').element as HTMLInputElement).value)
      .toBe(`${window.location.origin}/api/oauth/callback/wechat`)

    await wrapper.get('[data-testid="system-oauth-app-form-app-id"]').setValue('wx999999')
    await wrapper.get('#system-oauth-app-form-disabled').setValue(true)
    await saveButton(wrapper).trigger('click')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('system/oauth-apps/wechat', { app_id: 'wx999999', enabled: false })
    expect(push).toHaveBeenCalledWith('/system/settings?tab=oauth')
  })

  it('warns before a new AppID leaves the people who bound it behind', async () => {
    mockedGet.mockResolvedValue({ data: { items: [{ ...wechat, bound_count: 3 }, empty('qq'), empty('douyin')] } })
    mockedPut.mockResolvedValue({ data: { ...wechat, bound_count: 3 } })
    // Mounted for real, with the footer target, so the confirm dialog's portal renders into the page.
    const footer = document.createElement('div')
    footer.id = 'page-footer-actions'
    document.body.appendChild(footer)
    const wrapper = mount(SystemOAuthAppForm, { props: { issuer: 'wechat' }, attachTo: document.body })
    await flushPromises()
    const save = () => document.body.querySelector<HTMLButtonElement>('[data-testid="system-oauth-app-form-save"]')!.click()

    // A new secret for the same app keeps every key working, so it saves straight away.
    await wrapper.get('[data-testid="system-oauth-app-form-secret"]').setValue('fresh-secret')
    save()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="system-oauth-app-replace-dialog"]')).toBeNull()
    expect(mockedPut).toHaveBeenCalledTimes(1)

    mockedPut.mockClear()
    await wrapper.get('[data-testid="system-oauth-app-form-app-id"]').setValue('wx999999')
    save()
    await flushPromises()
    const dialog = document.body.querySelector('[data-testid="system-oauth-app-replace-dialog"]')
    expect(dialog?.textContent).toContain('已有 3 人绑定了微信，换了 AppID 他们要重新绑定')
    expect(mockedPut).not.toHaveBeenCalled()

    Array.from(dialog!.querySelectorAll('button')).find(button => button.textContent?.trim() === '仍然保存')!.click()
    await flushPromises()
    expect(mockedPut).toHaveBeenCalledWith('system/oauth-apps/wechat', { app_id: 'wx999999', enabled: true })
    wrapper.unmount()
  })

  it('goes back to the list when the platform has no app to edit', async () => {
    await mountForm('qq')

    expect(toast.warning).toHaveBeenCalled()
    expect(replace).toHaveBeenCalledWith('/system/settings?tab=oauth')
  })
})
