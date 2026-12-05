/******************************************************************************
 *  File: frontend/src/lib/theme-brand-mark.ts
 *  Description: Frontend module for theme-brand-mark, exporting ThemeBrandMarkVariant, HEXLM_BRAND_MARK_PATHS, buildBrandMarkSvg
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

export type ThemeBrandMarkVariant = {
  accent: string
  outline: string
}

export const HEXLM_BRAND_MARK_PATHS = {
  accent: 'M102.3,74.78c14.89,9.06,15.28,25.6,14.68,36.06c-0.12,2.11,2.71,2.87,3.68,1c0.96-1.85,1.78-3.78,2.44-5.76c0.95-2.84,4.67-3.47,6.48-1.09c3.33,4.37,5.12,9.73,5.08,15.23c0,18.91-15.32,34.23-34.23,34.23s-34.21-15.32-34.21-34.21C68,104.13,90.44,91.21,95.42,77.23C96.43,74.42,99.76,73.23,102.3,74.78z',
  outline: 'M99.66,164.37c-5.37,0-11.18-0.92-16.89-2.68c-6.95-2.14-13.28-5.37-18.82-9.59c-9.67-7.36-21.28-21.31-21.72-45.96c-0.05-0.9-0.34-7.43,2.18-16.1c2.44-8.4,8.1-20.55,21.21-30.7c1.27-0.99,2.93-1.31,4.55-0.88c1.83,0.48,3.42,1.87,4.15,3.62c0.79,1.89,1.72,2.16,2.07,2.2c-0.03,0-0.06,0.01-0.01,0.01h0.01c0.43-0.12,2.37-0.79,4.88-3.48c4.95-5.33,8.07-14.12,9.82-20.55c0.41-1.52,1.46-2.83,2.87-3.61c1.4-0.77,2.99-0.93,4.47-0.47c3.61,1.13,10.15,4.59,16.71,10.64c5.28,4.87,12.27,13.06,15.61,24.41c0.46,1.55-0.43,3.18-1.98,3.64c-1.55,0.46-3.18-0.43-3.64-1.98c-2.96-10.07-9.23-17.39-13.96-21.76c-6.19-5.71-11.93-8.54-14.41-9.33c-0.01,0.01-0.02,0.01-0.02,0.02C89.7,67.77,78.43,69.95,77.17,70.11c-0.68,0.08-5.66,0.45-8.25-5.76c-0.01-0.03-0.04-0.06-0.06-0.09c-9.26,7.27-15.56,16.42-18.75,27.18c-2.42,8.19-2.03,14.31-2.02,14.37c0,0.05,0.01,0.11,0.01,0.16c0.16,9.51,2.14,18.03,5.87,25.33c3.24,6.33,7.79,11.76,13.54,16.14c10.73,8.18,23.53,11.07,32.2,11.07c0.23,0,0.45,0,0.67-0.01c8.21-0.14,15.75-1.73,22.43-4.72c5.88-2.63,11.12-6.36,15.58-11.08c10.55-11.16,14.89-25.92,14.51-35.58c-0.01-0.13-0.01-0.27,0-0.41c0.7-22.7-10.68-35.31-17.52-40.82c-1.26-1.01-1.46-2.86-0.45-4.12c1.01-1.26,2.86-1.46,4.12-0.45c3.77,3.03,9.13,8.29,13.3,16.2c4.58,8.67,6.73,18.55,6.4,29.36c0.43,10.89-4.39,27.43-16.11,39.83c-4.99,5.28-10.86,9.45-17.44,12.4c-7.4,3.31-15.72,5.08-24.72,5.24C100.21,164.37,99.93,164.37,99.66,164.37z',
} as const

export function buildBrandMarkSvg(variant: ThemeBrandMarkVariant): string {
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="40 34 120 134"><path fill="${variant.accent}" d="${HEXLM_BRAND_MARK_PATHS.accent}"/><path fill="${variant.outline}" d="${HEXLM_BRAND_MARK_PATHS.outline}"/></svg>`
}

export function buildBrandMarkDataUrl(variant: ThemeBrandMarkVariant): string {
  return `data:image/svg+xml,${encodeURIComponent(buildBrandMarkSvg(variant))}`
}

export function applyBrandMarkVariant(
  variant: ThemeBrandMarkVariant,
  root: HTMLElement,
  documentRef: Document,
): void {
  if (!root?.style) {
    return
  }

  root.style.setProperty('--hexlm-brand-accent', variant.accent)
  root.style.setProperty('--hexlm-brand-outline', variant.outline)

  if (!documentRef || typeof documentRef.querySelector !== 'function') {
    return
  }

  try {
    let favicon = documentRef.querySelector<HTMLLinkElement>('#app-favicon')
    if (!favicon) {
      // Production CSP (script-src 'self') blocks the inline favicon bootstrap script,
      // so create the link element here when the app boots without one.
      if (!documentRef.head || typeof documentRef.createElement !== 'function') {
        return
      }
      favicon = documentRef.createElement('link')
      favicon.id = 'app-favicon'
      favicon.rel = 'icon'
      favicon.type = 'image/svg+xml'
      documentRef.head.appendChild(favicon)
    }

    favicon.href = buildBrandMarkDataUrl(variant)
  } catch {
    // Keep an existing favicon when DOM lookup or URL serialization fails.
  }
}

export function installBrandMarkObserver(resolveVariant: () => ThemeBrandMarkVariant): () => void {
  const noop = () => undefined

  if (typeof document === 'undefined' || typeof MutationObserver === 'undefined') {
    return noop
  }

  const root = document.documentElement
  if (!root) {
    return noop
  }

  let active = true
  let observer: MutationObserver
  try {
    observer = new MutationObserver(() => {
      if (!active) {
        return
      }
      applyBrandMarkVariant(resolveVariant(), root, document)
    })
    observer.observe(root, {
      attributes: true,
      attributeFilter: ['class', 'data-theme'],
    })
  } catch {
    return noop
  }

  applyBrandMarkVariant(resolveVariant(), root, document)

  return () => {
    if (!active) {
      return
    }
    active = false
    observer.disconnect()
  }
}
