/******************************************************************************
 *  File: frontend/src/components/ThemeToggle.test.ts
 *  Description: Frontend module for ThemeToggle test, with helpers and types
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

import { nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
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

  it('renders targets and visual styles as equal toolbar columns', async () => {
    const originalMetrics = {
      offsetWidth: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetWidth'),
      offsetHeight: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetHeight'),
      offsetLeft: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetLeft'),
    }
    const observerCallbacks: ResizeObserverCallback[] = []
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) {
        observerCallbacks.push(callback)
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    })
    Object.defineProperties(HTMLElement.prototype, {
      offsetWidth: { configurable: true, get() { return 96 } },
      offsetHeight: { configurable: true, get() { return 32 } },
      offsetLeft: { configurable: true, get() { return this.getAttribute('data-value') === 'dynamic' ? 96 : 0 } },
    })

    try {
      const wrapper = mountThemeToggle({
        props: { surface: 'admin' },
      })

      await buttonByLabel(wrapper, '切换主题').trigger('click')
      observerCallbacks.forEach(callback => callback([], {} as ResizeObserver))
      await flushPromises()

      const toolbar = document.body.querySelector('[data-testid="theme-toolbar"]') as HTMLElement
      expect(Array.from(toolbar.querySelectorAll('button')).map(button => button.textContent?.trim())).toEqual([
        '管理后台',
        '在线商城',
        '轻量',
        '高级',
      ])
      expect(toolbar.className).toContain('grid-cols-3')
      expect(toolbar.querySelector('[aria-hidden="true"][data-theme-divider]')).toBeNull()
      const styleTabs = toolbar.querySelector('[data-testid="appearance-style-tabs"]') as HTMLElement
      expect(styleTabs.getAttribute('role')).toBe('tablist')
      expect(styleTabs.parentElement?.classList.contains('flex')).toBe(true)
      expect(styleTabs.parentElement?.classList.contains('self-stretch')).toBe(true)
      expect(styleTabs.parentElement?.classList.contains('items-center')).toBe(true)
      expect(styleTabs.querySelector('.hexlm-tabs-indicator')).not.toBeNull()
      expect(toolbar.querySelector('[data-testid="appearance-style-simple"]')?.getAttribute('role')).toBe('tab')
      expect(toolbar.querySelector('[data-testid="appearance-style-dynamic"]')?.getAttribute('role')).toBe('tab')
      expect(toolbar.querySelector('[data-testid="appearance-style-simple"]')?.getAttribute('data-state')).toBe('inactive')
      expect(toolbar.querySelector('[data-testid="appearance-style-dynamic"]')?.getAttribute('data-state')).toBe('active')
    } finally {
      for (const [property, descriptor] of Object.entries(originalMetrics)) {
        if (descriptor) {
          Object.defineProperty(HTMLElement.prototype, property, descriptor)
        } else {
          Reflect.deleteProperty(HTMLElement.prototype, property)
        }
      }
    }
  })

  it('writes a style only to the selected target and applies it to the active surface', async () => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: 'dynamic' }))
    localStorage.setItem('hexlm-appearance:admin-shop', JSON.stringify({ visualStyle: 'dynamic' }))
    const wrapper = mountThemeToggle({ props: { surface: 'admin' } })

    await buttonByLabel(wrapper, '切换主题').trigger('click')
    document.body.querySelector<HTMLButtonElement>('[data-testid="theme-target-admin-shop"]')?.click()
    document.body.querySelector<HTMLButtonElement>('[data-testid="theme-target-admin"]')?.click()
    document.body.querySelector<HTMLButtonElement>('[data-testid="appearance-style-simple"]')?.click()
    await nextTick()

    expect(JSON.parse(localStorage.getItem('hexlm-appearance:admin-shop') || '{}').visualStyle).toBe('simple')
    expect(JSON.parse(localStorage.getItem('hexlm-appearance:admin') || '{}').visualStyle).toBe('dynamic')
    expect(document.documentElement.dataset.appearanceStyle).toBe('dynamic')
  })

  it('persists a style once for one pointer selection', async () => {
    const wrapper = mountThemeToggle({ props: { surface: 'admin' } })
    await buttonByLabel(wrapper, '切换主题').trigger('click')
    const setItem = vi.spyOn(window.localStorage, 'setItem')
    const styleTab = document.body.querySelector<HTMLButtonElement>('[data-testid="appearance-style-simple"]')

    expect(styleTab).not.toBeNull()
    styleTab?.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
    styleTab?.click()
    await nextTick()

    expect(setItem.mock.calls.filter(([key]) => key === 'hexlm-appearance:admin')).toHaveLength(1)
  })

  it('shows a mixed state and updates every selected target together', async () => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: 'dynamic' }))
    localStorage.setItem('hexlm-appearance:admin-shop', JSON.stringify({ visualStyle: 'simple' }))
    const wrapper = mountThemeToggle({ props: { surface: 'admin' } })

    await buttonByLabel(wrapper, '切换主题').trigger('click')
    document.body.querySelector<HTMLButtonElement>('[data-testid="theme-target-admin-shop"]')?.click()
    await nextTick()

    expect(document.body.querySelector('[data-testid="appearance-style-mixed"]')).not.toBeNull()
    expect(document.body.querySelector('[data-testid="appearance-style-simple"]')?.getAttribute('data-state')).toBe('inactive')
    expect(document.body.querySelector('[data-testid="appearance-style-dynamic"]')?.getAttribute('data-state')).toBe('inactive')

    document.body.querySelector<HTMLButtonElement>('[data-testid="appearance-style-dynamic"]')?.click()
    await nextTick()

    expect(JSON.parse(localStorage.getItem('hexlm-appearance:admin') || '{}').visualStyle).toBe('dynamic')
    expect(JSON.parse(localStorage.getItem('hexlm-appearance:admin-shop') || '{}').visualStyle).toBe('dynamic')
    expect(document.documentElement.dataset.appearanceStyle).toBe('dynamic')
  })

  it('falls back to the current surface when no target is selected', async () => {
    const wrapper = mountThemeToggle({ props: { surface: 'admin' } })

    await buttonByLabel(wrapper, '切换主题').trigger('click')
    document.body.querySelector<HTMLButtonElement>('[data-testid="theme-target-admin"]')?.click()
    document.body.querySelector<HTMLButtonElement>('[data-testid="appearance-style-simple"]')?.click()
    await nextTick()

    expect(JSON.parse(localStorage.getItem('hexlm-appearance:admin') || '{}').visualStyle).toBe('simple')
    expect(JSON.parse(localStorage.getItem('hexlm-appearance:admin-shop') || '{}').visualStyle).toBeUndefined()
    expect(document.documentElement.dataset.appearanceStyle).toBe('simple')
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

  it('cleans up the visual-style transition after 300ms', async () => {
    const wrapper = mountThemeToggle()

    await buttonByLabel(wrapper, '切换主题').trigger('click')
    await nextTick()
    const styleButton = document.body.querySelector<HTMLButtonElement>('[data-testid="appearance-style-simple"]')
    expect(styleButton).not.toBeNull()
    styleButton?.click()

    expect(document.documentElement.classList.contains('theme-transition')).toBe(true)
    vi.advanceTimersByTime(299)
    expect(document.documentElement.classList.contains('theme-transition')).toBe(true)

    vi.advanceTimersByTime(1)
    expect(document.documentElement.classList.contains('theme-transition')).toBe(false)
  })

  it('shows all 20 theme cards in the drawer', async () => {
    const wrapper = mountThemeToggle({ props: { surface: 'admin' } })
    await buttonByLabel(wrapper, '切换主题').trigger('click')

    const cards = document.body.querySelectorAll('[data-testid^="theme-card-"]')
    expect(cards).toHaveLength(20)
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
    const themeList = document.body.querySelector('[data-theme-list]')
    expect(themeList?.className).toContain('overflow-y-auto')
    expect(themeList?.className).toContain('[scrollbar-gutter:stable]')
    expect(themeList?.firstElementChild?.className).toContain('grid-cols-2')
    expect(document.body.textContent).toContain('背景图片')
    expect(document.body.textContent).toContain('字体设置')
    expect(document.body.textContent).toContain('背景模糊')
    expect(document.body.textContent).toContain('面板透明')
    expect(document.body.textContent).toContain('恢复默认')

    await document.body.querySelector<HTMLButtonElement>('[data-testid="appearance-reset"]')?.click()
    await nextTick()

    expect(confirm).toHaveBeenCalledTimes(1)
    expect(localStorage.getItem('hexlm-appearance:admin')).toContain('"panelOpacity":1')
    expect(localStorage.getItem('hexlm-appearance:admin')).toContain('"visualStyle":"dynamic"')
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
