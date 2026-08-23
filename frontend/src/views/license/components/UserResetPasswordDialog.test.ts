/******************************************************************************
 *  File: frontend/src/views/license/components/UserResetPasswordDialog.test.ts
 *  Description: Frontend module for UserResetPasswordDialog test, with helpers and types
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
import UserResetPasswordDialog from './UserResetPasswordDialog.vue'
import UserIdentity from '@/components/UserIdentity.vue'
import type { LicenseUser } from '@/types'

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

const targetUser: LicenseUser = {
  id: 'user-1',
  app_id: 'app-1',
  username: 'alpha',
  email: 'alpha@example.com',
  status: 'active',
  vip_level: 0,
  balance_time: 0,
  balance_points: 0,
  device_id: '',
  unbind_quota: 0,
  unbind_count_today: 0,
  login_count: 0,
  login_fail_count: 0,
  trial_used: false,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z'
}

function mountResetDialog(overrides: Partial<InstanceType<typeof UserResetPasswordDialog>['$props']> = {}) {
  return mount(UserResetPasswordDialog, {
    props: {
      open: true,
      resultOpen: false,
      targetUser,
      mode: 'direct',
      newPassword: '',
      isResetting: false,
      result: null,
      ...overrides
    }
  })
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function lastExactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const buttons = wrapper.findAll('button').filter(item => item.text().trim() === text)
  const button = buttons[buttons.length - 1]
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

describe('UserResetPasswordDialog', () => {
  it('emits direct reset form and action events', async () => {
    const wrapper = mountResetDialog()

    expect(wrapper.text()).toContain('重置密码')
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('直接重置')
    expect(wrapper.text()).toContain('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(wrapper.find('#license-user-reset-password').exists()).toBe(true)
    expect(wrapper.find('label[for="license-user-reset-password"]').exists()).toBe(true)

    const passwordInput = wrapper.get('[data-testid="license-user-reset-password"]')
    expect(passwordInput.attributes('placeholder')).not.toBe('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    await passwordInput.setValue('NewPass123')
    await wrapper.get('button[aria-label="生成随机密码"]').trigger('click')
    await exactButtonByText(wrapper, '生成重置码').trigger('click')
    await exactButtonByText(wrapper, '取消').trigger('click')
    await exactButtonByText(wrapper, '确认重置').trigger('click')

    expect(wrapper.emitted('update:newPassword')?.[0]).toEqual(['NewPass123'])
    expect(wrapper.emitted('generate-password')).toHaveLength(1)
    expect(wrapper.emitted('update:mode')?.[0]).toEqual(['code'])
    expect(wrapper.emitted('update:open')?.[0]).toEqual([false])
    expect(wrapper.emitted('direct-reset')).toHaveLength(1)
  })

  it('emits reset-code action and disables processing button', async () => {
    const wrapper = mountResetDialog({ mode: 'code', isResetting: true })

    expect(wrapper.text()).toContain('重置码说明')
    expect(wrapper.text()).toContain('默认 24 小时内有效')
    expect(wrapper.get('[data-testid="user-reset-workspace"]').classes()).toContain('md:grid-cols-1')
    expect(wrapper.get('[data-testid="user-reset-workspace"]').classes()).toContain('md:border-t-0')
    expect(wrapper.get('[data-testid="user-reset-workspace"]').classes()).toContain('md:pt-0')
    expect(wrapper.get('[data-testid="user-reset-mode-options"]').classes()).toContain('md:grid-cols-2')
    expect(wrapper.get('[data-testid="user-reset-code-guide"]').classes()).toEqual(expect.arrayContaining([
      'md:border-t', 'md:bg-transparent', 'md:dark:bg-transparent'
    ]))
    expect(wrapper.get('[data-testid="user-reset-code-details"]').classes()).toContain('md:grid-cols-3')
    expect(wrapper.get('[data-testid="user-reset-target-section"]').classes()).toContain('md:hidden')
    expect(wrapper.get('[data-testid="user-reset-header"]').classes()).toContain('md:flex-row')
    expect(wrapper.get('[data-testid="user-reset-desktop-target"]').classes()).toEqual(expect.arrayContaining([
      'md:flex', 'md:items-center', 'md:ml-6'
    ]))
    expect(wrapper.get('[data-testid="user-reset-desktop-target"]').text()).not.toContain('目标用户')
    expect(wrapper.findComponent(UserIdentity).props('seed')).toBe(targetUser.id)

    const button = lastExactButtonByText(wrapper, '生成重置码')
    expect(button.attributes('disabled')).toBeDefined()
  })

  it('renders reset result and emits copy close events', async () => {
    const wrapper = mountResetDialog({
      open: false,
      resultOpen: true,
      result: { type: 'code', value: 'RESET-123456' }
    })

    expect(wrapper.text()).toContain('重置码已生成')
    expect(wrapper.text()).toContain('RESET-123456')

    await exactButtonByText(wrapper, '复制').trigger('click')
    await exactButtonByText(wrapper, '我已保存，关闭').trigger('click')

    expect(wrapper.emitted('copy-result')).toHaveLength(1)
    expect(wrapper.emitted('close-result')).toHaveLength(1)
  })

  it('uses compact mobile reset sections', () => {
    const wrapper = mountResetDialog({ mode: 'code' })

    expect(wrapper.get('[data-testid="user-reset-target-section"]').classes()).toEqual(expect.arrayContaining([
      'max-sm:border-0',
      'max-sm:bg-transparent'
    ]))
    expect(wrapper.get('[data-testid="user-reset-mode-options"]').classes()).toEqual(expect.arrayContaining([
      'max-sm:grid',
      'max-sm:grid-cols-2'
    ]))
    expect(wrapper.get('[data-testid="user-reset-code-guide"]').classes()).toEqual(expect.arrayContaining([
      'max-sm:bg-transparent',
      'max-sm:dark:bg-transparent'
    ]))
  })
})
