import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import PausedPage from './PausedPage.vue'

describe('PausedPage', () => {
  it('shows the title and the one-line reason', () => {
    const wrapper = mount(PausedPage, {
      props: { title: '商品定价正在重做', description: '新的价目表随后上线，旧商品已下线。' },
    })

    const card = wrapper.get('[data-testid="paused-page"]')
    expect(card.classes()).toContain('app-content-panel')
    expect(wrapper.get('[data-testid="paused-page-title"]').text()).toBe('商品定价正在重做')
    expect(wrapper.get('[data-testid="paused-page-description"]').text()).toBe('新的价目表随后上线，旧商品已下线。')
    expect(card.find('svg').exists()).toBe(true)
    // Hover text goes through HoverTooltip on this site, never the native attribute.
    expect(wrapper.html()).not.toMatch(/\stitle="/)
  })

  it('swaps in the shorter wording on phones only', () => {
    const wrapper = mount(PausedPage, {
      props: {
        title: '交易订单正在重做',
        description: '旧订单已随商城改版下线，新订单页随后台开单一起上线。',
        shortDescription: '旧订单已下线，新订单页随后台开单上线。',
      },
    })

    const spans = wrapper.get('[data-testid="paused-page-description"]').findAll('span')
    expect(spans.map(span => [span.text(), span.classes().join(' ')])).toEqual([
      ['旧订单已随商城改版下线，新订单页随后台开单一起上线。', 'hidden sm:inline'],
      ['旧订单已下线，新订单页随后台开单上线。', 'sm:hidden'],
    ])
  })
})
