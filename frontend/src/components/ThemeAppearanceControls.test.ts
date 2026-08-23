/******************************************************************************
 *  File: frontend/src/components/ThemeAppearanceControls.test.ts
 *  Description: Frontend module for ThemeAppearanceControls test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-01
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import ThemeAppearanceControls from './ThemeAppearanceControls.vue'
import Slider from './ui/slider/Slider.vue'
import { DEFAULT_APPEARANCE_PREFERENCES } from '@/types/appearance'

describe('ThemeAppearanceControls', () => {
  beforeEach(() => {
    vi.stubGlobal('ResizeObserver', class {
      observe() {}
      unobserve() {}
      disconnect() {}
    })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  function mountControls() {
    return mount(ThemeAppearanceControls, {
      props: {
        surface: 'admin',
        preferences: { ...DEFAULT_APPEARANCE_PREFERENCES, background: { kind: 'none' } },
        backgroundPreviewUrl: null,
      },
    })
  }

  it('shows the four appearance rows in the approved order', () => {
    const wrapper = mountControls()
    const rows = wrapper.findAll('[data-appearance-row]').map(row => row.attributes('data-appearance-row'))

    expect(rows).toEqual(['background', 'font', 'blur', 'opacity'])
    expect(wrapper.get('[data-appearance-controls]').classes()).toEqual(expect.arrayContaining(['pl-4', 'pr-[26px]']))
    expect(wrapper.text()).toContain('背景图片')
    expect(wrapper.text()).toContain('字体设置')
    expect(wrapper.text()).toContain('背景模糊')
    expect(wrapper.text()).toContain('面板透明')
  })

  it('keeps font, blur and opacity controls directly visible', () => {
    const wrapper = mountControls()

    expect(wrapper.get('[data-testid="appearance-font-select"]').isVisible()).toBe(true)
    expect(wrapper.get('[data-testid="appearance-blur-slider"]').isVisible()).toBe(true)
    expect(wrapper.get('[data-testid="appearance-opacity-slider"]').isVisible()).toBe(true)
    expect(wrapper.findAll('[data-appearance-collapsible]')).toHaveLength(1)
  })

  it('expands only the background editor and keeps the file input visually hidden', async () => {
    const wrapper = mountControls()

    expect(wrapper.find('[data-testid="background-editor"]').exists()).toBe(false)
    await wrapper.get('[data-testid="background-toggle"]').trigger('click')

    expect(wrapper.find('[data-testid="background-editor"]').exists()).toBe(true)
    expect(wrapper.get('input[type="file"]').isVisible()).toBe(false)
    expect(wrapper.find('[data-testid="background-url"]').exists()).toBe(true)
  })

  it('associates background inputs with accessible labels', async () => {
    const wrapper = mountControls()

    await wrapper.get('[data-testid="background-toggle"]').trigger('click')

    const urlInput = wrapper.get('[data-testid="background-url"]')
    const fileInput = wrapper.get('[data-testid="background-file"]')

    expect(urlInput.attributes('id')).toBe('appearance-background-url')
    expect(wrapper.get(`label[for="${urlInput.attributes('id')}"]`).text()).toBe('图片地址')
    expect(fileInput.attributes('id')).toBe('appearance-background-file')
    expect(wrapper.get(`label[for="${fileInput.attributes('id')}"]`).text()).toBe('选择背景图片')
  })

  it('places the image picker before the background URL controls', async () => {
    const wrapper = mountControls()

    await wrapper.get('[data-testid="background-toggle"]').trigger('click')

    expect(wrapper.get('[data-testid="background-editor"]').findAll('button').map(button => button.attributes('data-testid'))).toEqual([
      'background-file-trigger',
      'background-apply',
    ])
  })

  it('emits background and slider changes without hiding the direct controls', async () => {
    const wrapper = mountControls()

    await wrapper.get('[data-testid="background-toggle"]').trigger('click')
    await wrapper.get('[data-testid="background-url"]').setValue('https://example.com/wallpaper.jpg')
    await wrapper.get('[data-testid="background-apply"]').trigger('click')

    expect(wrapper.emitted('set-background-url')).toEqual([['https://example.com/wallpaper.jpg']])

    wrapper.findAllComponents(Slider)[0]!.vm.$emit('update:modelValue', 12)
    wrapper.findAllComponents(Slider)[1]!.vm.$emit('update:modelValue', 0.72)

    expect(wrapper.emitted('update:blur-intensity')).toEqual([[12]])
    expect(wrapper.emitted('update:panel-opacity')).toEqual([[0.72]])
  })
})
