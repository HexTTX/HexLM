import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import AppDeviceSessionCard from './AppDeviceSessionCard.vue'
import { Select } from '@/components/ui/select'
import type { LineDeviceSessionLimits, LineDeviceSessionSettings } from '@/types/line'

vi.mock('@/components/ui/select', () => ({
  Select: { props: ['modelValue', 'disabled'], emits: ['update:modelValue'], template: '<div :data-value="modelValue" :data-disabled="disabled"><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], template: '<button type="button" :data-value="value"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span />' }
}))

const limits: LineDeviceSessionLimits = {
  rate_limit_rate_default: 60,
  rate_limit_rate_max: 600,
  grace_window_max_seconds: 2592000,
  reissue_ttl_min_seconds: 3600,
  reissue_ttl_max_seconds: 31536000
}

function settings(overrides: Partial<LineDeviceSessionSettings> = {}): LineDeviceSessionSettings {
  return {
    device_quota: 1,
    session_quota: null,
    reissue_ttl_seconds: null,
    rate_limit_rate: null,
    grace_window_seconds: 0,
    pin_policy: 'strict',
    free_rebind_quota: 0,
    rebind_reset_count: 1,
    rebind_reset_unit: 'month',
    rebind_overflow: 'purchase',
    rebind_cost_points: 0,
    rebind_cost_seconds: 0,
    device_overflow: 'reject',
    device_switch_count: 0,
    device_switch_unit: 'day',
    rebind_strategy: 'paid',
    ...overrides
  }
}

function mountCard(props: Partial<InstanceType<typeof AppDeviceSessionCard>['$props']> = {}) {
  return mount(AppDeviceSessionCard, {
    props: { settings: settings(), limits, supportsGraceWindow: false, billingMode: 'time', ...props }
  })
}

function lastUpdate(wrapper: ReturnType<typeof mountCard>) {
  const events = wrapper.emitted('update:field') ?? []
  return events[events.length - 1]
}

describe('AppDeviceSessionCard', () => {
  it('puts the four session settings in one card, two per row from sm up', () => {
    const wrapper = mountCard()

    expect(wrapper.findAll('[data-testid="device-session-card"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="device-session-fields"]').classes()).toEqual(expect.arrayContaining(['grid-cols-1', 'sm:grid-cols-2']))
    for (const id of ['reissue-ttl', 'rate-limit', 'grace-window']) {
      expect(wrapper.find(`[data-testid="device-session-${id}"]`).exists()).toBe(true)
    }
    // Device and session quotas are no longer edited on this card.
    expect(wrapper.find('[data-testid="device-session-device-quota"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="device-session-session-quota"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="device-session-pin"]').exists()).toBe(true)
  })

  it('keeps field hints out of the card and relies on placeholders', () => {
    const wrapper = mountCard()

    expect(wrapper.findAll('p')).toHaveLength(0)
    expect(wrapper.get('[data-testid="device-session-rate-limit"]').attributes('placeholder')).toBe('默认 60')
  })

  it('labels the reissue TTL as the absolute timeout', () => {
    expect(mountCard().get('label[for="device-session-reissue-ttl"]').text()).toBe('绝对超时')
  })

  it('emits null when optional numbers are cleared and whole numbers otherwise', async () => {
    const wrapper = mountCard({ settings: settings({ rate_limit_rate: 90 }) })

    await wrapper.get('[data-testid="device-session-rate-limit"]').setValue('')
    expect(lastUpdate(wrapper)).toEqual(['rate_limit_rate', null])

    await wrapper.get('[data-testid="device-session-rate-limit"]').setValue('120')
    expect(lastUpdate(wrapper)).toEqual(['rate_limit_rate', 120])
  })

  it('shows the absolute timeout in the largest whole unit and converts back to seconds', async () => {
    const wrapper = mountCard({ settings: settings({ reissue_ttl_seconds: 7 * 86400 }) })

    expect((wrapper.get('[data-testid="device-session-reissue-ttl"]').element as HTMLInputElement).value).toBe('7')
    await wrapper.get('[data-testid="device-session-reissue-ttl"]').setValue('10')
    expect(lastUpdate(wrapper)).toEqual(['reissue_ttl_seconds', 10 * 86400])
  })

  it('labels the grace window as hardware-only', () => {
    expect(mountCard().get('label[for="device-session-grace-window"]').text()).toBe('硬件-离线宽限')
  })

  it('counts the offline grace in days, weeks or months (30-day cap)', async () => {
    const wrapper = mountCard({ supportsGraceWindow: true, settings: settings({ grace_window_seconds: 2 * 7 * 86400 }) })
    const unitSelect = wrapper.get('[data-testid="device-session-grace-unit"]').element.closest('[data-value]')!
    const options = [...unitSelect.querySelectorAll('button[data-value]')].map(b => b.textContent!.trim())

    expect(options).toEqual(['天', '周', '月'])
    expect((wrapper.get('[data-testid="device-session-grace-window"]').element as HTMLInputElement).value).toBe('2')
    await wrapper.get('[data-testid="device-session-grace-window"]').setValue('3')
    expect(lastUpdate(wrapper)).toEqual(['grace_window_seconds', 3 * 7 * 86400])
  })

  it('locks the grace window unless hardware login is on', () => {
    expect(mountCard({ supportsGraceWindow: false }).get('[data-testid="device-session-grace-window"]').attributes('disabled')).toBeDefined()
    expect(mountCard({ supportsGraceWindow: true }).get('[data-testid="device-session-grace-window"]').attributes('disabled')).toBeUndefined()
  })

  it('uses the sliding segmented control for certificate pinning', async () => {
    const wrapper = mountCard()

    expect(wrapper.get('[data-testid="device-session-pin-strict"]').attributes('aria-checked')).toBe('true')
    await wrapper.get('[data-testid="device-session-pin-permit"]').trigger('click')
    expect(lastUpdate(wrapper)).toEqual(['pin_policy', 'permit'])
  })

  describe('personal device limit', () => {
    it('reads single or multi from the device quota and switches via the slider', async () => {
      const wrapper = mountCard()

      expect(wrapper.get('[data-testid="device-session-personal-single"]').attributes('aria-checked')).toBe('true')
      await wrapper.get('[data-testid="device-session-personal-multi"]').trigger('click')
      expect(lastUpdate(wrapper)).toEqual(['device_quota', 2])

      const multi = mountCard({ settings: settings({ device_quota: 5 }) })
      expect(multi.get('[data-testid="device-session-personal-multi"]').attributes('aria-checked')).toBe('true')
      await multi.get('[data-testid="device-session-personal-single"]').trigger('click')
      expect(lastUpdate(multi)).toEqual(['device_quota', 1])
    })

    it('adds the device cap in multi mode and ignores caps below two', async () => {
      const wrapper = mountCard({ settings: settings({ device_quota: 3 }) })

      const cap = wrapper.get('[data-testid="device-session-max-devices"]')
      expect((cap.element as HTMLInputElement).value).toBe('3')

      await cap.setValue('1')
      expect(wrapper.emitted('update:field')).toBeUndefined()
      await cap.setValue('12')
      expect(lastUpdate(wrapper)).toEqual(['device_quota', 12])
    })

    it('wraps the whole personal-device-limit area in a bordered section, like the risk-level box', () => {
      const wrapper = mountCard({ settings: settings({ device_quota: 3, rebind_strategy: 'mixed', free_rebind_quota: 2 }) })
      const section = wrapper.get('[data-testid="device-session-personal-section"]')

      expect(section.classes()).toEqual(expect.arrayContaining(['rounded-lg', 'border', 'bg-muted/10', 'p-3']))
      // Every field this block owns lives inside the box: the mode switch, the strategy select,
      // the cap/overflow and paid-settings row, and the free-switch rule row.
      for (const testid of [
        'device-session-personal',
        'device-session-strategy-cell',
        'device-session-limit-row',
        'device-session-free-rebind-group',
      ]) {
        expect(section.find(`[data-testid="${testid}"]`).exists()).toBe(true)
      }
    })

    it('offers reject-new or evict-oldest below the mode switch once the cap is full', () => {
      const wrapper = mountCard({ settings: settings({ device_quota: 3, device_overflow: 'evict' }) })
      const detail = wrapper.get('[data-testid="device-session-personal-detail"]')

      // Cap and overflow pair up in the left half of the row below the mode switch.
      expect(detail.classes()).toEqual(expect.arrayContaining(['grid', 'grid-cols-2']))
      expect(detail.classes()).not.toContain('col-span-full')
      expect(detail.find('div[data-value="evict"]').exists()).toBe(true)
      expect(detail.findAll('button[data-value]').map(b => b.text())).toEqual(['拒绝新机', '踢旧迎新'])
      expect(mountCard().find('[data-testid="device-session-personal-detail"]').exists()).toBe(false)
    })

    it('offers free, paid and mixed switch strategies in one select beside the mode switch', () => {
      const wrapper = mountCard()
      const cell = wrapper.get('[data-testid="device-session-strategy-cell"]')

      expect(cell.classes()).not.toContain('col-span-full')
      expect(cell.findAll('button[data-value]').map(b => b.attributes('data-value'))).toEqual(['free', 'paid', 'mixed'])
      expect(wrapper.find('div[data-value="paid"]').exists()).toBe(true)
    })

    it('shows only the settings the chosen strategy uses', () => {
      const paid = mountCard({ settings: settings({ rebind_strategy: 'paid' }) })
      expect(paid.find('[data-testid="device-session-paid-pair"]').exists()).toBe(true)
      expect(paid.find('[data-testid="device-session-free-rebind-group"]').exists()).toBe(false)

      const free = mountCard({ settings: settings({ rebind_strategy: 'free', free_rebind_quota: 2 }) })
      expect(free.find('[data-testid="device-session-paid-pair"]').exists()).toBe(false)
      expect(free.find('[data-testid="device-session-free-rebind-group"]').exists()).toBe(true)

      const mixed = mountCard({ settings: settings({ rebind_strategy: 'mixed', free_rebind_quota: 2 }) })
      expect(mixed.find('[data-testid="device-session-paid-pair"]').exists()).toBe(true)
      expect(mixed.find('[data-testid="device-session-free-rebind-group"]').exists()).toBe(true)
    })

    it('puts cap and overflow left and paid settings right in the row below', () => {
      const multiPaid = mountCard({ settings: settings({ device_quota: 3, rebind_strategy: 'paid' }) })
      const row = multiPaid.get('[data-testid="device-session-limit-row"]')
      expect(row.classes()).toEqual(expect.arrayContaining(['grid-cols-1', 'sm:grid-cols-2']))
      expect(row.element.children[0]!.getAttribute('data-testid')).toBe('device-session-personal-detail')
      expect(row.element.children[1]!.getAttribute('data-testid')).toBe('device-session-paid-pair')

      // Multi mode: payment | deduction split 40:60 like free count | interval below, so the
      // deduction lines up with the interval and the payment select with the free count.
      const multiPair = row.get('[data-testid="device-session-paid-pair"]')
      expect(multiPair.classes()).toContain('grid-cols-[minmax(0,40fr)_minmax(0,60fr)]')
      const freePair = mountCard({ settings: settings({ device_quota: 3, rebind_strategy: 'mixed', free_rebind_quota: 2 }) })
        .get('[data-testid="device-session-free-rebind-pair"]')
      expect(multiPair.classes().find(c => c.startsWith('grid-cols-'))).toBe(freePair.classes().find(c => c.startsWith('grid-cols-')))

      // Single mode spreads the paid settings over both halves: payment left, deduction right.
      for (const strategy of ['paid', 'mixed'] as const) {
        const single = mountCard({ settings: settings({ rebind_strategy: strategy, free_rebind_quota: 1, rebind_overflow: 'deduct' }) })
        const pair = single.get('[data-testid="device-session-paid-pair"]')
        expect(pair.classes()).toEqual(['contents'])
        expect(single.get('[data-testid="device-session-limit-row"]').element.children).toHaveLength(1)
        expect(pair.element.children).toHaveLength(2)
        expect(pair.element.children[0]!.querySelector('[data-testid="device-session-overflow"]')).not.toBeNull()
        expect(pair.element.children[1]!.querySelector('#device-session-cost-seconds')).not.toBeNull()
      }

      // Nothing to show on a single-device, free-only line: the row goes away.
      expect(mountCard({ settings: settings({ rebind_strategy: 'free', free_rebind_quota: 1 }) }).find('[data-testid="device-session-limit-row"]').exists()).toBe(false)
    })

    it('needs at least one free switch once free switches are in play', async () => {
      const wrapper = mountCard({ settings: settings({ rebind_strategy: 'paid', free_rebind_quota: 0 }) })
      const strategy = wrapper.findAllComponents(Select).find(select => select.props('modelValue') === 'paid')!

      strategy.vm.$emit('update:modelValue', 'mixed')
      expect(wrapper.emitted('update:field')).toEqual([['rebind_strategy', 'mixed'], ['free_rebind_quota', 1]])
    })

    it('switches an evicting line to the free strategy and keeps paid lines off evict', async () => {
      const multi = mountCard({ settings: settings({ device_quota: 3, rebind_strategy: 'paid' }) })
      const overflow = multi.findAllComponents(Select).find(select => select.props('modelValue') === 'reject')!

      overflow.vm.$emit('update:modelValue', 'evict')
      expect(multi.emitted('update:field')).toEqual([['device_overflow', 'evict'], ['rebind_strategy', 'free'], ['free_rebind_quota', 1]])

      // Entering multi mode with a stored evict policy drops the policy rather than the paid strategy.
      const single = mountCard({ settings: settings({ device_overflow: 'evict', rebind_strategy: 'paid' }) })
      await single.get('[data-testid="device-session-personal-multi"]').trigger('click')
      expect(single.emitted('update:field')).toEqual([['device_quota', 2], ['device_overflow', 'reject']])
    })

    it('reads the free switch rule as period, count and interval, split like the rows above', async () => {
      const wrapper = mountCard({ settings: settings({ rebind_strategy: 'free', free_rebind_quota: 2 }) })
      const group = wrapper.get('[data-testid="device-session-free-rebind-group"]')

      // Same outer split as the rows above (half | pair of quarters) so column edges line up:
      // period under the mode switch, free count and interval under the cap/overflow quarters.
      expect(group.classes()).toEqual(expect.arrayContaining(['grid-cols-1', 'sm:grid-cols-2', 'gap-3']))
      const pair = wrapper.get('[data-testid="device-session-free-rebind-pair"]')
      // Narrower than an even split: the free-count input can stay short, leaving the interval's
      // own input + unit dropdown room to match the "扣除时长" dropdown's width above.
      expect(pair.classes()).toEqual(expect.arrayContaining(['grid', 'gap-2']))
      expect(pair.classes().some(name => name === 'grid-cols-2')).toBe(false)
      expect(wrapper.get('[data-testid="device-session-switch-unit"]').classes()).toContain('w-20')
      expect(group.findAll('label').map(l => l.text())).toEqual(['重置周期', '免费次数', '换机间隔'])
      expect(group.findAll('button[data-value]').map(b => b.text())).toEqual(['月', '季', '年', '天', '周', '月'])

      await wrapper.get('[data-testid="device-session-free-rebind"]').setValue('3')
      expect(lastUpdate(wrapper)).toEqual(['free_rebind_quota', 3])
      await wrapper.get('[data-testid="device-session-reset-count"]').setValue('2')
      expect(lastUpdate(wrapper)).toEqual(['rebind_reset_count', 2])
      await wrapper.get('[data-testid="device-session-switch-count"]').setValue('')
      expect(lastUpdate(wrapper)).toEqual(['device_switch_count', 0])
    })

    it('flags an interval too long to use every free switch of a period', () => {
      // 3 free switches a month leave at most 10 days between them.
      const base = { rebind_strategy: 'mixed' as const, free_rebind_quota: 3 }
      const ok = mountCard({ settings: settings({ ...base, device_switch_count: 10, device_switch_unit: 'day' }) })
      expect(ok.find('[data-testid="device-session-switch-hint"]').exists()).toBe(false)

      const tooLong = mountCard({ settings: settings({ ...base, device_switch_count: 2, device_switch_unit: 'week' }) })
      expect(tooLong.get('[data-testid="device-session-switch-hint"]').text()).toBe('≤ 10 天')
      expect(tooLong.get('[data-testid="device-session-switch-count"]').attributes('aria-invalid')).toBe('true')
    })

    it('limits an evicting multi-device line to the free strategy', () => {
      const evict = mountCard({ settings: settings({ device_quota: 3, device_overflow: 'evict', rebind_strategy: 'free', free_rebind_quota: 1 }) })
      const strategyRow = evict.get('[data-testid="device-session-strategy-cell"]')

      expect(evict.get('[data-testid="device-session-strategy-hint"]').text()).toBe('踢旧迎新仅支持免费')
      expect(strategyRow.get('button[data-value="free"]').attributes('disabled')).toBeUndefined()
      expect(strategyRow.get('button[data-value="paid"]').attributes('disabled')).toBeDefined()
      expect(strategyRow.get('button[data-value="mixed"]').attributes('disabled')).toBeDefined()
      // Single mode never evicts, whatever the stored multi-device policy says.
      expect(mountCard({ settings: settings({ device_overflow: 'evict' }) }).find('[data-testid="device-session-strategy-hint"]').exists()).toBe(false)
    })

    it('hides the deduction amount when paying means buying a rebind card', () => {
      const wrapper = mountCard({ billingMode: 'points' })

      expect(wrapper.find('[data-testid="device-session-cost-points"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="device-session-cost-seconds"]').exists()).toBe(false)
    })

    it('deducts points on point-billed lines', async () => {
      const wrapper = mountCard({ billingMode: 'points', settings: settings({ rebind_overflow: 'deduct' }) })

      expect(wrapper.find('[data-testid="device-session-cost-seconds"]').exists()).toBe(false)
      await wrapper.get('[data-testid="device-session-cost-points"]').setValue('50')
      expect(lastUpdate(wrapper)).toEqual(['rebind_cost_points', 50])
    })

    it('deducts duration on time-billed lines and converts it to seconds', async () => {
      const wrapper = mountCard({ billingMode: 'time', settings: settings({ rebind_overflow: 'deduct', rebind_cost_seconds: 2 * 86400 }) })

      expect(wrapper.find('[data-testid="device-session-cost-points"]').exists()).toBe(false)
      const cost = wrapper.get('[data-testid="device-session-cost-seconds"]')
      expect((cost.element as HTMLInputElement).value).toBe('2')
      await cost.setValue('3')
      expect(lastUpdate(wrapper)).toEqual(['rebind_cost_seconds', 3 * 86400])
    })
  })

  it('gives every field header the same block height so inputs in a row line up', () => {
    const wrapper = mountCard({ settings: settings({ device_quota: 3, rebind_strategy: 'mixed', free_rebind_quota: 2, rebind_overflow: 'deduct' }) })
    const headers = wrapper.findAll('label, span[class*="uppercase"]')

    expect(headers.length).toBeGreaterThan(12)
    for (const header of headers) {
      expect(header.classes()).toEqual(expect.arrayContaining(['block', 'leading-4']))
    }

    // Headers paired with an optional hint span (换机策略, 换机间隔) sit in a wrapper div; pin its
    // height explicitly rather than trusting flex content sizing to match a bare label's height
    // across browsers and fonts.
    for (const label of ['换机策略', '换机间隔']) {
      const wrap = wrapper.findAll('label, span').find(el => el.text() === label)!.element.parentElement!
      expect(wrap.className).toContain('h-4')
    }
  })

  it('asks the page for help and uses no palette colors or sub-10px text', async () => {
    const wrapper = mountCard()

    await wrapper.get('button[aria-label="设备会话说明"]').trigger('click')
    expect(wrapper.emitted('show-help')).toHaveLength(1)
    expect(wrapper.html()).not.toMatch(/(?:text|bg|border)-(?:red|green|blue|sky|indigo|violet|rose|amber|emerald|teal|cyan|orange|yellow)-\d{3}/)
    expect(wrapper.html()).not.toMatch(/text-\[(?:8|9)px\]/)
  })
})
