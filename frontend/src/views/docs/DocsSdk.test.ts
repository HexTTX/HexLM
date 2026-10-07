/******************************************************************************
 *  File: frontend/src/views/docs/DocsSdk.test.ts
 *  Description: Frontend module for DocsSdk test, with helpers and types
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
import DocsSdk from './DocsSdk.vue'
import api from '@/lib/axios'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  deleted: vi.fn()
}
const push = vi.fn()
const writeText = vi.fn()
const open = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push })
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

const mockedDocsGet = vi.mocked(api.get)

const sdkPayload = {
  sdk_list: [
    {
      id: 'csharp',
      name: 'C# SDK',
      language: 'CSharp',
      icon: 'Hash',
      version: '1.2.0',
      size: '128KB',
      updated: '2026-05-18',
      features: ['授权验证', '卡密激活'],
      download_url: 'https://example.test/csharp.zip',
      github_url: 'https://github.com/example/csharp',
      doc_url: '/docs/guide?lang=csharp',
      color: 'text-blue-500',
      bg: 'bg-blue-500/10'
    },
    {
      id: 'python',
      name: 'Python SDK',
      language: 'Python',
      icon: 'Braces',
      version: '1.1.0',
      size: '',
      updated: '2026-05-10',
      features: ['云端存储'],
      download_url: '',
      github_url: '',
      doc_url: '',
      color: 'text-emerald-500',
      bg: 'bg-emerald-500/10'
    }
  ],
  install_commands: [
    { language: 'CSharp', command: 'dotnet add package HexLM' },
    { language: 'Python', command: 'pip install HexLM' }
  ],
  changelog: [
    {
      tag: 'NEW',
      sdk: 'C# SDK',
      version: 'v1.2.0',
      desc: '新增云存储 helper',
      date: '2026-05-18'
    }
  ]
}

function mockSdkResponse(data = sdkPayload) {
  mockedDocsGet.mockResolvedValue({ data: structuredClone(data) })
}

async function mountDocsSdk() {
  const wrapper = mount(DocsSdk)
  await flushPromises()
  await flushPromises()
  return wrapper
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

function sdkCard(wrapper: ReturnType<typeof mount>, sdkName: string) {
  const card = wrapper.findAll('.shadow-none').find(item => item.text().includes(sdkName))
  if (!card) {
    throw new Error(`SDK card not found: ${sdkName}`)
  }
  return card
}

function iconButtonIn(wrapper: ReturnType<typeof mount>, text: string, index: number) {
  const buttons = sdkCard(wrapper, text).findAll('button').filter(item => item.text().trim() === '')
  const button = buttons[index]
  if (!button) {
    throw new Error(`Icon button not found in ${text}: ${index}`)
  }
  return button
}

function copyButtonForCommand(wrapper: ReturnType<typeof mount>, command: string) {
  const pre = wrapper.findAll('pre').find(item => item.text().includes(command))
  const button = pre?.element.parentElement?.querySelector('button')
  if (!button) {
    throw new Error(`Copy button not found for command: ${command}`)
  }
  return button
}

describe('DocsSdk', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText }
    })
    vi.stubGlobal('open', open)
    mockSdkResponse()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('loads sdk docs and renders sdk list install commands and changelog', async () => {
    const wrapper = await mountDocsSdk()

    expect(mockedDocsGet).toHaveBeenCalledWith('/docs/sdk')
    expect(wrapper.text()).toContain('多语言 SDK 支持')
    expect(wrapper.text()).toContain('2 个 SDK')
    expect(wrapper.text()).toContain('C# SDK')
    expect(wrapper.text()).toContain('CSharp')
    expect(wrapper.text()).toContain('v1.2.0')
    expect(wrapper.text()).toContain('授权验证')
    expect(wrapper.text()).toContain('卡密激活')
    expect(wrapper.text()).toContain('大小: 128KB')
    expect(wrapper.text()).toContain('更新: 2026-05-18')
    expect(wrapper.text()).toContain('Python SDK')
    expect(wrapper.text()).toContain('下载暂未开放')
    expect(wrapper.text()).toContain('快速安装')
    expect(wrapper.text()).toContain('dotnet add package HexLM')
    expect(wrapper.text()).toContain('最近更新')
    expect(wrapper.text()).toContain('新增云存储 helper')
  })

  it('adapts sdk docs layout for mobile without widening the page', async () => {
    const wrapper = await mountDocsSdk()

    expect(wrapper.get('[data-testid="docs-sdk-page"]').classes()).toEqual(expect.arrayContaining([
      'p-3',
      'md:p-4'
    ]))
    expect(wrapper.get('[data-testid="docs-sdk-page"]').classes()).not.toContain('max-sm:pt-14')
    expect(wrapper.get('[data-testid="docs-sdk-content"]').classes()).toEqual(expect.arrayContaining([
      'space-y-3',
      'md:space-y-4'
    ]))
    expect(wrapper.get('[data-testid="docs-sdk-summary-row"]').classes()).toEqual(expect.arrayContaining([
      'gap-3',
      'sm:items-start'
    ]))
    expect(wrapper.get('[data-testid="docs-sdk-summary-heading"]').classes()).toEqual(expect.arrayContaining([
      'flex-wrap',
      'min-w-0'
    ]))
    expect(wrapper.get('[data-testid="docs-sdk-summary-row"]').element.closest('.app-content-panel')).not.toBeNull()
    expect(wrapper.get('[data-testid="docs-sdk-refresh-button"]').classes()).toEqual(expect.arrayContaining([
      'w-8',
      'px-0',
      'sm:w-auto',
      'sm:px-3'
    ]))
    expect(wrapper.get('[data-testid="docs-sdk-refresh-label"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'sm:inline'
    ]))

    expect(wrapper.get('[data-testid="docs-sdk-list-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-1',
      'md:grid-cols-2'
    ]))
    const csharpCard = sdkCard(wrapper, 'C# SDK')
    expect(csharpCard.get('[data-testid="docs-sdk-card-header"]').classes()).toEqual(expect.arrayContaining([
      'gap-3',
      'min-w-0'
    ]))
    expect(csharpCard.get('[data-testid="docs-sdk-card-title"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0'
    ]))
    expect(csharpCard.get('[data-testid="docs-sdk-card-actions"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0'
    ]))

    const installRow = wrapper.get('[data-testid="docs-sdk-install-row-CSharp"]')
    expect(installRow.classes()).toEqual(expect.arrayContaining(['min-w-0']))
    expect(installRow.get('pre').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'overflow-x-auto'
    ]))

    expect(wrapper.get('[data-testid="docs-sdk-changelog-item"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'sm:flex-row'
    ]))
    expect(wrapper.get('[data-testid="docs-sdk-changelog-meta"]').classes()).toEqual(expect.arrayContaining([
      'justify-between',
      'sm:contents'
    ]))
  })

  it('hides the size when the sdk file is not on this server', async () => {
    const wrapper = await mountDocsSdk()

    expect(sdkCard(wrapper, 'C# SDK').text()).toContain('大小: 128KB')
    expect(sdkCard(wrapper, 'Python SDK').text()).not.toContain('大小')
  })

  it('downloads sdk opens docs and copies install command', async () => {
    const wrapper = await mountDocsSdk()

    await buttonByText(wrapper, '下载 SDK').trigger('click')
    expect(open).toHaveBeenCalledWith('https://example.test/csharp.zip', '_blank', 'noopener,noreferrer')

    await iconButtonIn(wrapper, 'C# SDK', 0).trigger('click')
    expect(push).toHaveBeenCalledWith('/docs/guide?lang=csharp')

    copyButtonForCommand(wrapper, 'dotnet add package HexLM').click()
    expect(writeText).toHaveBeenCalledWith('dotnet add package HexLM')
    expect(toast.success).toHaveBeenCalledWith('已复制')
  })

  it('disables unavailable download and uses fallback doc route', async () => {
    const wrapper = await mountDocsSdk()
    const python = sdkCard(wrapper, 'Python SDK')

    const downloadButton = python.findAll('button').find(item => item.text().includes('下载 SDK'))
    expect(downloadButton?.attributes('disabled')).toBeDefined()

    await iconButtonIn(wrapper, 'Python SDK', 0).trigger('click')
    expect(push).toHaveBeenCalledWith('/docs/guide?lang=python')
  })

  it('refreshes sdk docs and reports success', async () => {
    const wrapper = await mountDocsSdk()
    mockedDocsGet.mockClear()
    toast.success.mockClear()

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(mockedDocsGet).toHaveBeenCalledWith('/docs/sdk')
    expect(toast.success).toHaveBeenCalledWith('SDK 文档已刷新')
  })

  it('renders empty states when sdk sections are empty', async () => {
    mockSdkResponse({
      sdk_list: [],
      install_commands: [],
      changelog: []
    })

    const wrapper = await mountDocsSdk()

    expect(wrapper.text()).toContain('0 个 SDK')
    expect(wrapper.text()).toContain('暂无可用 SDK')
    expect(wrapper.text()).toContain('暂无安装命令')
    expect(wrapper.text()).toContain('暂无更新记录')
  })

  it('shows initial load error and retries successfully', async () => {
    mockedDocsGet
      .mockRejectedValueOnce(new Error('network error'))
      .mockResolvedValueOnce({ data: structuredClone(sdkPayload) })

    const wrapper = await mountDocsSdk()

    expect(wrapper.text()).toContain('SDK 文档暂时不可用')
    expect(wrapper.text()).toContain('SDK 文档加载失败，请确认后端服务可用')

    await buttonByText(wrapper, '重新加载').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('多语言 SDK 支持')
    expect(wrapper.text()).toContain('C# SDK')
  })

  it('reports refresh failure after sdk content has been loaded', async () => {
    const wrapper = await mountDocsSdk()
    mockedDocsGet.mockRejectedValueOnce(new Error('refresh failed'))

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('SDK 文档加载失败，请确认后端服务可用')
    expect(wrapper.text()).toContain('C# SDK')
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的 SDK 文档')
    expect(wrapper.text()).toContain('SDK 文档加载失败，请确认后端服务可用')
    expect(wrapper.text()).not.toContain('SDK 文档暂时不可用')
  })

  it('recovers stale sdk docs from alert retry', async () => {
    const wrapper = await mountDocsSdk()
    mockedDocsGet.mockRejectedValueOnce(new Error('refresh failed'))

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的 SDK 文档')

    mockedDocsGet.mockResolvedValueOnce({
      data: {
        sdk_list: [{
          id: 'go',
          name: 'Go SDK',
          language: 'Go',
          icon: 'Code2',
          version: '1.3.0',
          size: '88KB',
          updated: '2026-05-22',
          features: ['心跳守护'],
          download_url: '',
          github_url: '',
          doc_url: '/docs/guide?lang=go',
          color: 'text-cyan-500',
          bg: 'bg-cyan-500/10'
        }],
        install_commands: [{ language: 'Go', command: 'go get HexLM/sdk' }],
        changelog: [{ tag: 'NEW', sdk: 'Go SDK', version: 'v1.3.0', desc: '新增心跳 helper', date: '2026-05-22' }]
      }
    })

    await buttonByText(wrapper, '重试').trigger('click')
    await flushPromises()

    expect(mockedDocsGet).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).toContain('Go SDK')
    expect(wrapper.text()).toContain('go get HexLM/sdk')
    expect(wrapper.text()).not.toContain('当前显示的是上次成功加载的 SDK 文档')
    expect(wrapper.text()).not.toContain('SDK 文档加载失败，请确认后端服务可用')
    expect(toast.success).toHaveBeenCalledWith('SDK 文档已刷新')
  })
})
