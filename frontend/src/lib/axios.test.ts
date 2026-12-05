/******************************************************************************
 *  File: frontend/src/lib/axios.test.ts
 *  Description: Frontend module for axios test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-29
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import axios from 'axios'
import { readFileSync } from 'node:fs'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mockLogout = vi.fn()
const mockUpdateAccessToken = vi.fn()
const mockSetLogin = vi.fn()
const mockToastError = vi.fn()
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

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({ error: mockToastError }),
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
    mockToastError.mockClear()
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

  it('rejects concurrent request interceptors without logging out when the backend is unreachable', async () => {
    mockStore.token = 'expired-token'
    mockStore.tokenExpiresAt = Date.now()
    mockAxiosInstance.post.mockRejectedValue(new Error('network down'))

    const redirectHandler = vi.fn()
    await import('./axios').then(mod => mod.setAuthRedirectHandler(redirectHandler))
    const requestInterceptorCalls = mockAxiosInstance.interceptors.request.use.mock.calls
    const requestInterceptor = requestInterceptorCalls[requestInterceptorCalls.length - 1]?.[0]
    if (!requestInterceptor) throw new Error('API request interceptor was not registered')

    const leadingRequest = requestInterceptor({ headers: {}, method: 'get' })
    const waitingRequest = requestInterceptor({ headers: {}, method: 'get' })
    const expectedError = {
      status: 0,
      code: 'NETWORK_ERROR',
      message: '网络错误，请检查连接',
    }

    await expect(Promise.all([
      settleWithin(leadingRequest),
      settleWithin(waitingRequest),
    ])).resolves.toEqual([
      { status: 'rejected', reason: expectedError },
      { status: 'rejected', reason: expectedError },
    ])
    // 后端不可达不是认证失败：保留登录态，不登出、不跳转。
    expect(mockLogout).not.toHaveBeenCalled()
    expect(redirectHandler).not.toHaveBeenCalled()
  })

  it('logs out and redirects when the expiring token refresh fails with an auth error', async () => {
    mockStore.token = 'expired-token'
    mockStore.tokenExpiresAt = Date.now()
    mockAxiosInstance.post.mockRejectedValue({
      message: 'Request failed with status code 401',
      response: { status: 401, data: { error: 'token expired' } },
      config: {},
    })

    const redirectHandler = vi.fn()
    await import('./axios').then(mod => mod.setAuthRedirectHandler(redirectHandler))
    const requestInterceptorCalls = mockAxiosInstance.interceptors.request.use.mock.calls
    const requestInterceptor = requestInterceptorCalls[requestInterceptorCalls.length - 1]?.[0]
    if (!requestInterceptor) throw new Error('API request interceptor was not registered')

    const expectedError = {
      status: 401,
      code: 'TOKEN_REFRESH_FAILED',
      message: '登录已过期，请重新登录',
    }

    await expect(settleWithin(requestInterceptor({ headers: {}, method: 'get' })))
      .resolves.toEqual({ status: 'rejected', reason: expectedError })
    expect(mockLogout).toHaveBeenCalledTimes(1)
    expect(redirectHandler).toHaveBeenCalledTimes(1)
  })

  it('rejects concurrent 401 recoveries without logging out when the backend is unreachable', async () => {
    mockStore.token = 'expired-token'
    mockAxiosInstance.post.mockRejectedValue(new Error('network down'))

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
      status: 0,
      code: 'NETWORK_ERROR',
      message: '网络错误，请检查连接',
    }

    await expect(Promise.all([
      settleWithin(leadingRecovery),
      settleWithin(waitingRecovery),
    ])).resolves.toEqual([
      { status: 'rejected', reason: expectedError },
      { status: 'rejected', reason: expectedError },
    ])
    // 后端不可达不是认证失败：保留登录态，不登出、不跳转。
    expect(mockLogout).not.toHaveBeenCalled()
    expect(redirectHandler).not.toHaveBeenCalled()
  })

  it('keeps the session when session restore fails due to a network error', async () => {
    mockAxiosInstance.post.mockRejectedValue(new Error('network down'))

    const mod = await import('./axios')

    await expect(mod.restoreAuthSession()).resolves.toBe(false)
    expect(mockLogout).not.toHaveBeenCalled()
  })

  it('treats network failures and 5xx responses as backend down for pingBackend', async () => {
    mockAxiosInstance.get.mockRejectedValueOnce(new Error('network down'))
    const mod = await import('./axios')

    // 网络层失败 → 不可达
    await expect(mod.pingBackend()).resolves.toBe(false)

    // 经反向代理 / 开发代理，后端不可达表现为 5xx → 不可达
    mockAxiosInstance.get.mockRejectedValueOnce({ response: { status: 500, data: {} } })
    await expect(mod.pingBackend()).resolves.toBe(false)
    mockAxiosInstance.get.mockRejectedValueOnce({ response: { status: 502, data: {} } })
    await expect(mod.pingBackend()).resolves.toBe(false)

    // 后端有明确响应（4xx）→ 在线
    mockAxiosInstance.get.mockRejectedValueOnce({ response: { status: 404, data: {} } })
    await expect(mod.pingBackend()).resolves.toBe(true)
  })

  it('normalizes canceled requests without reporting a network toast', async () => {
    await import('./axios')
    const responseUse = mockAxiosInstance.interceptors.response.use
    const errorHandler = responseUse.mock.calls[responseUse.mock.calls.length - 1]?.[1]
    if (!errorHandler) throw new Error('API response error interceptor was not registered')

    await expect(errorHandler({
      code: 'ERR_CANCELED',
      name: 'CanceledError',
      message: 'canceled',
      config: {},
    })).rejects.toEqual({
      status: 0,
      code: 'ERR_CANCELED',
      message: '请求已取消',
    })
    expect(mockToastError).not.toHaveBeenCalled()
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

  it('logs out and redirects when authApi response interceptor normalizes 401/403 from /auth/refresh', async () => {
    for (const status of [401, 403]) {
      vi.resetModules()
      mockAxiosInstance.interceptors.request.use.mockClear()
      mockAxiosInstance.interceptors.response.use.mockClear()
      mockLogout.mockClear()
      mockAxiosInstance.post.mockReset()
      mockStore.token = 'expired-token'
      mockStore.tokenExpiresAt = Date.now()

      const redirectHandler = vi.fn()
      const mod = await import('./axios')
      mod.setAuthRedirectHandler(redirectHandler)

      const authResponseError = mockAxiosInstance.interceptors.response.use.mock.calls[0]?.[1]
      const apiResponseError = mockAxiosInstance.interceptors.response.use.mock.calls[1]?.[1]
      if (!authResponseError || !apiResponseError) throw new Error('Interceptors not registered')

      // Pipe /auth/refresh failure through the REAL authApi response interceptor
      mockAxiosInstance.post.mockImplementationOnce(() => authResponseError({
        message: `Request failed with status code ${status}`,
        response: { status, data: { error: 'refresh token expired' } },
        config: { headers: {}, method: 'post', url: '/auth/refresh' },
      }))

      await expect(apiResponseError({
        response: { status: 401, data: { error: 'access expired' } },
        config: { headers: {}, method: 'get', url: '/apps' },
      })).rejects.toEqual({
        status: 401,
        code: 'TOKEN_REFRESH_FAILED',
        message: '登录已过期，请重新登录',
      })
      expect(mockLogout).toHaveBeenCalledTimes(1)
      expect(redirectHandler).toHaveBeenCalledTimes(1)
    }
  })

  it('logs out cleanly when authApi response interceptor normalizes 401/403/500 from /auth/me during restoreAuthSession', async () => {
    for (const status of [401, 403, 500]) {
      vi.resetModules()
      mockAxiosInstance.interceptors.request.use.mockClear()
      mockAxiosInstance.interceptors.response.use.mockClear()
      mockLogout.mockClear()
      mockUpdateAccessToken.mockClear()
      mockAxiosInstance.post.mockReset()
      mockAxiosInstance.get.mockReset()
      mockStore.token = ''
      mockStore.tokenExpiresAt = 0

      const mod = await import('./axios')
      const authResponseError = mockAxiosInstance.interceptors.response.use.mock.calls[0]?.[1]
      if (!authResponseError) throw new Error('authApi response interceptor not registered')

      mockAxiosInstance.post.mockResolvedValueOnce({ data: { access_token: 'fresh-token', expires_in: 7200 } })
      mockAxiosInstance.get.mockImplementationOnce(() => authResponseError({
        message: `Request failed with status code ${status}`,
        response: { status, data: { error: `me failed ${status}` } },
        config: { headers: {}, method: 'get', url: '/auth/me' },
      }))

      await expect(mod.restoreAuthSession()).resolves.toBe(false)
      expect(mockLogout).toHaveBeenCalledTimes(1)
    }
  })

  it('preserves 400 and 500 business errors from a retried request after refresh succeeds', async () => {
    for (const [status, message] of [[400, '参数校验失败'], [500, '服务端异常']] as const) {
      vi.resetModules()
      mockAxiosInstance.interceptors.request.use.mockClear()
      mockAxiosInstance.interceptors.response.use.mockClear()
      mockLogout.mockClear()
      mockAxiosInstance.post.mockReset()
      mockAxiosInstance.mockReset()
      mockStore.token = 'expired-token'

      const redirectHandler = vi.fn()
      const mod = await import('./axios')
      mod.setAuthRedirectHandler(redirectHandler)
      const apiResponseError = mockAxiosInstance.interceptors.response.use.mock.calls[1]?.[1]
      if (!apiResponseError) throw new Error('api response interceptor not registered')

      mockAxiosInstance.post.mockResolvedValueOnce({ data: { access_token: 'fresh-token', expires_in: 7200 } })
      // Simulate the retried api(originalRequest) rejecting through api's response interceptor
      mockAxiosInstance.mockImplementationOnce((retryConfig) => apiResponseError({
        message: `Request failed with status code ${status}`,
        response: { status, data: { error: message } },
        config: retryConfig,
      }))

      await expect(apiResponseError({
        response: { status: 401, data: { error: 'token expired' } },
        config: { headers: {}, method: 'post', url: '/orders' },
      })).rejects.toEqual({
        status,
        code: undefined,
        message,
        data: { error: message },
      })
      expect(mockLogout).not.toHaveBeenCalled()
      expect(redirectHandler).not.toHaveBeenCalled()
    }
  })

  it('releases refresh lock before replaying so a concurrent 401 during retry settles cleanly', async () => {
    mockStore.token = 'expired-token'
    mockAxiosInstance.post
      .mockResolvedValueOnce({ data: { access_token: 'fresh-1', expires_in: 7200 } })
      .mockResolvedValueOnce({ data: { access_token: 'fresh-2', expires_in: 7200 } })

    let resolveFirstRetry!: (value: { data: { request: string } }) => void
    mockAxiosInstance
      .mockImplementationOnce(() => new Promise(resolve => {
        resolveFirstRetry = resolve
      }))
      .mockResolvedValueOnce({ data: { request: 'second' } })

    await import('./axios')
    const apiResponseError = mockAxiosInstance.interceptors.response.use.mock.calls[1]?.[1]
    if (!apiResponseError) throw new Error('api response interceptor not registered')

    const firstRecovery = apiResponseError({
      response: { status: 401, data: { error: 'token expired' } },
      config: { headers: {}, url: '/first' },
    })

    // Wait until refresh #1 has settled and first retry is in flight
    await vi.waitFor(() => expect(resolveFirstRetry).toBeTypeOf('function'))

    // A second 401 arrives while first retry is still pending: must NOT hang forever
    const secondRecovery = apiResponseError({
      response: { status: 401, data: { error: 'token expired' } },
      config: { headers: {}, url: '/second' },
    })

    await expect(settleWithin(secondRecovery)).resolves.toEqual({
      status: 'fulfilled',
      value: { data: { request: 'second' } },
    })

    resolveFirstRetry({ data: { request: 'first' } })
    await expect(settleWithin(firstRecovery)).resolves.toEqual({
      status: 'fulfilled',
      value: { data: { request: 'first' } },
    })
  })

  it('does not loop or self-deadlock when a retried request returns 401 again', async () => {
    mockStore.token = 'expired-token'
    mockAxiosInstance.post.mockResolvedValueOnce({ data: { access_token: 'still-rejected-token', expires_in: 7200 } })

    const redirectHandler = vi.fn()
    const mod = await import('./axios')
    mod.setAuthRedirectHandler(redirectHandler)
    const apiResponseError = mockAxiosInstance.interceptors.response.use.mock.calls[1]?.[1]
    if (!apiResponseError) throw new Error('api response interceptor not registered')

    // Replayed request returns 401 again and re-enters the real api response interceptor
    mockAxiosInstance.mockImplementationOnce((retryConfig) => apiResponseError({
      message: 'Request failed with status code 401',
      response: { status: 401, data: { error: 'session revoked' } },
      config: retryConfig,
    }))

    const outcome = await settleWithin(apiResponseError({
      response: { status: 401, data: { error: 'token expired' } },
      config: { headers: {}, url: '/apps' },
    }))

    expect(outcome).toEqual({
      status: 'rejected',
      reason: {
        status: 401,
        code: undefined,
        message: 'session revoked',
        data: { error: 'session revoked' },
      },
    })
    expect(mockAxiosInstance.post).toHaveBeenCalledTimes(1)
    expect(mockLogout).toHaveBeenCalledTimes(1)
    expect(redirectHandler).toHaveBeenCalledTimes(1)
  })

  it('attaches X-CSRF-Token on authApi non-GET requests and retries once on missing or invalid CSRF errors', async () => {
    localStorage.setItem('csrf_token', 'stale-csrf')
    mockStore.token = 'active-token'

    await import('./axios')
    const authRequestInterceptor = mockAxiosInstance.interceptors.request.use.mock.calls[0]?.[0]
    const authResponseError = mockAxiosInstance.interceptors.response.use.mock.calls[0]?.[1]
    const apiResponseError = mockAxiosInstance.interceptors.response.use.mock.calls[1]?.[1]
    if (!authRequestInterceptor || !authResponseError || !apiResponseError) {
      throw new Error('Expected interceptors to be registered')
    }

    const postConfig = authRequestInterceptor({ method: 'post', headers: {} })
    expect(postConfig.headers['X-CSRF-Token']).toBe('stale-csrf')
    expect(postConfig.headers.Authorization).toBe('Bearer active-token')

    const getConfig = authRequestInterceptor({ method: 'get', headers: {} })
    expect(getConfig.headers['X-CSRF-Token']).toBeUndefined()

    // authApi retries on CSRF validation failure
    mockAxiosInstance.mockResolvedValueOnce({ data: { ok: true } })
    const authRetryConfig = { method: 'put', url: '/auth/me', headers: {} as Record<string, string> }
    await expect(authResponseError({
      response: { status: 403, data: { error: 'CSRF token 验证失败', csrf_token: 'fresh-csrf-1' } },
      config: authRetryConfig,
    })).resolves.toEqual({ data: { ok: true } })
    expect(localStorage.getItem('csrf_token')).toBe('fresh-csrf-1')
    expect(authRetryConfig.headers['X-CSRF-Token']).toBe('fresh-csrf-1')

    // api retries on both missing and validation-failed CSRF errors, at most once
    mockAxiosInstance.mockResolvedValueOnce({ data: { ok: 'missing-recovered' } })
    const missingConfig = { method: 'post', url: '/apps', headers: {} as Record<string, string> }
    await expect(apiResponseError({
      response: { status: 403, data: { error: '缺少 CSRF token', csrf_token: 'fresh-csrf-2' } },
      config: missingConfig,
    })).resolves.toEqual({ data: { ok: 'missing-recovered' } })
    expect(localStorage.getItem('csrf_token')).toBe('fresh-csrf-2')

    // Second 403 on an already-retried request stops retrying to avoid infinite loops
    mockAxiosInstance.mockImplementationOnce((retryConfig) => apiResponseError({
      message: 'Request failed with status code 403',
      response: { status: 403, data: { error: 'CSRF token 验证失败', csrf_token: 'fresh-csrf-3' } },
      config: retryConfig,
    }))
    const loopConfig = { method: 'post', url: '/apps', headers: {} as Record<string, string> }
    await expect(apiResponseError({
      response: { status: 403, data: { error: 'CSRF token 验证失败', csrf_token: 'fresh-csrf-3' } },
      config: loopConfig,
    })).rejects.toMatchObject({
      status: 403,
      message: 'CSRF token 验证失败',
    })
  })
})
