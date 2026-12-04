import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import SystemMerchantConfigs from './SystemMerchantConfigs.vue'
import api from '@/lib/axios'
import { useUserStore } from '@/stores/user'
import { merchantFixture, payRefFixture, payRefWalletFixture } from '@/test/merchantConfig'
import type { MerchantConfigView, PayRefItem } from '@/types/merchantConfig'

const push = vi.fn()
const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn(), deleted: vi.fn() }

vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' },
}))

// Menus render their items in place so a test can click them.
vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuSeparator: { template: '<hr />' },
  DropdownMenuItem: { emits: ['select'], template: '<button type="button" @click="$emit(\'select\', $event)"><slot /></button>' },
  TooltipDropdownMenuTriggerButton: { props: ['label', 'disabled'], template: '<button type="button" :aria-label="label" :disabled="disabled"><slot /></button>' },
}))

// Each select hands its items a way to pick a value, so a test can click an option.
vi.mock('@/components/ui/select', () => ({
  Select: defineComponent({
    props: ['modelValue', 'disabled'],
    emits: ['update:modelValue'],
    provide() {
      return { pickSelectValue: (value: string) => this.$emit('update:modelValue', value) }
    },
    template: '<div :data-model="modelValue"><slot /></div>',
  }),
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value', 'disabled'], inject: ['pickSelectValue'], template: '<button type="button" data-select-item :data-value="value" :disabled="disabled" @click="pickSelectValue(value)"><slot /></button>' },
  SelectTrigger: { template: '<div v-bind="$attrs"><slot /></div>' },
  SelectValue: { template: '<span><slot /></span>' },
}))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)
const mockedPut = vi.mocked(api.put)
const mockedDelete = vi.mocked(api.delete)

const wechatDefault = merchantFixture({
  is_default: true,
  daily_cap_minor: 500000,
  test_status: 'pass',
  tested_at: '2026-10-02T12:00:00+08:00',
  picked_by: [{ app_id: 'Hex-draw', name: '绘图工坊' }],
})
const aggregator = merchantFixture({
  merchant_config_id: 'mc-2',
  name: '云购备用',
  pay_channel: 'Aggregator',
  app_id: '',
  merchant_id: 'YG-100',
  verify_mode: '',
  channel_key: '',
  channel_key_id: '',
  status: 'Disabled',
  test_status: 'fail',
  test_message: '支付密钥不对',
  tested_at: '2026-10-02T12:00:00+08:00',
  used: true,
})
const spare = merchantFixture({ merchant_config_id: 'mc-3', name: '乙 微信', merchant_id: '1900000003' })

const lines: PayRefItem[] = [
  payRefFixture({
    app_id: 'Hex-draw',
    name: '绘图工坊',
    wallets: {
      WeChat: payRefWalletFixture({ picked_id: 'mc-1', picked_name: '公司 A 微信', effective_id: 'mc-1', effective_name: '公司 A 微信' }),
      Alipay: payRefWalletFixture(),
    },
  }),
  payRefFixture({
    app_id: 'Hex-book',
    name: '记账本',
    wallets: {
      WeChat: payRefWalletFixture({ picked_id: 'mc-2', picked_name: '云购备用', picked_disabled: true, effective_id: 'mc-1', effective_name: '公司 A 微信', fallback: true }),
      Alipay: payRefWalletFixture(),
    },
  }),
]

let configItems: MerchantConfigView[] = []
let lineItems: PayRefItem[] = []

