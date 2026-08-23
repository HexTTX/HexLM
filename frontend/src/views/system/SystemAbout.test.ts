/******************************************************************************
 *  File: frontend/src/views/system/SystemAbout.test.ts
 *  Description: Frontend module for SystemAbout test, with helpers and types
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
import SystemAbout from './SystemAbout.vue'
import api from '@/lib/axios'
import { setListViewport } from '@/test/listViewport'

const toast = {
  success: vi.fn(),
  error: vi.fn()
}

const push = vi.fn()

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

const mockedApiGet = vi.mocked(api.get)

const aboutPayload = {
  system_info: {
    name: 'HexLM',
    version: '3.3.0',
    build_date: '2026-05-18',
    build_number: '20260518.001',
    license: '商业版',
    environment: 'test',
    go_version: 'go1.24',
    platform: 'windows/amd64'
  },
  features: [
    { icon: 'Shield', title: '安全授权', desc: '加密验证与访问控制' },
    { icon: 'Zap', title: '高效验证', desc: '低延迟鉴权链路' }
  ],
  tech_stack: [
    { name: 'Vue', version: '3.5', category: 'Frontend' },
    { name: 'Go', version: '1.24', category: 'Backend' }
  ],
  team_members: [
    { name: 'Hexon', role: 'Owner' }
  ],
  links: [
    { icon: 'FileText', title: '接口文档', url: '/docs/api', desc: '查看 API 文档' },
    { icon: 'Github', title: '代码仓库', url: 'https://example.com/repo', desc: '查看源码' },
    { icon: 'Mail', title: '邮件联系', url: 'mailto:support@example.com', desc: '联系支持' }
  ]
}

async function mountSystemAbout() {
  const wrapper = mount(SystemAbout)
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

describe('SystemAbout', () => {
  let openSpy: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.clearAllMocks()
    document.body.innerHTML = '<div id="app-header-actions"></div>'
    setListViewport(true, 640, 1280)
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    openSpy = vi.fn()
    vi.stubGlobal('open', openSpy)
    mockedApiGet.mockResolvedValue({ data: structuredClone(aboutPayload) })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('loads system about information and renders all sections', async () => {
    const wrapper = await mountSystemAbout()

    expect(wrapper.get('[data-testid="system-about-page"]').classes()).toEqual(expect.arrayContaining(['p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="system-about-hero-content"]').classes()).toEqual(expect.arrayContaining(['p-4', 'md:p-6']))
    expect(wrapper.get('[data-testid="system-about-hero-layout"]').classes()).toEqual(expect.arrayContaining(['flex-col', 'md:flex-row']))
    expect(wrapper.get('[data-testid="system-about-refresh"]').classes()).toEqual(expect.arrayContaining(['hidden', 'md:inline-flex']))
    expect(document.querySelector('#app-header-actions')?.childElementCount).toBe(0)
    expect(wrapper.get('[data-testid="system-about-meta-grid"]').classes()).toEqual(expect.arrayContaining(['grid-cols-2', 'md:flex']))
    expect(wrapper.get('[data-testid="system-about-feature-grid"]').classes()).toEqual(expect.arrayContaining(['grid-cols-2', 'md:grid-cols-4']))
    const featureCards = wrapper.get('[data-testid="system-about-feature-grid"]').findAll('.app-content-panel')
    expect(featureCards).toHaveLength(aboutPayload.features.length)
    expect(wrapper.get('[data-testid="system-about-tech-grid"]').element.parentElement?.parentElement?.parentElement?.classList).toContain('xl:grid-cols-2')
    expect(wrapper.get('[data-testid="system-about-tech-grid"]').classes()).toEqual(expect.arrayContaining(['grid-cols-1', 'sm:grid-cols-2']))
    expect(wrapper.get('[data-testid="system-about-links-grid"]').classes()).toEqual(expect.arrayContaining(['grid-cols-1', 'md:grid-cols-4']))
    expect(mockedApiGet).toHaveBeenCalledWith('system/about')
    expect(wrapper.text()).toContain('HexLM')
    expect(wrapper.text()).toContain('v3.3.0')
    expect(wrapper.text()).toContain('商业版')
    expect(wrapper.text()).toContain('构建日期: 2026-05-18')
    expect(wrapper.text()).toContain('构建号: 20260518.001')
    expect(wrapper.text()).toContain('环境: test')
    expect(wrapper.text()).toContain('平台: windows/amd64')
    expect(wrapper.text()).toContain('安全授权')
    expect(wrapper.text()).toContain('加密验证与访问控制')
    expect(wrapper.text()).toContain('Vue')
    expect(wrapper.text()).toContain('Frontend')
    expect(wrapper.text()).toContain('Hexon')
    expect(wrapper.text()).toContain('Owner')
    expect(wrapper.text()).toContain('接口文档')
    expect(wrapper.text()).toContain('代码仓库')
    expect(wrapper.text()).toContain('邮件联系')
  })

  it('opens external links and routes internal links', async () => {
    const wrapper = await mountSystemAbout()

    await buttonByText(wrapper, '接口文档').trigger('click')
    expect(push).toHaveBeenCalledWith('/docs/api')

    await buttonByText(wrapper, '代码仓库').trigger('click')
    expect(openSpy).toHaveBeenCalledWith('https://example.com/repo', '_blank', 'noopener,noreferrer')

    await buttonByText(wrapper, '邮件联系').trigger('click')
    expect(openSpy).toHaveBeenCalledWith('mailto:support@example.com', '_blank', 'noopener,noreferrer')
  })

  it('refreshes about information successfully', async () => {
    const wrapper = await mountSystemAbout()
    mockedApiGet.mockClear()
    mockedApiGet.mockResolvedValueOnce({
      data: {
        ...structuredClone(aboutPayload),
        system_info: {
          ...aboutPayload.system_info,
          version: '3.3.1',
          build_number: '20260518.002'
        }
      }
    })

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('system/about')
    expect(wrapper.text()).toContain('v3.3.1')
    expect(wrapper.text()).toContain('构建号: 20260518.002')
    expect(toast.success).toHaveBeenCalledWith('系统信息已刷新')
  })

  it('moves refresh to the top bar as an icon button on compact desktop', async () => {
    setListViewport(true, 640, 990)
    const wrapper = await mountSystemAbout()
    mockedApiGet.mockClear()

    expect(wrapper.find('[data-testid="system-about-refresh"]').exists()).toBe(false)

    const headerRefresh = document.querySelector<HTMLButtonElement>('[data-testid="system-about-header-refresh"]')
    expect(headerRefresh).not.toBeNull()
    expect(headerRefresh?.getAttribute('aria-label')).toBe('刷新系统信息')
    expect(headerRefresh?.classList.contains('h-9')).toBe(true)
    expect(headerRefresh?.classList.contains('w-9')).toBe(true)
    expect(headerRefresh?.classList.contains('hover:bg-accent')).toBe(true)
    expect(headerRefresh?.classList.contains('border')).toBe(false)

    headerRefresh?.click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('system/about')
    expect(toast.success).toHaveBeenCalledWith('系统信息已刷新')
  })

  it('keeps cached content and shows stale alert when refresh fails', async () => {
    const wrapper = await mountSystemAbout()
    mockedApiGet.mockRejectedValueOnce(new Error('network error'))

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('v3.3.0')
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的系统信息')
    expect(wrapper.text()).toContain('系统信息加载失败，请确认后端服务可用')
    expect(toast.error).toHaveBeenCalledWith('系统信息加载失败，请确认后端服务可用')
  })

  it('recovers stale about information from alert retry', async () => {
    const wrapper = await mountSystemAbout()
    mockedApiGet.mockRejectedValueOnce(new Error('network error'))

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的系统信息')

    mockedApiGet.mockResolvedValueOnce({
      data: {
        ...structuredClone(aboutPayload),
        system_info: {
          ...aboutPayload.system_info,
          version: '3.3.2',
          build_number: '20260518.003'
        }
      }
    })

    await buttonByText(wrapper, '重试').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).toContain('v3.3.2')
    expect(wrapper.text()).toContain('构建号: 20260518.003')
    expect(wrapper.text()).not.toContain('当前显示的是上次成功加载的系统信息')
    expect(wrapper.text()).not.toContain('系统信息加载失败，请确认后端服务可用')
    expect(toast.success).toHaveBeenCalledWith('系统信息已刷新')
  })

  it('shows full error state when initial load fails', async () => {
    mockedApiGet.mockRejectedValueOnce(new Error('network error'))

    const wrapper = await mountSystemAbout()

    expect(wrapper.text()).toContain('系统信息暂时不可用')
    expect(wrapper.text()).toContain('系统信息加载失败，请确认后端服务可用')
    expect(wrapper.text()).toContain('重新加载')

    mockedApiGet.mockResolvedValueOnce({ data: structuredClone(aboutPayload) })
    await buttonByText(wrapper, '重新加载').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('v3.3.0')
  })

  it('renders empty states when optional sections are empty', async () => {
    mockedApiGet.mockResolvedValueOnce({
      data: {
        system_info: aboutPayload.system_info,
        features: [],
        tech_stack: [],
        team_members: [],
        links: []
      }
    })

    const wrapper = await mountSystemAbout()

    expect(wrapper.text()).toContain('暂无核心特性说明')
    expect(wrapper.text()).toContain('暂无技术栈说明')
    expect(wrapper.text()).toContain('暂无团队信息')
    expect(wrapper.text()).toContain('暂无相关链接')
  })
})
