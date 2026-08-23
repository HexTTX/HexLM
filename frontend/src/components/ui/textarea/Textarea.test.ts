/******************************************************************************
 *  File: frontend/src/components/ui/textarea/Textarea.test.ts
 *  Description: Frontend module for Textarea test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-28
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
import Textarea from './Textarea.vue'

describe('Textarea', () => {
  it('provides an id for label association without replacing a caller supplied id', () => {
    const generated = mount(Textarea)
    const supplied = mount(Textarea, {
      attrs: { id: 'webhook-payload' }
    })

    expect(generated.get('textarea').attributes('id')).toMatch(/^textarea-/)
    expect(supplied.get('textarea').attributes('id')).toBe('webhook-payload')
  })
})
