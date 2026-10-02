/******************************************************************************
 *  File: frontend/src/lib/theme-favicon-bootstrap.ts
 *  Description: Frontend module for theme-favicon-bootstrap, exporting ThemeFaviconBootstrapVariant, ThemeFaviconBootstrapPayload, createThemeFaviconBootstrapPlugin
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

import type { Plugin } from 'vite'
import { THEME_PALETTES } from './theme-palettes'
import { buildBrandMarkDataUrl } from './theme-brand-mark'
import {
  GLOBAL_COLOR_SCHEME_STORAGE_KEY,
  SHOP_COLOR_SCHEME_STORAGE_KEY,
} from './color-scheme'

export interface ThemeFaviconBootstrapVariant {
  light: string
  dark: string
}

export interface ThemeFaviconBootstrapPayload {
  fallbackId: string
  palettes: Record<string, ThemeFaviconBootstrapVariant>
}

export function createThemeFaviconBootstrapPlugin(): Plugin {
  return {
    name: 'theme-favicon-bootstrap',
    transformIndexHtml: (html) => {
      const payload = {
        fallbackId: 'default',
        palettes: Object.fromEntries(
          THEME_PALETTES.map(palette => [palette.id, {
            light: buildBrandMarkDataUrl(palette.brandMark.light),
            dark: buildBrandMarkDataUrl(palette.brandMark.dark),
          }]),
        ),
      }
      const script = buildThemeFaviconBootstrapScript(payload, '/HexLM.svg')

      return html.replace(
        '<!-- theme-favicon-bootstrap -->',
        `<script data-theme-favicon-bootstrap>${script}</script>`,
      )
    },
  }
}

function serializeForScript(value: unknown): string {
  try {
    const serialized = JSON.stringify(value)
    return (serialized ?? 'null').replace(/</g, String.raw`\u003c`)
  } catch {
    return 'null'
  }
}

export function buildThemeFaviconBootstrapScript(
  payload: ThemeFaviconBootstrapPayload,
  fallbackHref: string,
): string {
  const payloadSource = serializeForScript(payload)
  const fallbackHrefSource = serializeForScript(fallbackHref)
  const globalColorSchemeStorageKeySource = serializeForScript(GLOBAL_COLOR_SCHEME_STORAGE_KEY)
  const shopColorSchemeStorageKeySource = serializeForScript(SHOP_COLOR_SCHEME_STORAGE_KEY)

  return [
    '(() => {',
    `  const payload = ${payloadSource};`,
    `  const fallbackHref = ${fallbackHrefSource};`,
    "  const safePayload = payload && typeof payload === 'object' ? payload : { fallbackId: 'default', palettes: {} };",
    "  const paletteIds = safePayload.palettes && typeof safePayload.palettes === 'object' ? Object.keys(safePayload.palettes) : [];",
    '  let storageFailed = false;',
    '  const adminPrefixes = [',
    "    '/dashboard', '/profile', '/license', '/market', '/cloud', '/agent',",
    "    '/audit', '/docs', '/system', '/apps',",
    '  ];',
    '',
    '  function resolveSurface(pathname) {',
    "    if (pathname === '/' || pathname === '/login') return 'admin';",
    "    if (pathname.startsWith('/agent-portal')) return 'agent';",
    "    if (pathname.startsWith('/shop')) return 'admin-shop';",
    '    // Buyer pages use the default palette and the system color scheme, whatever an admin chose here.',
    "    if (['/store/', '/order/', '/pay/back/'].some(prefix => pathname.startsWith(prefix))) return 'store';",
    "    if (adminPrefixes.some(prefix => pathname === prefix || pathname.startsWith(`${prefix}/`))) return 'admin';",
    '    return null;',
    '  }',
    '',
    '  function resolvePaletteId(surface) {',
    "    if (!surface || surface === 'store') return safePayload.fallbackId;",
    '    try {',
      '      const stored = window.localStorage.getItem(`hexlm-theme-palette:${surface}`);',
    '      return stored && paletteIds.includes(stored) ? stored : safePayload.fallbackId;',
    '    } catch {',
    '      storageFailed = true;',
    '      return safePayload.fallbackId;',
    '    }',
    '  }',
    '',
    '  function systemMode() {',
    '    try {',
    "      return window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';",
    '    } catch {',
    "      return 'light';",
    '    }',
    '  }',
    '',
    '  function resolveMode(surface) {',
    "    if (surface === 'store') return systemMode();",
    `    const storageKey = surface === 'admin-shop' ? ${shopColorSchemeStorageKeySource} : ${globalColorSchemeStorageKeySource};`,
    '    try {',
    '      const stored = window.localStorage.getItem(storageKey);',
    "      if (stored === 'dark' || stored === 'light') return stored;",
    '    } catch {',
    '      storageFailed = true;',
    '      // Fall through to the system preference.',
    '    }',
    '    try {',
    "      return window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';",
    '    } catch {',
    "      return 'light';",
    '    }',
    '  }',
    '',
    '  function setFavicon(href) {',
    "    const head = document.head;",
    '    if (!head) return;',
    "    let favicon = document.getElementById('app-favicon');",
    "    if (!favicon || favicon.tagName.toLowerCase() !== 'link') {",
    "      favicon = document.createElement('link');",
    "      favicon.id = 'app-favicon';",
    "      favicon.rel = 'icon';",
    "      favicon.type = 'image/svg+xml';",
    '      head.appendChild(favicon);',
    '    }',
    "    favicon.setAttribute('href', href);",
    '  }',
    '',
    '  try {',
    "    const pathname = typeof window !== 'undefined' && window.location ? window.location.pathname : '';",
    '    const id = resolvePaletteId(resolveSurface(pathname));',
    '    const mode = resolveMode(resolveSurface(pathname));',
    '    const palette = safePayload.palettes[id] || safePayload.palettes[safePayload.fallbackId];',
    '    const root = document.documentElement;',
    '    paletteIds.forEach(paletteId => root.classList.remove(`theme-${paletteId}`));',
    '    root.dataset.theme = id;',
    '    root.classList.add(`theme-${id}`);',
    "    root.classList.toggle('dark', mode === 'dark');",
    '    const href = storageFailed || !palette ? fallbackHref : palette[mode];',
    '    setFavicon(typeof href === \'string\' && href ? href : fallbackHref);',
    '  } catch {',
    '    try {',
    '      setFavicon(fallbackHref);',
    '    } catch {',
    '      // Keep the bootstrap non-blocking when the document is unavailable.',
    '    }',
    '  }',
    '})();',
  ].join('\n')
}
