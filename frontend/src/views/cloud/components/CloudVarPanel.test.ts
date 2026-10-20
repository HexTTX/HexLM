import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import CloudVarPanel from './CloudVarPanel.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { CloudVar } from '@/types/cloudVar'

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

const entries: CloudVar[] = [
  { entry_id: 'v-1', key: 'ad.home', value: '{"text":"双十一特惠","img":"https://cdn.example.com/a.png"}', required_feat: 'pro', note: '首页广告位', updated_at: '2026-10-01T08:00:00Z' },
  { entry_id: 'v-2', key: 'feature.beta', value: 'on', required_feat: '', note: '', updated_at: '2026-09-30T08:00:00Z' }
]

function mockResponses(items: CloudVar[] = entries, shadowed = 0, maxKeys = 200) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/cloud/vars') return { data: { items: items.map(item => ({ ...item })), max_keys: maxKeys, max_value_bytes: 16384, max_key_chars: 64, max_note_chars: 100 } }
    if (url === '/cloud/vars/user-keys') return { data: { count: shadowed } }
    if (url === '/lines/app-1/feat-codes') return { data: { feat_codes: ['bundle_only', 'export', 'pro'] } }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedPost.mockResolvedValue({ data: {} })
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
  const wrapper = mount(CloudVarPanel, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function buttonWithText(text: string) {
  const button = Array.from(document.querySelectorAll('button')).find(element => element.textContent?.trim() === text)
  if (!button) throw new Error(`no button "${text}"`)
  return button
}

describe('CloudVarPanel', () => {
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

  it('asks nothing without a line', async () => {
    setupStores(null)
    const wrapper = await mountPage()

    expect(mockedGet).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="cloud-var-empty-lines"]').text()).toContain('还没有软件线，请先创建应用')
  })

  it('lists the line keys with their lock, value and note, and searches them', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/cloud/vars', { params: { app_id: 'app-1' } })
    const rows = wrapper.findAll('[data-testid="cloud-var-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.get('[data-testid="cloud-var-key"]').text()).toBe('ad.home')
    expect(rows[0]!.get('[data-testid="cloud-var-lock"]').text()).toBe('pro')
    expect(rows[0]!.get('[data-testid="cloud-var-value"]').text()).toContain('双十一特惠')
    expect(rows[0]!.get('[data-testid="cloud-var-note"]').text()).toContain('首页广告位')
    expect(rows[1]!.find('[data-testid="cloud-var-lock"]').exists()).toBe(false)
    expect(document.querySelector('[data-testid="cloud-var-footer-count"]')?.textContent).toContain('共 2 个，上限 200')

    await wrapper.get('#cloud-var-search').setValue('广告')
    expect(wrapper.findAll('[data-testid="cloud-var-row"]')).toHaveLength(1)
    await wrapper.get('#cloud-var-search').setValue('nothing-like-it')
    expect(wrapper.get('[data-testid="cloud-var-empty-filtered"]').text()).toContain('没有符合条件的配置')
    await wrapper.get('[data-testid="cloud-var-clear-search"]').trigger('click')
    expect(wrapper.findAll('[data-testid="cloud-var-row"]')).toHaveLength(2)
  })

  it('creates a key after asking how many users it would shadow', async () => {
    setupStores('app-1')
    mockResponses(entries, 2)
    const wrapper = await mountPage()

    ;(document.querySelector('[data-testid="cloud-var-create-button"]') as HTMLButtonElement).click()
    await flushPromises()
    await wrapper.get('[data-testid="cloud-var-form-key"]').setValue('theme')
    await wrapper.get('[data-testid="cloud-var-form-value"]').setValue('dark')
    await wrapper.get('[data-testid="cloud-var-form-note"]').setValue('  默认主题  ')
    await wrapper.get('[data-testid="cloud-var-form-submit"]').trigger('click')
    await flushPromises()

    expect(mockedGet).toHaveBeenCalledWith('/cloud/vars/user-keys', { params: { app_id: 'app-1', key: 'theme' } })
    expect(mockedPost).not.toHaveBeenCalled()
    expect(document.querySelector('[data-testid="cloud-var-shadow-dialog"]')?.textContent).toContain('已有 2 个用户存了键 theme')

    buttonWithText('继续新建').click()
    await flushPromises()
    expect(mockedPost).toHaveBeenCalledWith('/cloud/vars', { app_id: 'app-1', key: 'theme', value: 'dark', required_feat: '', note: '默认主题' })
    expect(toast.success).toHaveBeenCalledWith('已新建')
  })

  it('refuses a malformed key before asking the server', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    ;(document.querySelector('[data-testid="cloud-var-create-button"]') as HTMLButtonElement).click()
    await flushPromises()
    await wrapper.get('[data-testid="cloud-var-form-key"]').setValue('has space')
    await wrapper.get('[data-testid="cloud-var-form-submit"]').trigger('click')
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('键名只能用字母、数字与 . _ -，最多 64 个字符')
    expect(mockedGet).not.toHaveBeenCalledWith('/cloud/vars/user-keys', expect.anything())
  })

  it('edits a key without renaming it, and warns about JSON that does not parse', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.findAll('[data-testid="cloud-var-edit"]')[0]!.trigger('click')
    await flushPromises()
    // The lock offers every code the line uses, including one only a tier bundle or a single sale names.
    expect(mockedGet).toHaveBeenCalledWith('/lines/app-1/feat-codes')
    expect(wrapper.get('[data-testid="cloud-var-form-dialog"]').text()).toContain('bundle_only')
    expect(wrapper.get('[data-testid="cloud-var-form-key"]').attributes('readonly')).toBeDefined()
    expect(wrapper.get('[data-testid="cloud-var-form-format"]').attributes('disabled')).toBeUndefined()
    await wrapper.get('[data-testid="cloud-var-form-value"]').setValue('{"text": ')
    expect(wrapper.get('[data-testid="cloud-var-form-json-invalid"]').text()).toContain('不是合法的 JSON')
    expect(wrapper.get('[data-testid="cloud-var-form-format"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="cloud-var-form-value"]').setValue('{"text":"秋季特惠"}')
    await wrapper.get('[data-testid="cloud-var-form-format"]').trigger('click')
    expect((wrapper.get('[data-testid="cloud-var-form-value"]').element as HTMLTextAreaElement).value).toBe('{\n  "text": "秋季特惠"\n}')
    await wrapper.get('[data-testid="cloud-var-form-submit"]').trigger('click')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('/cloud/vars/v-1', { value: '{\n  "text": "秋季特惠"\n}', required_feat: 'pro', note: '首页广告位' })
    expect(toast.success).toHaveBeenCalledWith('已保存')
  })

  it('deletes a key after a plain confirmation', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.findAll('[data-testid="cloud-var-delete"]')[1]!.trigger('click')
    await flushPromises()
    expect(document.querySelector('[data-testid="cloud-var-delete-dialog"]')?.textContent).toContain('删除键 feature.beta')
    buttonWithText('删除').click()
    await flushPromises()

    expect(mockedDelete).toHaveBeenCalledWith('/cloud/vars/v-2')
  })

  it('says when the line has no keys yet, and when the cloud switch is off', async () => {
    setupStores('app-1', false)
    mockResponses([])
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="cloud-var-empty"]').text()).toContain('还没有配置')
    expect(wrapper.get('[data-testid="cloud-var-cloud-off"]').text()).toContain('云端服务已关闭')
  })

  it('stops new keys at the cap', async () => {
    setupStores('app-1')
    mockResponses(entries, 0, 2)
    await mountPage()

    expect((document.querySelector('[data-testid="cloud-var-create-button"]') as HTMLButtonElement).disabled).toBe(true)
  })
})
