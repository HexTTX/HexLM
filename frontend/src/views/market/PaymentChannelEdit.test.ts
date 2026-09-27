/******************************************************************************
 *  File: frontend/src/views/market/PaymentChannelEdit.test.ts
 *  Description: Frontend module for PaymentChannelEdit test, with helpers and types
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
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import PaymentChannelEdit from './PaymentChannelEdit.vue'
import api from '@/lib/axios'

const push = vi.fn()
const route = reactive({
  params: {
    id: 'pay-1'
  }
})
const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  info: vi.fn(),
  processing: vi.fn(),
  deleted: vi.fn()
}

vi.mock('vue-router', () => ({
  useRouter: () => ({ push }),
  useRoute: () => route
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const mockedApiDelete = vi.mocked(api.delete)

const channelDetail = {
  id: 'pay-1',
  name: '微信主渠道',
  code: 'wechat',
  type: 'online',
  icon: 'wechat',
  status: 'active',
  remark: '主账号',
  fee_rate: 0.6,
  fixed_fee: 0.1,
  min_amount: 2,
    max_amount: 60000,
    config: JSON.stringify({
      wechat_app_id: 'wx-app',
      wechat_mch_id: 'mch-1',
      wechat_api_key: 'ap****ey',
      wechat_notify_url: 'https://old.test/callback',
      channel_daily_limit: 120000
    })
}

const wxpayDetail = {
  ...channelDetail,
  code: 'wxpay',
  config: JSON.stringify({
    wechat_app_id: 'wx-app',
    wechat_mch_id: 'mch-1',
    wechat_api_key: 'api-key',
    wechat_notify_url: 'https://old.test/callback'
  })
}

function mockDetail(detail = channelDetail) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/payment/channels/pay-1') {
      return Promise.resolve({ data: { ...detail } })
    }
    if (url === '/payment/channels/pay-1/certs') {
      return Promise.resolve({
        data: {
          has_valid_cert: true,
          certs: [
            {
              serial_no: 'cert-1',
              effective_at: '2026-05-01',
              expire_at: '2027-05-01',
              is_expired: false,
              days_until_expiry: 348,
              downloaded_at: '2026-05-18'
            }
          ]
        }
      })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

async function mountEdit() {
  const wrapper = mount(PaymentChannelEdit, {
    attachTo: document.body,
    props: { channelId: route.params.id }
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

// Footer actions are teleported into the layout footer, so look there as well as in the component.
function allButtons(wrapper: ReturnType<typeof mount>) {
  const footerButtons = Array.from(document.querySelectorAll<HTMLButtonElement>('#page-footer-actions button'))
  return [...wrapper.findAll('button'), ...footerButtons.map(button => new DOMWrapper(button))]
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = allButtons(wrapper).find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = allButtons(wrapper).find(item => item.text().trim() === text)
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function inputByValue(wrapper: ReturnType<typeof mount>, value: string) {
  const input = wrapper.findAll('input').find(item => item.element.value === value)
  if (!input) throw new Error(`Input value not found: ${value}`)
  return input
}

function inputByIndex(wrapper: ReturnType<typeof mount>, index: number) {
  const input = wrapper.findAll('input')[index]
  if (!input) throw new Error(`Input index not found: ${index}`)
  return input
}

function copyButtonByLabel(wrapper: ReturnType<typeof mount>, label: string) {
  const block = wrapper.findAll('[data-testid="payment-channel-config-entry"]')
    .find(item => item.text().includes(label))
  // Copy is the last action in the label row, after the show/hide toggle of secret fields.
  const button = block?.findAll('button').slice(-1)[0]
  if (!button) throw new Error(`Copy button not found for: ${label}`)
  return button
}

describe('PaymentChannelEdit', () => {
  beforeEach(() => {
    document.body.innerHTML = '<div id="page-footer-actions"></div>'
    vi.useFakeTimers()
    vi.clearAllMocks()
    route.params.id = 'pay-1'
    Object.defineProperty(window, 'location', {
      value: { origin: 'https://HEXLM.test' },
      writable: true
    })
    Object.assign(navigator, {
      clipboard: {
        writeText: vi.fn()
      }
    })
    mockDetail()
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
  })

  it('loads channel detail by route id and renders fields', async () => {
    const wrapper = await mountEdit()

    expect(wrapper.get('[data-testid="payment-channel-edit-page"]').classes()).toEqual(expect.arrayContaining(['p-3', 'md:p-4']))
    expect(mockedApiGet).toHaveBeenCalledWith('/payment/channels/pay-1')
    expect(wrapper.text()).toContain('微信支付')
    expect(wrapper.text()).toContain('微信扫码、JSAPI、H5、小程序支付')
    expect(inputByValue(wrapper, '微信主渠道').exists()).toBe(true)
    expect(inputByValue(wrapper, '主账号').exists()).toBe(true)
    expect(inputByValue(wrapper, '0.6').exists()).toBe(true)
    expect(inputByValue(wrapper, '60000').exists()).toBe(true)
    expect(inputByValue(wrapper, '120000').exists()).toBe(true)
    expect(wrapper.text()).toContain('应用ID')
    expect(wrapper.text()).toContain('商户号')
    expect(wrapper.text()).toContain('API密钥')
  })

  it('associates visible labels with edit controls and configuration keys', async () => {
    const wrapper = await mountEdit()

    const channelNameLabel = wrapper.get('label[for="payment-channel-name"]')
    expect(channelNameLabel.text()).toContain('渠道名称')
    expect((wrapper.get('#payment-channel-name').element as HTMLInputElement).value).toBe('微信主渠道')

    const appIdLabel = wrapper.get('label[for="payment-channel-config-wechat-app-id"]')
    expect(appIdLabel.text()).toContain('应用ID')
    expect((wrapper.get('#payment-channel-config-wechat-app-id').element as HTMLInputElement).value).toBe('wx-app')
    // channel_daily_limit is edited as 每日限额 under 交易限制, not repeated among the config keys.
    expect(wrapper.findAll('[id^="payment-channel-config-"]')).toHaveLength(4)
    expect(wrapper.find('#payment-channel-config-channel-daily-limit').exists()).toBe(false)

    const statusGroup = wrapper.get('[data-testid="payment-channel-status-group"]')
    expect(statusGroup.element.tagName).toBe('FIELDSET')
    expect(statusGroup.get('legend').text()).toContain('运行状态')
    expect(statusGroup.findAll('input[type="radio"]')).toHaveLength(3)
  })

  it('reloads detail when route id changes', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/payment/channels/pay-1') {
        return Promise.resolve({ data: { ...channelDetail } })
      }
      if (url === '/payment/channels/pay-2') {
        return Promise.resolve({
          data: {
            ...channelDetail,
            id: 'pay-2',
            name: '支付宝主渠道',
            code: 'alipay',
            icon: 'alipay',
            remark: '支付宝账号',
            config: JSON.stringify({
              alipay_app_id: 'ali-app',
              alipay_pid: 'pid-1',
              alipay_notify_url: 'https://ali.test/notify'
            })
          }
        })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountEdit()
    expect(inputByValue(wrapper, '微信主渠道').exists()).toBe(true)

    await wrapper.setProps({ channelId: 'pay-2' })
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/payment/channels/pay-2')
    expect(wrapper.text()).toContain('支付宝')
    expect(inputByValue(wrapper, '支付宝主渠道').exists()).toBe(true)
    expect(inputByValue(wrapper, '支付宝账号').exists()).toBe(true)
    expect(inputByValue(wrapper, 'ali-app').exists()).toBe(true)
  })

  // Inside the 收款配置 tab the actions sit in the layout footer, like the other 系统设置 tabs.
  it('puts its actions in the layout footer with compact phone buttons', async () => {
    const wrapper = await mountEdit()

    const footer = document.querySelector('#page-footer-actions [data-testid="payment-channel-edit-footer"]')
    expect(footer).not.toBeNull()
    expect(footer?.textContent).toContain('返回列表')
    expect(wrapper.find('[data-testid="payment-channel-edit-footer"]').exists()).toBe(false)
    const testButton = document.querySelector('[data-testid="payment-channel-edit-test-button"]')
    const saveButton = document.querySelector('[data-testid="payment-channel-edit-save-button"]')
    expect(Array.from(testButton?.classList ?? [])).toEqual(expect.arrayContaining(['w-9', 'px-0', 'sm:w-auto', 'sm:px-4']))
    expect(Array.from(saveButton?.classList ?? [])).toEqual(expect.arrayContaining(['w-9', 'px-0', 'sm:w-auto', 'sm:px-6']))
    expect(testButton?.getAttribute('title')).toBeNull()
    expect(saveButton?.getAttribute('title')).toBeNull()
  })
  it('tests connection and saves channel payload', async () => {
    const wrapper = await mountEdit()

    await exactButtonByText(wrapper, '测试连接').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/payment/channels/pay-1/test')
    expect(toast.success).toHaveBeenCalledWith('连接测试成功')

    await inputByValue(wrapper, '微信主渠道').setValue('微信正式渠道')
    await inputByValue(wrapper, '0.6').setValue('0.8')
    await inputByValue(wrapper, '60000').setValue('80000')
    await inputByValue(wrapper, '120000').setValue('160000')
    await inputByValue(wrapper, 'wx-app').setValue('wx-app-2')
    await exactButtonByText(wrapper, '保存配置').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/payment/channels/pay-1', expect.objectContaining({
      name: '微信正式渠道',
      remark: '主账号',
      status: 'active',
      fee_rate: 0.8,
      fixed_fee: 0.1,
      min_amount: 2,
      max_amount: 80000
    }))
    const firstCall = mockedApiPut.mock.calls[0]
    expect(firstCall).toBeDefined()
    const payload = firstCall![1] as { config: string }
    expect(JSON.parse(payload.config)).toEqual(expect.objectContaining({
      wechat_app_id: 'wx-app-2',
      wechat_mch_id: 'mch-1',
      channel_daily_limit: 160000
    }))
    expect(toast.success).toHaveBeenCalledWith('保存成功')
  })

  it('shows connection test failure when backend returns success false', async () => {
    const wrapper = await mountEdit()
    mockedApiPost.mockResolvedValueOnce({ data: { success: false, message: '缺少 mch_id 配置' } })

    await exactButtonByText(wrapper, '测试连接').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('缺少 mch_id 配置')
    expect(toast.success).not.toHaveBeenCalledWith('连接测试成功')
  })

  it('validates channel name before saving', async () => {
    const wrapper = await mountEdit()

    await inputByValue(wrapper, '微信主渠道').setValue('   ')
    await exactButtonByText(wrapper, '保存配置').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请输入渠道名称')
    expect(mockedApiPut).not.toHaveBeenCalled()
  })

  it('auto fills callback url, copies config and returns to list', async () => {
    const wrapper = await mountEdit()

    await buttonByText(wrapper, '自动填充回调').trigger('click')
    expect(toast.info).toHaveBeenCalledWith('已自动填充回调地址')
    expect(wrapper.text()).toContain('支付回调地址')

    await copyButtonByLabel(wrapper, '支付回调地址').trigger('click')
    expect(navigator.clipboard.writeText).toHaveBeenCalled()
    expect(toast.success).toHaveBeenCalledWith('已复制')

    await buttonByText(wrapper, '返回列表').trigger('click')
    expect(push).toHaveBeenCalledWith('/system/settings?tab=payments')
  })

  it('uses a native password field for masked payment secrets', async () => {
    const wrapper = await mountEdit()

    const apiKeyInput = inputByValue(wrapper, 'ap****ey')
    expect(apiKeyInput.attributes('type')).toBe('password')
    expect(apiKeyInput.attributes('autocomplete')).toBe('off')
    expect(apiKeyInput.attributes('data-lpignore')).toBe('true')
    expect(apiKeyInput.attributes('data-1p-ignore')).toBe('true')
    expect(apiKeyInput.classes()).not.toContain('text-security-disc')

  })

  it('submits masked secrets unchanged when saving a non-secret edit', async () => {
    const wrapper = await mountEdit()

    expect(wrapper.text()).not.toContain('api-key-original')
    await inputByValue(wrapper, 'wx-app').setValue('wx-app-updated')
    await exactButtonByText(wrapper, '保存配置').trigger('click')
    await flushPromises()

    const firstCall = mockedApiPut.mock.calls[0]
    expect(firstCall).toBeDefined()
    const payload = firstCall![1] as { config: string }
    expect(JSON.parse(payload.config)).toEqual(expect.objectContaining({
      wechat_api_key: 'ap****ey',
      wechat_app_id: 'wx-app-updated'
    }))
    expect(wrapper.text()).not.toContain('api-key-original')
  })

  it('preserves nested masked configuration when saving channel changes', async () => {
    mockDetail({
      ...channelDetail,
      config: JSON.stringify({
        wechat_app_id: 'wx-app',
        wechat_api_key: 'ap****ey',
        credentials: {
          api_key: 'ne****ed',
          access_token: 'to****ed'
        },
        credential_sets: [{
          api_key: 'ar****ey',
          access_token: 'at****en'
        }]
      })
    })
    const wrapper = await mountEdit()

    await inputByValue(wrapper, '微信主渠道').setValue('微信嵌套配置渠道')
    await exactButtonByText(wrapper, '保存配置').trigger('click')
    await flushPromises()

    const firstCall = mockedApiPut.mock.calls[0]
    expect(firstCall).toBeDefined()
    const payload = firstCall![1] as { config: string }
    expect(JSON.parse(payload.config)).toEqual(expect.objectContaining({
      wechat_api_key: 'ap****ey',
      credentials: {
        api_key: 'ne****ed',
        access_token: 'to****ed'
      },
      credential_sets: [{
        api_key: 'ar****ey',
        access_token: 'at****en'
      }]
    }))
    expect(wrapper.text()).not.toContain('api-key-original')
  })

  it('deletes channel after confirmation and returns to list', async () => {
    const wrapper = await mountEdit()

    await exactButtonByText(wrapper, '删除渠道').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确认删除')
    expect(wrapper.text()).toContain('确定要对 微信主渠道 渠道执行删除操作')
    expect(wrapper.text()).toContain('删除后将无法恢复')

    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/payment/channels/pay-1')
    expect(toast.deleted).toHaveBeenCalledWith('微信主渠道已删除')
    expect(push).toHaveBeenCalledWith('/system/settings?tab=payments')
  })

  it('disables channel deletion dialog while request is in flight', async () => {
    let resolveDelete: (value: unknown) => void = () => undefined
    mockedApiDelete.mockImplementationOnce(() => new Promise(resolve => {
      resolveDelete = resolve
    }))
    const wrapper = await mountEdit()

    await exactButtonByText(wrapper, '删除渠道').trigger('click')
    await flushPromises()

    const cancelButton = exactButtonByText(wrapper, '取消')
    const confirmButton = exactButtonByText(wrapper, '确认删除')
    await confirmButton.trigger('click')
    await flushPromises()

    expect(cancelButton.attributes('disabled')).toBeDefined()
    expect(confirmButton.attributes('disabled')).toBeDefined()

    resolveDelete({ data: {} })
    await flushPromises()

    expect(push).toHaveBeenCalledWith('/system/settings?tab=payments')
  })

  it('loads and refreshes wxpay cert status', async () => {
    mockDetail(wxpayDetail)
    const wrapper = await mountEdit()

    expect(mockedApiGet).toHaveBeenCalledWith('/payment/channels/pay-1/certs')
    expect(wrapper.text()).toContain('平台证书状态')
    expect(wrapper.text()).toContain('cert-1')
    expect(wrapper.text()).toContain('有效')

    await buttonByText(wrapper, '刷新证书').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/payment/channels/pay-1/certs/refresh')
    expect(toast.success).toHaveBeenCalledWith('证书刷新已提交，请稍后查看状态')

    await vi.runAllTimersAsync()
    expect(mockedApiGet).toHaveBeenCalledWith('/payment/channels/pay-1/certs')
  })

  it('shows cert refresh error without scheduling reload', async () => {
    mockDetail(wxpayDetail)
    const wrapper = await mountEdit()
    const certLoadCount = mockedApiGet.mock.calls.filter(([url]) => url === '/payment/channels/pay-1/certs').length
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '证书刷新失败' } } })

    await buttonByText(wrapper, '刷新证书').trigger('click')
    await flushPromises()
    await vi.runAllTimersAsync()

    expect(mockedApiPost).toHaveBeenCalledWith('/payment/channels/pay-1/certs/refresh')
    expect(toast.error).toHaveBeenCalledWith('证书刷新失败')
    expect(mockedApiGet.mock.calls.filter(([url]) => url === '/payment/channels/pay-1/certs')).toHaveLength(certLoadCount)
  })

  it('shows load and action errors', async () => {
    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '详情失败' } } })
    const wrapper = await mountEdit()

    expect(toast.error).toHaveBeenCalledWith('详情失败')
    expect(wrapper.text()).toContain('加载中...')
    // Both instances would teleport footers into the same target.
    wrapper.unmount()

    mockDetail()
    const loadedWrapper = await mountEdit()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '测试失败' } } })
    await exactButtonByText(loadedWrapper, '测试连接').trigger('click')
    await flushPromises()
    expect(toast.error).toHaveBeenCalledWith('测试失败')

    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '保存失败' } } })
    await inputByIndex(loadedWrapper, 0).setValue('微信渠道')
    await exactButtonByText(loadedWrapper, '保存配置').trigger('click')
    await flushPromises()
    expect(toast.error).toHaveBeenCalledWith('保存失败')
  })
})
