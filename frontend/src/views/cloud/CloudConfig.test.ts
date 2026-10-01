import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import CloudConfig from './CloudConfig.vue'

describe('CloudConfig', () => {
  it('tells the admin the page is still being designed', () => {
    const wrapper = mount(CloudConfig)

    expect(wrapper.get('[data-testid="cloud-config-designing"]').text()).toBe('正在设计中...')
  })
})
