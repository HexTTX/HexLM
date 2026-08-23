/******************************************************************************
 *  File: frontend/src/components/HexLMBrandMark.test.ts
 *  Description: Frontend module for HexLMBrandMark test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-05
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { mount } from '@vue/test-utils'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import HexLMBrandMark from './HexLMBrandMark.vue'
import { HEXLM_BRAND_MARK_PATHS } from '@/lib/theme-brand-mark'

describe('HexLMBrandMark', () => {
  it('renders the shared paths with theme variables and caller viewBox', () => {
    const wrapper = mount(HexLMBrandMark, {
      attrs: {
        'data-testid': 'brand-mark',
        'view-box': '36 34 128 134',
      },
    })

    expect(wrapper.attributes('viewBox')).toBe('36 34 128 134')
    expect(wrapper.attributes('aria-hidden')).toBe('true')
    expect(wrapper.attributes('focusable')).toBe('false')
    expect(wrapper.attributes('data-testid')).toBe('brand-mark')
    expect(wrapper.findAll('path')).toHaveLength(2)
    expect(wrapper.find('path').attributes('d')).toBe(HEXLM_BRAND_MARK_PATHS.accent)
    expect(wrapper.findAll('path')[1]?.attributes('d')).toBe(HEXLM_BRAND_MARK_PATHS.outline)
    expect(wrapper.find('path').attributes('fill')).toBe('var(--hexlm-brand-accent, hsl(160 84% 33%))')
    expect(wrapper.findAll('path')[1]?.attributes('fill')).toBe('var(--hexlm-brand-outline, currentColor)')
  })

  it('installs the brand observer before mounting the app', () => {
    const source = readFileSync(resolve(process.cwd(), 'src/main.ts'), 'utf8')
    const observerIndex = source.indexOf('installBrandMarkObserver(getCurrentThemeBrandMark)')
    const mountIndex = source.indexOf("app.mount('#app')")

    expect(observerIndex).toBeGreaterThanOrEqual(0)
    expect(observerIndex).toBeLessThan(mountIndex)
  })
})
