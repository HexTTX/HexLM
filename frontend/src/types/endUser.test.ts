import { describe, expect, it } from 'vitest'
import { enforcementReleasable } from './endUser'

describe('enforcementReleasable', () => {
  it('lets the owner lift risk restrictions and the ones a revoked or refunded rebind card left', () => {
    for (const tag of ['protocol_anomaly', 'card_revoke', 'refund_reclaim']) {
      expect(enforcementReleasable({ action: 'restrict_device', triggered_by_tag: tag, status: 'active' })).toBe(true)
    }
    expect(enforcementReleasable({ action: 'hold', triggered_by_tag: 'manual_hold', status: 'active' })).toBe(false)
    expect(enforcementReleasable({ action: 'restrict_device', triggered_by_tag: 'refund_reclaim', status: 'released' })).toBe(false)
  })
})
