/******************************************************************************
 *  File: frontend/src/views/docs/DocsTools.test.ts
 *  Description: Frontend module for DocsTools test, with helpers and types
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
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import DocsTools from './DocsTools.vue'
import DocsRequestEditorPanel from './components/DocsRequestEditorPanel.vue'
import DocsResponsePanel from './components/DocsResponsePanel.vue'
import DocsHistoryPanel from './components/DocsHistoryPanel.vue'
import DocsHistoryDetailDialog from './components/DocsHistoryDetailDialog.vue'
import { useAppStore } from '@/stores/app'
import api, { toolApi } from '@/lib/axios'

const toast = {
  info: vi.fn(),
  processing: vi.fn(),
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  deleted: vi.fn()
}
const writeText = vi.fn()

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn()
  },
  toolApi: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/select', () => ({
  Select: {
    props: ['id', 'modelValue', 'disabled'],
    emits: ['update:modelValue'],
    template: '<select :id="id" data-testid="method-select" :value="modelValue" :disabled="disabled" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>'
  },
  SelectContent: { props: ['class'], template: '<div data-testid="docs-request-method-content" :class="$props.class"><slot /></div>' },
  SelectItem: { props: ['value'], template: '<option :value="value"><slot /></option>' },
  SelectTrigger: { inheritAttrs: false, template: '<slot />' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedToolGet = vi.mocked(toolApi.get)
const mockedToolPost = vi.mocked(toolApi.post)
const mountedWrappers: VueWrapper[] = []

// The live client docs list no endpoints of their own, so the example groups stand in for client
// endpoints that take an app id in the query or a JSON body, or neither.
const docsGroups = [
  {
    id: 'client-example',
    scope: 'client',
    endpoints: [
      {
        method: 'GET',
        path: '/api/example/items',
        name: '读取示例条目',
        auth: false,
        params: [{ name: 'app_id', type: 'string', required: true }]
      },
      {
        method: 'POST',
        path: '/api/example/messages',
        name: '提交示例消息',
        auth: false,
        params: [
          { name: 'app_id', type: 'string', required: true },
          { name: 'content', type: 'string', required: true },
          { name: 'contact_email', type: 'string', required: true },
          { name: 'query_password', type: 'string', required: true }
        ]
      }
    ]
  },
  {
    id: 'public-store',
    scope: 'client',
    endpoints: [
      { method: 'GET', path: '/api/store/:storeId/notice', name: '读取商城公告', auth: false }
    ]
  },
  {
    id: 'admin-system',
    scope: 'admin',
    endpoints: [
      { method: 'GET', path: '/api/v1/system/about', name: '系统信息', auth: true },
      { method: 'GET', path: '/api/v1/system/about', name: '系统信息重复', auth: true }
    ]
  }
]

// The authenticated api client serves both the docs index and the admin endpoints under test.
function mockApiGetResponses() {
  mockedApiGet.mockImplementation(async (url: string) => (
    url === '/docs/api'
      ? { data: { groups: structuredClone(docsGroups) } }
      : { status: 200, data: { version: '3.3.0' } }
  ) as never)
}

function setupAppStore(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: '主应用', status: 'active' },
    { app_id: 'app-2', name: '备用应用', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

async function mountDocsTools() {
  const wrapper = mount(DocsTools, {
    attachTo: document.body
  })
  mountedWrappers.push(wrapper)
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

function documentButtonByText(text: string) {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.includes(text))
  if (!button) {
    throw new Error(`Document button not found: ${text}`)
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

describe('DocsTools', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div>'
    localStorage.clear()
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText }
    })
    mockApiGetResponses()
    mockedToolGet.mockResolvedValue({ status: 200, data: { code: 0, message: 'ok' } })
    mockedToolPost.mockResolvedValue({ status: 201, data: { token: 'TOKEN' } })
    setupAppStore()
  })

  afterEach(() => {
    for (const wrapper of mountedWrappers.splice(0)) {
      wrapper.unmount()
    }
    vi.clearAllTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
    localStorage.clear()
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('loads real api paths and renders public quick selectors', async () => {
    const wrapper = await mountDocsTools()

    expect(wrapper.get('[data-testid="docs-tools-page"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'md:flex-row',
      'overflow-hidden'
    ]))
    expect(wrapper.get('[data-testid="docs-tools-mobile-scroll"]').classes()).toEqual(expect.arrayContaining([
      'min-h-0',
      'flex-1',
      'overflow-x-hidden',
      'overflow-y-auto',
      'md:contents'
    ]))
    // The scope tabs now match the 32px header row, so the spacer is the guide's 12px on every compact width.
    const spacerClasses = wrapper.get('[data-testid="docs-tools-compact-top-spacer"]').classes()
    expect(spacerClasses).toEqual(expect.arrayContaining(['h-3', 'md:hidden']))
    expect(spacerClasses).not.toContain('max-sm:h-1.5')
    expect(wrapper.get('[data-testid="docs-tools-request-section"]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'border-r-0'
    ]))
    expect(wrapper.get('[data-testid="docs-tools-request-section"]').classes()).not.toContain('md:border-r')
    expect(wrapper.get('[data-testid="docs-tools-content-scroll"]').classes()).toEqual(expect.arrayContaining([
      'px-3',
      'pb-3',
      'pt-0',
      'md:p-4'
    ]))
    expect(wrapper.get('[data-testid="docs-request-path-row"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-[6.5rem_minmax(0,1fr)]',
      'md:flex'
    ]))
    expect(wrapper.get('[data-testid="docs-request-method-content"]').classes()).toContain('min-w-[--reka-select-trigger-width]')
    expect(wrapper.find('label[for="docs-request-api-filter"]').text()).toBe('快速筛选接口')
    expect(wrapper.find('#docs-request-api-filter').exists()).toBe(true)
    expect(wrapper.find('#docs-request-api-filter').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="docs-request-api-list"]').classes()).toEqual(expect.arrayContaining([
      'overflow-y-auto',
      'pr-[3px]',
      'max-md:w-[calc(100%+0.8125rem)]'
    ]))
    expect(wrapper.find('label[for="docs-request-method"]').text()).toBe('请求方法')
    expect(wrapper.find('#docs-request-method').exists()).toBe(true)
    expect(document.querySelector('label[for="docs-tools-app-selector"]')?.textContent).toBe('选择应用')
    expect(document.querySelector('#docs-tools-app-selector')).not.toBeNull()
    expect(wrapper.get('[data-testid="docs-request-send-button"]').classes()).toEqual(expect.arrayContaining([
      'col-span-2',
      'w-full',
      'md:w-auto'
    ]))
    expect(wrapper.find('[data-testid="docs-request-warning-mobile-title"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="docs-request-warning-mobile-body"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="docs-request-warning-desktop"]').exists()).toBe(false)
    const historyPanel = wrapper.get('[data-testid="docs-history-panel"]')
    expect(historyPanel.classes()).toEqual(expect.arrayContaining([
      'w-full',
      'md:w-72'
    ]))
    expect(historyPanel.classes()).not.toContain('app-content-panel')
    const historyCard = wrapper.get('[data-testid="docs-history-card"]')
    expect(historyCard.classes()).toEqual(expect.arrayContaining([
      'app-content-panel',
      'ml-3',
      'mr-5',
      'mb-3',
      'md:ml-0',
      'md:mr-4',
      'md:mt-4',
      'md:mb-4'
    ]))
    expect(wrapper.get('[data-testid="docs-history-header"]').classes()).toContain('border-b')
    expect(wrapper.get('[data-testid="docs-history-list"]').classes()).toEqual(expect.arrayContaining([
      'max-h-72',
      'overflow-x-hidden',
      'overflow-y-auto',
      'md:max-h-none'
    ]))
    expect(wrapper.get('[data-testid="docs-history-list"]').classes()).not.toContain('app-content-panel')
    expect(wrapper.get('[data-testid="docs-history-list-content"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'flex-1'
    ]))

    expect(mockedApiGet).toHaveBeenCalledWith('/docs/api')
    expect(wrapper.findComponent(DocsRequestEditorPanel).exists()).toBe(true)
    expect(wrapper.findComponent(DocsResponsePanel).exists()).toBe(true)
    expect(wrapper.findComponent(DocsHistoryPanel).exists()).toBe(true)
    expect(wrapper.findComponent(DocsHistoryDetailDialog).exists()).toBe(true)
    expect(document.querySelector('#page-header-actions')?.textContent).toContain('主应用')
    expect(wrapper.text()).not.toContain('此工具直接调用后端 API')
    expect(wrapper.text()).not.toContain('已同步')
    expect(wrapper.text()).toContain('3 个')
    expect(wrapper.text()).toContain('读取示例条目')
    expect(wrapper.text()).toContain('/api/example/items')
    expect(wrapper.text()).toContain('提交示例消息')
    expect(wrapper.text()).not.toContain('系统信息')
    expect(mockedApiGet).toHaveBeenCalledTimes(1)
  })

  it('uses shared animated tabs for the api scope switch', async () => {
    const resizeObserverCallbacks: ResizeObserverCallback[] = []
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) {
        resizeObserverCallbacks.push(callback)
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    })

    await mountDocsTools()
    resizeObserverCallbacks.forEach(callback => callback([], {} as ResizeObserver))
    await flushPromises()

    const scopeTabs = document.querySelector('[data-testid="docs-tools-scope-tabs"]')
    expect(scopeTabs).not.toBeNull()
    expect(scopeTabs?.querySelectorAll('[role="tab"]')).toHaveLength(2)
    expect(scopeTabs?.querySelector('.hexlm-tabs-indicator')).not.toBeNull()
  })

  it('keeps quick api order from api docs', async () => {
    const wrapper = await mountDocsTools()
    const text = wrapper.text()

    expect(text.indexOf('读取示例条目')).toBeLessThan(text.indexOf('提交示例消息'))
    expect(text.indexOf('提交示例消息')).toBeLessThan(text.indexOf('读取商城公告'))
  })

  it('filters quick api paths and shows no match state', async () => {
    const wrapper = await mountDocsTools()

    await inputByPlaceholder(wrapper, '按名称、路径或方法筛选').setValue('not-exists')

    expect(wrapper.text()).toContain('0 / 3')
    expect(wrapper.text()).toContain('没有匹配的接口')
  })

  it('sends public get request through tool api, stores history and copies response', async () => {
    const wrapper = await mountDocsTools()

    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()

    expect(mockedToolGet).toHaveBeenCalledWith('/api/example/items?app_id=app-1', { headers: {} })
    expect(document.body.textContent).toContain('请求完成')
    expect(document.body.querySelector('progress')).not.toBeNull()
    expect(wrapper.text()).toContain('响应结果')
    expect(wrapper.text()).toContain('200')
    expect(wrapper.text()).toContain('"message": "ok"')
    expect(wrapper.text()).toContain('/api/example/items')
    const history = JSON.parse(localStorage.getItem('hexlm_api_tools_history') || '[]')
    expect(history[0]).toMatchObject({
      path: '/api/example/items',
      name: '读取示例条目',
      transport: 'toolApi',
      status: 'success',
      statusCode: 200
    })
    expect(history[0].actualPath).toBe('/api/example/items')
    expect(history[0]).not.toHaveProperty('actualBody')
    expect(history[0]).not.toHaveProperty('headers')
    expect(history[0].snapshots[0].responseBody).toBe(JSON.stringify({ code: 0, message: 'ok' }, null, 2))
    expect(wrapper.text()).not.toContain('实发 /api/example/items?app_id=app-1')
    const historyItem = wrapper.get('[data-testid="docs-history-item"]')
    expect(historyItem.text()).toContain('GET读取示例条目')
    expect(historyItem.get('[data-testid="docs-history-item-meta"]').classes()).toContain('justify-between')
    const pathRow = historyItem.get('[data-testid="docs-history-item-path-row"]')
    expect(pathRow.text()).toContain('/api/example/items')
    expect(pathRow.text()).toContain('200 / 0ms')
    expect(pathRow.classes()).toContain('justify-between')
    expect(historyItem.text()).toContain('0 headers')
    expect(wrapper.find('[data-testid="docs-response-protocol-status"]').exists()).toBe(false)

    await buttonByText(wrapper, '复制').trigger('click')
    expect(writeText).toHaveBeenCalledWith(JSON.stringify({ code: 0, message: 'ok' }, null, 2))
    expect(toast.success).toHaveBeenCalledWith('已复制')

    vi.advanceTimersByTime(3000)
    await flushPromises()
    expect(document.body.textContent).not.toContain('请求完成')
  })

  it('keeps the response copy control compact on mobile', async () => {
    const wrapper = await mountDocsTools()

    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()

    const copyButton = wrapper.get('[data-testid="docs-response-copy-button"]')
    expect(copyButton.attributes('aria-label')).toBe('复制响应')
    expect(copyButton.classes()).toEqual(expect.arrayContaining(['h-7', 'w-7', 'sm:w-auto']))
    expect(copyButton.get('[data-testid="docs-response-copy-label"]').classes()).toEqual(
      expect.arrayContaining(['hidden', 'sm:inline'])
    )
  })

  it('keeps individual history delete controls visible on mobile', async () => {
    const wrapper = await mountDocsTools()

    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()

    const deleteButton = wrapper.get('[data-testid="docs-history-item-delete-button"]')
    expect(deleteButton.classes()).toEqual(expect.arrayContaining([
      'opacity-100',
      'md:opacity-0',
      'md:group-hover:opacity-100'
    ]))
  })

  it('shows the original path only when the sent path differs', async () => {
    const wrapper = await mountDocsTools()

    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()
    const historyItem = wrapper.get('[data-testid="docs-history-item"]')
    const historyItemTrigger = historyItem.get('[data-testid="docs-history-item-trigger"]')
    expect(historyItemTrigger.element.tagName).toBe('BUTTON')
    await historyItemTrigger.trigger('click')
    await flushPromises()

    const dialogText = document.body.querySelector('[role="dialog"]')?.textContent || ''
    expect(dialogText).toContain('实发路径')
    expect(dialogText).toContain('/api/example/items?app_id=app-1')
    expect(dialogText).toContain('原始路径')
    expect(dialogText).toContain('/api/example/items')
    const pathHeading = document.body.querySelector('[data-testid="docs-history-path-heading"]')
    expect(pathHeading?.textContent).toContain('实发路径')
    expect(pathHeading?.textContent).toContain('原始路径')
    expect(pathHeading?.classList.contains('justify-between')).toBe(true)
    expect(document.body.querySelector('[data-testid="docs-history-protocol-status"]')).toBeNull()
    const actualPath = document.body.querySelector('[data-testid="docs-history-actual-path"]')
    expect(actualPath?.classList.contains('bg-muted/40')).toBe(true)
    expect(actualPath?.classList.contains('border-border/70')).toBe(true)
    const bodyToggle = document.body.querySelector('[data-testid="docs-history-body-toggle"]') as HTMLButtonElement
    expect(bodyToggle.getAttribute('aria-expanded')).toBe('false')
    expect(dialogText).not.toContain('原始请求体')

    bodyToggle.click()
    await flushPromises()
    expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain('原始请求体')
    expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain('实发请求体')
    for (const codeBlock of document.querySelectorAll('pre')) {
      expect(codeBlock.classList.contains('bg-muted/40')).toBe(true)
      expect(codeBlock.classList.contains('border-border/70')).toBe(true)
    }
  })

  it('sends admin api path through authenticated api client after scope switch', async () => {
    const wrapper = await mountDocsTools()

    documentButtonByText('管理').click()
    await flushPromises()
    const appSelect = document.querySelector('#page-header-actions select') as HTMLSelectElement
    expect(appSelect.disabled).toBe(true)
    await buttonByText(wrapper, '系统信息').trigger('click')
    await flushPromises()
    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/system/about', undefined)
    expect(wrapper.text()).toContain('"version": "3.3.0"')
  })

  it('does not append app id for custom admin paths', async () => {
    const wrapper = await mountDocsTools()
    mockedApiGet.mockClear()

    await wrapper.find('input[aria-label="API路径"]').setValue('/api/v1/system/about')
    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledTimes(1)
    expect(mockedApiGet).toHaveBeenCalledWith('/system/about', undefined)
  })

  it('formats post body and sends it through tool api with csrf header', async () => {
    const wrapper = await mountDocsTools()

    await buttonByText(wrapper, '提交示例消息').trigger('click')
    await flushPromises()
    expect(wrapper.find('label[for="request-body"]').text()).toBe('请求体 (JSON)')
    const textarea = wrapper.find('textarea[aria-label="请求体"]')
    expect((textarea.element as HTMLTextAreaElement).value).toContain('"app_id": "app-1"')
    expect((textarea.element as HTMLTextAreaElement).value).toContain('"contact_email": "test@example.com"')
    expect(textarea.classes()).toContain('bg-muted/40')
    expect(textarea.classes()).toContain('border-border/70')
    await textarea.setValue('{"content":"hello"}')
    await buttonByText(wrapper, '格式化').trigger('click')

    expect((textarea.element as HTMLTextAreaElement).value).toContain('    "content": "hello"')
    expect(toast.success).toHaveBeenCalledWith('格式化成功')

    localStorage.setItem('csrf_token', 'csrf-token')
    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()

    expect(mockedToolPost).toHaveBeenCalledWith(
      '/api/example/messages',
      { content: 'hello', app_id: 'app-1' },
      { headers: { 'X-CSRF-Token': 'csrf-token' } }
    )
    expect(wrapper.text()).toContain('"token": "TOKEN"')
    const history = JSON.parse(localStorage.getItem('hexlm_api_tools_history') || '[]')
    expect(history[0]).not.toHaveProperty('actualBody')
    expect(history[0]).not.toHaveProperty('headers')
  })

  it('keeps manually supplied app id instead of overriding it', async () => {
    const wrapper = await mountDocsTools()

    await buttonByText(wrapper, '提交示例消息').trigger('click')
    await flushPromises()
    await wrapper.find('textarea[aria-label="请求体"]').setValue('{"content":"hello","app_id":"manual-app"}')
    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()

    expect(mockedToolPost).toHaveBeenCalledWith(
      '/api/example/messages',
      { content: 'hello', app_id: 'manual-app' },
      { headers: {} }
    )

    await wrapper.find('input[aria-label="API路径"]').setValue('/api/example/items?app_id=query-app')
    await wrapper.find('select[data-testid="method-select"]').setValue('GET')
    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()

    expect(mockedToolGet).toHaveBeenLastCalledWith('/api/example/items?app_id=query-app', { headers: {} })
  })

  it('stores real request snapshot when request fails', async () => {
    mockedToolGet.mockRejectedValueOnce({
      response: {
        status: 401,
        data: { code: 401, message: 'Unauthorized' }
      }
    })
    const wrapper = await mountDocsTools()

    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()

    const history = JSON.parse(localStorage.getItem('hexlm_api_tools_history') || '[]')
    expect(history[0]).toMatchObject({
      path: '/api/example/items',
      transport: 'toolApi',
      status: 'error',
      statusCode: 401
    })
    expect(history[0].actualPath).toBe('/api/example/items')
    expect(history[0]).not.toHaveProperty('headers')
  })

  it('warns on invalid json body and does not send request', async () => {
    const wrapper = await mountDocsTools()

    await buttonByText(wrapper, '提交示例消息').trigger('click')
    await flushPromises()
    await wrapper.find('textarea[aria-label="请求体"]').setValue('{bad json')
    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()

    expect(document.body.textContent).toContain('请求体 JSON 格式错误')
    expect(toast.warning).not.toHaveBeenCalledWith('请求体 JSON 格式错误', 3000)
    expect(mockedToolPost).not.toHaveBeenCalled()
  })

  it('opens removes and clears request history', async () => {
    const resizeObserverCallbacks: ResizeObserverCallback[] = []
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) {
        resizeObserverCallbacks.push(callback)
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    })

    localStorage.setItem('hexlm_api_tools_history', JSON.stringify([
      {
        id: 1,
        method: 'POST',
        path: '/api/example/messages',
        body: '{"username":"Saved"}',
        actualPath: '/api/example/messages',
        actualBody: '{"username":"Saved","app_id":"app-1"}',
        headers: { 'Content-Type': 'application/json' },
        transport: 'toolApi',
        count: 2,
        status: 'success',
        statusCode: 200,
        time: 12,
        responseBody: '{"code":100,"message":"ok","data":{"token":"NEW"}}',
        timestamp: '18:00:00',
        snapshots: [
          {
            id: 1,
            actualPath: '/api/example/messages',
            actualBody: '{"username":"Saved","app_id":"app-1"}',
            headers: { 'Content-Type': 'application/json' },
            transport: 'toolApi',
            status: 'success',
            statusCode: 200,
            time: 12,
            responseBody: '{"code":100,"message":"ok","data":{"token":"NEW"}}',
            timestamp: '18:00:00'
          },
          {
            id: 2,
            actualPath: '/api/example/messages',
            actualBody: '{"username":"Saved","app_id":"app-1"}',
            headers: { 'Content-Type': 'application/json' },
            transport: 'toolApi',
            status: 'success',
            statusCode: 200,
            time: 15,
            responseBody: '{"code":100,"message":"ok","data":{"token":"OLD"}}',
            timestamp: '17:59:30'
          }
        ]
      },
      {
        id: 3,
        method: 'GET',
        path: '/api/example/items',
        actualPath: '/api/example/items?app_id=app-1',
        headers: { 'Content-Type': 'application/json' },
        transport: 'toolApi',
        count: 1,
        status: 'error',
        statusCode: 401,
        time: 8,
        timestamp: '17:59:00'
      }
    ]))
    const wrapper = await mountDocsTools()

    expect(wrapper.text()).toContain('/api/example/messages')
    expect(wrapper.text()).toContain('x2')

    await wrapper.get('[data-testid="docs-history-item-trigger"]').trigger('click')
    await flushPromises()
    resizeObserverCallbacks.forEach(callback => callback([], {} as ResizeObserver))
    await flushPromises()
    expect(document.body.textContent).toContain('请求历史详情')
    expect(document.body.textContent).toContain('"username": "Saved"')
    expect(document.body.textContent).toContain('"Content-Type": "application/json"')
    expect(document.body.textContent).toContain('1 / 2')
    const detailMetaText = document.body.querySelector('[data-testid="docs-history-detail-meta"]')?.textContent || ''
    expect(detailMetaText).toContain('1 / 2')
    expect(detailMetaText.indexOf('18:00:00')).toBeLessThan(detailMetaText.indexOf('原始客户端'))
    expect(document.body.querySelector('[data-testid="docs-history-detail-meta"] button[aria-label="上一条"]')).not.toBeNull()
    expect(document.body.querySelector('[data-testid="docs-history-detail-footer"]')).toBeNull()
    const detailTabs = document.body.querySelector('[data-testid="docs-history-detail-tabs"]')
    expect(detailTabs).not.toBeNull()
    expect(detailTabs?.querySelectorAll('[role="tab"]')).toHaveLength(2)
    expect(detailTabs?.querySelector('.hexlm-tabs-indicator')).not.toBeNull()
    expect(detailTabs?.querySelector('.docs-history-detail-tabs-list')).not.toBeNull()
    expect(Array.from(detailTabs?.querySelector('[data-testid="docs-history-request-tab"]')?.classList || [])).toEqual(expect.arrayContaining(['h-full', 'py-0', 'leading-none']))
    expect(Array.from(detailTabs?.querySelector('[data-testid="docs-history-response-tab"]')?.classList || [])).toEqual(expect.arrayContaining(['h-full', 'py-0', 'leading-none']))
    const requestDialogText = document.body.querySelector('[role="dialog"]')?.textContent || ''
    expect(requestDialogText).toContain('请求路径')
    expect(requestDialogText).not.toContain('实发路径')
    expect(document.body.querySelector('[role="dialog"] label')).toBeNull()
    documentButtonByText('响应').click()
    await flushPromises()
    expect(document.body.textContent).not.toContain('"token": "NEW"')
    expect(document.body.querySelector('[role="dialog"] label')).toBeNull()

    ;(document.body.querySelector('[data-testid="docs-history-detail-meta"] button[aria-label="上一条"]') as HTMLButtonElement).click()
    await flushPromises()
    const dialogText = document.body.querySelector('[role="dialog"]')?.textContent || ''
    expect(dialogText).not.toContain('"token": "OLD"')
    expect(dialogText).not.toContain('/api/example/items?app_id=app-1')
    expect(dialogText).toContain('2 / 2')
    expect(document.body.querySelector('[data-testid="docs-history-detail-meta"] button[aria-label="下一条"]')).not.toBeNull()

    const deleteHistoryButton = wrapper.findAll('button').find(item =>
      item.text().trim() === '' && item.classes().includes('h-5')
    )
    await deleteHistoryButton?.trigger('click')
    expect(toast.deleted).toHaveBeenCalledWith('已删除历史记录')
    expect(wrapper.text()).toContain('/api/example/messages')

    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('/api/example/messages')

    const clearHistoryButton = wrapper.findAll('button').find(item =>
      item.text().trim() === '' && item.classes().includes('h-6')
    )
    await clearHistoryButton?.trigger('click')
    expect(toast.success).toHaveBeenCalledWith('历史已清空')
    expect(localStorage.getItem('hexlm_api_tools_history')).toBe('[]')
  })

  it('removes sensitive fields from legacy persisted request history', async () => {
    localStorage.setItem('hexlm_api_tools_history', JSON.stringify([{
      id: 1,
      method: 'POST',
      path: '/api/example/messages?api_key=secret',
      body: '{"password":"secret"}',
      actualPath: '/api/example/messages?app_id=app-1',
      actualBody: '{"password":"secret","app_id":"app-1"}',
      headers: { 'X-Session-Token': 'secret-token' },
      status: 'success',
      statusCode: 200,
      time: 12,
      responseBody: '{"token":"secret-token"}',
      timestamp: '18:00:00',
    }]))

    await mountDocsTools()

    const history = JSON.parse(localStorage.getItem('hexlm_api_tools_history') || '[]')
    expect(history[0]).toMatchObject({
      id: 1,
      method: 'POST',
      path: '/api/example/messages',
      status: 'success',
      statusCode: 200,
      time: 12,
      timestamp: '18:00:00',
    })
    expect(history[0].body).toContain('[REDACTED]')
    expect(history[0].actualPath).toBe('/api/example/messages')
    expect(history[0]).not.toHaveProperty('actualBody')
    expect(history[0]).not.toHaveProperty('headers')
    expect(history[0].snapshots[0].responseBody).toContain('[REDACTED]')
  })

  it('keeps a redacted request and response summary available after reloading history', async () => {
    localStorage.setItem('hexlm_api_tools_history', JSON.stringify([{
      id: 1,
      method: 'POST',
      path: '/api/example/messages?api_key=secret',
      body: '{"username":"Saved","password":"secret"}',
      actualPath: '/api/example/messages?app_id=app-1',
      headers: { 'Content-Type': 'application/json', 'X-Session-Token': 'secret-token' },
      transport: 'toolApi',
      status: 'success',
      statusCode: 200,
      time: 12,
      responseBody: '{"data":{"id":"visible"},"token":"secret-token"}',
      timestamp: '18:00:00',
    }]))

    const wrapper = await mountDocsTools()
    await wrapper.get('[data-testid="docs-history-item-trigger"]').trigger('click')
    await flushPromises()

    const requestText = document.body.querySelector('[role="dialog"]')?.textContent || ''
    expect(requestText).toContain('Saved')
    expect(requestText).toContain('[REDACTED]')
    expect(requestText).toContain('Content-Type')
    expect(requestText).not.toContain('secret-token')

    documentButtonByText('响应').click()
    await flushPromises()
    const responseText = document.body.querySelector('[role="dialog"]')?.textContent || ''
    expect(responseText).toContain('visible')
    expect(responseText).toContain('[REDACTED]')
    expect(responseText).not.toContain('secret-token')
  })

  it('keeps complete request details when the tools page remounts in the same session', async () => {
    const wrapper = await mountDocsTools()
    await buttonByText(wrapper, '发送').trigger('click')
    await flushPromises()
    wrapper.unmount()

    const remountedWrapper = await mountDocsTools()
    await remountedWrapper.get('[data-testid="docs-history-item-trigger"]').trigger('click')
    await flushPromises()

    const requestText = document.body.querySelector('[role="dialog"]')?.textContent || ''
    expect(requestText).toContain('/api/example/items?app_id=app-1')
    expect(requestText).toContain('原始客户端')

    documentButtonByText('响应').click()
    await flushPromises()
    expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain('"message": "ok"')
  })

  it('filters out binary terminal frame paths from quick selectors', async () => {
    mockedApiGet.mockResolvedValueOnce({
      data: {
        groups: [
          {
            id: 'client-auth',
            scope: 'client',
            endpoints: [
              { method: 'POST', path: '/term#sign_in_account', name: '账号登录', auth: false }
            ]
          },
          {
            id: 'client-direct',
            scope: 'client',
            endpoints: [
              { method: 'POST', path: '/term', name: '终端通信', auth: false },
              { method: 'GET', path: '/api/store/:storeId', name: '商城详情', auth: false }
            ]
          }
        ]
      }
    } as never)

    const wrapper = await mountDocsTools()

    expect(wrapper.text()).toContain('商城详情')
    expect(wrapper.text()).toContain('/api/store/:storeId')
    expect(wrapper.text()).not.toContain('账号登录')
    expect(wrapper.text()).not.toContain('终端通信')
    expect(wrapper.text()).toContain('1 个')
  })

  it('falls back to local quick paths when api docs request fails', async () => {
    mockedApiGet.mockRejectedValueOnce(new Error('network error'))

    const wrapper = await mountDocsTools()

    expect(wrapper.text()).not.toContain('文档接口加载失败，当前显示本地常用接口')
    // The client fallback is the health probe alone; no retired shop endpoint comes back with it.
    expect(wrapper.text()).toContain('Ping测试')
    expect(wrapper.text()).toContain('1 个')
    expect(wrapper.text()).not.toContain('/api/shop')
  })
})
