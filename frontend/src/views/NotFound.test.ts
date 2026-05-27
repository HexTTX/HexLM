import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import NotFound from './NotFound.vue'

const RouterLinkStub = {
  props: ['to'],
  template: '<a :href="to"><slot /></a>'
}

describe('NotFound', () => {
  it('renders the not found message and home link', () => {
    const wrapper = mount(NotFound, {
      global: {
        stubs: {
          RouterLink: RouterLinkStub
        }
      }
    })

    expect(wrapper.text()).toContain('请求的页面不可访问')
    expect(wrapper.text()).toContain('404')
    expect(wrapper.text()).toContain('页面不存在')
    expect(wrapper.text()).toContain('请检查链接是否正确，或返回首页继续浏览。')
    expect(wrapper.text()).toContain('返回首页')
    expect(wrapper.get('a').attributes('href')).toBe('/')
  })
})
