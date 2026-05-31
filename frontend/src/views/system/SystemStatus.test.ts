import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import SystemStatus from './SystemStatus.vue'
import api from '@/lib/axios'
import { useUserStore } from '@/stores/user'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  show: vi.fn()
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

vi.mock('@/components/ui/tooltip', () => ({
  Tooltip: { template: '<div><slot /></div>' },
  TooltipContent: { template: '<div><slot /></div>' },
  TooltipTrigger: { template: '<div><slot /></div>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPut = vi.mocked(api.put)
const mockedApiPost = vi.mocked(api.post)

const metrics = [
  { id: 'cpu', name: 'CPU', value: 35, used: '35%', total: '100%', max: 100, unit: '%' },
  { id: 'memory', name: '内存', value: 68, used: '6.8GB', total: '10GB', max: 100, unit: '%' },
  { id: 'goroutine', name: '协程', value: 42, used: '42', total: '100', max: 100, unit: '' }
]

const services = [
  {
    id: 'api',
    name: 'API 服务',
    status: 'operational',
    latency: 30,
    uptime: '1h',
    uptime_seconds: 3600,
    start_time: '2026-05-18T08:00:00Z'
  },
  {
    id: 'db',
    name: '数据库',
    status: 'degraded',
    latency: 90,
    uptime: '2h',
    uptime_seconds: 7200,
    start_time: '2026-05-18T07:00:00Z'
  }
]

const incidents = [
  {
    id: 'inc-1',
    title: '数据库延迟升高',
    status: 'investigating',
    time: '10:00',
    desc: '正在排查慢查询'
  }
]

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

function setupUser(role: 'admin' | 'agent' = 'admin') {
  const userStore = useUserStore()
  userStore.setLogin(`${role}-token`, {
    id: `${role}-1`,
    username: `${role}-user`,
    role
  })
}

function mockSystemResponses() {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/system/metrics' || url === '/agent/system/metrics') {
      return Promise.resolve({ data: { metrics: metrics.map(item => ({ ...item })) } })
    }
    if (url === '/system/services' || url === '/agent/system/services') {
      return Promise.resolve({
        data: {
          services: services.map(item => ({ ...item })),
          incidents: incidents.map(item => ({ ...item }))
        }
      })
    }
    if (url === 'system/security') {
      return Promise.resolve({ data: { ...security, jwt: { ...security.jwt }, captcha: { ...security.captcha } } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiPost.mockResolvedValue({ data: {} })
}

async function mountSystemStatus() {
  const wrapper = mount(SystemStatus, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function teleportedButtonByText(text: string) {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.includes(text))
  if (!button) throw new Error(`Teleported button not found: ${text}`)
  return button
}

function requireWrapper<T>(item: T | undefined, message: string): T {
  if (!item) throw new Error(message)
  return item
}

describe('SystemStatus', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div>'
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockSystemResponses()
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads admin system status security config and renders data', async () => {
    setupUser('admin')
    const wrapper = await mountSystemStatus()

    expect(mockedApiGet).toHaveBeenCalledWith('/system/metrics')
    expect(mockedApiGet).toHaveBeenCalledWith('/system/services')
    expect(mockedApiGet).toHaveBeenCalledWith('system/security')
    expect(wrapper.text()).toContain('性能下降')
    expect(wrapper.text()).toContain('服务状态')
    expect(wrapper.text()).toContain('(2 个服务)')
    expect(wrapper.text()).toContain('API 服务')
    expect(wrapper.text()).toContain('数据库')
    expect(wrapper.text()).toContain('延迟 60ms')
    expect(wrapper.text()).toContain('CPU')
    expect(wrapper.text()).toContain('35%')
    expect(wrapper.text()).toContain('内存')
    expect(wrapper.text()).toContain('10GB / 6.8GB')
    expect(wrapper.text()).toContain('数据库延迟升高')
    expect(wrapper.text()).toContain('正在排查慢查询')
    expect(wrapper.text()).toContain('安全配置')
    expect(wrapper.text()).toContain('v7')
    expect(wrapper.text()).toContain('jwt-secret-preview')
  })

  it('uses agent endpoints and hides security config for agents', async () => {
    setupUser('agent')
    const wrapper = await mountSystemStatus()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/system/metrics')
    expect(mockedApiGet).toHaveBeenCalledWith('/agent/system/services')
    expect(mockedApiGet).not.toHaveBeenCalledWith('system/security')
    expect(wrapper.text()).toContain('服务状态')
    expect(wrapper.text()).toContain('系统指标')
    expect(wrapper.text()).not.toContain('安全配置')
  })

  it('saves captcha settings and runs jwt actions', async () => {
    setupUser('admin')
    const wrapper = await mountSystemStatus()

    const inputs = wrapper.findAll('input')
    await requireWrapper(inputs[0], 'User IP window input not found').setValue('600')
    await requireWrapper(inputs[1], 'User IP max fails input not found').setValue('7')
    await buttonByText(wrapper, '保存配置').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/security', expect.objectContaining({
      captcha_enabled: true,
      captcha_complexity: 'high',
      captcha_lock_enabled: true,
      captcha_lock_userip_window_seconds: 600,
      captcha_lock_userip_max_fails: 7
    }))
    expect(toast.success).toHaveBeenCalledWith('安全配置已保存')

    await buttonByText(wrapper, '轮换 JWT').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/security/jwt', { action: 'rotate' })
    expect(toast.success).toHaveBeenCalledWith('JWT 已轮换')

    await buttonByText(wrapper, '现有令牌全部失效').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/security/jwt', { action: 'invalidate' })
    expect(toast.success).toHaveBeenCalledWith('现有令牌已失效')
  })

  it('shows security save error and keeps edited captcha settings when update fails', async () => {
    setupUser('admin')
    const wrapper = await mountSystemStatus()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '安全配置保存失败' } } })

    const inputs = wrapper.findAll('input')
    await requireWrapper(inputs[0], 'User IP window input not found').setValue('601')
    await requireWrapper(inputs[1], 'User IP max fails input not found').setValue('8')
    mockedApiGet.mockClear()

    await buttonByText(wrapper, '保存配置').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/security', expect.objectContaining({
      captcha_lock_userip_window_seconds: 601,
      captcha_lock_userip_max_fails: 8
    }))
    expect(toast.error).toHaveBeenCalledWith('安全配置保存失败')
    expect(toast.success).not.toHaveBeenCalledWith('安全配置已保存')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(requireWrapper(inputs[0], 'User IP window input not found').element.value).toBe('601')
    expect(requireWrapper(inputs[1], 'User IP max fails input not found').element.value).toBe('8')
  })

  it('prevents duplicate captcha security saves while request is pending', async () => {
    setupUser('admin')
    let resolveSave: (value: { data: Record<string, never> }) => void = () => undefined
    mockedApiPut.mockReturnValue(new Promise(resolve => {
      resolveSave = resolve
    }))
    const wrapper = await mountSystemStatus()
    mockedApiGet.mockClear()

    const vm = wrapper.vm as unknown as { saveCaptchaSettings: () => Promise<void> }
    void vm.saveCaptchaSettings()
    void vm.saveCaptchaSettings()
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledTimes(1)
    expect(buttonByText(wrapper, '保存配置').attributes('disabled')).toBeDefined()

    resolveSave({ data: {} })
    await flushPromises()

    expect(buttonByText(wrapper, '保存配置').attributes('disabled')).toBeUndefined()
  })

  it('shows jwt rotate error and restores action button when request fails', async () => {
    setupUser('admin')
    const wrapper = await mountSystemStatus()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: 'JWT 轮换失败' } } })
    mockedApiGet.mockClear()

    await buttonByText(wrapper, '轮换 JWT').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/security/jwt', { action: 'rotate' })
    expect(toast.error).toHaveBeenCalledWith('JWT 轮换失败')
    expect(toast.success).not.toHaveBeenCalledWith('JWT 已轮换')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(buttonByText(wrapper, '轮换 JWT').attributes('disabled')).toBeUndefined()
  })

  it('prevents duplicate jwt actions while request is pending', async () => {
    setupUser('admin')
    let resolveJWT: (value: { data: Record<string, never> }) => void = () => undefined
    mockedApiPost.mockReturnValue(new Promise(resolve => {
      resolveJWT = resolve
    }))
    const wrapper = await mountSystemStatus()
    mockedApiGet.mockClear()

    const vm = wrapper.vm as unknown as { doJWTAction: (action: 'rotate' | 'invalidate') => Promise<void> }
    void vm.doJWTAction('rotate')
    void vm.doJWTAction('rotate')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledTimes(1)
    expect(buttonByText(wrapper, '轮换 JWT').attributes('disabled')).toBeDefined()

    resolveJWT({ data: {} })
    await flushPromises()

    expect(buttonByText(wrapper, '轮换 JWT').attributes('disabled')).toBeUndefined()
  })

  it('shows jwt invalidate error and restores action button when request fails', async () => {
    setupUser('admin')
    const wrapper = await mountSystemStatus()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '令牌失效失败' } } })
    mockedApiGet.mockClear()

    await buttonByText(wrapper, '现有令牌全部失效').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/security/jwt', { action: 'invalidate' })
    expect(toast.error).toHaveBeenCalledWith('令牌失效失败')
    expect(toast.success).not.toHaveBeenCalledWith('现有令牌已失效')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(buttonByText(wrapper, '现有令牌全部失效').attributes('disabled')).toBeUndefined()
  })

  it('runs app key dry-run before confirmed re-encryption', async () => {
    setupUser('admin')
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
    const wrapper = await mountSystemStatus()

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
    await buttonByText(wrapper, '执行重加密').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/security/app-keys/reencrypt', {
      dry_run: false,
      confirm: true
    })
    expect(toast.success).toHaveBeenCalledWith('应用密钥已重加密')
  })

  it('requires app key confirmation and renders failure details', async () => {
    setupUser('admin')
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
    const wrapper = await mountSystemStatus()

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

  it('prevents duplicate app key dry-runs while request is pending', async () => {
    setupUser('admin')
    let resolveDryRun: (value: { data: Record<string, unknown> }) => void = () => undefined
    mockedApiPost.mockReturnValue(new Promise(resolve => {
      resolveDryRun = resolve
    }))
    const wrapper = await mountSystemStatus()

    const vm = wrapper.vm as unknown as { runAppKeyReencryption: (dryRun: boolean) => Promise<void> }
    void vm.runAppKeyReencryption(true)
    void vm.runAppKeyReencryption(true)
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledTimes(1)
    expect(buttonByText(wrapper, 'Dry-run').attributes('disabled')).toBeDefined()

    resolveDryRun({
      data: {
        dry_run: true,
        total_apps: 1,
        checked_apps: 1,
        reencrypted_apps: 0,
        skipped_apps: 0,
        total_fields: 6,
        checked_fields: 6,
        reencrypted_fields: 0,
        failed_fields: 0,
        failures: []
      }
    })
    await flushPromises()

    expect(buttonByText(wrapper, 'Dry-run').attributes('disabled')).toBeUndefined()
  })

  it('refreshes all data successfully and switches refresh mode', async () => {
    setupUser('admin')
    await mountSystemStatus()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/system/metrics')
    expect(mockedApiGet).toHaveBeenCalledWith('/system/services')
    expect(mockedApiGet).toHaveBeenCalledWith('system/security')
    expect(toast.show).toHaveBeenCalledWith('数据已刷新', 'blue')

    const modeSelect = document.body.querySelector('select')
    if (!modeSelect) throw new Error('Refresh mode select not found')
    modeSelect.value = 'balanced'
    modeSelect.dispatchEvent(new Event('change'))
    await flushPromises()

    expect(toast.show).toHaveBeenCalledWith('已切换至均衡模式，指标 10s / 服务 30s', 'gray')
  })

  it('shows partial refresh warning and stale data alerts', async () => {
    setupUser('admin')
    const wrapper = await mountSystemStatus()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/system/metrics') {
        return Promise.reject(new Error('metrics failed'))
      }
      if (url === '/system/services') {
        return Promise.resolve({
          data: {
            services: services.map(item => ({ ...item })),
            incidents: incidents.map(item => ({ ...item }))
          }
        })
      }
      if (url === 'system/security') {
        return Promise.resolve({ data: { ...security, jwt: { ...security.jwt }, captcha: { ...security.captcha } } })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('部分数据刷新失败')
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的系统指标')
    expect(wrapper.text()).toContain('系统指标刷新失败，请稍后重试')
  })

  it('shows empty states when endpoints return no data', async () => {
    setupUser('admin')
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/system/metrics') {
        return Promise.resolve({ data: { metrics: [] } })
      }
      if (url === '/system/services') {
        return Promise.resolve({ data: { services: [], incidents: [] } })
      }
      if (url === 'system/security') {
        return Promise.resolve({ data: { ...security, jwt: { ...security.jwt }, captcha: { ...security.captcha } } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountSystemStatus()

    expect(wrapper.text()).toContain('(0 个服务)')
    expect(wrapper.text()).toContain('暂无服务状态数据')
    expect(wrapper.text()).toContain('暂无系统指标数据')
    expect(wrapper.text()).toContain('系统运行正常，无异常事件')
  })

  it('shows explicit shared loading messages while services and metrics are loading', async () => {
    setupUser('admin')
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/system/metrics' || url === '/system/services') {
        return new Promise(() => undefined)
      }
      if (url === 'system/security') {
        return Promise.resolve({ data: { ...security, jwt: { ...security.jwt }, captcha: { ...security.captcha } } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = mount(SystemStatus, {
      attachTo: document.body
    })
    await flushPromises()

    expect(wrapper.text()).toContain('正在加载服务状态...')
    expect(wrapper.text()).toContain('正在加载系统指标...')
  })
})
