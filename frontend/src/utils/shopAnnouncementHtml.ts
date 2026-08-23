/******************************************************************************
 *  File: frontend/src/utils/shopAnnouncementHtml.ts
 *  Description: Frontend module for shopAnnouncementHtml, exporting sanitizeShopAnnouncementHTML, renderShopAnnouncementHTML, hasRenderableShopAnnouncementHTML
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

import DOMPurify from 'dompurify'

const ALLOWED_TAGS = ['p', 'br', 'strong', 'b', 'em', 'i', 'u', 's', 'del', 'ul', 'ol', 'li', 'a']
const ALLOWED_ATTR = ['href', 'title', 'target', 'rel']
const SAFE_URI = /^(?:https?:)\/\//i

const escapeHTML = (value: string): string => value
  .replace(/&/g, '&amp;')
  .replace(/</g, '&lt;')
  .replace(/>/g, '&gt;')
  .replace(/"/g, '&quot;')
  .replace(/'/g, '&#39;')

const hasHTMLMarkup = (value: string): boolean => {
  const container = document.createElement('div')
  container.innerHTML = value
  return Array.from(container.childNodes).some(node => (
    node.nodeType === Node.ELEMENT_NODE || node.nodeType === Node.COMMENT_NODE
  ))
}

const clean = (value: string): string => DOMPurify.sanitize(value, {
  ALLOWED_TAGS,
  ALLOWED_ATTR,
  ALLOW_DATA_ATTR: false,
  ALLOWED_URI_REGEXP: SAFE_URI,
})

const normalizeAnnouncementWhitespace = (container: HTMLDivElement): void => {
  const walker = document.createTreeWalker(container, NodeFilter.SHOW_TEXT)
  let node = walker.nextNode()
  while (node) {
    node.textContent = node.textContent?.replace(/\u00a0|&nbsp;/gi, ' ') ?? ''
    node = walker.nextNode()
  }
}

export function sanitizeShopAnnouncementHTML(value: string): string {
  const sanitized = clean(value)
  if (!sanitized) return ''

  const container = document.createElement('div')
  container.innerHTML = sanitized
  normalizeAnnouncementWhitespace(container)
  container.querySelectorAll('a').forEach(anchor => {
    const href = anchor.getAttribute('href') ?? ''
    try {
      const url = new URL(href)
      if ((url.protocol !== 'http:' && url.protocol !== 'https:') || !url.hostname) {
        anchor.removeAttribute('href')
        anchor.removeAttribute('target')
        anchor.removeAttribute('rel')
        return
      }
      anchor.setAttribute('target', '_blank')
      anchor.setAttribute('rel', 'noopener noreferrer')
    } catch {
      anchor.removeAttribute('href')
      anchor.removeAttribute('target')
      anchor.removeAttribute('rel')
    }
  })
  return container.innerHTML
}

export function renderShopAnnouncementHTML(value: string): string {
  const input = value.trim()
  if (!input) return ''
  if (!hasHTMLMarkup(input)) return escapeHTML(input).replace(/\r\n|\r|\n/g, '<br>')

  const sanitized = sanitizeShopAnnouncementHTML(input)
  if (!sanitized) return ''
  if (hasHTMLMarkup(sanitized)) return sanitized

  return escapeHTML(sanitized).replace(/\r\n|\r|\n/g, '<br>')
}

export function hasRenderableShopAnnouncementHTML(value: string): boolean {
  const html = sanitizeShopAnnouncementHTML(value)
  if (!html) return false
  const container = document.createElement('div')
  container.innerHTML = html
  return (container.textContent ?? '').trim() !== ''
}

export { ALLOWED_ATTR as SHOP_ANNOUNCEMENT_ALLOWED_ATTR, ALLOWED_TAGS as SHOP_ANNOUNCEMENT_ALLOWED_TAGS }
