import type { AxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { PayoutDue } from '@/types/commission'
import type { AgentGrade } from '@/types/grade'
import type { RevenueBreak } from '@/types/revenue'
import AgentPortalBusiness from '@/views/agent/AgentPortalBusiness.vue'
import BusinessDashboard from './BusinessDashboard.vue'

const routerMocks = vi.hoisted(() => ({ push: vi.fn() }))
vi.mock('vue-router', () => ({ useRouter: () => routerMocks, useRoute: () => ({ query: {} }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn() } }))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div v-bind="$attrs"><slot /></div>' },
}))

// Each select hands its items a way to pick a value, so a test can click an option.
vi.mock('@/components/ui/select', () => ({
  Select: defineComponent({
    props: ['modelValue'],
    emits: ['update:modelValue'],
    provide() {
      return { pickSelectValue: (value: string) => this.$emit('update:modelValue', value) }
    },
    template: '<div><slot /></div>',
  }),
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], inject: ['pickSelectValue'], template: '<button type="button" data-select-item :data-value="value" @click="pickSelectValue(value)"><slot /></button>' },
  SelectTrigger: { template: '<button type="button" v-bind="$attrs"><slot /></button>' },
  SelectValue: { template: '<span />' },
}))

const mockedGet = vi.mocked(api.get)

const october: RevenueBreak = {
  from: '2026-10-01', to: '2026-10-31',
  summary: { receipt_count: 4, receipt_minor: 18980, refund_count: 1, refund_minor: 2990, net_minor: 15990 },
  groups: [
    { item_type: 'TIME', net_minor: 2990, items: [
      { app_id: 'app-1', app_name: '绘图工坊', item_type: 'TIME', item_code: 'Mont', edition_name: '专业版', words: '专业版 · 月卡 · 30 天',
        receipt_count: 2, receipt_minor: 5980, refund_count: 1, refund_minor: 2990, net_minor: 2990 },
    ] },
    { item_type: 'SeatPack', net_minor: 13000, items: [
      { app_id: 'app-2', app_name: '译文助手', item_type: 'SeatPack', item_code: 'Seat:365', edition_name: '', words: '席位包 · 365 天',
        receipt_count: 2, receipt_minor: 13000, refund_count: 0, refund_minor: 0, net_minor: 13000 },
    ] },
  ],
}
const september: RevenueBreak = { from: '2026-09-01', to: '2026-09-30', summary: { receipt_count: 0, receipt_minor: 0, refund_count: 0, refund_minor: 0, net_minor: 0 }, groups: [] }

const due = (agent_id: string, agent_name: string, amount_minor: number, clawback_minor = 0): PayoutDue => ({
  agent_id, agent_name, agent_kind: 'Promoter', count: 3, amount_minor, clawback_count: clawback_minor ? 1 : 0, clawback_minor, earliest_at: '2026-08-20T10:00:00Z',
})
const grade = (agent_id: string, name: string, net_minor: number, level = 2): AgentGrade => ({
  agent_id, name, kind: 'Promoter', status: 'active', grade: level, rate_bps: level ? 800 : 0, steps: level ? 3 : 0, net_minor, own_minor: net_minor,
  next_threshold_minor: null, keep_minor: null, low_streak: 0, zero_streak: 0, graded_period: null,
})

