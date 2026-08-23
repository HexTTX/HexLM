/******************************************************************************
 *  File: frontend/src/components/CompactDesktopRefreshButton.test.ts
 *  Description: Frontend module for CompactDesktopRefreshButton test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-24
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import CompactDesktopRefreshButton from './CompactDesktopRefreshButton.vue'
import { setListViewport } from '@/test/listViewport'

const wrappers: VueWrapper[] = []

function mountRefreshButton(props: {
  label: string
  loading?: boolean
  disabled?: boolean
}) {
  const wrapper = mount(CompactDesktopRefreshButton, {
    props,
    attrs: { 'data-testid': 'compact-refresh-button' },
  })
  wrappers.push(wrapper)
  return wrapper
}

afterEach(() => {
  for (const wrapper of wrappers.splice(0)) {
    wrapper.unmount()
  }
  document.body.innerHTML = ''
})

describe('CompactDesktopRefreshButton', () => {
  it('teleports a ghost icon refresh button only on compact desktop', async () => {
    document.body.innerHTML = '<div id="app-header-actions"></div>'
    setListViewport(true, 640, 990)

    const wrapper = mountRefreshButton({ label: '刷新页面数据' })
    await nextTick()

    const button = document.querySelector<HTMLButtonElement>('[data-testid="compact-refresh-button"]')
    expect(button).not.toBeNull()
    expect(button?.getAttribute('aria-label')).toBe('刷新页面数据')
    expect(button?.classList.contains('h-9')).toBe(true)
    expect(button?.classList.contains('w-9')).toBe(true)
    expect(button?.classList.contains('app-control-panel')).toBe(false)
    expect(button?.classList.contains('hover:bg-accent')).toBe(true)
    expect(button?.classList.contains('border')).toBe(false)

    button?.click()
    expect(wrapper.emitted('refresh')).toHaveLength(1)
  })

  it('keeps the refresh control out of the top bar on mobile and wide desktop', async () => {
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-header-actions"></div>'
    setListViewport(false, 640, 390)
    mountRefreshButton({ label: '刷新页面数据' })
    await nextTick()
    expect(document.querySelector('[data-testid="compact-refresh-button"]')).toBeNull()

    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-header-actions"></div>'
    setListViewport(true, 640, 1440)
    mountRefreshButton({ label: '刷新页面数据' })
    await nextTick()
    expect(document.querySelector('[data-testid="compact-refresh-button"]')).toBeNull()
  })

  it('renders the supplied full refresh button only on wide desktop', async () => {
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-header-actions"></div>'
    setListViewport(true, 640, 1440)

    mount(CompactDesktopRefreshButton, {
      props: { label: '刷新页面数据' },
      slots: {
        default: '<button data-testid="wide-refresh-button">刷新</button>',
      },
    })
    await nextTick()

    expect(document.querySelector('#page-header-actions [data-testid="wide-refresh-button"]')).not.toBeNull()
    expect(document.querySelector('#app-header-actions [data-testid="wide-refresh-button"]')).toBeNull()
  })

  it('keeps the supplied refresh button in its existing page slot on mobile', async () => {
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-header-actions"></div>'
    setListViewport(false, 640, 390)

    mount(CompactDesktopRefreshButton, {
      props: { label: '刷新页面数据' },
      slots: {
        default: '<button data-testid="mobile-refresh-button">刷新</button>',
      },
    })
    await nextTick()

    expect(document.querySelector('#page-header-actions [data-testid="mobile-refresh-button"]')).not.toBeNull()
    expect(document.querySelector('#app-header-actions [data-testid="mobile-refresh-button"]')).toBeNull()
  })

  it('reflects the page refresh loading state as a disabled spinning control', async () => {
    document.body.innerHTML = '<div id="app-header-actions"></div>'
    setListViewport(true, 640, 990)
    mountRefreshButton({ label: '刷新页面数据', loading: true })
    await nextTick()

    const button = document.querySelector<HTMLButtonElement>('[data-testid="compact-refresh-button"]')
    expect(button?.disabled).toBe(true)
    expect(button?.querySelector('svg')?.classList.contains('animate-spin')).toBe(true)
  })

  it('does not teleport or warn when the compact desktop header target is unavailable', async () => {
    document.body.innerHTML = '<div id="page-header-actions"></div>'
    setListViewport(true, 640, 990)
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined)

    const wrapper = mountRefreshButton({ label: '刷新页面数据' })
    await nextTick()

    expect(document.querySelector('[data-testid="compact-refresh-button"]')).toBeNull()
    expect(warn).not.toHaveBeenCalled()

    expect(() => wrapper.unmount()).not.toThrow()
    wrappers.splice(wrappers.indexOf(wrapper), 1)
    warn.mockRestore()
  })

})
