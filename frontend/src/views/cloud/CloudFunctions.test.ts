import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import CloudFunctions from './CloudFunctions.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import { splitFailure, type CloudFunction, type FuncAccount } from '@/types/cloudFunction'

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }

vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], template: '<div><slot /></div>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span />' }
}))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)
const mockedPut = vi.mocked(api.put)
const mockedDelete = vi.mocked(api.delete)

const account: FuncAccount = {
  provider: 'aliyun', key_id_masked: 'LTAI5t****8Q2', secret_tail: 'alue',
  role_arn: 'acs:ram::1234567890:role/hexlm-fc', updated_at: '2026-10-01T08:00:00Z'
}

const functions: CloudFunction[] = [
  {
    id: 'f-1', app_id: 'app-1', function_id: 'render-pdf', region: 'cn-hangzhou', function_name: 'render_pdf', required_feat: 'pro',
    last_failure: 'NoPermission You are not authorized to do this action.', last_failed_at: '2026-10-06T09:05:00',
    created_at: '2026-10-01T08:00:00Z', updated_at: '2026-10-01T08:00:00Z'
  },
  {
    id: 'f-2', app_id: 'app-1', function_id: 'ocr', region: 'cn-shanghai', function_name: 'ocr', required_feat: '',
    last_failure: '', last_failed_at: null, created_at: '2026-10-01T08:00:00Z', updated_at: '2026-10-01T08:00:00Z'
  }
]

function mockResponses(current: FuncAccount | null = account, items: CloudFunction[] = functions, max = 100) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/cloud/functions') return { data: { account: current, items: items.map(item => ({ ...item })), max_functions: max } }
    if (url === '/lines/app-1/feat-codes') return { data: { feat_codes: ['export', 'pro'] } }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedPost.mockResolvedValue({ data: {} })
  mockedPut.mockResolvedValue({ data: { ...account } })
  mockedDelete.mockResolvedValue({ data: {} })
}

