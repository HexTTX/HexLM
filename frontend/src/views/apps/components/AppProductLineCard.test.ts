import { afterEach, describe, expect, it } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import AppProductLineCard from './AppProductLineCard.vue'
import type { LineEdition, LineEditionSet } from '@/types/linePolicy'

const items = (wrapper: VueWrapper) => wrapper.findAll('[data-testid="app-product-line-item"]')
const value = (wrapper: VueWrapper, testId: string) =>
  (wrapper.get(`[data-testid="${testId}"]`).element as HTMLInputElement).value

describe('AppProductLineCard', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('starts with the main line: fixed code, no delete, tier discount only', () => {
    const wrapper = mount(AppProductLineCard)

    expect(wrapper.text()).toContain('产品分线')
    expect(items(wrapper)).toHaveLength(1)
    expect(wrapper.get('[data-testid="app-product-line-badge"]').text()).toBe('主线')
    expect(wrapper.find('[data-testid="app-product-line-delete"]').exists()).toBe(false)
    expect(value(wrapper, 'app-product-line-name')).toBe('主线')
    expect(value(wrapper, 'app-product-line-code')).toBe('main')
    expect(wrapper.get('[data-testid="app-product-line-code"]').attributes('disabled')).toBeDefined()
    // The main line's name is fixed.
    expect(wrapper.get('[data-testid="app-product-line-name"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="app-product-line-kind-main"]').text()).toBe('主线 · 售卖')
    expect(wrapper.find('[data-testid="app-product-line-discount-group"]').exists()).toBe(true)
    expect(value(wrapper, 'app-product-line-discount-rate')).toBe('95')
    // A line is its own feature set and device rules stay with the device session card.
    expect(wrapper.find('[data-testid="app-product-line-device-limit"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="app-product-line-feature-normal"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('功能授权')
    // The main line is the base rank: no bonuses (its quotas come from the device session card), no moving.
    expect(wrapper.get('[data-testid="app-product-line-rank"]').text()).toContain('第 1 档')
    expect(wrapper.get('[data-testid="app-product-line-rank"]').text()).toContain('基础档，额度按设备会话设置')
    expect(wrapper.find('[data-testid="app-product-line-rank-up"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="app-product-line-bonus-inputs"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="app-product-line-feature-empty"]').exists()).toBe(true)
    // Upgrade offers and trials only make sense for lines above the main one.
    expect(wrapper.find('[data-testid="app-product-line-upgrade-group"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="app-product-line-trial-group"]').exists()).toBe(false)
  })

  it('adds a sale line with discount, upgrade offer and trial defaults and selects it', async () => {
    const wrapper = mount(AppProductLineCard)

    await wrapper.get('[data-testid="app-product-line-add"]').trigger('click')

    expect(items(wrapper)).toHaveLength(2)
    const [main, added] = wrapper.findAll('[data-testid="app-product-line-select"]')
    expect(main!.attributes('aria-pressed')).toBe('false')
    expect(added!.attributes('aria-pressed')).toBe('true')
    expect(value(wrapper, 'app-product-line-name')).toBe('新线路1')
    expect(value(wrapper, 'app-product-line-code')).toBe('line-1')
    expect(value(wrapper, 'app-product-line-discount-rate')).toBe('95')
    expect(value(wrapper, 'app-product-line-upgrade-rate')).toBe('90')
    expect(value(wrapper, 'app-product-line-trial-days')).toBe('3')
    expect(wrapper.get('[data-testid="app-product-line-rank"]').text()).toContain('第 2 档')
    expect(wrapper.get('[data-testid="app-product-line-rank"]').text()).toContain('同时持有多个版本时只按最高档生效')

    // Editing the selected line updates its row in the list.
    await wrapper.get('[data-testid="app-product-line-name"]').setValue('专业版')
    expect(added!.text()).toContain('专业版')
  })

  it('swaps tier perks for a tier threshold on beta lines only', async () => {
    const wrapper = mount(AppProductLineCard)
    await wrapper.get('[data-testid="app-product-line-add"]').trigger('click')

    const beta = wrapper.findAll('[data-testid="app-product-line-kind"] [role="radio"], [data-testid="app-product-line-kind"] button')
      .find(option => option.text() === '内测')!
    await beta.trigger('click')

    expect(wrapper.find('[data-testid="app-product-line-beta-group"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="app-product-line-discount-group"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="app-product-line-upgrade-group"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="app-product-line-trial-group"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-testid="app-product-line-badge"]').map(badge => badge.text())).toEqual(['主线', '内测'])
  })

  it('offers V2 up to the shared tier count and clamps chosen tiers when it shrinks', async () => {
    const wrapper = mount(AppProductLineCard, { props: { tierCount: 5 } })
    await wrapper.get('[data-testid="app-product-line-add"]').trigger('click')
    const vm = wrapper.vm as unknown as { selected: { trialTier: string; discountTier: string } }
    vm.selected.trialTier = '5'

    await wrapper.setProps({ tierCount: 3 })

    expect(vm.selected.trialTier).toBe('3')
    expect(vm.selected.discountTier).toBe('3')
  })

  it('flags an invalid or duplicate line code', async () => {
    const wrapper = mount(AppProductLineCard)
    await wrapper.get('[data-testid="app-product-line-add"]').trigger('click')
    const code = wrapper.get('[data-testid="app-product-line-code"]')

    await code.setValue('Pro')
    expect(wrapper.get('[data-testid="app-product-line-code-hint"]').text()).toBe('小写字母开头，2-32 位')
    expect(code.attributes('aria-invalid')).toBe('true')

    await code.setValue('main')
    expect(wrapper.get('[data-testid="app-product-line-code-hint"]').text()).toBe('标识重复')

    await code.setValue('pro')
    expect(wrapper.find('[data-testid="app-product-line-code-hint"]').exists()).toBe(false)
  })

  it('confirms before deleting a line and falls back to the main line', async () => {
    const wrapper = mount(AppProductLineCard, { attachTo: document.body })
    await wrapper.get('[data-testid="app-product-line-add"]').trigger('click')
    const dialog = () => document.body.querySelector('[data-testid="app-product-line-delete-confirm-dialog"]')

    await wrapper.get('[data-testid="app-product-line-delete"]').trigger('click')
    expect(dialog()).not.toBeNull()
    expect(dialog()!.textContent).toContain('确定要对「新线路1」执行删除操作')
    ;[...dialog()!.querySelectorAll('button')].find(button => button.textContent?.trim() === '取消')!.click()
    await wrapper.vm.$nextTick()
    expect(dialog()).toBeNull()
    expect(items(wrapper)).toHaveLength(2)

    await wrapper.get('[data-testid="app-product-line-delete"]').trigger('click')
    ;[...dialog()!.querySelectorAll('button')].find(button => button.textContent?.trim() === '确认删除')!.click()
    await wrapper.vm.$nextTick()
    await wrapper.vm.$nextTick()
    expect(items(wrapper)).toHaveLength(1)
    expect(value(wrapper, 'app-product-line-code')).toBe('main')
    wrapper.unmount()
  })

  it('stops adding at eight lines', async () => {
    const wrapper = mount(AppProductLineCard)
    for (let index = 0; index < 10; index++) {
      await wrapper.get('[data-testid="app-product-line-add"]').trigger('click')
    }

    expect(items(wrapper)).toHaveLength(8)
    expect(wrapper.get('[data-testid="app-product-line-add"]').attributes('disabled')).toBeDefined()
  })

  it('adds device, session and rebind bonuses on top of the main line for higher lines', async () => {
    const wrapper = mount(AppProductLineCard)
    await wrapper.get('[data-testid="app-product-line-add"]').trigger('click')

    const bonuses = wrapper.get('[data-testid="app-product-line-bonus-inputs"]')
    expect(bonuses.classes()).toEqual(expect.arrayContaining(['col-span-full', 'grid', 'grid-cols-3']))
    for (const [key, label, unit, initial] of [
      ['device-bonus', '设备加成', '台', '1'],
      ['session-bonus', '多开加成', '开', '0'],
      ['rebind-bonus', '换绑加成', '次', '1'],
    ] as const) {
      expect(wrapper.get(`label[for="app-product-line-${key}"]`).text()).toBe(label)
      const input = wrapper.get(`[data-testid="app-product-line-${key}"]`)
      expect((input.element as HTMLInputElement).value).toBe(initial)
      const [prefix, suffix] = [...input.element.parentElement!.querySelectorAll('span')] as [HTMLElement, HTMLElement]
      expect(prefix.textContent).toBe('+')
      expect(suffix.textContent).toBe(unit)
    }
  })

  it('ranks lines by list order and moves the selected line up or down, never below the main line', async () => {
    const wrapper = mount(AppProductLineCard)
    await wrapper.get('[data-testid="app-product-line-add"]').trigger('click')
    await wrapper.get('[data-testid="app-product-line-add"]').trigger('click')
    const codes = () => wrapper.findAll('[data-testid="app-product-line-select"]').map(item => item.text())

    // line-2 is selected and already the highest.
    expect(wrapper.get('[data-testid="app-product-line-rank-up"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="app-product-line-rank-down"]').trigger('click')
    expect(codes().map(text => text.includes('line-2'))).toEqual([false, true, false])
    expect(wrapper.get('[data-testid="app-product-line-rank-number"]').text()).toBe('2')
    // Rank 2 is the lowest a line can go.
    expect(wrapper.get('[data-testid="app-product-line-rank-down"]').attributes('disabled')).toBeDefined()
  })

  it('inherits feature keys from lower lines and validates new keys', async () => {
    const wrapper = mount(AppProductLineCard)
    const draft = () => wrapper.get('[data-testid="app-product-line-feature-input"]')
    const add = async (key: string) => {
      await draft().setValue(key)
      await draft().trigger('keydown', { key: 'Enter' })
    }

    await add('export')
    expect(wrapper.findAll('[data-testid="app-product-line-feature-chip"]').map(chip => chip.text())).toEqual(['export'])
    expect((draft().element as HTMLInputElement).value).toBe('')

    await wrapper.get('[data-testid="app-product-line-add"]').trigger('click')
    expect(wrapper.findAll('[data-testid="app-product-line-feature-inherited"]').map(chip => chip.text())).toEqual(['export'])

    await add('export')
    expect(wrapper.get('[data-testid="app-product-line-feature-hint"]').text()).toBe('已包含该标识')
    await add('Batch')
    expect(wrapper.get('[data-testid="app-product-line-feature-hint"]').text()).toBe('小写字母开头，最多 32 位')
    await add('batch')
    expect(wrapper.find('[data-testid="app-product-line-feature-hint"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-testid="app-product-line-feature-chip"]').map(chip => chip.text())).toEqual(['batch'])

    await wrapper.get('[aria-label="移除 batch"]').trigger('click')
    expect(wrapper.find('[data-testid="app-product-line-feature-chip"]').exists()).toBe(false)
  })
  describe('stored product lines', () => {
    const pro: LineEdition = {
      edition_id: 'ed-pro', code: 'pro', name: '专业版', kind: 'sale',
      device_bonus: 2, session_bonus: 1, rebind_bonus: 1, feat_codes: ['batch'],
      discount_level: 0, discount_rate: 95, upgrade_level: 2, upgrade_rate: 90,
      trial_level: 3, trial_days: 3, beta_min_level: 0
    }
    const stored: LineEditionSet = { base_feat_codes: ['export'], editions: [pro] }

    it('shows the stored lines without echoing them back', async () => {
      const wrapper = mount(AppProductLineCard, { props: { editions: stored, mainDiscountLevel: 0, mainDiscountRate: 90 } })
      await wrapper.vm.$nextTick()

      expect(items(wrapper)).toHaveLength(2)
      expect(wrapper.findAll('[data-testid="app-product-line-feature-chip"]').map(chip => chip.text())).toEqual(['export'])
      expect(value(wrapper, 'app-product-line-discount-rate')).toBe('90')
      expect(wrapper.emitted('update:editions')).toBeUndefined()
      expect(wrapper.emitted('update:mainDiscountLevel')).toBeUndefined()
    })

    it('emits the whole set when a line changes, keeping the stored edition id', async () => {
      const wrapper = mount(AppProductLineCard, { props: { editions: stored, mainDiscountLevel: 3, mainDiscountRate: 95 } })
      await items(wrapper)[1]!.get('[data-testid="app-product-line-select"]').trigger('click')
      await wrapper.get('[data-testid="app-product-line-device-bonus"]').setValue('5')

      const emitted = wrapper.emitted('update:editions')!.slice(-1)[0]![0] as LineEditionSet
      expect(emitted.base_feat_codes).toEqual(['export'])
      expect(emitted.editions).toEqual([{ ...pro, device_bonus: 5 }])
    })

    it('sends the main line discount to its own models', async () => {
      const wrapper = mount(AppProductLineCard, { props: { editions: stored, mainDiscountLevel: 3, mainDiscountRate: 95 } })
      await wrapper.get('[data-testid="app-product-line-discount-rate"]').setValue('88')

      expect(wrapper.emitted('update:mainDiscountRate')!.slice(-1)[0]).toEqual([88])
      expect(wrapper.emitted('update:editions')).toBeUndefined()
    })

    it('rebuilds the list when new values come in, such as after discarding', async () => {
      const wrapper = mount(AppProductLineCard, { props: { editions: stored, mainDiscountLevel: 3, mainDiscountRate: 95 } })
      await wrapper.setProps({ editions: { base_feat_codes: [], editions: [] } })

      expect(items(wrapper)).toHaveLength(1)
      expect(wrapper.find('[data-testid="app-product-line-feature-empty"]').exists()).toBe(true)
    })
  })
})
