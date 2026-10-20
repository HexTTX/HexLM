import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import LinkHostPanel from './LinkHostPanel.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { LinkHost } from '@/types/linkHost'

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

const links: LinkHost[] = [
  { entry_id: 'l-1', key: 'tutorial.intro', target_url: 'https://cdn.example.com/intro.mp4', required_feat: 'pro', note: '入门视频', updated_at: '2026-10-01T08:00:00Z' },
  { entry_id: 'l-2', key: 'download.latest', target_url: 'https://dl.example.com/app-2.1.zip', required_feat: '', note: '', updated_at: '2026-09-30T08:00:00Z' }
]

function mockResponses(items: LinkHost[] = links) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/cloud/links') return { data: { items: items.map(item => ({ ...item })), max_entries: 200, max_url_chars: 2048, max_key_chars: 64, max_note_chars: 100 } }
    if (url === '/lines/app-1/feat-codes') return { data: { feat_codes: ['pro', 'sold_alone'] } }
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
  const wrapper = mount(LinkHostPanel, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

describe('LinkHostPanel', () => {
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

  it('lists the links with their lock and note and opens each in a new tab without a referrer', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/cloud/links', { params: { app_id: 'app-1' } })
    const rows = wrapper.findAll('[data-testid="link-host-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.get('[data-testid="link-host-lock"]').text()).toBe('pro')
    expect(rows[0]!.get('[data-testid="link-host-note"]').text()).toContain('入门视频')
    const open = rows[0]!.get('[data-testid="link-host-open"]')
    expect(open.attributes('href')).toBe('https://cdn.example.com/intro.mp4')
    expect(open.attributes('target')).toBe('_blank')
    expect(open.attributes('rel')).toBe('noopener noreferrer')

    await wrapper.get('#link-host-search').setValue('dl.example')
    expect(wrapper.findAll('[data-testid="link-host-row"]')).toHaveLength(1)
  })

  it('takes only complete http or https addresses', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    ;(document.querySelector('[data-testid="link-host-create-button"]') as HTMLButtonElement).click()
    await flushPromises()
    await wrapper.get('[data-testid="link-host-form-key"]').setValue('tutorial.v2')
    await wrapper.get('[data-testid="link-host-form-url"]').setValue('javascript:alert(1)')
    expect(wrapper.get('[data-testid="link-host-form-url-invalid"]').text()).toContain('http 或 https')
    await wrapper.get('[data-testid="link-host-form-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('链接要是完整的网址')
    expect(mockedPost).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="link-host-form-url"]').setValue(' https://cdn.example.com/v2.mp4 ')
    await wrapper.get('[data-testid="link-host-form-note"]').setValue('第二版')
    await wrapper.get('[data-testid="link-host-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenCalledWith('/cloud/links', { app_id: 'app-1', key: 'tutorial.v2', target_url: 'https://cdn.example.com/v2.mp4', required_feat: '', note: '第二版' })
  })

  it('edits a link without renaming it and deletes after a plain confirmation', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.findAll('[data-testid="link-host-edit"]')[0]!.trigger('click')
    await flushPromises()
    // A code the line only sells on its own can lock a link too.
    expect(mockedGet).toHaveBeenCalledWith('/lines/app-1/feat-codes')
    expect(wrapper.get('[data-testid="link-host-form-dialog"]').text()).toContain('sold_alone')
    expect(wrapper.get('[data-testid="link-host-form-key"]').attributes('readonly')).toBeDefined()
    await wrapper.get('[data-testid="link-host-form-url"]').setValue('https://cdn.example.com/intro-v2.mp4')
    await wrapper.get('[data-testid="link-host-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedPut).toHaveBeenCalledWith('/cloud/links/l-1', { target_url: 'https://cdn.example.com/intro-v2.mp4', required_feat: 'pro', note: '入门视频' })

    await wrapper.findAll('[data-testid="link-host-delete"]')[1]!.trigger('click')
    await flushPromises()
    expect(document.querySelector('[data-testid="link-host-delete-dialog"]')?.textContent).toContain('删除键 download.latest')
    Array.from(document.querySelectorAll('button')).find(button => button.textContent?.trim() === '删除')!.click()
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('/cloud/links/l-2')
  })

  it('says when the line has no links yet and when the cloud switch is off', async () => {
    setupStores('app-1', false)
    mockResponses([])
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="link-host-empty"]').text()).toContain('还没有直链')
    expect(wrapper.get('[data-testid="link-host-cloud-off"]').text()).toContain('云端服务已关闭')
  })
})
