import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import AppBusinessConfigCard from './AppBusinessConfigCard.vue'

function mountCard(props: Partial<InstanceType<typeof AppBusinessConfigCard>['$props']> = {}) {
  return mount(AppBusinessConfigCard, {
    props: {
      name: 'Demo',
      appId: 'Hex-1',
      billingMode: 'time',
      billingModeAnimation: 'none',
      loginModes: ['account', 'card'],
      loginModeWarning: '',
      loginModeAnimation: 'none',
      enterpriseEnabled: false,
      enterpriseAnimation: 'none',
      ...props
    }
  })
}

describe('AppBusinessConfigCard', () => {
  it('splits billing and authorization 35 : 65 from sm and stacks them on phones', () => {
    const grid = mountCard().get('[data-testid="app-business-modes-grid"]')

    expect(grid.classes()).toEqual(expect.arrayContaining(['grid-cols-1', 'sm:grid-cols-[minmax(0,35fr)_minmax(0,65fr)]']))
  })

  it('offers card, account, enterprise and hardware as keyboard-accessible buttons', () => {
    const wrapper = mountCard()

    const labels = wrapper.get('[data-testid="app-business-login-options"]').findAll('button').map(button => button.text())
    expect(labels).toEqual(['账密', '卡密', '企业', '硬件'])
  })

  it('emits login mode toggles and the enterprise flag separately', async () => {
    const wrapper = mountCard()

    await wrapper.get('[data-testid="app-business-login-hardkey"]').trigger('click')
    await wrapper.get('[data-testid="app-business-login-enterprise"]').trigger('click')

    expect(wrapper.emitted('toggle-login-mode')?.[0]).toEqual(['hardkey'])
    expect(wrapper.emitted('toggle-enterprise')?.[0]).toEqual([true])
  })

  it('shows no protocol-transition notices under authorization or risk level', () => {
    const text = mountCard({ loginModes: ['account', 'hardkey'], enterpriseEnabled: true }).text()

    expect(text).not.toContain('新协议上线后生效')
  })

  it('marks selected tiles with the theme color and warnings with the warning token', () => {
    const wrapper = mountCard({ loginModeWarning: 'card' })

    expect(wrapper.get('[data-testid="app-business-login-account"]').classes()).toEqual(expect.arrayContaining(['border-primary', 'text-primary']))
    expect(wrapper.get('[data-testid="app-business-login-card"]').classes()).toEqual(expect.arrayContaining(['border-warning', 'shake-warning']))
  })

  it('uses no hardcoded palette colors or sub-10px text', () => {
    const html = mountCard({ loginModes: ['account', 'hardkey'], enterpriseEnabled: true }).html()

    expect(html).not.toMatch(/(?:text|bg|border)-(?:red|green|blue|sky|indigo|violet|rose|amber|emerald|teal|cyan|orange|yellow)-\d{3}/)
    expect(html).not.toMatch(/text-\[(?:8|9)px\]/)
  })
})
