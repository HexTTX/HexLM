import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import EnterpriseList from './EnterpriseList.vue'

describe('EnterpriseList', () => {
  it('tells the admin the page is still being designed', () => {
    const wrapper = mount(EnterpriseList)

    expect(wrapper.get('[data-testid="enterprise-designing"]').text()).toBe('正在设计中...')
  })
})