function setupStores(appId: string | null, cloudEnabled = true) {
  useUserStore().setLogin('admin-token', { username: 'admin', role: 'admin' })
  const store = useAppStore()
  store.apps = appId ? [{ app_id: appId, name: 'Line', status: 'active', cloud_enabled: cloudEnabled }] : []
  store.setCurrentApp(appId)
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(CloudFunctions, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function createButton() {
  return document.querySelector('[data-testid="cloud-functions-desktop-create-button"]') as HTMLButtonElement
}

function buttonWithText(text: string) {
  const button = Array.from(document.querySelectorAll('button')).find(element => element.textContent?.trim() === text)
  if (!button) throw new Error(`no button "${text}"`)
  return button
}

describe('CloudFunctions', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('splits the stored failure into the vendor code and its message', () => {
    expect(splitFailure('NoPermission You are not authorized.')).toEqual({ code: 'NoPermission', message: 'You are not authorized.' })
    expect(splitFailure('Unreachable')).toEqual({ code: 'Unreachable', message: '' })
  })

  it('asks nothing without a line', async () => {
    setupStores(null)
    const wrapper = await mountPage()

    expect(mockedGet).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="cloud-functions-empty-lines"]').text()).toContain('还没有软件线，请先创建应用')
  })

  it('offers the account form first and keeps functions closed until it is saved', async () => {
    setupStores('app-1')
    mockResponses(null, [])
    const wrapper = await mountPage()

    expect(wrapper.find('[data-testid="func-account-form"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="func-account-hint"]').text()).toContain('15 分钟到期的临时凭证')
    expect(wrapper.get('[data-testid="cloud-functions-empty-account"]').text()).toContain('先配阿里云账号，再添加函数')
    expect(createButton().disabled).toBe(true)

    await wrapper.get('[data-testid="func-account-key-id"]').setValue('LTAI5tAbCdEfGh8Q2')
    await wrapper.get('[data-testid="func-account-role"]').setValue('acs:ram::1234567890:role/hexlm-fc')
    await wrapper.get('[data-testid="func-account-form"]').trigger('submit')
    expect(toast.warning).toHaveBeenCalledWith('请填写 AccessKey Secret')
    expect(mockedPut).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="func-account-secret"]').setValue('s3cret-value')
    await wrapper.get('[data-testid="func-account-form"]').trigger('submit')
    await flushPromises()
    expect(mockedPut).toHaveBeenCalledWith('/cloud/functions/account', {
      app_id: 'app-1', key_id: 'LTAI5tAbCdEfGh8Q2', key_secret: 's3cret-value', role_arn: 'acs:ram::1234567890:role/hexlm-fc'
    })
    expect(wrapper.find('[data-testid="func-account-form"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="func-account-secret-tail"]').text()).toBe('已设置 · alue')
    expect(wrapper.get('[data-testid="cloud-functions-empty"]').text()).toContain('还没有函数')
    expect(createButton().disabled).toBe(false)
  })

  it('shows the saved account and edits it with a blank secret kept', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="func-account-key-masked"]').text()).toBe('LTAI5t****8Q2')
    expect(wrapper.get('[data-testid="func-account-role-arn"]').text()).toBe('acs:ram::1234567890:role/hexlm-fc')
    await wrapper.get('[data-testid="func-account-edit"]').trigger('click')
    expect((wrapper.get('[data-testid="func-account-role"]').element as HTMLInputElement).value).toBe('acs:ram::1234567890:role/hexlm-fc')
    expect(wrapper.get('[data-testid="func-account-secret"]').attributes('placeholder')).toBe('留空不改')
    await wrapper.get('[data-testid="func-account-key-id"]').setValue('LTAI5tAbCdEfGh8Q2')
    await wrapper.get('[data-testid="func-account-form"]').trigger('submit')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('/cloud/functions/account', {
      app_id: 'app-1', key_id: 'LTAI5tAbCdEfGh8Q2', key_secret: '', role_arn: 'acs:ram::1234567890:role/hexlm-fc'
    })
  })

  it('tests the account: success is a toast, a refusal stays in the card', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    mockedPost.mockResolvedValueOnce({ data: { ok: true, expires_at: '2026-10-07T08:15:00Z' } })
    await wrapper.get('[data-testid="func-account-test"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenCalledWith('/cloud/functions/account/test', { app_id: 'app-1' })
    expect(toast.success).toHaveBeenCalledWith('换发成功，凭证 15 分钟后到期')
    expect(wrapper.find('[data-testid="func-account-failure"]').exists()).toBe(false)

    mockedPost.mockResolvedValueOnce({ data: { ok: false, error_code: 'SignatureDoesNotMatch', message: 'The request signature does not conform.' } })
    await wrapper.get('[data-testid="func-account-test"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="func-account-failure-code"]').text()).toBe('SignatureDoesNotMatch')
    expect(wrapper.get('[data-testid="func-account-failure"]').text()).toContain('The request signature does not conform.')
    expect(toast.error).not.toHaveBeenCalled()
  })

  it('rotates only the secret', async () => {
    setupStores('app-1')
    mockedPost.mockResolvedValue({ data: { ...account, secret_tail: 'cret' } })
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="func-account-rotate"]').trigger('click')
    await wrapper.get('[data-testid="func-rotate-secret"]').setValue('n3w-secret')
    await wrapper.get('[data-testid="func-rotate-body"]').trigger('submit')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/cloud/functions/account/rotate', { app_id: 'app-1', key_secret: 'n3w-secret' })
    expect(wrapper.get('[data-testid="func-account-secret-tail"]').text()).toBe('已设置 · cret')
    expect(wrapper.find('[data-testid="func-rotate-dialog"]').exists()).toBe(false)
  })

  it('lists functions with their lock, location and last failure', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    const rows = wrapper.findAll('[data-testid="func-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.get('[data-testid="func-row-id"]').text()).toBe('render-pdf')
    expect(rows[0]!.get('[data-testid="func-row-lock"]').text()).toBe('pro')
    expect(rows[0]!.get('[data-testid="func-row-location"]').text()).toBe('cn-hangzhou · render_pdf')
    expect(rows[0]!.get('[data-testid="func-row-failure"]').text()).toContain('上次失败 NoPermission · 10-06 09:05')
    expect(rows[1]!.find('[data-testid="func-row-lock"]').exists()).toBe(false)
    expect(rows[1]!.find('[data-testid="func-row-failure"]').exists()).toBe(false)
    expect(document.querySelector('[data-testid="cloud-functions-footer-count"]')?.textContent).toContain('共 2 个，上限 100')
  })

  it('adds a function, refusing a malformed identifier first', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    createButton().click()
    await flushPromises()
    expect(wrapper.get('[data-testid="func-form-dialog"]').text()).toContain('客户端按函数标识要凭证')
    await wrapper.get('[data-testid="func-form-id"]').setValue('has space')
    await wrapper.get('[data-testid="func-form-body"]').trigger('submit')
    expect(toast.warning).toHaveBeenCalledWith('函数标识只收字母、数字、下划线与连字符，最多 64 个字符')
    expect(mockedPost).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="func-form-id"]').setValue('thumb')
    await wrapper.get('[data-testid="func-form-region"]').setValue('cn-beijing')
    await wrapper.get('[data-testid="func-form-name"]').setValue('make_thumb')
    await wrapper.get('[data-testid="func-form-body"]').trigger('submit')
    await flushPromises()
    expect(mockedPost).toHaveBeenCalledWith('/cloud/functions', {
      app_id: 'app-1', function_id: 'thumb', region: 'cn-beijing', function_name: 'make_thumb', required_feat: ''
    })
    expect(toast.success).toHaveBeenCalledWith('已添加')
  })

  it('edits a function without renaming it', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.findAll('[data-testid="func-row-edit"]')[0]!.trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="func-form-id"]').attributes('readonly')).toBeDefined()
    expect(wrapper.get('[data-testid="func-form-dialog"]').text()).toContain('export')
    await wrapper.get('[data-testid="func-form-name"]').setValue('render_v2')
    await wrapper.get('[data-testid="func-form-body"]').trigger('submit')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('/cloud/functions/f-1', { region: 'cn-hangzhou', function_name: 'render_v2', required_feat: 'pro' })
  })

  it('deletes a function after a plain confirmation', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.findAll('[data-testid="func-row-delete"]')[1]!.trigger('click')
    await flushPromises()
    expect(document.querySelector('[data-testid="cloud-functions-delete-dialog"]')?.textContent).toContain('已发出的在到期前照常能用')
    buttonWithText('删除').click()
    await flushPromises()

    expect(mockedDelete).toHaveBeenCalledWith('/cloud/functions/f-2')
  })

  it('says when the cloud switch is off and stops new functions at the cap', async () => {
    setupStores('app-1', false)
    mockResponses(account, functions, 2)
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="cloud-functions-cloud-off"]').text()).toContain('终端要不到函数凭证')
    expect(createButton().disabled).toBe(true)
  })
})
