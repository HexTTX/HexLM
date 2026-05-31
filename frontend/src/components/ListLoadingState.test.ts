import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ListLoadingState from './ListLoadingState.vue'

describe('ListLoadingState', () => {
  it('renders spinner without message by default', () => {
    const wrapper = mount(ListLoadingState)

    expect(wrapper.find('svg.animate-spin').exists()).toBe(true)
    expect(wrapper.find('p').exists()).toBe(false)
  })

  it('renders message when provided', () => {
    const wrapper = mount(ListLoadingState, {
      props: {
        message: '正在加载数据'
      }
    })

    expect(wrapper.text()).toContain('正在加载数据')
    expect(wrapper.find('p').classes()).toContain('mt-3')
  })

  it('wraps long loading messages within the container', () => {
    const wrapper = mount(ListLoadingState, {
      props: {
        message: '正在加载一段很长的后台数据状态说明，文本应当换行而不是撑开页面'
      }
    })

    expect(wrapper.classes()).toContain('min-w-0')
    expect(wrapper.get('p').classes()).toContain('break-words')
  })
})