function mockResponses() {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === 'system/merchant-configs') return { data: { items: configItems.map(item => ({ ...item })), max_name_chars: 30 } }
    if (url === 'system/pay-refs') return { data: { items: lineItems } }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(SystemMerchantConfigs, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function byTestId<T extends HTMLElement = HTMLElement>(testId: string, root: ParentNode = document) {
  const element = root.querySelector<T>(`[data-testid="${testId}"]`)
  if (!element) throw new Error(`no [data-testid="${testId}"]`)
  return element
}

function row(id: string) {
  const element = document.querySelector<HTMLElement>(`[data-testid="merchant-row"][data-id="${id}"]`)
  if (!element) throw new Error(`no row ${id}`)
  return element
}

function buttonWithText(text: string, root: ParentNode = document) {
  const button = Array.from(root.querySelectorAll('button')).find(element => element.textContent?.trim() === text)
  if (!button) throw new Error(`no button "${text}"`)
  return button
}

describe('SystemMerchantConfigs', () => {
  beforeEach(() => {
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    configItems = [spare, aggregator, wechatDefault]
    lineItems = lines
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
  })

  it('groups the configs by wallet, direct ones first, and says what each row holds', async () => {
    await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('system/merchant-configs')
    expect(mockedGet).toHaveBeenCalledWith('system/pay-refs')
    const names = Array.from(document.querySelectorAll('[data-testid="merchant-group-name"]')).map(element => element.textContent)
    const counts = Array.from(document.querySelectorAll('[data-testid="merchant-group-count"]')).map(element => element.textContent)
    expect(names).toEqual(['微信', '支付宝'])
    expect(counts).toEqual(['3 套', '0 套'])
    expect(Array.from(document.querySelectorAll('[data-testid="merchant-row"]')).map(element => element.getAttribute('data-id'))).toEqual(['mc-1', 'mc-3', 'mc-2'])
    expect(byTestId('merchant-group-empty').textContent?.trim()).toBe('还没有支付宝收款配置')

    const first = row('mc-1')
    expect(first.querySelector('[data-testid="merchant-default-badge"]')?.textContent).toBe('默认')
    expect(row('mc-3').querySelector('[data-testid="merchant-default-badge"]')).toBeNull()
    expect(byTestId('merchant-meta', first).textContent?.replace(/\s+/g, ' ').trim()).toBe('微信直连 · 1900000001')
    expect(byTestId('merchant-status', first).textContent?.trim()).toBe('启用')
    expect(byTestId('merchant-test', first).textContent?.trim()).toBe('通过')
    expect(byTestId('merchant-cap', first).textContent?.trim()).toBe('每天 ¥5000.00')

    const second = row('mc-2')
    expect(byTestId('merchant-meta', second).textContent).toContain('云购聚合')
    expect(byTestId('merchant-status', second).textContent?.trim()).toBe('停用')
    expect(byTestId('merchant-test', second).textContent?.trim()).toBe('失败')
    expect(byTestId('merchant-cap', second).textContent?.trim()).toBe('不限')
    expect(byTestId('merchant-test', row('mc-3')).textContent?.trim()).toBe('未测')
  })

  it('shows what each line picks, what 按默认 falls to and which wallets fall back or cannot collect', async () => {
    await mountPage()

    const draw = byTestId('pay-refs').querySelector<HTMLElement>('[data-app="Hex-draw"]')!
    const book = byTestId('pay-refs').querySelector<HTMLElement>('[data-app="Hex-book"]')!
    const cell = (line: HTMLElement, wallet: string) => line.querySelector<HTMLElement>(`[data-wallet="${wallet}"]`)!

    expect(byTestId('pay-ref-value', cell(draw, 'WeChat')).textContent?.replace(/\s+/g, '')).toBe('公司A微信微信直连')
    expect(cell(draw, 'WeChat').querySelector('[data-testid="pay-ref-mark"]')).toBeNull()
    expect(byTestId('pay-ref-value', cell(draw, 'Alipay')).textContent?.replace(/\s+/g, '')).toBe('按默认没有默认')
    expect(byTestId('pay-ref-mark', cell(draw, 'Alipay')).textContent).toBe('收不了')
    expect(byTestId('pay-ref-mark', cell(book, 'WeChat')).textContent).toBe('已停用，正在按默认回落')
    // The default item names where the line lands; disabled configs are not offered, except the one still picked.
    expect(byTestId('pay-ref-option-default', cell(book, 'WeChat')).textContent?.replace(/\s+/g, '')).toBe('按默认公司A微信')
    expect(Array.from(cell(draw, 'WeChat').querySelectorAll('[data-testid="pay-ref-option"]')).map(element => element.getAttribute('data-value'))).toEqual(['mc-1', 'mc-3'])
    expect(byTestId<HTMLButtonElement>('pay-ref-option-disabled', cell(book, 'WeChat')).disabled).toBe(true)
  })

  it('saves a pick at once and reloads the configs it touches', async () => {
    const saved = payRefFixture({
      app_id: 'Hex-book',
      name: '记账本',
      wallets: {
        WeChat: payRefWalletFixture({ effective_id: 'mc-1', effective_name: '公司 A 微信' }),
        Alipay: payRefWalletFixture(),
      },
    })
    mockedPut.mockResolvedValueOnce({ data: saved })
    await mountPage()
    mockedGet.mockClear()

    const book = byTestId('pay-refs').querySelector<HTMLElement>('[data-app="Hex-book"] [data-wallet="WeChat"]')!
    lineItems = [lines[0]!, saved]
    byTestId<HTMLButtonElement>('pay-ref-option-default', book).click()
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('system/pay-refs/Hex-book', { wallet: 'WeChat', merchant_config_id: '' })
    expect(toast.success).toHaveBeenCalledWith('已保存')
    expect(mockedGet).toHaveBeenCalledWith('system/merchant-configs')
    expect(book.querySelector('[data-testid="pay-ref-mark"]')).toBeNull()
  })

  it('tests a config and keeps a failure as the row result', async () => {
    mockedPost.mockResolvedValueOnce({ data: { ...spare, test_status: 'fail', test_message: '商户号与 AppID 不匹配', tested_at: '2026-10-02T13:00:00+08:00' } })
    await mountPage()

    byTestId<HTMLButtonElement>('merchant-test-button', row('mc-3')).click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('system/merchant-configs/mc-3/test')
    expect(byTestId('merchant-test', row('mc-3')).textContent?.trim()).toBe('失败')
    expect(toast.warning).toHaveBeenCalledWith('乙 微信测通失败：商户号与 AppID 不匹配')
    expect(toast.error).not.toHaveBeenCalled()
    expect(document.querySelector('[data-testid="merchant-stale"]')).toBeNull()
  })

  it('names the lines that pick a config before disabling it, and drops its default mark', async () => {
    mockedPut.mockResolvedValueOnce({ data: { ...wechatDefault, status: 'Disabled', is_default: false } })
    await mountPage()

    byTestId<HTMLButtonElement>('merchant-disable', row('mc-1')).click()
    await flushPromises()
    const dialog = byTestId('merchant-disable-dialog')
    expect(Array.from(dialog.querySelectorAll('[data-testid="merchant-disable-line"]')).map(element => element.textContent?.trim())).toEqual(['绘图工坊'])
    expect(dialog.textContent).toContain('停用后这些线按默认回落，它也不再是默认')
    expect(mockedPut).not.toHaveBeenCalled()

    buttonWithText('停用', dialog).click()
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('system/merchant-configs/mc-1', expect.objectContaining({ enabled: false, is_default: false, merchant_key: '', api_v3_key: '' }))
    expect(toast.success).toHaveBeenCalledWith('公司 A 微信已停用')
    expect(document.querySelector('[data-testid="merchant-disable-dialog"]')).toBeNull()
  })

  it('enables a config without asking and sets a default', async () => {
    mockedPut.mockResolvedValue({ data: { ...aggregator, status: 'Enabled' } })
    await mountPage()

    byTestId<HTMLButtonElement>('merchant-enable', row('mc-2')).click()
    await flushPromises()
    expect(mockedPut).toHaveBeenLastCalledWith('system/merchant-configs/mc-2', expect.objectContaining({ enabled: true, name: '云购备用' }))

    byTestId<HTMLButtonElement>('merchant-set-default', row('mc-3')).click()
    await flushPromises()
    expect(mockedPut).toHaveBeenLastCalledWith('system/merchant-configs/mc-3', expect.objectContaining({ is_default: true, enabled: true }))
    expect(toast.success).toHaveBeenCalledWith('乙 微信已设为默认')
  })

  it('says why blocked actions cannot run instead of running them', async () => {
    await mountPage()

    const used = byTestId<HTMLButtonElement>('merchant-delete', row('mc-2'))
    expect(used.getAttribute('aria-disabled')).toBe('true')
    used.click()
    byTestId<HTMLButtonElement>('merchant-mobile-delete', row('mc-1')).click()
    byTestId<HTMLButtonElement>('merchant-set-default', row('mc-2')).click()
    await flushPromises()

    expect(toast.info.mock.calls.map(call => call[0])).toEqual(['收过款或被线挑着，只能停用', '收过款或被线挑着，只能停用', '停用的不能设为默认'])
    expect(document.querySelector('[data-testid="merchant-delete-dialog"]')).toBeNull()
    expect(mockedPut).not.toHaveBeenCalled()
    expect(mockedDelete).not.toHaveBeenCalled()
  })

  it('deletes an unused config only after confirming', async () => {
    mockedDelete.mockResolvedValueOnce({ data: { message: '已删除' } })
    await mountPage()

    byTestId<HTMLButtonElement>('merchant-delete', row('mc-3')).click()
    await flushPromises()
    const dialog = byTestId('merchant-delete-dialog')
    expect(byTestId('merchant-delete-title', dialog).textContent).toContain('删除收款配置')
    expect(dialog.textContent).toContain('删除 乙 微信')
    configItems = [aggregator, wechatDefault]
    buttonWithText('删除', dialog).click()
    await flushPromises()

    expect(mockedDelete).toHaveBeenCalledWith('system/merchant-configs/mc-3')
    expect(toast.deleted).toHaveBeenCalledWith('乙 微信已删除')
    expect(document.querySelector('[data-testid="merchant-row"][data-id="mc-3"]')).toBeNull()
  })

  it('opens the add and edit forms inside the tab', async () => {
    await mountPage()

    byTestId<HTMLButtonElement>('system-merchant-configs-add-button').click()
    expect(push).toHaveBeenLastCalledWith('/system/settings?tab=payments&view=add')
    byTestId<HTMLButtonElement>('merchant-edit', row('mc-2')).click()
    expect(push).toHaveBeenLastCalledWith('/system/settings?tab=payments&view=edit&id=mc-2')
    expect(byTestId('merchant-help').getAttribute('aria-label')).toBe('收款配置说明')
  })

  it('shows the empty state with 新建 and no line block when nothing is set up', async () => {
    configItems = []
    await mountPage()

    expect(byTestId('merchant-empty').textContent).toContain('还没有收款配置')
    byTestId<HTMLButtonElement>('merchant-empty-create').click()
    expect(push).toHaveBeenLastCalledWith('/system/settings?tab=payments&view=add')
    expect(document.querySelector('[data-testid="pay-refs"]')).toBeNull()
  })

  it('says when there are no lines to pick for', async () => {
    lineItems = []
    await mountPage()

    expect(byTestId('pay-refs-empty').textContent).toBe('还没有软件线')
  })

  it('shows only the error card when the first load fails, and keeps the list when a refresh fails', async () => {
    mockedGet.mockRejectedValueOnce({ response: { status: 500, data: { error: '数据库忙' } } })
    await mountPage()
    expect(document.body.textContent).toContain('收款配置暂时不可用')
    expect(document.body.textContent).toContain('数据库忙')
    expect(document.querySelector('[data-testid="merchant-card"]')).toBeNull()
    expect(document.querySelector('[data-testid="system-merchant-configs-add-button"]')).toBeNull()

    buttonWithText('重新加载').click()
    await flushPromises()
    expect(document.querySelectorAll('[data-testid="merchant-row"]')).toHaveLength(3)

    mockedGet.mockImplementation(async () => { throw { response: { status: 500, data: { error: '网络断了' } } } })
    byTestId<HTMLButtonElement>('merchant-refresh-button').click()
    await flushPromises()
    expect(byTestId('merchant-stale').textContent).toContain('网络断了')
    expect(byTestId('pay-refs-error').textContent).toContain('当前显示的是上次成功加载的挑用')
    expect(document.querySelectorAll('[data-testid="merchant-row"]')).toHaveLength(3)
    expect(toast.success).not.toHaveBeenCalled()
  })

  it('hides merchant write actions for standard admin without payment:update', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const userStore = useUserStore()
    userStore.setLogin('tok', { username: 'ops', role: 'admin' })
    let mounted: ReturnType<typeof mount> | null = null
    try {
      mounted = mount(SystemMerchantConfigs, {
        attachTo: document.body,
        global: { plugins: [pinia] },
      })
      await flushPromises()

      expect(document.querySelector('[data-testid="system-merchant-configs-add-button"]')).toBeNull()
      expect(row('mc-2').querySelector('[data-testid="merchant-edit"]')).toBeNull()
      expect(row('mc-2').querySelector('[data-testid="merchant-test-button"]')).toBeNull()
      expect(row('mc-2').querySelector('[data-testid="merchant-mobile-menu"]')).toBeNull()
      expect(row('mc-2').textContent).toContain('只读')
    } finally {
      mounted?.unmount()
      setActivePinia(undefined)
    }
  })
})
