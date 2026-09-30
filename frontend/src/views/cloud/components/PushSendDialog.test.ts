import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PushSendDialog from './PushSendDialog.vue'
import api from '@/lib/axios'
import type { EndUserListItem } from '@/types/endUser'

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }

vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return { ...actual, useDebounceFn: (fn: () => void) => fn }
})

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<h2><slot /></h2>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/tabs', () => ({
  Tabs: { name: 'Tabs', props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot /></div>' },
  TabsList: { template: '<div><slot /></div>' },
  TabsTrigger: { props: ['value'], template: '<button type="button" v-bind="$attrs"><slot /></button>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { name: 'Select', props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<div><slot /></div>' },
  SelectTrigger: { template: '<button type="button" v-bind="$attrs"><slot /></button>' },
  SelectValue: { template: '<span />' }
}))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)

const alice: EndUserListItem = {
  id: 'eu-1', app_id: 'app-1', mode: 'account', user_name: 'alice', email_masked: '', phone_masked: '', dog_serial: null, level: 0,
  created_at: '2026-09-01T00:00:00Z', last_seen_at: null, state: 'active', held: false, oauth_bindings: [], account_login_open: true,
  entitlement: { expires_at: null, active_tier: '', permanent: false, coin_balance: 0, freeze_until: null, trial_grant: false, active_edition_id: null }
}

async function mountDialog(props: { user?: EndUserListItem | null } = {}) {
  const wrapper = mount(PushSendDialog, { props: { open: true, appId: 'app-1', ...props }, attachTo: document.body })
  await flushPromises()
  return wrapper
}

function selects(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAllComponents({ name: 'Select' })
}

describe('PushSendDialog', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
    vi.clearAllMocks()
    mockedGet.mockResolvedValue({ data: { items: [alice], total: 1 } })
  })

  it('finds one person and sends the message to them', async () => {
    mockedPost.mockResolvedValue({ data: { send_id: 'send-1', end_user_id: 'eu-1', queued_count: 1 } })
    const wrapper = await mountDialog()

    await wrapper.get('[data-testid="push-send-keyword"]').setValue('ali')
    await wrapper.get('[data-testid="push-send-search"]').trigger('click')
    await flushPromises()
    expect(mockedGet).toHaveBeenCalledWith('/license/users', { params: { app_id: 'app-1', field: 'user_name', keyword: 'ali', page: 1, page_size: 5 } })
    await wrapper.get('[data-testid="push-send-result"]').trigger('click')
    expect(wrapper.get('[data-testid="push-send-selected"]').text()).toContain('alice')

    await wrapper.get('[data-testid="push-send-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('正文不能为空')
    await wrapper.get('[data-testid="push-send-content"]').setValue('你的问题已处理')
    await wrapper.get('[data-testid="push-send-submit"]').trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/cloud/pushes', { app_id: 'app-1', end_user_id: 'eu-1', priority: 'mandatory', content: '你的问题已处理' })
    expect(toast.success).toHaveBeenCalledWith('已发送')
    expect(wrapper.emitted('sent')).toHaveLength(1)
    expect(wrapper.emitted('update:open')).toEqual([[false]])
  })

  it('refuses to send without someone picked', async () => {
    const wrapper = await mountDialog()
    await wrapper.get('[data-testid="push-send-content"]').setValue('你好')
    await wrapper.get('[data-testid="push-send-submit"]').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('先选一个人')
    expect(mockedPost).not.toHaveBeenCalled()
  })

  it('previews a filtered send and reports what it reached', async () => {
    mockedPost.mockImplementation(async (url: string) => {
      if (url === '/cloud/pushes/preview') {
        return { data: { target_count: 40, queued_count: 30, skip_opt_out: 6, skip_capped: 2, skip_full: 0, skip_held: 2 } }
      }
      return { data: { send_id: 'send-2', end_user_id: null, queued_count: 30, skip_opt_out: 6, skip_capped: 2, skip_full: 0, skip_held: 2 } }
    })
    const wrapper = await mountDialog()

    wrapper.getComponent({ name: 'Tabs' }).vm.$emit('update:modelValue', 'filter')
    await flushPromises()
    const [status, mode, priority] = selects(wrapper)
    status!.vm.$emit('update:modelValue', 'active')
    mode!.vm.$emit('update:modelValue', 'account')
    priority!.vm.$emit('update:modelValue', 'promo')
    await flushPromises()

    expect(mockedPost).toHaveBeenLastCalledWith('/cloud/pushes/preview', { app_id: 'app-1', status: 'active', mode: 'account', priority: 'promo' })
    expect(wrapper.get('[data-testid="push-send-preview"]').text()).toContain('将发给 40 人，其中约 10 人会被跳过')

    await wrapper.get('[data-testid="push-send-content"]').setValue('限时优惠')
    await wrapper.get('[data-testid="push-send-submit"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenLastCalledWith('/cloud/pushes', { app_id: 'app-1', status: 'active', mode: 'account', priority: 'promo', content: '限时优惠' })
    expect(toast.success).toHaveBeenCalledWith('已发给 30 人，跳过 10 人')
  })

  it('sends to the fixed person from a profile and keeps the form open when refused', async () => {
    mockedPost.mockRejectedValue({ status: 409, message: '他关了营销消息' })
    const wrapper = await mountDialog({ user: alice })

    expect(wrapper.find('[data-testid="push-send-tabs"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="push-send-name"]').text()).toBe('alice')
    selects(wrapper)[0]!.vm.$emit('update:modelValue', 'promo')
    await wrapper.get('[data-testid="push-send-content"]').setValue('限时优惠')
    await wrapper.get('[data-testid="push-send-submit"]').trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/cloud/pushes', { app_id: 'app-1', end_user_id: 'eu-1', priority: 'promo', content: '限时优惠' })
    expect(toast.error).toHaveBeenCalledWith('他关了营销消息')
    expect(wrapper.emitted('update:open')).toBeUndefined()
  })
})
