import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import DocsApi from './DocsApi.vue'
import api, { docsApi } from '@/lib/axios'

const toast = {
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
    delete: vi.fn()
  },
  docsApi: {
    get: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/select', () => ({
  Select: {
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>'
  },
  SelectContent: { template: '<slot />' },
  SelectItem: { props: ['value'], template: '<option :value="value"><slot /></option>' },
  SelectTrigger: { props: ['class'], template: '<span :class="$props.class"><slot /></span>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiDelete = vi.mocked(api.delete)
const mockedDocsGet = vi.mocked(docsApi.get)

const docsPayload = {
  groups: [
    {
      id: 'public',
      name: '公共接口',
      desc: '客户端公开接口',
      scope: 'client',
      endpoints: [
        {
          method: 'POST',
          path: '/client/login',
          name: '客户端登录',
          desc: '使用账号密码登录',
          auth: true,
          params: [
            { name: 'username', type: 'body', required: true, desc: '用户名' },
            { name: 'password', type: 'body', required: true, desc: '密码' }
          ],
          response: '{"code":100,"data":{"token":"TOKEN"}}'
        },
        {
          method: 'GET',
          path: '/public/client/config',
          name: '客户端配置',
          desc: '获取应用配置',
          auth: false,
          response: '{"code":100,"data":{"name":"HexLM"}}'
        }
      ]
    },
    {
      id: 'admin-system',
      name: '系统管理',
      desc: '管理后台系统接口',
      scope: 'admin',
      endpoints: [
        {
          method: 'GET',
          path: '/api/v1/system/about',
          name: '系统信息',
          desc: '读取系统版本信息',
          auth: true,
          params: [{ name: 'Authorization', type: 'header', required: true, desc: '管理员令牌' }],
          response: '{"version":"3.3.0"}'
        }
      ]
    }
  ],
  error_codes: [
    {
      group: '通用',
      range: '100-199',
      codes: [
        { code: 100, message: '成功' },
        { code: 101, message: '参数错误' }
      ]
    }
  ],
  headers: [
    { name: 'X-App-Id', required: true, desc: '应用 ID' },
    { name: 'X-Signature', required: true, desc: '请求签名' }
  ],
  sign_algorithm: {
    name: 'HMAC-SHA256',
    steps: ['1. 拼接请求参数', '2. 使用密钥签名'],
    example: 'HMAC_SHA256(payload, secret)'
  }
}

function mockApiDocsResponse() {
  mockedDocsGet.mockResolvedValue({ data: structuredClone(docsPayload) })
}

async function mountDocsApi() {
  const wrapper = mount(DocsApi, {
    attachTo: document.body
  })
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

function refreshDocsButton(wrapper: ReturnType<typeof mount>) {
  const button = wrapper.findAll('button').find(item => item.html().includes('lucide-refresh-cw'))
  if (!button) {
    throw new Error('Refresh docs button not found')
  }
  return button
}

function statusCodeButton(wrapper: ReturnType<typeof mount>) {
  const button = wrapper.find('button[aria-label="状态码"]')
  if (!button.exists()) {
    throw new Error('Status code button not found')
  }
  return button
}

describe('DocsApi', () => {
  beforeEach(() => {
    document.body.innerHTML = '<div id="page-header-actions"></div>'
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText }
    })
    mockApiDocsResponse()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps') {
        return Promise.resolve({ data: [{ app_id: 'app-1', name: '主应用' }] })
      }
      if (url === '/system/error-code-mappings?app_id=app-1') {
        return Promise.resolve({ data: { mappings: { 101: 9001 } } })
      }
      return Promise.resolve({ data: {} })
    })
    mockedApiPost.mockImplementation((url: string, body?: unknown) => {
      if (url === '/system/error-code-mappings/generate?app_id=app-1') {
        return Promise.resolve({ data: { mappings: { 100: 8000, 101: 9001 } } })
      }
      if (url === '/system/error-code-mappings') {
        return Promise.resolve({ data: body })
      }
      return Promise.resolve({ data: {} })
    })
    mockedApiDelete.mockResolvedValue({ data: {} })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads api docs, normalizes client groups and renders selected endpoint detail', async () => {
    const wrapper = await mountDocsApi()

    expect(mockedDocsGet).toHaveBeenCalledWith('/api')
    expect(wrapper.text()).toContain('客户端配置')
    expect(wrapper.text()).toContain('获取应用配置')
    expect(wrapper.text()).toContain('/public/client/config')
    expect(wrapper.text()).toContain('响应示例')
    expect(wrapper.text()).toContain('"name": "HexLM"')
    expect(wrapper.text()).toContain('2 个')
    expect(wrapper.get('[data-testid="docs-api-group-public"]').classes()).toContain('collapse-panel-transition')
    expect(wrapper.get('[data-testid="docs-api-group-public"]').classes()).toContain('collapse-panel-fade')
  })

  it('adapts api docs reader layout for mobile without changing desktop split view', async () => {
    const wrapper = await mountDocsApi()

    expect(wrapper.get('[data-testid="docs-api-page"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'md:flex-row',
      'overflow-y-auto',
      'md:overflow-hidden'
    ]))
    expect(wrapper.get('[data-testid="docs-api-mobile-scope-switch"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'md:hidden'
    ]))
    const desktopScopeSwitch = document.querySelector('[data-testid="docs-api-desktop-scope-switch"]')
    expect(Array.from(desktopScopeSwitch?.classList ?? [])).toEqual(expect.arrayContaining([
      'hidden',
      'md:grid'
    ]))
    expect(wrapper.get('[data-testid="docs-api-sidebar"]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'rounded-xl',
      'md:w-[21rem]',
      'md:rounded-none'
    ]))
    expect(wrapper.get('[data-testid="docs-api-search-toolbar"]').classes()).toEqual(expect.arrayContaining([
      'p-3',
      'md:border-b-0',
      'md:py-4',
      'md:pl-4',
      'md:pr-0'
    ]))
    expect(wrapper.get('[data-testid="docs-api-search-toolbar"]').classes()).not.toContain('md:p-4')
    expect(wrapper.get('[data-testid="docs-api-nav-tabs"]').classes()).toEqual(expect.arrayContaining([
      'border-b',
      'md:ml-4',
      'md:border-x',
      'md:border-t',
      'md:border-border',
      'md:rounded-t-md',
      'md:overflow-hidden'
    ]))
    expect(wrapper.get('[data-testid="docs-api-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      'max-h-[32vh]',
      'md:max-h-none',
      'md:ml-4',
      'md:border-x',
      'md:border-border',
      'md:pl-2'
    ]))
    expect(wrapper.get('[data-testid="docs-api-sidebar"]').classes()).toContain('md:border-r-0')
    expect(wrapper.get('[data-testid="docs-api-detail-pane"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'px-0',
      'py-3',
      'md:p-4'
    ]))

    await buttonByText(wrapper, '客户端登录').trigger('click')

    expect(wrapper.get('[data-testid="docs-api-endpoint-header"]').classes()).toEqual(expect.arrayContaining([
      'flex-wrap',
      'min-w-0',
      'md:flex-nowrap',
      'md:justify-between'
    ]))
    expect(wrapper.get('[data-testid="docs-api-endpoint-path-row"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'md:space-x-2',
      'md:gap-0'
    ]))
    expect(wrapper.get('[data-testid="docs-api-endpoint-path-code"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'overflow-x-auto',
      'md:overflow-visible',
      'md:whitespace-normal'
    ]))
    expect(wrapper.get('[data-testid="docs-api-response-code"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'overflow-x-auto'
    ]))
    expect(wrapper.get('[data-testid="docs-api-params-table-wrap"]').classes()).toContain('overflow-x-auto')
    expect(wrapper.get('[data-testid="docs-api-params-table-wrap"]').classes()).toContain('md:overflow-visible')
    expect(wrapper.get('[data-testid="docs-api-params-table-wrap"] table').classes()).toContain('md:min-w-0')
  })

  it('searches endpoints and switches selected endpoint', async () => {
    const wrapper = await mountDocsApi()

    await inputByPlaceholder(wrapper, '搜索接口...').setValue('登录')

    expect(wrapper.text()).toContain('1 / 2')
    expect(wrapper.text()).toContain('客户端登录')

    await buttonByText(wrapper, '客户端登录').trigger('click')

    expect(wrapper.text()).toContain('使用账号密码登录')
    expect(wrapper.text()).toContain('/client/login')
    expect(wrapper.text()).toContain('请求参数')
    expect(wrapper.text()).toContain('username')
    expect(wrapper.text()).toContain('password')
  })

  it('switches to admin scope and syncs endpoint detail', async () => {
    const wrapper = await mountDocsApi()

    documentButtonByText('管理').click()
    await flushPromises()

    expect(wrapper.text()).toContain('系统管理')
    expect(wrapper.text()).toContain('系统信息')
    expect(wrapper.text()).toContain('/api/v1/system/about')
    expect(wrapper.text()).toContain('读取系统版本信息')
  })

  it('renders auth tab headers signature algorithm and selected endpoint auth params', async () => {
    const wrapper = await mountDocsApi()

    await buttonByText(wrapper, '客户端登录').trigger('click')
    await buttonByText(wrapper, '鉴权说明').trigger('click')

    expect(wrapper.text()).toContain('需要认证')
    expect(wrapper.text()).toContain('username')
    expect(wrapper.text()).toContain('请求头说明')
    expect(wrapper.text()).toContain('X-App-Id')
    expect(wrapper.text()).toContain('X-Signature')
    expect(wrapper.text()).toContain('签名算法：HMAC-SHA256')
    expect(wrapper.text()).toContain('拼接请求参数')
    expect(wrapper.text()).toContain('HMAC_SHA256(payload, secret)')
    expect(wrapper.get('[data-testid="docs-api-auth-params-wrap"]').classes()).toContain('overflow-x-auto')
    expect(wrapper.get('[data-testid="docs-api-auth-params-wrap"]').classes()).toContain('md:overflow-visible')
    expect(wrapper.get('[data-testid="docs-api-auth-params-wrap"] table').classes()).toContain('md:min-w-0')
    expect(wrapper.get('[data-testid="docs-api-headers-wrap"]').classes()).toContain('overflow-x-auto')
    expect(wrapper.get('[data-testid="docs-api-headers-wrap"]').classes()).toContain('md:overflow-visible')
    expect(wrapper.get('[data-testid="docs-api-headers-wrap"] table').classes()).toContain('md:min-w-0')
    expect(wrapper.get('[data-testid="docs-api-sign-example"]').classes()).toEqual(expect.arrayContaining([
      'block',
      'overflow-x-auto',
      'whitespace-pre',
      'md:inline',
      'md:overflow-visible',
      'md:whitespace-normal'
    ]))
  })

  it('copies endpoint response', async () => {
    const wrapper = await mountDocsApi()

    await buttonByText(wrapper, '复制').trigger('click')
    expect(writeText).toHaveBeenCalledWith('{"code":100,"data":{"name":"HexLM"}}')
    expect(toast.success).toHaveBeenCalledWith('已复制')
  })

  it('loads apps and applies status code mappings in error tab', async () => {
    const wrapper = await mountDocsApi()

    const button = statusCodeButton(wrapper)
    expect(button.attributes('title')).toBeUndefined()
    await button.trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps')
    expect(wrapper.text()).toContain('状态码说明')
    expect(wrapper.text()).toContain('全局（原始状态码）')
    expect(wrapper.text()).toContain('100')
    expect(wrapper.text()).toContain('参数错误')
    expect(wrapper.get('[data-testid="docs-api-error-actions"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-[minmax(0,1fr)_auto]',
      'md:flex'
    ]))
    expect(wrapper.get('[data-testid="docs-api-app-select-trigger"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'w-full',
      'md:w-48'
    ]))
    expect(wrapper.get('[data-testid="docs-api-refresh-status-button"]').classes()).toEqual(expect.arrayContaining([
      'w-8',
      'px-0',
      'md:w-auto',
      'md:px-3'
    ]))
    expect(wrapper.get('[data-testid="docs-api-refresh-status-label"]').classes()).toEqual(expect.arrayContaining([
      'sr-only',
      'md:not-sr-only'
    ]))

    await wrapper.find('select').setValue('app-1')
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/system/error-code-mappings?app_id=app-1')
    expect(wrapper.text()).toContain('映射模式')
    expect(wrapper.text()).toContain('9001')
    expect(wrapper.text()).toContain('映射')
    expect(wrapper.get('[data-testid="docs-api-error-header"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'md:flex-row',
      'md:gap-0'
    ]))
    expect(wrapper.get('[data-testid="docs-api-error-code-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-1',
      'md:grid-cols-2'
    ]))
  })

  it('toggles status code panel from the sidebar action', async () => {
    const wrapper = await mountDocsApi()

    const button = statusCodeButton(wrapper)
    await button.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('状态码说明')
    expect(button.classes()).toContain('border-primary')

    await button.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('接口列表')
    expect(wrapper.text()).toContain('响应示例')
    expect(wrapper.text()).not.toContain('状态码说明')
    expect(button.classes()).not.toContain('border-primary')
  })

  it('generates saves and deletes status code mappings', async () => {
    const wrapper = await mountDocsApi()

    await statusCodeButton(wrapper).trigger('click')
    await flushPromises()
    await wrapper.find('select').setValue('app-1')
    await flushPromises()

    await buttonByText(wrapper, '生成随机映射').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/system/error-code-mappings/generate?app_id=app-1')
    expect(toast.success).toHaveBeenCalledWith('已生成随机映射')
    expect(wrapper.text()).toContain('8000')

    const editButton = wrapper.findAll('button').find(item =>
      item.text().trim() === '' && item.classes().includes('h-6')
    )
    await editButton?.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('编辑状态码映射')
    await wrapper.find('input[type="number"]').setValue('8100')
    await buttonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/system/error-code-mappings', {
      app_id: 'app-1',
      original_code: 100,
      mapped_code: 8100
    })
    expect(toast.success).toHaveBeenCalledWith('保存成功')

    await editButton?.trigger('click')
    await flushPromises()
    await buttonByText(wrapper, '删除映射').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/system/error-code-mappings?app_id=app-1&original_code=100')
    expect(toast.deleted).toHaveBeenCalledWith('已删除映射')
  })

  it('shows load error and retries successfully', async () => {
    mockedDocsGet
      .mockRejectedValueOnce(new Error('network error'))
      .mockResolvedValueOnce({ data: structuredClone(docsPayload) })

    const wrapper = await mountDocsApi()

    expect(wrapper.text()).toContain('接口文档暂时不可用')
    expect(wrapper.text()).toContain('接口文档加载失败，请确认后端服务与文档接口可用')

    await buttonByText(wrapper, '重新加载').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('获取应用配置')
    expect(wrapper.text()).toContain('/public/client/config')
  })

  it('keeps cached api docs and recovers from stale refresh retry', async () => {
    const wrapper = await mountDocsApi()
    mockedDocsGet.mockRejectedValueOnce(new Error('refresh failed'))

    await refreshDocsButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('获取应用配置')
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的接口文档')
    expect(wrapper.text()).toContain('接口文档加载失败，请确认后端服务与文档接口可用')
    expect(wrapper.text()).not.toContain('接口文档暂时不可用')

    mockedDocsGet.mockResolvedValueOnce({
      data: {
        ...structuredClone(docsPayload),
        groups: [{
          id: 'public',
          name: '公共接口',
          desc: '客户端公开接口',
          scope: 'client',
          endpoints: [{
            method: 'GET',
            path: '/public/client/health',
            name: '客户端健康检查',
            desc: '检查客户端公开服务状态',
            auth: false,
            response: '{"code":100}'
          }]
        }]
      }
    })

    await buttonByText(wrapper, '重试').trigger('click')
    await flushPromises()

    expect(mockedDocsGet).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).toContain('客户端健康检查')
    expect(wrapper.text()).toContain('/public/client/health')
    expect(wrapper.text()).not.toContain('当前显示的是上次成功加载的接口文档')
    expect(wrapper.text()).not.toContain('接口文档加载失败，请确认后端服务与文档接口可用')
    expect(toast.success).toHaveBeenCalledWith('接口文档已刷新')
  })
})
