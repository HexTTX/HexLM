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
      marketStockAlert: 10,
      promotionEnabled: true,
      allowRefundEnabled: false,
      autoDeliverEnabled: true,
      cloudEnabled: true,
      agentEnabled: true,
      marketAnimation: 'none',
      promotionAnimation: 'none',
      allowRefundAnimation: 'none',
      autoDeliverAnimation: 'none',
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

    for (const text of ['优惠活动', '允许退款', '自动发卡']) {
      const label = wrapper.findAll('span').find(item => item.text().trim() === text)
      if (!label) throw new Error(`Label not found: ${text}`)
      expect(label.classes()).toEqual(expect.arrayContaining([
        'whitespace-nowrap',
        'text-xs',
        'sm:text-sm'
      ]))
    }

    expect(wrapper.get('[data-testid="market-config-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'sm:grid-cols-4'
    ]))

    const stockControl = wrapper.get('[data-testid="market-stock-alert-control"]')
    expect(stockControl.classes()).toEqual(expect.arrayContaining([
      'flex',
      'h-9',
      'items-center',
      'justify-between'
    ]))
    expect(wrapper.get('[data-testid="market-stock-alert-label"]').text()).toBe('库存预警')
    expect(wrapper.get('[data-testid="market-stock-alert-input"]').classes()).toEqual(expect.arrayContaining([
      'w-14',
      'sm:w-16',
      'bg-muted/50',
      'text-right'
    ]))
    expect(wrapper.get('[data-testid="market-stock-alert-input"]').attributes('aria-label')).toBe('库存预警')

    for (const selector of ['[data-testid="market-promotion-control"]', '[data-testid="market-refund-control"]', '[data-testid="market-auto-deliver-control"]']) {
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
})
