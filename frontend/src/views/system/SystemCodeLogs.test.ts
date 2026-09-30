import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { CodeLog } from '@/types/codeLog'
import SystemCodeLogs from './SystemCodeLogs.vue'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn() }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn() } }))

const mockedGet = vi.mocked(api.get)

const sent: CodeLog = {
  log_id: 'l1', created_at: '2026-10-01T02:55:18Z', app_id: 'app-1', app_name: '绘图工坊', purpose: 'signup', channel: 'sms',
  sender_name: '主短信', contact_masked: '138****8000', result: 'sent', reason: '',
}
const failed: CodeLog = { ...sent, log_id: 'l2', channel: 'email', sender_name: '主邮箱', contact_masked: 'a***@example.com', result: 'failed', reason: '535 auth failed' }
const skipped: CodeLog = { ...sent, log_id: 'l3', purpose: 'recover', channel: 'email', sender_name: '', contact_masked: 'n***@example.com', result: 'skipped' }

function respond(items: CodeLog[] = [sent, failed, skipped]) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/system/code-logs/stats') return { data: { sms: 12, email: 30, failed: 2 } }
    return { data: { items, total: items.length } }
  })
}

async function mountPage() {
  const wrapper = mount(SystemCodeLogs, {
    global: { stubs: { Teleport: true, CompactDesktopRefreshButton: true } },
  })
  await flushPromises()
  return wrapper
}

describe('SystemCodeLogs', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    useAppStore().apps = [{ app_id: 'app-1', name: '绘图工坊' }] as never
    respond()
  })

  it('lists the owner\'s code requests with their results and counts the last 30 days', async () => {
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/system/code-logs', { params: expect.objectContaining({ page: 1, page_size: 20 }) })
    expect(mockedGet).toHaveBeenCalledWith('/system/code-logs/stats', { params: { app_id: undefined } })
    const rows = wrapper.findAll('[data-testid="code-log-row"]')
    expect(rows).toHaveLength(3)
    expect(rows.map(row => row.get('[data-testid="code-log-result"]').text())).toEqual(['已发送', '发送失败', '未发送'])
    expect(rows[1]!.get('[data-testid="code-log-reason"]').text()).toBe('535 auth failed')
    expect(rows[2]!.get('[data-testid="code-log-skipped-note"]').text()).toContain('查无此号或没验证过')
    expect(wrapper.get('[data-testid="code-logs-stats"]').text()).toContain('近 30 天 短信 12 条 · 邮件 30 条 · 失败 2 条')
  })

  it('finds a contact only by its complete value', async () => {
    const wrapper = await mountPage()
    mockedGet.mockClear()

    await wrapper.get('[data-testid="code-logs-contact"]').setValue('138')
    await wrapper.get('form').trigger('submit')
    expect(toast.warning).toHaveBeenCalledWith('请输入完整的邮箱或手机号')
    expect(mockedGet).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="code-logs-contact"]').setValue('+86 138 0013 8000')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mockedGet).toHaveBeenCalledWith('/system/code-logs', { params: expect.objectContaining({ contact: '+86 138 0013 8000', page: 1 }) })
  })

  it('says whether nothing was ever sent or nothing matches', async () => {
    respond([])
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="code-logs-empty"]').text()).toContain('还没有发过验证码')

    await wrapper.get('[data-testid="code-logs-contact"]').setValue('amy@example.com')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[data-testid="code-logs-empty"]').text()).toContain('没有符合条件的记录')
  })

  it('shows an error card with a retry when the log cannot be read', async () => {
    mockedGet.mockImplementation(async (url: string) => {
      if (url === '/system/code-logs/stats') throw { status: 500, message: 'down' }
      throw { status: 500, message: 'down' }
    })
    const wrapper = await mountPage()
    expect(wrapper.text()).toContain('发码记录暂时不可用')
    expect(wrapper.get('[data-testid="code-logs-stats"]').text()).toContain('近 30 天统计暂时读不到')
  })
})
