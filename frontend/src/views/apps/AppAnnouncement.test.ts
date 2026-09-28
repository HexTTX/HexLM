/******************************************************************************
 *  File: frontend/src/views/apps/AppAnnouncement.test.ts
 *  Description: Frontend module for AppAnnouncement test, with helpers and types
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
import { markRaw } from 'vue'
import AppAnnouncement from './AppAnnouncement.vue'
import AnnouncementHelpDialog from './components/AnnouncementHelpDialog.vue'
import AnnouncementHistoryPanel from './components/AnnouncementHistoryPanel.vue'
import AnnouncementPublishPanel from './components/AnnouncementPublishPanel.vue'
import AnnouncementQueuePanel from './components/AnnouncementQueuePanel.vue'
import AnnouncementTemplateDialog from './components/AnnouncementTemplateDialog.vue'
import api from '@/lib/axios'

const routerMocks = vi.hoisted(() => ({
  route: { query: {} as Record<string, string> },
  push: vi.fn()
}))

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  paused: vi.fn(),
  enabled: vi.fn(),
  disabled: vi.fn(),
  deleted: vi.fn(),
  processing: vi.fn()
}

vi.mock('vue-router', () => ({
  useRoute: () => routerMocks.route,
  useRouter: () => ({
    push: routerMocks.push
  })
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    delete: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/tabs', () => ({
  Tabs: { template: '<div v-bind="$attrs"><slot /></div>' },
  TabsContent: { template: '<section v-bind="$attrs"><slot /></section>' },
  TabsList: { template: '<div v-bind="$attrs"><span class="hexlm-tabs-indicator" /><slot /></div>' },
  TabsTrigger: { template: '<button type="button" v-bind="$attrs"><slot /></button>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<button type="button"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiDelete = vi.mocked(api.delete)

const appInfo = {
  app_id: 'app-1',
  name: 'Dragon App',
  status: 'active'
}

const announcements = [
  {
    id: 'ann-1',
    title: '维护通知',
    content: '系统维护内容',
    category: 'system',
    target_users: 'all',
    priority: 1,
    status: 'sent',
    pinned: false,
    view_count: 12,
    created_at: '2026-05-17T00:00:00Z'
  },
  {
    id: 'ann-2',
    title: '版本预告',
    content: '即将发布新版',
    category: 'user',
    target_users: 'vip',
    priority: 1,
    status: 'scheduled',
    pinned: false,
    view_count: 0,
    created_at: '2026-05-18T00:00:00Z'
  }
]

const scheduledTasks = [
  {
    id: 'task-1',
    title: '定时维护',
    content: '定时维护内容',
    category: 'system',
    target: 'all',
    scheduled_at: '2026-05-18T10:00:00Z',
    status: 'pending',
    progress: 0,
    created_at: '2026-05-17T00:00:00Z'
  },
  {
    id: 'task-2',
    title: '暂停公告',
    content: '暂停任务内容',
    category: 'user',
    target: 'vip',
    scheduled_at: '2026-05-19T10:00:00Z',
    status: 'paused',
    progress: 0,
    created_at: '2026-05-17T01:00:00Z'
  },
  {
    id: 'task-4',
    title: '立即发送任务',
    content: '立即发送任务内容',
    category: 'system',
    target: 'all',
    scheduled_at: '2026-05-19T12:00:00Z',
    status: 'pending',
    progress: 0,
    created_at: '2026-05-17T01:30:00Z'
  },
  {
    id: 'task-3',
    title: '失败公告',
    content: '失败任务内容',
    category: 'user',
    target: 'online',
    scheduled_at: '2026-05-20T10:00:00Z',
    status: 'failed',
    progress: 40,
    created_at: '2026-05-17T02:00:00Z'
  },
  {
    id: 'task-5',
    title: '取消失败任务',
    content: '取消失败任务内容',
    category: 'user',
    target: 'online',
    scheduled_at: '2026-05-20T12:00:00Z',
    status: 'failed',
    progress: 20,
    created_at: '2026-05-17T03:00:00Z'
  }
]

async function mountAppAnnouncement() {
  const wrapper = mount(AppAnnouncement, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function mockAnnouncementResponses() {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/apps/app-1') {
      return Promise.resolve({ data: { ...appInfo } })
    }
    if (url === '/apps/app-1/announcements') {
      return Promise.resolve({ data: { items: announcements.map(item => ({ ...item })) } })
    }
    if (url === '/apps/app-1/announcements/tasks') {
      return Promise.resolve({ data: { items: scheduledTasks.map(item => ({ ...item })) } })
    }
    if (url === '/announcements/tasks/task-1') {
      return Promise.resolve({ data: { status: 'completed', progress: 100 } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function inputByPlaceholder(wrapper: ReturnType<typeof mount>, text: string) {
  return wrapper.findAll('input').find(item => item.attributes('placeholder') === text)
}

function textareaByPlaceholder(wrapper: ReturnType<typeof mount>, text: string) {
  return wrapper.findAll('textarea').find(item => item.attributes('placeholder') === text)
}

function cardByText(wrapper: ReturnType<typeof mount>, ...texts: string[]) {
  const card = wrapper.findAll('div')
    .filter(item => texts.every(text => item.text().includes(text)) && item.findAll('button').length > 0)
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!card) throw new Error(`Card not found: ${texts.join(', ')}`)
  return card
}

function exactElementByText(wrapper: ReturnType<typeof mount>, selector: string, text: string) {
  const element = wrapper.findAll(selector)
    .filter(item => item.text().trim() === text)
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!element) throw new Error(`Element not found: ${text}`)
  return element
}

async function fillAnnouncementForm(wrapper: ReturnType<typeof mount>) {
  await inputByPlaceholder(wrapper, '输入公告标题...')!.setValue('测试公告')
  await textareaByPlaceholder(wrapper, '输入公告内容...')!.setValue('测试公告内容')
}

describe('AppAnnouncement', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-17T00:00:00Z'))
    document.body.innerHTML = ''
    routerMocks.route.query = { id: 'app-1' }
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockAnnouncementResponses()
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('redirects to dashboard overview when app id is missing', async () => {
    routerMocks.route.query = {}

    await mountAppAnnouncement()

    expect(routerMocks.push).toHaveBeenCalledWith('/dashboard/overview')
    expect(mockedApiGet).not.toHaveBeenCalledWith('/apps/app-1')
  })

  it('loads app info announcements and scheduled tasks', async () => {
    const wrapper = await mountAppAnnouncement()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1')
    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1/announcements')
    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1/announcements/tasks')
    expect(wrapper.text()).toContain('公告管理: Dragon App')
    expect(wrapper.text()).toContain('app-1')
    expect(wrapper.text()).toContain('维护通知')
    expect(wrapper.text()).toContain('定时维护')
  })

  it('keeps announcement shell usable in phone portrait layout', async () => {
    const wrapper = await mountAppAnnouncement()

    expect(wrapper.get('[data-testid="announcement-heading-group"]').classes()).toEqual(expect.arrayContaining([
      'sm:inline-grid',
      'sm:grid-cols-1'
    ]))
    expect(wrapper.get('[data-testid="announcement-identity"]').classes()).toEqual(expect.arrayContaining([
      'flex-row',
      'gap-2',
      'sm:w-full'
    ]))
    expect(wrapper.get('[data-testid="announcement-title-row"]').classes()).toEqual(expect.arrayContaining([
      'flex-1',
      'min-w-0'
    ]))
    expect(wrapper.get('[data-testid="announcement-title"]').classes()).toEqual(expect.arrayContaining([
      'min-w-0',
      'truncate'
    ]))
    expect(wrapper.get('[data-testid="announcement-app-id"]').classes()).toEqual(expect.arrayContaining([
      'shrink-0',
      'truncate'
    ]))
    expect(wrapper.get('[data-testid="announcement-tabs-scroll"]').classes()).toContain('overflow-x-auto')
    expect(wrapper.get('[data-testid="announcement-tabs-list"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-4',
      'w-full'
    ]))
    expect(wrapper.get('section[value="publish"]').classes()).not.toContain('sm:mt-4')
    expect(wrapper.get('[data-testid="announcement-footer-status"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'sm:flex'
    ]))
  })

  it('shows warning when title or content is missing', async () => {
    const wrapper = await mountAppAnnouncement()

    await exactButtonByText(wrapper, '立即发送').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请填写公告标题和内容')
    expect(mockedApiPost).not.toHaveBeenCalledWith('announcements', expect.anything())
  })

  it('sends announcement immediately with payload and refreshes history', async () => {
    const wrapper = await mountAppAnnouncement()
    mockedApiGet.mockClear()

    await fillAnnouncementForm(wrapper)
    await exactButtonByText(wrapper, '立即发送').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('announcements', expect.objectContaining({
      app_id: 'app-1',
      title: '测试公告',
      content: '测试公告内容',
      category: 'user',
      target_users: 'all',
      status: 'published',
      expires_at: '',
      trigger_type: ''
    }))
    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1/announcements')
    expect(toast.success).toHaveBeenCalledWith('公告已发送')
  })

  it('shows send error and restores action when announcement creation fails', async () => {
    const wrapper = await mountAppAnnouncement()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '公告创建失败' } } })
    mockedApiGet.mockClear()

    await fillAnnouncementForm(wrapper)
    await exactButtonByText(wrapper, '立即发送').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('announcements', expect.objectContaining({
      app_id: 'app-1',
      title: '测试公告',
      content: '测试公告内容',
      status: 'published'
    }))
    expect(toast.error).toHaveBeenCalledWith('公告创建失败')
    expect(toast.success).not.toHaveBeenCalledWith('公告已发送')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(exactButtonByText(wrapper, '立即发送').attributes('disabled')).toBeUndefined()
  })

  it('validates scheduled time and sends scheduled announcement', async () => {
    const wrapper = await mountAppAnnouncement()

    await fillAnnouncementForm(wrapper)
    await wrapper.findAll('div').find(item => item.text().trim() === '定时发送')!.trigger('click')
    await exactButtonByText(wrapper, '设置定时').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请选择定时发送时间')
    expect(mockedApiPost).not.toHaveBeenCalledWith('announcements', expect.anything())

    mockedApiGet.mockClear()
    await wrapper.get('input[type="datetime-local"]').setValue('2026-05-18T10:30')
    await exactButtonByText(wrapper, '设置定时').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/announcements/tasks', expect.objectContaining({
      app_id: 'app-1',
      title: '测试公告',
      scheduled_at: '2026-05-18T10:30',
      category: 'user'
    }))
    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1/announcements/tasks')
    expect(toast.success).toHaveBeenCalledWith('已添加到任务队列')
  })

  it('creates trigger announcement rule with trigger payload', async () => {
    const wrapper = await mountAppAnnouncement()
    mockedApiGet.mockClear()

    await fillAnnouncementForm(wrapper)
    await exactElementByText(wrapper, 'div', '触发发送').trigger('click')
    await exactButtonByText(wrapper, '创建触发规则').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('announcements', expect.objectContaining({
      app_id: 'app-1',
      title: '测试公告',
      content: '测试公告内容',
      status: 'published',
      expires_at: '',
      trigger_type: 'login',
      trigger_value: 7,
      idle_minutes: 30
    }))
    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1/announcements')
    expect(toast.success).toHaveBeenCalledWith('触发规则已创建')
  })

  it('filters and deletes announcement history', async () => {
    const wrapper = await mountAppAnnouncement()

    expect(wrapper.text()).toContain('维护通知')
    expect(wrapper.text()).toContain('版本预告')

    await inputByPlaceholder(wrapper, '搜索公告标题或内容...')!.setValue('维护')
    await flushPromises()

    expect(wrapper.text()).toContain('维护通知')
    expect(wrapper.text()).not.toContain('版本预告')

    await wrapper.get('button[aria-label="删除公告"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确定要对 维护通知 公告执行删除操作')
    expect(mockedApiDelete).not.toHaveBeenCalled()

    await exactButtonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/announcements/ann-1')
    expect(toast.deleted).toHaveBeenCalledWith('公告已删除')
    expect(wrapper.text()).not.toContain('维护通知')
  })

  it('filters announcement history by sent and scheduled status', async () => {
    const wrapper = await mountAppAnnouncement()

    await wrapper.get('[data-testid="announcement-history-filter-chip-scheduled"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('版本预告')
    expect(wrapper.text()).not.toContain('维护通知')

    await wrapper.get('[data-testid="announcement-history-filter-chip-sent"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('维护通知')
    expect(wrapper.text()).not.toContain('版本预告')
  })

  it('runs scheduled task operations', async () => {
    const wrapper = await mountAppAnnouncement()

    const sendTask = cardByText(wrapper, '立即发送任务', '等待中')
    await sendTask.findAll('button').filter(item => item.text().trim() === '')[0]!.trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/announcements/tasks/task-4/send')
    expect(toast.success).toHaveBeenCalledWith('"立即发送任务" 发送完成')
    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1/announcements/tasks')

    const pendingTask = cardByText(wrapper, '定时维护', '等待中')
    await pendingTask.findAll('button').filter(item => item.text().trim() === '')[1]!.trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/announcements/tasks/task-1/pause')
    expect(toast.paused).toHaveBeenCalledWith('任务已暂停')

    const pausedTask = cardByText(wrapper, '暂停公告', '已暂停')
    await pausedTask.findAll('button').filter(item => item.text().trim() === '')[1]!.trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/announcements/tasks/task-2/resume')
    expect(toast.enabled).toHaveBeenCalledWith('任务已恢复')

    const failedTask = cardByText(wrapper, '失败公告', '失败')
    await failedTask.findAll('button').filter(item => item.text().trim() === '')[0]!.trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/announcements/tasks/task-3/retry')
    expect(toast.processing).toHaveBeenCalledWith('任务已重新加入队列')

    const cancelTask = cardByText(wrapper, '取消失败任务', '失败')
    await cancelTask.findAll('button').filter(item => item.text().trim() === '')[1]!.trigger('click')
    await flushPromises()
    expect(mockedApiDelete).toHaveBeenCalledWith('/announcements/tasks/task-5')
    expect(toast.disabled).toHaveBeenCalledWith('任务已取消')
  })

  it('clears the countdown timer when unmounted', async () => {
    const wrapper = await mountAppAnnouncement()

    const sendTask = cardByText(wrapper, '立即发送任务', '等待中')
    await sendTask.findAll('button').filter(item => item.text().trim() === '')[0]!.trigger('click')
    await flushPromises()

    expect(vi.getTimerCount()).toBeGreaterThan(0)

    wrapper.unmount()

    expect(vi.getTimerCount()).toBe(0)
  })

  it('keeps cached lists and shows stale alerts when refresh fails', async () => {
    const wrapper = await mountAppAnnouncement()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps/app-1/announcements') {
        return Promise.reject(new Error('announcements refresh failed'))
      }
      if (url === '/apps/app-1/announcements/tasks') {
        return Promise.reject(new Error('tasks refresh failed'))
      }
      return Promise.resolve({ data: {} })
    })

    await buttonByText(wrapper, '刷新历史').trigger('click')
    await flushPromises()
    await buttonByText(wrapper, '刷新队列').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的公告历史')
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的任务队列')
    expect(wrapper.text()).toContain('维护通知')
    expect(wrapper.text()).toContain('定时维护')
    expect(toast.error).toHaveBeenCalledWith('公告历史加载失败，请稍后重试')
    expect(toast.error).toHaveBeenCalledWith('任务队列加载失败，请稍后重试')
  })

  it('applies announcement template with parameters', async () => {
    const wrapper = await mountAppAnnouncement()

    await buttonByText(wrapper, '系统维护').trigger('click')
    expect(wrapper.get('label[for="announcement-param-日期"]').attributes('for')).toBe('announcement-param-日期')
    expect(wrapper.get('#announcement-param-日期-date').attributes('aria-label')).toBe('日期日期')
    expect(wrapper.get('#announcement-param-时间-time').attributes('aria-label')).toBe('时间时间')
    await wrapper.findAll('input[type="date"]')[0]!.setValue('2026-05-18')
    await wrapper.findAll('input[type="time"]')[0]!.setValue('10:30')
    await exactButtonByText(wrapper, '应用模板').trigger('click')
    await flushPromises()

    expect(toast.success).toHaveBeenCalledWith('模板已应用')
    expect((inputByPlaceholder(wrapper, '输入公告标题...')!.element as HTMLInputElement).value).toBe('系统维护通知')
    expect((textareaByPlaceholder(wrapper, '输入公告内容...')!.element as HTMLTextAreaElement).value).toContain('2026-05-18')
    expect((textareaByPlaceholder(wrapper, '输入公告内容...')!.element as HTMLTextAreaElement).value).toContain('10:30')
  })

  it('keeps template dialog parameter updates in parent-owned state', async () => {
    const template = {
      name: '版本更新',
      title: '新版本发布通知',
      content: '版本号：{版本号}',
      category: 'user' as const
    }
    const wrapper = mount(AnnouncementTemplateDialog, {
      props: {
        open: true,
        template,
        params: { 版本号: '' },
        previewContent: '版本号：{版本号}',
        durationOptions: ['10分钟']
      }
    })

    await inputByPlaceholder(wrapper, '请输入版本号')!.setValue('3.5.0')
    await exactButtonByText(wrapper, '应用模板').trigger('click')

    expect(wrapper.emitted('update:params')?.[0]).toEqual([{ 版本号: '3.5.0' }])
    expect(wrapper.emitted('apply')).toHaveLength(1)
  })

  it('emits help dialog pagination updates from the extracted dialog', async () => {
    const wrapper = mount(AnnouncementHelpDialog, {
      props: {
        open: true,
        title: '发送设置说明',
        content: ['第一条说明', '第二条说明'],
        paged: true,
        currentIndex: 0
      }
    })

    expect(wrapper.text()).toContain('发送设置说明')
    expect(wrapper.text()).toContain('(1/2)')
    expect(wrapper.text()).toContain('第一条说明')

    await exactButtonByText(wrapper, '下一条').trigger('click')

    expect(wrapper.emitted('update:current-index')?.[0]).toEqual([1])
  })

  it('emits queue panel refresh and task operation events', async () => {
    const task = {
      id: 'task-queue-1',
      title: '队列任务',
      content: '队列任务内容',
      category: 'system' as const,
      target: 'all',
      scheduled_at: '2026-05-18T10:00:00Z',
      status: 'pending' as const,
      progress: 0,
      created_at: '2026-05-17T00:00:00Z'
    }
    const wrapper = mount(AnnouncementQueuePanel, {
      props: {
        tasks: [task],
        loading: false,
        error: '',
        stats: { total: 1, pending: 1, sending: 0, completed: 0, failed: 0 },
        getCountdown: () => ({ expired: false, text: '1天 10时 0分', days: 1, hours: 10, minutes: 0, seconds: 0 })
      }
    })

    expect(wrapper.text()).toContain('定时任务队列')
    expect(wrapper.text()).toContain('队列任务')

    await buttonByText(wrapper, '刷新队列').trigger('click')
    await wrapper.findAll('button').filter(item => item.text().trim() === '')[0]!.trigger('click')

    expect(wrapper.emitted('refresh')).toHaveLength(1)
    expect(wrapper.emitted('send-now')?.[0]).toEqual([task])
  })

  it('emits history panel filter and delete events', async () => {
    const announcement = {
      id: 'ann-history-1',
      title: '历史公告',
      content: '历史公告内容',
      category: 'marketing',
      target_users: 'all',
      priority: 1,
      status: 'sent',
      pinned: false,
      view_count: 3,
      created_at: '2026-05-17T00:00:00Z'
    }
    const wrapper = mount(AnnouncementHistoryPanel, {
      props: {
        announcements: [announcement],
        filteredAnnouncements: [announcement],
        loading: false,
        error: '',
        search: '',
        filter: 'all'
      }
    })

    expect(wrapper.text()).toContain('公告历史')
    expect(wrapper.text()).toContain('历史公告')
    expect(wrapper.text()).toContain('营销公告')

    expect(wrapper.get('[data-testid="announcement-history-toolbar"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'sm:flex-row'
    ]))
    expect(wrapper.get('#announcement-history-search').attributes('aria-label')).toBe('搜索公告标题或内容')
    expect(wrapper.get('#announcement-history-search').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="announcement-history-filter-row"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-[minmax(0,1fr)_auto]'
    ]))
    const historyFilterTabs = wrapper.get('[data-testid="announcement-history-filter-tabs"]')
    expect(historyFilterTabs.classes()).toEqual(expect.arrayContaining([
      'hexlm-filter-tabs-list',
      'grid',
      'w-full',
      'grid-cols-3',
      'sm:inline-flex',
      'sm:w-auto'
    ]))
    expect(historyFilterTabs.find('.hexlm-tabs-indicator').exists()).toBe(true)
    expect(wrapper.get('[data-testid="announcement-history-card-layout"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'sm:flex-row'
    ]))
    expect(wrapper.get('[data-testid="announcement-history-category"]').classes()).toEqual(expect.arrayContaining([
      'ml-auto',
      'sm:ml-0'
    ]))
    expect(wrapper.get('[data-testid="announcement-history-meta"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-2',
      'sm:flex'
    ]))
    expect(wrapper.get('[data-testid="announcement-history-target"]').classes()).toEqual(expect.arrayContaining(['order-1', 'sm:order-2']))
    expect(wrapper.get('[data-testid="announcement-history-views"]').classes()).toEqual(expect.arrayContaining(['order-2', 'sm:order-3', 'justify-end']))
    expect(wrapper.get('[data-testid="announcement-history-time"]').classes()).toEqual(expect.arrayContaining(['order-3', 'col-span-2', 'sm:order-1', 'justify-center']))

    await inputByPlaceholder(wrapper, '搜索公告标题或内容...')!.setValue('历史')
    await wrapper.get('[data-testid="announcement-history-filter-chip-scheduled"]').trigger('click')
    await wrapper.findAll('button').filter(item => item.text().trim() === '')[0]!.trigger('click')

    expect(wrapper.emitted('update:search')?.[0]).toEqual(['历史'])
    expect(wrapper.emitted('update:filter')?.[0]).toEqual(['scheduled'])
    expect(wrapper.emitted('delete-request')?.[0]).toEqual([announcement])
  })

  it('emits publish panel form and action events', async () => {
    const template = {
      name: '系统维护',
      title: '系统维护通知',
      content: '维护内容',
      category: 'system' as const
    }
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
    const testIcon = markRaw({ template: '<span />' })
    const wrapper = mount(AnnouncementPublishPanel, {
      props: {
        form,
        categoryOptions: [
          { value: 'user', label: '用户公告', desc: '登录后显示', icon: testIcon },
          { value: 'system', label: '系统公告', desc: '启动时显示', icon: testIcon }
        ],
        templates: [template],
        targetOptions: [
          { value: 'all', label: '全部用户' },
          { value: 'version', label: '指定版本' }
        ],
        triggerOptions: [
          { value: 'login', label: '用户登录时', desc: '用户每次登录触发' },
          { value: 'idle', label: '空闲时推送', desc: '用户无操作一段时间后' }
        ],
        sendModeAnimation: '',
        sending: false
      }
    })

    expect(wrapper.text()).toContain('公告内容')
    expect(wrapper.text()).toContain('发送设置')

    await inputByPlaceholder(wrapper, '输入公告标题...')!.setValue('发布面板标题')
    await textareaByPlaceholder(wrapper, '输入公告内容...')!.setValue('发布面板内容')
    await exactElementByText(wrapper, 'div', '系统公告启动时显示').trigger('click')
    await exactButtonByText(wrapper, '系统维护').trigger('click')
    await exactElementByText(wrapper, 'div', '定时发送').trigger('click')
    await exactButtonByText(wrapper, '立即发送').trigger('click')
    await wrapper.findAll('svg').filter(item => item.classes().includes('text-amber-400/60'))[0]!.trigger('click')

    expect(wrapper.emitted('update:form')?.[0]).toEqual([{ ...form, title: '发布面板标题' }])
    expect(wrapper.emitted('update:form')?.[1]).toEqual([{ ...form, content: '发布面板内容' }])
    expect(wrapper.emitted('update:form')?.[2]).toEqual([{ ...form, category: 'system' }])
    expect(wrapper.emitted('open-template')?.[0]).toEqual([template])
    expect(wrapper.emitted('switch-send-mode')?.[0]).toEqual(['scheduled'])
    expect(wrapper.emitted('submit')?.length).toBe(1)
    expect(wrapper.emitted('show-help')?.[0]).toEqual(['content'])
  })

  it('shows error states when app announcements or tasks fail', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps/app-1') {
        return Promise.resolve({ data: { ...appInfo } })
      }
      if (url === '/apps/app-1/announcements') {
        return Promise.reject(new Error('announcements failed'))
      }
      if (url === '/apps/app-1/announcements/tasks') {
        return Promise.reject(new Error('tasks failed'))
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountAppAnnouncement()

    expect(wrapper.text()).toContain('公告历史暂时不可用')
    expect(wrapper.text()).toContain('公告历史加载失败，请稍后重试')
    expect(wrapper.text()).toContain('任务队列暂时不可用')
    expect(wrapper.text()).toContain('任务队列加载失败，请稍后重试')
  })

  it('shows toast when app info loading fails', async () => {
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps/app-1') {
        return Promise.reject(new Error('app failed'))
      }
      return Promise.resolve({ data: {} })
    })

    await mountAppAnnouncement()

    expect(toast.error).toHaveBeenCalledWith('获取应用信息失败')
  })
})
