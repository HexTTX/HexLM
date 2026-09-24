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
      shopLinkText: 'http://localhost:5173/shop/demo-app-key',
      shopLinkEncrypted: false,
      shopAliasSaving: false,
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
      'grid-cols-4',
      'sm:flex'
    ]))

    for (const label of ['编辑链接', '重置链接', '复制链接', '打开链接']) {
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

    expect(wrapper.get('[data-testid="market-config-grid"]').classes()).toContain('sm:grid-cols-2')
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

  it('pairs promotions with the seller contact on the left and refunds with the refund window on the right', () => {
    const wrapper = mountExtensionCard({ allowRefundEnabled: true })
    const row = wrapper.get('[data-testid="market-config-grid"]')
    const [left, right] = row.element.children as unknown as [HTMLElement, HTMLElement]

    expect(row.classes()).toEqual(expect.arrayContaining(['grid', 'sm:grid-cols-2']))
    expect(left.getAttribute('data-testid')).toBe('market-promotion-group')
    expect(left.querySelector('[data-testid="market-promotion-control"]')).not.toBeNull()
    expect(left.querySelector('[data-testid="market-service-contact"]')).not.toBeNull()
    expect(right.getAttribute('data-testid')).toBe('market-refund-group')
    expect(right.querySelector('[data-testid="market-refund-control"]')).not.toBeNull()
    expect(right.querySelector('[data-testid="market-refund-window"]')).not.toBeNull()
    // No quick-pick dropdown next to the hours box.
    expect(right.querySelector('[data-testid="market-refund-preset"]')).toBeNull()

    const contact = wrapper.get('[data-testid="market-service-contact"]')
    expect(contact.attributes('aria-label')).toBe('客服联系')
    expect(contact.element.parentElement!.querySelector('span')!.textContent).toBe('客服')

    const refund = wrapper.get('[data-testid="market-refund-window"]')
    expect((refund.element as HTMLInputElement).value).toBe('24')
    const [prefix, suffix] = [...refund.element.parentElement!.querySelectorAll('span')] as [HTMLElement, HTMLElement]
    expect(prefix.textContent).toBe('时限')
    expect(suffix.textContent).toBe('小时')

    // Purchase notes stay on their own full-width row below.
    expect(wrapper.get('label[for="market-purchase-notes"]').text()).toBe('购买须知')
    expect(wrapper.get('[data-testid="market-purchase-notes"]').attributes('maxlength')).toBe('200')
  })

  it('locks the refund window while refunds are off, and everything while the store is off', () => {
    const noRefund = mountExtensionCard({ allowRefundEnabled: false })
    expect(noRefund.get('[data-testid="market-refund-window"]').attributes('disabled')).toBeDefined()
    expect(noRefund.get('[data-testid="market-service-contact"]').attributes('disabled')).toBeUndefined()

    const storeOff = mountExtensionCard({ marketEnabled: false, allowRefundEnabled: true })
    expect(storeOff.get('[data-testid="market-store-details"]').classes()).toContain('opacity-50')
    for (const id of ['market-service-contact', 'market-refund-window', 'market-purchase-notes']) {
      expect(storeOff.get(`[data-testid="${id}"]`).attributes('disabled')).toBeDefined()
    }
  })
})
