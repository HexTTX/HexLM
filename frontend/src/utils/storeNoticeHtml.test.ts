import { describe, expect, it } from 'vitest'
import { isStoreNoticeWebAddress, sanitizeStoreNoticeHTML, storeNoticeTextLength } from './storeNoticeHtml'

describe('store notice HTML', () => {
  it('keeps the small formatting and drops everything else', () => {
    const clean = sanitizeStoreNoticeHTML('<p><strong>售后</strong>&nbsp;说明</p><script>alert(1)</script><img src=x onerror=alert(2)>'
      + '<a href="javascript:alert(3)" onclick="alert(4)">坏链接</a><ul><li>一</li></ul><h1>大标题</h1>')

    expect(clean).toContain('<p><strong>售后</strong> 说明</p>')
    expect(clean).toContain('<ul><li>一</li></ul>')
    expect(clean).toContain('大标题')
    for (const gone of ['script', '<img', 'onerror', 'onclick', 'javascript:', '<h1']) {
      expect(clean).not.toContain(gone)
    }
  })

  it('opens web links in a new window without a referrer', () => {
    const clean = sanitizeStoreNoticeHTML('<a href="https://example.com/help" target="_self">帮助</a>')
    expect(clean).toBe('<a href="https://example.com/help" target="_blank" rel="noopener noreferrer">帮助</a>')
    expect(isStoreNoticeWebAddress('https://example.com')).toBe(true)
    expect(isStoreNoticeWebAddress('ftp://example.com')).toBe(false)
    expect(isStoreNoticeWebAddress('/relative')).toBe(false)
  })

  it('counts what a buyer reads the way the server does', () => {
    expect(storeNoticeTextLength('<p>  a &amp; b  </p>')).toBe(5)
    expect(storeNoticeTextLength('<p>七天</p><p>可退</p>')).toBe(4)
    expect(storeNoticeTextLength('<p>😀</p>')).toBe(1)
    expect(storeNoticeTextLength('<p><br></p>')).toBe(0)
  })
})
