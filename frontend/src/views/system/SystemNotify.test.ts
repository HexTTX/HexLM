/******************************************************************************
 *  File: frontend/src/views/system/SystemNotify.test.ts
 *  Description: Frontend module for SystemNotify test, with helpers and types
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

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import SystemNotify from './SystemNotify.vue'
import api from '@/lib/axios'
import { useUserStore } from '@/stores/user'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn()
}

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    put: vi.fn(),
    post: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open"><slot /></div>'
  },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { props: ['id', 'modelValue'], emits: ['update:modelValue'], template: '<select :data-root-id="id" :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>' },
  SelectContent: { template: '<slot />' },
  SelectItem: { props: ['value'], template: '<option :value="value"><slot /></option>' },
  SelectTrigger: { props: ['id'], template: '<div :id="id"><slot /></div>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/switch', () => ({
  Switch: {
    name: 'Switch',
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<button type="button" class="switch-stub" @click="$emit(\'update:modelValue\', !modelValue)"><slot /></button>'
  }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPut = vi.mocked(api.put)
const mockedApiPost = vi.mocked(api.post)
const resizeObserverCallbacks: ResizeObserverCallback[] = []

const flushTabMeasurements = async () => {
  resizeObserverCallbacks.splice(0).forEach(callback => callback([], {} as ResizeObserver))
  await flushPromises()
}

const configPayload = {
  email_smtp_host: { value: 'smtp.example.com' },
  email_smtp_port: { value: '465' },
  email_username: { value: 'noreply@example.com' },
  email_password: { value: 'smtp-secret' },
  email_from_name: { value: 'HexLM' },
  email_enabled: { value: 'true' },
  sms_provider: { value: 'aliyun' },
  sms_access_key: { value: 'ak' },
  sms_secret_key: { value: 'sk' },
  sms_sign_name: { value: '龙盒' },
  sms_template_id: { value: 'SMS_123456' },
  sms_app_id: { value: '1400000000' },
  sms_region: { value: 'ap-guangzhou' },
  sms_endpoint: { value: '' },
  sms_template_var: { value: '#code#' },
  sms_enabled: { value: 'false' }
}

function setupUser(role: 'admin' | 'agent' = 'admin') {
  const userStore = useUserStore()
  userStore.setLogin(`${role}-token`, {
    id: `${role}-1`,
    username: `${role}-user`,
    role
  })
}

function mockConfigResponses() {
  mockedApiGet.mockResolvedValue({ data: structuredClone(configPayload) })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiPost.mockResolvedValue({ data: {} })
}

async function mountSystemNotify() {
  const wrapper = mount(SystemNotify, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function buttonByText(text: string) {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

function exactButtonByText(text: string) {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.trim() === text)
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

function switchByIndex(wrapper: ReturnType<typeof mount>, index: number) {
  const item = wrapper.findAll('.switch-stub')[index]
  if (!item) {
    throw new Error(`Switch not found: ${index}`)
  }
  return item
}

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, placeholder: string) {
  const input = wrapper.findAll('input').find(item => item.attributes('placeholder') === placeholder)
  if (!input) {
    throw new Error(`Input not found: ${placeholder}`)
  }
  return input
}

describe('SystemNotify', () => {
  beforeEach(() => {
    resizeObserverCallbacks.length = 0
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) {
        resizeObserverCallbacks.push(callback)
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    })
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    mockConfigResponses()
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('loads notification configs and renders email settings for admin', async () => {
    setupUser('admin')
    const wrapper = await mountSystemNotify()
    await flushTabMeasurements()

    expect(wrapper.get('[data-testid="system-notify-page"]').classes()).toEqual(expect.arrayContaining(['p-3', 'md:p-4']))
    const channelTabs = wrapper.findAll('[data-testid="system-notify-channel-tabs"]')
    expect(channelTabs).toHaveLength(2)
    for (const tabs of channelTabs) {
      expect(tabs.findAll('[role="tab"]')).toHaveLength(2)
      expect(tabs.find('.hexlm-tabs-indicator').exists()).toBe(true)
    }
    expect(mockedApiGet).toHaveBeenCalledWith('system/configs')
    expect(wrapper.text()).toContain('SMTP 邮箱配置')
    expect(inputByPlaceholder(wrapper, 'smtp.example.com').element.value).toBe('smtp.example.com')
    expect(inputByPlaceholder(wrapper, '587').element.value).toBe('465')
    const senderInput = inputByPlaceholder(wrapper, 'noreply@example.com')
    const smtpPasswordInput = inputByPlaceholder(wrapper, 'SMTP 授权密码')
    expect(senderInput.element.value).toBe('noreply@example.com')
    expect(senderInput.attributes('autocomplete')).toBe('off')
    expect(smtpPasswordInput.element.value).toBe('smtp-secret')
    expect(smtpPasswordInput.attributes('type')).toBe('password')
    expect(smtpPasswordInput.attributes('autocomplete')).toBe('off')
    expect(smtpPasswordInput.attributes('data-lpignore')).toBe('true')
    expect(smtpPasswordInput.attributes('data-1p-ignore')).toBe('true')
    expect(smtpPasswordInput.classes()).not.toContain('text-security-disc')
    expect(inputByPlaceholder(wrapper, 'HexLM').element.value).toBe('HexLM')
  })

  it('associates every notification field with an accessible label', async () => {
    setupUser('admin')
    const wrapper = await mountSystemNotify()

    const expectLabeledControl = (id: string) => {
      expect(wrapper.get(`#${id}`).attributes('id')).toBe(id)
      expect(wrapper.get(`label[for="${id}"]`).attributes('for')).toBe(id)
    }

    for (const id of [
      'system-notify-email-smtp-host',
      'system-notify-email-smtp-port',
      'system-notify-email-username',
      'system-notify-email-password',
      'system-notify-email-from-name',
      'system-notify-sms-access-key',
      'system-notify-sms-secret-key',
      'system-notify-sms-sign-name',
      'system-notify-sms-template-id',
      'system-notify-sms-endpoint',
      'system-notify-sms-template-var'
    ]) {
      expectLabeledControl(id)
    }

    const smsProviderLabel = wrapper.get('#system-notify-sms-provider-label')
    expect(smsProviderLabel.attributes('for')).toBe('system-notify-sms-provider')
    expect(wrapper.get('select').attributes('data-root-id')).toBe('system-notify-sms-provider')
    expect(wrapper.get('#system-notify-sms-provider-trigger').attributes('aria-labelledby')).toBe('system-notify-sms-provider-label')

    await wrapper.get('select').setValue('tencent')
    expectLabeledControl('system-notify-sms-app-id')
    expectLabeledControl('system-notify-sms-region')

    buttonByText('发送测试').click()
    await flushPromises()
    expectLabeledControl('system-notify-test-target')
  })

  it('does not load configs for agents and shows permission notice', async () => {
    setupUser('agent')
    const wrapper = await mountSystemNotify()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('代理商无权访问系统配置')
    expect(wrapper.text()).toContain('请联系管理员获取相关权限')
  })

  it('saves email config with edited values and enabled switch', async () => {
    setupUser('admin')
    const wrapper = await mountSystemNotify()

    await inputByPlaceholder(wrapper, 'smtp.example.com').setValue('smtp.mail.test')
    await inputByPlaceholder(wrapper, '587').setValue('587')
    await inputByPlaceholder(wrapper, 'noreply@example.com').setValue('admin@example.com')
    await inputByPlaceholder(wrapper, 'SMTP 授权密码').setValue('new-secret')
    await inputByPlaceholder(wrapper, 'HexLM').setValue('Hexon Mail')
    await switchByIndex(wrapper, 0).trigger('click')
    buttonByText('保存配置').click()
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/configs/email', {
      configs: {
        email_smtp_host: 'smtp.mail.test',
        email_smtp_port: '587',
        email_username: 'admin@example.com',
        email_password: 'new-secret',
        email_from_name: 'Hexon Mail',
        email_enabled: 'false'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('邮箱配置已更新')
  })

  it('shows email save error and keeps edited values when update fails', async () => {
    setupUser('admin')
    const wrapper = await mountSystemNotify()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '邮箱保存失败' } } })

    await inputByPlaceholder(wrapper, 'smtp.example.com').setValue('smtp.failed.test')
    await inputByPlaceholder(wrapper, 'noreply@example.com').setValue('failed@example.com')
    await inputByPlaceholder(wrapper, 'SMTP 授权密码').setValue('failed-secret')
    mockedApiGet.mockClear()

    buttonByText('保存配置').click()
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/configs/email', {
      configs: expect.objectContaining({
        email_smtp_host: 'smtp.failed.test',
        email_username: 'failed@example.com',
        email_password: 'failed-secret'
      })
    })
    expect(toast.error).toHaveBeenCalledWith('邮箱保存失败')
    expect(toast.success).not.toHaveBeenCalledWith('邮箱配置已更新')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(inputByPlaceholder(wrapper, 'smtp.example.com').element.value).toBe('smtp.failed.test')
    expect(inputByPlaceholder(wrapper, 'noreply@example.com').element.value).toBe('failed@example.com')
    expect(inputByPlaceholder(wrapper, 'SMTP 授权密码').element.value).toBe('failed-secret')
  })

  it('switches to sms tab renders available providers and saves sms config', async () => {
    setupUser('admin')
    const wrapper = await mountSystemNotify()

    buttonByText('短信').click()
    await flushPromises()

    expect(wrapper.text()).toContain('短信服务配置')
    for (const tabs of wrapper.findAll('[data-testid="system-notify-channel-tabs"]')) {
      expect(tabs.get('[data-testid="system-notify-channel-sms-tab"]').attributes('data-state')).toBe('active')
    }
    const options = wrapper.findAll('option')
    expect(options.find(option => option.text().includes('腾讯云'))?.text()).toContain('腾讯云')
    expect(options.find(option => option.text().includes('聚合数据'))?.text()).toContain('聚合数据')
    expect(wrapper.text()).not.toContain('line-through')

    const select = wrapper.get('select')
    await select.setValue('tencent')
    expect(wrapper.text()).toContain('腾讯云：Access Key 填 SecretId')
    const smsSecretInput = inputByPlaceholder(wrapper, 'SecretKey')
    expect(smsSecretInput.attributes('type')).toBe('password')
    expect(smsSecretInput.attributes('autocomplete')).toBe('off')
    expect(smsSecretInput.attributes('data-lpignore')).toBe('true')
    expect(smsSecretInput.attributes('data-1p-ignore')).toBe('true')
    expect(smsSecretInput.classes()).not.toContain('text-security-disc')
    await inputByPlaceholder(wrapper, 'SecretId').setValue('sms-ak')
    await inputByPlaceholder(wrapper, 'SecretKey').setValue('sms-sk')
    await inputByPlaceholder(wrapper, '您的签名名称').setValue('签名')
    await inputByPlaceholder(wrapper, 'SMS_123456789').setValue('TPL_001')
    await inputByPlaceholder(wrapper, '1400000000').setValue('1409999999')
    await inputByPlaceholder(wrapper, 'ap-guangzhou').setValue('ap-shanghai')
    await inputByPlaceholder(wrapper, '默认供应商 endpoint').setValue('sms.tencentcloudapi.com')
    await inputByPlaceholder(wrapper, 'code').setValue('code')
    await switchByIndex(wrapper, 1).trigger('click')
    buttonByText('保存配置').click()
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/configs/sms', {
      configs: {
        sms_provider: 'tencent',
        sms_access_key: 'sms-ak',
        sms_secret_key: 'sms-sk',
        sms_sign_name: '签名',
        sms_template_id: 'TPL_001',
        sms_app_id: '1409999999',
        sms_region: 'ap-shanghai',
        sms_endpoint: 'sms.tencentcloudapi.com',
        sms_template_var: 'code',
        sms_enabled: 'true'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('短信配置已更新')
  })

  it('shows sms save error and keeps edited values when update fails', async () => {
    setupUser('admin')
    const wrapper = await mountSystemNotify()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '短信保存失败' } } })

    buttonByText('短信').click()
    await flushPromises()

    await wrapper.get('select').setValue('tencent')
    await inputByPlaceholder(wrapper, 'SecretId').setValue('failed-ak')
    await inputByPlaceholder(wrapper, 'SecretKey').setValue('failed-sk')
    await inputByPlaceholder(wrapper, '您的签名名称').setValue('失败签名')
    await inputByPlaceholder(wrapper, 'SMS_123456789').setValue('FAILED_TPL')
    mockedApiGet.mockClear()

    buttonByText('保存配置').click()
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/configs/sms', {
      configs: expect.objectContaining({
        sms_provider: 'tencent',
        sms_access_key: 'failed-ak',
        sms_secret_key: 'failed-sk',
        sms_sign_name: '失败签名',
        sms_template_id: 'FAILED_TPL',
        sms_app_id: '1400000000'
      })
    })
    expect(toast.error).toHaveBeenCalledWith('短信保存失败')
    expect(toast.success).not.toHaveBeenCalledWith('短信配置已更新')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.get('select').element.value).toBe('tencent')
    expect(inputByPlaceholder(wrapper, 'SecretId').element.value).toBe('failed-ak')
    expect(inputByPlaceholder(wrapper, 'SecretKey').element.value).toBe('failed-sk')
    expect(inputByPlaceholder(wrapper, '您的签名名称').element.value).toBe('失败签名')
    expect(inputByPlaceholder(wrapper, 'SMS_123456789').element.value).toBe('FAILED_TPL')
  })

  it('shows juhe provider fields and saves without secret key', async () => {
    setupUser('admin')
    const wrapper = await mountSystemNotify()

    buttonByText('短信').click()
    await flushPromises()

    await wrapper.get('select').setValue('juhe')
    expect(wrapper.text()).toContain('聚合数据：Access Key 填接口 key')
    await inputByPlaceholder(wrapper, 'API Key').setValue('juhe-key')
    await inputByPlaceholder(wrapper, '聚合数据可留空').setValue('')
    await inputByPlaceholder(wrapper, 'tpl_id').setValue('12345')
    await inputByPlaceholder(wrapper, 'https://v.juhe.cn/sms/send').setValue('https://mock.example/sms')
    await inputByPlaceholder(wrapper, '#code#').setValue('#code#')
    buttonByText('保存配置').click()
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/configs/sms', {
      configs: expect.objectContaining({
        sms_provider: 'juhe',
        sms_access_key: 'juhe-key',
        sms_secret_key: '',
        sms_template_id: '12345',
        sms_endpoint: 'https://mock.example/sms',
        sms_template_var: '#code#'
      })
    })
  })

  it('sends email and sms test messages through dialog', async () => {
    setupUser('admin')
    const wrapper = await mountSystemNotify()

    buttonByText('发送测试').click()
    await flushPromises()

    expect(wrapper.text()).toContain('发送测试邮件')
    await inputByPlaceholder(wrapper, 'test@example.com').setValue('tester@example.com')
    exactButtonByText('发送').click()
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/configs/test-email', {
      to: 'tester@example.com'
    })
    expect(toast.success).toHaveBeenCalledWith('测试邮件已发送，请检查收件箱')

    buttonByText('短信').click()
    await flushPromises()
    buttonByText('发送测试').click()
    await flushPromises()

    expect(wrapper.text()).toContain('发送测试短信')
    await inputByPlaceholder(wrapper, '13800138000').setValue('13800138000')
    exactButtonByText('发送').click()
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/configs/test-sms', {
      phone: '13800138000'
    })
    expect(toast.success).toHaveBeenCalledWith('测试短信已发送，请检查手机')
  })

  it('shows test email error and keeps dialog open when sending fails', async () => {
    setupUser('admin')
    const wrapper = await mountSystemNotify()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '测试邮件发送失败' } } })

    buttonByText('发送测试').click()
    await flushPromises()

    await inputByPlaceholder(wrapper, 'test@example.com').setValue('tester@example.com')
    exactButtonByText('发送').click()
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/configs/test-email', {
      to: 'tester@example.com'
    })
    expect(toast.error).toHaveBeenCalledWith('测试邮件发送失败')
    expect(toast.success).not.toHaveBeenCalledWith('测试邮件已发送，请检查收件箱')
    expect(wrapper.text()).toContain('发送测试邮件')
    expect(inputByPlaceholder(wrapper, 'test@example.com').element.value).toBe('tester@example.com')
  })

  it('shows test sms error and keeps dialog open when sending fails', async () => {
    setupUser('admin')
    const wrapper = await mountSystemNotify()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '测试短信发送失败' } } })

    buttonByText('短信').click()
    await flushPromises()
    buttonByText('发送测试').click()
    await flushPromises()

    await inputByPlaceholder(wrapper, '13800138000').setValue('13800138000')
    exactButtonByText('发送').click()
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/configs/test-sms', {
      phone: '13800138000'
    })
    expect(toast.error).toHaveBeenCalledWith('测试短信发送失败')
    expect(toast.success).not.toHaveBeenCalledWith('测试短信已发送，请检查手机')
    expect(wrapper.text()).toContain('发送测试短信')
    expect(inputByPlaceholder(wrapper, '13800138000').element.value).toBe('13800138000')
  })

  it('validates test target before sending', async () => {
    setupUser('admin')
    await mountSystemNotify()

    buttonByText('发送测试').click()
    await flushPromises()
    exactButtonByText('发送').click()
    await flushPromises()

    expect(mockedApiPost).not.toHaveBeenCalled()
    expect(toast.warning).toHaveBeenCalledWith('请输入测试目标')
  })

  it('shows full error state and stale data on refresh failure', async () => {
    setupUser('admin')
    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '配置加载失败' } } })

    const wrapper = await mountSystemNotify()

    expect(wrapper.text()).toContain('通知配置暂时不可用')
    expect(wrapper.text()).toContain('配置加载失败')
    expect(toast.error).toHaveBeenCalledWith('配置加载失败')

    mockedApiGet.mockResolvedValueOnce({ data: structuredClone(configPayload) })
    await wrapper.findAll('button').find(button => button.text().includes('重新加载'))?.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('SMTP 邮箱配置')

    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '刷新失败' } } })
    buttonByText('重新加载').click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的通知配置')
    expect(wrapper.text()).toContain('刷新失败')
    expect(wrapper.text()).toContain('SMTP 邮箱配置')
  })
})
