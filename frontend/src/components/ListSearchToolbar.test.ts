/******************************************************************************
 *  File: frontend/src/components/ListSearchToolbar.test.ts
 *  Description: Frontend module for ListSearchToolbar test, with helpers and types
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
    expect(input.classes()).toContain('app-control-panel')
    // Icon must sit above the frosted input surface, not under backdrop-filter.
    expect(wrapper.get('svg').classes()).toEqual(expect.arrayContaining([
      'pointer-events-none',
      'z-10',
    ]))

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

    expect(wrapper.classes()).not.toContain('app-control-panel')
    expect(wrapper.classes()).toContain('opacity-50')
    expect(wrapper.classes()).toContain('pointer-events-none')
    expect(wrapper.get('input').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-testid="filter"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="action"]').exists()).toBe(true)
    expect(wrapper.find('.border.rounded-lg').exists()).toBe(true)
  })

  it('gives the search field a full mobile row before filters and actions', () => {
    const wrapper = mount(ListSearchToolbar, {
      props: {
        modelValue: '',
        searchId: 'mobile-search',
        searchLabel: '移动端搜索',
        searchPlaceholder: '输入关键词'
      },
      slots: {
        filters: '<button>全部</button>',
        actions: '<button>刷新</button>'
      }
    })

    expect(wrapper.classes()).toEqual(expect.arrayContaining([
      'items-stretch',
      'sm:items-center'
    ]))
    expect(wrapper.get('[data-testid="list-search-field"]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'sm:min-w-[220px]'
    ]))
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'sm:w-auto'
    ]))
  })

  it('renders mobile chips filters without the segmented border shell', () => {
    const wrapper = mount(ListSearchToolbar, {
      props: {
        modelValue: '',
        searchId: 'chip-search',
        searchLabel: '胶囊筛选搜索',
        searchPlaceholder: '输入关键词',
        filterVariant: 'chips'
      },
      slots: {
        filters: '<button>全部</button><button>正常</button>'
      }
    })

    const filters = wrapper.get('[data-testid="list-search-filters"]')
    expect(filters.classes()).toEqual(expect.arrayContaining([
      'overflow-x-auto',
      'gap-1.5',
      '[scrollbar-width:none]',
      'sm:overflow-visible'
    ]))
    expect(filters.classes()).toContain('[&::-webkit-scrollbar]:hidden')
    expect(filters.classes()).not.toContain('border')
    expect(filters.classes()).not.toContain('rounded-lg')
  })

  it('can keep filters inline with the search field on mobile', () => {
    const wrapper = mount(ListSearchToolbar, {
      props: {
        modelValue: '',
        searchId: 'inline-search',
        searchLabel: '同排搜索',
        searchPlaceholder: '输入关键词',
        mobileInlineControls: true
      },
      slots: {
        filters: '<button>全部</button><button>启用</button>'
      }
    })

    expect(wrapper.get('[data-testid="list-search-field"]').classes()).toEqual(expect.arrayContaining([
      'flex-1',
      'sm:min-w-[220px]'
    ]))
    expect(wrapper.get('[data-testid="list-search-field"]').classes()).not.toContain('w-full')
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).toEqual(expect.arrayContaining([
      'w-auto',
      'shrink-0',
      'gap-2',
      'sm:rounded-lg',
      'sm:border',
      'sm:p-1'
    ]))
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).not.toContain('w-full')
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).not.toContain('py-0.5')
  })

  it('keeps mobile inline chips filters aligned with the search field', () => {
    const wrapper = mount(ListSearchToolbar, {
      props: {
        modelValue: '',
        searchId: 'inline-chip-search',
        searchLabel: '同排胶囊搜索',
        searchPlaceholder: '输入关键词',
        filterVariant: 'chips',
        mobileInlineControls: true
      },
      slots: {
        filters: '<button>全部</button><button>启用</button>'
      }
    })

    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).toEqual(expect.arrayContaining([
      'w-auto',
      'shrink-0',
      'gap-2',
      'sm:rounded-lg',
      'sm:border',
      'sm:p-1'
    ]))
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).not.toContain('w-full')
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).not.toContain('py-0.5')
  })

  it('keeps mobile inline tabs filters separated without restoring the border shell', () => {
    const wrapper = mount(ListSearchToolbar, {
      props: {
        modelValue: '',
        searchId: 'inline-tabs-search',
        searchLabel: '同排标签搜索',
        searchPlaceholder: '输入关键词',
        filterVariant: 'tabs',
        mobileInlineControls: true
      },
      slots: {
        filters: '<button>全部</button><button>正常</button>',
        actions: '<button data-testid="mobile-manage">管理</button>'
      }
    })

    const filters = wrapper.get('[data-testid="list-search-filters"]')
    expect(filters.classes()).toEqual(expect.arrayContaining([
      'w-auto',
      'shrink-0',
      'gap-2',
      'sm:overflow-visible'
    ]))
    expect(filters.classes()).not.toContain('border')
    expect(filters.classes()).not.toContain('rounded-lg')
    expect(wrapper.find('[data-testid="mobile-manage"]').exists()).toBe(true)
  })

  it('keeps desktop actions as direct toolbar items instead of table-grid children', () => {
    const wrapper = mount(ListSearchToolbar, {
      props: {
        modelValue: '',
        searchId: 'desktop-anchor-search',
        searchLabel: '桌面搜索',
        searchPlaceholder: '输入关键词',
        desktopGrid: {
          search: '1 / 3',
          filters: '3 / 5',
          actions: '5 / 6'
        }
      },
      slots: {
        filters: '<button data-testid="desktop-filter">全部</button>',
        actions: '<button data-testid="desktop-action">管理</button>'
      }
    })

    expect(wrapper.find('[data-testid="list-search-actions"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="desktop-action"]').attributes('style')).toBeUndefined()
  })
})
