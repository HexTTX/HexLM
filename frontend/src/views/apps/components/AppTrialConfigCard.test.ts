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

import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import AppTrialConfigCard from './AppTrialConfigCard.vue'

function mountTrialCard(overrides: Partial<InstanceType<typeof AppTrialConfigCard>['$props']> = {}) {
  return mount(AppTrialConfigCard, {
    props: {
      allowTrial: true,
      trialTime: 60,
      trialPoints: 10,
      trialCardType: 'none',
      cardTypeOptions: [
        { value: 'none', label: '不赠送卡密' },
        { value: 'trial_1d', label: '体验卡 (1天)' }
      ],
      trialLimit: 1,
      trialLimitEnabled: true,
      trialLimitDisabled: false,
      allowTrialAnimation: 'none',
      trialLimitAnimation: 'none',
      ...overrides
    }
  })
}

describe('AppTrialConfigCard', () => {
  it('keeps trial controls readable in phone portrait layout', () => {
    const wrapper = mountTrialCard()

    expect(wrapper.get('[data-testid="trial-card-type-select"]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'min-w-0'
    ]))
    expect(wrapper.get('[data-testid="trial-limit-toggle-label"]').classes()).toEqual(expect.arrayContaining([
      'whitespace-nowrap',
      'text-xs',
      'sm:text-sm'
    ]))
  })

  it('associates trial numeric fields with visible labels', () => {
    const wrapper = mountTrialCard()

    for (const id of ['trial-time', 'trial-points', 'trial-limit']) {
      expect(wrapper.get(`#${id}`).attributes('id')).toBe(id)
      expect(wrapper.get(`label[for="${id}"]`).attributes('for')).toBe(id)
    }
  })
})
