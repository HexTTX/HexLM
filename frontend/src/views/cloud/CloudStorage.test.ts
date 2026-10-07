import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import CloudStorage from './CloudStorage.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import { formatHostedBytes, MEGABYTE, type DataHostOverview, type DataHostUsage } from '@/types/dataHost'

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }

vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogDescription: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

const mockedGet = vi.mocked(api.get)
const mockedPut = vi.mocked(api.put)
const mockedDelete = vi.mocked(api.delete)

const limits = { max_file_bytes: 10 * MEGABYTE, max_user_bytes: 50 * MEGABYTE, max_user_objects: 100, max_line_bytes: 2048 * MEGABYTE }

function person(id: string, name: string | null, used: number, count: number): DataHostUsage {
  return {
    end_user_id: id,
    user: name === null ? null : {
      id, app_id: 'app-1', mode: 'account', user_name: name, email_masked: '', phone_masked: '', dog_serial: null, level: 1,
      created_at: '2026-09-01T00:00:00Z', last_seen_at: null, state: 'active', held: false,
      entitlement: { expires_at: null, active_tier: '', permanent: false, coin_balance: 0, freeze_until: null, trial_grant: false, active_edition_id: null },
      oauth_bindings: [], account_login_open: true
    },
    used_bytes: used,
    object_count: count,
    last_uploaded_at: '2026-10-06T09:05:00'
  }
}

function overview(quota: number | null, users: DataHostUsage[] = []): DataHostOverview {
  return {
    config: quota === null ? null : { per_user_bytes: quota, updated_at: '2026-10-07T08:00:00Z' },
    limits,
    used_bytes: users.reduce((sum, user) => sum + user.used_bytes, 0),
    object_count: users.reduce((sum, user) => sum + user.object_count, 0),
    user_count: users.length,
    users
  }
}

const objects = [
  { object_id: 'o-1', app_id: 'app-1', end_user_id: 'u-1', key: 'saves/slot1.dat', size_bytes: 3 * MEGABYTE, uploaded_at: '2026-10-06T09:05:00Z' },
  { object_id: 'o-2', app_id: 'app-1', end_user_id: 'u-1', key: 'config.json', size_bytes: 2048, uploaded_at: '2026-10-05T09:05:00Z' }
]

