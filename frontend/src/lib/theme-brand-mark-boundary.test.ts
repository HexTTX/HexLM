/******************************************************************************
 *  File: frontend/src/lib/theme-brand-mark-boundary.test.ts
 *  Description: Frontend module for theme-brand-mark-boundary test, with helpers and types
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

import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const targetFiles = [
  'src/layout/MainLayout.vue',
  'src/layout/AgentLayout.vue',
  'src/views/Login.vue',
  'src/views/Install.vue',
  'src/views/system/SystemAbout.vue',
  'src/views/market/PaymentChannelEdit.vue',
  'src/views/apps/components/AppInfoFooterBar.vue',
]

describe('theme brand mark entry-point boundary', () => {
  it('uses the shared component instead of fixed green brand paths', () => {
    for (const relativePath of targetFiles) {
      const source = readFileSync(resolve(process.cwd(), relativePath), 'utf8')

      expect(source, relativePath).toContain('HexLMBrandMark')
      expect(source, relativePath).not.toContain('fill="#33A95B"')
    }
  })

  it('keeps public brand test ids on the shared component callers', () => {
    expect(readFileSync(resolve(process.cwd(), 'src/views/Login.vue'), 'utf8')).toContain('data-testid="login-brand-icon"')
    expect(readFileSync(resolve(process.cwd(), 'src/views/Install.vue'), 'utf8')).toContain('data-testid="install-brand-icon"')
  })

  it('keeps the static favicon fallback on the canonical Sage accent', () => {
    const source = readFileSync(resolve(process.cwd(), 'public/HexLM.svg'), 'utf8')

    expect(source).toContain('.brand{fill:hsl(160 84% 33%);}')
    expect(source).not.toContain('#33A95B')
  })

  it('uses the shared accent variable for every branded LM label', () => {
    for (const relativePath of targetFiles) {
      const source = readFileSync(resolve(process.cwd(), relativePath), 'utf8')

      expect(source, relativePath).toContain('text-hexlm-brand-accent')
      expect(source, relativePath).not.toContain('text-emerald-500 dark:text-emerald-400">LM')
      expect(source, relativePath).not.toContain('text-emerald-500">LM')
    }
  })

  it('keeps public copyright branding on the inherited text color', () => {
    for (const relativePath of ['src/views/Login.vue', 'src/views/Install.vue']) {
      const source = readFileSync(resolve(process.cwd(), relativePath), 'utf8')

      expect(source, relativePath).toContain('© 2025 HexLM')
      expect(source, relativePath).not.toContain('© 2025 Hex<span class="text-hexlm-brand-accent">LM</span>')
    }
  })
})
