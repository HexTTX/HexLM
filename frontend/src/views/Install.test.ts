/******************************************************************************
 *  File: frontend/src/views/Install.test.ts
 *  Description: Frontend module for Install test, with helpers and types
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
import Install from './Install.vue'
import { publicApi } from '@/lib/axios'
import { version } from '../../package.json'

vi.mock('@/lib/axios', () => ({
  publicApi: {
    get: vi.fn(),
    post: vi.fn()
  }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { props: ['modelValue'], emits: ['update:modelValue'], template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>' },
  SelectContent: { template: '<slot />' },
  SelectItem: { props: ['value'], template: '<option :value="value"><slot /></option>' },
  SelectTrigger: { template: '<div><slot /></div>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/switch', () => ({
  Switch: { props: ['modelValue'], emits: ['update:modelValue'], template: '<button type="button" class="switch-stub" @click="$emit(\'update:modelValue\', !modelValue)"><slot /></button>' }
}))

const mockedPublicPost = vi.mocked(publicApi.post)
const mockedPublicGet = vi.mocked(publicApi.get)

function mountInstall() {
  return mount(Install)
}

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, placeholder: string) {
  const input = wrapper.findAll('input').find(item => item.attributes('placeholder') === placeholder)
  if (!input) {
    throw new Error(`Input not found: ${placeholder}`)
  }
  return input
}

function inputValue(wrapper: ReturnType<typeof mount>, placeholder: string) {
  return inputByPlaceholder(wrapper, placeholder).element.value
}

function adminPasswordInput(wrapper: ReturnType<typeof mount>) {
  const input = wrapper.find<HTMLInputElement>('[data-testid="install-admin-password"]')
  if (!input.exists()) {
    throw new Error('Admin password input not found')
  }
  return input
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

function installButton(wrapper: ReturnType<typeof mount>) {
  return buttonByText(wrapper, '开始安装')
}

describe('Install', () => {
  let locationHref = ''

  beforeEach(() => {
    vi.useFakeTimers()
    vi.clearAllMocks()
    localStorage.clear()
    document.documentElement.classList.remove('dark', 'theme-transition')
    locationHref = ''
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: {
        get href() {
          return locationHref
        },
        set href(value: string) {
          locationHref = value
        }
      }
    })
    mockedPublicGet.mockResolvedValue({
      data: {
        installed: false,
        database_type: 'sqlite',
        sqlite_path: 'data/hexlm-dev.db'
      }
    })
    mockedPublicPost.mockResolvedValue({ data: { installed: true } })
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    vi.restoreAllMocks()
    localStorage.clear()
    document.documentElement.classList.remove('dark', 'theme-transition')
  })

  it('renders default sqlite install form', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    expect(wrapper.text()).toContain('HexLM 安装向导')
    expect(wrapper.text()).toContain('完成以下配置后即可进入后台管理系统')
    expect(wrapper.text()).toContain('系统配置')
    expect(wrapper.text()).toContain('账户设置')
    expect(wrapper.get('[data-testid="install-settings-grid"]').classes()).toEqual(expect.arrayContaining(['grid', 'lg:grid-cols-2']))
    expect(wrapper.find('[data-testid="install-system-settings-card"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="install-account-settings-card"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="install-configuration-controls"]').classes()).toEqual(expect.arrayContaining(['grid', 'lg:grid-cols-3']))
    expect(wrapper.get('[data-testid="install-server-port-control"]').classes()).toContain('space-y-1.5')
    expect(wrapper.get('[data-testid="install-data-source-controls"]').classes()).toEqual(expect.arrayContaining(['grid', 'grid-cols-2', 'lg:contents']))
    expect(wrapper.get('[data-testid="install-database-mode-control"]').classes()).toContain('space-y-1.5')
    expect(wrapper.get('[data-testid="install-cache-mode-control"]').classes()).toContain('space-y-1.5')
    expect((wrapper.get('[data-testid="install-database-select"]').element as HTMLSelectElement).value).toBe('sqlite')
    expect((wrapper.get('[data-testid="install-cache-select"]').element as HTMLSelectElement).value).toBe('memory')
    expect(wrapper.get('[data-testid="install-database-trigger"]').classes()).toContain('h-9')
    expect(wrapper.get('[data-testid="install-cache-trigger"]').classes()).toContain('h-9')
    expect(inputValue(wrapper, '8080')).toBe('8080')
    expect(inputValue(wrapper, 'data/hexlm-dev.db')).toBe('data/hexlm-dev.db')
    expect(inputValue(wrapper, 'admin')).toBe('admin')
    expect(inputValue(wrapper, 'admin@example.com')).toBe('')
    expect(adminPasswordInput(wrapper).element.value).toBe('')
    expect(adminPasswordInput(wrapper).attributes('placeholder')).not.toBe('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(wrapper.text()).toContain('未启用时使用内存缓存，适合中小规模部署')
    const footer = wrapper.get('[data-testid="install-footer"]')
    expect(footer.text()).toContain(`v${version}`)
    expect(footer.text()).toContain('© 2025 HexLM')
    expect(footer.classes()).toEqual(expect.arrayContaining(['mt-6', 'text-center', 'text-slate-400', 'dark:text-white/30', 'text-xs']))
  })

  it('associates the admin password label with its input', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    const passwordInput = adminPasswordInput(wrapper)
    const passwordLabel = wrapper.get('[data-testid="install-admin-password-label"]')

    expect(passwordInput.attributes('id')).toBe('install-admin-password')
    expect(passwordLabel.attributes('for')).toBe('install-admin-password')
  })

  it('associates every install field with an accessible label', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    const expectLabeledControl = (id: string) => {
      expect(wrapper.get(`#${id}`).attributes('id')).toBe(id)
      expect(wrapper.get(`label[for="${id}"]`).attributes('for')).toBe(id)
    }

    for (const id of ['install-server-port', 'install-sqlite-path', 'install-admin-username', 'install-admin-email']) {
      expectLabeledControl(id)
    }
    for (const [selectId, labelId, triggerId] of [
      ['install-database-select', 'install-database-label', 'install-database-trigger'],
      ['install-cache-select', 'install-cache-label', 'install-cache-trigger'],
    ]) {
      expect(wrapper.get(`#${selectId}`).attributes('id')).toBe(selectId)
      expect(wrapper.get(`label[for="${selectId}"]`).attributes('for')).toBe(selectId)
      expect(wrapper.get(`#${triggerId}`).attributes('aria-labelledby')).toBe(labelId)
    }

    await wrapper.get('[data-testid="install-database-select"]').setValue('mysql')
    for (const id of ['install-mysql-host', 'install-mysql-port', 'install-mysql-user', 'install-mysql-pass', 'install-mysql-db']) {
      expectLabeledControl(id)
    }

    await wrapper.get('[data-testid="install-database-select"]').setValue('postgres')
    for (const id of ['install-postgres-host', 'install-postgres-port', 'install-postgres-user', 'install-postgres-pass', 'install-postgres-db']) {
      expectLabeledControl(id)
    }
    expect(wrapper.get('#install-postgres-ssl-select').attributes('id')).toBe('install-postgres-ssl-select')
    expect(wrapper.get('label[for="install-postgres-ssl-select"]').attributes('for')).toBe('install-postgres-ssl-select')
    expect(wrapper.get('#install-postgres-ssl-trigger').attributes('aria-labelledby')).toBe('install-postgres-ssl-label')

    await wrapper.get('[data-testid="install-cache-select"]').setValue('redis')
    for (const id of ['install-redis-addr', 'install-redis-password', 'install-redis-db']) {
      expectLabeledControl(id)
    }
  })

  it('uses the themed install scrollbar instead of the browser default scrollbar', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    expect(wrapper.classes()).toEqual(expect.arrayContaining([
      'install-page-scrollbar',
      'public-entry-viewport',
      'overflow-y-auto',
      'overflow-x-hidden',
    ]))
    expect(wrapper.classes()).not.toContain('overflow-hidden')
  })

  it('uses the login brand icon at the existing install size', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    const brandIcon = wrapper.get('[data-testid="install-brand-icon"]')
    expect(brandIcon.classes()).toEqual(expect.arrayContaining(['w-12', 'h-12']))
    expect(brandIcon.attributes('viewBox')).toBe('36 34 128 134')
    expect(brandIcon.attributes('aria-hidden')).toBe('true')
    expect(brandIcon.attributes('focusable')).toBe('false')
  })

  it('keeps the theme toggle above the full-width mobile content', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    const themeToggle = wrapper.get('[data-testid="install-theme-toggle"]')
    expect(themeToggle.classes()).toContain('z-20')
  })

  it('renders the development install preview without allowing setup submission', async () => {
    locationHref = '/install?preview=1'
    const wrapper = mountInstall()
    await flushPromises()

    const button = wrapper.get('[data-testid="install-submit-button"]')
    expect(button.attributes('disabled')).toBeDefined()

    await button.trigger('click')
    expect(mockedPublicPost).not.toHaveBeenCalled()
  })

  it('keeps admin account inputs aligned with password hint below the field', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    const fields = wrapper.get('[data-testid="install-admin-fields"]')
    expect(fields.classes()).toContain('grid-cols-1')
    expect(fields.classes()).not.toContain('md:grid-cols-6')

    const passwordField = wrapper.get('[data-testid="install-admin-password-field"]')
    expect(passwordField.classes()).not.toContain('md:col-span-2')

    const hint = wrapper.get('[data-testid="install-admin-password-hint"]')
    expect(hint.text()).toBe('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(passwordField.find('[data-testid="install-admin-password-label-row"] [data-testid="install-admin-password-hint"]').exists()).toBe(false)

    const children = passwordField.element.children
    expect(children[0]).toBe(passwordField.get('[data-testid="install-admin-password-label"]').element)
    expect(children[1]).toBe(adminPasswordInput(wrapper).element)
    expect(children[2]).toBe(hint.element)
  })

  it('switches database type to mysql and shows mysql fields', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    await wrapper.get('[data-testid="install-database-select"]').setValue('mysql')

    expect(inputValue(wrapper, '127.0.0.1')).toBe('127.0.0.1')
    expect(inputValue(wrapper, '3306')).toBe('3306')
    expect(inputValue(wrapper, 'root')).toBe('')
    expect(inputValue(wrapper, '密码')).toBe('')
    expect(inputValue(wrapper, 'HEXLM')).toBe('')
    expect(wrapper.find('input[placeholder="data/hexlm-dev.db"]').exists()).toBe(false)
  })

  it('switches database type to postgres and shows postgres fields', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    const databaseSelect = wrapper.get('[data-testid="install-database-select"]')
    expect(databaseSelect.find('option[value="postgres"]').exists()).toBe(true)
    await databaseSelect.setValue('postgres')

    expect(inputValue(wrapper, '127.0.0.1')).toBe('127.0.0.1')
    expect(inputValue(wrapper, '5432')).toBe('5432')
    expect(inputValue(wrapper, 'postgres')).toBe('')
    expect(inputValue(wrapper, '密码')).toBe('')
    expect(inputValue(wrapper, 'HEXLM')).toBe('')
    expect(wrapper.find('input[placeholder="data/hexlm-dev.db"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('SSL 模式')
  })

  it('enables redis settings with switch', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    await wrapper.get('[data-testid="install-cache-select"]').setValue('redis')

    expect(inputValue(wrapper, 'localhost:6379')).toBe('localhost:6379')
    expect(inputValue(wrapper, '无密码留空')).toBe('')
    expect(inputValue(wrapper, '0')).toBe('0')
  })

  it('submits sqlite install config and redirects to login after success', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    await inputByPlaceholder(wrapper, '8080').setValue('9090')
    await inputByPlaceholder(wrapper, 'data/hexlm-dev.db').setValue('data/test.db')
    await inputByPlaceholder(wrapper, 'admin').setValue('root')
    await inputByPlaceholder(wrapper, 'admin@example.com').setValue('root@example.com')
    await adminPasswordInput(wrapper).setValue('Secret123')
    await installButton(wrapper).trigger('click')
    await flushPromises()

    expect(mockedPublicPost).toHaveBeenCalledWith('/api/install/setup', expect.objectContaining({
      database_type: 'sqlite',
      sqlite_path: 'data/test.db',
      admin_username: 'root',
      admin_password: 'Secret123',
      admin_email: 'root@example.com',
      server_port: 9090,
      redis_enabled: false
    }))
    expect(wrapper.text()).toContain('安装完成，正在跳转到登录页...')
    expect(wrapper.text()).toContain('安装成功')

    await vi.advanceTimersByTimeAsync(1200)

    expect(locationHref).toBe('/login')
  })

  it('submits mysql and redis config when enabled', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    await wrapper.get('[data-testid="install-database-select"]').setValue('mysql')
    await inputByPlaceholder(wrapper, '127.0.0.1').setValue('mysql.local')
    await inputByPlaceholder(wrapper, '3306').setValue('3307')
    await inputByPlaceholder(wrapper, 'root').setValue('dragon')
    await inputByPlaceholder(wrapper, '密码').setValue('db-secret')
    await inputByPlaceholder(wrapper, 'HEXLM').setValue('HEXLM_prod')
    await adminPasswordInput(wrapper).setValue('Secret123')
    await wrapper.get('[data-testid="install-cache-select"]').setValue('redis')
    await inputByPlaceholder(wrapper, 'localhost:6379').setValue('redis.local:6379')
    await inputByPlaceholder(wrapper, '无密码留空').setValue('redis-secret')
    await inputByPlaceholder(wrapper, '0').setValue('2')
    await installButton(wrapper).trigger('click')
    await flushPromises()

    expect(mockedPublicPost).toHaveBeenCalledWith('/api/install/setup', expect.objectContaining({
      database_type: 'mysql',
      mysql_host: 'mysql.local',
      mysql_port: 3307,
      mysql_user: 'dragon',
      mysql_pass: 'db-secret',
      mysql_db: 'HEXLM_prod',
      redis_enabled: true,
      redis_addr: 'redis.local:6379',
      redis_password: 'redis-secret',
      redis_db: 2
    }))
  })

  it('submits postgres install config', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    await wrapper.get('[data-testid="install-database-select"]').setValue('postgres')
    await inputByPlaceholder(wrapper, '127.0.0.1').setValue('postgres.local')
    await inputByPlaceholder(wrapper, '5432').setValue('5433')
    await inputByPlaceholder(wrapper, 'postgres').setValue('hexlm')
    await inputByPlaceholder(wrapper, '密码').setValue('db-secret')
    await inputByPlaceholder(wrapper, 'HEXLM').setValue('hexlm_prod')
    await adminPasswordInput(wrapper).setValue('Secret123')
    await installButton(wrapper).trigger('click')
    await flushPromises()

    expect(mockedPublicPost).toHaveBeenCalledWith('/api/install/setup', expect.objectContaining({
      database_type: 'postgres',
      postgres_host: 'postgres.local',
      postgres_port: 5433,
      postgres_user: 'hexlm',
      postgres_pass: 'db-secret',
      postgres_db: 'hexlm_prod',
      postgres_ssl_mode: 'require',
    }))
  })

  it('shows backend error when install fails', async () => {
    mockedPublicPost.mockRejectedValueOnce({ response: { data: { message: '数据库连接失败' } } })
    const wrapper = mountInstall()
    await flushPromises()

    await adminPasswordInput(wrapper).setValue('Secret123')
    await installButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('安装失败')
    expect(wrapper.text()).toContain('数据库连接失败')
    expect(locationHref).toBe('')
  })

  it('clears previous install error after retry succeeds', async () => {
    mockedPublicPost
      .mockRejectedValueOnce({ response: { data: { message: '数据库连接失败' } } })
      .mockResolvedValueOnce({ data: { installed: true } })
    const wrapper = mountInstall()
    await flushPromises()

    await adminPasswordInput(wrapper).setValue('Secret123')
    await installButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('安装失败')
    expect(wrapper.text()).toContain('数据库连接失败')

    await adminPasswordInput(wrapper).setValue('Secret123')
    await installButton(wrapper).trigger('click')
    await flushPromises()

    expect(mockedPublicPost).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).not.toContain('数据库连接失败')
    expect(wrapper.text()).toContain('安装成功')
    expect(wrapper.text()).toContain('安装完成，正在跳转到登录页...')

    await vi.advanceTimersByTimeAsync(1200)

    expect(locationHref).toBe('/login')
  })

  it('rejects weak admin password before installing', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    await adminPasswordInput(wrapper).setValue('secret123')
    await installButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('密码需为 8-16 位，且同时包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(mockedPublicPost).not.toHaveBeenCalled()
  })

  it('switches theme mode and clears transition class', async () => {
    const wrapper = mountInstall()
    await flushPromises()

    await wrapper.find('button.absolute').trigger('click')

    expect(localStorage.getItem('vueuse-color-scheme')).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(document.documentElement.classList.contains('theme-transition')).toBe(true)

    await vi.advanceTimersByTimeAsync(300)

    expect(document.documentElement.classList.contains('theme-transition')).toBe(false)

    await wrapper.find('button.absolute').trigger('click')

    expect(localStorage.getItem('vueuse-color-scheme')).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
  })
})
