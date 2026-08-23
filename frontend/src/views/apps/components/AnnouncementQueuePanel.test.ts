/******************************************************************************
 *  File: frontend/src/views/apps/components/AnnouncementQueuePanel.test.ts
 *  Description: Frontend module for AnnouncementQueuePanel test, with helpers and types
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

import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import AnnouncementQueuePanel from './AnnouncementQueuePanel.vue'

const pendingTask = {
  id: 'task-1',
  title: '定时维护',
  content: '定时维护内容',
  category: 'system' as const,
  target: 'all',
  scheduled_at: '2026-05-18T10:00:00Z',
  status: 'pending' as const,
  progress: 0,
  created_at: '2026-05-17T00:00:00Z'
}

const failedTask = {
  id: 'task-2',
  title: '失败公告',
  content: '失败任务内容',
  category: 'user' as const,
  target: 'vip',
  scheduled_at: '2026-05-18T11:00:00Z',
  status: 'failed' as const,
  progress: 40,
  created_at: '2026-05-17T01:00:00Z'
}

function mountQueuePanel(overrides: Partial<InstanceType<typeof AnnouncementQueuePanel>['$props']> = {}) {
  return mount(AnnouncementQueuePanel, {
    props: {
      tasks: [pendingTask, failedTask],
      loading: false,
      error: '',
      stats: { total: 2, pending: 1, sending: 0, completed: 0, failed: 1 },
      getCountdown: () => ({ expired: false, text: '1天 10时 0分', days: 1, hours: 10, minutes: 0, seconds: 0 }),
      ...overrides
    }
  })
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function cardByText(wrapper: ReturnType<typeof mount>, text: string) {
  const card = wrapper.findAll('div')
    .filter(item => item.text().includes(text) && item.findAll('button').length > 0)
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!card) throw new Error(`Card not found: ${text}`)
  return card
}

function buttonByLabel(scope: ReturnType<typeof mount> | ReturnType<typeof cardByText>, label: string) {
  const button = scope.findAll('button').find(item => item.attributes('aria-label') === label)
  if (!button) throw new Error(`Button not found: ${label}`)
  return button
}

describe('AnnouncementQueuePanel', () => {
  it('renders task stats and emits refresh/help actions', async () => {
    const wrapper = mountQueuePanel()

    expect(wrapper.text()).toContain('定时任务队列')
    expect(wrapper.text()).toContain('定时维护')
    expect(wrapper.text()).toContain('失败公告')
    expect(wrapper.text()).toContain('1天 10时 0分')
    expect(wrapper.text()).toContain('发送失败，进度 40%')

    await buttonByText(wrapper, '刷新队列').trigger('click')
    await wrapper.find('svg.text-amber-400\\/60').trigger('click')

    expect(wrapper.emitted('refresh')).toHaveLength(1)
    expect(wrapper.emitted('show-help')).toHaveLength(1)
  })

  it('emits task operation events for pending and failed tasks', async () => {
    const wrapper = mountQueuePanel()
    const pendingCard = cardByText(wrapper, '定时维护')
    const failedCard = cardByText(wrapper, '失败公告')

    await buttonByLabel(pendingCard, '立即发送').trigger('click')
    await buttonByLabel(pendingCard, '暂停任务').trigger('click')
    await buttonByLabel(pendingCard, '取消任务').trigger('click')
    await buttonByLabel(failedCard, '重试任务').trigger('click')
    await buttonByLabel(failedCard, '取消任务').trigger('click')

    expect(wrapper.emitted('send-now')?.[0]).toEqual([pendingTask])
    expect(wrapper.emitted('pause-task')?.[0]).toEqual([pendingTask])
    expect(wrapper.emitted('cancel-task')?.[0]).toEqual([pendingTask])
    expect(wrapper.emitted('retry-task')?.[0]).toEqual([failedTask])
    expect(wrapper.emitted('cancel-task')?.[1]).toEqual([failedTask])
  })

  it('shows loading error empty and stale states', () => {
    const loadingWrapper = mountQueuePanel({ tasks: [], loading: true, stats: { total: 0, pending: 0, sending: 0, completed: 0, failed: 0 } })
    expect(loadingWrapper.text()).toContain('加载任务队列中')

    const errorWrapper = mountQueuePanel({ tasks: [], error: '网络错误', stats: { total: 0, pending: 0, sending: 0, completed: 0, failed: 0 } })
    expect(errorWrapper.text()).toContain('任务队列暂时不可用')
    expect(errorWrapper.text()).toContain('网络错误')

    const emptyWrapper = mountQueuePanel({ tasks: [], stats: { total: 0, pending: 0, sending: 0, completed: 0, failed: 0 } })
    expect(emptyWrapper.text()).toContain('暂无定时任务')

    const staleWrapper = mountQueuePanel({ error: '刷新失败' })
    expect(staleWrapper.text()).toContain('当前显示的是上次成功加载的任务队列')
    expect(staleWrapper.text()).toContain('刷新失败')
  })

  it('keeps queue cards usable in phone portrait layout', () => {
    const wrapper = mountQueuePanel()

    expect(wrapper.get('[data-testid="announcement-queue-header"]').classes()).toEqual(expect.arrayContaining([
      'flex',
      'justify-between'
    ]))
    expect(wrapper.get('[data-testid="announcement-queue-title"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'truncate'
    ]))
    expect(wrapper.get('[data-testid="announcement-queue-toolbar"]').classes()).toEqual(expect.arrayContaining([
      'flex',
      'justify-between'
    ]))
    expect(wrapper.get('[data-testid="announcement-queue-stats"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'gap-3'
    ]))
    const cards = wrapper.findAll('[data-testid="announcement-task-card-layout"]')
    expect(cards.length).toBeGreaterThan(0)
    for (const card of cards) {
      expect(card.classes()).toEqual(expect.arrayContaining([
        'flex-col',
        'sm:flex-row'
      ]))
    }
    expect(wrapper.get('[data-testid="announcement-task-title-row"]').classes()).toEqual(expect.arrayContaining([
      'flex-wrap',
      'gap-1.5'
    ]))
    expect(wrapper.get('[data-testid="announcement-task-category"]').classes()).toEqual(expect.arrayContaining([
      'ml-auto',
      'sm:ml-0'
    ]))
    expect(wrapper.get('[data-testid="announcement-task-content-row"]').classes()).toEqual(expect.arrayContaining([
      'justify-between',
      'gap-2'
    ]))
    expect(wrapper.get('[data-testid="announcement-task-mobile-target"]').classes()).toContain('sm:hidden')
    expect(wrapper.get('[data-testid="announcement-task-timing-row"]').classes()).toEqual(expect.arrayContaining([
      'justify-between',
      'sm:justify-start'
    ]))
    expect(wrapper.get('[data-testid="announcement-task-scheduled-at"]').classes()).toEqual(expect.arrayContaining(['order-1', 'sm:order-2']))
    expect(wrapper.get('[data-testid="announcement-task-countdown"]').classes()).toEqual(expect.arrayContaining(['order-2', 'sm:order-1']))
    expect(wrapper.get('[data-testid="announcement-task-meta"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'sm:flex'
    ]))
    expect(wrapper.get('[data-testid="announcement-task-actions"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-3',
      'sm:flex'
    ]))
  })
})
