/******************************************************************************
 *  File: frontend/src/views/apps/components/AppTrialConfigCard.test.ts
 *  Description: Frontend module for AppTrialConfigCard test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-09
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import AppTrialConfigCard from './AppTrialConfigCard.vue'
import { DEFAULT_LINE_SIGNUP } from '@/types/linePolicy'
import type { SenderConfigView } from '@/types/senderConfig'

const accountSignupDefaults = () => ({ ...DEFAULT_LINE_SIGNUP })

function mountTrialCard(overrides: Partial<InstanceType<typeof AppTrialConfigCard>['$props']> = {}) {
  return mount(AppTrialConfigCard, {
    props: {
      allowRegister: true,
      allowTrial: true,
      trialTime: 60,
      trialPoints: 10,
      allowTrialAnimation: 'none',
      ...overrides
    }
  })
}

describe('AppTrialConfigCard', () => {
  it('drops the trial limit section and the gifted card template', () => {
    const wrapper = mountTrialCard()

    expect(wrapper.find('[data-testid="trial-card-type-select"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('赠送卡类')
    // The trial limit section is gone.
    expect(wrapper.text()).not.toContain('试用限制')
    expect(wrapper.find('#trial-limit').exists()).toBe(false)
  })

  it('associates trial numeric fields with visible labels', () => {
    for (const [billingMode, id] of [['time', 'trial-time'], ['points', 'trial-points']] as const) {
      const wrapper = mountTrialCard({ billingMode })
      expect(wrapper.get(`#${id}`).attributes('id')).toBe(id)
      expect(wrapper.get(`label[for="${id}"]`).attributes('for')).toBe(id)
    }
  })

  describe('sign-up mode', () => {
    const optionButton = (wrapper: ReturnType<typeof mountTrialCard>, label: string) =>
      wrapper.findAll('[data-testid="signup-mode"] button').find(option => option.text() === label)!

    it('is titled 注册配置 and starts on 扫码注册 with WeChat and QQ', () => {
      const wrapper = mountTrialCard()

      expect(wrapper.text()).toContain('注册配置')
      expect(wrapper.text()).not.toContain('试用配置')
      expect(wrapper.findAll('[data-testid="signup-mode"] button').map(option => option.text())).toEqual(['扫码注册', '账号注册', '混合注册'])
      expect(wrapper.find('[data-testid="signup-scan-group"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="signup-account-group"]').exists()).toBe(false)
      expect(wrapper.get('[data-testid="signup-scan-wechat"]').attributes('aria-pressed')).toBe('true')
      expect(wrapper.get('[data-testid="signup-scan-qq"]').attributes('aria-pressed')).toBe('true')
      expect(wrapper.get('[data-testid="signup-scan-douyin"]').attributes('aria-pressed')).toBe('false')
    })

    it('shows email and phone for 账号注册 and both groups for 混合注册, scan first', async () => {
      const wrapper = mountTrialCard()

      await optionButton(wrapper, '账号注册').trigger('click')
      // Scan platforms also decide which platforms sign in and bind, so they never hide.
      expect(wrapper.find('[data-testid="signup-scan-group"]').exists()).toBe(true)
      expect(wrapper.get('[data-testid="signup-account-group"]').text()).toContain('邮箱')
      expect(wrapper.get('[data-testid="signup-account-group"]').text()).toContain('手机')

      await optionButton(wrapper, '混合注册').trigger('click')
      const scan = wrapper.get('[data-testid="signup-scan-group"]')
      const account = wrapper.get('[data-testid="signup-account-group"]')
      expect(scan.element.compareDocumentPosition(account.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      // No helper text under the sections; the help dialog explains them.
      expect(wrapper.find('[data-testid="signup-mode-hint"]').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('防止刷试用')
    })

    it('keeps at least one platform and one account type on', async () => {
      const wrapper = mountTrialCard()

      await wrapper.get('[data-testid="signup-scan-qq"]').trigger('click')
      await wrapper.get('[data-testid="signup-scan-wechat"]').trigger('click')
      expect(wrapper.get('[data-testid="signup-scan-wechat"]').attributes('aria-pressed')).toBe('true')
      await wrapper.get('[data-testid="signup-scan-douyin"]').trigger('click')
      expect(wrapper.get('[data-testid="signup-scan-douyin"]').attributes('aria-pressed')).toBe('true')

      await optionButton(wrapper, '账号注册').trigger('click')
      await wrapper.get('[data-testid="signup-account-email"]').trigger('click')
      await wrapper.get('[data-testid="signup-account-phone"]').trigger('click')
      expect(wrapper.get('[data-testid="signup-account-phone"]').attributes('aria-pressed')).toBe('true')
      expect(wrapper.get('[data-testid="signup-account-email"]').attributes('aria-pressed')).toBe('false')
    })
  })

  describe('scan platform credentials', () => {
    const app = (issuer: 'wechat' | 'qq' | 'douyin', configured: boolean, enabled: boolean) =>
      ({ issuer, configured, app_id: configured ? 'id-' + issuer : '', secret_set: configured, enabled, callback_url: '', updated_at: null, bound_count: 0 })

    it('names ticked platforms whose sign-in app is missing or off, and links to 系统设置', async () => {
      const wrapper = mountTrialCard({ oauthApps: [app('wechat', true, true), app('qq', true, false), app('douyin', false, false)] })

      // WeChat and QQ are ticked by default: QQ is switched off, 抖音 is not ticked.
      expect(wrapper.get('[data-testid="signup-scan-oauth-status"]').text()).toContain('未配置：QQ')
      expect(wrapper.get('[data-testid="signup-scan-oauth-status"]').text()).not.toContain('微信')
      await wrapper.get('[data-testid="signup-scan-oauth-link"]').trigger('click')
      expect(wrapper.emitted('configure-oauth')).toHaveLength(1)
    })

    it('shows no status when every ticked platform is ready or the apps could not be read', () => {
      expect(mountTrialCard({ oauthApps: [app('wechat', true, true), app('qq', true, true), app('douyin', false, false)] })
        .find('[data-testid="signup-scan-oauth-status"]').exists()).toBe(false)
      expect(mountTrialCard().find('[data-testid="signup-scan-oauth-status"]').exists()).toBe(false)
    })
  })

  describe('account kind sending services', () => {
    const sender = (channel: 'email' | 'sms', enabled: boolean): SenderConfigView =>
      ({ id: channel, channel, provider: channel === 'email' ? 'smtp' : 'aliyun', name: channel, sender_name: '', endpoint: '', port: '', account: '',
        access_key_hint: '', access_key_set: false, secret_set: true, template_id: '', app_id: '', region: '', template_var: '', enabled, updated_at: '' })
    const accountSignup = { account_kinds: 'email,phone', signup_mode: 'account' as const }

    it('names ticked kinds whose channel has no enabled service, and links to 系统设置', async () => {
      const wrapper = mountTrialCard({ senderConfigs: [sender('email', true), sender('sms', false)], signup: { ...accountSignupDefaults(), ...accountSignup } })

      const status = wrapper.get('[data-testid="signup-account-sender-status"]')
      expect(status.text()).toContain('未配置：手机')
      expect(status.text()).not.toContain('邮箱')
      await wrapper.get('[data-testid="signup-account-sender-link"]').trigger('click')
      expect(wrapper.emitted('configure-sender')).toHaveLength(1)
    })

    it('shows no status when every ticked kind can get a code or the services could not be read', () => {
      expect(mountTrialCard({ senderConfigs: [sender('email', true), sender('sms', true)], signup: { ...accountSignupDefaults(), ...accountSignup } })
        .find('[data-testid="signup-account-sender-status"]').exists()).toBe(false)
      expect(mountTrialCard({ signup: { ...accountSignupDefaults(), ...accountSignup } })
        .find('[data-testid="signup-account-sender-status"]').exists()).toBe(false)
    })
  })

  describe('gifted time unit', () => {
    const unitSelect = (wrapper: ReturnType<typeof mountTrialCard>) =>
      wrapper.findAllComponents({ name: 'Select' }).find(select => select.find('[data-testid="trial-time-unit"]').exists())!

    it('shows stored minutes in the largest unit that divides them', () => {
      expect((mountTrialCard({ trialTime: 1440 }).get('#trial-time').element as HTMLInputElement).value).toBe('1')
      expect((mountTrialCard({ trialTime: 120 }).get('#trial-time').element as HTMLInputElement).value).toBe('2')
      expect((mountTrialCard({ trialTime: 45 }).get('#trial-time').element as HTMLInputElement).value).toBe('45')
      expect(mountTrialCard().get('label[for="trial-time"]').text()).toBe('赠送时长')
      expect(mountTrialCard().get('[data-testid="trial-time-unit"]').attributes('aria-label')).toBe('赠送时长单位')
    })

    it('emits minutes for the typed amount and keeps the amount when the unit changes', async () => {
      const wrapper = mountTrialCard({ trialTime: 1440 })

      await wrapper.get('#trial-time').setValue('3')
      expect(wrapper.emitted('update:trialTime')!.slice(-1)[0]).toEqual([4320])

      await wrapper.setProps({ trialTime: 4320 })
      unitSelect(wrapper).vm.$emit('update:modelValue', '60')
      await wrapper.vm.$nextTick()
      expect(wrapper.emitted('update:trialTime')!.slice(-1)[0]).toEqual([180])
    })
  })

  describe('gift by billing mode', () => {
    it('shows only gifted time for time billing', () => {
      const wrapper = mountTrialCard({ billingMode: 'time' })

      expect(wrapper.find('[data-testid="trial-time-field"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="trial-points-field"]').exists()).toBe(false)
    })

    it('shows only gifted points for points billing', () => {
      const wrapper = mountTrialCard({ billingMode: 'points' })

      expect(wrapper.find('[data-testid="trial-points-field"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="trial-time-field"]').exists()).toBe(false)
      expect(wrapper.find('#trial-time').exists()).toBe(false)
    })
  })

  describe('sign-up basics row', () => {
    afterEach(() => {
      vi.useRealTimers()
      vi.unstubAllGlobals()
    })

    it('puts the sign-up switch and idle cleanup on the left, the agreement link with paste and copy on the right', () => {
      const wrapper = mountTrialCard()
      const row = wrapper.get('[data-testid="signup-basics"]')
      const [left, right] = row.element.children as unknown as [HTMLElement, HTMLElement]

      expect(row.classes()).toEqual(expect.arrayContaining(['grid', 'sm:grid-cols-2']))
      expect(left.textContent).toContain('注册开关')
      expect(left.textContent).toContain('闲号清理')
      expect(right.textContent).toContain('用户协议')
      expect(right.querySelector('[data-testid="signup-agreement-url"]')).not.toBeNull()
      expect(right.querySelector('[data-testid="signup-agreement-paste"]')).not.toBeNull()
      expect(right.querySelector('[data-testid="signup-agreement-copy"]')).not.toBeNull()
      // Order: basics row, then 注册福利, then 注册方式.
      const benefit = wrapper.get('[data-testid="signup-benefit-section"]').element
      const mode = wrapper.get('[data-testid="signup-mode-section"]').element
      expect(row.element.compareDocumentPosition(benefit) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(benefit.compareDocumentPosition(mode) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    })

    it('toggles sign-up and greys out the sign-up mode and gift sections when it is off', async () => {
      const wrapper = mountTrialCard({ allowRegister: true })
      const toggle = wrapper.get('[data-testid="signup-register-toggle"]')

      expect(toggle.text()).toBe('已开启')
      await toggle.trigger('click')
      expect(wrapper.emitted('toggle-allow-register')).toEqual([[false]])

      await wrapper.setProps({ allowRegister: false })
      expect(wrapper.get('[data-testid="signup-register-toggle"]').text()).toBe('已关闭')
      expect(wrapper.get('[data-testid="signup-mode-picker"]').classes()).toContain('opacity-50')
      expect(wrapper.get('[data-testid="signup-mode-picker"]').attributes('inert')).toBeDefined()
      expect(wrapper.get('[data-testid="signup-benefit-section"]').classes()).toContain('opacity-50')
    })

    it('keeps scan platforms selectable for binding while sign-up is off', async () => {
      const wrapper = mountTrialCard({ allowRegister: false })
      const section = wrapper.get('[data-testid="signup-mode-section"]')
      const scan = wrapper.get('[data-testid="signup-scan-group"]')

      expect(section.attributes('inert')).toBeUndefined()
      expect(scan.attributes('inert')).toBeUndefined()
      expect(scan.classes()).not.toContain('opacity-50')
      await wrapper.get('[data-testid="signup-scan-douyin"]').trigger('click')
      expect(wrapper.get('[data-testid="signup-scan-douyin"]').attributes('aria-pressed')).toBe('true')

      // Account-only sign-up lists scan platforms too; with sign-up off the account types stay greyed out.
      await wrapper.setProps({ allowRegister: true })
      await wrapper.findAll('[data-testid="signup-mode"] button').find(option => option.text() === '账号注册')!.trigger('click')
      expect(wrapper.find('[data-testid="signup-scan-group"]').exists()).toBe(true)
      await wrapper.setProps({ allowRegister: false })
      expect(wrapper.find('[data-testid="signup-scan-group"]').exists()).toBe(true)
      expect(wrapper.get('[data-testid="signup-account-group"]').attributes('inert')).toBeDefined()
    })

    it('offers idle cleanup as off, a quarter, one year or two years, off by default', () => {
      const wrapper = mountTrialCard()
      const select = wrapper.findAllComponents({ name: 'Select' })[0]!

      expect(select.find('[data-testid="signup-idle-cleanup"]').exists()).toBe(true)
      expect(select.props('modelValue')).toBe('off')
      const vm = wrapper.vm as unknown as { IDLE_CLEANUP_OPTIONS: { label: string }[] }
      expect(vm.IDLE_CLEANUP_OPTIONS.map(option => option.label)).toEqual(['关闭', '一季', '一年', '两年'])
    })

    it('pastes the agreement link from the clipboard and flags a non-http link', async () => {
      vi.stubGlobal('navigator', { clipboard: { readText: vi.fn().mockResolvedValue('  https://example.com/terms  ') } })
      const wrapper = mountTrialCard()
      const input = () => wrapper.get('[data-testid="signup-agreement-url"]')

      await wrapper.get('[data-testid="signup-agreement-paste"]').trigger('click')
      await new Promise(resolve => setTimeout(resolve, 0))
      expect((input().element as HTMLInputElement).value).toBe('https://example.com/terms')
      expect(input().attributes('aria-invalid')).toBeUndefined()

      await input().setValue('example.com/terms')
      expect(input().attributes('aria-invalid')).toBe('true')
    })
  })

  describe('gift window', () => {
    afterEach(() => {
      vi.useRealTimers()
    })

    it('puts the gift on the left and start, end and the status badge on the right', () => {
      const wrapper = mountTrialCard()
      const row = wrapper.get('[data-testid="signup-benefit-row"]')

      expect(row.classes()).toEqual(expect.arrayContaining(['grid', 'sm:grid-cols-2']))
      expect(row.element.children[0]!.getAttribute('data-testid')).toBe('trial-time-field')
      const window = wrapper.get('[data-testid="signup-benefit-window"]')
      expect(window.text()).toContain('起始时间')
      expect(window.text()).toContain('结束时间')
      // The badge comes last and has no visible header, only a spacer and an accessible name.
      expect(window.text()).not.toContain('当前状态')
      const [startCell, endCell, statusCell] = window.element.children as unknown as [HTMLElement, HTMLElement, HTMLElement]
      expect(startCell.querySelector('[data-testid="signup-benefit-start"]')).not.toBeNull()
      expect(endCell.querySelector('[data-testid="signup-benefit-end"]')).not.toBeNull()
      const status = wrapper.get('[data-testid="signup-benefit-status"]')
      expect(statusCell.contains(status.element)).toBe(true)
      expect(status.attributes('aria-label')).toBe('当前状态')
      expect(status.element.previousElementSibling!.className).toContain('h-4')
      expect(wrapper.get('[data-testid="signup-benefit-start"]').attributes('type')).toBe('date')
    })

    it('reads 未开始 before the start, 进行中 inside the window and 已结束 after the end; an empty date leaves that side open', async () => {
      vi.useFakeTimers()
      vi.setSystemTime(new Date(2026, 8, 25, 12))
      const wrapper = mountTrialCard()
      const status = () => wrapper.get('[data-testid="signup-benefit-status"]').text()

      // No dates picked: the server grants the gift from now on, so the badge says so.
      expect(status()).toBe('进行中')
      await wrapper.get('[data-testid="signup-benefit-end"]').setValue('2026-12-31')
      expect(status()).toBe('进行中')
      await wrapper.get('[data-testid="signup-benefit-end"]').setValue('')

      await wrapper.get('[data-testid="signup-benefit-start"]').setValue('2026-10-01')
      expect(status()).toBe('未开始')

      await wrapper.get('[data-testid="signup-benefit-start"]').setValue('2026-09-01')
      await wrapper.get('[data-testid="signup-benefit-end"]').setValue('2026-09-25')
      expect(status()).toBe('进行中')

      await wrapper.get('[data-testid="signup-benefit-end"]').setValue('2026-09-24')
      expect(status()).toBe('已结束')

      // An end before the start is flagged.
      await wrapper.get('[data-testid="signup-benefit-end"]').setValue('2026-08-01')
      expect(wrapper.get('[data-testid="signup-benefit-end"]').attributes('aria-invalid')).toBe('true')
    })
  })

  it('shows 已停止 as soon as the sign-up gift is switched off, whatever the dates', async () => {
    const wrapper = mountTrialCard({ allowTrial: true })
    await wrapper.get('[data-testid="signup-benefit-start"]').setValue('2020-01-01')
    expect(wrapper.get('[data-testid="signup-benefit-status"]').text()).toBe('进行中')

    await wrapper.setProps({ allowTrial: false })
    expect(wrapper.get('[data-testid="signup-benefit-status"]').text()).toBe('已停止')
  })

  describe('invite reward', () => {
    // Binds the sign-up row the way the page does, so what the card writes comes back to it.
    function mountBound(overrides: Partial<InstanceType<typeof AppTrialConfigCard>['$props']> = {}) {
      const wrapper: ReturnType<typeof mountTrialCard> = mountTrialCard({
        signup: accountSignupDefaults(),
        'onUpdate:signup': (value: typeof DEFAULT_LINE_SIGNUP) => wrapper.setProps({ signup: value }),
        ...overrides
      })
      return wrapper
    }
    const signupOf = (wrapper: ReturnType<typeof mountTrialCard>) => wrapper.props('signup') as typeof DEFAULT_LINE_SIGNUP

    it('sits under the gift, switches on and stores the reward in minutes with the monthly cap', async () => {
      const wrapper = mountBound()
      const benefit = wrapper.get('[data-testid="signup-benefit-section"]').element
      const invite = wrapper.get('[data-testid="signup-invite-section"]')
      expect(benefit.compareDocumentPosition(invite.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(invite.classes()).toContain('opacity-50')
      expect(wrapper.get('[data-testid="signup-invite-time"]').attributes('disabled')).toBeDefined()

      const toggle = wrapper.get('[data-testid="signup-invite-toggle"]')
      expect(toggle.text()).toBe('未启用')
      await toggle.trigger('click')
      expect(signupOf(wrapper).invite_enabled).toBe(true)
      expect(wrapper.get('[data-testid="signup-invite-toggle"]').text()).toBe('已启用')
      expect(wrapper.get('[data-testid="signup-invite-section"]').classes()).not.toContain('opacity-50')

      // Nothing set yet types in days.
      await wrapper.get('[data-testid="signup-invite-time"]').setValue('2')
      expect(signupOf(wrapper).invite_minutes).toBe(2880)
      expect(wrapper.get('label[for="invite-monthly-cap"]').text()).toBe('每人每月')
      await wrapper.get('[data-testid="signup-invite-cap"]').setValue('101')
      expect(signupOf(wrapper).invite_monthly_cap).toBe(101)
      expect(wrapper.get('[data-testid="signup-invite-cap"]').attributes('aria-invalid')).toBe('true')
      await wrapper.get('[data-testid="signup-invite-cap"]').setValue('3')
      expect(wrapper.get('[data-testid="signup-invite-cap"]').attributes('aria-invalid')).toBeUndefined()
    })

    it('gives points on a points line and rests with sign-up when it is off', async () => {
      const wrapper = mountBound({ billingMode: 'points', signup: { ...accountSignupDefaults(), invite_enabled: true } })
      expect(wrapper.find('[data-testid="signup-invite-time"]').exists()).toBe(false)
      await wrapper.get('[data-testid="signup-invite-points"]').setValue('30')
      expect(signupOf(wrapper).invite_coin).toBe(30)

      await wrapper.setProps({ allowRegister: false })
      const invite = wrapper.get('[data-testid="signup-invite-section"]')
      expect(invite.classes()).toContain('opacity-50')
      expect(invite.attributes('inert')).toBeDefined()
    })
  })
})
