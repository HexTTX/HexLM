import { describe, expect, it } from 'vitest'
import { revenueItemMeta, revenueShare, revenueTypeLabel, shareWords } from './revenue'

describe('revenue break', () => {
  it('draws a share only of a positive total and for an item that made money', () => {
    expect(revenueShare(2500, 10000)).toBe(0.25)
    expect(revenueShare(0, 10000)).toBeNull()
    expect(revenueShare(-300, 10000)).toBeNull()
    expect(revenueShare(300, 0)).toBeNull()
    expect(revenueShare(300, -100)).toBeNull()
    expect(revenueShare(12000, 10000)).toBe(1)
  })

  it('writes a share in whole percent and keeps a sliver visible', () => {
    expect(shareWords(0.255)).toBe('26%')
    expect(shareWords(1)).toBe('100%')
    expect(shareWords(0.004)).toBe('<1%')
  })

  it('names the line only when asked and leaves out refunds that did not happen', () => {
    const item = { app_name: '绘图工坊', receipt_count: 2, receipt_minor: 5980, refund_count: 1, refund_minor: 2990 }
    expect(revenueItemMeta(item, true)).toBe('绘图工坊 · 2 笔 · 收 ¥59.80 · 退 ¥29.90')
    expect(revenueItemMeta({ ...item, refund_count: 0, refund_minor: 0 }, false)).toBe('2 笔 · 收 ¥59.80')
    expect(revenueItemMeta({ ...item, receipt_count: 0, receipt_minor: 0 }, false)).toBe('退 ¥29.90')
  })

  it('labels item types the way the price list does', () => {
    expect(revenueTypeLabel('SeatPack')).toBe('席位包')
    expect(revenueTypeLabel('Mystery')).toBe('Mystery')
  })
})
