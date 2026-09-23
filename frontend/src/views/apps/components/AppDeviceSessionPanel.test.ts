import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import AppDeviceSessionPanel from './AppDeviceSessionPanel.vue'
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
    ...overrides
  }
}

function mountPanel(props: Partial<InstanceType<typeof AppDeviceSessionPanel>['$props']> = {}) {
  return mount(AppDeviceSessionPanel, {
    props: {
      settings: settings(),
      limits,
      enforced: true,
      supportsGraceWindow: false,
      ...props
    }
  })
}

function lastUpdate(wrapper: ReturnType<typeof mountPanel>) {
  const events = wrapper.emitted('update:field') ?? []
  return events[events.length - 1]
}

describe('AppDeviceSessionPanel', () => {
  it('shows the not-enforced notice only while the protocol ignores these settings', () => {
    expect(mountPanel({ enforced: false }).find('[data-testid="device-session-not-enforced"]').exists()).toBe(true)
    expect(mountPanel({ enforced: true }).find('[data-testid="device-session-not-enforced"]').exists()).toBe(false)
  })

  it('stacks on phones and uses two columns from 1024px with the rhythm card spanning both rows', () => {
    const wrapper = mountPanel()

    expect(wrapper.get('[data-testid="device-session-grid"]').classes()).toEqual(expect.arrayContaining(['grid', 'lg:grid-cols-2']))
    expect(wrapper.get('[data-testid="device-session-rhythm-card"]').classes()).toContain('lg:row-span-2')
  })

  it('emits null when optional numbers are cleared and a whole number otherwise', async () => {
    const wrapper = mountPanel({ settings: settings({ session_quota: 2 }) })

    await wrapper.get('[data-testid="device-session-session-quota"]').setValue('')
    expect(lastUpdate(wrapper)).toEqual(['session_quota', null])

    await wrapper.get('[data-testid="device-session-rate-limit"]').setValue('120')
    expect(lastUpdate(wrapper)).toEqual(['rate_limit_rate', 120])
  })

  it('explains that a session quota of one kicks the older login instead of rejecting', () => {
    const wrapper = mountPanel({ settings: settings({ session_quota: 1 }) })

    const hint = wrapper.get('[data-testid="device-session-session-quota-hint"]')
    expect(hint.text()).toContain('新登录会顶掉旧的')
    expect(hint.classes()).toContain('text-primary')
  })

  it('shows reissue TTL in the largest whole unit and converts input back to seconds', async () => {
    const wrapper = mountPanel({ settings: settings({ reissue_ttl_seconds: 7 * 86400 }) })

    const input = wrapper.get('[data-testid="device-session-reissue-ttl"]').element as HTMLInputElement
    expect(input.value).toBe('7')

    await wrapper.get('[data-testid="device-session-reissue-ttl"]').setValue('10')
    expect(lastUpdate(wrapper)).toEqual(['reissue_ttl_seconds', 10 * 86400])
  })

  it('uses the platform default as the rate limit placeholder', () => {
    const wrapper = mountPanel()

    expect(wrapper.get('[data-testid="device-session-rate-limit"]').attributes('placeholder')).toBe('默认 60')
  })

  it('locks the grace window unless the line allows hardware-key login', () => {
    const locked = mountPanel({ supportsGraceWindow: false })
    expect(locked.get('[data-testid="device-session-grace-window"]').attributes('disabled')).toBeDefined()
    expect(locked.get('[data-testid="device-session-grace-hint"]').text()).toContain('仅硬件狗登录适用')

    const open = mountPanel({ supportsGraceWindow: true })
    expect(open.get('[data-testid="device-session-grace-window"]').attributes('disabled')).toBeUndefined()
  })

  it('renders pin policy as a keyboard-accessible radio group in the theme color', async () => {
    const wrapper = mountPanel()

    const strict = wrapper.get('[data-testid="device-session-pin-strict"]')
    const permit = wrapper.get('[data-testid="device-session-pin-permit"]')
    expect(strict.element.tagName).toBe('BUTTON')
    expect(strict.attributes('aria-checked')).toBe('true')
    expect(strict.classes()).toEqual(expect.arrayContaining(['border-primary', 'text-primary']))
    expect(permit.attributes('aria-checked')).toBe('false')

    await permit.trigger('click')
    expect(lastUpdate(wrapper)).toEqual(['pin_policy', 'permit'])
  })

  it('warns in the semantic warning color when pin policy is permissive', () => {
    const wrapper = mountPanel({ settings: settings({ pin_policy: 'permit' }) })

    expect(wrapper.get('[data-testid="device-session-pin-hint"]').classes()).toContain('text-warning')
  })

  it('does not use hardcoded palette colors or sub-10px text', () => {
    const html = mountPanel({ enforced: false }).html()

    expect(html).not.toMatch(/(?:text|bg|border)-(?:red|green|blue|sky|indigo|violet|rose|amber|emerald|teal|cyan|orange|yellow)-\d{3}/)
    expect(html).not.toMatch(/text-\[(?:8|9)px\]/)
  })

  it('asks the page to open the help dialog at the matching page', async () => {
    const wrapper = mountPanel()

    const helpButtons = wrapper.findAll('button').filter(button => ['设备名额说明', '会话节奏说明', '网络说明'].includes(button.attributes('aria-label') ?? ''))
    expect(helpButtons).toHaveLength(3)
    await helpButtons[2]?.trigger('click')
    expect(wrapper.emitted('show-help')?.[0]).toEqual([2])
  })
})
