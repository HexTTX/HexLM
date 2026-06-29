import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import UserListToolbar from './UserListToolbar.vue'

function mountToolbar(overrides: Partial<InstanceType<typeof UserListToolbar>['$props']> = {}) {
  return mount(UserListToolbar, {
    attachTo: document.body,
    props: {
      searchQuery: '',
      statusFilter: 'all',
      isManageMode: false,
      currentAppId: 'app-1',
      userCount: 2,
      total: 10,
      selectedCount: 0,
      isProcessing: false,
      isRefreshing: false,
      ...overrides
    }
  })
}

function headerButtonByText(text: string) {
  const button = Array.from(document.querySelectorAll<HTMLButtonElement>('#page-header-actions button'))
    .find(item => item.textContent?.includes(text))
  if (!button) throw new Error(`Header button not found: ${text}`)
  return button
}

function appHeaderButtonByText(text: string) {
  const button = Array.from(document.querySelectorAll<HTMLButtonElement>('#app-header-actions button'))
    .find(item => item.textContent?.includes(text))
  if (!button) throw new Error(`App header button not found: ${text}`)
  return button
}

function footerButtonByText(text: string) {
  const button = Array.from(document.querySelectorAll<HTMLButtonElement>('#page-footer-actions button'))
    .find(item => item.textContent?.trim() === text)
  if (!button) throw new Error(`Footer button not found: ${text}`)
  return button
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

describe('UserListToolbar', () => {
  beforeEach(() => {
    document.body.innerHTML = '<div id="app-header-actions"></div><div id="page-header-actions"></div><div id="page-footer-actions"></div>'
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('emits search filter and header actions in normal mode', async () => {
    const wrapper = mountToolbar()
    await nextTick()

    await wrapper.get('#user-search').setValue('alpha')
    await buttonByText(wrapper, '封禁').trigger('click')
    headerButtonByText('导出').click()
    headerButtonByText('刷新').click()
    await buttonByText(wrapper, '管理').trigger('click')
    appHeaderButtonByText('授权体系说明').click()

    expect(document.querySelector('#page-footer-actions')?.textContent).toContain('全部')
    expect(document.querySelector('#page-footer-actions')?.textContent).toContain('10')
    expect(wrapper.emitted('update:searchQuery')?.[0]).toEqual(['alpha'])
    expect(wrapper.emitted('update:statusFilter')?.[0]).toEqual(['banned'])
    expect(wrapper.emitted('export-users')).toHaveLength(1)
    expect(wrapper.emitted('refresh-users')).toHaveLength(1)
    expect(wrapper.emitted('enter-manage-mode')).toHaveLength(1)
    expect(wrapper.emitted('show-help')).toHaveLength(1)
  })

  it('disables app-scoped actions when no app is selected', async () => {
    mountToolbar({ currentAppId: null, userCount: 0 })
    await nextTick()

    expect(headerButtonByText('导出').disabled).toBe(true)
    expect(headerButtonByText('刷新').disabled).toBe(true)
    expect((document.querySelector('#user-search') as HTMLInputElement).disabled).toBe(true)
  })

  it('emits manage footer actions with selected users', async () => {
    const wrapper = mountToolbar({
      isManageMode: true,
      selectedCount: 2,
      statusFilter: 'frozen'
    })
    await nextTick()

    footerButtonByText('新建').click()
    footerButtonByText('删除').click()
    footerButtonByText('扣除').click()
    footerButtonByText('增加').click()
    footerButtonByText('正常').click()
    footerButtonByText('过期').click()
    footerButtonByText('解冻').click()
    footerButtonByText('封禁').click()
    footerButtonByText('隐藏').click()
    footerButtonByText('退出').click()

    expect(document.querySelector('#page-footer-actions')?.textContent).toContain('已选 2 人')
    expect(wrapper.emitted('open-create-dialog')).toHaveLength(1)
    expect(wrapper.emitted('open-deduct-dialog')).toHaveLength(1)
    expect(wrapper.emitted('open-add-dialog')).toHaveLength(1)
    expect(wrapper.emitted('exit-manage-mode')).toHaveLength(1)
    expect(wrapper.emitted('show-confirm')).toEqual([
      ['delete'],
      ['active'],
      ['expired'],
      ['unfreeze'],
      ['banned'],
      ['hide']
    ])
  })
})
