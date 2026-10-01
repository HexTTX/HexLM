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
  DialogDescription: { template: '<div><slot /></div>' }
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

async function mountPanel(items: AppVersion[] = released()) {
  mockedGet.mockResolvedValue({ data: { items } })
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

    expect(wrapper.get('[data-testid="app-version-list"]').attributes('data-layout')).toBe('table')
    expect(wrapper.get('[data-testid="app-version-list-head"]').text()).toContain('发布时间')
    expect(row(wrapper, 'vr-bbbb-2222').get('[data-testid="app-version-title"]').text()).toContain('Faster canvas')
    expect(row(wrapper, 'vr-bbbb-2222').find('[data-testid="app-version-notes-mark"]').exists()).toBe(true)
    expect(row(wrapper, 'vr-aaaa-1111').get('[data-testid="app-version-title"]').text()).toBe('—')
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
    expect(wrapper.get<HTMLInputElement>('[data-testid="app-version-number-input"]').element.value).toBe('')
    expect(codeInput(wrapper).element.value).toBe('121')
    expect(wrapper.find('[data-testid="app-version-publish-confirm-dialog"]').exists()).toBe(false)
  })

  it('keeps the form and marks the field when the server refuses the version', async () => {
    const wrapper = await mountPanel()
    mockedPost.mockRejectedValue({ response: { status: 409, data: { error: '该版本号已存在' } } })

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
    await wrapper.get('[data-testid="app-version-title-input"]').setValue('Draft')
    mockedGet.mockResolvedValue({ data: { items: [] } })

    await wrapper.setProps({ appId: 'line-2' })
    await flushPromises()

    expect(mockedGet).toHaveBeenLastCalledWith('/apps/line-2/versions')
    expect(wrapper.find('[data-testid="app-version-row"]').exists()).toBe(false)
    expect(wrapper.get<HTMLInputElement>('[data-testid="app-version-title-input"]').element.value).toBe('')
    expect(codeInput(wrapper).element.value).toBe('1')
  })
})
