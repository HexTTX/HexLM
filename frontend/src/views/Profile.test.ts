/******************************************************************************
 *  File: frontend/src/views/Profile.test.ts
 *  Description: Frontend module for Profile test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import Profile from './Profile.vue'
import { authApi } from '@/lib/axios'
import { useUserStore } from '@/stores/user'

const toast = {
  success: vi.fn(),
  error: vi.fn()
}

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/tabs', () => ({
  Tabs: {
    template: '<div><slot /></div>'
  },
  TabsList: {
    template: '<div><slot /></div>'
  },
  TabsTrigger: {
    template: '<button type="button"><slot /></button>'
  },
  TabsContent: {
    template: '<div><slot /></div>'
  }
}))

vi.mock('@/components/ui/tooltip', () => ({
  Tooltip: {
    template: '<div><slot /></div>'
  },
  TooltipContent: {
    template: '<div data-testid="tooltip-content"><slot /></div>'
  },
  TooltipProvider: {
    template: '<div><slot /></div>'
  },
  TooltipTrigger: {
    template: '<div><slot /></div>'
  }
}))

vi.mock('@/lib/axios', () => ({
  authApi: {
    get: vi.fn(),
    put: vi.fn()
  }
}))

const mockedAuthGet = vi.mocked(authApi.get)
const mockedAuthPut = vi.mocked(authApi.put)
let reloadSpy: ReturnType<typeof vi.fn>

async function mountProfile() {
  const wrapper = mount(Profile)
  await flushPromises()
  return wrapper
}

function input(wrapper: ReturnType<typeof mount>, selector: string) {
  return wrapper.get<HTMLInputElement>(selector)
}

function value(wrapper: ReturnType<typeof mount>, selector: string) {
  return input(wrapper, selector).element.value
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

describe('Profile', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    vi.clearAllMocks()
    vi.useFakeTimers()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    reloadSpy = vi.fn()
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...window.location, reload: reloadSpy }
    })
    mockedAuthGet.mockResolvedValue({
      data: {
        username: 'admin',
        email: 'admin@example.com'
      }
    })
  })

  afterEach(() => {
    vi.runOnlyPendingTimers()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('loads profile and fills account form', async () => {
    const wrapper = await mountProfile()

    expect(wrapper.text()).toContain('个人资料')
    expect(wrapper.text()).toContain('管理您的账号设置和偏好。')
    expect(wrapper.text()).toContain('基本信息')
    expect(wrapper.text()).toContain('安全设置')
    expect(wrapper.text()).toContain('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(value(wrapper, '#username')).toBe('admin')
    expect(value(wrapper, '#email')).toBe('admin@example.com')
    expect(mockedAuthGet).toHaveBeenCalledWith('/auth/me', { timeout: 5000 })
    expect(wrapper.get('[data-testid="profile-account-section"]').classes()).toEqual(expect.arrayContaining(['sm:border-0', 'sm:shadow-none']))
    expect(wrapper.get('[data-testid="profile-account-fields"]').classes()).toEqual(expect.arrayContaining(['sm:grid', 'sm:grid-cols-2']))
    expect(wrapper.get('[data-testid="profile-account-footer"]').classes()).toEqual(expect.arrayContaining(['sm:border-t', 'sm:pt-3']))
    expect(wrapper.get('[data-testid="profile-password-fields"]').classes()).toEqual(expect.arrayContaining(['sm:grid', 'sm:grid-cols-2']))
    expect(wrapper.get('[data-testid="profile-password-footer"]').classes()).toContain('sm:border-t')
    expect(wrapper.get('[data-testid="profile-new-password-field"]').classes()).toContain('sm:grid-rows-[1.25rem_2.25rem]')
    expect(wrapper.get('[data-testid="profile-confirm-password-field"]').classes()).toContain('sm:grid-rows-[1.25rem_2.25rem]')
  })

  it('synchronizes the fetched profile into the current user session', async () => {
    const userStore = useUserStore()
    userStore.setLogin('token', { username: 'admin', role: 'admin' })

    await mountProfile()

    expect(userStore.user?.username).toBe('admin')
    expect(userStore.user?.email).toBe('admin@example.com')
  })

  it('hides secondary profile guidance on mobile without changing desktop content', async () => {
    const wrapper = await mountProfile()

    expect(wrapper.get('[data-testid="profile-summary"]').classes()).toContain('max-sm:hidden')
    expect(wrapper.get('[data-testid="profile-password-policy"]').attributes('aria-label')).toBe('查看密码规则')
    expect(wrapper.get('[data-testid="profile-password-policy"]').classes()).toContain('shrink-0')
    expect(wrapper.get('[data-testid="tooltip-content"]').text()).toContain('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
  })

  it('validates username and email before saving profile', async () => {
    const wrapper = await mountProfile()

    await input(wrapper, '#username').setValue('ab')
    await buttonByText(wrapper, '保存更改').trigger('click')

    expect(wrapper.text()).toContain('用户名长度不能少于3位')
    expect(mockedAuthPut).not.toHaveBeenCalled()

    await input(wrapper, '#username').setValue('valid_name')
    await input(wrapper, '#email').setValue('invalid-email')
    await buttonByText(wrapper, '保存更改').trigger('click')

    expect(wrapper.text()).toContain('邮箱格式不正确')
    expect(mockedAuthPut).not.toHaveBeenCalled()
  })

  it('saves profile, updates user store and shows success message', async () => {
    mockedAuthPut.mockResolvedValueOnce({ data: {} })
    const wrapper = await mountProfile()
    const userStore = useUserStore()
    userStore.setLogin('token', { username: 'admin', role: 'admin', email: 'old@example.com' })
    const updateUserSpy = vi.spyOn(userStore, 'updateUser')

    await input(wrapper, '#username').setValue('  root  ')
    await input(wrapper, '#email').setValue('root@example.com')
    await buttonByText(wrapper, '保存更改').trigger('click')
    await flushPromises()

    expect(mockedAuthPut).toHaveBeenCalledWith('/auth/me', {
      username: 'root',
      email: 'root@example.com'
    }, { timeout: 5000 })
    expect(updateUserSpy).toHaveBeenCalledWith({
      username: 'root',
      email: 'root@example.com'
    })
    expect(value(wrapper, '#username')).toBe('root')
    expect(wrapper.text()).toContain('基本信息更新成功')
    expect(toast.success).toHaveBeenCalledWith('基本信息更新成功')
  })

  it('shows backend error when saving profile fails', async () => {
    mockedAuthPut.mockRejectedValueOnce({ response: { data: { message: '用户名已存在' } } })
    const wrapper = await mountProfile()

    await input(wrapper, '#username').setValue('root')
    await buttonByText(wrapper, '保存更改').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('用户名已存在')
    expect(toast.error).toHaveBeenCalledWith('用户名已存在')
  })

  it('validates password confirmation before changing password', async () => {
    const wrapper = await mountProfile()

    await input(wrapper, '#new').setValue('new-password')
    await input(wrapper, '#confirm').setValue('different-password')
    await buttonByText(wrapper, '修改密码').trigger('click')

    expect(wrapper.text()).toContain('两次输入的密码不一致')
    expect(mockedAuthPut).not.toHaveBeenCalled()
  })

  it('validates password policy before changing password', async () => {
    const wrapper = await mountProfile()

    await input(wrapper, '#old').setValue('OldPass123')
    await input(wrapper, '#new').setValue('new-password')
    await input(wrapper, '#confirm').setValue('new-password')
    await buttonByText(wrapper, '修改密码').trigger('click')

    expect(wrapper.text()).toContain('密码需为 8-16 位，且同时包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(mockedAuthPut).not.toHaveBeenCalled()
  })

  it('changes password and logs out after delay', async () => {
    mockedAuthPut.mockResolvedValueOnce({ data: {} })
    const wrapper = await mountProfile()
    const userStore = useUserStore()
    userStore.setLogin('token', { username: 'admin', role: 'admin' })
    const logoutSpy = vi.spyOn(userStore, 'logout')

    await input(wrapper, '#old').setValue('OldPass123')
    await input(wrapper, '#new').setValue('NewPass123')
    await input(wrapper, '#confirm').setValue('NewPass123')
    await buttonByText(wrapper, '修改密码').trigger('click')
    await flushPromises()

    expect(mockedAuthPut).toHaveBeenCalledWith('/auth/me', {
      old_password: 'OldPass123',
      new_password: 'NewPass123'
    }, { timeout: 5000 })
    expect(wrapper.text()).toContain('密码修改成功，请重新登录')
    expect(toast.success).toHaveBeenCalledWith('密码修改成功，请重新登录')

    await vi.advanceTimersByTimeAsync(1500)

    expect(logoutSpy).toHaveBeenCalled()
    expect(reloadSpy).toHaveBeenCalled()
  })

  it('shows backend error and keeps session when password change fails', async () => {
    mockedAuthPut.mockRejectedValueOnce({ response: { data: { message: '当前密码错误' } } })
    const wrapper = await mountProfile()
    const userStore = useUserStore()
    userStore.setLogin('token', { username: 'admin', role: 'admin' })
    const logoutSpy = vi.spyOn(userStore, 'logout')

    await input(wrapper, '#old').setValue('WrongPass123')
    await input(wrapper, '#new').setValue('NewPass123')
    await input(wrapper, '#confirm').setValue('NewPass123')
    await buttonByText(wrapper, '修改密码').trigger('click')
    await flushPromises()

    expect(mockedAuthPut).toHaveBeenCalledWith('/auth/me', {
      old_password: 'WrongPass123',
      new_password: 'NewPass123'
    }, { timeout: 5000 })
    expect(wrapper.text()).toContain('当前密码错误')
    expect(toast.error).toHaveBeenCalledWith('当前密码错误')
    expect(value(wrapper, '#old')).toBe('WrongPass123')
    expect(value(wrapper, '#new')).toBe('NewPass123')

    await vi.advanceTimersByTimeAsync(1500)

    expect(logoutSpy).not.toHaveBeenCalled()
    expect(reloadSpy).not.toHaveBeenCalled()
  })
})
