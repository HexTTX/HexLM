/******************************************************************************
 *  File: frontend/src/views/system/SystemChangelog.test.ts
 *  Description: Frontend module for SystemChangelog test, with helpers and types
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
import SystemChangelog from './SystemChangelog.vue'
import api from '@/lib/axios'
import { setListViewport } from '@/test/listViewport'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  deleted: vi.fn()
}

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    delete: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { props: ['modelValue'], emits: ['update:modelValue'], template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>' },
  SelectContent: { template: '<slot />' },
  SelectItem: { props: ['value'], template: '<option :value="value"><slot /></option>' },
  SelectTrigger: { template: '<div><slot /></div>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiDelete = vi.mocked(api.delete)

const pageOneLogs = [
  {
    id: 1,
    version: '3.3.0',
    date: '2026-05-18',
    tag: 'latest',
    changes: [
      { type: 'feature', desc: '新增密码重置通知配置' },
      { type: 'fix', desc: '修复刷新状态' },
      { type: 'improve', desc: '优化构建输出' }
    ]
  },
  {
    id: 2,
    version: '3.2.0',
    date: '2026-05-06',
    tag: 'stable',
    changes: [
      { type: 'security', desc: '强化认证链路' }
    ]
  }
]

const duplicateLatestLogs = [
  {
    id: 1,
    version: '3.4.5',
    date: '2026-05-28',
    tag: 'latest',
    changes: [
      { type: 'feature', desc: '发布 3.4.5' }
    ]
  },
  {
    id: 2,
    version: '3.4.4',
    date: '2026-05-27',
    tag: 'latest',
    changes: [
      { type: 'fix', desc: '发布 3.4.4' }
    ]
  }
]

const olderLogs = Array.from({ length: 10 }, (_, index) => ({
  id: 10 + index,
  version: `3.1.${index}`,
  date: '2026-04-01',
  tag: null,
  changes: [
    { type: 'feature', desc: `历史更新 ${index}` }
  ]
}))

const pageOneWithMore = [
  ...pageOneLogs,
  ...Array.from({ length: 8 }, (_, index) => ({
    id: 100 + index,
    version: `3.2.${index + 1}`,
    date: '2026-05-01',
    tag: null,
    changes: [
      { type: 'feature', desc: `分页占位 ${index}` }
    ]
  }))
]

const fullChangelogStats = {
  total: 12,
  feature: 11,
  fix: 1,
  improve: 1
}

function mockChangelogResponses(debug = false) {
  mockedApiGet.mockImplementation((url: string, config?: { params?: { page?: number } }) => {
    if (url === 'system/changelog') {
      const page = config?.params?.page ?? 1
      return Promise.resolve({
        data: {
          items: page === 1 ? structuredClone(pageOneLogs) : structuredClone(olderLogs),
          total: fullChangelogStats.total,
          stats: structuredClone(fullChangelogStats)
        }
      })
    }
    if (url === 'system/debug-mode') {
      return Promise.resolve({ data: { debug } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

async function mountSystemChangelog() {
  const wrapper = mount(SystemChangelog, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function buttonByText(text: string) {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

function exactButtonByText(text: string) {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.trim() === text)
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, placeholder: string) {
  const input = wrapper.findAll('input').find(item => item.attributes('placeholder') === placeholder)
  if (!input) {
    throw new Error(`Input not found: ${placeholder}`)
  }
  return input
}

function changeDescriptionInput(wrapper: ReturnType<typeof mount>, index = 0) {
  const input = wrapper.findAll('input.change-input')[index]
  if (!input) {
    throw new Error(`Change input not found: ${index}`)
  }
  return input
}

describe('SystemChangelog', () => {
  beforeEach(() => {
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-header-actions"></div><div id="page-footer-actions"></div>'
    setListViewport(true, 640, 1280)
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockChangelogResponses()
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    vi.unstubAllEnvs()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads changelog list stats and renders expanded version details', async () => {
    const wrapper = await mountSystemChangelog()

    expect(wrapper.get('[data-testid="system-changelog-page"]').classes()).toEqual(expect.arrayContaining(['p-3', 'md:p-4']))
    const refreshButton = document.body.querySelector('[data-testid="system-changelog-refresh"]') as HTMLElement | null
    expect(refreshButton).not.toBeNull()
    expect(refreshButton?.className).toContain('hidden')
    expect(refreshButton?.className).toContain('xl:inline-flex')
    expect(mockedApiGet).toHaveBeenCalledWith('system/changelog', { params: { page: 1 } })

    const headerActions = document.querySelector('#page-header-actions')
    expect(Array.from(headerActions?.querySelectorAll('button') ?? []).map(button => button.textContent?.trim())).toEqual(['发布日志', '刷新'])
    const footerActions = document.querySelector('#page-footer-actions')
    expect(Array.from(footerActions?.querySelectorAll('button') ?? [])).toHaveLength(0)
    expect(wrapper.text()).toContain('版本总数')
    expect(wrapper.text()).toContain('新功能')
    expect(wrapper.text()).toContain('问题修复')
    expect(wrapper.text()).toContain('性能优化')
    expect(wrapper.get('[data-testid="changelog-stat-total"] p').text()).toBe('12')
    expect(wrapper.get('[data-testid="changelog-stat-feature"] p').text()).toBe('11')
    expect(wrapper.get('[data-testid="changelog-stat-fix"] p').text()).toBe('1')
    expect(wrapper.get('[data-testid="changelog-stat-improve"] p').text()).toBe('1')
    expect(wrapper.text()).toContain('v3.3.0')
    expect(wrapper.text()).toContain('最新')
    expect(wrapper.text()).toContain('v3.2.0')
    expect(wrapper.text()).toContain('稳定')
    expect(wrapper.text()).toContain('新增密码重置通知配置')
    expect(wrapper.text()).toContain('修复刷新状态')
    expect(wrapper.text()).toContain('优化构建输出')
    expect(wrapper.text()).not.toContain('强化认证链路')
    expect(wrapper.get('[data-testid="changelog-stat-total"]').classes()).toEqual(expect.arrayContaining(['p-2.5', 'md:p-3']))
    expect(wrapper.get('[data-testid="changelog-version-card-3.3.0"]').classes()).toContain('overflow-hidden')
    expect(wrapper.get('[data-testid="changelog-version-card-3.3.0"]').classes()).toContain('md:hover:scale-[1.01]')
    expect(wrapper.get('[data-testid="changelog-version-toggle-3.3.0"]').classes()).toEqual(expect.arrayContaining(['flex-col', 'md:flex-row']))
    expect(wrapper.get('[data-testid="changelog-version-primary-3.3.0"]').classes()).toEqual(expect.arrayContaining(['w-full', 'md:w-auto']))
    expect(wrapper.get('[data-testid="changelog-version-primary-3.3.0"]').text()).toContain('v3.3.0最新')
    expect(wrapper.get('[data-testid="changelog-version-meta-3.3.0"]').classes()).toEqual(expect.arrayContaining(['w-full', 'md:w-auto']))
    expect(wrapper.get('[data-testid="changelog-version-badges-3.3.0"]').classes()).toEqual(expect.arrayContaining(['order-3', 'md:order-none']))
    expect(wrapper.get('[data-testid="changelog-change-3.3.0-0"]').classes()).toEqual(expect.arrayContaining(['flex-col', 'md:grid', 'md:grid-cols-[80px_minmax(0,1fr)]']))
    expect(wrapper.get('[data-testid="changelog-version-3.3.0"]').classes()).toContain('collapse-panel-transition')
    expect(wrapper.get('[data-testid="changelog-version-3.3.0"]').classes()).toContain('collapse-panel-fade')

    await buttonByText('v3.2.0').click()
    await flushPromises()
    expect(wrapper.find('[data-testid="changelog-version-3.3.0"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="changelog-version-3.2.0"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('强化认证链路')
  })

  it('uses the theme content surface for every changelog statistic card', async () => {
    const wrapper = await mountSystemChangelog()
    const statisticLabels = ['版本总数', '新功能', '问题修复', '性能优化']

    for (const label of statisticLabels) {
      const labelElement = wrapper.findAll('p').find(element => element.text() === label)
      expect(labelElement).toBeDefined()

      const statisticCard = labelElement?.element.parentElement?.parentElement
      expect(statisticCard).not.toBeNull()
      expect(statisticCard?.classList).toContain('app-content-panel')
    }
  })

  it('keeps compact desktop publishing in the footer and moves refresh before the theme controls', async () => {
    setListViewport(true, 640, 990)

    await mountSystemChangelog()

    const headerActions = document.querySelector('#page-header-actions')
    expect(Array.from(headerActions?.querySelectorAll('button') ?? [])).toHaveLength(0)

    const headerRefresh = document.querySelector<HTMLButtonElement>('[data-testid="system-changelog-header-refresh"]')
    expect(headerRefresh).not.toBeNull()
    expect(headerRefresh?.getAttribute('aria-label')).toBe('刷新更新日志')

    const footerActions = document.querySelector('#page-footer-actions')
    expect(Array.from(footerActions?.querySelectorAll('button') ?? []).map(button => button.textContent?.trim())).toEqual(['发布日志'])
    expect(footerActions?.firstElementChild?.className).toContain('justify-start')
  })

  it('shows only the first latest changelog as latest', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'system/changelog') {
        return Promise.resolve({ data: { items: structuredClone(duplicateLatestLogs) } })
      }
      if (url === 'system/debug-mode') {
        return Promise.resolve({ data: { debug: false } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountSystemChangelog()

    const text = wrapper.text()
    expect(text).toContain('v3.4.5')
    expect(text).toContain('v3.4.4')
    expect(text.match(/最新/g)).toHaveLength(1)
    expect(text).toContain('稳定')
  })

  it('refreshes and loads older versions', async () => {
    const allLoadedStats = {
      total: 20,
      feature: 19,
      fix: 1,
      improve: 1
    }
    mockedApiGet.mockImplementation((url: string, config?: { params?: { page?: number } }) => {
      if (url === 'system/changelog') {
        const page = config?.params?.page ?? 1
        return Promise.resolve({
          data: {
            items: page === 1 ? structuredClone(pageOneWithMore) : structuredClone(olderLogs),
            stats: structuredClone(allLoadedStats)
          }
        })
      }
      if (url === 'system/debug-mode') {
        return Promise.resolve({ data: { debug: false } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountSystemChangelog()
    expect(wrapper.get('[data-testid="changelog-stat-total"] p').text()).toBe('20')
    expect(wrapper.get('[data-testid="changelog-stat-feature"] p').text()).toBe('19')
    mockedApiGet.mockClear()

    buttonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('system/changelog', { params: { page: 1 } })
    expect(toast.success).toHaveBeenCalledWith('更新日志已刷新')

    buttonByText('加载更早版本').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('system/changelog', { params: { page: 2 } })
    expect(document.body.textContent).toContain('v3.1.0')
    expect(document.body.textContent).toContain('v3.1.9')
    expect(wrapper.get('[data-testid="changelog-stat-total"] p').text()).toBe('20')
    expect(wrapper.get('[data-testid="changelog-stat-feature"] p').text()).toBe('19')
  })

  it('shows full error state and stale data on refresh failure', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'system/changelog') {
        return Promise.reject(new Error('network error'))
      }
      if (url === 'system/debug-mode') {
        return Promise.resolve({ data: { debug: false } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountSystemChangelog()

    expect(wrapper.text()).toContain('更新日志暂时不可用')
    expect(wrapper.text()).toContain('更新日志加载失败，请确认后端服务可用')
    expect(wrapper.text()).toContain('重新加载')

    mockChangelogResponses()
    await wrapper.findAll('button').find(button => button.text().includes('重新加载'))?.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('v3.3.0')

    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'system/changelog') {
        return Promise.reject(new Error('refresh failed'))
      }
      if (url === 'system/debug-mode') {
        return Promise.resolve({ data: { debug: false } })
      }
      return Promise.resolve({ data: {} })
    })

    buttonByText('刷新').click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的数据')
    expect(wrapper.text()).toContain('更新日志加载失败，请确认后端服务可用')
    expect(wrapper.text()).toContain('v3.3.0')
    expect(toast.error).toHaveBeenCalledWith('更新日志加载失败，请确认后端服务可用')
  })

  it('shows empty state when endpoint returns no changelog items', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'system/changelog') {
        return Promise.resolve({ data: { items: [] } })
      }
      if (url === 'system/debug-mode') {
        return Promise.resolve({ data: { debug: false } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountSystemChangelog()

    expect(wrapper.text()).toContain('暂无更新日志')
    expect(wrapper.text()).toContain('0')
  })

  it('publishes changelog in debug mode and reloads list', async () => {
    mockChangelogResponses(true)
    const wrapper = await mountSystemChangelog()

    expect(document.body.textContent).not.toContain('开发模式')
    buttonByText('发布日志').click()
    await flushPromises()

    expect(wrapper.text()).toContain('发布更新日志')
    expect(inputByPlaceholder(wrapper, '3.3.1').element.value).toBe('3.3.1')
    expect(wrapper.get('label[for="changelog-version"]').text()).toBe('版本号')
    expect(wrapper.find('#changelog-version').exists()).toBe(true)
    expect(wrapper.get('label[for="changelog-date"]').text()).toBe('发布日期')
    expect(wrapper.find('#changelog-date').exists()).toBe(true)
    expect(wrapper.get('label[for="changelog-tag"]').text()).toBe('版本标签')
    expect(wrapper.find('#changelog-tag').exists()).toBe(true)
    expect(wrapper.get('label[for="changelog-change-0"]').text()).toBe('更新内容 1')
    expect(wrapper.find('#changelog-change-0').exists()).toBe(true)
    expect(wrapper.get('[data-testid="changelog-preview-heading"]').element.tagName).toBe('P')
    await inputByPlaceholder(wrapper, '3.3.1').setValue('3.3.2')
    await wrapper.find('select').setValue('latest')
    await changeDescriptionInput(wrapper).setValue('新增系统更新日志测试覆盖')
    exactButtonByText('发布 v3.3.2').click()
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/changelog', {
      version: '3.3.2',
      date: '2026-05-18',
      tag: 'latest',
      changes: [
        { type: 'feature', desc: '新增系统更新日志测试覆盖' }
      ]
    })
    expect(toast.success).toHaveBeenCalledWith('发布成功')
    expect(mockedApiGet).toHaveBeenCalledWith('system/changelog', { params: { page: 1 } })
  })

  it('gives changelog change removal an accessible label', async () => {
    mockChangelogResponses(true)
    const wrapper = await mountSystemChangelog()

    buttonByText('发布日志').click()
    await flushPromises()
    const addChangeButton = wrapper.findAll('button').find(button => button.text().includes('添加更新条目'))
    if (!addChangeButton) throw new Error('Add change button not found')
    await addChangeButton.trigger('click')

    expect(document.body.querySelector('[aria-label="删除更新条目"]')).not.toBeNull()
  })

  it('shows changelog management controls in development builds regardless of backend debug mode', async () => {
    mockChangelogResponses(false)

    await mountSystemChangelog()

    expect(document.body.textContent).not.toContain('开发模式')
    expect(document.body.textContent).toContain('发布日志')
    expect(document.body.querySelector('[aria-label="删除日志"]')).not.toBeNull()
  })

  it('hides changelog management controls outside development builds', async () => {
    vi.stubEnv('DEV', false)
    mockChangelogResponses(true)

    await mountSystemChangelog()

    expect(document.body.textContent).not.toContain('开发模式')
    expect(document.body.textContent).not.toContain('发布日志')
    expect(document.body.querySelector('[aria-label="删除日志"]')).toBeNull()
  })

  it('uses themed hover text for the changelog type switcher', async () => {
    mockChangelogResponses(true)
    await mountSystemChangelog()

    buttonByText('发布日志').click()
    await flushPromises()

    const typeButton = document.body.querySelector('[data-testid="changelog-change-type-button"]') as HTMLButtonElement | null
    if (!typeButton) throw new Error('Changelog type button not found')
    expect(typeButton.getAttribute('title')).toBeNull()
    expect(typeButton.getAttribute('aria-label')).toBe('新功能')
  })

  it('shows publish error and keeps dialog state when changelog publish fails', async () => {
    mockChangelogResponses(true)
    const wrapper = await mountSystemChangelog()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '发布更新失败' } } })

    buttonByText('发布日志').click()
    await flushPromises()

    await inputByPlaceholder(wrapper, '3.3.1').setValue('3.3.2')
    await wrapper.find('select').setValue('latest')
    await changeDescriptionInput(wrapper).setValue('发布失败后保留内容')
    mockedApiGet.mockClear()

    exactButtonByText('发布 v3.3.2').click()
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/changelog', {
      version: '3.3.2',
      date: '2026-05-18',
      tag: 'latest',
      changes: [
        { type: 'feature', desc: '发布失败后保留内容' }
      ]
    })
    expect(toast.error).toHaveBeenCalledWith('发布更新失败')
    expect(toast.success).not.toHaveBeenCalledWith('发布成功')
    expect(mockedApiGet).not.toHaveBeenCalledWith('system/changelog', { params: { page: 1 } })
    expect(wrapper.text()).toContain('发布更新日志')
    expect(inputByPlaceholder(wrapper, '3.3.1').element.value).toBe('3.3.2')
    expect((changeDescriptionInput(wrapper).element as HTMLInputElement).value).toBe('发布失败后保留内容')
  })

  it('validates publish form before posting', async () => {
    mockChangelogResponses(true)
    const wrapper = await mountSystemChangelog()

    buttonByText('发布日志').click()
    await flushPromises()
    await inputByPlaceholder(wrapper, '3.3.1').setValue('3.3')
    exactButtonByText('发布 v3.3').click()
    await flushPromises()

    expect(wrapper.text()).toContain('格式应为 x.y.z')
    expect(mockedApiPost).not.toHaveBeenCalled()
  })

  it('confirms before deleting a changelog entry in development builds', async () => {
    mockChangelogResponses(true)
    await mountSystemChangelog()

    const deleteButton = Array.from(document.body.querySelectorAll('button')).find(item => item.querySelector('svg') && item.textContent?.trim() === '')
    if (!deleteButton) {
      throw new Error('Delete button not found')
    }
    deleteButton.click()
    await flushPromises()

    expect(mockedApiDelete).not.toHaveBeenCalled()
    expect(document.body.textContent).toContain('确定要对 3.3.0 更新日志执行删除操作')
    expect(document.body.textContent).toContain('删除后将无法恢复')
    expect(document.body.querySelector('[data-testid="confirm-delete-dialog"]')).not.toBeNull()

    exactButtonByText('确认删除').click()
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/system/changelog/1')
    expect(toast.deleted).toHaveBeenCalledWith('删除成功')
    expect(mockedApiGet).toHaveBeenCalledWith('system/changelog', { params: { page: 1 } })
  })

  it('shows delete error and keeps changelog entry when deletion fails', async () => {
    mockChangelogResponses(true)
    const wrapper = await mountSystemChangelog()
    mockedApiDelete.mockRejectedValueOnce({ response: { data: { message: '删除更新日志失败' } } })
    mockedApiGet.mockClear()

    const deleteButton = Array.from(document.body.querySelectorAll('button')).find(item => item.querySelector('svg') && item.textContent?.trim() === '')
    if (!deleteButton) {
      throw new Error('Delete button not found')
    }
    deleteButton.click()
    await flushPromises()
    exactButtonByText('确认删除').click()
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/system/changelog/1')
    expect(toast.error).toHaveBeenCalledWith('删除更新日志失败')
    expect(toast.deleted).not.toHaveBeenCalledWith('删除成功')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('v3.3.0')
    expect(wrapper.text()).toContain('最新')
  })

  it('reports load more failure without dropping current list', async () => {
    mockedApiGet.mockImplementation((url: string, config?: { params?: { page?: number } }) => {
      if (url === 'system/changelog') {
        const page = config?.params?.page ?? 1
        return Promise.resolve({ data: { items: page === 1 ? structuredClone(pageOneWithMore) : structuredClone(olderLogs) } })
      }
      if (url === 'system/debug-mode') {
        return Promise.resolve({ data: { debug: false } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountSystemChangelog()
    mockedApiGet.mockImplementation((url: string, config?: { params?: { page?: number } }) => {
      if (url === 'system/changelog' && config?.params?.page === 2) {
        return Promise.reject(new Error('older failed'))
      }
      if (url === 'system/changelog') {
        return Promise.resolve({ data: { items: structuredClone(pageOneLogs) } })
      }
      if (url === 'system/debug-mode') {
        return Promise.resolve({ data: { debug: false } })
      }
      return Promise.resolve({ data: {} })
    })

    buttonByText('加载更早版本').click()
    await flushPromises()

    expect(wrapper.text()).toContain('v3.3.0')
    expect(toast.error).toHaveBeenCalledWith('加载更早版本失败')
  })
})
