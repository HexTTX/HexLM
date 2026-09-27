import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SystemSenderConfigForm from './SystemSenderConfigForm.vue'
import api from '@/lib/axios'
import type { SenderConfigView } from '@/types/senderConfig'

const push = vi.fn()
const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn() }

vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn(), put: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)
const mockedPut = vi.mocked(api.put)

const stored: SenderConfigView = {
  id: 'sms-1', channel: 'sms', provider: 'tencent', name: '腾讯云短信', sender_name: '签名A', endpoint: '', port: '',
  account: '', access_key_hint: '****abcd', access_key_set: true, secret_set: true, template_id: '123', app_id: '1400000000',
  region: 'ap-guangzhou', template_var: '', enabled: true, updated_at: '2026-09-27T08:00:00Z',
}

const mountForm = async (configId?: string) => {
  const wrapper = mount(SystemSenderConfigForm, { props: configId === undefined ? {} : { configId }, global: { stubs: { teleport: true } } })
  await flushPromises()
  return wrapper
}

const save = (wrapper: Awaited<ReturnType<typeof mountForm>>) => wrapper.get('[data-testid="system-sender-form-save"]')

describe('SystemSenderConfigForm', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('adds an SMTP service with only the fields SMTP needs', async () => {
    mockedPost.mockResolvedValue({ data: { ...stored, id: 'mail-1' } })
    const wrapper = await mountForm()
    expect(wrapper.find('[data-testid="system-sender-form-grid"]').exists()).toBe(false)

    await wrapper.get('[data-testid="system-sender-form-provider-smtp"]').trigger('click')
    expect((wrapper.get('[data-testid="system-sender-form-name"]').element as HTMLInputElement).value).toBe('SMTP 邮件')
    expect(wrapper.find('[data-testid="system-sender-form-template_id"]').exists()).toBe(false)
    expect(save(wrapper).attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="system-sender-form-account"]').setValue('noreply@example.com')
    await wrapper.get('[data-testid="system-sender-form-secret"]').setValue('smtp-pass')
    await wrapper.get('[data-testid="system-sender-form-endpoint"]').setValue('smtp.example.com')
    expect(wrapper.get('[data-testid="system-sender-form-secret"]').attributes('type')).toBe('password')
    await save(wrapper).trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('system/sender-configs', {
      channel: 'email', provider: 'smtp', name: 'SMTP 邮件', enabled: true,
      account: 'noreply@example.com', secret: 'smtp-pass', endpoint: 'smtp.example.com', port: '465', sender_name: '',
    })
    expect(push).toHaveBeenCalledWith('/system/settings?tab=sender')
  })

  it('edits a service, keeping stored keys when left empty and the provider fixed', async () => {
    mockedGet.mockResolvedValue({ data: stored })
    mockedPut.mockResolvedValue({ data: { ...stored, enabled: false } })
    const wrapper = await mountForm('sms-1')

    expect(mockedGet).toHaveBeenCalledWith('system/sender-configs/sms-1')
    expect(wrapper.get('[data-testid="system-sender-form-provider-smtp"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="system-sender-form-access_key"]').attributes('placeholder')).toBe('已设置（****abcd），留空则不修改')
    expect((wrapper.get('[data-testid="system-sender-form-access_key"]').element as HTMLInputElement).value).toBe('')

    await wrapper.get('#system-sender-form-disabled').setValue(true)
    await save(wrapper).trigger('click')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledTimes(1)
    const [url, body] = mockedPut.mock.calls[0]!
    expect(url).toBe('system/sender-configs/sms-1')
    expect(body).toMatchObject({ channel: 'sms', provider: 'tencent', enabled: false, app_id: '1400000000', template_id: '123' })
    expect(body).not.toHaveProperty('access_key')
    expect(body).not.toHaveProperty('secret')
  })

  it('shows a retryable error when the service cannot be read', async () => {
    mockedGet.mockRejectedValueOnce({ response: { data: { error: '发信通道不存在或已被删除' } } })
    const wrapper = await mountForm('gone')

    expect(wrapper.text()).toContain('发信通道暂时不可用')
    expect(wrapper.text()).toContain('发信通道不存在或已被删除')
  })
})
