/******************************************************************************
 *  File: frontend/src/lib/appearance-first-paint.test.ts
 *  Description: Frontend module for appearance-first-paint test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-01
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const indexPath = resolve(process.cwd(), 'index.html')

class DeferredImage {
  onload: (() => void) | null = null
  onerror: (() => void) | null = null
  private value = ''

  set src(value: string) {
    this.value = value
  }

  get src(): string {
    return this.value
  }
}

let images: DeferredImage[] = []

function runFirstPaintBootstrap(path: string): boolean {
  window.history.replaceState(null, '', path)

  const source = readFileSync(indexPath, 'utf8')
  const script = source.match(/<script data-appearance-bootstrap>([\s\S]*?)<\/script>/)?.[1]
  if (!script) return false

  new Function(script)()
  return true
}

describe('appearance first-paint bootstrap', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.removeAttribute('data-appearance-background')
    document.documentElement.removeAttribute('data-appearance-style')
    document.documentElement.style.removeProperty('--appearance-background-image')
    images = []
    vi.stubGlobal('Image', class extends DeferredImage {
      constructor() {
        super()
        images.push(this)
      }
    })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('does not use the void operator for image decoding', () => {
    const source = readFileSync(indexPath, 'utf8')

    expect(source).not.toContain('void image.decode')
  })

  it('reserves the theme favicon bootstrap before the static no-script fallback', () => {
    const source = readFileSync(indexPath, 'utf8')

    expect(source).toContain('<!-- theme-favicon-bootstrap -->')
    expect(source).toContain('<noscript>')
    expect(source).toContain('<link rel="icon" type="image/svg+xml" href="/HexLM.svg" />')
    expect(source).not.toContain('<link id="app-favicon" rel="icon" type="image/svg+xml" href="/HexLM.svg" />')
  })

  it('does not use an admin page title as the static document fallback', () => {
    const source = readFileSync(indexPath, 'utf8')

    expect(source).toContain('<title>HexLM</title>')
    expect(source).not.toContain('<title>HexLM - 管理后台</title>')
  })

  it.each([
    ['/agent-portal/dashboard', 'HexLM - 代理后台'],
    ['/dashboard/overview', 'HexLM - 管理后台'],
  ])('sets %s document title before Vue mounts', (path, title) => {
    expect(runFirstPaintBootstrap(path)).toBe(true)
    expect(document.title).toBe(title)
  })

  it.each([
    ['/dashboard/overview', 'admin', 'https://example.com/admin-wallpaper.jpg'],
    ['/agent-portal/dashboard', 'agent', 'https://example.com/agent-wallpaper.jpg'],
    ['/shop/example', 'admin-shop', 'https://example.com/shop-wallpaper.jpg'],
  ])('waits for the %s background image before revealing the application shell', (path, surface, url) => {
    localStorage.setItem(`hexlm-appearance:${surface}`, JSON.stringify({
      background: { kind: 'url', url },
    }))

    expect(runFirstPaintBootstrap(path)).toBe(true)
    expect(document.documentElement.dataset.appearanceBackground).toBe('pending')
    expect(document.documentElement.style.getPropertyValue('--appearance-background-image')).toBe(`url(${JSON.stringify(url)})`)
    expect(images).toHaveLength(1)

    images[0]!.onload?.()

    expect(document.documentElement.dataset.appearanceBackground).toBe('ready')
  })

  it.each(['/store/stOwner7xKp2mQ9wRt', '/order/puAbCdEfGh23456789'])('keeps an admin\'s stored appearance off the buyer page %s', (path) => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({
      background: { kind: 'url', url: 'https://example.com/admin-wallpaper.jpg' }, visualStyle: 'simple',
    }))

    expect(runFirstPaintBootstrap(path)).toBe(true)
    expect(document.title).toBe('网店')
    expect(document.documentElement.dataset.appearanceBackground).toBeUndefined()
    expect(document.documentElement.dataset.appearanceStyle).toBeUndefined()
    expect(images).toHaveLength(0)
  })

  it('marks a local background as pending before the application mounts', () => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({
      background: { kind: 'local', assetId: 'wallpaper-asset' },
    }))

    expect(runFirstPaintBootstrap('/dashboard/overview')).toBe(true)
    expect(document.documentElement.dataset.appearanceBackground).toBe('pending')
  })

  it('restores simple style for the public shop before Vue mounts', () => {
    localStorage.setItem('hexlm-appearance:admin-shop', JSON.stringify({ visualStyle: 'simple' }))

    expect(runFirstPaintBootstrap('/shop/example')).toBe(true)
    expect(document.documentElement.dataset.appearanceStyle).toBe('simple')
  })

  it('falls back to dynamic style for malformed or missing records', () => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: 'nope' }))

    expect(runFirstPaintBootstrap('/dashboard/overview')).toBe(true)
    expect(document.documentElement.dataset.appearanceStyle).toBe('dynamic')
  })
})
