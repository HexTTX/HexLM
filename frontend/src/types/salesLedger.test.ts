import { describe, expect, it } from 'vitest'
import { isWholeMonth, ledgerChannelWords, ledgerReference, monthWords, rangeDays, rangeWords, shiftMonth, signedFen } from './salesLedger'

describe('sales ledger helpers', () => {
  it('steps whole months across year ends and short months', () => {
    expect(shiftMonth('2026-10-01', 0)).toEqual({ from: '2026-10-01', to: '2026-10-31' })
    expect(shiftMonth('2026-10-01', -1)).toEqual({ from: '2026-09-01', to: '2026-09-30' })
    expect(shiftMonth('2026-01-01', -1)).toEqual({ from: '2025-12-01', to: '2025-12-31' })
    expect(shiftMonth('2026-12-01', 1)).toEqual({ from: '2027-01-01', to: '2027-01-31' })
    expect(shiftMonth('2028-03-01', -1)).toEqual({ from: '2028-02-01', to: '2028-02-29' })
  })

  it('tells a whole month from a chosen range and names both', () => {
    expect(isWholeMonth('2026-10-01', '2026-10-31')).toBe(true)
    expect(isWholeMonth('2026-10-01', '2026-10-15')).toBe(false)
    expect(isWholeMonth('2026-10-02', '2026-10-31')).toBe(false)
    expect(monthWords('2026-10-01')).toBe('2026 年 10 月')
    expect(rangeWords('2026-10-01', '2026-10-15', '2026')).toBe('10-01 至 10-15')
    expect(rangeWords('2025-12-20', '2026-01-05', '2026')).toBe('2025-12-20 至 2026-01-05')
    expect(rangeDays('2026-10-01', '2026-10-01')).toBe(1)
    expect(rangeDays('2026-01-01', '2026-12-31')).toBe(365)
    expect(rangeDays('2026-10-02', '2026-10-01')).toBe(0)
  })

  it('signs amounts and names the channel and the number to match', () => {
    expect(signedFen(2990)).toBe('+¥29.90')
    expect(signedFen(-50000)).toBe('−¥500.00')
    expect(ledgerChannelWords({ offline: true, wallet: '', pay_channel: '' })).toBe('线下')
    expect(ledgerChannelWords({ offline: false, wallet: 'WeChat', pay_channel: 'Aggregator' })).toBe('微信 · 云购聚合')
    expect(ledgerReference({ kind: 'receipt', offline: true, platform_txn_id: 'BANK-001', out_refund_no: '', payout_ref: '' })).toBe('BANK-001')
    expect(ledgerReference({ kind: 'refund', offline: true, platform_txn_id: 'BANK-001', out_refund_no: '', payout_ref: '' })).toBe('线下已退')
    expect(ledgerReference({ kind: 'refund', offline: false, platform_txn_id: '4200', out_refund_no: 'rf1', payout_ref: '' })).toBe('rf1')
    expect(ledgerReference({ kind: 'commission', offline: false, platform_txn_id: '', out_refund_no: '', payout_ref: 'BANK-P-1' })).toBe('BANK-P-1')
  })
})
