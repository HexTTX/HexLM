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
  'views/apps/components/AppDeviceSecurityCard.vue',
  'views/apps/components/AppEncryptionConfigCard.vue',
  'views/apps/components/AppExtensionFeaturesCard.vue',
  'views/apps/components/AppSecuritySettingsCard.vue',
  'views/apps/components/AppTrialConfigCard.vue',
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
  'views/system/SystemNotify.vue',
  'views/system/SystemStatus.vue',
  'views/system/SystemSettings.vue',
  'views/system/SystemAccountManagement.vue',
  'views/audit/BalanceDetail.vue',
  'views/audit/ActivationLog.vue',
  'views/audit/CompensationRecord.vue',
  'views/audit/OperationLog.vue',
  'views/audit/SalesFlow.vue',
  'views/audit/ScriptErrorLog.vue',
  'views/license/ResetList.vue',
  'views/market/PromotionList.vue',
]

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
})
