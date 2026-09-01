/******************************************************************************
 *  File: frontend/src/views/apps/components/AppEncryptionConfigCard.test.ts
 *  Description: Frontend module for AppEncryptionConfigCard test, with helpers and types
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
import { markRaw } from 'vue'
import { Shield } from 'lucide-vue-next'
import AppEncryptionConfigCard from './AppEncryptionConfigCard.vue'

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

const testIcon = markRaw(Shield)

function mountEncryptionCard(overrides: Partial<InstanceType<typeof AppEncryptionConfigCard>['$props']> = {}) {
  return mount(AppEncryptionConfigCard, {
    props: {
      encryptionMode: 'lightweight',
      encryptionOptions: [
        {
          value: 'plain',
          label: '明文',
          specs: ['none'],
          desc: '测试模式',
          longDesc: '测试模式',
          icon: testIcon,
          color: 'text-amber-500',
          bgColor: 'bg-amber-500/10',
          borderColor: 'border-amber-500'
        },
        {
          value: 'lightweight',
          label: '轻量',
          specs: ['xor'],
          desc: '轻量混淆',
          longDesc: '轻量混淆',
          icon: testIcon,
          color: 'text-green-500',
          bgColor: 'bg-green-500/10',
          borderColor: 'border-green-500'
        },
        {
          value: 'dynamic',
          label: '动态',
          specs: ['pfs'],
          desc: '动态协商',
          longDesc: '动态协商',
          icon: testIcon,
          color: 'text-blue-500',
          bgColor: 'bg-blue-500/10',
          borderColor: 'border-blue-500'
        }
      ],
      plainTextEncrypted: false,
      showSecret: false,
      x25519PublicKey: 'public-key',
      versions: [{ id: 'version-1', version: '1.0.0' }],
      selectedVersionId: 'version-1',
      selectedVersionKey: 'version-key-1',
      ...overrides
    }
  })
}

function firstTitleButton(wrapper: ReturnType<typeof mount>, title: string) {
  const button = wrapper.findAll('button')
    .find(item => item.attributes('aria-label') === title || item.attributes('title') === title)
  if (!button) throw new Error(`Button not found: ${title}`)
  return button
}

function exactElementByText(wrapper: ReturnType<typeof mount>, selector: string, text: string) {
  const element = wrapper.findAll(selector)
    .filter(item => item.text().trim() === text)
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!element) throw new Error(`Element not found: ${text}`)
  return element
}

describe('AppEncryptionConfigCard', () => {
  it('emits mode selection and lightweight version-key actions', async () => {
    const wrapper = mountEncryptionCard()

    expect(wrapper.text()).toContain('通信加密')
    expect(wrapper.text()).toContain('轻量')
    expect(wrapper.text()).toContain('version-key-1')

    await exactElementByText(wrapper, 'span', '动态').trigger('click')
    await firstTitleButton(wrapper, '显示').trigger('click')
    await firstTitleButton(wrapper, '编辑').trigger('click')
    await firstTitleButton(wrapper, '重置').trigger('click')
    await firstTitleButton(wrapper, '复制').trigger('click')

    expect(wrapper.emitted('switch-encryption-mode')?.[0]).toEqual(['dynamic'])
    expect(wrapper.emitted('show-secret')).toHaveLength(1)
    expect(wrapper.emitted('edit-version-key')).toHaveLength(1)
    expect(wrapper.emitted('reset-version-key')).toHaveLength(1)
    expect(wrapper.emitted('copy-version-key')).toHaveLength(1)
  })

  it('disables version-key actions until a version key is selected', () => {
    const wrapper = mountEncryptionCard({
      selectedVersionId: '',
      selectedVersionKey: ''
    })

    expect(wrapper.text()).toContain('选择版本')
    expect(firstTitleButton(wrapper, '编辑').attributes('disabled')).toBeDefined()
    expect(firstTitleButton(wrapper, '重置').attributes('disabled')).toBeDefined()
    expect(firstTitleButton(wrapper, '复制').attributes('disabled')).toBeDefined()
  })

  it('emits public-key actions in dynamic encryption mode', async () => {
    const wrapper = mountEncryptionCard({ encryptionMode: 'dynamic', showSecret: true })

    expect(wrapper.text()).toContain('协商公钥')
    expect(wrapper.text()).toContain('public-key')
    expect(wrapper.get('[data-testid="app-encryption-public-key-actions"]').classes()).toEqual(expect.arrayContaining(['grid-cols-2', 'w-full', 'sm:flex', 'sm:w-auto']))
    expect(firstTitleButton(wrapper, '重置密钥').classes()).toEqual(expect.arrayContaining(['w-full', 'sm:w-7']))
    expect(firstTitleButton(wrapper, '复制').classes()).toEqual(expect.arrayContaining(['w-full', 'sm:w-7']))

    await firstTitleButton(wrapper, '隐藏').trigger('click')
    await firstTitleButton(wrapper, '重置密钥').trigger('click')
    await firstTitleButton(wrapper, '复制').trigger('click')

    expect(wrapper.emitted('show-secret')).toHaveLength(1)
    expect(wrapper.emitted('regenerate-key')?.[0]).toEqual(['dynamic'])
    expect(wrapper.emitted('copy-key')).toHaveLength(1)
  })

  it('uses equal-width public-key actions in static encryption mode', () => {
    const wrapper = mountEncryptionCard({ encryptionMode: 'static' })

    expect(wrapper.get('[data-testid="app-encryption-public-key-actions"]').classes()).toEqual(expect.arrayContaining(['grid-cols-2', 'w-full', 'sm:flex', 'sm:w-auto']))
    expect(firstTitleButton(wrapper, '重置密钥').classes()).toEqual(expect.arrayContaining(['w-full', 'sm:w-7']))
    expect(firstTitleButton(wrapper, '复制').classes()).toEqual(expect.arrayContaining(['w-full', 'sm:w-7']))
  })
})
