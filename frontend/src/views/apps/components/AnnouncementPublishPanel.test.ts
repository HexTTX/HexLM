/******************************************************************************
 *  File: frontend/src/views/apps/components/AnnouncementPublishPanel.test.ts
 *  Description: Frontend module for AnnouncementPublishPanel test, with helpers and types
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
import AnnouncementPublishPanel from './AnnouncementPublishPanel.vue'

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], template: '<button type="button" :data-value="value"><slot /></button>' },
  SelectTrigger: { template: '<button type="button" v-bind="$attrs"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const testIcon = markRaw(Shield)

const form = {
  title: '',
  content: '',
  category: 'user' as const,
  target: 'all' as const,
  target_version: '',
  send_mode: 'now' as const,
  scheduled_at: '',
  trigger_type: 'login' as const,
  trigger_value: 7,
  idle_minutes: 30
}

function mountPublishPanel(overrides: Partial<InstanceType<typeof AnnouncementPublishPanel>['$props']> = {}) {
  return mount(AnnouncementPublishPanel, {
    props: {
      form,
      categoryOptions: [
        { value: 'user', label: '用户公告', desc: '登录后显示', icon: testIcon },
        { value: 'system', label: '系统公告', desc: '启动时显示', icon: testIcon }
      ],
      templates: [
        {
          name: '系统维护',
          title: '系统维护通知',
          content: '维护内容',
          category: 'system'
        }
      ],
      targetOptions: [
        { value: 'all', label: '全部用户' },
        { value: 'version', label: '指定版本' }
      ],
      triggerOptions: [
        { value: 'login', label: '用户登录时', desc: '用户每次登录触发' },
        { value: 'idle', label: '空闲时推送', desc: '用户无操作一段时间后' }
      ],
      sendModeAnimation: '',
      sending: false,
      ...overrides
    }
  })
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function exactElementByText(wrapper: ReturnType<typeof mount>, selector: string, text: string) {
  const element = wrapper.findAll(selector)
    .filter(item => item.text().trim() === text)
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!element) throw new Error(`Element not found: ${text}`)
  return element
}

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, text: string) {
  const input = wrapper.findAll('input').find(item => item.attributes('placeholder') === text)
  if (!input) throw new Error(`Input not found: ${text}`)
  return input
}

function textareaByPlaceholder(wrapper: ReturnType<typeof mount>, text: string) {
  const textarea = wrapper.findAll('textarea').find(item => item.attributes('placeholder') === text)
  if (!textarea) throw new Error(`Textarea not found: ${text}`)
  return textarea
}

describe('AnnouncementPublishPanel', () => {
  it('associates announcement controls with labels and keeps section captions non-label elements', () => {
    const wrapper = mountPublishPanel({
      form: { ...form, target: 'version', send_mode: 'scheduled' }
    })

    for (const [label, id] of [
      ['公告标题', 'announcement-title'],
      ['公告内容', 'announcement-content'],
      ['发送对象', 'announcement-target'],
      ['指定版本', 'announcement-target-version'],
      ['发送时间', 'announcement-scheduled-at']
    ]) {
      expect(wrapper.get(`label[for="${id}"]`).text()).toContain(label)
      expect(wrapper.find(`#${id}`).exists()).toBe(true)
    }
    expect(wrapper.findAll('label').some(label => label.text().trim() === '公告分类')).toBe(false)
    expect(wrapper.findAll('label').some(label => label.text().trim() === '快捷模板')).toBe(false)
    expect(wrapper.findAll('label').some(label => label.text().trim() === '发送方式')).toBe(false)
  })

  it('uses branch-specific labels for trigger inputs', () => {
    const idleWrapper = mountPublishPanel({
      form: { ...form, send_mode: 'trigger', trigger_type: 'idle' }
    })
    const daysWrapper = mountPublishPanel({
      form: { ...form, send_mode: 'trigger', trigger_type: 'days' }
    })

    expect(idleWrapper.get('label[for="announcement-idle-minutes"]').text()).toContain('空闲时长')
    expect(idleWrapper.get('#announcement-idle-minutes').attributes('type')).toBe('number')
    expect(daysWrapper.get('label[for="announcement-trigger-value"]').text()).toContain('连续使用天数')
    expect(daysWrapper.get('#announcement-trigger-value').attributes('type')).toBe('number')
  })

  it('emits form updates and content help events', async () => {
    const wrapper = mountPublishPanel()

    expect(wrapper.text()).toContain('公告内容')
    expect(wrapper.text()).toContain('发送设置')

    await inputByPlaceholder(wrapper, '输入公告标题...').setValue('发布面板标题')
    await textareaByPlaceholder(wrapper, '输入公告内容...').setValue('发布面板内容')
    await exactElementByText(wrapper, 'div', '系统公告启动时显示').trigger('click')
    await buttonByText(wrapper, '系统维护').trigger('click')
    await wrapper.findAll('svg').filter(item => item.classes().includes('text-amber-400/60'))[0]!.trigger('click')

    expect(wrapper.emitted('update:form')?.[0]).toEqual([{ ...form, title: '发布面板标题' }])
    expect(wrapper.emitted('update:form')?.[1]).toEqual([{ ...form, content: '发布面板内容' }])
    expect(wrapper.emitted('update:form')?.[2]).toEqual([{ ...form, category: 'system' }])
    expect(wrapper.emitted('open-template')?.[0]).toEqual([{
      name: '系统维护',
      title: '系统维护通知',
      content: '维护内容',
      category: 'system'
    }])
    expect(wrapper.emitted('show-help')?.[0]).toEqual(['content'])
  })

  it('emits send-mode changes and submit action labels', async () => {
    const wrapper = mountPublishPanel()

    await exactElementByText(wrapper, 'div', '定时发送').trigger('click')
    await buttonByText(wrapper, '立即发送').trigger('click')

    expect(wrapper.emitted('switch-send-mode')?.[0]).toEqual(['scheduled'])
    expect(wrapper.emitted('submit')).toHaveLength(1)

    const scheduledWrapper = mountPublishPanel({
      form: { ...form, send_mode: 'scheduled' }
    })
    expect(scheduledWrapper.text()).toContain('发送时间')
    await scheduledWrapper.get('input[type="datetime-local"]').setValue('2026-05-18T10:30')
    await buttonByText(scheduledWrapper, '设置定时').trigger('click')
    expect(scheduledWrapper.emitted('update:form')?.[0]).toEqual([{ ...form, send_mode: 'scheduled', scheduled_at: '2026-05-18T10:30' }])
    expect(scheduledWrapper.emitted('submit')).toHaveLength(1)
  })

  it('renders trigger controls and emits numeric trigger updates', async () => {
    const wrapper = mountPublishPanel({
      form: { ...form, send_mode: 'trigger', trigger_type: 'days' }
    })

    expect(wrapper.text()).toContain('触发条件')
    expect(wrapper.text()).toContain('连续使用天数')

    await wrapper.find('input[type="number"]').setValue('15')
    await buttonByText(wrapper, '创建触发规则').trigger('click')

    expect(wrapper.emitted('update:form')?.[0]).toEqual([{ ...form, send_mode: 'trigger', trigger_type: 'days', trigger_value: 15 }])
    expect(wrapper.emitted('submit')).toHaveLength(1)
  })

  it('keeps publish controls usable in phone portrait layout', () => {
    const wrapper = mountPublishPanel({
      form: { ...form, target: 'version', send_mode: 'trigger', trigger_type: 'idle' }
    })

    expect(wrapper.get('[data-testid="announcement-publish-root"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'min-w-0',
      'gap-3',
      'lg:grid-cols-2'
    ]))
    for (const card of Array.from(wrapper.get('[data-testid="announcement-publish-root"]').element.children)) {
      expect(Array.from(card.classList)).toEqual(expect.arrayContaining([
        'min-w-0',
        'overflow-hidden',
        'app-content-panel'
      ]))
      expect(Array.from(card.classList)).not.toContain('bg-card/60')
      expect(Array.from(card.classList)).not.toContain('backdrop-blur-sm')
    }
    expect(wrapper.get('[data-testid="announcement-target-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'gap-2',
      'sm:grid-cols-2'
    ]))
    expect(wrapper.get('[data-testid="announcement-send-mode-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-3',
      'gap-1.5',
      'sm:gap-2'
    ]))
    for (const option of wrapper.findAll('[data-testid="announcement-send-mode-option"]')) {
      expect(option.classes()).toEqual(expect.arrayContaining([
        'min-w-0',
        'px-1.5',
        'sm:px-2.5'
      ]))
    }
    for (const label of ['立即发送', '定时发送', '触发发送']) {
      const item = wrapper.findAll('span').find(node => node.text().trim() === label)
      if (!item) throw new Error(`Send mode label not found: ${label}`)
      expect(item.classes()).toEqual(expect.arrayContaining([
        'truncate',
        'text-[11px]',
        'sm:text-xs'
      ]))
    }
    expect(wrapper.get('[data-testid="announcement-trigger-number"]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'sm:w-24'
    ]))
  })
})
