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
