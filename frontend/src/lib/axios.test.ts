import axios from 'axios'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mockLogout = vi.fn()
const mockUpdateAccessToken = vi.fn()

const mockAxiosInstance = {
  interceptors: {
    request: { use: vi.fn() },
    response: { use: vi.fn() },
  },
}

vi.mock('axios', () => ({
  default: {
    create: vi.fn(() => mockAxiosInstance),
  },
}))

vi.mock('@/stores/user', () => ({
  useUserStore: () => ({
    token: '',
    logout: mockLogout,
    updateAccessToken: mockUpdateAccessToken,
  }),
}))

describe('api response errors', () => {
  beforeEach(() => {
    vi.resetModules()
    mockAxiosInstance.interceptors.request.use.mockClear()
    mockAxiosInstance.interceptors.response.use.mockClear()
    vi.mocked(axios.create).mockClear()
    mockLogout.mockClear()
    mockUpdateAccessToken.mockClear()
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
})
