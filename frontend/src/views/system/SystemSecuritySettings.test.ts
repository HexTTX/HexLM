/******************************************************************************
 *  File: frontend/src/views/system/SystemSecuritySettings.test.ts
 *  Description: Frontend module for SystemSecuritySettings test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-04
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SystemSecuritySettings from './SystemSecuritySettings.vue'
import api from '@/lib/axios'

const toast = {
  success: vi.fn(),
  error: vi.fn()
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

vi.mock('@/components/ui/select', () => ({
  Select: { props: ['modelValue'], emits: ['update:modelValue'], template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>' },
  SelectContent: { template: '<slot />' },
  SelectItem: { props: ['value'], template: '<option :value="value"><slot /></option>' },
  SelectTrigger: { template: '<div><slot /></div>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/switch', () => ({
  Switch: { props: ['modelValue'], emits: ['update:modelValue'], template: '<button type="button" @click="$emit(\'update:modelValue\', !modelValue)"><slot /></button>' }
}))

vi.mock('@/components/ui/textarea', () => ({
  Textarea: { props: ['modelValue'], template: '<textarea readonly :value="modelValue"></textarea>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPut = vi.mocked(api.put)
const mockedApiPost = vi.mocked(api.post)

const security = {
  jwt: {
    version: 7,
    secret_preview: 'jwt-secret-preview',
    access_token_expire: 3600,
    refresh_token_expire: 604800
  },
  captcha: {
    enabled: true,
    complexity: 'high',
    lock_enabled: true,
    userip_window_seconds: 300,
    userip_max_fails: 5,
    userip_lock_seconds: 900,
    ip_window_seconds: 300,
    ip_max_fails: 20,
    ip_lock_seconds: 900,
    registration_ip_daily_limit: 12
  }
}

function mockSecurityResponse() {
  mockedApiGet.mockResolvedValue({ data: { ...security, jwt: { ...security.jwt }, captcha: { ...security.captcha } } })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiPost.mockResolvedValue({ data: {} })
}

async function mountSecuritySettings() {
  const wrapper = mount(SystemSecuritySettings)
  await flushPromises()
  return wrapper
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function requireWrapper<T>(item: T | undefined, message: string): T {
  if (!item) throw new Error(message)
  return item
}

describe('SystemSecuritySettings', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockSecurityResponse()
  })

  it('loads and renders security settings', async () => {
    const wrapper = await mountSecuritySettings()

    expect(mockedApiGet).toHaveBeenCalledWith('system/security')
    expect(wrapper.get('[data-testid="system-security-settings"]').classes()).toEqual(expect.arrayContaining(['xl:grid-cols-2']))
    expect(wrapper.text()).toContain('v7')
    expect(wrapper.text()).toContain('jwt-secret-preview')
    const numberInputs = wrapper.findAll('input[type="number"]')
    expect(numberInputs).toHaveLength(7)
    expect(numberInputs.every(input => input.classes().includes('security-number-input'))).toBe(true)
    expect(wrapper.get('#captcha-complexity-select').attributes('id')).toBe('captcha-complexity-select')
    expect(wrapper.get('label[for="captcha-complexity-select"]').attributes('for')).toBe('captcha-complexity-select')
    expect(wrapper.get('#captcha-complexity-trigger').attributes('aria-labelledby')).toBe('captcha-complexity-label')
    expect(wrapper.get('#registration-ip-daily-limit').attributes('id')).toBe('registration-ip-daily-limit')
    expect(wrapper.get('label[for="registration-ip-daily-limit"]').attributes('for')).toBe('registration-ip-daily-limit')
  })

  it('loads and saves the daily registration IP limit before failure lock', async () => {
    const wrapper = await mountSecuritySettings()
    mockedApiPut.mockClear()

    const registrationLimit = wrapper.get('[data-testid="registration-ip-daily-limit"]')
    const failureLock = wrapper.get('[data-testid="captcha-failure-lock"]')
    expect(registrationLimit.text()).toContain('每 IP 每日成功注册上限')
    expect(registrationLimit.element.compareDocumentPosition(failureLock.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

    const input = registrationLimit.get('input[type="number"]')
    expect((input.element as HTMLInputElement).value).toBe('12')
    await input.setValue(25)
    await input.trigger('change')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/security', expect.objectContaining({
      registration_ip_daily_limit: 25,
    }))
  })

  it('auto-saves captcha settings on toggle switch', async () => {
    const wrapper = await mountSecuritySettings()
    mockedApiPut.mockClear()

    const switches = wrapper.findAll('button')
    const enabledSwitch = switches.find(s => s.text() === '')  // Switch has no text via mock
    await requireWrapper(enabledSwitch, 'Enabled switch not found').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/security', expect.objectContaining({
      captcha_enabled: false,
    }))
  })

  it('auto-saves captcha settings on complexity change', async () => {
    const wrapper = await mountSecuritySettings()
    mockedApiPut.mockClear()

    // Access the Select mock's internal select element and change its value
    const select = wrapper.find('select')
    await select.setValue('low')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/security', expect.objectContaining({
      captcha_complexity: 'low',
    }))
  })

  it('shows error toast when auto-save fails', async () => {
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '保存失败' } } })
    const wrapper = await mountSecuritySettings()
    mockedApiPut.mockClear()

    const select = wrapper.find('select')
    await select.setValue('low')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('保存失败')
  })

  it('runs jwt actions', async () => {
    const wrapper = await mountSecuritySettings()

    await buttonByText(wrapper, '轮换').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/security/jwt', { action: 'rotate' })
    expect(toast.success).toHaveBeenCalledWith('JWT 已轮换')

    await buttonByText(wrapper, '失效').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/security/jwt', { action: 'invalidate' })
    expect(toast.success).toHaveBeenCalledWith('现有令牌已失效')
  })
})
