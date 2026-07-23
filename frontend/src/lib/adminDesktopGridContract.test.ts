import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const synchronizedGridViews = [
  'src/views/agent/AgentAudit.vue',
  'src/views/agent/AgentLedger.vue',
  'src/views/agent/AgentList.vue',
  'src/views/agent/AgentSupply.vue',
  'src/views/audit/CompensationRecord.vue',
  'src/views/cloud/CloudConfig.vue',
  'src/views/cloud/CloudFunctions.vue',
  'src/views/cloud/CloudPush.vue',
  'src/views/cloud/CloudStorage.vue',
  'src/views/license/CardList.vue',
  'src/views/license/SessionMonitor.vue',
  'src/views/market/OrderList.vue',
  'src/views/market/PromotionList.vue'
]

describe('admin desktop grid contract', () => {
  it('keeps list alignment declarative without synchronous DOM geometry reads', () => {
    synchronizedGridViews.forEach((viewPath) => {
      const source = readFileSync(viewPath, 'utf8')

      expect(source, viewPath).not.toContain('getBoundingClientRect(')
      expect(source, viewPath).not.toContain('gridTemplateColumns')
    })
  })
})