function respond(options: { payoutsFail?: boolean } = {}) {
  mockedGet.mockImplementation(async (url: string, config?: AxiosRequestConfig) => {
    if (url === '/apps' || url === '/agent/apps') return { data: [{ app_id: 'app-1', name: '绘图工坊', status: 'active' }, { app_id: 'app-2', name: '译文助手', status: 'active' }] }
    if (url === '/ledger/revenue' || url === '/agent/ledger/revenue') return { data: config?.params?.from === '2026-09-01' ? september : october }
    if (url === '/agents/commissions/queue') {
      if (options.payoutsFail) throw { response: { status: 500, data: { error: '读取打款队列失败' } } }
      return { data: { items: [due('ag-1', '星河数码', 35880, -1495), due('ag-2', '李四', 1200)], cutoff: '2026-09-30T16:00:00Z' } }
    }
    if (url === '/agents/commissions/summary') return { data: { locked_minor: 12800, paid_count: 2, paid_minor: 50000 } }
    if (url === '/agents/grades') {
      return { data: { items: [grade('a1', '甲', 100), grade('a2', '乙', 900, 0), grade('a3', '丙', 500), grade('a4', '丁', 300), grade('a5', '戊', 700), grade('a6', '己', 50)],
        period_start: '2026-10-01T00:00:00+08:00', zero_streak_limit: 3 } }
    }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage(component: typeof BusinessDashboard | typeof AgentPortalBusiness, role = 'admin') {
  const store = useAppStore()
  store.apps = [{ app_id: 'app-1', name: '绘图工坊', status: 'active' }, { app_id: 'app-2', name: '译文助手', status: 'active' }] as typeof store.apps
  const userStore = (await import('@/stores/user')).useUserStore()
  userStore.setLogin('token', { username: 'someone', role })
  const wrapper = mount(component, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function texts(wrapper: ReturnType<typeof mount>, testId: string) {
  return wrapper.findAll(`[data-testid="${testId}"]`).map(item => item.text())
}

describe('BusinessDashboard', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = ''
    vi.clearAllMocks()
    respond()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
  })

  it('breaks this month down by item type and item, with each item\'s part of the net', async () => {
    const wrapper = await mountPage(BusinessDashboard)

    expect(mockedGet).toHaveBeenCalledWith('/ledger/revenue', { params: { from: undefined, to: undefined } })
    expect(wrapper.get('[data-testid="revenue-period-words"]').text()).toBe('2026 年 10 月')
    expect(wrapper.get('[data-testid="revenue-summary-receipts"]').text()).toBe('¥189.80')
    expect(wrapper.get('[data-testid="revenue-summary-refunds"]').text()).toBe('¥29.90')
    expect(wrapper.get('[data-testid="revenue-summary-net"]').text()).toBe('¥159.90')
    expect(texts(wrapper, 'revenue-group-name')).toEqual(['时长', '席位包'])
    expect(texts(wrapper, 'revenue-group-net')).toEqual(['¥29.90', '¥130.00'])
    expect(texts(wrapper, 'revenue-item-words')).toEqual(['专业版 · 月卡 · 30 天', '席位包 · 365 天'])
    expect(texts(wrapper, 'revenue-item-meta')).toEqual(['绘图工坊 · 2 笔 · 收 ¥59.80 · 退 ¥29.90', '译文助手 · 2 笔 · 收 ¥130.00'])
    expect(texts(wrapper, 'revenue-item-share')).toEqual(['19%', '81%'])
    expect(wrapper.find('[data-testid="revenue-custom-range"]').exists()).toBe(true)

    // One line drops the line names; an earlier month without money says so.
    await wrapper.get('[data-testid="revenue-line-select"]').element.parentElement!.querySelector<HTMLButtonElement>('[data-value="app-1"]')!.click()
    await flushPromises()
    expect(mockedGet).toHaveBeenLastCalledWith('/ledger/revenue', { params: { from: '2026-10-01', to: '2026-10-31', line: 'app-1' } })
    expect(texts(wrapper, 'revenue-item-meta')[0]).toBe('2 笔 · 收 ¥59.80 · 退 ¥29.90')
    await wrapper.get('[data-testid="revenue-previous-month"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="revenue-period-words"]').text()).toBe('2026 年 9 月')
    expect(wrapper.get('[data-testid="revenue-empty"]').text()).toContain('这一期没有收款与退款')
  })

  it('keeps the shown break when a later load fails', async () => {
    const wrapper = await mountPage(BusinessDashboard)
    mockedGet.mockRejectedValueOnce({ response: { status: 500, data: { error: '读取营收构成失败，请稍后再试' } } })
    await wrapper.get('[data-testid="revenue-previous-month"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的营收')
    expect(texts(wrapper, 'revenue-item-words')).toHaveLength(2)
  })

  it('sums up the payout queue and the top agents, each with the way to its page', async () => {
    const wrapper = await mountPage(BusinessDashboard)

    expect(wrapper.get('[data-testid="business-payout-due"]').text()).toBe('¥370.80')
    expect(wrapper.get('[data-testid="business-payout-stats"]').text()).toContain('待打款 · 2 人')
    expect(wrapper.get('[data-testid="business-payout-locked"]').text()).toBe('¥128.00')
    expect(wrapper.get('[data-testid="business-payout-paid"]').text()).toBe('¥500.00')
    expect(texts(wrapper, 'business-payout-row')[0]).toContain('3 笔 · 含冲销 ¥14.95')
    await wrapper.get('[data-testid="business-panel-payouts-more"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/agent/ledger', query: { tab: 'queue' } })

    const grades = texts(wrapper, 'business-grade-row')
    expect(grades).toHaveLength(5)
    expect(grades[0]).toContain('乙')
    expect(grades[0]).toContain('未设阶梯')
    expect(grades[1]).toContain('第 2 档 · 8%')
    expect(grades.join()).not.toContain('己')
    await wrapper.get('[data-testid="business-panel-grades-more"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/agent/grades')
  })

  it('shows a failed panel on its own and leaves the others', async () => {
    respond({ payoutsFail: true })
    const wrapper = await mountPage(BusinessDashboard)
    expect(wrapper.get('[data-testid="business-panel-payouts"]').text()).toContain('打款队列暂时不可用')
    expect(texts(wrapper, 'business-grade-row')).toHaveLength(5)
    expect(texts(wrapper, 'revenue-item-words')).toHaveLength(2)
  })

  it('skips agent grades and hides /agent/* links for auditors without agent:view permission', async () => {
    const wrapper = await mountPage(BusinessDashboard, 'auditor')

    expect(mockedGet).toHaveBeenCalledWith('/ledger/revenue', { params: { from: undefined, to: undefined } })
    expect(mockedGet).toHaveBeenCalledWith('/agents/commissions/queue')
    expect(mockedGet).toHaveBeenCalledWith('/agents/commissions/summary')
    expect(mockedGet).not.toHaveBeenCalledWith('/agents/grades')
    expect(mockedGet).not.toHaveBeenCalledWith('/apps')
    expect(wrapper.find('[data-testid="business-panel-payouts"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="business-panel-payouts-more"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="business-panel-grades"]').exists()).toBe(false)
  })
})

describe('AgentPortalBusiness', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = ''
    vi.clearAllMocks()
    respond()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
  })

  it('shows only his own break, a month at a time, narrowed by his lines', async () => {
    const wrapper = await mountPage(AgentPortalBusiness, 'agent')

    expect(mockedGet).toHaveBeenCalledWith('/agent/ledger/revenue', { params: { from: undefined, to: undefined } })
    expect(wrapper.find('[data-testid="revenue-custom-range"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="business-panel-payouts"]').exists()).toBe(false)
    await wrapper.get('[data-testid="revenue-line-select"]').element.parentElement!.querySelector<HTMLButtonElement>('[data-value="app-2"]')!.click()
    await flushPromises()
    expect(mockedGet).toHaveBeenLastCalledWith('/agent/ledger/revenue', { params: { from: '2026-10-01', to: '2026-10-31', app_id: 'app-2' } })
  })
})
