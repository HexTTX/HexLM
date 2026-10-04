import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import type { AgentGrade, AgentGradeCard, AgentPeriod } from '@/types/grade'
import AgentGrades from './AgentGrades.vue'
import AgentPortalGrade from './AgentPortalGrade.vue'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn() }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn() } }))
vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return { ...actual, useDebounceFn: (fn: () => void) => fn }
})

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

const climbing: AgentGrade = {
  agent_id: 'ag-1', name: '星河数码', kind: 'Promoter', status: 'active', grade: 2, rate_bps: 800, steps: 3, net_minor: 128000, own_minor: 98000,
  next_threshold_minor: 300000, keep_minor: 60000, low_streak: 0, zero_streak: 0, graded_period: '2026-09-01T00:00:00+08:00',
}
const slipping: AgentGrade = {
  ...climbing, agent_id: 'ag-2', name: '李四', grade: 3, rate_bps: 1000, net_minor: 15000, own_minor: 15000, next_threshold_minor: null,
  keep_minor: 200000, low_streak: 1, zero_streak: 2,
}
const bare: AgentGrade = {
  ...climbing, agent_id: 'ag-3', name: '王五', grade: 0, rate_bps: 0, steps: 0, net_minor: 0, own_minor: 0, next_threshold_minor: null, keep_minor: null,
}
const periods: AgentPeriod[] = [
  { period_id: 'p-2', agent_id: 'ag-1', currency: 'CNY', net_gmv_minor: 320000, grade: 3, next_rate_bps: 1000, low_streak: 0, zero_streak: 0,
    period_start: '2026-09-01T00:00:00+08:00', created_at: '2026-10-01T00:05:00+08:00' },
  { period_id: 'p-1', agent_id: 'ag-1', currency: 'CNY', net_gmv_minor: 0, grade: 2, next_rate_bps: 800, low_streak: 1, zero_streak: 1,
    period_start: '2026-08-01T00:00:00+08:00', created_at: '2026-09-01T00:05:00+08:00' },
]
const card: AgentGradeCard = {
  current: climbing, downline_minor: 30000, periods,
  ladder: [{ threshold_minor: 0, rate_bps: 500, keep_minor: 0 }, { threshold_minor: 100000, rate_bps: 800, keep_minor: 60000 }, { threshold_minor: 300000, rate_bps: 1000, keep_minor: 200000 }],
  period_start: '2026-10-01T00:00:00+08:00', zero_streak_limit: 3,
}

