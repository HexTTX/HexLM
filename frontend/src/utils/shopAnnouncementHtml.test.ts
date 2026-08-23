/******************************************************************************
 *  File: frontend/src/utils/shopAnnouncementHtml.test.ts
 *  Description: Frontend module for shopAnnouncementHtml test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { describe, expect, it } from 'vitest'
import { hasRenderableShopAnnouncementHTML, renderShopAnnouncementHTML, sanitizeShopAnnouncementHTML } from './shopAnnouncementHtml'

describe('shopAnnouncementHtml', () => {
  it('keeps allowed formatting and removes unsafe markup', () => {
    const html = sanitizeShopAnnouncementHTML('<p><strong>通知</strong></p><script>alert(1)</script><a href="javascript:alert(1)" onclick="alert(2)">链接</a>')
    expect(html).toContain('<p><strong>通知</strong></p>')
    expect(html).not.toContain('script')
    expect(html).not.toContain('onclick')
    expect(html).not.toContain('javascript:')
  })

  it('adds safe external link attributes', () => {
    const html = sanitizeShopAnnouncementHTML('<a href="https://example.com/support">联系客服</a>')
    expect(html).toContain('href="https://example.com/support"')
    expect(html).toContain('target="_blank"')
    expect(html).toContain('rel="noopener noreferrer"')
  })

  it('renders legacy plain text safely', () => {
    const html = renderShopAnnouncementHTML('第一行\n第二行 <script>alert(1)</script>')
    expect(html).toContain('<br>')
    expect(html).not.toContain('<script>')
    expect(hasRenderableShopAnnouncementHTML(html)).toBe(true)
  })

  it('recognizes empty markup as empty content', () => {
    expect(hasRenderableShopAnnouncementHTML('<p><br></p>')).toBe(false)
    expect(hasRenderableShopAnnouncementHTML('<p>正文</p>')).toBe(true)
  })
})
