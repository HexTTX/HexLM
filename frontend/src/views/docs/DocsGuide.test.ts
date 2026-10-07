/******************************************************************************
 *  File: frontend/src/views/docs/DocsGuide.test.ts
 *  Description: Frontend module for DocsGuide test, with helpers and types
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
import { nextTick, reactive } from 'vue'
import DocsGuide from './DocsGuide.vue'
import api from '@/lib/axios'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  deleted: vi.fn()
}
const writeText = vi.fn()
const route = reactive<{ query: Record<string, string> }>({ query: {} })
const replace = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ replace })
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/tabs', () => ({
  Tabs: { name: 'Tabs', props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot /></div>' },
  TabsContent: { props: ['value'], template: '<div><slot /></div>' },
  TabsList: { template: '<div><slot /></div>' },
  TabsTrigger: { props: ['value'], template: '<button type="button"><slot /></button>' }
}))

const mockedDocsGet = vi.mocked(api.get)

const guidePayload = {
  steps: [
    { id: 1, title: '创建应用', desc: '在后台创建应用并复制 AppID', icon: 'app' },
    { id: 2, title: '集成 SDK', desc: '按语言选择 SDK 并配置密钥', icon: 'sdk' }
  ],
  code_examples: [
    { id: 'csharp', language: 'C#', title: 'C# 接入示例', code: 'client.Verify("token");' },
    { id: 'python', language: 'Python', title: 'Python 接入示例', code: 'client.verify("token")' }
  ],
  faqs: [
    { question: '如何处理验签失败？', answer: '请检查时间戳、nonce 和签名密钥。' }
  ]
}

function mockGuideResponse(data = guidePayload) {
  mockedDocsGet.mockResolvedValue({ data: structuredClone(data) })
}

async function mountDocsGuide() {
  const wrapper = mount(DocsGuide)
  await flushPromises()
  await flushPromises()
  return wrapper
}

function activeExampleTab(wrapper: ReturnType<typeof mount>) {
  return wrapper.findComponent({ name: 'Tabs' }).props('modelValue')
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) {
    const teleportedButton = Array.from(document.querySelectorAll<HTMLButtonElement>('#page-header-actions button'))
      .find(item => item.textContent?.includes(text))
    if (teleportedButton) {
      return new DOMWrapper(teleportedButton)
    }
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

describe('DocsGuide', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    document.body.innerHTML = '<div id="page-header-actions"></div>'
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText }
    })
    route.query = {}
    mockGuideResponse()
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads guide docs and renders steps code examples and faqs', async () => {
    const wrapper = await mountDocsGuide()

    expect(mockedDocsGet).toHaveBeenCalledWith('/docs/guide')
    expect(wrapper.text()).toContain('接入步骤')
    expect(wrapper.text()).toContain('创建应用')
    expect(wrapper.text()).toContain('在后台创建应用并复制 AppID')
    expect(wrapper.text()).toContain('集成 SDK')
    expect(wrapper.text()).toContain('代码示例')
    expect(wrapper.text()).toContain('C#')
    expect(wrapper.text()).toContain('C# 接入示例')
    expect(wrapper.text()).toContain('client.Verify("token");')
    expect(wrapper.text()).toContain('常见问题')
    expect(wrapper.text()).toContain('Q: 如何处理验签失败？')
    expect(wrapper.text()).toContain('A: 请检查时间戳、nonce 和签名密钥。')
  })

  it('compensates the guide content for a non-overlay scrollbar', async () => {
    const wrapper = await mountDocsGuide()
    const page = wrapper.get('[data-testid="docs-guide-page"]').element

    Object.defineProperties(page, {
      offsetWidth: { configurable: true, value: 1200 },
      clientWidth: { configurable: true, value: 1194 }
    })
    window.dispatchEvent(new Event('resize'))
    await nextTick()

    expect(wrapper.get('[data-testid="docs-guide-content"]').attributes('style')).toContain('margin-right: -6px')
  })

  it('opens the code example named by the lang query', async () => {
    route.query = { lang: 'python' }

    const wrapper = await mountDocsGuide()

    expect(activeExampleTab(wrapper)).toBe('python')
    expect(replace).not.toHaveBeenCalled()
  })

  it('falls back to the first code example for an unknown lang query', async () => {
    route.query = { lang: 'rust' }

    const wrapper = await mountDocsGuide()

    expect(activeExampleTab(wrapper)).toBe('csharp')
  })

  it('writes the selected code example into the lang query', async () => {
    route.query = { lang: 'csharp' }
    const wrapper = await mountDocsGuide()

    wrapper.findComponent({ name: 'Tabs' }).vm.$emit('update:modelValue', 'python')
    await nextTick()

    expect(replace).toHaveBeenCalledWith({ query: { lang: 'python' } })
    expect(activeExampleTab(wrapper)).toBe('python')
  })

  it('switches the code example when the lang query changes externally', async () => {
    const wrapper = await mountDocsGuide()
    expect(activeExampleTab(wrapper)).toBe('csharp')

    route.query = { lang: 'python' }
    await nextTick()

    expect(activeExampleTab(wrapper)).toBe('python')
  })

  it('copies code example and shows success toast', async () => {
    const wrapper = await mountDocsGuide()

    await buttonByText(wrapper, '复制代码').trigger('click')

    expect(writeText).toHaveBeenCalledWith('client.Verify("token");')
    expect(toast.success).toHaveBeenCalledWith('代码已复制')
  })

  it('refreshes guide docs and reports success', async () => {
    const wrapper = await mountDocsGuide()
    mockedDocsGet.mockClear()
    toast.success.mockClear()

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(mockedDocsGet).toHaveBeenCalledWith('/docs/guide')
    expect(toast.success).toHaveBeenCalledWith('使用指南已刷新')
  })

  it('renders empty states when guide sections are empty', async () => {
    mockGuideResponse({
      steps: [],
      code_examples: [],
      faqs: []
    })

    const wrapper = await mountDocsGuide()

    expect(wrapper.text()).toContain('暂无接入步骤')
    expect(wrapper.text()).toContain('暂无代码示例')
    expect(wrapper.text()).toContain('暂无常见问题')
  })

  it('shows initial load error and retries successfully', async () => {
    mockedDocsGet
      .mockRejectedValueOnce(new Error('network error'))
      .mockResolvedValueOnce({ data: structuredClone(guidePayload) })

    const wrapper = await mountDocsGuide()

    expect(wrapper.text()).toContain('使用指南暂时不可用')
    expect(wrapper.text()).toContain('使用指南加载失败，请确认后端服务可用')

    await buttonByText(wrapper, '重新加载').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('创建应用')
    expect(wrapper.text()).toContain('代码示例')
  })

  it('reports refresh failure after guide content has been loaded', async () => {
    const wrapper = await mountDocsGuide()
    mockedDocsGet.mockRejectedValueOnce(new Error('refresh failed'))

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('使用指南加载失败，请确认后端服务可用')
    expect(wrapper.text()).toContain('创建应用')
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的使用指南')
    expect(wrapper.text()).toContain('使用指南加载失败，请确认后端服务可用')
    expect(wrapper.text()).not.toContain('使用指南暂时不可用')
  })

  it('recovers stale guide docs from alert retry', async () => {
    const wrapper = await mountDocsGuide()
    mockedDocsGet.mockRejectedValueOnce(new Error('refresh failed'))

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的使用指南')

    mockedDocsGet.mockResolvedValueOnce({
      data: {
        steps: [{ id: 1, title: '更新后的接入步骤', desc: '重新加载成功', icon: 'app' }],
        code_examples: [{ id: 'go', language: 'Go', title: 'Go 接入示例', code: 'client.Verify(token)' }],
        faqs: [{ question: '如何重试？', answer: '点击重试按钮。' }]
      }
    })

    await buttonByText(wrapper, '重试').trigger('click')
    await flushPromises()

    expect(mockedDocsGet).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).toContain('更新后的接入步骤')
    expect(wrapper.text()).toContain('Go 接入示例')
    expect(wrapper.text()).not.toContain('当前显示的是上次成功加载的使用指南')
    expect(wrapper.text()).not.toContain('使用指南加载失败，请确认后端服务可用')
    expect(toast.success).toHaveBeenCalledWith('使用指南已刷新')
  })
})
