/******************************************************************************
 *  File: frontend/src/views/apps/components/AppExtensionFeaturesCard.test.ts
 *  Description: Frontend module for AppExtensionFeaturesCard test, with helpers and types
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

import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import AppExtensionFeaturesCard from './AppExtensionFeaturesCard.vue'

function mountExtensionCard(overrides: Partial<InstanceType<typeof AppExtensionFeaturesCard>['$props']> = {}) {
  return mount(AppExtensionFeaturesCard, {
    props: {
      marketEnabled: true,
      shopUrl: 'https://store.example.com/store/st7xKp2mQ9wR4tYb8N',
      promotionEnabled: true,
      allowRefundEnabled: false,
      cloudEnabled: true,
      agentEnabled: true,
      marketAnimation: 'none',
      promotionAnimation: 'none',
      allowRefundAnimation: 'none',
      cloudAnimation: 'none',
      agentAnimation: 'none',
      ...overrides
    }
  })
}

function titleButton(wrapper: ReturnType<typeof mount>, title: string) {
  const button = wrapper.findAll('button')
    .find(item => item.attributes('aria-label') === title || item.attributes('title') === title)
  if (!button) throw new Error(`Button not found: ${title}`)
  return button
}

describe('AppExtensionFeaturesCard', () => {
  it('keeps shop link controls usable in phone portrait layout', () => {
    const wrapper = mountExtensionCard()

    expect(wrapper.get('[data-testid="shop-link-row"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'sm:flex-row',
      'items-stretch',
      'sm:items-center'
    ]))
    expect(wrapper.get('[data-testid="shop-link-actions"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-3',
      'sm:flex'
    ]))

    for (const label of ['复制链接', '打开链接', '管理专属链接']) {
      expect(titleButton(wrapper, label).classes()).toEqual(expect.arrayContaining([
        'w-full',
        'sm:w-auto'
      ]))
    }

    for (const text of ['优惠活动', '允许退款']) {
      const label = wrapper.findAll('span').find(item => item.text().trim() === text)
      if (!label) throw new Error(`Label not found: ${text}`)
      expect(label.classes()).toEqual(expect.arrayContaining([
        'whitespace-nowrap',
        'text-xs',
        'sm:text-sm'
      ]))
    }

    expect(wrapper.get('[data-testid="market-config-grid"]').classes()).toContain('sm:grid-cols-3')
    // Stock alert and auto delivery are gone: cards are minted per order and fulfilment is always automatic.
    expect(wrapper.find('[data-testid="market-stock-alert-control"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="market-auto-deliver-control"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('库存预警')
    expect(wrapper.text()).not.toContain('自动发卡')

    for (const selector of ['[data-testid="market-promotion-control"]', '[data-testid="market-refund-control"]']) {
      const control = wrapper.get(selector)
      expect(control.classes()).toEqual(expect.arrayContaining([
        'flex',
        'h-9',
        'items-center',
        'justify-center'
      ]))
    }

    for (const selector of ['[data-testid="market-promotion-placeholder"]', '[data-testid="market-refund-placeholder"]', '[data-testid="market-auto-deliver-placeholder"]']) {
      expect(wrapper.find(selector).exists()).toBe(false)
    }
  })

  it('shows the owner link read-only with copy, open and a way to the links page', async () => {
    const wrapper = mountExtensionCard({ marketEnabled: false })
    const url = wrapper.get('[data-testid="shop-link-url"]')

    // The middle gives way first; the whole address is still the text, and the hover shows it.
    expect(url.text()).toBe('https://store.example.com/store/st7xKp2mQ9wR4tYb8N')
    expect(url.get('[data-testid="middle-ellipsis-head"]').classes()).toContain('truncate')
    expect(wrapper.text()).toContain('商城链接')
    expect(wrapper.text()).not.toContain('销售链接')
    expect(wrapper.find('input[aria-label="销售链接短码"]').exists()).toBe(false)

    // A closed store keeps its links: buyers see that it is closed.
    for (const id of ['shop-link-copy', 'shop-link-open', 'shop-link-manage']) {
      expect(wrapper.get(`[data-testid="${id}"]`).attributes('disabled')).toBeUndefined()
    }
    await wrapper.get('[data-testid="shop-link-copy"]').trigger('click')
    await wrapper.get('[data-testid="shop-link-open"]').trigger('click')
    await wrapper.get('[data-testid="shop-link-manage"]').trigger('click')
    expect(wrapper.emitted('copy-shop-url')).toHaveLength(1)
    expect(wrapper.emitted('open-shop')).toHaveLength(1)
    expect(wrapper.emitted('manage-links')).toHaveLength(1)

    const missing = mountExtensionCard({ shopUrl: '' })
    expect(missing.get('[data-testid="shop-link-url"]').text()).toBe('链接读不到，请刷新页面')
    expect(missing.get('[data-testid="shop-link-copy"]').attributes('disabled')).toBeDefined()
  })
  it('lays out promotions, refunds and the refund window as one row of three', () => {
    const wrapper = mountExtensionCard({ allowRefundEnabled: true })
    const row = wrapper.get('[data-testid="market-config-grid"]')
    const cells = [...row.element.children] as HTMLElement[]

    expect(row.classes()).toEqual(expect.arrayContaining(['grid', 'sm:grid-cols-3']))
    expect(cells).toHaveLength(3)
    expect(cells[0]!.getAttribute('data-testid')).toBe('market-promotion-control')
    expect(cells[1]!.getAttribute('data-testid')).toBe('market-refund-control')
    expect(cells[2]!.querySelector('[data-testid="market-refund-window"]')).not.toBeNull()
    // No quick-pick dropdown next to the hours box.
    expect(wrapper.find('[data-testid="market-refund-preset"]').exists()).toBe(false)

    const refund = wrapper.get('[data-testid="market-refund-window"]')
    expect((refund.element as HTMLInputElement).value).toBe('24')
    const [prefix, suffix] = [...refund.element.parentElement!.querySelectorAll('span')] as [HTMLElement, HTMLElement]
    expect(prefix.textContent).toBe('时限')
    expect(suffix.textContent).toBe('小时')

    // Seller contact and purchase notes are gone.
    expect(wrapper.find('[data-testid="market-service-contact"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="market-purchase-notes"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('购买须知')
  })

  it('draws promotions and refunds as the same toggle tiles as the sign-up switch, icons kept', async () => {
    const wrapper = mountExtensionCard({ promotionEnabled: true, allowRefundEnabled: false })
    const promo = wrapper.get('[data-testid="market-promotion-control"]')
    const refund = wrapper.get('[data-testid="market-refund-control"]')

    for (const tile of [promo, refund]) {
      expect(tile.element.tagName).toBe('BUTTON')
      // The shared tile look: a 1px border and 12px bold text, like the selected segment of SegmentedSlider.
      expect(tile.classes()).toEqual(expect.arrayContaining(['h-9', 'w-full', 'border', 'text-xs', 'font-bold']))
      expect(tile.classes()).not.toContain('border-2')
      expect(tile.find('svg').exists()).toBe(true)
    }
    expect(promo.attributes('aria-pressed')).toBe('true')
    expect(promo.classes()).toEqual(expect.arrayContaining(['border-primary', 'text-primary']))
    expect(refund.attributes('aria-pressed')).toBe('false')
    expect(refund.classes()).toContain('text-muted-foreground')

    await refund.trigger('click')
    expect(wrapper.emitted('toggle-refund')).toEqual([[true]])

    const storeOff = mountExtensionCard({ marketEnabled: false })
    expect(storeOff.get('[data-testid="market-promotion-control"]').attributes('disabled')).toBeDefined()
    expect(storeOff.get('[data-testid="market-refund-control"]').attributes('disabled')).toBeDefined()
  })

  it('locks the refund window while refunds or the store are off', () => {
    const noRefund = mountExtensionCard({ allowRefundEnabled: false })
    expect(noRefund.get('[data-testid="market-refund-window"]').attributes('disabled')).toBeDefined()

    const storeOff = mountExtensionCard({ marketEnabled: false, allowRefundEnabled: true })
    expect(storeOff.get('[data-testid="market-refund-window"]').attributes('disabled')).toBeDefined()
  })
})
