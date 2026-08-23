/******************************************************************************
 *  File: frontend/src/views/listViewportMounting.test.ts
 *  Description: Frontend module for listViewportMounting test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-24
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

type ViewportListPage = {
  path: string
  query?: string
  viewport?: 'list' | 'wide'
  removesLegacyLedgerTable?: boolean
}

const viewportListPages: ViewportListPage[] = [
  { path: 'audit/OperationLog.vue', viewport: 'wide' },
  { path: 'audit/ScriptErrorLog.vue', viewport: 'wide' },
  { path: 'audit/ActivationLog.vue', viewport: 'wide' },
  { path: 'audit/CompensationRecord.vue' },
  { path: 'audit/SalesFlow.vue', viewport: 'wide' },
  { path: 'cloud/CloudFunctions.vue' },
  { path: 'cloud/CloudPush.vue' },
  { path: 'cloud/CloudStorage.vue' },
  { path: 'market/ProductList.vue' },
  { path: 'market/PaymentChannel.vue' },
  { path: 'market/OrderList.vue' },
  { path: 'agent/AgentList.vue' },
  { path: 'agent/AgentSupply.vue' },
  { path: 'agent/AgentLedger.vue', removesLegacyLedgerTable: true },
  { path: 'agent/AgentAudit.vue' },
  { path: 'system/SystemAccountManagement.vue', query: "'(min-width: 768px)'" },
]

describe('management list viewport mounting', () => {
  it.each(viewportListPages)('keeps only one dedicated list tree in $path', ({ path, query, viewport = 'list', removesLegacyLedgerTable }) => {
    const source = readFileSync(resolve(process.cwd(), 'src/views', path), 'utf8')

    if (viewport === 'wide') {
      expect(source).toContain("import { useAdminViewport } from '@/composables/useAdminViewport'")
      expect(source).toMatch(/const\s*{[^}]*isWideDesktopViewport[^}]*}\s*=\s*useAdminViewport\(\)/)
      expect(source).toMatch(/v-(?:else-)?if="[^"]*!isWideDesktopViewport/)
      expect(source).toMatch(/v-(?:else-)?if="[^"]*isWideDesktopViewport/)
    } else {
      expect(source).toContain("import { useListViewport } from '@/composables/useListViewport'")
      expect(source).toContain(`const { isDesktopListViewport } = useListViewport(${query ?? ''})`)
      expect(source).toMatch(/v-(?:else-)?if="[^"]*!isDesktopListViewport/)
      expect(source).toMatch(/v-(?:else-)?if="[^"]*isDesktopListViewport/)
    }

    if (removesLegacyLedgerTable) {
      expect(source).not.toContain('<div v-if="records.length > 0 || loading || loadError" class="hidden">')
    }
  })
})
