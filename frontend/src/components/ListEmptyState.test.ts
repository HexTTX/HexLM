import { defineComponent, h, markRaw } from 'vue'
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ListEmptyState from './ListEmptyState.vue'

const TestIcon = markRaw(defineComponent({
  name: 'TestIcon',
  setup() {
    return () => h('svg', { 'data-testid': 'empty-icon' })
  }
}))

describe('ListEmptyState', () => {
  it('renders icon and message with default spacing', () => {
    const wrapper = mount(ListEmptyState, {
      props: {
        icon: TestIcon,
        message: '暂无数据'
      }
    })

    expect(wrapper.find('[data-testid="empty-icon"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('暂无数据')
    expect(wrapper.classes()).toContain('py-16')
    expect(wrapper.classes()).not.toContain('py-12')
  })

  it('renders compact spacing and default slot', () => {
    const wrapper = mount(ListEmptyState, {
      props: {
        icon: TestIcon,
        message: '暂无搜索结果',
        compact: true
      },
      slots: {
        default: '<button>清空筛选</button>'
      }
    })

    expect(wrapper.classes()).toContain('py-12')
    expect(wrapper.classes()).not.toContain('py-16')
    expect(wrapper.text()).toContain('清空筛选')
    expect(wrapper.find('.mt-4').exists()).toBe(true)
  })
})
