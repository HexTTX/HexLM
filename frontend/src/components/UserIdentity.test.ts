/******************************************************************************
 *  File: frontend/src/components/UserIdentity.test.ts
 *  Description: Frontend module for UserIdentity test, with helpers and types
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

import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import IdenticonAvatar from './IdenticonAvatar.vue'
import UserIdentity from './UserIdentity.vue'

describe('UserIdentity', () => {
  it('renders an identicon with username and prefixed id', () => {
    const wrapper = mount(UserIdentity, {
      props: {
        seed: 'user-1',
        name: 'alpha',
        idText: 'user-1',
        idPrefix: 'ID:',
        kind: 'agent'
      }
    })

    expect(wrapper.findComponent(IdenticonAvatar).props('seed')).toBe('user-1')
    expect(wrapper.findComponent(IdenticonAvatar).props('kind')).toBe('agent')
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('ID: user-1')
  })

  it('falls back to dash text and placeholder avatar when id is empty', () => {
    const wrapper = mount(UserIdentity, {
      props: {
        seed: '',
        name: '',
        idText: ''
      }
    })

    expect(wrapper.find('[data-testid="identicon-placeholder"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('-')
  })
})
