import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

type ViewportListPage = {
  path: string
  query?: string
  removesLegacyLedgerTable?: boolean
}

const viewportListPages: ViewportListPage[] = [
  { path: 'audit/OperationLog.vue' },
  { path: 'audit/ScriptErrorLog.vue' },
  { path: 'audit/ActivationLog.vue' },
  { path: 'audit/CompensationRecord.vue' },
  { path: 'audit/SalesFlow.vue' },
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
  it.each(viewportListPages)('keeps only one dedicated list tree in $path', ({ path, query, removesLegacyLedgerTable }) => {
    const source = readFileSync(resolve(process.cwd(), 'src/views', path), 'utf8')

    expect(source).toContain("import { useListViewport } from '@/composables/useListViewport'")
    expect(source).toContain(`const { isDesktopListViewport } = useListViewport(${query ?? ''})`)
    expect(source).toMatch(/v-(?:else-)?if="[^"]*!isDesktopListViewport/)
    expect(source).toMatch(/v-(?:else-)?if="[^"]*isDesktopListViewport/)

    if (removesLegacyLedgerTable) {
      expect(source).not.toContain('<div v-if="records.length > 0 || loading || loadError" class="hidden">')
    }
  })
})
