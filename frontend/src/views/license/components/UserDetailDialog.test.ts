/******************************************************************************
 *  File: frontend/src/views/license/components/UserDetailDialog.test.ts
 *  Description: Frontend module for UserDetailDialog test, with helpers and types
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
import UserDetailDialog from './UserDetailDialog.vue'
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

vi.mock('@/components/ui/select', () => ({
  Select: { props: ['id'], template: '<div :id="id"><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], template: '<button type="button" :data-value="value"><slot /></button>' },
  SelectTrigger: { props: ['id'], template: '<button :id="id" type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const user: LicenseUser = {
  id: 'user-1',
  app_id: 'app-1',
  username: 'alpha',
  email: 'alpha@example.com',
  status: 'active',
  vip_level: 2,
  balance_time: 1440,
  balance_points: 30,
  device_id: 'device-a',
  unbind_quota: 1,
  unbind_count_today: 0,
  login_count: 2,
  login_fail_count: 0,
  trial_used: false,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
  last_login_at: '2026-01-02T03:04:00Z',
  last_login_ip: '127.0.0.1',
  last_login_location: '广西玉林',
  last_login_carrier: '中国电信',
  admin_unbind_count: 1
}

const editForm = {
  email: 'alpha@example.com',
  balance_time: 1440,
  balance_points: 30,
  unbind_quota: 1,
  vip_level: 2
}

function mountDetailDialog(overrides: Partial<InstanceType<typeof UserDetailDialog>['$props']> = {}) {
  return mount(UserDetailDialog, {
    props: {
      open: true,
      user,
      isEditMode: false,
      editForm,
      isSaving: false,
      ...overrides
    }
  })
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

describe('UserDetailDialog', () => {
  it('renders read-only user details and emits close/edit actions', async () => {
    const wrapper = mountDetailDialog()

    expect(wrapper.text()).toContain('用户详情')
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('alpha@example.com')
    expect(wrapper.text()).toContain('高级会员')
    expect(wrapper.text()).toContain('1天')
    expect(wrapper.text()).toContain('device-a')
    expect(wrapper.text()).toContain('广西玉林')
    expect(wrapper.text()).toContain('127.0.0.1 [广西玉林]')
    expect(wrapper.text()).not.toContain('用户概览')
    expect(wrapper.text()).not.toContain('账户权益')
    expect(wrapper.text()).not.toContain('设备与记录')
    expect(wrapper.findComponent(UserIdentity).props('seed')).toBe(user.id)
    expect(wrapper.findComponent(UserIdentity).props('idText')).toBe(user.email)
    expect(wrapper.get('[data-testid="user-detail-scroll-area"]').classes()).toEqual(expect.arrayContaining([
      'min-h-0',
      'max-sm:overflow-y-auto'
    ]))
    expect(wrapper.get('[data-testid="user-detail-device-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'max-sm:gap-y-2'
    ]))
    expect(wrapper.get('[data-testid="user-detail-overview-panel"]').classes()).toContain('p-3')
    expect(wrapper.get('[data-testid="user-detail-device-panel"]').classes()).toContain('p-3')
    expect(wrapper.get('[data-testid="user-detail-device-panel"]').classes()).not.toContain('max-sm:pt-9')
    expect(wrapper.get('[data-testid="user-detail-benefits-grid"]').classes()).toEqual(expect.arrayContaining([
      'max-sm:grid',
      'max-sm:grid-cols-2',
      'max-sm:space-y-0'
    ]))
    expect(wrapper.get('[data-testid="user-detail-benefits-panel"]').classes()).toContain('max-sm:min-h-0')
    for (const field of ['binding-device', 'today-unbind', 'admin-unbind']) {
      expect(wrapper.get(`[data-testid="user-detail-device-${field}"]`).classes()).toEqual(expect.arrayContaining([
        'flex',
        'items-baseline',
        'justify-between'
      ]))
    }
    for (const field of ['created-at', 'last-login']) {
      expect(wrapper.get(`[data-testid="user-detail-device-${field}"]`).classes()).toEqual(expect.arrayContaining([
        'space-y-1',
        'lg:flex',
        'lg:items-baseline',
        'lg:justify-between'
      ]))
    }

    await exactButtonByText(wrapper, '编辑').trigger('click')
    await exactButtonByText(wrapper, '关闭').trigger('click')

    expect(wrapper.emitted('update:isEditMode')?.[0]).toEqual([true])
    expect(wrapper.emitted('update:open')?.[0]).toEqual([false])
  })

  it('prefers current session network metadata over the last login value', () => {
    const wrapper = mountDetailDialog({
      user: {
        ...user,
        current_session_ip: '127.0.0.1',
        current_session_location: '内网地址',
        current_session_carrier: ''
      }
    })

    const network = wrapper.get('[data-testid="user-detail-device-last-login-ip"]')
    expect(network.text()).toContain('127.0.0.1 [内网地址]')
    expect(network.text()).not.toContain('广西玉林')
  })

  it('shows the permanent entitlement instead of a zero time balance', () => {
    const wrapper = mountDetailDialog({ user: { ...user, balance_time: 0, is_permanent: true } })

    expect(wrapper.text()).toContain('永久')
    expect(wrapper.text()).not.toContain('暂无时长')
  })

  it('emits edit-form updates and save action', async () => {
    const wrapper = mountDetailDialog({ isEditMode: true })
    const inputs = wrapper.findAll('input')

    for (const id of [
      'license-user-detail-email',
      'license-user-detail-vip-level',
      'license-user-detail-balance-time',
      'license-user-detail-balance-points',
      'license-user-detail-unbind-quota'
    ]) {
      expect(wrapper.find(`#${id}`).exists()).toBe(true)
      expect(wrapper.find(`label[for="${id}"]`).exists()).toBe(true)
    }
    expect(wrapper.get('#license-user-detail-vip-level-trigger').attributes('aria-labelledby')).toBe('license-user-detail-vip-level-label')

    expect(wrapper.text()).toContain('编辑用户')
    expect(wrapper.text()).toContain('编辑信息')
    expect(wrapper.get('[data-testid="user-detail-edit-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-1',
      'sm:grid-cols-2'
    ]))
    expect(wrapper.get('[data-testid="user-detail-mode-transition"]').classes()).toContain('p-3')
    expect(wrapper.get('[data-testid="user-detail-footer-transition"]').classes()).toContain('flex-row-reverse')
    expect(wrapper.get('[data-testid="user-detail-footer-transition"]').classes()).not.toContain('flex-col-reverse')

    await wrapper.get('input[placeholder="输入邮箱"]').setValue('updated@example.com')
    await inputs[1]!.setValue('2880')
    await inputs[2]!.setValue('50')
    await inputs[3]!.setValue('3')
    await exactButtonByText(wrapper, '取消').trigger('click')
    await exactButtonByText(wrapper, '保存').trigger('click')

    expect(wrapper.emitted('update:editForm')?.[0]).toEqual([{ ...editForm, email: 'updated@example.com' }])
    expect(wrapper.emitted('update:editForm')?.[1]).toEqual([{ ...editForm, balance_time: 2880 }])
    expect(wrapper.emitted('update:editForm')?.[2]).toEqual([{ ...editForm, balance_points: 50 }])
    expect(wrapper.emitted('update:editForm')?.[3]).toEqual([{ ...editForm, unbind_quota: 3 }])
    expect(wrapper.emitted('update:isEditMode')?.[0]).toEqual([false])
    expect(wrapper.emitted('save')).toHaveLength(1)
  })

  it('disables edit actions while saving', () => {
    const wrapper = mountDetailDialog({ isEditMode: true, isSaving: true })

    expect(exactButtonByText(wrapper, '取消').attributes('disabled')).toBeDefined()
    expect(exactButtonByText(wrapper, '保存').attributes('disabled')).toBeDefined()
  })

  it('uses desktop dividers instead of nested detail cards', () => {
    const wrapper = mountDetailDialog()

    expect(wrapper.get('[data-testid="user-detail-overview-panel"]').classes()).toEqual(expect.arrayContaining([
      'sm:rounded-none',
      'sm:border-0',
      'sm:bg-transparent',
      'sm:p-0'
    ]))
    expect(wrapper.get('[data-testid="user-detail-benefits-panel"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-t',
      'sm:pt-5',
      'lg:border-l',
      'lg:pl-6'
    ]))
    expect(wrapper.get('[data-testid="user-detail-device-panel"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-x-0',
      'sm:border-b-0',
      'sm:rounded-none'
    ]))
  })
})
