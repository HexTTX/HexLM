import { describe, expect, it } from 'vitest'
import { formatHttpErrorResponse, getErrorMessage, getErrorStatus } from './errors'

describe('getErrorMessage', () => {
  it('uses non-empty string errors directly', () => {
    expect(getErrorMessage('直接错误', '默认错误')).toBe('直接错误')
  })

  it('prefers response error and message fields over generic message', () => {
    expect(getErrorMessage({
      response: { data: { error: '响应错误', message: '响应消息' } },
      message: '通用错误'
    }, '默认错误')).toBe('响应错误')

    expect(getErrorMessage({
      response: { data: { message: '响应消息' } },
      message: '通用错误'
    }, '默认错误')).toBe('响应消息')
  })

  it('uses string response data and generic message when available', () => {
    expect(getErrorMessage({ response: { data: '服务端字符串错误' } }, '默认错误')).toBe('服务端字符串错误')
    expect(getErrorMessage({ message: '通用错误' }, '默认错误')).toBe('通用错误')
  })

  it('falls back for blank or unknown errors', () => {
    expect(getErrorMessage('', '默认错误')).toBe('默认错误')
    expect(getErrorMessage({ response: { data: { error: '   ' } } }, '默认错误')).toBe('默认错误')
    expect(getErrorMessage(null, '默认错误')).toBe('默认错误')
  })
})

describe('getErrorStatus', () => {
  it('returns response status for HTTP-like errors', () => {
    expect(getErrorStatus({ response: { status: 404 } })).toBe(404)
  })

  it('returns undefined for non HTTP-like errors', () => {
    expect(getErrorStatus('错误')).toBeUndefined()
    expect(getErrorStatus({})).toBeUndefined()
  })
})

describe('formatHttpErrorResponse', () => {
  it('formats response errors', () => {
    expect(JSON.parse(formatHttpErrorResponse({
      response: {
        status: 500,
        statusText: 'Internal Server Error',
        data: { message: '服务器错误' }
      }
    }))).toEqual({
      status: 500,
      statusText: 'Internal Server Error',
      data: { message: '服务器错误' }
    })
  })

  it('formats network request errors', () => {
    expect(JSON.parse(formatHttpErrorResponse({ request: {} }))).toEqual({
      error: '网络错误',
      message: '无法连接到服务器，请检查后端服务是否运行'
    })
  })

  it('formats generic and unknown errors', () => {
    expect(JSON.parse(formatHttpErrorResponse({ message: '通用错误' }))).toEqual({
      error: '请求错误',
      message: '通用错误'
    })

    expect(JSON.parse(formatHttpErrorResponse(123))).toEqual({
      error: '请求错误',
      message: '未知错误'
    })
  })
})
