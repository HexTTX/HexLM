/******************************************************************************
 *  File: frontend/src/views/license/components/UserCreateDialog.test.ts
 *  Description: Frontend module for UserCreateDialog test, with helpers and types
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
import UserCreateDialog from './UserCreateDialog.vue'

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

function mountCreateDialog(overrides: Partial<InstanceType<typeof UserCreateDialog>['$props']> = {}) {
  return mount(UserCreateDialog, {
    props: {
      createOpen: true,
      resultOpen: false,
      username: '',
      password: '',
      email: '',
      vipLevel: 0,
      balanceTime: 0,
      balancePoints: 0,
      isCreating: false,
      createdUsername: '',
      createdPassword: null,
      ...overrides
    }
  })
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

describe('UserCreateDialog', () => {
  it('emits create form updates and create actions', async () => {
    const wrapper = mountCreateDialog()
    const inputs = wrapper.findAll('input')

    expect(wrapper.text()).toContain('新建用户')
    expect(wrapper.text()).toContain('账户信息')
    expect(wrapper.text()).toContain('初始权益')
    expect(wrapper.text()).toContain('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')

    for (const id of [
      'license-user-create-username',
      'license-user-create-email',
      'license-user-create-password',
      'license-user-create-vip-level',
      'license-user-create-balance-time',
      'license-user-create-balance-points'
    ]) {
      expect(wrapper.find(`#${id}`).exists()).toBe(true)
      expect(wrapper.find(`label[for="${id}"]`).exists()).toBe(true)
    }

    await wrapper.get('input[placeholder="3-50位字符"]').setValue('alpha')
    await wrapper.get('input[placeholder="可选"]').setValue('alpha@example.com')
    const passwordInput = wrapper.get('[data-testid="license-user-create-password"]')
    expect(passwordInput.attributes('placeholder')).not.toBe('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    await passwordInput.setValue('Pass123456')
    await inputs[3]!.setValue('2')
    await inputs[4]!.setValue('1440')
    await inputs[5]!.setValue('30')
    await exactButtonByText(wrapper, '').trigger('click')
    await exactButtonByText(wrapper, '取消').trigger('click')
    await exactButtonByText(wrapper, '创建').trigger('click')

    expect(wrapper.emitted('update:username')?.[0]).toEqual(['alpha'])
    expect(wrapper.emitted('update:email')?.[0]).toEqual(['alpha@example.com'])
    expect(wrapper.emitted('update:password')?.[0]).toEqual(['Pass123456'])
    expect(wrapper.emitted('update:vipLevel')?.[0]).toEqual([2])
    expect(wrapper.emitted('update:balanceTime')?.[0]).toEqual([1440])
    expect(wrapper.emitted('update:balancePoints')?.[0]).toEqual([30])
    expect(wrapper.emitted('generate-password')).toHaveLength(1)
    expect(wrapper.emitted('update:createOpen')?.[0]).toEqual([false])
    expect(wrapper.emitted('create-user')).toHaveLength(1)
  })

  it('renders created result and emits copy close events', async () => {
    const wrapper = mountCreateDialog({
      createOpen: false,
      resultOpen: true,
      createdUsername: 'alpha',
      createdPassword: 'GeneratedPass123'
    })

    expect(wrapper.text()).toContain('用户创建成功')
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('GeneratedPass123')

    await exactButtonByText(wrapper, '复制').trigger('click')
    await exactButtonByText(wrapper, '我已保存，关闭').trigger('click')

    expect(wrapper.emitted('copy-created-password')).toHaveLength(1)
    expect(wrapper.emitted('close-created-result')).toHaveLength(1)
  })

  it('disables create button while creating', () => {
    const wrapper = mountCreateDialog({ isCreating: true })

    expect(exactButtonByText(wrapper, '创建').attributes('disabled')).toBeDefined()
  })

  it('uses flat desktop form sections while retaining mobile grouping', () => {
    const wrapper = mountCreateDialog()

    expect(wrapper.get('[data-testid="user-create-account-section"]').classes()).toEqual(expect.arrayContaining([
      'sm:rounded-none',
      'sm:border-0',
      'sm:bg-transparent'
    ]))
    expect(wrapper.get('[data-testid="user-create-benefits-section"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-t',
      'sm:pt-5'
    ]))
    expect(wrapper.get('[data-testid="user-create-desktop-account-heading"]').classes()).toContain('sm:block')
    expect(wrapper.get('[data-testid="user-create-mobile-account-badge"]').classes()).toContain('sm:hidden')
  })
})
