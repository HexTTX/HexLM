import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import SensitiveTextarea from './SensitiveTextarea.vue'

describe('SensitiveTextarea', () => {
  it('removes the original value from the rendered textarea while hidden', async () => {
    const wrapper = mount(SensitiveTextarea, {
      props: {
        modelValue: 'private-key-value',
        visible: false,
        id: 'payment-channel-wechat-private-key',
      },
    })

    expect(wrapper.get('textarea').attributes('id')).toBe('payment-channel-wechat-private-key')
    expect(wrapper.get('textarea').attributes('readonly')).toBeDefined()
    expect(wrapper.get('textarea').element.value).toBe('••••••••')
    expect(wrapper.html()).not.toContain('private-key-value')

    await wrapper.setProps({ visible: true })
    expect(wrapper.get('textarea').attributes('readonly')).toBeUndefined()
    expect(wrapper.get('textarea').element.value).toBe('private-key-value')

    await wrapper.get('textarea').setValue('rotated-private-key')
    expect(wrapper.emitted('update:modelValue')).toEqual([['rotated-private-key']])
  })
})
