import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import AppVersionManagementPanel from './AppVersionManagementPanel.vue'
import api from '@/lib/axios'
import type { AppVersion } from '@/types/version'

const copy = vi.hoisted(() => vi.fn())
const listWidth = vi.hoisted(() => ({ value: 0 }))
const wideScreen = vi.hoisted(() => ({ value: false }))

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
    put: vi.fn(),
    delete: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return {
    ...actual,
    useClipboard: () => ({ copy }),
    useElementSize: () => ({ width: ref(listWidth.value), height: ref(0) }),
    useMediaQuery: () => ref(wideScreen.value)
  }
})

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    name: 'Dialog',
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open"><slot /></div>'
  },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<h2><slot /></h2>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: {
    name: 'Select',
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<div><slot /></div>'
  },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<button type="button"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)
const mockedDelete = vi.mocked(api.delete)
const mockedPut = vi.mocked(api.put)

const LINE_FP = 'a1b2c3d4'.repeat(4)
const SAMPLE_KEY = btoa(String.fromCharCode(...Array.from({ length: 32 }, (_, i) => i)))

function version(overrides: Partial<AppVersion>): AppVersion {
  return {
    version_id: 'vr-aaaa-1111',
    app_id: 'line-1',
    version_number: '1.0.0',
    version_code: 100,
    public_key: 'hlmv1:first-key',
    status: 'active',
    platform: 'all',
    title: '',
    notes: '',
    download_url: '',
    digest: '',
    size_bytes: 0,
    min_version_code: 0,
    code_sign_fp: '',
    created_at: '2026-09-01T08:00:00Z',
    ...overrides
  }
}

const released = () => [
  version({ version_id: 'vr-bbbb-2222', version_number: '1.1.0', version_code: 110, platform: 'windows', title: 'Faster canvas', notes: 'Zoom is smoother.' }),
  version({ version_id: 'vr-aaaa-1111', version_number: '1.0.0', version_code: 100, status: 'revoked' })
]

async function mountPanel(items: AppVersion[] = released(), codeSignFp = '') {
  mockedGet.mockResolvedValue({ data: { items, code_sign_fp: codeSignFp } })
  const wrapper = mount(AppVersionManagementPanel, { props: { appId: 'line-1' }, attachTo: document.body })
  await flushPromises()
  return wrapper
}

function row(wrapper: ReturnType<typeof mount>, versionId: string) {
  return wrapper.get(`[data-testid="app-version-row"][data-version-id="${versionId}"]`)
}

// The confirm button is the last of a confirm dialog's action buttons.
function confirmButton(wrapper: ReturnType<typeof mount>, dialog: string) {
  const buttons = wrapper.get(`[data-testid="${dialog}-actions"]`).findAll('button')
  return buttons[buttons.length - 1]!
}

function codeInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('[data-testid="app-version-code-input"]')
}

async function openPublishDialog(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('[data-testid="app-version-open-publish"]').trigger('click')
}

