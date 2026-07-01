import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import SystemWebhooks from './SystemWebhooks.vue'

describe('SystemWebhooks', () => {
  it('renders the webhook management shell with channel and delivery sections', () => {
    const wrapper = mount(SystemWebhooks)

    expect(wrapper.text()).toContain('网络钩子')
    expect(wrapper.text()).toContain('统一管理系统级外部通知')
    expect(wrapper.text()).toContain('Telegram')
    expect(wrapper.text()).toContain('钉钉')
    expect(wrapper.text()).toContain('企业微信')
    expect(wrapper.text()).toContain('飞书')
    expect(wrapper.text()).toContain('Discord')
    expect(wrapper.text()).toContain('Bark')
    expect(wrapper.text()).toContain('通用 Webhook')
    expect(wrapper.text()).toContain('投递健康')
    expect(wrapper.text()).toContain('投递日志')
  })

  it('switches selected channel detail when clicking a channel row', async () => {
    const wrapper = mount(SystemWebhooks)

    expect(wrapper.text()).toContain('运维群告警')
    await wrapper.get('[data-testid="webhook-channel-Bark"]').trigger('click')

    expect(wrapper.text()).toContain('移动端提醒')
    expect(wrapper.text()).toContain('Bark 服务器')
  })
})
