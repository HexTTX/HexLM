/******************************************************************************
 *  File: frontend/src/views/Login.test.ts
 *  Description: Frontend module for Login test, with helpers and types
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
import Login from './Login.vue'
import { authApi } from '@/lib/axios'
import { consumeExplicitLogout } from '@/lib/session'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import { useToast } from '@/composables/useToast'

const push = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push })
}))

vi.mock('@/config/api', () => ({
  getApiBaseUrl: () => 'http://api.test'
}))

vi.mock('@/lib/axios', () => ({
  authApi: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn()
  }
}))

vi.mock('@/utils/webauthn', () => ({
  isPasskeySupported: vi.fn(() => true),
  getPasskeyAssertion: vi.fn(),
  formatPasskeyError: vi.fn((_err: unknown, fallback: string) => fallback),
}))

import { getPasskeyAssertion, isPasskeySupported } from '@/utils/webauthn'

const mockedAuthGet = vi.mocked(authApi.get)
const mockedAuthPost = vi.mocked(authApi.post)
const mockedAuthPut = vi.mocked(authApi.put)
const mockedIsPasskeySupported = vi.mocked(isPasskeySupported)
const mockedGetPasskeyAssertion = vi.mocked(getPasskeyAssertion)

function mountLogin() {
  const wrapper = mount(Login)
  return flushPromises().then(() => wrapper)
}

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, placeholder: string) {
  return wrapper.get(`input[placeholder="${placeholder}"]`)
}

function inputValue(wrapper: ReturnType<typeof mount>, placeholder: string) {
  return (inputByPlaceholder(wrapper, placeholder).element as HTMLInputElement).value
}

function loginButton(wrapper: ReturnType<typeof mount>) {
  const button = wrapper.findAll('button').find(item => item.text().includes('登 录'))
  if (!button) {
    throw new Error('Login button not found')
  }
  return button
}

function getBodyElement(selector: string): HTMLElement {
  const element = document.body.querySelector(selector)
  if (!element) {
    throw new Error(`Unable to find ${selector} in document.body`)
  }
  return element as HTMLElement
}

function getBodyButtonByText(text: string): HTMLButtonElement {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.includes(text))
  if (!button) {
    throw new Error(`Unable to find body button with text ${text}`)
  }
  return button as HTMLButtonElement
}

async function setBodyInput(selector: string, value: string) {
  const element = getBodyElement(selector) as HTMLInputElement
  element.value = value
  element.dispatchEvent(new Event('input', { bubbles: true }))
  element.dispatchEvent(new Event('change', { bubbles: true }))
  await flushPromises()
}

describe('Login', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    consumeExplicitLogout()
    vi.stubEnv('VITE_DEV_LOGIN_USERNAME', 'HexTTX')
    vi.stubEnv('VITE_DEV_LOGIN_PASSWORD', 'HexTTX2026')
    document.documentElement.classList.remove('dark', 'theme-transition')
    vi.clearAllMocks()
    vi.spyOn(Date, 'now').mockReturnValue(1_778_000_000_000)
    vi.spyOn(Math, 'random').mockReturnValue(0.5)
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    vi.spyOn(console, 'warn').mockImplementation(() => undefined)
    useToast().toasts.value.splice(0)
    mockedAuthGet.mockResolvedValue({ data: { enabled: true, passkey_enabled: false } })
    mockedIsPasskeySupported.mockReturnValue(true)
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllEnvs()
    vi.restoreAllMocks()
    localStorage.clear()
    useToast().toasts.value.splice(0)
    document.documentElement.classList.remove('dark', 'theme-transition')
  })

  it('renders default login form and captcha when captcha is enabled', async () => {
    const wrapper = await mountLogin()

    expect(wrapper.text()).toContain('Hex')
    expect(wrapper.text()).toContain('LM')
    expect(wrapper.text()).toContain('授权管理平台')
    expect(wrapper.text()).toContain('用户名')
    expect(wrapper.text()).toContain('密码')
    expect(wrapper.text()).toContain('图形验证码')
    expect(wrapper.text()).toContain('登 录')
    expect(inputValue(wrapper, '请输入用户名')).toBe('HexTTX')
    expect(inputValue(wrapper, '请输入密码')).toBe('HexTTX2026')
    expect(wrapper.find('form[aria-label="管理员登录"]').exists()).toBe(true)
    expect(wrapper.get('label[for="login-username"]').text()).toBe('用户名')
    expect(wrapper.get('input#login-username').attributes('name')).toBe('username')
    expect(wrapper.get('label[for="login-password"]').text()).toBe('密码')
    expect(wrapper.get('input#login-password').attributes('name')).toBe('password')
    expect(wrapper.get('label[for="login-captcha"]').text()).toBe('图形验证码')
    expect(wrapper.get('input#login-captcha').attributes('name')).toBe('captcha')
    expect(wrapper.get('img[alt="图形验证码"]').attributes('src')).toBe('http://api.test/auth/captcha?t=1778000000000')
    expect(mockedAuthGet).toHaveBeenCalledWith('/auth/captcha-config', { timeout: 5000 })
  })

  it('keeps the mobile captcha image-first order at every breakpoint', async () => {
    const wrapper = await mountLogin()

    const captchaRow = wrapper.get('[data-testid="login-captcha-row"]')
    expect(captchaRow.classes()).toContain('grid-cols-[100px_minmax(0,1fr)]')
    expect(captchaRow.classes()).not.toContain('sm:grid-cols-[minmax(0,1fr)_160px]')

    const captchaInputWrapper = wrapper.get('[data-testid="login-captcha-input"]')
    expect(captchaInputWrapper.classes()).toContain('order-2')
    expect(captchaInputWrapper.classes()).not.toContain('sm:order-1')

    const captchaInput = captchaInputWrapper.get('input#login-captcha')
    expect(captchaInput.classes()).toContain('h-11')

    const captchaImageButton = wrapper.get('[data-testid="login-captcha-refresh"]')
    expect(captchaImageButton.classes()).toContain('order-1')
    expect(captchaImageButton.classes()).not.toContain('sm:order-2')
    expect(captchaImageButton.classes()).toContain('h-11')
    expect(captchaImageButton.classes()).toContain('border-0')
    expect(captchaImageButton.classes()).not.toContain('h-12')
    expect(captchaImageButton.classes()).not.toContain('h-[52px]')

    const captchaImage = wrapper.get('img[alt="图形验证码"]')
    expect(captchaImage.classes()).toContain('h-full')
    expect(captchaImage.classes()).toContain('w-full')
    expect(captchaImage.classes()).not.toContain('object-contain')
  })

  it('keeps the mobile field layout at every breakpoint', async () => {
    const wrapper = await mountLogin()

    expect(wrapper.get('form[aria-label="管理员登录"]').classes()).toContain('space-y-4')
    expect(wrapper.get('label[for="login-username"]').classes()).toContain('sr-only')
    expect(wrapper.get('label[for="login-username"]').classes()).not.toContain('max-sm:sr-only')
    expect(wrapper.get('label[for="login-password"]').classes()).toContain('sr-only')
    expect(wrapper.get('label[for="login-captcha"]').classes()).toContain('sr-only')
    expect(wrapper.get('input#login-username').classes()).toContain('h-11')
    expect(wrapper.get('input#login-password').classes()).toContain('h-11')
    expect(loginButton(wrapper).classes()).toContain('h-11')
  })

  it('keeps the mobile gap between the login action and footer divider at every breakpoint', async () => {
    const wrapper = await mountLogin()

    const loginFooter = wrapper.get('[data-testid="login-footer"]')
    expect(loginFooter.classes()).toContain('mt-5')
    expect(loginFooter.classes()).not.toContain('sm:mt-8')
  })

  it('uses a larger frameless brand icon on the login card', async () => {
    const wrapper = await mountLogin()
    const brandIcon = wrapper.get('[data-testid="login-brand-icon"]')

    expect(brandIcon.classes()).toContain('w-24')
    expect(brandIcon.classes()).toContain('h-24')
    expect(brandIcon.classes()).toContain('mx-auto')
    expect(brandIcon.classes()).toContain('mb-1.5')
    expect(brandIcon.classes()).toContain('animate-heartbeat')
    expect(brandIcon.classes()).not.toContain('hover:scale-105')
    expect(brandIcon.attributes('viewBox')).toBe('36 34 128 134')
    expect(brandIcon.attributes('aria-hidden')).toBe('true')
    expect(brandIcon.attributes('focusable')).toBe('false')
    expect(wrapper.find('.bg-emerald-100.w-24.h-24').exists()).toBe(false)
  })

  it('keeps the mobile gap between the brand subtitle and username field at every breakpoint', async () => {
    const wrapper = await mountLogin()

    const brandArea = wrapper.get('[data-testid="login-brand-area"]')
    expect(brandArea.classes()).toContain('mb-5')
    expect(brandArea.classes()).not.toContain('sm:mb-8')
  })

  it('keeps vertical safe spacing when captcha makes the login content taller', async () => {
    const wrapper = await mountLogin()

    expect(wrapper.classes()).toContain('py-8')
    expect(wrapper.classes()).toContain('sm:py-10')
    expect(wrapper.classes()).toContain('overflow-y-auto')
    expect(wrapper.classes()).toContain('overflow-x-hidden')
    expect(wrapper.classes()).toContain('public-entry-viewport')
    expect(wrapper.classes()).not.toContain('overflow-hidden')
    expect(wrapper.get('[data-testid="login-shell"]').classes()).toContain('my-auto')
  })

  it('uses a dedicated desktop login panel while retaining the mobile centered card', async () => {
    const wrapper = await mountLogin()
    const loginShell = wrapper.get('[data-testid="login-shell"]')
    const desktopPanel = wrapper.get('[data-testid="login-desktop-panel"]')
    const loginCard = wrapper.get('[data-testid="login-card"]')

    expect(wrapper.classes()).toContain('justify-center')
    expect(wrapper.classes()).toContain('lg:justify-end')
    expect(wrapper.classes()).toContain('lg:px-0')
    expect(desktopPanel.classes()).toEqual(expect.arrayContaining([
      'hidden',
      'lg:block',
      'fixed',
      'login-desktop-surface',
      'border-l',
      'border-border',
    ]))
    expect(loginShell.classes()).toContain('w-full')
    expect(loginShell.classes()).toContain('max-w-md')
    expect(loginShell.classes()).toContain('login-desktop-column')
    expect(loginShell.classes()).toContain('lg:w-[clamp(28rem,30vw,32rem)]')
    expect(loginShell.classes()).toContain('lg:px-10')
    expect(loginCard.classes()).toContain('login-card-surface')
    expect(loginCard.classes()).toContain('login-desktop-flat')
    expect(loginCard.classes()).toContain('lg:shadow-none')
    expect(loginCard.classes()).toContain('lg:rounded-none')
    expect(wrapper.get('[data-testid="login-brand-icon"]').classes()).toEqual(expect.arrayContaining([
      'lg:absolute',
      'lg:left-1/2',
      'lg:-translate-x-1/2',
    ]))
    expect(wrapper.get('[data-testid="login-footer"]').classes()).toContain('lg:hidden')
    expect(wrapper.get('[data-testid="login-brand-area"]').classes()).toContain('lg:grid')
    expect(wrapper.find('[data-testid="login-brand-copy"]').exists()).toBe(true)
  })

  it('uses the themed login scrollbar instead of the browser default scrollbar', async () => {
    const wrapper = await mountLogin()

    expect(wrapper.classes()).toContain('login-page-scrollbar')
  })

  it('keeps the login background fixed while the form content scrolls', async () => {
    const wrapper = await mountLogin()

    expect(wrapper.classes()).toContain('app-shell')
    expect(wrapper.get('[data-testid="login-background"]').classes()).toContain('fixed')
    expect(wrapper.get('[data-testid="login-background-shapes"]').classes()).toContain('fixed')
    expect(wrapper.get('[data-testid="login-background"]').classes()).toContain('public-entry-visual-backdrop')
    expect(wrapper.get('[data-testid="login-background-shapes"]').classes()).toContain('public-entry-visual-decorations')
    expect(wrapper.get('[data-testid="login-background"]').classes()).not.toContain('lg:right-[clamp(28rem,30vw,32rem)]')
    expect(wrapper.get('[data-testid="login-background-shapes"]').classes()).not.toContain('lg:right-[clamp(28rem,30vw,32rem)]')
  })

  it('uses palette tokens for the login surface and action while keeping the footer brand neutral', async () => {
    const wrapper = await mountLogin()

    expect(wrapper.classes()).toContain('bg-background')
    expect(wrapper.get('[data-testid="login-background"]').classes()).toEqual(expect.arrayContaining([
      'from-background',
      'via-background',
      'to-muted',
    ]))
    expect(loginButton(wrapper).classes()).toEqual(expect.arrayContaining([
      'bg-primary',
      'text-primary-foreground',
      'hover:bg-primary/90',
      'shadow-primary/30',
    ]))

    const footerBrand = wrapper.findAll('span').find(item => item.text().includes('© 2025 HexLM'))
    expect(footerBrand).toBeDefined()
    expect(footerBrand?.find('.text-hexlm-brand-accent').exists()).toBe(false)
  })

  it('disables captcha refresh quietly without showing a retry toast when captcha image loading fails', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(1_778_000_000_000)
    const wrapper = await mountLogin()
    const toast = useToast()

    await wrapper.get('[data-testid="login-captcha-refresh"]').trigger('click')

    const loadingButton = wrapper.get('[data-testid="login-captcha-refresh"]')
    expect(loadingButton.attributes('disabled')).toBeDefined()
    expect(loadingButton.classes()).toContain('cursor-not-allowed')

    await wrapper.get('img[alt="图形验证码"]').trigger('error')

    const limitedButton = wrapper.get('[data-testid="login-captcha-refresh"]')
    expect(limitedButton.attributes('disabled')).toBeDefined()
    expect(limitedButton.classes()).toContain('cursor-not-allowed')
    expect(wrapper.find('img[alt="图形验证码"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('自动重试中')
    expect(toast.toasts.value).toHaveLength(0)

    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    const reloadingButton = wrapper.get('[data-testid="login-captcha-refresh"]')
    expect(reloadingButton.attributes('disabled')).toBeDefined()
    expect(wrapper.get('img[alt="图形验证码"]').attributes('src')).toBe('http://api.test/auth/captcha?t=1778000003000')

    await wrapper.get('img[alt="图形验证码"]').trigger('load')

    const restoredButton = wrapper.get('[data-testid="login-captcha-refresh"]')
    expect(restoredButton.attributes('disabled')).toBeUndefined()
    expect(restoredButton.classes()).not.toContain('cursor-not-allowed')
  })

  it('hides captcha field when captcha config is disabled', async () => {
    mockedAuthGet.mockResolvedValueOnce({ data: { enabled: false, passkey_enabled: false } })

    const wrapper = await mountLogin()

    expect(wrapper.text()).not.toContain('图形验证码')
    expect(wrapper.find('input[placeholder="请输入验证码"]').exists()).toBe(false)
    expect(wrapper.find('img[alt="图形验证码"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="login-passkey-button"]').exists()).toBe(false)
  })

  it('defaults to no captcha and no passkey when backend captcha config is unreachable', async () => {
    mockedAuthGet.mockRejectedValueOnce(new Error('config unavailable'))

    const wrapper = await mountLogin()

    expect(console.warn).toHaveBeenCalledWith(
      '加载登录验证码配置失败，使用默认配置',
      expect.any(Error)
    )
    expect(wrapper.text()).not.toContain('图形验证码')
    expect(wrapper.find('input[placeholder="请输入验证码"]').exists()).toBe(false)
    expect(wrapper.find('img[alt="图形验证码"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="login-passkey-button"]').exists()).toBe(false)
  })

  it('shows passkey login button only when enabled and completes passwordless login', async () => {
    mockedAuthGet
      .mockResolvedValueOnce({ data: { enabled: false, passkey_enabled: true } })
      .mockResolvedValueOnce({ data: { csrf_token: 'csrf-token' } })
    mockedAuthPost
      .mockResolvedValueOnce({
        data: {
          challenge_id: 'chal-001',
          public_key: { challenge: 'abc', rpId: 'localhost' },
        },
      })
      .mockResolvedValueOnce({
        data: {
          access_token: 'passkey-access-token',
          user: { username: 'admin', role: 'admin' },
          expires_in: 3600,
        },
      })
    mockedGetPasskeyAssertion.mockResolvedValueOnce({
      credential_id: 'cred-1',
      client_data_json: 'client-data',
      authenticator_data: 'auth-data',
      signature: 'sig',
    })

    const wrapper = await mountLogin()
    const passkeyButton = wrapper.get('[data-testid="login-passkey-button"]')
    await passkeyButton.trigger('click')
    await flushPromises()

    expect(mockedAuthPost).toHaveBeenNthCalledWith(1, '/auth/passkey/login/options', { username: 'HexTTX' }, { timeout: 5000 })
    expect(mockedAuthPost).toHaveBeenNthCalledWith(2, '/auth/passkey/login/verify', {
      challenge_id: 'chal-001',
      credential_id: 'cred-1',
      client_data_json: 'client-data',
      authenticator_data: 'auth-data',
      signature: 'sig',
    }, { timeout: 5000 })
    expect(useUserStore().token).toBe('passkey-access-token')
    expect(push).toHaveBeenCalledWith('/dashboard/overview')
  })

  it('switches to MFA verification step when login requires TOTP and completes login', async () => {
    mockedAuthGet
      .mockResolvedValueOnce({ data: { enabled: false, passkey_enabled: false } })
      .mockResolvedValueOnce({ data: { csrf_token: 'csrf-token' } })
    mockedAuthPost
      .mockResolvedValueOnce({
        data: {
          mfa_required: true,
          mfa_token: 'mfa-token-123',
          mfa_methods: ['totp', 'recovery_code'],
          username: 'root',
        },
      })
      .mockResolvedValueOnce({
        data: {
          access_token: 'mfa-access-token',
          user: { username: 'root', role: 'admin' },
          expires_in: 3600,
        },
      })

    const wrapper = await mountLogin()
    await inputByPlaceholder(wrapper, '请输入用户名').setValue('root')
    await inputByPlaceholder(wrapper, '请输入密码').setValue('secret')
    await loginButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="login-mfa-form"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('二次验证 · root')

    await wrapper.get('#login-mfa-code').setValue('123456')
    await wrapper.get('[data-testid="login-mfa-submit"]').trigger('click')
    await flushPromises()

    expect(mockedAuthPost).toHaveBeenLastCalledWith('/auth/login/mfa', {
      mfa_token: 'mfa-token-123',
      code: '123456',
    }, { timeout: 5000 })
    expect(useUserStore().token).toBe('mfa-access-token')
    expect(push).toHaveBeenCalledWith('/dashboard/overview')
  })

  it('logs in, stores csrf token and navigates home', async () => {
    mockedAuthPost.mockResolvedValueOnce({
      data: {
        access_token: 'access-token',
        user: { username: 'admin', role: 'admin' },
        expires_in: 3600
      }
    })
    mockedAuthGet
      .mockResolvedValueOnce({ data: { enabled: true } })
      .mockResolvedValueOnce({ data: { csrf_token: 'csrf-token' } })
    const wrapper = await mountLogin()
    const appStore = useAppStore()
    const resetSpy = vi.spyOn(appStore, 'reset')

    await inputByPlaceholder(wrapper, '请输入用户名').setValue('root')
    await inputByPlaceholder(wrapper, '请输入密码').setValue('secret')
    await inputByPlaceholder(wrapper, '请输入验证码').setValue('abcd')
    await loginButton(wrapper).trigger('click')
    await flushPromises()

    expect(mockedAuthPost).toHaveBeenCalledWith('/auth/login', {
      username: 'root',
      password: 'secret',
      captcha: 'abcd'
    }, { timeout: 5000 })
    expect(resetSpy).toHaveBeenCalled()

    const userStore = useUserStore()
    expect(userStore.token).toBe('access-token')
    expect(userStore.user).toEqual({ username: 'admin', role: 'admin' })
    expect(localStorage.getItem('csrf_token')).toBe('csrf-token')
    expect(push).toHaveBeenCalledWith('/dashboard/overview')
  })

  it('navigates home before a delayed csrf token request settles', async () => {
    let resolveCsrf: (value: { data: { csrf_token: string } }) => void = () => undefined
    mockedAuthPost.mockResolvedValueOnce({
      data: {
        access_token: 'access-token',
        user: { username: 'admin', role: 'admin' },
        expires_in: 3600
      }
    })
    mockedAuthGet
      .mockResolvedValueOnce({ data: { enabled: true } })
      .mockReturnValueOnce(new Promise(resolve => {
        resolveCsrf = resolve
      }))
    const wrapper = await mountLogin()

    await inputByPlaceholder(wrapper, '请输入用户名').setValue('root')
    await inputByPlaceholder(wrapper, '请输入密码').setValue('secret')
    await inputByPlaceholder(wrapper, '请输入验证码').setValue('abcd')
    await loginButton(wrapper).trigger('click')
    await flushPromises()

    try {
      expect(useUserStore().token).toBe('access-token')
      expect(push).toHaveBeenCalledWith('/dashboard/overview')
      expect(localStorage.getItem('csrf_token')).toBeNull()
    } finally {
      resolveCsrf({ data: { csrf_token: 'csrf-token' } })
      await flushPromises()
    }

    expect(localStorage.getItem('csrf_token')).toBe('csrf-token')
  })

  it('rejects empty required login fields before submitting', async () => {
    const wrapper = await mountLogin()

    await inputByPlaceholder(wrapper, '请输入用户名').setValue(' ')
    await inputByPlaceholder(wrapper, '请输入密码').setValue('')
    await inputByPlaceholder(wrapper, '请输入验证码').setValue('')
    await loginButton(wrapper).trigger('click')

    expect(wrapper.text()).toContain('请输入用户名')
    expect(mockedAuthPost).not.toHaveBeenCalled()
  })

  it('prevents duplicate login submissions while a request is pending', async () => {
    let resolveLogin: (value: unknown) => void = () => undefined
    mockedAuthPost.mockReturnValueOnce(new Promise(resolve => {
      resolveLogin = resolve
    }))
    const wrapper = await mountLogin()

    await inputByPlaceholder(wrapper, '请输入用户名').setValue('root')
    await inputByPlaceholder(wrapper, '请输入密码').setValue('secret')
    await inputByPlaceholder(wrapper, '请输入验证码').setValue('abcd')
    await loginButton(wrapper).trigger('click')
    await wrapper.get('form[aria-label="管理员登录"]').trigger('submit')

    expect(mockedAuthPost).toHaveBeenCalledTimes(1)

    resolveLogin({
      data: {
        access_token: 'access-token',
        user: { username: 'admin', role: 'admin' },
        expires_in: 3600,
      },
    })
    await flushPromises()
  })

  it('keeps login success flow when csrf token request fails', async () => {
    mockedAuthPost.mockResolvedValueOnce({
      data: {
        access_token: 'access-token',
        user: { username: 'admin', role: 'admin' },
        expires_in: 3600
      }
    })
    mockedAuthGet
      .mockResolvedValueOnce({ data: { enabled: true } })
      .mockRejectedValueOnce(new Error('csrf unavailable'))
    const wrapper = await mountLogin()

    await inputByPlaceholder(wrapper, '请输入用户名').setValue('root')
    await inputByPlaceholder(wrapper, '请输入密码').setValue('secret')
    await inputByPlaceholder(wrapper, '请输入验证码').setValue('abcd')
    await loginButton(wrapper).trigger('click')
    await flushPromises()

    const userStore = useUserStore()
    expect(userStore.token).toBe('access-token')
    expect(localStorage.getItem('csrf_token')).toBeNull()
    expect(console.warn).toHaveBeenCalledWith('获取 CSRF token 失败', expect.any(Error))
    expect(push).toHaveBeenCalledWith('/dashboard/overview')
    expect(wrapper.text()).not.toContain('登录失败')
  })

  it('shows a controlled error when navigation after login fails', async () => {
    mockedAuthPost.mockResolvedValueOnce({
      data: {
        access_token: 'access-token',
        user: { username: 'admin', role: 'admin' },
        expires_in: 3600
      }
    })
    mockedAuthGet
      .mockResolvedValueOnce({ data: { enabled: true } })
      .mockResolvedValueOnce({ data: { csrf_token: 'csrf-token' } })
    push.mockResolvedValueOnce(new Error('navigation unavailable'))
    const wrapper = await mountLogin()

    await inputByPlaceholder(wrapper, '请输入用户名').setValue('root')
    await inputByPlaceholder(wrapper, '请输入密码').setValue('secret')
    await inputByPlaceholder(wrapper, '请输入验证码').setValue('abcd')
    await loginButton(wrapper).trigger('click')
    await flushPromises()

    expect(console.error).toHaveBeenCalledWith('登录后导航失败', expect.any(Error))
    expect(wrapper.text()).toContain('登录成功，但无法进入系统，请刷新后重试')
  })

  it('identifies a dynamic import failure as a resource update', async () => {
    mockedAuthPost.mockResolvedValueOnce({
      data: {
        access_token: 'access-token',
        user: { username: 'admin', role: 'admin' },
        expires_in: 3600
      }
    })
    mockedAuthGet
      .mockResolvedValueOnce({ data: { enabled: true } })
      .mockResolvedValueOnce({ data: { csrf_token: 'csrf-token' } })
    push.mockRejectedValueOnce(new TypeError('Failed to fetch dynamically imported module'))
    const wrapper = await mountLogin()

    await inputByPlaceholder(wrapper, '请输入用户名').setValue('root')
    await inputByPlaceholder(wrapper, '请输入密码').setValue('secret')
    await inputByPlaceholder(wrapper, '请输入验证码').setValue('abcd')
    await loginButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('页面资源正在更新，请刷新后重试')
    expect(useUserStore().token).toBe('access-token')
  })

  it('requires password change, clears the revoked session, and prompts re-login on /login', async () => {
    mockedAuthPost.mockResolvedValueOnce({
      data: {
        access_token: 'access-token',
        user: { username: 'admin', role: 'admin', force_password_change: true },
        expires_in: 3600
      }
    })
    mockedAuthPut.mockResolvedValueOnce({ data: { message: '更新成功' } })
    mockedAuthGet
      .mockResolvedValueOnce({ data: { enabled: true } })
      .mockResolvedValueOnce({ data: { csrf_token: 'csrf-token' } })
    const wrapper = await mountLogin()
    const toast = useToast()

    await inputByPlaceholder(wrapper, '请输入用户名').setValue('root')
    await inputByPlaceholder(wrapper, '请输入密码').setValue('old-secret')
    await inputByPlaceholder(wrapper, '请输入验证码').setValue('abcd')
    await loginButton(wrapper).trigger('click')
    await flushPromises()

    expect(push).not.toHaveBeenCalled()
    expect(getBodyElement('[data-testid="force-password-change-dialog"]').textContent).toContain('必须修改密码')
    expect(getBodyElement('[data-testid="force-password-change-dialog"]').textContent).toContain('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')

    vi.spyOn(Date, 'now').mockReturnValue(1_778_000_000_888)
    await setBodyInput('[data-testid="force-password-change-new"]', 'NewSecret123')
    await setBodyInput('[data-testid="force-password-change-confirm"]', 'NewSecret123')
    getBodyElement('[data-testid="force-password-change-submit"]').click()
    await flushPromises()

    expect(mockedAuthPut).toHaveBeenCalledWith('/auth/me', {
      old_password: 'old-secret',
      new_password: 'NewSecret123'
    }, { timeout: 5000 })
    expect(document.body.querySelector('[data-testid="force-password-change-dialog"]')).toBeNull()
    expect(useUserStore().token).toBe('')
    expect(useUserStore().user).toBeNull()
    expect(useAppStore().apps).toEqual([])
    expect(push).not.toHaveBeenCalled()
    expect(inputValue(wrapper, '请输入用户名')).toBe('root')
    expect(inputValue(wrapper, '请输入密码')).toBe('')
    expect(inputValue(wrapper, '请输入验证码')).toBe('')
    expect(wrapper.get('img[alt="图形验证码"]').attributes('src')).toBe('http://api.test/auth/captcha?t=1778000000888')
    expect(toast.toasts.value[0]).toMatchObject({
      type: 'success',
      message: '密码修改成功，请使用新密码重新登录'
    })
    expect(consumeExplicitLogout()).toBe(true)
  })

  it('opens forced password change dialog for an existing forced session and clears session after update', async () => {
    const userStore = useUserStore()
    const appStore = useAppStore()
    userStore.setLogin('access-token', { username: 'admin', role: 'admin', force_password_change: true })
    appStore.apps = [{ app_id: 'app-1', name: 'Main App', status: 'active' }]
    mockedAuthPut.mockResolvedValueOnce({ data: { message: '更新成功' } })
    const toast = useToast()

    await mountLogin()

    expect(getBodyElement('[data-testid="force-password-change-dialog"]').textContent).toContain('必须修改密码')

    await setBodyInput('[data-testid="force-password-change-old"]', 'OldSecret123')
    await setBodyInput('[data-testid="force-password-change-new"]', 'NewSecret123')
    await setBodyInput('[data-testid="force-password-change-confirm"]', 'NewSecret123')
    getBodyElement('[data-testid="force-password-change-submit"]').click()
    await flushPromises()

    expect(mockedAuthPut).toHaveBeenCalledWith('/auth/me', {
      old_password: 'OldSecret123',
      new_password: 'NewSecret123'
    }, { timeout: 5000 })
    expect(document.body.querySelector('[data-testid="force-password-change-dialog"]')).toBeNull()
    expect(userStore.token).toBe('')
    expect(userStore.user).toBeNull()
    expect(appStore.apps).toEqual([])
    expect(push).not.toHaveBeenCalled()
    expect(toast.toasts.value[0]).toMatchObject({
      type: 'success',
      message: '密码修改成功，请使用新密码重新登录'
    })
    expect(consumeExplicitLogout()).toBe(true)
  })

  it('logs out forced session when password change dialog is closed', async () => {
    const userStore = useUserStore()
    userStore.setLogin('access-token', { username: 'admin', role: 'admin', force_password_change: true })

    await mountLogin()

    expect(getBodyElement('[data-testid="force-password-change-dialog"]').textContent).toContain('必须修改密码')
    getBodyButtonByText('Close').click()
    await flushPromises()

    expect(document.body.querySelector('[data-testid="force-password-change-dialog"]')).toBeNull()
    expect(userStore.token).toBe('')
    expect(userStore.user).toBeNull()
  })

  it('rejects unchanged password before submitting forced password change', async () => {
    mockedAuthPost.mockResolvedValueOnce({
      data: {
        access_token: 'access-token',
        user: { username: 'admin', role: 'admin', force_password_change: true },
        expires_in: 3600
      }
    })
    mockedAuthGet
      .mockResolvedValueOnce({ data: { enabled: true } })
      .mockResolvedValueOnce({ data: { csrf_token: 'csrf-token' } })
    const wrapper = await mountLogin()

    await inputByPlaceholder(wrapper, '请输入用户名').setValue('root')
    await inputByPlaceholder(wrapper, '请输入密码').setValue('old-secret')
    await inputByPlaceholder(wrapper, '请输入验证码').setValue('abcd')
    await loginButton(wrapper).trigger('click')
    await flushPromises()

    await setBodyInput('[data-testid="force-password-change-new"]', 'old-secret')
    await setBodyInput('[data-testid="force-password-change-confirm"]', 'old-secret')
    getBodyElement('[data-testid="force-password-change-submit"]').click()
    await flushPromises()

    expect(getBodyElement('[data-testid="force-password-change-dialog"]').textContent).toContain('新密码不能与当前密码相同')
    expect(mockedAuthPut).not.toHaveBeenCalled()
  })

  it('rejects weak forced password change before submitting', async () => {
    mockedAuthPost.mockResolvedValueOnce({
      data: {
        access_token: 'access-token',
        user: { username: 'admin', role: 'admin', force_password_change: true },
        expires_in: 3600
      }
    })
    mockedAuthGet
      .mockResolvedValueOnce({ data: { enabled: true } })
      .mockResolvedValueOnce({ data: { csrf_token: 'csrf-token' } })
    const wrapper = await mountLogin()

    await inputByPlaceholder(wrapper, '请输入用户名').setValue('root')
    await inputByPlaceholder(wrapper, '请输入密码').setValue('old-secret')
    await inputByPlaceholder(wrapper, '请输入验证码').setValue('abcd')
    await loginButton(wrapper).trigger('click')
    await flushPromises()

    await setBodyInput('[data-testid="force-password-change-new"]', 'new-password')
    await setBodyInput('[data-testid="force-password-change-confirm"]', 'new-password')
    getBodyElement('[data-testid="force-password-change-submit"]').click()
    await flushPromises()

    expect(getBodyElement('[data-testid="force-password-change-dialog"]').textContent).toContain('密码需为 8-16 位，且同时包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(mockedAuthPut).not.toHaveBeenCalled()
  })

  it('shows error, clears captcha and refreshes captcha image when login fails', async () => {
    mockedAuthPost.mockRejectedValueOnce({ response: { data: { message: '验证码错误' } } })
    const wrapper = await mountLogin()

    await inputByPlaceholder(wrapper, '请输入验证码').setValue('abcd')
    vi.mocked(Date.now).mockReturnValue(1_778_000_000_999)
    await loginButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('验证码错误')
    expect(inputValue(wrapper, '请输入验证码')).toBe('')
    expect(wrapper.get('img[alt="图形验证码"]').attributes('src')).toBe('http://api.test/auth/captcha?t=1778000000999')
    expect(push).not.toHaveBeenCalled()
  })

  it('shows a toast when login is rate limited', async () => {
    mockedAuthPost.mockRejectedValueOnce({
      response: {
        status: 429,
        data: { message: '请求过于频繁' },
      },
    })
    const wrapper = await mountLogin()
    const toast = useToast()

    await inputByPlaceholder(wrapper, '请输入验证码').setValue('abcd')
    await loginButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('请求过于频繁')
    expect(toast.toasts.value[0]).toMatchObject({
      type: 'warning',
      message: '请求过于频繁',
    })
    expect(push).not.toHaveBeenCalled()
  })

  it('switches theme mode and clears transition class', async () => {
    vi.useFakeTimers()
    const wrapper = await mountLogin()

    const darkToggle = wrapper.get('button.absolute')
    expect(darkToggle.attributes('type')).toBe('button')
    expect(darkToggle.attributes('aria-label')).toBe('切换为深色模式')

    await darkToggle.trigger('click')

    expect(localStorage.getItem('vueuse-color-scheme')).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(document.documentElement.classList.contains('theme-transition')).toBe(true)

    await vi.advanceTimersByTimeAsync(300)

    expect(document.documentElement.classList.contains('theme-transition')).toBe(false)

    const lightToggle = wrapper.get('button.absolute')
    expect(lightToggle.attributes('type')).toBe('button')
    expect(lightToggle.attributes('aria-label')).toBe('切换为浅色模式')

    await lightToggle.trigger('click')

    expect(localStorage.getItem('vueuse-color-scheme')).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)

    vi.useRealTimers()
  })
})
