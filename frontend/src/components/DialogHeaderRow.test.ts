import { defineComponent, h, markRaw } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import DialogHeaderRow from './DialogHeaderRow.vue'

vi.mock('@/components/ui/dialog', () => ({
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogDescription: { template: '<p><slot /></p>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<h2><slot /></h2>' },
}))

const TestIcon = markRaw(defineComponent({
  name: 'TestIcon',
  setup() {
    return () => h('svg', { 'data-testid': 'header-icon' })
  },
}))

describe('DialogHeaderRow', () => {
  it('puts the icon and title on the left and the description and close button on one row', () => {
    const wrapper = mount(DialogHeaderRow, {
      props: { icon: TestIcon, title: '创建函数', description: '配置云函数的基本信息和运行环境', testId: 'demo', class: 'pr-1' },
    })

    const header = wrapper.get('[data-testid="demo-header"]')
    expect(header.classes()).toEqual(expect.arrayContaining(['flex-row', 'items-center', 'justify-between', 'pr-1']))
    expect(wrapper.get('[data-testid="demo-title"]').text()).toBe('创建函数')
    expect(wrapper.find('[data-testid="header-icon"]').exists()).toBe(true)

    const description = wrapper.get('[data-testid="demo-description"]')
    expect(description.text()).toBe('配置云函数的基本信息和运行环境')
    expect(description.classes()).toEqual(expect.arrayContaining(['text-xs', 'whitespace-nowrap', 'max-sm:hidden']))

    const close = wrapper.get('[data-testid="demo-close"]')
    expect(close.classes()).toEqual(expect.arrayContaining(['p-0.5', 'focus-visible:ring-2']))
    expect(close.text()).toBe('Close')
    // The description sits right before the close button in one group.
    expect(description.element.nextElementSibling).toBe(close.element)
  })

  it('appends slot content to the title', () => {
    const wrapper = mount(DialogHeaderRow, {
      props: { title: '编辑代码', description: '编写云函数的运行代码', testId: 'demo' },
      slots: { default: '<span data-testid="title-extra"> - verify</span>' },
    })

    expect(wrapper.get('[data-testid="demo-title"]').text()).toBe('编辑代码 - verify')
  })

  it('leaves out the close button for dialogs that cannot be dismissed', () => {
    const wrapper = mount(DialogHeaderRow, {
      props: { title: '卡号已生成', description: '关闭后无法再次查看', closable: false, testId: 'demo' },
    })

    expect(wrapper.find('[data-testid="demo-close"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="demo-description"]').text()).toBe('关闭后无法再次查看')
  })

  it('keeps a must-read description under the title on phones with its phone wording', () => {
    const wrapper = mount(DialogHeaderRow, {
      props: {
        title: '修复供货快照',
        description: '选择在售商品，为该供货单重新冻结制卡快照',
        phoneDescription: '选择在售商品，重新冻结制卡快照',
        testId: 'demo',
      },
    })

    expect(wrapper.get('[data-testid="demo-header"]').classes()).toContain('max-sm:flex-wrap')
    const description = wrapper.get('[data-testid="demo-description"]')
    expect(description.classes()).toEqual(expect.arrayContaining(['max-sm:order-last', 'max-sm:basis-full']))
    expect(description.classes()).not.toContain('max-sm:hidden')
    expect(description.get('.max-sm\\:hidden').text()).toBe('选择在售商品，为该供货单重新冻结制卡快照')
    expect(description.get('.sm\\:hidden').text()).toBe('选择在售商品，重新冻结制卡快照')
    expect(description.element.parentElement?.classList.contains('max-sm:contents')).toBe(true)
  })
})
