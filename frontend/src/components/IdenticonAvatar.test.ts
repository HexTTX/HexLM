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
