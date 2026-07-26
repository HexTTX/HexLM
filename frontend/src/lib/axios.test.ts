import axios from 'axios'
import { readFileSync } from 'node:fs'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mockLogout = vi.fn()
const mockUpdateAccessToken = vi.fn()
const mockSetLogin = vi.fn()
const mockStore = {
  token: '',
  tokenExpiresAt: 0,
  logout: mockLogout,
  updateAccessToken: mockUpdateAccessToken,
  setLogin: mockSetLogin,
}

const mockAxiosInstance = Object.assign(vi.fn(), {
  interceptors: {
    request: { use: vi.fn() },
    response: { use: vi.fn() },
  },
  get: vi.fn(),
  post: vi.fn(),
})

vi.mock('axios', () => ({
  default: {
    create: vi.fn(() => mockAxiosInstance),
  },
}))

vi.mock('@/stores/user', () => ({
  useUserStore: () => mockStore,
}))

type PromiseSettlement =
  | { status: 'fulfilled'; value: unknown }
  | { status: 'rejected'; reason: unknown }
  | { status: 'timeout' }

function settleWithin(promise: Promise<unknown>, timeoutMs = 100): Promise<PromiseSettlement> {
  return new Promise(resolve => {
    const timeout = setTimeout(() => resolve({ status: 'timeout' }), timeoutMs)
    promise.then(
      value => {
        clearTimeout(timeout)
        resolve({ status: 'fulfilled', value })
      },
      reason => {
        clearTimeout(timeout)
        resolve({ status: 'rejected', reason })
      },
    )
  })
}

