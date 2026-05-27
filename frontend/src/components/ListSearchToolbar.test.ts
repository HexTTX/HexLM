import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ListSearchToolbar from './ListSearchToolbar.vue'

describe('ListSearchToolbar', () => {
  it('renders search input and emits model updates', async () => {
    const wrapper = mount(ListSearchToolbar, {
      props: {
        modelValue: '初始关键词',
        searchId: 'user-search',
        searchLabel: '搜索用户',
        searchPlaceholder: '输入用户名'
      }
    })
    const input = wrapper.get('input')

    expect(input.attributes('id')).toBe('user-search')
    expect(input.attributes('aria-label')).toBe('搜索用户')
    expect(input.attributes('placeholder')).toBe('输入用户名')
    expect((input.element as HTMLInputElement).value).toBe('初始关键词')

    await input.setValue('新关键词')

    expect(wrapper.emitted('update:modelValue')).toEqual([['新关键词']])
  })

  it('renders disabled state and slots', () => {
    const wrapper = mount(ListSearchToolbar, {
      props: {
        modelValue: '',
        searchId: 'order-search',
        searchLabel: '搜索订单',
        searchPlaceholder: '输入订单号',
        disabled: true
      },
      slots: {
        filters: '<button data-testid="filter">筛选</button>',
        actions: '<button data-testid="action">新增</button>'
      }
    })

    expect(wrapper.classes()).toContain('opacity-50')
    expect(wrapper.classes()).toContain('pointer-events-none')
    expect(wrapper.get('input').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-testid="filter"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="action"]').exists()).toBe(true)
    expect(wrapper.find('.border.rounded-lg').exists()).toBe(true)
  })
})
