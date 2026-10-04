import { describe, expect, it } from 'vitest'
import { couponMeta, couponOffWords, couponUseWords, fromLocalInput, momentWords, parsePayRate, payRateText, saleMeta, toLocalInput, type Coupon, type PriceSale } from './promotion'

const coupon: Coupon = {
  coupon_id: 'c-1', app_id: 'app-1', code: 'SAVE10', name: '国庆', kind: 'Amount', off_minor: 1000, rate_bps: null, cap_minor: null,
  min_spend_minor: 5000, total_limit: 100, per_user_limit: null, used_count: 12, status: 'Active', start_at: '2026-10-01T00:00:00+08:00',
  end_at: '2026-10-07T23:59:00+08:00', created_at: '2026-09-30T00:00:00+08:00', updated_at: '2026-09-30T00:00:00+08:00', price_ids: ['p-1', 'p-2'],
  state: 'active',
}

describe('promotion words', () => {
  it('says what a coupon takes off', () => {
    expect(couponOffWords(coupon)).toBe('减 ¥10.00')
    expect(couponOffWords({ kind: 'Rate', off_minor: null, rate_bps: 8000, cap_minor: 2000 })).toBe('八折，最多减 ¥20.00')
    expect(couponOffWords({ kind: 'Rate', off_minor: null, rate_bps: 8500, cap_minor: null })).toBe('八五折')
  })

  it('sums a coupon and a sale up, shorter on phones', () => {
    const local = (iso: string) => momentWords(iso, new Date(iso).getFullYear())
    const period = `${local(coupon.start_at)} 至 ${local(coupon.end_at)}`
    expect(couponMeta(coupon, false, 2026)).toBe(`减 ¥10.00 · 满 ¥50.00 · 2 行价目 · ${period}`)
    expect(couponMeta(coupon, true, 2026)).toBe(`减 ¥10.00 · ${period}`)
    expect(couponUseWords(coupon)).toBe('已用 12 / 100')
    expect(couponUseWords({ ...coupon, total_limit: null })).toBe('已用 12')
    const sale: PriceSale = { sale_id: 's-1', app_id: 'app-1', name: '八折', rate_bps: 8000, start_at: coupon.start_at, end_at: coupon.end_at,
      created_at: coupon.created_at, updated_at: coupon.updated_at, price_ids: [], state: 'upcoming' }
    expect(saleMeta(sale, false, 2026)).toBe(`八折 · 全部价目 · ${period}`)
    expect(momentWords('2025-12-31T10:05:00', 2026)).toBe('2025-12-31 10:05')
  })

  it('reads the part paid and keeps it within 1 to 99', () => {
    expect(parsePayRate('80')).toBe(8000)
    expect(parsePayRate('85.5')).toBe(8550)
    expect(parsePayRate('0.5')).toBeNull()
    expect(parsePayRate('100')).toBeNull()
    expect(parsePayRate('八折')).toBeNull()
    expect(payRateText(8550)).toBe('85.5')
  })

  it('round-trips a moment through the datetime field', () => {
    const iso = fromLocalInput('2026-10-01T08:30')
    expect(iso).not.toBeNull()
    expect(toLocalInput(iso!)).toBe('2026-10-01T08:30')
    expect(fromLocalInput('2026-10-01')).toBeNull()
  })
})
