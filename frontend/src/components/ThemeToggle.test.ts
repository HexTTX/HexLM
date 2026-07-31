import { nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import ThemeToggle from './ThemeToggle.vue'

const mode = ref<'light' | 'dark'>('light')
const confirm = vi.hoisted(() => vi.fn())
const wrappers: VueWrapper[] = []
const componentPath = resolve(process.cwd(), 'src/components/ThemeToggle.vue')

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return {
    ...actual,
    useColorMode: () => mode
  }
})

vi.mock('@/composables/useConfirm', () => ({
  useConfirm: () => ({ confirm }),
}))

describe('ThemeToggle', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.stubGlobal('ResizeObserver', class {
      observe() {}
      unobserve() {}
      disconnect() {}
    })
    mode.value = 'light'
    localStorage.clear()
    document.documentElement.className = ''
    confirm.mockReset()
    confirm.mockResolvedValue(true)
  })

  afterEach(() => {
    for (const wrapper of wrappers.splice(0)) {
      wrapper.unmount()
    }
    vi.runOnlyPendingTimers()
    vi.useRealTimers()
    vi.unstubAllGlobals()
    document.documentElement.className = ''
    document.body.innerHTML = ''
  })

  function mountThemeToggle(options?: Parameters<typeof mount<typeof ThemeToggle>>[1]) {
    const wrapper = mount(ThemeToggle, options)
    wrappers.push(wrapper)
    return wrapper
  }

  function buttonByLabel(wrapper: VueWrapper, label: string) {
    return wrapper.get(`button[aria-label="${label}"]`)
  }

  it('opens the theme drawer from a top-right palette button', async () => {
    const wrapper = mountThemeToggle({
      props: { surface: 'admin' },
    })

    const trigger = buttonByLabel(wrapper, '切换主题')
    expect(trigger.attributes('aria-label')).toBe('切换主题')
    expect(wrapper.find('button[aria-label="切换到暗色模式"]').exists()).toBe(true)

    await trigger.trigger('click')

    expect(document.body.textContent).toContain('主题风格')
    expect(document.body.textContent).toContain('HexLM')
    expect(document.body.querySelector('[data-testid="theme-card-default"]')).not.toBeNull()
  })

  it('keeps the drawer root mounted during close transitions', () => {
    const source = readFileSync(componentPath, 'utf8')

    expect(source).toContain('.drawer-enter-active,')
    expect(source).toContain('.drawer-leave-active {')
    expect(source).toContain('transition: opacity 0.25s ease;')
  })

  it('shows admin sync targets in admin surface', async () => {
    const wrapper = mountThemeToggle({
      props: { surface: 'admin' },
    })

    await buttonByLabel(wrapper, '切换主题').trigger('click')

    expect(document.body.textContent).toContain('管理后台')
    expect(document.body.textContent).not.toContain('代理后台')
    expect(document.body.textContent).toContain('在线商城')
  })

  it('closes the theme drawer with Escape', async () => {
    const wrapper = mountThemeToggle()

    await buttonByLabel(wrapper, '切换主题').trigger('click')
    expect(document.body.textContent).toContain('主题风格')

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()

    expect(document.body.textContent).not.toContain('主题风格')
  })

  it('hides admin sync target in agent surface', async () => {
    const wrapper = mountThemeToggle({
      props: { surface: 'agent' },
    })

    await buttonByLabel(wrapper, '切换主题').trigger('click')

    expect(document.body.textContent).not.toContain('管理后台')
    expect(document.body.textContent).toContain('代理后台')
    expect(document.body.textContent).toContain('在线商城')
  })

  it('keeps the existing light and dark mode button next to the theme button', async () => {
    const wrapper = mountThemeToggle()

    await buttonByLabel(wrapper, '切换到暗色模式').trigger('click')
    await nextTick()

    expect(mode.value).toBe('dark')
    expect(document.documentElement.classList.contains('theme-transition')).toBe(true)

    vi.advanceTimersByTime(300)
    await nextTick()

    expect(document.documentElement.classList.contains('theme-transition')).toBe(false)

    await buttonByLabel(wrapper, '切换到亮色模式').trigger('click')
    await nextTick()
    expect(mode.value).toBe('light')
  })

  it('shows all 20 theme cards in the drawer', async () => {
    const wrapper = mountThemeToggle({ props: { surface: 'admin' } })
    await buttonByLabel(wrapper, '切换主题').trigger('click')

    const cards = document.body.querySelectorAll('[data-testid^="theme-card-"]')
    expect(cards.length).toBe(20)
  })

  it('keeps appearance controls above the scrollable theme list and resets only appearance state', async () => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({
      background: { kind: 'url', url: 'https://example.com/wallpaper.jpg' },
      fontFamily: 'inter',
      panelOpacity: 0.72,
      blurIntensity: 12,
    }))

    const wrapper = mountThemeToggle({ props: { surface: 'admin' } })
    await buttonByLabel(wrapper, '切换主题').trigger('click')

    expect(document.body.querySelector('[data-appearance-controls]')).not.toBeNull()
    expect(document.body.querySelector('[data-theme-list]')?.className).toContain('overflow-y-auto')
    expect(document.body.textContent).toContain('背景图片')
    expect(document.body.textContent).toContain('字体设置')
    expect(document.body.textContent).toContain('背景模糊')
    expect(document.body.textContent).toContain('面板透明')
    expect(document.body.textContent).toContain('恢复默认')

    await document.body.querySelector<HTMLButtonElement>('[data-testid="appearance-reset"]')?.click()
    await nextTick()

    expect(confirm).toHaveBeenCalledTimes(1)
    expect(localStorage.getItem('hexlm-appearance:admin')).toContain('"panelOpacity":1')
    expect(localStorage.getItem('hexlm-theme-palette:admin')).toBeNull()
  })

  it('applies theme and shows active indicator', async () => {
    const wrapper = mountThemeToggle({ props: { surface: 'admin' } })
    await buttonByLabel(wrapper, '切换主题').trigger('click')

    const emberCard = document.body.querySelector('[data-testid="theme-card-ember"]') as HTMLElement
    expect(emberCard).not.toBeNull()
    emberCard.click()
    await nextTick()

    expect(document.documentElement.classList.contains('theme-ember')).toBe(true)
    expect(localStorage.getItem('hexlm-theme-palette:admin')).toBe('ember')
  })
})
