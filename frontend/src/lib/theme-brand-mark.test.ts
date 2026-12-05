/******************************************************************************
 *  File: frontend/src/lib/theme-brand-mark.test.ts
 *  Description: Frontend module for theme-brand-mark test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-05
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import {
  HEXLM_BRAND_MARK_PATHS,
  applyBrandMarkVariant,
  buildBrandMarkDataUrl,
  buildBrandMarkSvg,
  installBrandMarkObserver,
  type ThemeBrandMarkVariant,
} from './theme-brand-mark'

const lightVariant: ThemeBrandMarkVariant = {
  accent: '#123456',
  outline: '#fefefe',
}

const darkVariant: ThemeBrandMarkVariant = {
  accent: '#abcdef',
  outline: '#101010',
}

const flushMutations = () => new Promise<void>(resolve => setTimeout(resolve, 0))

describe('theme brand mark utility', () => {
  beforeEach(() => {
    document.documentElement.className = ''
    document.documentElement.removeAttribute('data-theme')
    document.documentElement.style.removeProperty('--hexlm-brand-accent')
    document.documentElement.style.removeProperty('--hexlm-brand-outline')
    document.head.querySelector('#app-favicon')?.remove()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('builds an SVG with the requested colors, viewBox, and existing paths', () => {
    const svg = buildBrandMarkSvg(lightVariant)

    expect(svg).toContain('viewBox="40 34 120 134"')
    expect(svg).toContain(`fill="${lightVariant.accent}"`)
    expect(svg).toContain(`fill="${lightVariant.outline}"`)
    expect(svg).toContain(HEXLM_BRAND_MARK_PATHS.accent)
    expect(svg).toContain(HEXLM_BRAND_MARK_PATHS.outline)
  })

  it('builds a data URL from the shared SVG builder', () => {
    expect(buildBrandMarkDataUrl(lightVariant)).toBe(
      `data:image/svg+xml,${encodeURIComponent(buildBrandMarkSvg(lightVariant))}`,
    )
  })

  it('keeps both shared path constants identical to the static brand asset', () => {
    const source = readFileSync(resolve(process.cwd(), 'public/HexLM.svg'), 'utf8')
    const paths = [...source.matchAll(/<path[^>]*d="([^"]+)"/g)].map(match => match[1])

    expect(paths).toEqual([HEXLM_BRAND_MARK_PATHS.accent, HEXLM_BRAND_MARK_PATHS.outline])
  })

  it('writes root variables and updates an existing favicon with an encoded SVG', () => {
    const favicon = document.createElement('link')
    favicon.id = 'app-favicon'
    favicon.rel = 'icon'
    favicon.href = '/previous-favicon.svg'
    document.head.append(favicon)

    applyBrandMarkVariant(lightVariant, document.documentElement, document)

    expect(document.documentElement.style.getPropertyValue('--hexlm-brand-accent')).toBe(lightVariant.accent)
    expect(document.documentElement.style.getPropertyValue('--hexlm-brand-outline')).toBe(lightVariant.outline)

    const href = favicon.getAttribute('href')
    expect(href).toBe(buildBrandMarkDataUrl(lightVariant))
    expect(decodeURIComponent(href?.slice('data:image/svg+xml,'.length) ?? '')).toBe(buildBrandMarkSvg(lightVariant))
  })

  it('creates the favicon link when missing (such as under strict CSP blocking inline bootstrap)', () => {
    expect(document.head.querySelector('#app-favicon')).toBeNull()

    applyBrandMarkVariant(lightVariant, document.documentElement, document)

    expect(document.documentElement.style.getPropertyValue('--hexlm-brand-accent')).toBe(lightVariant.accent)
    expect(document.documentElement.style.getPropertyValue('--hexlm-brand-outline')).toBe(lightVariant.outline)

    const favicon = document.head.querySelector<HTMLLinkElement>('#app-favicon')
    expect(favicon).not.toBeNull()
    expect(favicon?.rel).toBe('icon')
    expect(favicon?.type).toBe('image/svg+xml')
    expect(favicon?.getAttribute('href')).toBe(buildBrandMarkDataUrl(lightVariant))
  })

  it('tolerates a document without head while still writing root variables', () => {
    const headlessDoc = { querySelector: () => null, head: null } as unknown as Document
    expect(() => applyBrandMarkVariant(lightVariant, document.documentElement, headlessDoc)).not.toThrow()

    expect(document.documentElement.style.getPropertyValue('--hexlm-brand-accent')).toBe(lightVariant.accent)
    expect(document.documentElement.style.getPropertyValue('--hexlm-brand-outline')).toBe(lightVariant.outline)
  })

  it('preserves the previous favicon when URL serialization fails', () => {
    const favicon = document.createElement('link')
    favicon.id = 'app-favicon'
    favicon.rel = 'icon'
    favicon.href = '/previous-favicon.svg'
    const previousHref = favicon.href
    Object.defineProperty(favicon, 'href', {
      configurable: true,
      get: () => previousHref,
      set: () => {
        throw new Error('serialization failed')
      },
    })
    document.head.append(favicon)

    expect(() => applyBrandMarkVariant(lightVariant, document.documentElement, document)).not.toThrow()
    expect(favicon.href).toBe(previousHref)
  })

  it('applies immediately and reacts only to class and data-theme mutations', async () => {
    let resolveCount = 0
    const resolveVariant = vi.fn(() => {
      resolveCount += 1
      return resolveCount === 1 ? lightVariant : darkVariant
    })

    const cleanup = installBrandMarkObserver(resolveVariant)

    expect(resolveVariant).toHaveBeenCalledTimes(1)
    expect(document.documentElement.style.getPropertyValue('--hexlm-brand-accent')).toBe(lightVariant.accent)

    document.documentElement.style.setProperty('color', 'red')
    await flushMutations()
    expect(resolveVariant).toHaveBeenCalledTimes(1)

    document.documentElement.classList.add('dark')
    await flushMutations()
    expect(resolveVariant).toHaveBeenCalledTimes(2)
    expect(document.documentElement.style.getPropertyValue('--hexlm-brand-accent')).toBe(darkVariant.accent)

    document.documentElement.dataset.theme = 'dark'
    await flushMutations()
    expect(resolveVariant).toHaveBeenCalledTimes(3)

    cleanup()
  })

  it('stops observing after idempotent cleanup', async () => {
    const resolveVariant = vi.fn(() => lightVariant)
    const cleanup = installBrandMarkObserver(resolveVariant)

    cleanup()
    cleanup()
    document.documentElement.classList.add('dark')
    document.documentElement.dataset.theme = 'dark'
    await flushMutations()

    expect(resolveVariant).toHaveBeenCalledTimes(1)
  })

  it('does nothing when document or MutationObserver is unavailable', () => {
    const resolveVariant = vi.fn(() => lightVariant)
    const originalDocument = globalThis.document
    const originalMutationObserver = globalThis.MutationObserver

    vi.stubGlobal('document', undefined)
    expect(() => installBrandMarkObserver(resolveVariant)).not.toThrow()
    expect(resolveVariant).not.toHaveBeenCalled()

    vi.stubGlobal('document', originalDocument)
    vi.stubGlobal('MutationObserver', undefined)
    expect(() => installBrandMarkObserver(resolveVariant)).not.toThrow()
    expect(resolveVariant).not.toHaveBeenCalled()

    vi.stubGlobal('document', originalDocument)
    vi.stubGlobal('MutationObserver', originalMutationObserver)
  })
})
