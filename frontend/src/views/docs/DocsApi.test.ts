/******************************************************************************
 *  File: frontend/src/views/docs/DocsApi.test.ts
 *  Description: Frontend module for DocsApi test, with helpers and types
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
    props: ['id', 'modelValue'],
    emits: ['update:modelValue'],
    template: '<select :id="id" :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>'
  },
  SelectContent: { template: '<slot />' },
  SelectItem: { props: ['value'], template: '<option :value="value"><slot /></option>' },
  SelectTrigger: { props: ['class', 'id'], template: '<span :id="$props.id" :class="$props.class" v-bind="$attrs"><slot /></span>' },
  SelectValue: { template: '<span><slot /></span>' }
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
          path: '/api/app/login',
          name: '客户端登录',
          desc: '使用账号密码登录',
          auth: true,
          request_payload_mode: 'encrypted',
          response_payload_mode: 'encrypted',
          workflow: {
            previous: [
              { path: '/api/app/config', name: '客户端配置', label: '读取启动配置' }
            ]
          },
          error_guidance: [
            { code: 201, condition: '账号或密码不正确', action: '提示用户核对凭据；连续失败时按响应中的 retry_after 限制重试。' }
          ],
          examples: {
            request: '{"authCode":"demo_user","password":"DemoPass123","device_id":"DEVICE-001","client_version":"1.0.0"}',
            success: '{"code":100,"message":"登录成功","data":{"token":"SESSION_TOKEN"}}',
            failure: '{"code":201,"message":"用户名或密码错误","data":{"captcha_required":true}}',
            failure_code: 201
          },
          params: [
            { name: 'username', type: 'body', required: true, desc: '用户名' },
            { name: 'password', type: 'body', required: true, desc: '密码', constraint: { minimum: 8, maximum: 16, sensitive: true } }
          ],
          response: '{"code":100,"data":{"token":"TOKEN"}}'
        },
        {
          method: 'GET',
          path: '/api/app/version',
          name: '获取版本信息',
          desc: '读取当前客户端版本状态',
          auth: false,
          lifecycle: {
            since: '3.5.0',
            deprecated: true,
            deprecation_message: '兼容旧版版本查询流程，请改用获取客户端配置。',
            replacement_path: '/api/app/config'
          },
          params: [],
          response_schema: [
            { name: 'code', type: 'number', required: true, desc: '业务结果码', help: '100 表示成功。' }
          ],
          response: '{"code":100}'
        },
        {
          method: 'GET',
          path: '/api/app/config',
          name: '获取应用配置',
          desc: '应用启动时获取加密、更新和运行配置',
          auth: false,
          auth_profile: 'client_bootstrap',
          session_requirement: 'none',
          request_payload_mode: 'plain',
          response_payload_mode: 'plain',
          params: [
            { name: 'X-App-ID', type: 'header', location: 'header', schema: 'string', required: true, requirement: 'required', desc: '应用标识', help: '填写系统分配的应用 ID。' },
            { name: 'X-Timestamp', type: 'header', location: 'header', schema: 'number', required: true, requirement: 'required', desc: '当前 Unix 秒级时间戳', help: '服务端仅接受前后 5 分钟内的时间戳。' },
            { name: 'X-Nonce', type: 'header', location: 'header', schema: 'string', required: true, requirement: 'required', desc: '单次随机值，用于防重放', help: '同一应用的随机值在 5 分钟内不可重复使用。' },
            { name: 'X-Device-ID', type: 'header', location: 'header', schema: 'string', required: true, requirement: 'required', desc: '客户端设备标识', help: '同一设备应稳定使用同一个标识。' },
            { name: 'X-Version-ID', type: 'header', location: 'header', schema: 'string', required: true, requirement: 'required', desc: '当前客户端版本标识', help: '必须是当前应用已启用的版本标识。' }
          ],
          response_schema: [
            { name: 'code', type: 'number', required: true, desc: '业务结果码', help: '100 表示成功，其他值需按状态码处理。' },
            { name: 'authorized', type: 'boolean', required: true, desc: '是否已授权', help: '当前会话是否通过授权校验。' },
            { name: 'message', type: 'string', required: true, desc: '结果说明', help: '用于展示或诊断当前处理结果。' },
            {
              name: 'data', type: 'object', required: true, desc: '应用启动配置', help: '展开后读取客户端启动所需的配置字段。', fields: [
                { name: 'encryption_mode', type: 'string', required: true, desc: '后续请求使用的加密模式', help: '后续客户端请求应按此模式处理。' },
                { name: 'consult_key', type: 'string', required: false, desc: 'static 或 dynamic 模式的公开协商公钥', help: '仅 static 或 dynamic 模式需要使用。' },
                { name: 'config_signature', type: 'string', required: false, desc: '配置完整性校验值', help: '使用版本配置签名密钥校验配置完整性。' },
                { name: 'update_required', type: 'boolean', required: true, desc: '是否建议客户端升级', help: '为 true 时应提示用户升级。' },
                { name: 'force_update', type: 'boolean', required: true, desc: '是否必须升级后才能继续使用', help: '为 true 时客户端必须阻止继续使用旧版本。' },
                { name: 'download_url', type: 'string', required: false, desc: '更新包下载地址', help: '有更新时提供更新包下载地址。' },
                { name: 'update_message', type: 'string', required: false, desc: '升级提示文案', help: '有更新时向用户展示的提示内容。' },
                { name: 'heartbeat_interval', type: 'number', required: true, desc: '建议心跳间隔（秒）', help: '客户端可按该秒数安排心跳请求。' },
                { name: 'login_mode', type: 'string', required: true, desc: '当前应用允许的登录方式', help: '客户端仅展示该模式支持的登录入口。' },
                { name: 'billing_mode', type: 'string', required: true, desc: '当前应用的计费模式', help: '用于展示与处理应用的计费单位。' },
                { name: 'message', type: 'string', required: false, desc: '配置提示', help: '应用配置中的业务提示。' },
                {
                  name: 'system_announcements', type: 'array', required: false, desc: '启动时需要展示的系统公告', help: '客户端启动时按公告类型展示这些内容。', fields: [
                    { name: 'id', type: 'string', required: true, desc: '公告标识', help: '公告的唯一标识。' },
                    { name: 'title', type: 'string', required: true, desc: '公告标题', help: '公告展示标题。' },
                    { name: 'content', type: 'string', required: true, desc: '公告正文', help: '公告展示正文。' },
                    { name: 'type', type: 'string', required: true, desc: '公告展示类型', help: '决定公告的客户端展示方式。' }
                  ]
                }
              ]
            }
          ],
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
    vi.unstubAllGlobals()
  })

  it('loads api docs and renders selected endpoint detail', async () => {
    const wrapper = await mountDocsApi()

    expect(mockedDocsGet).toHaveBeenCalledWith('/api')
    expect(wrapper.text()).toContain('公共接口')
    expect(wrapper.text()).toContain('获取应用配置')
    expect(wrapper.text()).not.toContain('响应示例')
    expect(wrapper.text()).toContain('3 个')
    expect(wrapper.get('[data-testid="docs-api-group-public"]').classes()).toContain('collapse-panel-transition')
    expect(wrapper.get('[data-testid="docs-api-group-public"]').classes()).toContain('collapse-panel-fade')
  })

  it('renders a structured client bootstrap detail without expanding the response example', async () => {
    const wrapper = await mountDocsApi()

    expect(wrapper.get('[data-testid="docs-api-unified-detail"]').text()).not.toContain('客户端协议')
    expect(wrapper.get('[data-testid="docs-api-unified-detail"]').text()).not.toContain('无需会话')
    expect(wrapper.get('[data-testid="docs-api-unified-detail"]').text()).not.toContain('启动流程')
    expect(wrapper.get('[data-testid="docs-api-endpoint-header"]').text()).toContain('应用启动时获取加密、更新和运行配置')
    expect(wrapper.get('[data-testid="docs-api-unified-detail"]').text()).not.toContain('无需认证')
    expect(wrapper.get('[data-testid="docs-api-unified-detail"]').text()).not.toContain('调用要求')
    expect(wrapper.get('[data-testid="docs-api-unified-request-fields"]').text()).toContain('X-App-ID')
    expect(wrapper.get('[data-testid="docs-api-unified-request-fields"]').text()).toContain('X-Version-ID')
    expect(wrapper.get('[data-testid="docs-api-unified-request-fields"] thead tr').findAll('th')).toHaveLength(6)
    expect(wrapper.get('[data-testid="docs-api-bootstrap-header-help-X-App-ID"]').attributes('aria-label')).toContain('填写系统分配的应用 ID')
    expect(wrapper.get('[data-testid="docs-api-bootstrap-header-help-X-Timestamp"]').attributes('aria-label')).toContain('前后 5 分钟')
    expect(wrapper.get('[data-testid="docs-api-unified-detail"]').text()).not.toContain('返回配置')
    expect(wrapper.get('[data-testid="docs-api-unified-detail"]').text()).not.toContain('响应示例')
    expect(wrapper.get('[data-testid="docs-api-unified-detail"]').text()).not.toContain('后续行为')
    expect(wrapper.get('[data-testid="docs-api-bootstrap-request-mode"]').text()).toContain('明文请求')
  })

  it('uses the same detail structure for endpoints without a response schema', async () => {
    const wrapper = await mountDocsApi()

    await buttonByText(wrapper, '客户端登录').trigger('click')

    expect(wrapper.get('[data-testid="docs-api-unified-detail"]').text()).toContain('客户端登录')
    expect(wrapper.get('[data-testid="docs-api-unified-detail"]').text()).toContain('密文请求')
    expect(wrapper.get('[data-testid="docs-api-unified-request-fields"]').text()).toContain('username')
    expect(wrapper.get('[data-testid="docs-api-unified-request-fields"]').text()).toContain('password')
    expect(wrapper.get('[data-testid="docs-api-unified-request-fields"]').text()).toContain('>= 8，<= 16')
    expect(wrapper.get('[data-testid="docs-api-unified-request-fields"]').text()).toContain('敏感')
    expect(wrapper.find('[data-testid="docs-api-response-code"]').exists()).toBe(false)

    await buttonByText(wrapper, '返值解读').trigger('click')

    expect(wrapper.get('[data-testid="docs-api-return-overview"]').text()).toContain('客户端登录')
    expect(wrapper.get('[data-testid="docs-api-return-overview"]').text()).toContain('密文响应')
    expect(wrapper.get('[data-testid="docs-api-return-example"]').text()).toContain('TOKEN')
    expect(wrapper.get('[data-testid="docs-api-return-example"]').text()).toContain('响应示例')
  })

  it('collapses the empty request section until explicitly expanded', async () => {
    const wrapper = await mountDocsApi()

    await buttonByText(wrapper, '获取版本信息').trigger('click')

    const noRequestFields = wrapper.get('[data-testid="docs-api-no-request-fields"]')
    expect(noRequestFields.text()).not.toContain('该接口无需请求字段')
    expect(wrapper.get('[data-testid="docs-api-no-request-fields-toggle"]').attributes('aria-label')).toBe('展开请求字段说明')
    expect(wrapper.find('[data-testid="docs-api-unified-request-fields"]').exists()).toBe(false)

    await wrapper.get('[data-testid="docs-api-no-request-fields-toggle"]').trigger('click')

    expect(noRequestFields.text()).toContain('该接口无需请求字段')
    expect(wrapper.get('[data-testid="docs-api-no-request-fields-toggle"]').attributes('aria-label')).toBe('收起请求字段说明')
  })

  it('keeps api docs reader single-column on mobile and split on compact desktop', async () => {
    const wrapper = await mountDocsApi()

    expect(wrapper.get('[data-testid="docs-api-page"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'min-h-0',
      'grid-rows-[auto_minmax(0,1fr)]',
      'overflow-hidden',
      'md:grid-cols-[21rem_minmax(0,1fr)]',
      'md:grid-rows-[auto_minmax(0,1fr)]'
    ]))
    expect(wrapper.get('[data-testid="docs-api-content-scroll"]').classes()).toEqual(expect.arrayContaining([
      'flex',
      'min-h-0',
      'min-w-0',
      'flex-col',
      '-mx-3',
      'overflow-x-hidden',
      'overflow-y-auto',
      'px-3',
      'md:contents'
    ]))
    expect(wrapper.get('[data-testid="docs-api-mobile-scope-switch"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'w-28',
      'sm:w-36',
      'md:hidden'
    ]))
    const toolbarControls = wrapper.get('[data-testid="docs-api-search-toolbar"]').element.firstElementChild
    if (!toolbarControls) {
      throw new Error('Search toolbar controls not found')
    }
    const toolbarChildren = Array.from(toolbarControls.children)
    expect(toolbarChildren.indexOf(statusCodeButton(wrapper).element)).toBeLessThan(
      toolbarChildren.indexOf(refreshDocsButton(wrapper).element)
    )
    expect(wrapper.get('[data-testid="docs-api-inline-scope-switch"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'w-36',
      'md:col-start-2',
      'md:row-start-1',
      'md:justify-self-end',
      'xl:hidden'
    ]))
    const desktopScopeSwitch = document.querySelector('[data-testid="docs-api-desktop-scope-switch"]')
    expect(desktopScopeSwitch).toBeNull()
    expect(wrapper.get('[data-testid="docs-api-sidebar"]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'min-h-0',
      'shrink-0',
      'md:w-[21rem]',
      'md:shrink-0'
    ]))
    expect(wrapper.get('[data-testid="docs-api-sidebar"]').classes()).not.toContain('app-content-panel')
    expect(wrapper.get('[data-testid="docs-api-search-toolbar"]').classes()).toEqual(expect.arrayContaining([
      'px-0',
      'pt-0',
      'md:pt-3',
      'md:pb-4',
      'md:pl-4',
      'md:pr-0',
      'md:py-4'
    ]))
    expect(wrapper.get('[data-testid="docs-api-search-toolbar"]').classes()).not.toContain('pb-3')
    expect(wrapper.get('[data-testid="docs-api-search-toolbar"]').classes()).not.toContain('md:p-4')
    expect(wrapper.get('[data-testid="docs-api-search-toolbar"]').classes()).not.toContain('border-b')
    expect(wrapper.get('#docs-api-search').classes()).toContain('h-8')
    expect(refreshDocsButton(wrapper).classes()).toEqual(expect.arrayContaining(['hidden', 'md:inline-flex']))
    expect(wrapper.get('[data-testid="docs-api-inline-scope-tabs"]').classes()).toEqual(expect.arrayContaining([
      'h-8',
      'px-0.5',
      'py-px'
    ]))
    expect(wrapper.get('[data-testid="docs-api-nav-tabs"]').classes()).toEqual(expect.arrayContaining([
      'border-b',
      'md:rounded-t-md',
      'md:overflow-hidden'
    ]))
    expect(wrapper.get('[data-testid="docs-api-nav-card"]').classes()).toEqual(expect.arrayContaining([
      'app-content-panel',
      'min-h-0',
      'md:ml-4',
      'md:rounded-md'
    ]))
    expect(wrapper.get('[data-testid="docs-api-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      'max-h-[32vh]',
      'md:max-h-none',
      'md:flex-1',
      'md:pl-2'
    ]))
    expect(wrapper.get('[data-testid="docs-api-detail-pane"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'px-0',
      'py-3',
      'md:min-h-0',
      'md:overflow-y-auto',
      'md:pb-4',
      'md:pl-4',
      'md:pr-4',
      'md:pt-0',
      'xl:pb-4',
      'xl:pl-4',
      'xl:pr-4',
      'xl:pt-0'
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
    expect(wrapper.find('[data-testid="docs-api-response-code"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="docs-api-params-table-wrap"]').classes()).toContain('overflow-x-auto')
    expect(wrapper.get('[data-testid="docs-api-params-table-wrap"]').classes()).toContain('md:overflow-visible')
    expect(wrapper.get('[data-testid="docs-api-params-table-wrap"] table').classes()).toContain('md:min-w-0')
  })

  it('uses shared animated tabs for scope, navigation, and endpoint examples', async () => {
    const resizeObserverCallbacks: ResizeObserverCallback[] = []
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) {
        resizeObserverCallbacks.push(callback)
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    })

    const wrapper = await mountDocsApi()
    resizeObserverCallbacks.forEach(callback => callback([], {} as ResizeObserver))
    await flushPromises()

    const inlineScopeTabs = wrapper.get('[data-testid="docs-api-inline-scope-tabs"]')
    expect(inlineScopeTabs.findAll('[role="tab"]')).toHaveLength(2)
    expect(inlineScopeTabs.find('.hexlm-tabs-indicator').exists()).toBe(true)

    const desktopScopeTabs = document.querySelector('[data-testid="docs-api-desktop-scope-tabs"]')
    expect(desktopScopeTabs).toBeNull()

    const navigationTabs = wrapper.get('[data-testid="docs-api-nav-tab-list"]')
    expect(navigationTabs.findAll('[role="tab"]')).toHaveLength(2)
    expect(navigationTabs.find('.hexlm-tabs-indicator').exists()).toBe(true)

    await buttonByText(wrapper, '客户端登录').trigger('click')
    resizeObserverCallbacks.forEach(callback => callback([], {} as ResizeObserver))
    await flushPromises()
    const examples = wrapper.get('[data-testid="docs-api-endpoint-examples"]')
    expect(examples.get('[data-testid="docs-api-example-tab-request"]').attributes('role')).toBe('tab')
    expect(examples.get('[data-testid="docs-api-example-tab-success"]').attributes('role')).toBe('tab')
    expect(examples.find('.hexlm-tabs-indicator').exists()).toBe(true)
  })

  it('searches endpoints and switches selected endpoint', async () => {
    const wrapper = await mountDocsApi()

    expect(wrapper.find('label[for="docs-api-search"]').text()).toBe('搜索接口')
    expect(wrapper.find('#docs-api-search').exists()).toBe(true)
    expect(wrapper.get('#docs-api-search').classes()).toContain('app-control-panel')
    await inputByPlaceholder(wrapper, '搜索接口...').setValue('登录')

    expect(wrapper.text()).toContain('1 / 3')
    expect(wrapper.text()).toContain('客户端登录')

    await buttonByText(wrapper, '客户端登录').trigger('click')

    expect(wrapper.text()).toContain('使用账号密码登录')
    expect(wrapper.text()).toContain('/api/app/login')
    expect(wrapper.text()).toContain('请求字段')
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

  it('renders the bootstrap response schema as nested collapsible fields', async () => {
    const wrapper = await mountDocsApi()

    await buttonByText(wrapper, '返值解读').trigger('click')

    expect(wrapper.get('[data-testid="docs-api-return-overview"]').text()).toContain('应用启动时获取加密、更新和运行配置')
    expect(wrapper.get('[data-testid="docs-api-return-overview"]').text()).toContain('/api/app/config')
    expect(wrapper.get('[data-testid="docs-api-bootstrap-response-mode"]').text()).toContain('明文响应')
    const responseFields = wrapper.get('[data-testid="docs-api-return-response-fields"]')
    expect(responseFields.text()).toContain('data')
    expect(responseFields.text()).not.toContain('encryption_mode')
    expect(responseFields.get('thead tr').findAll('th')).toHaveLength(4)
    expect(responseFields.get('[data-testid="docs-api-response-field-help-code"]').attributes('aria-label')).toContain('100 表示成功')
    expect(responseFields.get('[data-testid="docs-api-response-field-icon-code"]').classes()).toEqual(expect.arrayContaining(['h-4', 'w-4']))
    expect(responseFields.get('[data-testid="docs-api-response-field-icon-message"]').classes()).toEqual(expect.arrayContaining(['h-4', 'w-4']))
    expect(responseFields.get('[data-testid="docs-api-response-field-icon-authorized"]').classes()).toEqual(expect.arrayContaining(['h-4', 'w-4']))

    await wrapper.get('[data-testid="docs-api-response-toggle-data"]').trigger('click')
    expect(responseFields.text()).toContain('encryption_mode')
    expect(responseFields.text()).toContain('system_announcements')
    expect(responseFields.findAll('[data-testid="docs-api-response-field-icon-message"]')).toHaveLength(1)
    expect(responseFields.text()).not.toContain('公告正文')

    await wrapper.get('[data-testid="docs-api-response-toggle-data.system_announcements"]').trigger('click')
    expect(responseFields.text()).toContain('公告正文')
    expect(responseFields.text()).not.toContain('要求')
    expect(responseFields.get('table').classes()).toContain('table-fixed')
    expect(wrapper.text()).not.toContain('请求头说明')
    expect(wrapper.text()).not.toContain('签名算法：HMAC-SHA256')
  })

  it('renders workflow links and navigates to the linked endpoint', async () => {
    const wrapper = await mountDocsApi()

    await buttonByText(wrapper, '客户端登录').trigger('click')

    const workflow = wrapper.get('[data-testid="docs-api-endpoint-workflow"]')
    expect(workflow.text()).toContain('前置接口')
    expect(workflow.text()).toContain('客户端配置')

    await workflow.find('button').trigger('click')

    expect(wrapper.get('[data-testid="docs-api-endpoint-header"]').text()).toContain('获取应用配置')
  })

  it('renders endpoint error guidance', async () => {
    const wrapper = await mountDocsApi()

    await buttonByText(wrapper, '客户端登录').trigger('click')

    const guidance = wrapper.get('[data-testid="docs-api-endpoint-error-guidance"]')
    expect(guidance.text()).toContain('常见失败')
    expect(guidance.text()).toContain('201')
    expect(guidance.text()).toContain('账号或密码不正确')
    expect(guidance.text()).toContain('核对凭据')
  })

  it('renders copyable endpoint examples and labels encrypted request data', async () => {
    const wrapper = await mountDocsApi()

    await buttonByText(wrapper, '客户端登录').trigger('click')

    const examples = wrapper.get('[data-testid="docs-api-endpoint-examples"]')
    expect(examples.text()).toContain('最小请求')
    expect(examples.text()).toContain('加密前业务 JSON')
    expect(examples.text()).toContain('demo_user')

    await examples.get('[data-testid="docs-api-example-tab-failure"]').trigger('click')
    expect(examples.text()).toContain('业务拒绝')
    expect(examples.text()).toContain('用户名或密码错误')
  })

  it('renders lifecycle labels in the endpoint list and detail', async () => {
    const wrapper = await mountDocsApi()

    expect(wrapper.get('[data-testid="docs-api-sidebar"]').text()).toContain('已废弃')

    await buttonByText(wrapper, '获取版本信息').trigger('click')

    const lifecycle = wrapper.get('[data-testid="docs-api-endpoint-lifecycle"]')
    expect(lifecycle.text()).toContain('始于 v3.5.0')
    expect(lifecycle.text()).toContain('已废弃')
    expect(lifecycle.text()).toContain('兼容旧版版本查询流程')
    expect(lifecycle.text()).toContain('获取客户端配置')
  })

  it('copies endpoint response', async () => {
    const wrapper = await mountDocsApi()

    await buttonByText(wrapper, '客户端登录').trigger('click')
    await buttonByText(wrapper, '返值解读').trigger('click')
    await buttonByText(wrapper, '复制').trigger('click')
    expect(writeText).toHaveBeenCalledWith('{"code":100,"data":{"token":"TOKEN"}}')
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
    expect(wrapper.find('label[for="docs-api-status-mapping-app"]').text()).toBe('选择应用查看映射')
    expect(wrapper.find('#docs-api-status-mapping-app').exists()).toBe(true)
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
    expect(wrapper.text()).toContain('请求头')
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
    expect(wrapper.find('label[for="docs-api-mapped-code"]').text()).toBe('映射状态码')
    await wrapper.find('input#docs-api-mapped-code').setValue('8100')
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
    expect(wrapper.text()).toContain('接口文档加载失败，请确认后端服务可用')

    await buttonByText(wrapper, '重新加载').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('获取应用配置')
    expect(wrapper.text()).toContain('请求头')
  })

  it('keeps cached api docs and recovers from stale refresh retry', async () => {
    const wrapper = await mountDocsApi()
    mockedDocsGet.mockRejectedValueOnce(new Error('refresh failed'))

    await refreshDocsButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('获取应用配置')
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的接口文档')
    expect(wrapper.text()).toContain('接口文档加载失败，请确认后端服务可用')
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
            path: '/api/app/health',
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
    expect(wrapper.text()).toContain('/api/app/health')
    expect(wrapper.text()).not.toContain('当前显示的是上次成功加载的接口文档')
    expect(wrapper.text()).not.toContain('接口文档加载失败，请确认后端服务可用')
    expect(toast.success).toHaveBeenCalledWith('接口文档已刷新')
  })
})
