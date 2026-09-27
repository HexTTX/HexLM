/******************************************************************************
 *  File: frontend/src/lib/content-surface-boundary.test.ts
 *  Description: Frontend module for content-surface-boundary test, with helpers and types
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
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

const srcRoot = join(__dirname, '..')

const batchTwoSurfaces = [
  'views/agent/AgentAudit.vue',
  'views/agent/AgentLedger.vue',
  'views/agent/AgentList.vue',
  'views/agent/AgentSupply.vue',
  'views/license/CardList.vue',
  'views/license/EndUserDetail.vue',
  'views/license/EndUserList.vue',
  'views/license/SessionMonitor.vue',
  'views/license/UserList.vue',
  'views/market/OrderList.vue',
  'views/market/PaymentChannel.vue',
  'views/market/PaymentChannelAdd.vue',
  'views/market/PaymentChannelEdit.vue',
  'views/market/ProductList.vue',
]

const batchThreeSurfaces = [
  'views/cloud/CloudConfig.vue',
  'views/cloud/CloudFunctions.vue',
  'views/cloud/CloudPush.vue',
  'views/cloud/CloudStorage.vue',
]

const batchFourAppsDocsSurfaces = [
  'views/apps/components/AnnouncementHistoryPanel.vue',
  'views/apps/components/AnnouncementPublishPanel.vue',
  'views/apps/components/AnnouncementQueuePanel.vue',
  'views/apps/components/AppBusinessConfigCard.vue',
  'views/apps/components/AppDeviceSessionCard.vue',
  'views/apps/components/AppExtensionFeaturesCard.vue',
  'views/apps/components/AppProductLineCard.vue',
  'views/apps/components/AppTrialConfigCard.vue',
  'views/apps/components/AppUserTierCard.vue',
  'views/apps/components/AppVersionManagementPanel.vue',
  'views/docs/DocsApi.vue',
  'views/docs/DocsGuide.vue',
  'views/docs/DocsSdk.vue',
  'views/docs/components/DocsHistoryPanel.vue',
  'views/docs/components/DocsRequestEditorPanel.vue',
  'views/docs/components/DocsResponsePanel.vue',
]

const batchFourSystemAuditSurfaces = [
  'views/system/SystemAbout.vue',
  'views/system/SystemChangelog.vue',
  'views/system/SystemStatus.vue',
  'views/system/SystemSettings.vue',
  'views/system/SystemAccountManagement.vue',
  'views/audit/BalanceDetail.vue',
  'views/audit/ActivationLog.vue',
  'views/audit/CompensationRecord.vue',
  'views/audit/OperationLog.vue',
  'views/audit/SalesFlow.vue',
  'views/audit/ScriptErrorLog.vue',
  'views/market/PromotionList.vue',
]

const mobileListCardSurfaces = [
  ['views/agent/AgentAudit.vue', 'agent-audit-mobile-card'],
  ['views/agent/AgentSupply.vue', 'agent-supply-mobile-card'],
  ['views/agent/AgentList.vue', 'agent-mobile-card'],
  ['views/cloud/CloudStorage.vue', 'cloud-storage-mobile-card'],
  ['views/market/PaymentChannel.vue', 'payment-channel-mobile-card'],
  ['views/market/ProductList.vue', 'product-mobile-card'],
  ['views/audit/CompensationRecord.vue', 'compensation-mobile-card'],
  ['views/cloud/CloudPush.vue', 'cloud-push-card'],
  ['views/cloud/CloudFunctions.vue', 'cloud-function-card'],
]

const toolbarSurfaceControls = [
  ['views/license/CardList.vue', 'card-status-filter-select'],
  ['views/license/SessionMonitor.vue', 'session-status-filter-select'],
  ['views/audit/CompensationRecord.vue', 'compensation-status-filter-select'],
  ['views/cloud/CloudFunctions.vue', 'cloud-functions-status-filter-select'],
  ['views/cloud/CloudConfig.vue', 'cloud-config-status-filter-select'],
  ['views/cloud/CloudPush.vue', 'cloud-push-status-filter-select'],
  ['views/cloud/CloudStorage.vue', 'cloud-storage-category-filter-select'],
  ['views/market/ProductList.vue', 'product-status-filter-select'],
  ['views/market/PromotionList.vue', 'promotion-status-filter-select'],
  ['views/market/OrderList.vue', 'order-status-filter-select'],
  ['views/agent/AgentList.vue', 'agent-status-filter-select'],
  ['views/agent/AgentSupply.vue', 'agent-supply-status-filter-select'],
  ['views/agent/AgentAudit.vue', 'agent-audit-status-filter-select'],
  ['views/agent/AgentLedger.vue', 'agent-ledger-type-filter-select'],
] as const

describe('content surface boundaries', () => {
  it.each(batchTwoSurfaces)('marks the approved surface in %s', (relativePath) => {
    const source = readFileSync(join(srcRoot, relativePath), 'utf8')

    expect(source).toContain('app-content-panel')
  })

  it.each(batchThreeSurfaces)('marks the approved surface in %s', (relativePath) => {
    const source = readFileSync(join(srcRoot, relativePath), 'utf8')

    expect(source).toContain('app-content-panel')
  })

  it.each(batchFourAppsDocsSurfaces)('marks the approved surface in %s', (relativePath) => {
    const source = readFileSync(join(srcRoot, relativePath), 'utf8')

    expect(source).toContain('app-content-panel')
  })

  it.each(batchFourSystemAuditSurfaces)('marks the approved surface in %s', (relativePath) => {
    const source = readFileSync(join(srcRoot, relativePath), 'utf8')

    expect(source).toContain('app-content-panel')
  })

  it.each(mobileListCardSurfaces)('marks the mobile list card in %s', (relativePath, testId) => {
    const source = readFileSync(join(srcRoot, relativePath), 'utf8')
    const cardSurfacePattern = new RegExp(`data-testid="${testId}"(?:(?!<Card)[\\s\\S])*?app-content-panel`)

    expect(source).toMatch(cardSurfacePattern)
  })

  it.each(toolbarSurfaceControls)('marks the mobile toolbar control surface in %s', (relativePath, testId) => {
    const source = readFileSync(join(srcRoot, relativePath), 'utf8')
    const controlPattern = new RegExp(`data-testid="${testId}"[\\s\\S]{0,420}?class="([^"]+)"`)
    const match = source.match(controlPattern)

    expect(match?.[1]).toContain('app-control-panel')
    expect(match?.[1]).not.toContain('bg-muted/30')
  })
})
