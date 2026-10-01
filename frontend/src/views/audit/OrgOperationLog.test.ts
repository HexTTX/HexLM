import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import OrgOperationLog from './OrgOperationLog.vue'
import api from '@/lib/axios'

vi.mock('@/lib/axios', () => ({
  default: { get: vi.fn() }
}))

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return { ...actual, useDebounceFn: (fn: () => void) => fn }
})

vi.mock('@/components/ui/select', () => ({
  Select: { name: 'Select', props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], template: '<button type="button"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span />' }
}))

const mockedApiGet = vi.mocked(api.get)
const mounted: Array<ReturnType<typeof mount>> = []

function lastParams() {
  const calls = mockedApiGet.mock.calls
  return (calls[calls.length - 1]?.[1] as { params: Record<string, unknown> }).params
}

describe('OrgOperationLog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockedApiGet.mockResolvedValue({ data: { total: 2, items: [
      { log_id: 'l-1', created_at: '2026-09-28T02:00:00Z', operator_name: 'lab_admin', operator_role: 'org_admin', action: 'grant', detail: '加入名单 c-1' },
      { log_id: 'l-2', created_at: '2026-09-27T02:00:00Z', operator_name: 'owner', operator_role: 'admin', action: 'reset_password', detail: '重置共用口令 lab_shared' }
    ] } })
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
  })

  it('lists what was done to the organization and names the owner by role', async () => {
    const wrapper = mount(OrgOperationLog)
    mounted.push(wrapper)
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/org/enterprise/logs', { params: { page: 1, page_size: 20 } })
    const rows = wrapper.findAll('[data-testid="org-operation-row"]')
    expect(rows[0]!.text()).toContain('加入名单 c-1')
    expect(rows[0]!.text()).toContain('lab_admin')
    expect(rows[1]!.text()).toContain('会长')
    expect(rows[1]!.text()).not.toContain('owner')
    expect(wrapper.text()).toContain('共 2 条')
  })

  it('searches and narrows by date, and says when nothing matches', async () => {
    const wrapper = mount(OrgOperationLog)
    mounted.push(wrapper)
    await flushPromises()

    mockedApiGet.mockResolvedValue({ data: { total: 0, items: [] } })
    await wrapper.get('[data-testid="org-operation-search"]').setValue('名单')
    await flushPromises()
    expect(lastParams()).toMatchObject({ keyword: '名单', page: 1 })
    await wrapper.getComponent({ name: 'Select' }).vm.$emit('update:modelValue', 'week')
    await flushPromises()
    expect(lastParams().start_date).toBeTruthy()
    expect(lastParams().end_date).toBeTruthy()
    expect(wrapper.get('[data-testid="org-operation-empty-filtered"]').text()).toContain('没有符合条件的记录')
  })

  it('says when the organization has no records yet', async () => {
    mockedApiGet.mockResolvedValue({ data: { total: 0, items: [] } })
    const wrapper = mount(OrgOperationLog)
    mounted.push(wrapper)
    await flushPromises()

    expect(wrapper.get('[data-testid="org-operation-empty"]').text()).toContain('还没有操作记录')
  })
})
