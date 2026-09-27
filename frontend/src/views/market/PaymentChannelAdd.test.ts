/******************************************************************************
 *  File: frontend/src/views/market/PaymentChannelAdd.test.ts
 *  Description: Frontend module for PaymentChannelAdd test, with helpers and types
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
import PaymentChannelAdd from './PaymentChannelAdd.vue'
import api from '@/lib/axios'

const push = vi.fn()
const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  info: vi.fn(),
  processing: vi.fn()
}

vi.mock('vue-router', () => ({
  useRouter: () => ({ push })
}))

vi.mock('@/lib/axios', () => ({
  default: {
    post: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/switch', () => ({
  Switch: {
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<button type="button" @click="$emit(\'update:modelValue\', !modelValue)"><slot /></button>'
  }
}))

const mockedApiPost = vi.mocked(api.post)

async function mountAdd() {
  const wrapper = mount(PaymentChannelAdd, {
    attachTo: document.body
  })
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

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, text: string) {
  const input = wrapper.findAll('input').find(item => item.attributes('placeholder') === text)
  if (!input) throw new Error(`Input not found: ${text}`)
  return input
}

function textareaByPlaceholder(wrapper: ReturnType<typeof mount>, text: string) {
  const textarea = wrapper.findAll('textarea').find(item => item.attributes('placeholder') === text)
  if (!textarea) throw new Error(`Textarea not found: ${text}`)
  return textarea
}

function channelType(wrapper: ReturnType<typeof mount>, text: string) {
  const item = wrapper.findAll('.cursor-pointer').find(node => node.text().includes(text))
  if (!item) throw new Error(`Channel type not found: ${text}`)
  return item
}

function copyButtonNearPlaceholder(wrapper: ReturnType<typeof mount>, placeholder: string) {
  const input = inputByPlaceholder(wrapper, placeholder)
  const container = wrapper.findAll('div')
    .filter(item => item.text().includes(input.attributes('placeholder') || '') || item.element.contains(input.element))
    .sort((left, right) => left.text().length - right.text().length)[0]
  const button = container?.find('button')
  if (!button) throw new Error(`Copy button not found near: ${placeholder}`)
  return button
}

describe('PaymentChannelAdd', () => {
  beforeEach(() => {
    document.body.innerHTML = '<div id="page-footer-actions"></div>'
    vi.useFakeTimers()
    vi.clearAllMocks()
    Object.defineProperty(window, 'location', {
      value: { origin: 'https://HEXLM.test' },
      writable: true
    })
    Object.assign(navigator, {
      clipboard: {
        writeText: vi.fn()
      }
    })
    mockedApiPost.mockResolvedValue({ data: {} })
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
  })

  it('validates missing channel, name and required config', async () => {
    const wrapper = await mountAdd()

    expect(wrapper.get('[data-testid="payment-channel-add-page"]').classes()).toEqual(expect.arrayContaining(['p-3', 'md:p-4']))
    expect(exactButtonByText(wrapper, '保存渠道').attributes('disabled')).toBeDefined()

    await channelType(wrapper, '微信支付').trigger('click')
    await inputByPlaceholder(wrapper, '如：微信支付-主账户').setValue('')
    await exactButtonByText(wrapper, '保存渠道').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('请输入渠道名称')

    await inputByPlaceholder(wrapper, '如：微信支付-主账户').setValue('微信测试')
    await exactButtonByText(wrapper, '测试连接').trigger('click')
    await vi.runAllTimersAsync()
    expect(toast.warning).toHaveBeenCalledWith('配置不完整，缺少: 应用ID、商户号、API密钥')
  })

  it('restores test action and avoids saving when local validation fails', async () => {
    const wrapper = await mountAdd()

    await channelType(wrapper, '微信支付').trigger('click')
    await inputByPlaceholder(wrapper, '如：微信支付-主账户').setValue('微信测试')

    await exactButtonByText(wrapper, '测试连接').trigger('click')
    await flushPromises()

    expect(toast.processing).toHaveBeenCalledWith('正在验证 微信测试 配置...')
    expect(exactButtonByText(wrapper, '测试连接').attributes('disabled')).toBeDefined()
    expect(mockedApiPost).not.toHaveBeenCalled()

    await vi.runAllTimersAsync()
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('配置不完整，缺少: 应用ID、商户号、API密钥')
    expect(exactButtonByText(wrapper, '测试连接').attributes('disabled')).toBeUndefined()
    expect(mockedApiPost).not.toHaveBeenCalled()
    expect(push).not.toHaveBeenCalled()
  })

  it('selects channel types and renders matching defaults and config sections', async () => {
    const wrapper = await mountAdd()

    await channelType(wrapper, '微信支付').trigger('click')
    expect(inputByPlaceholder(wrapper, '如：微信支付-主账户').element.value).toBe('微信支付')
    expect(wrapper.text()).toContain('手续费率')
    expect(wrapper.text()).toContain('应用ID (AppID)')
    expect(wrapper.text()).toContain('商户号 (MchID)')

    await channelType(wrapper, '支付宝').trigger('click')
    expect(inputByPlaceholder(wrapper, '如：微信支付-主账户').element.value).toBe('支付宝')
    expect(wrapper.text()).toContain('合作者ID (PID)')

    await channelType(wrapper, '云闪付').trigger('click')
    expect(wrapper.text()).toContain('终端号 (TermID)')

    await channelType(wrapper, 'USDT').trigger('click')
    expect(wrapper.text()).toContain('收款钱包地址')
    expect(wrapper.text()).toContain('TRC20 (推荐)')

    await channelType(wrapper, '卡密支付').trigger('click')
    expect(wrapper.text()).toContain('支持的卡密类型')

    await channelType(wrapper, '人工收款').trigger('click')
    expect(wrapper.text()).toContain('联系QQ')
    expect(wrapper.text()).toContain('审批超时时间')
  })

  it('associates visible labels with create controls and groups radio choices semantically', async () => {
    const wrapper = await mountAdd()

    await channelType(wrapper, '微信支付').trigger('click')

    const channelNameLabel = wrapper.get('label[for="payment-channel-name"]')
    expect(channelNameLabel.text()).toContain('渠道名称')
    expect(wrapper.get('#payment-channel-name').attributes('placeholder')).toBe('如：微信支付-主账户')

    const statusGroup = wrapper.get('[data-testid="payment-channel-status-group"]')
    expect(statusGroup.element.tagName).toBe('FIELDSET')
    expect(statusGroup.get('legend').text()).toContain('运行状态')
    expect(statusGroup.findAll('input[type="radio"]')).toHaveLength(2)

    await channelType(wrapper, 'USDT').trigger('click')

    const networkGroup = wrapper.get('[data-testid="payment-channel-usdt-network-group"]')
    expect(networkGroup.element.tagName).toBe('FIELDSET')
    expect(networkGroup.get('legend').text()).toContain('网络类型')
    expect(networkGroup.get('label[for="payment-channel-usdt-network-trc20"]').text()).toContain('TRC20')
    expect(networkGroup.get('#payment-channel-usdt-network-trc20').attributes('value')).toBe('TRC20')
  })

  it('auto fills callback url and copies current callback', async () => {
    const wrapper = await mountAdd()

    await channelType(wrapper, '微信支付').trigger('click')
    await buttonByText(wrapper, '自动填充回调').trigger('click')

    expect(inputByPlaceholder(wrapper, 'https://yourdomain.com/payment/callback/wxpay').element.value).toBe('https://HEXLM.test/payment/callback/wxpay')
    expect(toast.info).toHaveBeenCalledWith('已自动填充回调地址')

    await copyButtonNearPlaceholder(wrapper, 'https://yourdomain.com/payment/callback/wxpay').trigger('click')
    expect(navigator.clipboard.writeText).toHaveBeenCalled()
    expect(toast.success).toHaveBeenCalledWith('已复制')
  })

  it('validates config successfully and saves payment channel', async () => {
    const wrapper = await mountAdd()

    await channelType(wrapper, '微信支付').trigger('click')
    await inputByPlaceholder(wrapper, 'wx1234567890').setValue('wx-app')
    await inputByPlaceholder(wrapper, '1234567890').setValue('mch-1')
    await inputByPlaceholder(wrapper, '32位API密钥').setValue('api-key')
    await exactButtonByText(wrapper, '测试连接').trigger('click')
    await vi.runAllTimersAsync()

    expect(toast.success).toHaveBeenCalledWith('配置校验通过！保存后可在编辑页进行连接测试')

    await inputByPlaceholder(wrapper, '用于区分同类渠道，如：公司A、测试号').setValue('主账号')
    const dailyLimitInput = wrapper.findAll('input').find(input => input.element.value === '0' && input.attributes('min') === '0')
    if (!dailyLimitInput) throw new Error('Daily limit input not found')
    await dailyLimitInput.setValue('120000')
    await wrapper.find('button[aria-label="显示商户私钥"]').trigger('click')
    await textareaByPlaceholder(wrapper, '-----BEGIN PRIVATE KEY-----\n...\n-----END PRIVATE KEY-----').setValue('private-key')
    await exactButtonByText(wrapper, '保存渠道').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('payment/channels', expect.objectContaining({
      name: '微信支付',
      code: 'wechat',
      type: 'online',
      icon: 'wechat',
      status: 'testing',
      remark: '主账号',
      fee_rate: 0.6,
      min_amount: 1,
      max_amount: 50000
    }))
    const firstCall = mockedApiPost.mock.calls[0]
    expect(firstCall).toBeDefined()
    const payload = firstCall![1] as { config: string }
    expect(JSON.parse(payload.config)).toEqual(expect.objectContaining({
      wechat_app_id: 'wx-app',
      wechat_mch_id: 'mch-1',
      wechat_api_key: 'api-key',
      wechat_private_key: 'private-key',
      channel_daily_limit: 120000
    }))
    // Only the picked channel's own keys are stored, never another channel's empty fields.
    expect(Object.keys(JSON.parse(payload.config)).filter(key => !key.startsWith('wechat_') && key !== 'channel_daily_limit')).toEqual([])
    expect(toast.success).toHaveBeenCalledWith('创建成功')
    expect(push).toHaveBeenCalledWith('/system/settings?tab=payments')
  })

  it('uses native password controls and an explicit reveal action for payment secrets', async () => {
    const wrapper = await mountAdd()

    await channelType(wrapper, '微信支付').trigger('click')

    const apiKeyInput = inputByPlaceholder(wrapper, '32位API密钥')
    expect(apiKeyInput.attributes('type')).toBe('password')
    expect(apiKeyInput.attributes('autocomplete')).toBe('off')
    expect(apiKeyInput.attributes('data-lpignore')).toBe('true')
    expect(apiKeyInput.attributes('data-1p-ignore')).toBe('true')
    expect(apiKeyInput.classes()).not.toContain('text-security-disc')

    const privateKey = wrapper.findAll('textarea')[0]!
    expect(wrapper.get('label[for="payment-channel-wechat-private-key"]').text()).toContain('商户私钥')
    expect(privateKey.attributes('id')).toBe('payment-channel-wechat-private-key')
    expect(privateKey.attributes('readonly')).toBeDefined()

    await wrapper.find('button[aria-label="显示 API 密钥"]').trigger('click')
    expect(inputByPlaceholder(wrapper, '32位API密钥').attributes('type')).toBe('text')

    await wrapper.find('button[aria-label="显示商户私钥"]').trigger('click')
    await wrapper.findAll('textarea')[0]!.setValue('private-key-value')
    await wrapper.find('button[aria-label="隐藏商户私钥"]').trigger('click')

    const hiddenPrivateKey = wrapper.findAll('textarea')[0]!
    expect(hiddenPrivateKey.attributes('readonly')).toBeDefined()
    expect(hiddenPrivateKey.element.value).not.toBe('private-key-value')
  })

  it('shows create error and stays on add page when saving fails', async () => {
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '创建渠道失败' } } })
    const wrapper = await mountAdd()

    await channelType(wrapper, '微信支付').trigger('click')
    await exactButtonByText(wrapper, '保存渠道').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('payment/channels', expect.objectContaining({
      name: '微信支付',
      code: 'wechat'
    }))
    expect(toast.error).toHaveBeenCalledWith('创建渠道失败')
    expect(push).not.toHaveBeenCalled()
  })

  it('returns to payment channel list', async () => {
    const wrapper = await mountAdd()

    await buttonByText(wrapper, '返回列表').trigger('click')

    expect(push).toHaveBeenCalledWith('/system/settings?tab=payments')
  })
})