function mockResponses(current: DataHostOverview) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/cloud/storage') return { data: structuredClone(current) }
    if (url === '/cloud/storage/users/u-1/objects') return { data: { items: objects.map(item => ({ ...item })) } }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedPut.mockResolvedValue({ data: {} })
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
  const wrapper = mount(CloudStorage, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function buttonWithText(text: string) {
  const button = Array.from(document.querySelectorAll('button')).find(element => element.textContent?.trim() === text)
  if (!button) throw new Error(`no button "${text}"`)
  return button
}

describe('CloudStorage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses(overview(null))
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
    vi.useRealTimers()
  })

  it('writes sizes with one decimal at most', () => {
    expect(formatHostedBytes(0)).toBe('0 B')
    expect(formatHostedBytes(2048)).toBe('2 KB')
    expect(formatHostedBytes(12.34 * MEGABYTE)).toBe('12.3 MB')
    expect(formatHostedBytes(2048 * MEGABYTE)).toBe('2 GB')
  })

  it('asks nothing without a line', async () => {
    setupStores(null)
    const wrapper = await mountPage()

    expect(mockedGet).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="cloud-storage-empty-lines"]').text()).toContain('还没有软件线，请先创建应用')
  })

  it('turns data hosting on with a quota per person', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/cloud/storage', { params: { app_id: 'app-1' } })
    expect(wrapper.get('[data-testid="cloud-storage-empty-off"]').text()).toContain('还没开数据托管')
    expect(wrapper.get('[data-testid="data-host-quota-hint"]').text()).toContain('单文件最大 10 MB，每人最多 100 个文件，全线合计 2 GB')
    expect((wrapper.get('[data-testid="data-host-quota-input"]').element as HTMLInputElement).value).toBe('50')

    await wrapper.get('[data-testid="data-host-quota-input"]').setValue('51')
    await wrapper.get('[data-testid="data-host-quota-form"]').trigger('submit')
    expect(toast.warning).toHaveBeenCalledWith('每人额度填 1 到 50 之间的整数')
    expect(mockedPut).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="data-host-quota-input"]').setValue('20')
    await wrapper.get('[data-testid="data-host-quota-form"]').trigger('submit')
    await flushPromises()
    expect(mockedPut).toHaveBeenCalledWith('/cloud/storage/quota', { app_id: 'app-1', per_user_bytes: 20 * MEGABYTE })
    expect(toast.success).toHaveBeenCalledWith('已开启')
  })

  it('shows the quota and who keeps what, most used first', async () => {
    setupStores('app-1')
    mockResponses(overview(10 * MEGABYTE, [person('u-1', 'alice', 12.4 * MEGABYTE, 2), person('u-2', null, MEGABYTE, 1)]))
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="data-host-quota-per-user"]').text()).toBe('10 MB')
    expect(wrapper.get('[data-testid="data-host-quota-line"]').text()).toBe('13.4 MB / 2 GB')
    const rows = wrapper.findAll('[data-testid="data-host-user-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.get('[data-testid="data-host-user-name"]').text()).toBe('alice')
    expect(rows[0]!.get('[data-testid="data-host-user-meta"]').text()).toContain('2 个文件')
    // Past a quota the owner lowered, the usage turns to the warning colour.
    expect(rows[0]!.get('[data-testid="data-host-user-used"]').text()).toBe('12.4 MB / 10 MB')
    expect(rows[0]!.get('[data-testid="data-host-user-used"]').classes()).toContain('text-warning')
    expect(rows[1]!.get('[data-testid="data-host-user-name"]').text()).toBe('已注销的用户')
    expect(document.querySelector('[data-testid="cloud-storage-footer-count"]')?.textContent).toContain('共 2 人，已用 13.4 MB')
  })

  it('lists one person\'s files and deletes one without ever reading it', async () => {
    setupStores('app-1')
    mockResponses(overview(50 * MEGABYTE, [person('u-1', 'alice', 3 * MEGABYTE + 2048, 2)]))
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="data-host-user-open"]').trigger('click')
    await flushPromises()
    expect(mockedGet).toHaveBeenCalledWith('/cloud/storage/users/u-1/objects', { params: { app_id: 'app-1' } })
    expect(document.querySelector('[data-testid="data-host-files-title"]')?.textContent).toBe('alice')
    expect(document.querySelector('[data-testid="data-host-files-meta"]')?.textContent).toContain('2 个文件 · 已用 3 MB')
    const keys = Array.from(document.querySelectorAll('[data-testid="data-host-file-key"]')).map(element => element.textContent)
    expect(keys).toEqual(['saves/slot1.dat', 'config.json'])
    expect(document.querySelector('[data-testid="data-host-files-dialog"]')?.textContent).not.toContain('下载')

    ;(document.querySelectorAll('[data-testid="data-host-file-delete"]')[0] as HTMLButtonElement).click()
    await flushPromises()
    expect(document.querySelector('[data-testid="data-host-file-delete-dialog"]')?.textContent).toContain('用户那边也取不回')
    buttonWithText('删除').click()
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('/cloud/storage/objects/o-1')
  })

  it('edits and turns off the quota', async () => {
    setupStores('app-1')
    mockResponses(overview(50 * MEGABYTE, [person('u-1', 'alice', MEGABYTE, 1)]))
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="data-host-quota-edit"]').trigger('click')
    expect((wrapper.get('[data-testid="data-host-quota-input"]').element as HTMLInputElement).value).toBe('50')
    await wrapper.get('[data-testid="data-host-quota-input"]').setValue('30')
    await wrapper.get('[data-testid="data-host-quota-form"]').trigger('submit')
    await flushPromises()
    expect(mockedPut).toHaveBeenCalledWith('/cloud/storage/quota', { app_id: 'app-1', per_user_bytes: 30 * MEGABYTE })
    expect(toast.success).toHaveBeenCalledWith('已保存')

    ;(document.querySelector('[data-testid="data-host-quota-disable"]') as HTMLButtonElement).click()
    await flushPromises()
    expect(document.querySelector('[data-testid="cloud-storage-disable-dialog"]')?.textContent).toContain('已存的文件留着')
    buttonWithText('关闭').click()
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('/cloud/storage/quota', { params: { app_id: 'app-1' } })
  })

  it('searches people on the server and says when the cloud switch is off', async () => {
    vi.useFakeTimers()
    setupStores('app-1', false)
    mockResponses(overview(50 * MEGABYTE))
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="cloud-storage-cloud-off"]').text()).toContain('终端存取不了文件')
    expect(wrapper.get('[data-testid="cloud-storage-empty"]').text()).toContain('还没有用户存文件')
    await wrapper.get('#cloud-storage-search').setValue('ali')
    vi.advanceTimersByTime(300)
    await flushPromises()
    expect(mockedGet).toHaveBeenLastCalledWith('/cloud/storage', { params: { app_id: 'app-1', q: 'ali' } })
    expect(wrapper.get('[data-testid="cloud-storage-empty-filtered"]').text()).toContain('没有符合条件的用户')
  })
})
