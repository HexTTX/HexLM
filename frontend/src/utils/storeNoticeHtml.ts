import DOMPurify from 'dompurify'

// The formatting a store notice keeps; the server sanitizes on save with
// the same list, and every page that shows a notice sanitizes again before rendering it.
const ALLOWED_TAGS = ['p', 'br', 'strong', 'b', 'em', 'i', 'u', 's', 'del', 'ul', 'ol', 'li', 'a']
const ALLOWED_ATTR = ['href', 'target', 'rel']
const SAFE_URI = /^(?:https?:)\/\//i

function webAddress(href: string): boolean {
  try {
    const url = new URL(href)
    return (url.protocol === 'http:' || url.protocol === 'https:') && url.hostname !== ''
  } catch {
    return false
  }
}

/** Keeps only the notice's formatting; links open in a new window without a referrer. */
export function sanitizeStoreNoticeHTML(value: string): string {
  const sanitized = DOMPurify.sanitize(value, { ALLOWED_TAGS, ALLOWED_ATTR, ALLOW_DATA_ATTR: false, ALLOWED_URI_REGEXP: SAFE_URI })
  if (!sanitized) return ''
  const container = document.createElement('div')
  container.innerHTML = sanitized
  const walker = document.createTreeWalker(container, NodeFilter.SHOW_TEXT)
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    node.textContent = node.textContent?.replace(/ /g, ' ') ?? ''
  }
  container.querySelectorAll('a').forEach(anchor => {
    if (webAddress(anchor.getAttribute('href') ?? '')) {
      anchor.setAttribute('target', '_blank')
      anchor.setAttribute('rel', 'noopener noreferrer')
      return
    }
    anchor.removeAttribute('href')
    anchor.removeAttribute('target')
    anchor.removeAttribute('rel')
  })
  return container.innerHTML
}

/** Counts the characters a buyer reads, the way the server does: markup left out, ends trimmed. */
export function storeNoticeTextLength(value: string): number {
  const container = document.createElement('div')
  container.innerHTML = sanitizeStoreNoticeHTML(value)
  return [...(container.textContent ?? '').trim()].length
}

export { webAddress as isStoreNoticeWebAddress }
