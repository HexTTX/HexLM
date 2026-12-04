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
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import SystemSecuritySettings from './SystemSecuritySettings.vue'
import api from '@/lib/axios'
import { useUserStore } from '@/stores/user'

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
    ip_lock_seconds: 900
  }
}

function mockSecurityResponse() {
  mockedApiGet.mockResolvedValue({ data: { ...security, jwt: { ...security.jwt }, captcha: { ...security.captcha } } })
  mockedApiPut.mockResolvedValue({ data: {} })
}

async function mountSecuritySettings() {
  const wrapper = mount(SystemSecuritySettings)
  await flushPromises()
  return wrapper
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

  it('loads and renders captcha and failure-lock settings without exposing jwt internals', async () => {
    const wrapper = await mountSecuritySettings()

    expect(mockedApiGet).toHaveBeenCalledWith('system/security')
    expect(wrapper.get('[data-testid="system-security-settings"]').classes()).toEqual(expect.arrayContaining(['xl:grid-cols-2']))
    expect(wrapper.text()).toContain('图形验证码')
    expect(wrapper.text()).toContain('失败锁定')
    expect(wrapper.text()).not.toContain('v7')
    expect(wrapper.text()).not.toContain('jwt-secret-preview')
    expect(wrapper.text()).not.toContain('Access Token')
    expect(wrapper.text()).not.toContain('Refresh Token')
    expect(wrapper.text()).not.toContain('密钥预览')
    expect(wrapper.text()).not.toContain('轮换')
    expect(wrapper.text()).not.toContain('失效')
    const numberInputs = wrapper.findAll('input[type="number"]')
    expect(numberInputs).toHaveLength(6)
    expect(numberInputs.every(input => input.classes().includes('security-number-input'))).toBe(true)
    expect(wrapper.get('#captcha-complexity-select').attributes('id')).toBe('captcha-complexity-select')
    expect(wrapper.get('label[for="captcha-complexity-select"]').attributes('for')).toBe('captcha-complexity-select')
    expect(wrapper.get('#captcha-complexity-trigger').attributes('aria-labelledby')).toBe('captcha-complexity-label')
    // Sign-ups are not limited by IP: the terminal code requests have their own picture check and daily cap.
    expect(wrapper.find('[data-testid="registration-ip-daily-limit"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('注册上限')
  })

  it('auto-saves captcha settings on toggle switch', async () => {
    const wrapper = await mountSecuritySettings()
    mockedApiPut.mockClear()

    const switches = wrapper.findAll('button')
    const enabledSwitch = switches[0]
    await requireWrapper(enabledSwitch, 'Enabled switch not found').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/security', expect.objectContaining({
      captcha_enabled: false,
    }))
  })

  it('auto-saves failure-lock toggle and threshold changes', async () => {
    const wrapper = await mountSecuritySettings()
    mockedApiPut.mockClear()

    const lockSwitch = wrapper.get('[data-testid="captcha-failure-lock"] button')
    await lockSwitch.trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/security', expect.objectContaining({
      captcha_lock_enabled: false,
    }))

    mockedApiPut.mockClear()
    const firstNumberInput = requireWrapper(wrapper.findAll('input[type="number"]')[0], 'Number input not found')
    await firstNumberInput.setValue('600')
    await firstNumberInput.trigger('change')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/security', expect.objectContaining({
      captcha_lock_userip_window_seconds: 600,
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

  it('disables security controls for readonly_ops without system:update', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const userStore = useUserStore()
    userStore.setLogin('tok', { username: 'ro', role: 'readonly_ops' })
    try {
      const wrapper = mount(SystemSecuritySettings, {
        global: { plugins: [pinia] },
      })
      await flushPromises()
      mockedApiPut.mockClear()

      const numberInputs = wrapper.findAll('input[type="number"]')
      expect(numberInputs.length).toBeGreaterThan(0)
      for (const input of numberInputs) {
        expect(input.attributes('disabled')).toBeDefined()
      }
      expect(mockedApiPut).not.toHaveBeenCalled()
    } finally {
      setActivePinia(undefined)
    }
  })
})
