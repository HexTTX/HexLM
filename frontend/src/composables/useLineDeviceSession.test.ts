import { beforeEach, describe, expect, it, vi } from 'vitest'
import api from '@/lib/axios'
import { useLineDeviceSession } from './useLineDeviceSession'

vi.mock('@/lib/axios', () => ({
  default: { get: vi.fn(), patch: vi.fn() }
}))

const mockedGet = vi.mocked(api.get)
const mockedPatch = vi.mocked(api.patch)

const response = {
  line: {
    software_id: 'sw-1',
    name: 'Demo',
    login_mode: 'account,hardkey',
    device_quota: 1,
    session_quota: null,
    reissue_ttl_seconds: null,
    rate_limit_rate: null,
    grace_window_seconds: 0,
    pin_policy: 'strict',
    free_rebind_quota: 0,
    rebind_reset_count: 1,
    rebind_reset_unit: 'month',
    rebind_overflow: 'purchase',
    rebind_cost_points: 0,
    rebind_cost_seconds: 0,
    device_overflow: 'reject',
    device_switch_count: 0,
    device_switch_unit: 'day',
    rebind_strategy: 'paid'
  },
  limits: {
    rate_limit_rate_default: 60,
    rate_limit_rate_max: 600,
    grace_window_max_seconds: 2592000,
    reissue_ttl_min_seconds: 3600,
    reissue_ttl_max_seconds: 31536000
  },
  enforced: false
}

describe('useLineDeviceSession', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockedGet.mockResolvedValue({ data: structuredClone(response) })
    mockedPatch.mockImplementation((_url: string, body: unknown) => Promise.resolve({
      data: { ...structuredClone(response), line: { ...response.line, ...(body as object) } }
    }))
  })

  it('loads the line and starts clean', async () => {
    const session = useLineDeviceSession()
    await session.load('sw-1')

    expect(mockedGet).toHaveBeenCalledWith('/lines/sw-1')
    expect(session.isDirty.value).toBe(false)
    expect(session.enforced.value).toBe(false)
  })

  it('patches only the changed keys, including explicit nulls, and becomes clean again', async () => {
    mockedGet.mockResolvedValue({ data: { ...structuredClone(response), line: { ...response.line, session_quota: 3 } } })
    const session = useLineDeviceSession()
    await session.load('sw-1')

    session.update('session_quota', null)
    session.update('device_quota', 2)
    expect(session.changedKeys.value).toEqual(['device_quota', 'session_quota'])

    await expect(session.save()).resolves.toBe(true)
    expect(mockedPatch).toHaveBeenCalledWith('/lines/sw-1', { device_quota: 2, session_quota: null })
    expect(session.isDirty.value).toBe(false)
  })

  it('skips the request when nothing changed', async () => {
    const session = useLineDeviceSession()
    await session.load('sw-1')

    await expect(session.save()).resolves.toBe(false)
    expect(mockedPatch).not.toHaveBeenCalled()
  })

  it('restores the snapshot on reset', async () => {
    const session = useLineDeviceSession()
    await session.load('sw-1')
    session.update('pin_policy', 'permit')

    session.reset()

    expect(session.draft.pin_policy).toBe('strict')
    expect(session.isDirty.value).toBe(false)
  })

  it('records a readable load error and rethrows', async () => {
    mockedGet.mockRejectedValueOnce({ response: { data: { error: '无权访问此接口' } } })
    const session = useLineDeviceSession()

    await expect(session.load('sw-1')).rejects.toBeTruthy()
    expect(session.loadError.value).toBe('无权访问此接口')
    expect(session.loading.value).toBe(false)
  })
})
