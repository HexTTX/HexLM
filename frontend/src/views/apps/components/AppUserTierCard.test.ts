import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import AppUserTierCard from './AppUserTierCard.vue'
import { DEFAULT_LINE_LEVEL } from '@/types/linePolicy'

const groups = [
  { key: 'normal-task', label: '普通加分' },
  { key: 'advanced-feature', label: '高级加分' },
] as const

// Picks a strategy and confirms the switch, as the dialog does.
function switchStrategy(wrapper: ReturnType<typeof mount>, strategy: string) {
  const vm = wrapper.vm as unknown as { requestStrategy: (value: unknown) => void; confirmStrategy: () => void }
  vm.requestStrategy(strategy)
  vm.confirmStrategy()
}
describe('AppUserTierCard', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('puts normal tasks in the left half and advanced features in the right half', () => {
    const wrapper = mount(AppUserTierCard)
    const left = wrapper.get('[data-testid="app-user-tier-normal-task-inputs"]')
    const right = wrapper.get('[data-testid="app-user-tier-advanced-feature-inputs"]')

    expect(wrapper.text()).toContain('用户分级')
    expect(left.element.parentElement!.className).toContain('sm:grid-cols-2')
    expect(left.element.nextElementSibling).toBe(right.element)
  })

  it('opens with 等级数量 (级) and 分级策略 on the left and the 功能监控 tile on the right', () => {
    const wrapper = mount(AppUserTierCard)

    expect(wrapper.get('label[for="app-user-tier-count"]').text()).toBe('等级数量')
    const count = wrapper.get('[data-testid="app-user-tier-count"]')
    expect((count.element as HTMLInputElement).value).toBe('5')
    expect(count.attributes('min')).toBe('3')
    expect(count.attributes('max')).toBe('10')
    expect(count.element.parentElement!.querySelector('span')!.textContent).toBe('级')

    expect(wrapper.get('#app-user-tier-strategy-label').text()).toBe('分级策略')
    const strategy = wrapper.get('[data-testid="app-user-tier-strategy"]')
    expect(strategy.attributes('aria-labelledby')).toBe('app-user-tier-strategy-label')

    const monitoring = wrapper.get('[data-testid="app-user-tier-monitoring"]')
    expect(monitoring.text()).toBe('功能监控')
    expect(monitoring.attributes('aria-pressed')).toBe('true')
    expect(monitoring.element.previousElementSibling!.className).toContain('h-4')
    // The tile has the whole right half to itself, with no status text beside it.
    const monitoringHalf = wrapper.get('[data-testid="app-user-tier-monitoring-inputs"]')
    expect(monitoringHalf.classes()).not.toContain('grid')
    expect(monitoringHalf.element.children).toHaveLength(2)
    expect(wrapper.find('[data-testid="app-user-tier-monitoring-hint"]').exists()).toBe(false)
  })

  it('stops normal and advanced rewards while 功能监控 is off', async () => {
    const wrapper = mount(AppUserTierCard)
    const inputs = ['normal-task-cost', 'normal-task-monthly-cap', 'advanced-feature-cost', 'advanced-feature-monthly-cap']
      .map(key => wrapper.get(`[data-testid="app-user-tier-${key}"]`).element as HTMLInputElement)

    expect(inputs.every(input => !input.disabled)).toBe(true)

    await wrapper.get('[data-testid="app-user-tier-monitoring"]').trigger('click')

    expect(wrapper.get('[data-testid="app-user-tier-monitoring"]').attributes('aria-pressed')).toBe('false')
    expect(inputs.every(input => input.disabled)).toBe(true)
    expect(wrapper.get('[data-testid="app-user-tier-normal-task-inputs"]').classes()).toContain('opacity-50')
    expect(wrapper.get('[data-testid="app-user-tier-advanced-feature-inputs"]').classes()).toContain('opacity-50')
    // Other rewards do not depend on feature tracking.
    expect((wrapper.get('[data-testid="app-user-tier-active-daily"]').element as HTMLInputElement).disabled).toBe(false)
  })

  it('uses a themed tooltip for the threshold preview, not a native title', () => {
    const wrapper = mount(AppUserTierCard)
    const thresholds = wrapper.get('[data-testid="app-user-tier-thresholds"]')

    expect(thresholds.attributes('title')).toBeUndefined()
    expect(thresholds.attributes('data-state')).toBeDefined()
  })

  it('asks before switching strategy and only resets the rewards once confirmed', async () => {
    const wrapper = mount(AppUserTierCard, { attachTo: document.body })
    const vm = wrapper.vm as unknown as { requestStrategy: (value: string) => void }
    const renewal = () => (wrapper.get('[data-testid="app-user-tier-renewal-bonus"]').element as HTMLInputElement).value
    const dialog = () => document.body.querySelector('[data-testid="app-user-tier-strategy-confirm-dialog"]')

    await wrapper.get('[data-testid="app-user-tier-renewal-bonus"]').setValue('99')

    // Picking the current strategy again does nothing.
    vm.requestStrategy('gentle')
    await wrapper.vm.$nextTick()
    expect(dialog()).toBeNull()

    // Cancel keeps both the strategy and the manual edit.
    vm.requestStrategy('accelerate')
    await wrapper.vm.$nextTick()
    expect(dialog()).not.toBeNull()
    expect(document.body.querySelector('[data-testid="app-user-tier-strategy-confirm-title"]')!.textContent).toContain('确认切换')
    expect(dialog()!.textContent).toContain('确定要将分级策略切换为「加速」')
    expect(document.body.querySelector('[data-testid="app-user-tier-strategy-confirm-aside"]')!.textContent).toContain('当前 平缓')
    expect(document.body.querySelector('[data-testid="app-user-tier-strategy-confirm-panel"]')!.textContent).toContain('手动修改过的数值会被覆盖')
    const cancel = [...dialog()!.querySelectorAll('button')].find(button => button.textContent?.trim() === '取消')!
    cancel.click()
    await wrapper.vm.$nextTick()
    expect(dialog()).toBeNull()
    expect(renewal()).toBe('99')

    // Confirm switches and applies the preset.
    vm.requestStrategy('accelerate')
    await wrapper.vm.$nextTick()
    const confirm = [...dialog()!.querySelectorAll('button')].find(button => button.textContent?.trim() === '确认切换')!
    confirm.click()
    await wrapper.vm.$nextTick()
    await wrapper.vm.$nextTick()
    expect(dialog()).toBeNull()
    expect(renewal()).toBe('120')
    wrapper.unmount()
  })

  it('previews each tier threshold from the tier count, strategy curve and total cap', async () => {
    const wrapper = mount(AppUserTierCard)
    const thresholds = () => wrapper.get('[data-testid="app-user-tier-thresholds"]').text()

    // 平缓 by default: 3000 × (i/4)^1.5, rounded to tens.
    expect(thresholds()).toBe('V1 0 · V2 380 · V3 1060 · V4 1950 · V5 3000')

    await wrapper.get('[data-testid="app-user-tier-count"]').setValue('3')
    expect(thresholds()).toBe('V1 0 · V2 1060 · V3 3000')

    // Out-of-range counts are clamped to 3–10.
    await wrapper.get('[data-testid="app-user-tier-count"]').setValue('20')
    expect(thresholds().split(' · ')).toHaveLength(10)

    await wrapper.get('[data-testid="app-user-tier-count"]').setValue('5')
    await wrapper.get('[data-testid="app-user-tier-bonus-cap"]').setValue('2000')
    expect(thresholds()).toBe('V1 0 · V2 250 · V3 710 · V4 1300 · V5 2000')
  })

  it.each(groups)('labels the $label group and splits its cost and monthly cap evenly', ({ key, label }) => {
    const wrapper = mount(AppUserTierCard)
    const group = wrapper.get(`[data-testid="app-user-tier-${key}-inputs"]`)
    const heading = wrapper.get(`[data-testid="app-user-tier-${key}-label"]`)

    expect(group.classes()).toEqual(expect.arrayContaining(['grid', 'grid-cols-2']))
    expect(group.element.children).toHaveLength(3)
    expect(heading.text()).toBe(label)
    expect(heading.classes()).toEqual(expect.arrayContaining(['col-span-2', 'block', 'leading-4']))

    const cost = wrapper.get(`[data-testid="app-user-tier-${key}-cost"]`)
    expect(cost.attributes('type')).toBe('number')
    expect(cost.classes()).toContain('pr-14')
    expect(cost.element.parentElement!.querySelector('span')!.textContent).toBe('分一次')

    const cap = wrapper.get(`[data-testid="app-user-tier-${key}-monthly-cap"]`)
    expect(cap.classes()).toEqual(expect.arrayContaining(['pl-14', 'pr-8']))
    const [prefix, suffix] = [...cap.element.parentElement!.querySelectorAll('span')] as [HTMLElement, HTMLElement]
    expect(prefix.textContent).toBe('月上限')
    expect(prefix.className).toContain('left-3')
    expect(suffix.textContent).toBe('分')
    expect(suffix.className).toContain('right-3')
  })

  it('pairs 金额加分 (元一分) and 续费加 … 分 in the left half, and 资历加分 with 总上限 … 分 in the right half', () => {
    const wrapper = mount(AppUserTierCard)
    const grid = wrapper.get('[data-testid="app-user-tier-normal-task-inputs"]').element.parentElement!
    const children = [...grid.children].map(child => child.getAttribute('data-testid'))

    // Rows of halves: tier setup, task rewards, payment rewards + seniority, activity + threshold preview, lifecycle.
    expect(children).toEqual([
      'app-user-tier-level-inputs',
      'app-user-tier-monitoring-inputs',
      'app-user-tier-normal-task-inputs',
      'app-user-tier-advanced-feature-inputs',
      'app-user-tier-reward-inputs',
      'app-user-tier-term-inputs',
      'app-user-tier-active-inputs',
      'app-user-tier-threshold-group',
      'app-user-tier-retention-inputs',
      'app-user-tier-decay-inputs',
    ])
    for (const [pair, cols, members] of [
      ['reward-inputs', 'grid-cols-2', ['amount-bonus-group', 'renewal-bonus-group']],
      ['term-inputs', 'grid-cols-[minmax(0,30fr)_minmax(0,30fr)_minmax(0,40fr)]', ['full-term-bonus-group', 'full-term-points-group', 'bonus-cap-group']],
    ] as const) {
      const half = wrapper.get(`[data-testid="app-user-tier-${pair}"]`)
      expect(half.classes()).toEqual(expect.arrayContaining(['grid', cols]))
      expect([...half.element.children].map(child => child.getAttribute('data-testid')))
        .toEqual(members.map(member => `app-user-tier-${member}`))
    }

    const amount = wrapper.get('[data-testid="app-user-tier-amount-bonus"]')
    expect(wrapper.get('label[for="app-user-tier-amount-bonus"]').text()).toBe('金额加分')
    expect(amount.attributes('type')).toBe('number')
    expect(amount.classes()).toContain('pr-14')
    expect(amount.element.parentElement!.querySelector('span')!.textContent).toBe('元一分')

    // 续费加分 has no visible header: 续费加 … 分 inside the input, a spacer keeps it level.
    expect(wrapper.find('label[for="app-user-tier-renewal-bonus"]').exists()).toBe(false)
    const renewal = wrapper.get('[data-testid="app-user-tier-renewal-bonus"]')
    expect(renewal.attributes('aria-label')).toBe('续费加分')
    expect(renewal.classes()).toEqual(expect.arrayContaining(['pl-14', 'pr-8']))
    const [renewalPrefix, renewalSuffix] = [...renewal.element.parentElement!.querySelectorAll('span')] as [HTMLElement, HTMLElement]
    expect(renewalPrefix.textContent).toBe('续费加')
    expect(renewalPrefix.className).toContain('left-3')
    expect(renewalSuffix.textContent).toBe('分')
    const renewalSpacer = renewal.element.parentElement!.previousElementSibling!
    expect(renewalSpacer.className).toContain('h-4')
    expect(renewalSpacer.getAttribute('aria-hidden')).toBe('true')
  })

  it('builds 资历加分 as … 月一次 + … 分 and 加分上限 as 总上限 … 分', () => {
    const wrapper = mount(AppUserTierCard)

    expect(wrapper.get('label[for="app-user-tier-full-term-bonus"]').text()).toBe('资历加分')
    const fullTerm = wrapper.get('[data-testid="app-user-tier-full-term-bonus"]')
    expect(fullTerm.attributes('type')).toBe('number')
    expect(fullTerm.classes()).toContain('pr-14')
    expect(fullTerm.element.parentElement!.querySelector('span')!.textContent).toBe('月一次')
    const points = wrapper.get('[data-testid="app-user-tier-full-term-points"]')
    expect(points.attributes('aria-label')).toBe('资历加分每次分值')
    expect(points.classes()).toContain('pr-8')
    expect(points.element.parentElement!.querySelector('span')!.textContent).toBe('分')
    expect(points.element.parentElement!.previousElementSibling!.className).toContain('h-4')
    // The unit select is gone: no dropdown trigger in the card.
    expect(wrapper.find('[data-testid="app-user-tier-full-term-unit"]').exists()).toBe(false)

    // 加分上限 has no visible header either; its spacer keeps it level with 资历加分.
    expect(wrapper.find('label[for="app-user-tier-bonus-cap"]').exists()).toBe(false)
    const cap = wrapper.get('[data-testid="app-user-tier-bonus-cap"]')
    expect(cap.attributes('aria-label')).toBe('加分上限')
    expect(cap.element.parentElement!.previousElementSibling!.className).toContain('h-4')
    expect(cap.classes()).toEqual(expect.arrayContaining(['pl-14', 'pr-8']))
    const [prefix, suffix] = [...cap.element.parentElement!.querySelectorAll('span')] as [HTMLElement, HTMLElement]
    expect(prefix.textContent).toBe('总上限')
    expect(prefix.className).toContain('left-3')
    expect(suffix.textContent).toBe('分')
    expect(suffix.className).toContain('right-3')
  })

  it('packs 活跃加分 (分一天), 活跃周 … 分 and 月上限 … 分 into the left half of the third row', () => {
    const wrapper = mount(AppUserTierCard)
    const half = wrapper.get('[data-testid="app-user-tier-active-inputs"]')

    expect(half.classes()).toEqual(expect.arrayContaining(['grid', 'grid-cols-[minmax(0,28fr)_minmax(0,36fr)_minmax(0,36fr)]']))
    expect([...half.element.children].map(child => child.getAttribute('data-testid'))).toEqual([
      'app-user-tier-active-daily-group',
      'app-user-tier-active-weekly-group',
      'app-user-tier-active-cap-group',
    ])

    expect(wrapper.get('label[for="app-user-tier-active-daily"]').text()).toBe('活跃加分')
    const daily = wrapper.get('[data-testid="app-user-tier-active-daily"]')
    expect(daily.classes()).toContain('pr-[3.25rem]')
    expect(daily.element.parentElement!.querySelector('span')!.textContent).toBe('分一天')

    for (const [key, prefixText, aria] of [
      ['active-weekly', '活跃周', '活跃周加分'],
      ['active-cap', '月上限', '活跃加分月上限'],
    ] as const) {
      expect(wrapper.find(`label[for="app-user-tier-${key}"]`).exists()).toBe(false)
      const input = wrapper.get(`[data-testid="app-user-tier-${key}"]`)
      expect(input.attributes('aria-label')).toBe(aria)
      expect(input.classes()).toEqual(expect.arrayContaining(['pl-[3.25rem]', 'pr-7']))
      const [prefix, suffix] = [...input.element.parentElement!.querySelectorAll('span')] as [HTMLElement, HTMLElement]
      expect(prefix.textContent).toBe(prefixText)
      expect(suffix.textContent).toBe('分')
      expect(input.element.parentElement!.previousElementSibling!.className).toContain('h-4')
    }
  })

  it('starts from the recommended defaults', () => {
    const wrapper = mount(AppUserTierCard)
    const defaults: Record<string, string> = {
      'normal-task-cost': '2',
      'normal-task-monthly-cap': '100',
      'advanced-feature-cost': '5',
      'advanced-feature-monthly-cap': '100',
      'amount-bonus': '1',
      'renewal-bonus': '80',
      'full-term-bonus': '3',
      'full-term-points': '100',
      'bonus-cap': '3000',
      'active-daily': '2',
      'active-weekly': '10',
      'active-cap': '100',
    }
    for (const [key, value] of Object.entries(defaults)) {
      expect((wrapper.get(`[data-testid="app-user-tier-${key}"]`).element as HTMLInputElement).value).toBe(value)
    }
  })

  it.each([
    ['step', { 'normal-task-cost': '1', 'advanced-feature-monthly-cap': '60', 'renewal-bonus': '50', 'full-term-points': '60', 'bonus-cap': '2000', 'active-cap': '60' }, 'V1 0 · V2 500 · V3 1000 · V4 1500 · V5 2000'],
    ['accelerate', { 'normal-task-cost': '3', 'advanced-feature-monthly-cap': '150', 'renewal-bonus': '120', 'full-term-points': '150', 'bonus-cap': '6000', 'active-cap': '150' }, 'V1 0 · V2 380 · V3 1500 · V4 3380 · V5 6000'],
  ] as const)('resets rewards and cap to the %s preset when the strategy switches', async (strategy, expected, thresholds) => {
    const wrapper = mount(AppUserTierCard)
    // A manual edit is overwritten by the preset.
    await wrapper.get('[data-testid="app-user-tier-normal-task-cost"]').setValue('9')

    switchStrategy(wrapper, strategy)
    await wrapper.vm.$nextTick()

    for (const [key, value] of Object.entries(expected)) {
      expect((wrapper.get(`[data-testid="app-user-tier-${key}"]`).element as HTMLInputElement).value).toBe(value)
    }
    expect(wrapper.get('[data-testid="app-user-tier-thresholds"]').text()).toBe(thresholds)
  })

  it('adds the lifecycle row: 断档清零 and 保级周期 on the left, 闲置衰减 on the right', () => {
    const wrapper = mount(AppUserTierCard)

    for (const [half, members] of [
      ['retention-inputs', ['lapse-reset-group', 'hold-days-group']],
      ['decay-inputs', ['idle-days-group', 'idle-percent-group']],
    ] as const) {
      const group = wrapper.get(`[data-testid="app-user-tier-${half}"]`)
      expect(group.classes()).toEqual(expect.arrayContaining(['grid', 'grid-cols-2']))
      expect([...group.element.children].map(child => child.getAttribute('data-testid')))
        .toEqual(members.map(member => `app-user-tier-${member}`))
    }

    for (const [key, label, suffix, value] of [
      ['lapse-reset', '断档清零', '天未续费', '7'],
      ['hold-days', '保级周期', '天不降级', '30'],
      ['idle-days', '闲置衰减', '天未登录', '30'],
    ] as const) {
      expect(wrapper.get(`label[for="app-user-tier-${key}"]`).text()).toBe(label)
      const input = wrapper.get(`[data-testid="app-user-tier-${key}"]`)
      expect((input.element as HTMLInputElement).value).toBe(value)
      expect(input.classes()).toContain('pr-16')
      expect(input.element.parentElement!.querySelector('span')!.textContent).toBe(suffix)
    }

    // 每月扣 … % has no visible header; the spacer keeps it level with 闲置衰减.
    expect(wrapper.find('label[for="app-user-tier-idle-percent"]').exists()).toBe(false)
    const percent = wrapper.get('[data-testid="app-user-tier-idle-percent"]')
    expect((percent.element as HTMLInputElement).value).toBe('10')
    expect(percent.attributes('aria-label')).toBe('闲置衰减每月扣除比例')
    expect(percent.attributes('max')).toBe('100')
    expect(percent.classes()).toEqual(expect.arrayContaining(['pl-14', 'pr-8']))
    const [prefix, suffix] = [...percent.element.parentElement!.querySelectorAll('span')] as [HTMLElement, HTMLElement]
    expect(prefix.textContent).toBe('每月扣')
    expect(suffix.textContent).toBe('%')
    expect(percent.element.parentElement!.previousElementSibling!.className).toContain('h-4')
  })

  it('keeps the lifecycle settings when the strategy switches', async () => {
    const wrapper = mount(AppUserTierCard)
    await wrapper.get('[data-testid="app-user-tier-hold-days"]').setValue('45')

    switchStrategy(wrapper, 'accelerate')
    await wrapper.vm.$nextTick()

    expect((wrapper.get('[data-testid="app-user-tier-hold-days"]').element as HTMLInputElement).value).toBe('45')
    expect((wrapper.get('[data-testid="app-user-tier-lapse-reset"]').element as HTMLInputElement).value).toBe('7')
  })
  it('shows a loaded row as is, even when its strategy differs from the default', async () => {
    const saved = { ...DEFAULT_LINE_LEVEL, strategy: 'accelerate' as const, normal_points: 9, points_cap: 4000, telemetry_scoring: false }
    const wrapper = mount(AppUserTierCard, { props: { level: saved } })
    await wrapper.vm.$nextTick()

    expect((wrapper.get('[data-testid="app-user-tier-normal-task-cost"]').element as HTMLInputElement).value).toBe('9')
    expect((wrapper.get('[data-testid="app-user-tier-bonus-cap"]').element as HTMLInputElement).value).toBe('4000')
    expect(wrapper.get('[data-testid="app-user-tier-monitoring"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.emitted('update:level')).toBeUndefined()
  })

  it('emits the whole row with numbers when a field changes', async () => {
    const wrapper = mount(AppUserTierCard, { props: { level: { ...DEFAULT_LINE_LEVEL } } })
    await wrapper.get('[data-testid="app-user-tier-hold-days"]').setValue('45')

    expect(wrapper.emitted('update:level')!.slice(-1)[0]).toEqual([{ ...DEFAULT_LINE_LEVEL, hold_days: 45 }])
  })
})
