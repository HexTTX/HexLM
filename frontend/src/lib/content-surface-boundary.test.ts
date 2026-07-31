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

describe('content surface boundaries', () => {
  it.each(batchTwoSurfaces)('marks the approved surface in %s', (relativePath) => {
    const source = readFileSync(join(srcRoot, relativePath), 'utf8')

    expect(source).toContain('app-content-panel')
  })

  it.each(batchThreeSurfaces)('marks the approved surface in %s', (relativePath) => {
    const source = readFileSync(join(srcRoot, relativePath), 'utf8')

    expect(source).toContain('app-content-panel')
  })
})
