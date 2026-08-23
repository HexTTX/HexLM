/******************************************************************************
 *  File: frontend/src/views/license/components/UserBalanceAdjustDialog.test.ts
 *  Description: Frontend module for UserBalanceAdjustDialog test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import UserBalanceAdjustDialog from './UserBalanceAdjustDialog.vue'

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    name: 'Dialog',
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open"><slot /></div>'
  },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

function mountBalanceDialog(overrides: Partial<InstanceType<typeof UserBalanceAdjustDialog>['$props']> = {}) {
  return mount(UserBalanceAdjustDialog, {
    props: {
      open: true,
      mode: 'deduct',
      balanceType: 'time',
      amount: 0,
      selectedCount: 3,
      isProcessing: false,
      ...overrides
    }
  })
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

describe('UserBalanceAdjustDialog', () => {
  it('emits deduct dialog type amount cancel and confirm events', async () => {
    const wrapper = mountBalanceDialog()

    expect(wrapper.text()).toContain('扣除时长')
    expect(wrapper.text()).toContain('将对 3 个用户执行扣除操作')
    expect(wrapper.text()).toContain('扣除后用户剩余时长将减少')
    expect(wrapper.find('#license-user-balance-adjust-amount').exists()).toBe(true)
    expect(wrapper.find('label[for="license-user-balance-adjust-amount"]').exists()).toBe(true)

    await exactButtonByText(wrapper, '点数').trigger('click')
    await wrapper.get('input[placeholder="请输入扣除数量"]').setValue('12')

    expect(wrapper.emitted('update:balanceType')?.[0]).toEqual(['points'])
    expect(wrapper.emitted('update:amount')?.[0]).toEqual([12])

    await wrapper.setProps({ amount: 12 })
    await exactButtonByText(wrapper, '取消').trigger('click')
    await exactButtonByText(wrapper, '确认扣除').trigger('click')

    expect(wrapper.emitted('update:open')?.[0]).toEqual([false])
    expect(wrapper.emitted('confirm')).toHaveLength(1)
  })

  it('renders add mode and disables confirm while processing', () => {
    const wrapper = mountBalanceDialog({
      mode: 'add',
      balanceType: 'points',
      amount: 5,
      selectedCount: 2,
      isProcessing: true
    })

    expect(wrapper.text()).toContain('增加点数')
    expect(wrapper.text()).toContain('将对 2 个用户执行增加操作')
    expect(wrapper.text()).toContain('增加后用户剩余点数将增加对应数值')
    expect(wrapper.get<HTMLInputElement>('input[placeholder="请输入增加数量"]').element.value).toBe('5')
    expect(exactButtonByText(wrapper, '确认增加').attributes('disabled')).toBeDefined()
  })

  it('disables confirm when amount is not positive', () => {
    const wrapper = mountBalanceDialog({ amount: 0 })

    expect(exactButtonByText(wrapper, '确认扣除').attributes('disabled')).toBeDefined()
  })

  it('uses compact desktop rows for balance adjustments', () => {
    const wrapper = mountBalanceDialog()

    expect(wrapper.get('[data-testid="user-balance-adjust-top-row"]').classes()).toContain('sm:grid-cols-[minmax(0,1fr)_190px]')
    expect(wrapper.get('[data-testid="user-balance-adjust-action-row"]').classes()).toContain('sm:flex-row')
    expect(wrapper.get('[data-testid="user-balance-adjust-actions"]').classes()).toEqual(expect.arrayContaining(['sm:ml-auto', 'sm:shrink-0']))
    expect(wrapper.get('[data-testid="user-balance-adjust-section"]').classes()).toEqual(expect.arrayContaining([
      'sm:rounded-none',
      'sm:border-0',
      'sm:bg-transparent'
    ]))
    expect(wrapper.get('[data-testid="user-balance-adjust-desktop-heading"]').classes()).toContain('sm:block')
    expect(wrapper.get('[data-testid="user-balance-adjust-mobile-badge"]').classes()).toContain('sm:hidden')
  })
})
