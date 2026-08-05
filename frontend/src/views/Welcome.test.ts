import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import Welcome from './Welcome.vue'
import { publicApi } from '@/lib/axios'

const push = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push })
}))

vi.mock('@/lib/axios', () => ({
  publicApi: {
    get: vi.fn()
  }
}))

const mockedPublicGet = vi.mocked(publicApi.get)

async function mountWelcome() {
  const wrapper = mount(Welcome)
  await flushPromises()
  return wrapper
}

function enterButton(wrapper: ReturnType<typeof mount>) {
  const button = wrapper.findAll('button').find(item =>
    item.text().includes('进入系统')
    || item.text().includes('正在进入')
    || item.text().includes('检测中')
  )
  if (!button) {
    throw new Error('Enter button not found')
  }
  return button
}

async function clickEnterAndRunAnimation(wrapper: ReturnType<typeof mount>) {
  await enterButton(wrapper).trigger('click')
  expect(wrapper.text()).toContain('正在进入...')
  await vi.advanceTimersByTimeAsync(600)
  await flushPromises()
}

describe('Welcome', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.clearAllMocks()
    localStorage.clear()
    document.documentElement.classList.remove('dark', 'theme-transition')
    mockedPublicGet.mockResolvedValue({ data: { installed: true } })
  })

  afterEach(() => {
    vi.runOnlyPendingTimers()
    vi.useRealTimers()
    vi.restoreAllMocks()
    localStorage.clear()
    document.documentElement.classList.remove('dark', 'theme-transition')
  })

  it('renders loading state and then the welcome entry content', async () => {
    const pending = new Promise<{ data: { installed: boolean } }>(() => undefined)
    mockedPublicGet.mockReturnValueOnce(pending)
    const wrapper = mount(Welcome)

    expect(wrapper.text()).toContain('Hex')
    expect(wrapper.text()).toContain('LM')
    expect(wrapper.text()).toContain('授权管理平台')
    expect(wrapper.text()).toContain('安全 · 稳定 · 高效')
    expect(wrapper.text()).toContain('© 2025 HexLM')
    expect(wrapper.text()).not.toContain('© 2024 HexLM')
    expect(wrapper.text()).toContain('安全加密')
    expect(wrapper.text()).toContain('高效稳定')
    expect(wrapper.text()).toContain('云端同步')
    expect(wrapper.text()).toContain('权限管理')
    expect(wrapper.text()).toContain('检测中...')
    expect(enterButton(wrapper).attributes('disabled')).toBeDefined()
    expect(mockedPublicGet).toHaveBeenCalledWith('/api/install/status')

    mockedPublicGet.mockResolvedValueOnce({ data: { installed: true } })
    const resolvedWrapper = await mountWelcome()

    expect(resolvedWrapper.text()).toContain('进入系统')
    expect(enterButton(resolvedWrapper).attributes('disabled')).toBeUndefined()
  })

  it('uses the login-sized frameless brand icon with hover heartbeat animation', async () => {
    const wrapper = await mountWelcome()
    const brandIcon = wrapper.get('[data-testid="welcome-brand-icon"]')

    expect(brandIcon.classes()).toContain('w-24')
    expect(brandIcon.classes()).toContain('h-24')
    expect(brandIcon.classes()).toContain('animate-heartbeat')
    expect(brandIcon.attributes('viewBox')).toBe('36 34 128 134')
    expect(brandIcon.attributes('aria-hidden')).toBe('true')
    expect(brandIcon.attributes('focusable')).toBe('false')
    expect(wrapper.find('.w-28.h-28.rounded-3xl').exists()).toBe(false)
    expect(wrapper.find('.animate-ping').exists()).toBe(false)
  })

  it('uses palette tokens and visual-style hooks for the welcome surface while keeping the footer brand neutral', async () => {
    const wrapper = await mountWelcome()

    expect(wrapper.classes()).toContain('bg-background')
    expect(wrapper.classes()).toContain('app-shell')
    expect(wrapper.classes()).toContain('public-entry-viewport')
    expect(wrapper.find('.public-entry-visual-backdrop').classes()).toEqual(expect.arrayContaining([
      'from-background',
      'via-background',
      'to-muted',
    ]))
    expect(wrapper.find('.public-entry-visual-decorations').exists()).toBe(true)
    expect(enterButton(wrapper).classes()).toEqual(expect.arrayContaining([
      'bg-primary',
      'text-primary-foreground',
      'hover:bg-primary/90',
      'shadow-primary/30',
    ]))

    const footerBrand = wrapper.findAll('p').find(item => item.text().includes('© 2025 HexLM'))
    expect(footerBrand).toBeDefined()
    expect(footerBrand?.find('.text-hexlm-brand-accent').exists()).toBe(false)
  })

  it('navigates to login when install status is installed', async () => {
    const wrapper = await mountWelcome()

    await clickEnterAndRunAnimation(wrapper)

    expect(push).toHaveBeenCalledWith('/login')
  })

  it('navigates to install when install status is not installed', async () => {
    mockedPublicGet.mockResolvedValueOnce({ data: { installed: false } })
    const wrapper = await mountWelcome()

    await clickEnterAndRunAnimation(wrapper)

    expect(push).toHaveBeenCalledWith('/install')
  })

  it('falls back to login when install status request fails', async () => {
    mockedPublicGet.mockRejectedValueOnce(new Error('network error'))
    const wrapper = await mountWelcome()

    await clickEnterAndRunAnimation(wrapper)

    expect(push).toHaveBeenCalledWith('/login')
  })

  it('switches theme mode and clears transition class', async () => {
    const wrapper = await mountWelcome()

    await wrapper.get('button.absolute').trigger('click')

    expect(localStorage.getItem('vueuse-color-scheme')).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(document.documentElement.classList.contains('theme-transition')).toBe(true)

    await vi.advanceTimersByTimeAsync(300)

    expect(document.documentElement.classList.contains('theme-transition')).toBe(false)

    await wrapper.get('button.absolute').trigger('click')

    expect(localStorage.getItem('vueuse-color-scheme')).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
  })
})
