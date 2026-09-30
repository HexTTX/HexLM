import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import EndUserDogEnrollDialog from './EndUserDogEnrollDialog.vue'
import api from '@/lib/axios'

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }

vi.mock('@/lib/axios', () => ({ default: { post: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { name: 'DialogContent', template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<h2><slot /></h2>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' },
}))

vi.mock('@/components/ui/tabs', () => ({
  Tabs: { name: 'Tabs', props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot /></div>' },
  TabsList: { template: '<div><slot /></div>' },
  TabsTrigger: { props: ['value'], template: '<button type="button" v-bind="$attrs"><slot /></button>' },
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<div><slot /></div>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span />' },
}))

const mockedPost = vi.mocked(api.post)
const ED_KEY = 'a'.repeat(64)

async function mountDialog(props: { lineServesDogs?: boolean } = {}) {
  const wrapper = mount(EndUserDogEnrollDialog, { props: { open: true, appId: 'app-1', ...props }, attachTo: document.body })
  await flushPromises()
  return wrapper
}

function tabs(wrapper: ReturnType<typeof mount>) {
  return wrapper.getComponent({ name: 'Tabs' })
}

describe('EndUserDogEnrollDialog', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
    vi.clearAllMocks()
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('registers one dog and closes', async () => {
    mockedPost.mockResolvedValue({ data: { created: [{ index: 0, id: 'eu-1', serial: 'HK-1' }], failed: [] } })
    const wrapper = await mountDialog()

    await wrapper.get('[data-testid="end-user-dog-serial"]').setValue(' hk-1 ')
    await wrapper.get('[data-testid="end-user-dog-public-key"]').setValue(ED_KEY)
    await wrapper.get('[data-testid="end-user-dog-enroll-submit"]').trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/license/users/dogs', { app_id: 'app-1', dogs: [{ serial: 'hk-1', key_ver: 'ed25519', public_key: ED_KEY }] })
    expect(toast.success).toHaveBeenCalledWith('已登记 HK-1')
    expect(wrapper.emitted('enrolled')).toEqual([[1]])
    expect(wrapper.emitted('update:open')).toEqual([[false]])
  })

  it('keeps the dialog open and says why a single dog was refused', async () => {
    mockedPost.mockResolvedValue({ data: { created: [], failed: [{ index: 0, serial: 'HK-1', reason: '序列号已登记' }] } })
    const wrapper = await mountDialog()

    await wrapper.get('[data-testid="end-user-dog-serial"]').setValue('HK-1')
    await wrapper.get('[data-testid="end-user-dog-public-key"]').setValue(ED_KEY)
    await wrapper.get('[data-testid="end-user-dog-enroll-submit"]').trigger('click')
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('序列号已登记')
    expect(wrapper.emitted('update:open')).toBeUndefined()
  })

  it('registers a pasted batch and keeps only the lines that failed', async () => {
    mockedPost.mockResolvedValue({
      data: {
        created: [{ index: 0, id: 'eu-1', serial: 'HK-1' }],
        failed: [{ index: 1, serial: 'HK-2', reason: '公钥与算法对不上' }],
      },
    })
    const wrapper = await mountDialog()
    tabs(wrapper).vm.$emit('update:modelValue', 'batch')
    await flushPromises()

    const pasted = [`HK-1 ed25519 ${ED_KEY}`, '', `HK-2,P-256,${ED_KEY}`, 'not a dog'].join('\n')
    await wrapper.get('[data-testid="end-user-dog-batch"]').setValue(pasted)
    expect(wrapper.get('[data-testid="end-user-dog-batch-count"]').text()).toBe('识别到 3 只')
    await wrapper.get('[data-testid="end-user-dog-enroll-submit"]').trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/license/users/dogs', {
      app_id: 'app-1',
      dogs: [
        { serial: 'HK-1', key_ver: 'ed25519', public_key: ED_KEY },
        { serial: 'HK-2', key_ver: 'p256', public_key: ED_KEY },
      ],
    })
    expect(wrapper.emitted('enrolled')).toEqual([[1]])
    expect(wrapper.emitted('update:open')).toBeUndefined()
    const failures = wrapper.findAll('[data-testid="end-user-dog-batch-failure"]').map(item => item.findAll('span').map(part => part.text()))
    expect(failures).toEqual([['第 3 行', 'HK-2', '公钥与算法对不上'], ['第 4 行', 'not', '格式不对']])
    expect((wrapper.get('[data-testid="end-user-dog-batch"]').element as HTMLTextAreaElement).value).toBe(`HK-2,P-256,${ED_KEY}\nnot a dog`)
  })

  it('tells a line that serves no dogs yet', async () => {
    const wrapper = await mountDialog({ lineServesDogs: false })
    expect(wrapper.get('[data-testid="end-user-dog-enroll-line-hint"]').text()).toContain('登记后到应用配置里开启才能登录')
    expect(wrapper.text()).toContain('这条线还没开硬件狗登录')

    const served = await mountDialog({ lineServesDogs: true })
    expect(served.find('[data-testid="end-user-dog-enroll-line-hint"]').exists()).toBe(false)
  })
})
