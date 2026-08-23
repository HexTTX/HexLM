/******************************************************************************
 *  File: frontend/src/components/ui/input/Input.test.ts
 *  Description: Frontend module for Input test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-09
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import Input from './Input.vue'

describe('Input', () => {
  it('hides native number spinners without changing text inputs', () => {
    const numberInput = mount(Input, {
      attrs: { type: 'number' }
    })
    const textInput = mount(Input, {
      attrs: { type: 'text' }
    })

    expect(numberInput.get('input').classes()).toContain('input-no-spinner')
    expect(textInput.get('input').classes()).not.toContain('input-no-spinner')
  })

  it('provides an id for label association without replacing a caller supplied id', () => {
    const generated = mount(Input)
    const supplied = mount(Input, {
      attrs: { id: 'user-email' }
    })

    expect(generated.get('input').attributes('id')).toMatch(/^input-/)
    expect(supplied.get('input').attributes('id')).toBe('user-email')
  })
})