describe('api response errors', () => {
  beforeEach(() => {
    vi.resetModules()
    mockAxiosInstance.interceptors.request.use.mockClear()
    mockAxiosInstance.interceptors.response.use.mockClear()
    vi.mocked(axios.create).mockClear()
    mockLogout.mockClear()
    mockUpdateAccessToken.mockClear()
    mockSetLogin.mockClear()
    mockAxiosInstance.get.mockReset()
    mockAxiosInstance.post.mockReset()
    mockAxiosInstance.mockReset()
    mockStore.token = ''
    mockStore.tokenExpiresAt = 0
  })

  it('preserves original response data on normalized API errors', async () => {
    await import('./axios')

    const responseUse = mockAxiosInstance.interceptors.response.use
    const errorHandler = responseUse.mock.calls[0]?.[1]
    if (!errorHandler) throw new Error('Response error interceptor was not registered')

    const payload = {
      error: '应用存在关联数据，无法删除',
      details: ['存在 2 个授权用户'],
      suggestion: '删除会同步清理关联数据',
    }

    await expect(errorHandler({
      message: 'Request failed with status code 409',
      response: {
        status: 409,
        data: payload,
      },
      config: {},
    })).rejects.toEqual({
      status: 409,
      code: undefined,
      message: '应用存在关联数据，无法删除',
      data: payload,
    })
  })

  it('does not return rejected promises from async interceptors', () => {
    const source = readFileSync('src/lib/axios.ts', 'utf8')

    expect(source).not.toContain('return Promise.reject')
  })

  it('logs out and redirects when an agent account becomes inactive', async () => {
    const redirectHandler = vi.fn()
    const mod = await import('./axios')
    mod.setAuthRedirectHandler(redirectHandler)

    const responseUse = mockAxiosInstance.interceptors.response.use
    const errorHandler = responseUse.mock.calls[0]?.[1]
    if (!errorHandler) throw new Error('Response error interceptor was not registered')

    await expect(errorHandler({
      message: 'Request failed with status code 403',
      response: {
        status: 403,
        data: { error: '您的账户未激活，请联系管理员' },
      },
      config: {},
    })).rejects.toMatchObject({
      status: 403,
      message: '您的账户未激活，请联系管理员',
    })

    expect(mockLogout).toHaveBeenCalledTimes(1)
    expect(redirectHandler).toHaveBeenCalledTimes(1)
  })

  it('restores an in-memory session from the refresh cookie and verified profile', async () => {
    mockAxiosInstance.post.mockResolvedValue({ data: { access_token: 'restored-token', expires_in: 7200 } })
    mockAxiosInstance.get.mockResolvedValue({ data: { id: 'admin-1', username: 'admin', role: 'admin' } })

    const mod = await import('./axios')

    await expect(mod.restoreAuthSession()).resolves.toBe(true)
    expect(mockUpdateAccessToken).toHaveBeenCalledWith('restored-token', 7200)
    expect(mockAxiosInstance.get).toHaveBeenCalledWith('/auth/me')
    expect(mockSetLogin).toHaveBeenCalledWith(
      'restored-token',
      { id: 'admin-1', username: 'admin', role: 'admin' },
      7200,
    )
  })

  it('rejects concurrent request interceptors when an expiring token refresh fails', async () => {
    mockStore.token = 'expired-token'
    mockStore.tokenExpiresAt = Date.now()
    mockAxiosInstance.post.mockRejectedValue(new Error('refresh failed'))

    const redirectHandler = vi.fn()
    await import('./axios').then(mod => mod.setAuthRedirectHandler(redirectHandler))
    const requestInterceptorCalls = mockAxiosInstance.interceptors.request.use.mock.calls
    const requestInterceptor = requestInterceptorCalls[requestInterceptorCalls.length - 1]?.[0]
    if (!requestInterceptor) throw new Error('API request interceptor was not registered')

    const leadingRequest = requestInterceptor({ headers: {}, method: 'get' })
    const waitingRequest = requestInterceptor({ headers: {}, method: 'get' })
    const expectedError = {
      status: 401,
      code: 'TOKEN_REFRESH_FAILED',
      message: '登录已过期，请重新登录',
    }

    await expect(Promise.all([
      settleWithin(leadingRequest),
      settleWithin(waitingRequest),
    ])).resolves.toEqual([
      { status: 'rejected', reason: expectedError },
      { status: 'rejected', reason: expectedError },
    ])
    expect(mockLogout).toHaveBeenCalledTimes(1)
    expect(redirectHandler).toHaveBeenCalledTimes(1)
  })

  it('rejects concurrent 401 recoveries when the shared refresh fails', async () => {
    mockStore.token = 'expired-token'
    mockAxiosInstance.post.mockRejectedValue(new Error('refresh failed'))

    const redirectHandler = vi.fn()
    await import('./axios').then(mod => mod.setAuthRedirectHandler(redirectHandler))
    const responseInterceptorCalls = mockAxiosInstance.interceptors.response.use.mock.calls
    const responseInterceptor = responseInterceptorCalls[responseInterceptorCalls.length - 1]?.[1]
    if (!responseInterceptor) throw new Error('API response interceptor was not registered')

    const requestError = () => ({
      response: { status: 401, data: { error: 'token expired' } },
      config: { headers: {} },
    })
    const leadingRecovery = responseInterceptor(requestError())
    const waitingRecovery = responseInterceptor(requestError())
    const expectedError = {
      status: 401,
      code: 'TOKEN_REFRESH_FAILED',
      message: '登录已过期，请重新登录',
    }

    await expect(Promise.all([
      settleWithin(leadingRecovery),
      settleWithin(waitingRecovery),
    ])).resolves.toEqual([
      { status: 'rejected', reason: expectedError },
      { status: 'rejected', reason: expectedError },
    ])
    expect(mockLogout).toHaveBeenCalledTimes(1)
    expect(redirectHandler).toHaveBeenCalledTimes(1)
  })

  it('replays each concurrent 401 recovery once after a shared refresh succeeds', async () => {
    mockStore.token = 'expired-token'
    mockAxiosInstance.post.mockResolvedValue({ data: { access_token: 'fresh-token', expires_in: 7200 } })
    mockAxiosInstance.mockResolvedValue({ data: { ok: true } })

    await import('./axios')
    const responseInterceptorCalls = mockAxiosInstance.interceptors.response.use.mock.calls
    const responseInterceptor = responseInterceptorCalls[responseInterceptorCalls.length - 1]?.[1]
    if (!responseInterceptor) throw new Error('API response interceptor was not registered')

    const leadingRecovery = responseInterceptor({
      response: { status: 401, data: { error: 'token expired' } },
      config: { headers: {}, marker: 'leading' },
    })
    const waitingRecovery = responseInterceptor({
      response: { status: 401, data: { error: 'token expired' } },
      config: { headers: {}, marker: 'waiting' },
    })

    await expect(Promise.all([leadingRecovery, waitingRecovery])).resolves.toEqual([
      { data: { ok: true } },
      { data: { ok: true } },
    ])
    expect(mockAxiosInstance).toHaveBeenCalledTimes(2)
    expect(mockLogout).not.toHaveBeenCalled()
  })
})
