/******************************************************************************
 *  File: frontend/src/views/apps/components/AppVersionManagementPanel.test.ts
 *  Description: Frontend module for AppVersionManagementPanel test, with helpers and types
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
import AppVersionManagementPanel from './AppVersionManagementPanel.vue'

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  const vue = await vi.importActual<typeof import('vue')>('vue')
  return {
    ...actual,
    useElementSize: () => ({ height: vue.ref(480) }),
    useWindowSize: () => ({ width: vue.ref(1440) })
  }
})

vi.mock('@/components/DecryptedText.vue', () => ({
  default: {
    props: ['text'],
    template: '<span>{{ text }}</span>'
  }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], template: '<button type="button" :data-value="value"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const version = {
  id: 'version-1',
  app_id: 'app-1',
  version: '1.0.0',
  version_code: 1,
  version_key: 'version-key-1',
  title: 'First version',
  description: 'first release',
  download_url: 'https://example.test/app.zip',
  file_size: 1048576,
  file_hash: 'hash',
  platform: 'windows',
  force_update: true,
  min_version: '',
  status: 'active',
  published_at: '2026-05-17T00:00:00Z',
  created_at: '2026-05-17T00:00:00Z'
}

const newVersion = {
  version: '',
  platform: 'all',
  description: '',
  download_url: '',
  file_size: 0,
  force_update: false,
  min_version: ''
}

function mountVersionPanel(overrides: Partial<InstanceType<typeof AppVersionManagementPanel>['$props']> = {}) {
  return mount(AppVersionManagementPanel, {
    props: {
      versions: [version],
      versionLoadError: '',
      versionDragMode: false,
      versionDragIndex: null,
      versionDragOverIndex: null,
      versionLongPressHandlers: {},
      showSecret: true,
      publishType: 'upload',
      newVersion: { ...newVersion },
      versionDragging: false,
      versionUploading: false,
      versionUploadProgress: 0,
      selectedVersionFile: null,
      dialogInputClass: '',
      dialogSelectTriggerClass: '',
      dialogTextareaClass: '',
      ...overrides
    }
  })
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function firstTitleButton(wrapper: ReturnType<typeof mount>, title: string) {
  const button = wrapper.findAll('button')
    .find(item => item.attributes('aria-label') === title || item.attributes('title') === title)
  if (!button) throw new Error(`Button not found: ${title}`)
  return button
}

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, text: string) {
  const input = wrapper.findAll('input').find(item => item.attributes('placeholder') === text)
  if (!input) throw new Error(`Input not found: ${text}`)
  return input
}

describe('AppVersionManagementPanel', () => {
  it('renders version summary and emits version card actions', async () => {
    const wrapper = mountVersionPanel()

    expect(wrapper.text()).toContain('版本总数')
    expect(wrapper.text()).toContain('已启用')
    expect(wrapper.text()).toContain('强制更新')
    expect(wrapper.text()).toContain('v1.0.0')
    expect(wrapper.text()).toContain('version-key-1')
    expect(wrapper.text()).toContain('1.0 MB')

    await firstTitleButton(wrapper, '禁用版本').trigger('click')
    await firstTitleButton(wrapper, '关闭强制更新').trigger('click')
    await firstTitleButton(wrapper, '隐藏密钥').trigger('click')
    await firstTitleButton(wrapper, '重置密钥').trigger('click')
    await firstTitleButton(wrapper, '编辑密钥').trigger('click')
    await firstTitleButton(wrapper, '复制密钥').trigger('click')

    expect(wrapper.emitted('toggle-version-status')?.[0]).toEqual([version])
    expect(wrapper.emitted('toggle-version-force-update')?.[0]).toEqual([version])
    expect(wrapper.emitted('reveal-version-key')).toHaveLength(1)
    expect(wrapper.emitted('reset-version-key')?.[0]).toEqual([version])
    expect(wrapper.emitted('edit-version-key')?.[0]).toEqual([version])
    expect(wrapper.emitted('copy-version-key')?.[0]).toEqual(['version-key-1'])
  })

  it('emits publish form updates and file selection actions', async () => {
    const file = new File(['package'], 'app.zip', { type: 'application/zip' })
    const wrapper = mountVersionPanel()

    await inputByPlaceholder(wrapper, '1.0.0').setValue('1.2.3')
    await wrapper.find('textarea').setValue('版本说明')
    const fileInput = wrapper.get('input[type="file"]')
    Object.defineProperty(fileInput.element, 'files', {
      value: [file],
      configurable: true
    })
    await fileInput.trigger('change')

    expect(wrapper.emitted('update:new-version-field')?.[0]).toEqual(['version', '1.2.3'])
    expect(wrapper.emitted('update:new-version-field')?.[1]).toEqual(['description', '版本说明'])
    expect(wrapper.emitted('select-version-file')?.[0]).toEqual([file])

    const uploadButton = buttonByText(wrapper, '发布版本')
    expect(uploadButton.attributes('disabled')).toBeDefined()

    const readyWrapper = mountVersionPanel({ selectedVersionFile: file })
    await buttonByText(readyWrapper, '发布版本').trigger('click')
    expect(readyWrapper.emitted('upload-selected-file')).toHaveLength(1)
    expect(readyWrapper.get('#new-version-number').attributes('id')).toBe('new-version-number')
    expect(readyWrapper.get('label[for="new-version-number"]').attributes('for')).toBe('new-version-number')
    expect(readyWrapper.get('#new-version-description').attributes('id')).toBe('new-version-description')
    expect(readyWrapper.get('#new-version-description').classes()).toContain('rounded-md')
    expect(readyWrapper.get('label[for="new-version-description"]').attributes('for')).toBe('new-version-description')
    expect(readyWrapper.get('#new-version-file').attributes('aria-label')).toBe('上传安装包')
  })

  it('switches to link publishing and emits direct-link creation', async () => {
    const wrapper = mountVersionPanel({
      publishType: 'link',
      newVersion: {
        ...newVersion,
        download_url: 'https://example.test/app.zip',
        file_size: 1024
      }
    })

    expect(wrapper.text()).toContain('直链配置')

    await inputByPlaceholder(wrapper, 'https://example.com/app-v1.0.exe').setValue('https://cdn.test/app.exe')
    await inputByPlaceholder(wrapper, '10485760').setValue('2048')
    await buttonByText(wrapper, '发布版本').trigger('click')

    expect(wrapper.emitted('update:new-version-field')?.[0]).toEqual(['download_url', 'https://cdn.test/app.exe'])
    expect(wrapper.emitted('update:new-version-field')?.[1]).toEqual(['file_size', 2048])
    expect(wrapper.emitted('create-version')).toHaveLength(1)
  })

  it('uses drag mode for destructive version actions', async () => {
    const wrapper = mountVersionPanel({ versionDragMode: true })

    expect(wrapper.text()).toContain('退出排序')

    await buttonByText(wrapper, '退出排序').trigger('click')
    await firstTitleButton(wrapper, '删除版本').trigger('click')

    expect(wrapper.emitted('exit-drag-mode')).toHaveLength(1)
    expect(wrapper.emitted('delete-version')?.[0]).toEqual([version])
  })

  it('keeps version management usable in phone portrait layout', () => {
    const wrapper = mountVersionPanel()

    expect(wrapper.get('[data-testid="version-history-header"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'sm:flex-row',
      'items-stretch',
      'sm:items-center'
    ]))
    expect(wrapper.get('[data-testid="version-history-helper"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'sm:flex-row',
      'items-stretch',
      'sm:items-center'
    ]))
    expect(wrapper.get('[data-testid="version-summary-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-3',
      'sm:gap-2'
    ]))
    const summaryCards = wrapper.findAll('[data-testid="version-summary-card"]')
    expect(summaryCards).toHaveLength(3)
    for (const card of summaryCards) {
      expect(card.classes()).toEqual(expect.arrayContaining([
        'flex',
        'items-center',
        'justify-between'
      ]))
      expect(card.classes()).not.toContain('flex-col')
    }
    expect(wrapper.get('[data-testid="version-key-row"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'sm:flex-row'
    ]))
    const keyValue = wrapper.get('[data-testid="version-key-value"]')
    expect(keyValue.classes()).toContain('truncate')
    expect(keyValue.classes()).not.toContain('break-all')
    expect(wrapper.get('[data-testid="version-key-actions"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-4',
      'sm:flex'
    ]))
    expect(wrapper.get('[data-testid="version-publish-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'gap-2',
      'sm:grid-cols-2',
      'md:grid-cols-3'
    ]))
  })
})
