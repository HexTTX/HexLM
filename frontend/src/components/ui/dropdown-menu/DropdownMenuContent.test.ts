/******************************************************************************
 *  File: frontend/src/components/ui/dropdown-menu/DropdownMenuContent.test.ts
 *  Description: Frontend module for DropdownMenuContent test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-14
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import DropdownMenuContent from './DropdownMenuContent.vue'

vi.mock('reka-ui', () => ({
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuPortal: { template: '<slot />' },
  useForwardPropsEmits: (props: Record<string, unknown>) => props,
}))

describe('DropdownMenuContent', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('forwards non-prop attributes to the rendered menu content without a Vue warning', () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined)
    const wrapper = mount(DropdownMenuContent, {
      attrs: { 'data-testid': 'profile-menu' },
      slots: { default: '菜单内容' },
    })

    expect(wrapper.find('[data-testid="profile-menu"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="profile-menu"]').classes()).toContain('z-floating')
    expect(warn).not.toHaveBeenCalledWith(expect.stringContaining('Extraneous non-props attributes'))
  })
})
