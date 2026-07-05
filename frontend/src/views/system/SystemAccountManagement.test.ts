import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import api from '@/lib/axios'
import SystemAccountManagement from './SystemAccountManagement.vue'

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
  },
}))

const mockedApiGet = vi.mocked(api.get)

describe('SystemAccountManagement', () => {
  beforeEach(() => {
    mockedApiGet.mockRejectedValue(new Error('system accounts api unavailable'))
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.clearAllMocks()
  })

  function getBodyElement(selector: string): HTMLElement {
    const element = document.body.querySelector(selector)
    if (!element) throw new Error(`Unable to find ${selector} in document.body`)
    return element as HTMLElement
  }

  it('renders account governance toolbar and account table', () => {
    const wrapper = mount(SystemAccountManagement)

    wrapper.get('[data-testid="account-management-page"]')
    expect(wrapper.get('[data-testid="account-management-search"]').classes()).toContain('h-8')
    expect(wrapper.get('[data-testid="account-management-search"]').classes()).not.toContain('h-9')
    expect(wrapper.get('[data-testid="account-management-status-filter"]').classes()).toContain('h-8')
    expect(wrapper.get('[data-testid="account-management-status-filter"]').classes()).not.toContain('h-9')
    expect(wrapper.get('[data-testid="account-management-role-filter"]').classes()).toContain('h-8')
    expect(wrapper.get('[data-testid="account-management-role-filter"]').classes()).not.toContain('h-9')
    expect(wrapper.find('[data-testid="account-management-email-filter"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="account-management-create-button"]').classes()).toContain('h-8')
    expect(wrapper.get('[data-testid="account-management-create-button"]').classes()).not.toContain('h-9')
    expect(wrapper.get('[data-testid="account-management-create-button"]').text()).toContain('新建账户')

    expect(wrapper.get('[data-testid="account-management-table"]').text()).toContain('账户')
    expect(wrapper.get('[data-testid="account-row-admin"]').text()).toContain('系统管理员')
    expect(wrapper.get('[data-testid="account-row-auditor"]').text()).toContain('审计员')
    expect(wrapper.get('[data-testid="account-row-ops"]').text()).toContain('只读运维')
    expect(wrapper.get('[data-testid="account-avatar-admin"]').text()).toBe('系')
    expect(wrapper.get('[data-testid="account-row-admin"]').text()).not.toContain('已验证')
    expect(wrapper.get('[data-testid="account-row-auditor"]').text()).not.toContain('待验证')
  })

  it('loads account avatars from the system accounts API', async () => {
    mockedApiGet.mockResolvedValueOnce({
      data: {
        total: 1,
        items: [
          {
            id: 'admin-api',
            username: 'admin',
            display_name: '系统管理员',
            email: 'admin@hexlm.local',
            role: 'super_admin',
            status: 'enabled',
            email_state: 'verified',
            active_sessions: 1,
            created_at: '2026-07-01T10:18:00Z',
            last_login_at: '2026-07-05T01:48:00Z',
            last_changed_at: '2026-07-04T23:16:00Z',
            two_factor_enabled: false,
            password_state: '正常',
            failed_login_count: 0,
            locked_reason: '无',
            avatar: {
              seed: 'admin-api',
              color: '#2563eb',
              initials: 'A',
            },
          },
        ],
      },
    })

    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('system/accounts')
    expect(wrapper.find('[data-testid="account-row-admin"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="account-row-admin-api"]').text()).toContain('系统管理员')
    const avatar = wrapper.get('[data-testid="account-avatar-admin-api"]')
    expect(avatar.text()).toBe('A')
    expect(avatar.attributes('style')).toContain('background-color')
  })

  it('keeps the account list usable when API avatar fields are missing', async () => {
    mockedApiGet.mockResolvedValueOnce({
      data: {
        total: 1,
        items: [
          {
            id: 'no-avatar',
            username: 'no-avatar',
            display_name: '无头像账户',
            email: '',
            role: 'admin',
            status: 'enabled',
            created_at: '2026-07-01T10:18:00Z',
            last_changed_at: '2026-07-04T23:16:00Z',
          },
        ],
      },
    })

    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    expect(wrapper.get('[data-testid="account-row-no-avatar"]').text()).toContain('无头像账户')
    const avatar = wrapper.get('[data-testid="account-avatar-no-avatar"]')
    expect(avatar.text()).toBe('N')
    expect(avatar.attributes('style')).toContain('background-color')
  })

  it('filters accounts by keyword status and role', async () => {
    const wrapper = mount(SystemAccountManagement)

    await wrapper.get('[data-testid="account-management-search"]').setValue('审计')
    expect(wrapper.find('[data-testid="account-row-auditor"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-row-admin"]').exists()).toBe(false)

    await wrapper.get('[data-testid="account-management-search"]').setValue('')
    await wrapper.get('[data-testid="account-management-status-filter"]').setValue('locked')
    expect(wrapper.find('[data-testid="account-row-ops"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-row-admin"]').exists()).toBe(false)

    await wrapper.get('[data-testid="account-management-status-filter"]').setValue('all')
    await wrapper.get('[data-testid="account-management-role-filter"]').setValue('readonly_ops')
    expect(wrapper.find('[data-testid="account-row-ops"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-row-auditor"]').exists()).toBe(false)
  })

  it('opens the create account drawer with first-version fields', async () => {
    const wrapper = mount(SystemAccountManagement)

    await wrapper.get('[data-testid="account-management-create-button"]').trigger('click')

    expect(getBodyElement('[data-testid="account-management-drawer"]').textContent).toContain('新建账户')
    getBodyElement('[data-testid="account-create-username"]')
    getBodyElement('[data-testid="account-create-display-name"]')
    getBodyElement('[data-testid="account-create-email"]')
    getBodyElement('[data-testid="account-create-role"]')
    getBodyElement('[data-testid="account-create-status"]')
    getBodyElement('[data-testid="account-create-force-password-change"]')
    getBodyElement('[data-testid="account-create-note"]')
  })

  it('uses a theme-style account drawer with fixed header content and footer areas', async () => {
    const wrapper = mount(SystemAccountManagement)

    await wrapper.get('[data-testid="account-management-create-button"]').trigger('click')

    expect(wrapper.find('[data-testid="account-management-drawer"]').exists()).toBe(false)
    expect(document.body.querySelector('[data-testid="account-management-drawer"]')).not.toBeNull()
    expect(document.body.querySelector('[data-testid="account-management-drawer-overlay"]')).not.toBeNull()
    expect(document.body.querySelector('[data-testid="account-management-drawer-panel"]')).not.toBeNull()
    expect(getBodyElement('[data-testid="account-management-drawer-panel"]').className).toContain('w-[460px]')
    expect(document.body.querySelector('[data-testid="account-management-drawer-header"]')?.textContent).toContain('新建账户')
    expect(document.body.querySelector('[data-testid="account-management-drawer-content"]')).not.toBeNull()
    expect(document.body.querySelector('[data-testid="account-management-drawer-footer"]')?.textContent).toContain('创建账户')
  })

  it('opens account detail drawer with profile security sessions and audit panels', async () => {
    const wrapper = mount(SystemAccountManagement)

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')

    expect(getBodyElement('[data-testid="account-management-drawer"]').textContent).toContain('账户详情')
    expect(getBodyElement('[data-testid="account-detail-profile"]').textContent).toContain('admin')
    expect((getBodyElement('[data-testid="account-profile-email"]').querySelector('input') as HTMLInputElement).value).toBe('admin@hexlm.local')
    expect(document.body.querySelector('[data-testid="account-detail-tab-permissions"]')).toBeNull()

    const detailTabs = getBodyElement('[data-testid="account-detail-tabs"]')
    expect(detailTabs.className).toContain('grid-cols-4')
    expect(getBodyElement('[data-testid="account-detail-tab-profile"]').className).toContain('w-full')
    expect(getBodyElement('[data-testid="account-detail-tab-profile"]').textContent).toContain('信息')
    expect(getBodyElement('[data-testid="account-detail-tab-security"]').className).toContain('w-full')
    expect(getBodyElement('[data-testid="account-detail-tab-security"]').textContent).toContain('安全')

    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await wrapper.vm.$nextTick()
    expect(getBodyElement('[data-testid="account-detail-security"]').textContent).toContain('二次验证')
    expect(getBodyElement('[data-testid="account-detail-security"]').textContent).toContain('强制下次登录改密')

    getBodyElement('[data-testid="account-detail-tab-sessions"]').click()
    await wrapper.vm.$nextTick()
    expect(getBodyElement('[data-testid="account-detail-sessions"]').textContent).toContain('注销全部会话')

    getBodyElement('[data-testid="account-detail-tab-audit"]').click()
    await wrapper.vm.$nextTick()
    expect(getBodyElement('[data-testid="account-detail-audit"]').textContent).toContain('查看完整操作日志')
  })

  it('shows security status summary as field value rows', async () => {
    const wrapper = mount(SystemAccountManagement)

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await wrapper.vm.$nextTick()

    const summary = getBodyElement('[data-testid="account-security-summary"]')
    expect(summary.className).toContain('space-y-2')

    const primaryRow = getBodyElement('[data-testid="account-security-primary-row"]')
    expect(primaryRow.className).toContain('grid-cols-2')

    const passwordState = getBodyElement('[data-testid="account-security-password-state"]')
    expect(primaryRow.children[0]).toBe(passwordState)
    expect(passwordState.className).toContain('grid-cols-[72px_minmax(0,1fr)]')
    expect(passwordState.children[0]?.textContent).toBe('密码状态')
    expect(passwordState.children[1]?.textContent).toBe('正常')

    const twoFactor = getBodyElement('[data-testid="account-security-two-factor"]')
    expect(primaryRow.children[1]).toBe(twoFactor)
    expect(twoFactor.className).toContain('grid-cols-[72px_minmax(0,1fr)]')
    expect(twoFactor.children[0]?.textContent).toBe('二次验证')
    expect(twoFactor.children[1]?.textContent).toBe('开启')

    const failedLoginCount = getBodyElement('[data-testid="account-security-failed-login-count"]')
    expect(failedLoginCount.className).toContain('grid-cols-[88px_minmax(0,1fr)]')
    expect(failedLoginCount.children[0]?.textContent).toBe('失败登录次数')
    expect(failedLoginCount.children[1]?.textContent).toBe('0')

    const lockedReason = getBodyElement('[data-testid="account-security-locked-reason"]')
    expect(lockedReason.className).toContain('grid-cols-[88px_minmax(0,1fr)]')
    expect(lockedReason.children[0]?.textContent).toBe('锁定状态')
    expect(lockedReason.children[1]?.textContent).toBe('无')
  })

  it('shows disabled two factor status as closed', async () => {
    const wrapper = mount(SystemAccountManagement)

    await wrapper.get('[data-testid="account-row-action-auditor-detail"]').trigger('click')
    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await wrapper.vm.$nextTick()

    expect(getBodyElement('[data-testid="account-security-two-factor"]').children[1]?.textContent).toBe('关闭')
  })

  it('shows username without the redundant email in the profile summary', async () => {
    const wrapper = mount(SystemAccountManagement)

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')

    const summary = getBodyElement('[data-testid="account-profile-summary"]')
    expect(summary.className).toContain('space-y-2')
    expect(getBodyElement('[data-testid="account-profile-summary-username"]').textContent).toContain('用户名')
    expect(getBodyElement('[data-testid="account-profile-summary-username"]').textContent).toContain('admin')
    expect(document.body.querySelector('[data-testid="account-profile-summary-email"]')).toBeNull()
    expect(summary.textContent).not.toContain('admin@hexlm.local')
    expect(document.body.querySelector('[data-testid="account-profile-summary-timeline"]')).toBeNull()
  })

  it('places created and last changed metadata below the note editor', async () => {
    const wrapper = mount(SystemAccountManagement)

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')

    const noteField = getBodyElement('[data-testid="account-profile-note"]')
    const timeline = getBodyElement('[data-testid="account-profile-timeline"]')
    expect(timeline.className).toContain('space-y-2')
    expect(timeline.className).not.toContain('grid-cols-2')
    expect(noteField.compareDocumentPosition(timeline) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(getBodyElement('[data-testid="account-profile-created"]').textContent).toContain('创建时间')
    expect(getBodyElement('[data-testid="account-profile-created"]').textContent).toContain('2026-05-31 10:18')
    expect(getBodyElement('[data-testid="account-profile-last-changed"]').textContent).toContain('最后修改')
    expect(getBodyElement('[data-testid="account-profile-last-changed"]').textContent).toContain('2026-07-04 23:16')
    expect(getBodyElement('[data-testid="account-profile-created"]').compareDocumentPosition(getBodyElement('[data-testid="account-profile-last-changed"]')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('places account status before email settings and replaces email state with role selection', async () => {
    const wrapper = mount(SystemAccountManagement)

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')

    const profile = getBodyElement('[data-testid="account-detail-profile"]')
    expect(profile.textContent).not.toContain('邮箱状态')
    expect(document.body.querySelector('[data-testid="account-profile-email-state"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="account-row-action-admin-permissions"]')).toBeNull()

    const statusField = getBodyElement('[data-testid="account-profile-status"]')
    const emailField = getBodyElement('[data-testid="account-profile-email"]')
    const roleField = getBodyElement('[data-testid="account-profile-role"]')

    expect(statusField.textContent).toContain('账户状态')
    expect(emailField.textContent).toContain('邮箱设置')
    expect(roleField.textContent).toContain('权限角色')
    expect(roleField.querySelector('select')?.getAttribute('value')).toBe('super_admin')
    expect(statusField.compareDocumentPosition(emailField) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(emailField.compareDocumentPosition(roleField) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })
})
