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
    ip_lock_seconds: 900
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
    expect(wrapper.text()).toContain('v7')
    expect(wrapper.text()).toContain('jwt-secret-preview')
  })

  it('saves captcha settings and runs jwt actions', async () => {
    const wrapper = await mountSecuritySettings()

    const inputs = wrapper.findAll('input')
    await requireWrapper(inputs[0], 'User IP window input not found').setValue('600')
    await requireWrapper(inputs[1], 'User IP max fails input not found').setValue('7')
    await wrapper.get('[data-testid="system-security-save-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/security', expect.objectContaining({
      captcha_enabled: true,
      captcha_complexity: 'high',
      captcha_lock_enabled: true,
      captcha_lock_userip_window_seconds: 600,
      captcha_lock_userip_max_fails: 7
    }))
    expect(toast.success).toHaveBeenCalledWith('安全配置已保存')

    await buttonByText(wrapper, '轮换').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/security/jwt', { action: 'rotate' })
    expect(toast.success).toHaveBeenCalledWith('JWT 已轮换')

    await buttonByText(wrapper, '失效').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/security/jwt', { action: 'invalidate' })
    expect(toast.success).toHaveBeenCalledWith('现有令牌已失效')
  })

  it('shows security save error and keeps edited captcha settings when update fails', async () => {
    const wrapper = await mountSecuritySettings()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '安全配置保存失败' } } })

    const inputs = wrapper.findAll('input')
    await requireWrapper(inputs[0], 'User IP window input not found').setValue('601')
    await requireWrapper(inputs[1], 'User IP max fails input not found').setValue('8')
    mockedApiGet.mockClear()

    await wrapper.get('[data-testid="system-security-save-button"]').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/security', expect.objectContaining({
      captcha_lock_userip_window_seconds: 601,
      captcha_lock_userip_max_fails: 8
    }))
    expect(toast.error).toHaveBeenCalledWith('安全配置保存失败')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(requireWrapper(inputs[0], 'User IP window input not found').element.value).toBe('601')
    expect(requireWrapper(inputs[1], 'User IP max fails input not found').element.value).toBe('8')
  })

  it('prevents duplicate security saves while request is pending', async () => {
    let resolveSave: (value: { data: Record<string, never> }) => void = () => undefined
    mockedApiPut.mockReturnValue(new Promise(resolve => {
      resolveSave = resolve
    }))
    const wrapper = await mountSecuritySettings()
    mockedApiGet.mockClear()

    const vm = wrapper.vm as unknown as { saveCaptchaSettings: () => Promise<void> }
    void vm.saveCaptchaSettings()
    void vm.saveCaptchaSettings()
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="system-security-save-button"]').attributes('disabled')).toBeDefined()

    resolveSave({ data: {} })
    await flushPromises()

    expect(wrapper.get('[data-testid="system-security-save-button"]').attributes('disabled')).toBeUndefined()
  })

  it('runs app key dry-run before confirmed re-encryption', async () => {
    mockedApiPost.mockImplementation((url: string, body: unknown) => {
      if (url === 'system/security/app-keys/reencrypt') {
        return Promise.resolve({
          data: {
            dry_run: (body as { dry_run?: boolean }).dry_run,
            total_apps: 1,
            checked_apps: 1,
            reencrypted_apps: (body as { dry_run?: boolean }).dry_run ? 0 : 1,
            skipped_apps: 0,
            total_fields: 6,
            checked_fields: 6,
            reencrypted_fields: (body as { dry_run?: boolean }).dry_run ? 0 : 6,
            failed_fields: 0,
            failures: []
          }
        })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountSecuritySettings()

    await buttonByText(wrapper, 'Dry-run').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/security/app-keys/reencrypt', {
      dry_run: true,
      confirm: false
    })
    expect(toast.success).toHaveBeenCalledWith('应用密钥 dry-run 通过')
    expect(wrapper.text()).toContain('6/6')

    const inputs = wrapper.findAll('input')
    await requireWrapper(inputs[6], 'App key confirm input not found').setValue('REENCRYPT')
    await buttonByText(wrapper, '执行').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/security/app-keys/reencrypt', {
      dry_run: false,
      confirm: true
    })
    expect(toast.success).toHaveBeenCalledWith('应用密钥已重加密')
  })

  it('requires app key confirmation and renders failure details', async () => {
    mockedApiPost.mockResolvedValueOnce({
      data: {
        dry_run: true,
        total_apps: 1,
        checked_apps: 1,
        reencrypted_apps: 0,
        skipped_apps: 0,
        total_fields: 1,
        checked_fields: 0,
        reencrypted_fields: 0,
        failed_fields: 1,
        failures: [{ app_id: 'app-1', name: 'App', field: 'secret_key_encrypted', error: 'failed to decrypt app key' }]
      }
    })
    const wrapper = await mountSecuritySettings()

    await (wrapper.vm as unknown as { runAppKeyReencryption: (dryRun: boolean) => Promise<void> }).runAppKeyReencryption(false)
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('请输入 REENCRYPT 后再执行')

    await buttonByText(wrapper, 'Dry-run').trigger('click')
    await flushPromises()

    expect(toast.success).toHaveBeenCalledWith('应用密钥 dry-run 存在失败字段')
    expect(wrapper.text()).toContain('失败明细')
    const textarea = wrapper.find('textarea')
    expect(textarea.element.value).toContain('app-1 secret_key_encrypted')
  })
})
