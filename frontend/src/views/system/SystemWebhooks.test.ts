import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import SystemWebhooks from './SystemWebhooks.vue'
import api from '@/lib/axios'

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn()
  }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)

describe('SystemWebhooks', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    document.body.innerHTML = '<div id="page-header-actions"></div>'
  })

  it('does not render the removed webhook management UI', () => {
    const wrapper = mount(SystemWebhooks)

    expect(wrapper.find('[data-testid="system-webhooks-page"]').exists()).toBe(true)
    expect(document.querySelector('#page-header-actions')?.textContent).toBe('')
    expect(wrapper.text()).not.toContain('网络钩子')
    expect(wrapper.text()).not.toContain('新建')
    expect(wrapper.text()).not.toContain('刷新')
    expect(wrapper.text()).not.toContain('渠道列表')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(mockedApiPost).not.toHaveBeenCalled()
  })
})
