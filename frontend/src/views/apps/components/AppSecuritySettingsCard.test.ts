/******************************************************************************
 *  File: frontend/src/views/apps/components/AppSecuritySettingsCard.test.ts
 *  Description: Frontend module for AppSecuritySettingsCard test, with helpers and types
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
import AppSecuritySettingsCard from './AppSecuritySettingsCard.vue'

function mountSecurityCard(overrides: Partial<InstanceType<typeof AppSecuritySettingsCard>['$props']> = {}) {
  return mount(AppSecuritySettingsCard, {
    props: {
      unbindDisabled: false,
      defaultUnbindQuota: 3,
      unbindCostTime: 60,
      unbindCost: 30,
      maxUnbindsDaily: 3,
      authMethodOptions: [
        { value: 'email', label: '邮箱验证' },
        { value: 'sms', label: '短信验证' },
        { value: 'question', label: '密保问题' },
        { value: 'device', label: '设备验证' },
        { value: 'card', label: '卡密验证' },
        { value: 'manual', label: '人工客服' }
      ],
      authMethods: ['device', 'card', 'manual'],
      authMethodWarning: '',
      authMethodAnimation: '',
      resetFailLockMinutes: 30,
      resetFailMaxAttempts: 5,
      resetDailyLimit: 3,
      resetCodeCooldown: 60,
      resetCodeDailyLimit: 5,
      resetLimitCycleDays: 1,
      hasCodeBasedAuth: false,
      codeAuthAnimation: 'none',
      ...overrides
    }
  })
}

describe('AppSecuritySettingsCard', () => {
  it('fills odd security setting rows in phone portrait layout', () => {
    const wrapper = mountSecurityCard()

    expect(wrapper.get('[data-testid="security-reset-policy-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'md:grid-cols-3'
    ]))
    expect(wrapper.get('[data-testid="security-reset-daily-limit"]').classes()).toEqual(expect.arrayContaining([
      'col-span-2',
      'md:col-span-1'
    ]))

    expect(wrapper.get('[data-testid="security-code-policy-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'md:grid-cols-3'
    ]))
    expect(wrapper.get('[data-testid="security-reset-cycle-days"]').classes()).toEqual(expect.arrayContaining([
      'col-span-2',
      'md:col-span-1'
    ]))
  })

  it('associates security numeric fields with visible labels', () => {
    const wrapper = mountSecurityCard()
    const ids = [
      'security-default-unbind-quota',
      'security-unbind-cost-time',
      'security-unbind-cost',
      'security-max-unbinds-daily',
      'security-reset-fail-lock',
      'security-reset-max-attempts',
      'security-reset-daily-limit',
      'security-reset-code-cooldown',
      'security-reset-code-daily-limit',
      'security-reset-cycle-days'
    ]

    for (const id of ids) {
      expect(wrapper.get(`#${id}`).attributes('id')).toBe(id)
      expect(wrapper.get(`label[for="${id}"]`).attributes('for')).toBe(id)
    }
  })
})