function respond(items: AgentGrade[] = [climbing, slipping, bare]) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/agents/grades') return { data: { items, period_start: '2026-10-01T00:00:00+08:00', zero_streak_limit: 3 } }
    if (url === '/agents/grades/ag-1/periods') return { data: { items: periods } }
    if (url === '/agent/grade') return { data: card }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage(component: typeof AgentGrades | typeof AgentPortalGrade) {
  const wrapper = mount(component, { attachTo: document.body, global: { stubs: { CompactDesktopRefreshButton: true } } })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function byTestId<T extends HTMLElement = HTMLElement>(testId: string) {
  const element = document.querySelector<T>(`[data-testid="${testId}"]`)
  if (!element) throw new Error(`no [data-testid="${testId}"]`)
  return element
}

describe('agent grades', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    respond()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
  })

  it('shows each agent with his grade, his team net and how far he is from moving', async () => {
    const wrapper = await mountPage(AgentGrades)

    expect(wrapper.get('[data-testid="grades-note"]').text()).toBe('当前档按 9 月定；本月净成交到目前为止，连同下级')
    const rows = wrapper.findAll('[data-testid="grade-row"]')
    expect(rows).toHaveLength(3)
    expect(rows[0]!.get('[data-testid="grade-badge"]').text()).toBe('第 2 档 · 8%')
    expect(rows[0]!.get('[data-testid="grade-net"]').text()).toBe('¥1280.00')
    expect(rows[0]!.get('[data-testid="grade-next"]').text()).toBe('离下一档还差 ¥1720.00')
    expect(rows[0]!.get('[data-testid="grade-keep"]').text()).toBe('已过保级线')
    expect(rows[1]!.get('[data-testid="grade-next"]').text()).toBe('已是最高档')
    expect(rows[1]!.get('[data-testid="grade-keep"]').text()).toBe('低于保级线 ¥1850.00')
    expect(rows[1]!.get('[data-testid="grade-keep"]').classes()).toContain('text-warning')
    expect(rows[1]!.get('[data-testid="grade-low"]').text()).toBe('连续 1 期低于保级线，满 2 期降一档')
    expect(rows[1]!.get('[data-testid="grade-zero"]').text()).toBe('连续 2 期零成交，满 3 期停链')
    expect(rows[2]!.get('[data-testid="grade-badge"]').text()).toBe('未设阶梯')
    expect(rows[2]!.get('[data-testid="grade-none"]').text()).toBe('没设阶梯，不计佣金')
    expect(byTestId('grades-footer-count').textContent).toContain('3')

    await wrapper.get('[data-testid="grades-kind-filter"]').element.parentElement!.querySelector<HTMLButtonElement>('[data-value="Wholesaler"]')!.click()
    await flushPromises()
    const params = (mockedGet.mock.calls.filter(call => call[0] === '/agents/grades').slice(-1)[0]![1] as { params: Record<string, unknown> }).params
    expect(params).toEqual({ kind: 'Wholesaler', q: undefined })
  })

  it('opens an agent periods with the moves between them', async () => {
    const wrapper = await mountPage(AgentGrades)
    await wrapper.findAll('[data-testid="grade-open"]')[0]!.trigger('click')
    await flushPromises()

    expect(byTestId('grade-periods-dialog').textContent).toContain('星河数码')
    const rows = document.querySelectorAll('[data-testid="grade-period"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.querySelector('[data-testid="grade-period-month"]')!.textContent).toBe('2026 年 9 月')
    expect(rows[0]!.querySelector('[data-testid="grade-period-move"]')!.textContent!.trim()).toBe('升档')
    expect(rows[0]!.querySelector('[data-testid="grade-period-grade"]')!.textContent).toBe('第 3 档 · 10%')
    expect(rows[1]!.querySelector('[data-testid="grade-period-move"]')).toBeNull()
    expect(rows[1]!.querySelector('[data-testid="grade-period-zero"]')!.textContent).toBe('零成交 1 期')
  })

  it('shows the agent where he stands, his ladder with his grade marked and his periods', async () => {
    const wrapper = await mountPage(AgentPortalGrade)

    expect(wrapper.get('[data-testid="agent-grade-current"]').text()).toBe('第 2 档 · 8%')
    expect(wrapper.get('[data-testid="agent-grade-net"]').text()).toBe('¥1280.00')
    expect(wrapper.get('[data-testid="agent-grade-split"]').text()).toBe('自己 ¥980.00 · 下级 ¥300.00')
    expect(wrapper.get('[data-testid="agent-grade-next"]').text()).toBe('离下一档还差 ¥1720.00')
    const steps = wrapper.findAll('[data-testid="agent-grade-step"]')
    expect(steps).toHaveLength(3)
    expect(steps[1]!.attributes('data-current')).toBe('true')
    expect(steps[1]!.text()).toContain('8%')
    expect(steps[0]!.text()).toContain('—')
    expect(wrapper.findAll('[data-testid="grade-period"]')).toHaveLength(2)
  })

  it('tells the agent when the owner has not set his ladder', async () => {
    mockedGet.mockResolvedValueOnce({ data: { ...card, current: { ...climbing, grade: 0, steps: 0, rate_bps: 0, next_threshold_minor: null, keep_minor: null }, ladder: [], periods: [] } })
    const wrapper = await mountPage(AgentPortalGrade)
    expect(wrapper.get('[data-testid="agent-grade-current"]').text()).toBe('未设阶梯')
    expect(wrapper.get('[data-testid="agent-grade-no-ladder"]').text()).toBe('会长还没给你设费率阶梯')
    expect(wrapper.get('[data-testid="grade-periods-empty"]').text()).toContain('下个月初出第一期')
  })
})
