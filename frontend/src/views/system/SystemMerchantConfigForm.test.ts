import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SystemMerchantConfigForm from './SystemMerchantConfigForm.vue'
import api from '@/lib/axios'
import { merchantFixture } from '@/test/merchantConfig'

const push = vi.fn()
const replace = vi.fn()
const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }

vi.mock('vue-router', () => ({ useRouter: () => ({ push, replace }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn(), put: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)
const mockedPut = vi.mocked(api.put)

const API_V3_KEY = 'abcdefghijklmnopqrstuvwxyz012345'
const PRIVATE_KEY = '-----BEGIN PRIVATE KEY-----\nMIIE\n-----END PRIVATE KEY-----'
const PUBLIC_KEY = '-----BEGIN PUBLIC KEY-----\nMIIB\n-----END PUBLIC KEY-----'

const stored = merchantFixture({
  is_default: true,
  daily_cap_minor: 500050,
  test_status: 'pass',
  tested_at: '2026-10-02T12:00:00+08:00',
})

const mountForm = async (configId?: string) => {
  const wrapper = mount(SystemMerchantConfigForm, {
    props: configId === undefined ? {} : { configId },
    global: { stubs: { teleport: true } },
    attachTo: document.body,
  })
  await flushPromises()
  return wrapper
}

type Wrapper = Awaited<ReturnType<typeof mountForm>>

const field = (wrapper: Wrapper, testId: string) => wrapper.get(`[data-testid="${testId}"]`)
const save = async (wrapper: Wrapper) => {
  await field(wrapper, 'merchant-form-save').trigger('click')
  await flushPromises()
}

describe('SystemMerchantConfigForm', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('creates a WeChat config verified by the WeChat Pay public key and tells the test result', async () => {
    mockedPost.mockResolvedValueOnce({ data: merchantFixture({ test_status: 'pass', tested_at: '2026-10-02T12:00:00+08:00' }) })
    const wrapper = await mountForm()

    // Section titles are an icon and a title, never a number.
    expect(wrapper.text()).toContain('基本信息')
    expect(wrapper.text()).toContain('收款设置')
    expect(wrapper.find('[data-testid="merchant-form-wallet"]').exists()).toBe(false)
    await field(wrapper, 'merchant-form-name').setValue('公司 A 微信')
    await field(wrapper, 'merchant-form-merchant-id').setValue(' 1900000001 ')
    await field(wrapper, 'merchant-form-app-id').setValue('wx1234567890abcdef')
    await field(wrapper, 'merchant-form-serial').setValue('3775B6A45ACD5888')
    await field(wrapper, 'merchant-form-api-v3-key').setValue(API_V3_KEY)
    expect(field(wrapper, 'merchant-form-api-v3-key').attributes('type')).toBe('password')
    await field(wrapper, 'merchant-form-merchant-key').setValue(PRIVATE_KEY)
    await field(wrapper, 'merchant-form-key-id').setValue('PUB_KEY_ID_0114232134912410000000000000')
    await field(wrapper, 'merchant-form-channel-key').setValue(PUBLIC_KEY)
    await field(wrapper, 'merchant-form-cap').setValue('5000.5')
    await save(wrapper)

    expect(mockedPost).toHaveBeenCalledWith('system/merchant-configs', {
      name: '公司 A 微信',
      pay_channel: 'WeChat',
      wallet: 'WeChat',
      merchant_id: '1900000001',
      app_id: 'wx1234567890abcdef',
      merchant_key: PRIVATE_KEY,
      merchant_key_serial: '3775B6A45ACD5888',
      api_v3_key: API_V3_KEY,
      verify_mode: 'PubKey',
      channel_key_id: 'PUB_KEY_ID_0114232134912410000000000000',
      channel_key: PUBLIC_KEY,
      daily_cap_minor: 500050,
      is_default: false,
      enabled: true,
    })
    expect(toast.success).toHaveBeenCalledWith('已新建，测通通过')
    expect(push).toHaveBeenCalledWith('/system/settings?tab=payments')
  })

  it('names what is missing and what is malformed before sending anything', async () => {
    const wrapper = await mountForm()

    await save(wrapper)
    expect(toast.warning).toHaveBeenLastCalledWith('请填写：名称、商户号、AppID、商户证书序列号、商户私钥、APIv3 密钥、公钥 ID、微信支付公钥')

    await field(wrapper, 'merchant-form-api-v3-key').setValue('short')
    await field(wrapper, 'merchant-form-key-id').setValue('KEY_1')
    await field(wrapper, 'merchant-form-cap').setValue('1.234')
    expect(field(wrapper, 'merchant-form-api-v3-key-invalid').text()).toBe('APIv3 密钥是 32 位')
    expect(field(wrapper, 'merchant-form-key-id-invalid').text()).toBe('以 PUB_KEY_ID_ 开头')
    expect(field(wrapper, 'merchant-form-cap-invalid').text()).toBe('以元填，最多两位小数')
    expect(field(wrapper, 'merchant-form-name').attributes('maxlength')).toBe('30')
    expect(mockedPost).not.toHaveBeenCalled()
  })

  it('creates an aggregator config for the wallet picked, with only its pay key', async () => {
    mockedPost.mockResolvedValueOnce({ data: merchantFixture({ pay_channel: 'Aggregator', wallet: 'Alipay', test_status: 'fail', test_message: '支付密钥不对', tested_at: '2026-10-02T12:00:00+08:00' }) })
    const wrapper = await mountForm()

    await field(wrapper, 'merchant-form-channel-Aggregator').trigger('click')
    expect(wrapper.find('[data-testid="merchant-form-app-id"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="merchant-form-serial"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="merchant-form-channel-key"]').exists()).toBe(false)
    await field(wrapper, 'merchant-form-wallet-Alipay').trigger('click')
    await field(wrapper, 'merchant-form-name').setValue('云购支付宝')
    await field(wrapper, 'merchant-form-merchant-id').setValue('YG-100')
    expect(wrapper.find('textarea[data-testid="merchant-form-merchant-key"]').exists()).toBe(false)
    await field(wrapper, 'merchant-form-merchant-key').setValue('pay-key-1')
    await save(wrapper)

    expect(mockedPost).toHaveBeenCalledWith('system/merchant-configs', expect.objectContaining({
      pay_channel: 'Aggregator',
      wallet: 'Alipay',
      merchant_id: 'YG-100',
      app_id: '',
      merchant_key: 'pay-key-1',
      merchant_key_serial: '',
      api_v3_key: '',
      verify_mode: '',
      channel_key_id: '',
      channel_key: '',
      daily_cap_minor: null,
    }))
    expect(toast.warning).toHaveBeenCalledWith('已新建，测通失败：支付密钥不对')
  })

  it('creates an Alipay config with its app private key and Alipay public key', async () => {
    mockedPost.mockResolvedValueOnce({ data: merchantFixture({ pay_channel: 'Alipay', wallet: 'Alipay', test_status: 'pass', tested_at: '2026-10-02T12:00:00+08:00' }) })
    const wrapper = await mountForm()

    await field(wrapper, 'merchant-form-channel-Alipay').trigger('click')
    expect(wrapper.text()).toContain('应用私钥')
    expect(wrapper.text()).toContain('支付宝公钥')
    await field(wrapper, 'merchant-form-name').setValue('公司 A 支付宝')
    await field(wrapper, 'merchant-form-merchant-id').setValue('2088123456789012')
    await field(wrapper, 'merchant-form-app-id').setValue('2021001234567890')
    await field(wrapper, 'merchant-form-merchant-key').setValue(PRIVATE_KEY)
    await field(wrapper, 'merchant-form-channel-key').setValue(PUBLIC_KEY)
    await save(wrapper)

    expect(mockedPost).toHaveBeenCalledWith('system/merchant-configs', expect.objectContaining({
      pay_channel: 'Alipay', wallet: 'Alipay', app_id: '2021001234567890', merchant_key: PRIVATE_KEY, channel_key: PUBLIC_KEY, verify_mode: '',
    }))
  })

  it('downloads platform certificates on save and keeps the form when that fails', async () => {
    mockedPost.mockRejectedValueOnce({ response: { status: 400, data: { error: '平台证书下载失败：APIv3 密钥不对' } } })
    const wrapper = await mountForm()

    await field(wrapper, 'merchant-form-verify-PlatformCert').trigger('click')
    expect(field(wrapper, 'merchant-form-cert-note').text()).toContain('保存时用上面的密钥下载平台证书，下载不成存不下')
    expect(wrapper.find('[data-testid="merchant-form-key-id"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="merchant-form-channel-key"]').exists()).toBe(false)
    await field(wrapper, 'merchant-form-name').setValue('公司 B 微信')
    await field(wrapper, 'merchant-form-merchant-id').setValue('1900000002')
    await field(wrapper, 'merchant-form-app-id').setValue('wx2')
    await field(wrapper, 'merchant-form-serial').setValue('SERIAL')
    await field(wrapper, 'merchant-form-api-v3-key').setValue(API_V3_KEY)
    await field(wrapper, 'merchant-form-merchant-key').setValue(PRIVATE_KEY)
    await save(wrapper)

    expect(mockedPost).toHaveBeenCalledWith('system/merchant-configs', expect.objectContaining({ verify_mode: 'PlatformCert', channel_key_id: '', channel_key: '' }))
    expect(toast.error).toHaveBeenCalledWith('平台证书下载失败：APIv3 密钥不对')
    expect(push).not.toHaveBeenCalled()
    expect((field(wrapper, 'merchant-form-name').element as HTMLInputElement).value).toBe('公司 B 微信')
  })

  it('turns the default off with the config and cannot set it while disabled', async () => {
    const wrapper = await mountForm()

    await field(wrapper, 'merchant-form-default').trigger('click')
    expect(field(wrapper, 'merchant-form-default').attributes('aria-checked')).toBe('true')
    await field(wrapper, 'merchant-form-enabled').trigger('click')
    expect(field(wrapper, 'merchant-form-default').attributes('aria-checked')).toBe('false')
    expect(field(wrapper, 'merchant-form-default').attributes('disabled')).toBeDefined()
    expect(field(wrapper, 'merchant-form-default-box').text()).toContain('停用的不能设为默认')
  })

  it('edits a config with its channel and IDs fixed and its secrets kept unless replaced', async () => {
    mockedGet.mockResolvedValue({ data: { items: [stored], max_name_chars: 30 } })
    mockedPut.mockResolvedValueOnce({ data: stored })
    const wrapper = await mountForm('mc-1')

    expect(mockedGet).toHaveBeenCalledWith('system/merchant-configs')
    expect(field(wrapper, 'merchant-form-channel-readonly').text()).toBe('微信直连')
    expect(field(wrapper, 'merchant-form-merchant-id-readonly').text()).toBe('1900000001')
    expect(field(wrapper, 'merchant-form-app-id-readonly').text()).toBe('wx1234567890abcdef')
    expect(wrapper.find('[data-testid="merchant-form-channel"]').exists()).toBe(false)
    expect(field(wrapper, 'merchant-form-merchant-key-stored').text()).toContain('已录入')
    expect(field(wrapper, 'merchant-form-api-v3-key-stored').text()).toContain('已录入')
    expect((field(wrapper, 'merchant-form-channel-key').element as HTMLTextAreaElement).value).toBe(stored.channel_key)
    expect((field(wrapper, 'merchant-form-cap').element as HTMLInputElement).value).toBe('5000.50')

    await save(wrapper)
    expect(mockedPut).toHaveBeenLastCalledWith('system/merchant-configs/mc-1', {
      name: '公司 A 微信',
      merchant_key: '',
      merchant_key_serial: '3775B6A45ACD5888',
      api_v3_key: '',
      verify_mode: 'PubKey',
      channel_key_id: 'PUB_KEY_ID_0114232134912410000000000000',
      channel_key: stored.channel_key,
      daily_cap_minor: 500050,
      is_default: true,
      enabled: true,
    })
    // Nothing that is tested changed, so the server kept the old result and there is nothing to tell.
    expect(toast.success).toHaveBeenLastCalledWith('已保存')
    expect(push).toHaveBeenLastCalledWith('/system/settings?tab=payments')
  })

  it('sends a replaced key and tells the new test result', async () => {
    mockedGet.mockResolvedValue({ data: { items: [stored], max_name_chars: 30 } })
    mockedPut.mockResolvedValueOnce({ data: { ...stored, test_status: 'fail', test_message: '私钥与证书序列号不匹配', tested_at: '2026-10-02T13:00:00+08:00' } })
    const wrapper = await mountForm('mc-1')

    await field(wrapper, 'merchant-form-merchant-key-replace').trigger('click')
    await field(wrapper, 'merchant-form-merchant-key').setValue(PRIVATE_KEY)
    await field(wrapper, 'merchant-form-api-v3-key-replace').trigger('click')
    await field(wrapper, 'merchant-form-api-v3-key-cancel').trigger('click')
    expect(wrapper.find('[data-testid="merchant-form-api-v3-key-stored"]').exists()).toBe(true)
    await field(wrapper, 'merchant-form-cap').setValue('')
    await save(wrapper)

    expect(mockedPut).toHaveBeenCalledWith('system/merchant-configs/mc-1', expect.objectContaining({ merchant_key: PRIVATE_KEY, api_v3_key: '', daily_cap_minor: null }))
    expect(toast.warning).toHaveBeenCalledWith('已保存，测通失败：私钥与证书序列号不匹配')
  })

  it('goes back to the list when the config is gone, and offers a retry when it cannot be read', async () => {
    mockedGet.mockResolvedValueOnce({ data: { items: [], max_name_chars: 30 } })
    await mountForm('gone')
    expect(toast.warning).toHaveBeenCalledWith('这套收款配置不存在或已被删除')
    expect(replace).toHaveBeenCalledWith('/system/settings?tab=payments')

    mockedGet.mockRejectedValueOnce({ response: { status: 500, data: { error: '读取失败' } } })
    const failed = await mountForm('mc-1')
    expect(failed.text()).toContain('收款配置暂时不可用')
    expect(failed.text()).toContain('读取失败')
    expect(field(failed, 'merchant-form-save').attributes('disabled')).toBeDefined()
  })
})