describe('AppVersionManagementPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listWidth.value = 0
    wideScreen.value = false
    document.body.innerHTML = ''
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('lists the versions and suggests the next version code', async () => {
    const wrapper = await mountPanel()

    expect(mockedGet).toHaveBeenCalledWith('/apps/line-1/versions')
    expect(wrapper.get('[data-testid="app-version-count"]').text()).toBe('共 2 个')
    expect(row(wrapper, 'vr-bbbb-2222').get('[data-testid="app-version-status"]').text()).toBe('有效')
    expect(row(wrapper, 'vr-aaaa-1111').get('[data-testid="app-version-status"]').text()).toBe('已吊销')
    expect(row(wrapper, 'vr-bbbb-2222').get('[data-testid="app-version-meta"]').text()).toContain('Windows')
    expect(row(wrapper, 'vr-bbbb-2222').get('[data-testid="app-version-notes"]').text()).toBe('Zoom is smoother.')
    // An active version can be revoked; only a revoked one can be deleted.
    expect(row(wrapper, 'vr-bbbb-2222').find('[data-testid="app-version-revoke"]').exists()).toBe(true)
    expect(row(wrapper, 'vr-bbbb-2222').find('[data-testid="app-version-delete"]').exists()).toBe(false)
    expect(row(wrapper, 'vr-aaaa-1111').find('[data-testid="app-version-delete"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="app-version-publish-dialog"]').exists()).toBe(false)

    await openPublishDialog(wrapper)
    expect(codeInput(wrapper).element.value).toBe('111')
    expect(wrapper.get('[data-testid="app-version-code-hint"]').text()).toBe('须大于 110')
  })

  it('keeps cards on a narrow screen however wide the list is', async () => {
    listWidth.value = 640
    const wrapper = await mountPanel()

    expect(wrapper.get('[data-testid="app-version-list"]').attributes('data-layout')).toBe('card')
  })

  it('switches to a table with column heads on a wide screen when the list is wide enough', async () => {
    wideScreen.value = true
    listWidth.value = 480
    const narrow = await mountPanel()
    expect(narrow.get('[data-testid="app-version-list"]').attributes('data-layout')).toBe('card')
    narrow.unmount()

    listWidth.value = 640
    const wrapper = await mountPanel()

    expect(wrapper.get('[data-testid="app-version-open-publish"]').text()).toContain('发布新版')
    expect(wrapper.get('[data-testid="app-version-list"]').attributes('data-layout')).toBe('table')
    expect(wrapper.get('[data-testid="app-version-list-head"]').text()).toContain('发布时间')
    expect(row(wrapper, 'vr-bbbb-2222').get('[data-testid="app-version-title"]').text()).toContain('Faster canvas')
    expect(row(wrapper, 'vr-bbbb-2222').find('[data-testid="app-version-notes-mark"]').exists()).toBe(true)
    expect(row(wrapper, 'vr-bbbb-2222').get('[data-testid="app-version-revoke"]').find('svg').exists()).toBe(true)
    expect(row(wrapper, 'vr-bbbb-2222').get('[data-testid="app-version-revoke"]').text().trim()).toBe('')
    expect(row(wrapper, 'vr-aaaa-1111').get('[data-testid="app-version-delete"]').find('svg').exists()).toBe(true)
    expect(row(wrapper, 'vr-aaaa-1111').find('[data-testid="app-version-title"]').exists()).toBe(false)
  })

  it('copies the public key and the version id', async () => {
    const wrapper = await mountPanel()

    await row(wrapper, 'vr-bbbb-2222').get('[data-testid="app-version-copy-key"]').trigger('click')
    await row(wrapper, 'vr-bbbb-2222').get('[data-testid="app-version-id"]').trigger('click')

    expect(copy).toHaveBeenCalledWith('hlmv1:first-key')
    expect(copy).toHaveBeenCalledWith('vr-bbbb-2222')
    expect(toast.success).toHaveBeenCalledWith('已复制公钥')
    expect(toast.success).toHaveBeenCalledWith('已复制版本 ID')
  })

  it('checks the form before it asks for confirmation', async () => {
    const wrapper = await mountPanel()
    await openPublishDialog(wrapper)
    const publish = wrapper.get('[data-testid="app-version-publish"]')

    await publish.trigger('click')
    expect(toast.warning).toHaveBeenLastCalledWith('请输入版本号')
    expect(wrapper.get('[data-testid="app-version-number-input"]').attributes('aria-invalid')).toBe('true')

    await wrapper.get('[data-testid="app-version-number-input"]').setValue('1.2')
    await publish.trigger('click')
    expect(toast.warning).toHaveBeenLastCalledWith('版本号须为语义化版本，如 1.0.0')

    await wrapper.get('[data-testid="app-version-number-input"]').setValue('1.2.0')
    await codeInput(wrapper).setValue('110')
    await publish.trigger('click')
    expect(toast.warning).toHaveBeenLastCalledWith('版本码须大于 110，否则不会被识别为升级')
    expect(codeInput(wrapper).attributes('aria-invalid')).toBe('true')
    expect(wrapper.find('[data-testid="app-version-publish-confirm-dialog"]').exists()).toBe(false)
    expect(mockedPost).not.toHaveBeenCalled()
  })

  it('publishes after confirmation and suggests the following code', async () => {
    const wrapper = await mountPanel()
    mockedPost.mockResolvedValue({ data: version({ version_id: 'vr-cccc-3333', version_number: '1.2.0', version_code: 120 }) })

    await openPublishDialog(wrapper)
    await wrapper.get('[data-testid="app-version-number-input"]').setValue('1.2.0')
    await codeInput(wrapper).setValue('120')
    await wrapper.get('[data-testid="app-version-title-input"]').setValue(' Layers ')
    await wrapper.get('[data-testid="app-version-publish"]').trigger('click')

    const summary = wrapper.get('[data-testid="app-version-publish-summary"]').text()
    expect(summary).toContain('1.2.0')
    expect(summary).toContain('120')
    expect(summary).toContain('全平台')
    expect(summary).toContain('Layers')

    await confirmButton(wrapper, 'app-version-publish-confirm').trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/apps/line-1/versions', {
      version_number: '1.2.0',
      version_code: 120,
      platform: 'all',
      title: 'Layers',
      notes: ''
    })
    expect(toast.success).toHaveBeenCalledWith('已发布 1.2.0，可在列表里复制公钥')
    expect(wrapper.findAll('[data-testid="app-version-row"]')[0]!.attributes('data-version-id')).toBe('vr-cccc-3333')
    expect(wrapper.find('[data-testid="app-version-publish-confirm-dialog"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="app-version-publish-dialog"]').exists()).toBe(false)

    await openPublishDialog(wrapper)
    expect(wrapper.get<HTMLInputElement>('[data-testid="app-version-number-input"]').element.value).toBe('')
    expect(codeInput(wrapper).element.value).toBe('121')
  })

  it('keeps the form and marks the field when the server refuses the version', async () => {
    const wrapper = await mountPanel()
    mockedPost.mockRejectedValue({ response: { status: 409, data: { error: '该版本号已存在' } } })

    await openPublishDialog(wrapper)
    await wrapper.get('[data-testid="app-version-number-input"]').setValue('1.1.0')
    await wrapper.get('[data-testid="app-version-publish"]').trigger('click')
    await confirmButton(wrapper, 'app-version-publish-confirm').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('该版本号已存在')
    expect(wrapper.get<HTMLInputElement>('[data-testid="app-version-number-input"]').element.value).toBe('1.1.0')
    expect(wrapper.get('[data-testid="app-version-number-input"]').attributes('aria-invalid')).toBe('true')
  })

  it('revokes only after the version number is typed', async () => {
    const wrapper = await mountPanel()
    mockedPost.mockResolvedValue({ data: { version: version({ version_id: 'vr-bbbb-2222', version_number: '1.1.0', version_code: 110, status: 'revoked' }), ended_sessions: 3 } })

    await row(wrapper, 'vr-bbbb-2222').get('[data-testid="app-version-revoke"]').trigger('click')
    expect(wrapper.get('[data-testid="app-version-revoke-confirm-dialog"]').text()).toContain('该版本的在线会话立即作废，新登录被拒；不可恢复。')
    const revokeButton = () => confirmButton(wrapper, 'app-version-revoke-confirm')
    expect(revokeButton().attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="app-version-revoke-input"]').setValue('1.1.0')
    expect(revokeButton().attributes('disabled')).toBeUndefined()
    await revokeButton().trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/apps/versions/vr-bbbb-2222/revoke')
    expect(toast.success).toHaveBeenCalledWith('已吊销 1.1.0，结束在线会话 3 个')
    expect(row(wrapper, 'vr-bbbb-2222').get('[data-testid="app-version-status"]').text()).toBe('已吊销')
    expect(row(wrapper, 'vr-bbbb-2222').find('[data-testid="app-version-delete"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="app-version-revoke-confirm-dialog"]').exists()).toBe(false)
  })

  it('deletes a revoked version after confirmation', async () => {
    const wrapper = await mountPanel()
    mockedDelete.mockResolvedValue({ data: { message: '删除成功' } })

    await row(wrapper, 'vr-aaaa-1111').get('[data-testid="app-version-delete"]').trigger('click')
    expect(wrapper.get('[data-testid="app-version-delete-confirm-dialog"]').text()).toContain('删除后，仍在用这个版本的客户端收不到升级提示；平时建议只吊销。')
    await confirmButton(wrapper, 'app-version-delete-confirm').trigger('click')
    await flushPromises()

    expect(mockedDelete).toHaveBeenCalledWith('/apps/versions/vr-aaaa-1111')
    expect(toast.deleted).toHaveBeenCalledWith('版本 1.0.0 已删除')
    expect(wrapper.find('[data-version-id="vr-aaaa-1111"]').exists()).toBe(false)
  })

  it('shows the empty state and a first-load error with retry', async () => {
    const empty = await mountPanel([])
    expect(empty.get('[data-testid="app-version-empty"]').text()).toContain('还没有发布版本')
    await openPublishDialog(empty)
    expect(codeInput(empty).element.value).toBe('1')
    expect(empty.find('[data-testid="app-version-code-hint"]').exists()).toBe(false)
    empty.unmount()

    mockedGet.mockRejectedValueOnce({ response: { status: 500, data: { error: '获取版本列表失败' } } })
    const failed = mount(AppVersionManagementPanel, { props: { appId: 'line-1' }, attachTo: document.body })
    await flushPromises()
    expect(failed.text()).toContain('版本列表暂时不可用')
    expect(failed.text()).toContain('获取版本列表失败')

    mockedGet.mockResolvedValue({ data: { items: released() } })
    await failed.findAll('button').find(button => button.text().includes('重新加载'))!.trigger('click')
    await flushPromises()
    expect(failed.findAll('[data-testid="app-version-row"]')).toHaveLength(2)
  })

  it('starts over when the line changes', async () => {
    const wrapper = await mountPanel()
    await openPublishDialog(wrapper)
    await wrapper.get('[data-testid="app-version-title-input"]').setValue('Draft')
    mockedGet.mockResolvedValue({ data: { items: [] } })

    await wrapper.setProps({ appId: 'line-2' })
    await flushPromises()

    expect(mockedGet).toHaveBeenLastCalledWith('/apps/line-2/versions')
    expect(wrapper.find('[data-testid="app-version-row"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="app-version-publish-dialog"]').exists()).toBe(false)
    await openPublishDialog(wrapper)
    expect(wrapper.get<HTMLInputElement>('[data-testid="app-version-title-input"]').element.value).toBe('')
    expect(codeInput(wrapper).element.value).toBe('1')
  })
})

