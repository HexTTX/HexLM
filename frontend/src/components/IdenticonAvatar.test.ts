/******************************************************************************
 *  File: frontend/src/components/IdenticonAvatar.test.ts
 *  Description: Frontend module for IdenticonAvatar test, with helpers and types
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

describe('IdenticonAvatar', () => {
  it('renders the same SVG pattern for the same seed', () => {
    const first = mount(IdenticonAvatar, {
      props: { seed: 'user-1', label: '用户 user-1' }
    })
    const second = mount(IdenticonAvatar, {
      props: { seed: 'user-1', label: '用户 user-1' }
    })

    expect(first.find('svg').html()).toBe(second.find('svg').html())
  })

  it('renders different SVG patterns for different seeds', () => {
    const first = mount(IdenticonAvatar, {
      props: { seed: 'user-1' }
    })
    const second = mount(IdenticonAvatar, {
      props: { seed: 'user-2' }
    })

    expect(first.findAll('[data-identicon-cell="on"]').map(cell => cell.attributes('x') + ':' + cell.attributes('y')))
      .not.toEqual(second.findAll('[data-identicon-cell="on"]').map(cell => cell.attributes('x') + ':' + cell.attributes('y')))
  })

  it('uses complete Unicode code points when hashing an emoji seed', () => {
    const wrapper = mount(IdenticonAvatar, {
      props: { seed: 'user-😀' }
    })

    expect(wrapper.findAll('[data-identicon-cell="on"]').map(cell => cell.attributes('x') + ':' + cell.attributes('y')))
      .toEqual(['1:0', '3:0', '2:0', '1:2', '3:2', '0:3', '4:3', '1:3', '3:3', '2:3', '1:4', '3:4', '2:4'])
  })

  it('renders a muted placeholder for empty seeds', () => {
    const wrapper = mount(IdenticonAvatar, {
      props: { seed: '', label: '未知用户' }
    })

    expect(wrapper.find('[data-testid="identicon-placeholder"]').exists()).toBe(true)
    expect(wrapper.find('svg').attributes('aria-label')).toBe('未知用户')
  })

  it('uses neutral shapes to distinguish identity layers', () => {
    const admin = mount(IdenticonAvatar, { props: { seed: 'admin-1', kind: 'admin' } })
    const agent = mount(IdenticonAvatar, { props: { seed: 'agent-1', kind: 'agent' } })
    const user = mount(IdenticonAvatar, { props: { seed: 'user-1', kind: 'user' } })

    expect(admin.classes()).toContain('rounded-md')
    expect(agent.classes()).toContain('rounded-lg')
    expect(user.classes()).toContain('rounded-full')
    expect(admin.classes()).toContain('border-border/60')
    expect(agent.classes()).not.toContain('border-amber-500/50')
  })
})
