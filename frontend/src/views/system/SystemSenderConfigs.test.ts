import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SystemSenderConfigs from './SystemSenderConfigs.vue'
import api from '@/lib/axios'
import type { SenderConfigView } from '@/types/senderConfig'

const push = vi.fn()
const toast = { success: vi.fn(), error: vi.fn(), deleted: vi.fn() }

vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn(), delete: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)
const mockedDelete = vi.mocked(api.delete)

const base: SenderConfigView = {
  id: 'mail-1', channel: 'email', provider: 'smtp', name: '主邮箱', sender_name: 'HexLM', endpoint: 'smtp.example.com',
  port: '465', account: 'noreply@example.com', access_key_hint: '', access_key_set: false, secret_set: true,
  template_id: '', app_id: '', region: '', template_var: '', enabled: true, updated_at: '2026-09-27T08:00:00Z',
}
const sms: SenderConfigView = {
  ...base, id: 'sms-1', channel: 'sms', provider: 'aliyun', name: '阿里云短信', sender_name: '签名A', endpoint: '',
  port: '', account: '', access_key_hint: '****abcd', access_key_set: true, template_id: 'SMS_1', enabled: false,
}

const mountList = async () => {
  // The add button teleports into the layout's header actions.
  const headerActions = document.createElement('div')
  headerActions.id = 'page-header-actions'
  document.body.appendChild(headerActions)
  const wrapper = mount(SystemSenderConfigs, { attachTo: document.body })
  await flushPromises()
  return wrapper
}

describe('SystemSenderConfigs', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockedGet.mockResolvedValue({ data: { items: [base, sms] } })
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('lists every service with what tells it apart and whether it is in use', async () => {
    const wrapper = await mountList()

    expect(mockedGet).toHaveBeenCalledWith('system/sender-configs')
    expect(wrapper.get('[data-testid="system-sender-config-row-mail-1"]').text()).toContain('noreply@example.com · smtp.example.com:465')
    expect(wrapper.get('[data-testid="system-sender-config-row-sms-1"]').text()).toContain('签名 签名A · 模板 SMS_1')
    expect(wrapper.get('[data-testid="system-sender-config-mail-1-status"]').text()).toBe('使用中')
    expect(wrapper.get('[data-testid="system-sender-config-sms-1-status"]').text()).toBe('未启用')
    // SMS has services but none switched on, so codes cannot go out on that channel.
    expect(wrapper.get('[data-testid="system-sender-configs-idle"]').text()).toContain('短信通道都未启用')
    expect(wrapper.text()).not.toContain('secret')
  })

  it('opens the add and edit forms inside the tab', async () => {
    const wrapper = await mountList()

    document.querySelector<HTMLButtonElement>('[data-testid="system-sender-configs-add-button"]')?.click()
    expect(push).toHaveBeenLastCalledWith('/system/settings?tab=sender&view=add')
    await wrapper.get('[data-testid="system-sender-config-sms-1-edit"]').trigger('click')
    expect(push).toHaveBeenLastCalledWith('/system/settings?tab=sender&view=edit&id=sms-1')
  })

  it('sends a test message through the chosen service', async () => {
    mockedPost.mockResolvedValue({ data: { message: '测试消息已发送' } })
    const wrapper = await mountList()

    await wrapper.get('[data-testid="system-sender-config-mail-1-test"]').trigger('click')
    await flushPromises()
    const input = document.querySelector<HTMLInputElement>('[data-testid="sender-test-target"]')!
    input.value = 'me@example.com'
    input.dispatchEvent(new Event('input'))
    await flushPromises()
    Array.from(document.body.querySelectorAll('button')).find(button => button.textContent?.trim() === '发送')?.click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('system/sender-configs/mail-1/test', { target: 'me@example.com' })
    expect(toast.success).toHaveBeenCalled()
  })

  it('deletes a service only after confirming', async () => {
    mockedDelete.mockResolvedValue({ data: { message: '已删除' } })
    const wrapper = await mountList()

    await wrapper.get('[data-testid="system-sender-config-mail-1-delete"]').trigger('click')
    expect(mockedDelete).not.toHaveBeenCalled()
    expect(document.body.textContent).toContain('它正在使用中')
    Array.from(document.body.querySelectorAll('button')).find(button => button.textContent?.trim() === '确认删除')?.click()
    await flushPromises()

    expect(mockedDelete).toHaveBeenCalledWith('system/sender-configs/mail-1')
    expect(wrapper.find('[data-testid="system-sender-config-row-mail-1"]').exists()).toBe(false)
  })

  it('shows an empty state and a retryable error', async () => {
    mockedGet.mockResolvedValueOnce({ data: { items: [] } })
    const empty = await mountList()
    expect(empty.text()).toContain('暂无发信通道')
    empty.unmount()
    document.body.innerHTML = ''

    mockedGet.mockRejectedValueOnce({ response: { data: { error: '读取失败' } } })
    const failed = await mountList()
    expect(failed.text()).toContain('发信通道暂时不可用')
    expect(failed.text()).toContain('读取失败')
  })
})