// jsdom's File has no arrayBuffer(); browsers do.
function testFile(content: string, name: string) {
  return Object.assign(new File([content], name), { arrayBuffer: async () => new TextEncoder().encode(content).buffer })
}

describe('AppVersionManagementPanel code signing', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listWidth.value = 0
    wideScreen.value = false
    document.body.innerHTML = ''
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('warns while no key is registered and registers one', async () => {
    const wrapper = await mountPanel()
    expect(wrapper.get('[data-testid="app-code-sign-missing"]').text()).toContain('还没登记代码签名公钥')
    await openPublishDialog(wrapper)
    expect(wrapper.get('[data-testid="app-version-manifest-notice"]').attributes('data-key-missing')).toBe('true')
    mockedPut.mockResolvedValue({ data: { code_sign_fp: LINE_FP, previous_fp: '' } })

    await wrapper.get('[data-testid="app-code-sign-edit"]').trigger('click')
    const submit = () => wrapper.get('[data-testid="code-sign-key-submit"]')
    expect(submit().attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="code-sign-key-input"]').setValue('not a key')
    expect(wrapper.find('[data-testid="code-sign-key-invalid"]').exists()).toBe(true)
    await wrapper.get('[data-testid="code-sign-key-input"]').setValue(SAMPLE_KEY)
    await flushPromises()
    expect(wrapper.get('[data-testid="code-sign-key-fingerprint"]').text()).toMatch(/指纹 [0-9a-f]{32}/)
    await submit().trigger('click')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('/apps/line-1/code-sign-key', { public_key: SAMPLE_KEY, confirm: '' })
    expect(toast.success).toHaveBeenCalledWith('已登记代码签名公钥')
    expect(wrapper.get('[data-testid="app-code-sign-fingerprint"]').text()).toContain(LINE_FP)
    expect(wrapper.get('[data-testid="app-version-manifest-notice"]').attributes('data-key-missing')).toBeUndefined()
    expect(wrapper.find('[data-testid="code-sign-key-dialog"]').exists()).toBe(false)
  })

  it('asks for the start of the current fingerprint before replacing the key', async () => {
    const wrapper = await mountPanel(released(), LINE_FP)
    await wrapper.get('[data-testid="app-code-sign-edit"]').trigger('click')
    expect(wrapper.get('[data-testid="code-sign-key-warning"]').text()).toContain('不再自动升级')

    await wrapper.get('[data-testid="code-sign-key-input"]').setValue(SAMPLE_KEY)
    const submit = wrapper.get('[data-testid="code-sign-key-submit"]')
    expect(submit.attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="code-sign-key-confirm"]').setValue(LINE_FP.slice(0, 8).toUpperCase())
    expect(submit.attributes('disabled')).toBeUndefined()
    mockedPut.mockResolvedValue({ data: { code_sign_fp: 'f'.repeat(32), previous_fp: LINE_FP } })
    await submit.trigger('click')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('/apps/line-1/code-sign-key', { public_key: SAMPLE_KEY, confirm: LINE_FP.slice(0, 8).toUpperCase() })
    expect(toast.success).toHaveBeenCalledWith('已更换代码签名公钥')
  })

  it('shows whether each active version is offered and which can take a manifest', async () => {
    const wrapper = await mountPanel([
      version({ version_id: 'vr-dddd-4444', version_number: '1.3.0', version_code: 130, code_sign_fp: LINE_FP, download_url: 'https://cdn.example.com/1.3.0.exe', size_bytes: 2048 }),
      version({ version_id: 'vr-cccc-3333', version_number: '1.2.0', version_code: 120, code_sign_fp: LINE_FP }),
      version({ version_id: 'vr-bbbb-2222', version_number: '1.1.0', version_code: 110, code_sign_fp: 'e'.repeat(32) }),
      version({ version_id: 'vr-aaaa-1111', version_number: '1.0.0', version_code: 100, status: 'revoked', code_sign_fp: LINE_FP }),
    ], LINE_FP)

    const push = (id: string) => row(wrapper, id).find('[data-testid="app-version-push"]')
    expect(push('vr-dddd-4444').attributes('data-push-state')).toBe('ready')
    expect(push('vr-dddd-4444').text()).toBe('可推送')
    expect(push('vr-cccc-3333').attributes('data-push-state')).toBe('missing')
    expect(push('vr-bbbb-2222').attributes('data-push-state')).toBe('blocked')
    expect(push('vr-aaaa-1111').exists()).toBe(false)
    expect(row(wrapper, 'vr-dddd-4444').find('[data-testid="app-version-manifest"]').exists()).toBe(true)
    expect(row(wrapper, 'vr-cccc-3333').find('[data-testid="app-version-manifest"]').exists()).toBe(true)
    expect(row(wrapper, 'vr-bbbb-2222').find('[data-testid="app-version-manifest"]').exists()).toBe(false)
  })

  it('checks a manifest before handing it in', async () => {
    const target = version({ version_id: 'vr-cccc-3333', version_number: '1.2.0', version_code: 120, platform: 'windows', code_sign_fp: LINE_FP })
    const wrapper = await mountPanel([target], LINE_FP)
    await row(wrapper, 'vr-cccc-3333').get('[data-testid="app-version-manifest"]').trigger('click')
    expect(wrapper.get('[data-testid="version-manifest-command"]').text())
      .toBe('hexlm-codesign sign -software line-1 -version vr-cccc-3333 -number 1.2.0 -code 120 -platform windows -url <下载直链> -package <安装包>')
    expect(wrapper.get('[data-testid="version-manifest-submit"]').attributes('disabled')).toBeDefined()

    mockedPost.mockResolvedValueOnce({ data: { download_url: 'https://cdn.example.com/1.2.0.exe', size_bytes: 2048, digest: 'ab'.repeat(32), min_version_code: 0 } })
    const choose = async (testId: string, content: string, name: string) => {
      const input = wrapper.get<HTMLInputElement>(`[data-testid="${testId}"]`)
      Object.defineProperty(input.element, 'files', { value: [testFile(content, name)], configurable: true })
      await input.trigger('change')
      await flushPromises()
    }
    await choose('version-manifest-file', '{"format":"hexlm-manifest-1"}', 'manifest.json')
    expect(mockedPost).not.toHaveBeenCalled()
    await choose('version-manifest-sig', 'c2lnbmF0dXJl\n', 'manifest.sig')

    expect(mockedPost).toHaveBeenCalledWith('/apps/versions/vr-cccc-3333/manifest/check', {
      manifest: btoa('{"format":"hexlm-manifest-1"}'), manifest_sig: 'c2lnbmF0dXJl',
    })
    expect(wrapper.get('[data-testid="version-manifest-checked"]').text()).toContain('https://cdn.example.com/1.2.0.exe')
    expect(wrapper.get('[data-testid="version-manifest-checked"]').text()).toContain('不限')

    mockedPost.mockResolvedValueOnce({ data: { ...target, download_url: 'https://cdn.example.com/1.2.0.exe', size_bytes: 2048 } })
    await wrapper.get('[data-testid="version-manifest-submit"]').trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenLastCalledWith('/apps/versions/vr-cccc-3333/manifest', {
      manifest: btoa('{"format":"hexlm-manifest-1"}'), manifest_sig: 'c2lnbmF0dXJl',
    })
    expect(toast.success).toHaveBeenCalledWith('已交 1.2.0 的清单')
    expect(row(wrapper, 'vr-cccc-3333').get('[data-testid="app-version-push"]').attributes('data-push-state')).toBe('ready')
    expect(wrapper.find('[data-testid="version-manifest-dialog"]').exists()).toBe(false)
  })

  it('shows why a manifest is refused and keeps the hand-in closed', async () => {
    const wrapper = await mountPanel([version({ version_id: 'vr-cccc-3333', code_sign_fp: LINE_FP })], LINE_FP)
    await row(wrapper, 'vr-cccc-3333').get('[data-testid="app-version-manifest"]').trigger('click')
    mockedPost.mockRejectedValueOnce({ response: { status: 400, data: { error: '清单签名验不过，请用本线登记的代码签名私钥签' } } })
    for (const [testId, name] of [['version-manifest-file', 'manifest.json'], ['version-manifest-sig', 'manifest.sig']]) {
      const input = wrapper.get<HTMLInputElement>(`[data-testid="${testId}"]`)
      Object.defineProperty(input.element, 'files', { value: [testFile('x', name!)], configurable: true })
      await input.trigger('change')
      await flushPromises()
    }
    expect(wrapper.get('[data-testid="version-manifest-error"]').text()).toBe('清单签名验不过，请用本线登记的代码签名私钥签')
    expect(wrapper.get('[data-testid="version-manifest-submit"]').attributes('disabled')).toBeDefined()
  })

  it('suggests the next code of the chosen platform', async () => {
    const wrapper = await mountPanel([
      version({ version_id: 'vr-bbbb-2222', version_number: '1.1.0', version_code: 110, platform: 'windows' }),
      version({ version_id: 'vr-aaaa-1111', version_number: '1.0.0', version_code: 100, platform: 'all' }),
    ])
    await openPublishDialog(wrapper)
    expect(wrapper.get('[data-testid="app-version-code-hint"]').text()).toBe('须大于 110')

    // macOS counts its own builds and those for all platforms.
    wrapper.findComponent({ name: 'Select' }).vm.$emit('update:modelValue', 'macos')
    await flushPromises()
    expect(wrapper.get('[data-testid="app-version-code-hint"]').text()).toBe('须大于 100')
    expect(codeInput(wrapper).element.value).toBe('101')
  })
})