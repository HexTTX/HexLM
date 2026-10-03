import { describe, expect, it } from 'vitest'
import {
  wholesaleAmountWords, wholesaleCards, wholesaleCountsWords, wholesaleItemWords, wholesalePackCards, wholesaleTermsWords,
} from './wholesale'

describe('wholesale helpers', () => {
  it('counts the cards of packs', () => {
    expect(wholesalePackCards('ReBind', 'ReBind:5')).toBe(5)
    expect(wholesalePackCards('ReBind', 'ReBind')).toBe(1)
    expect(wholesalePackCards('TIME', 'Mont')).toBe(1)
    expect(wholesaleCards({ item_type: 'ReBind', item_code: 'ReBind:5', quantity: 4 })).toBe(20)
    expect(wholesaleCards({ item_type: 'TIME', item_code: 'Mont', quantity: 20 })).toBe(20)
    expect(wholesaleAmountWords({ item_type: 'ReBind', item_code: 'ReBind:5', quantity: 4 })).toBe('× 4 份')
    expect(wholesaleAmountWords({ item_type: 'TIME', item_code: 'Mont', quantity: 20 })).toBe('× 20 张')
  })

  it('words items, terms and card states the way the pages show them', () => {
    expect(wholesaleItemWords({ item_type: 'TIME', item_code: 'Mont', pack_cards: 1, list_minor: 1990, unit_minor: 1592 })).toBe('月卡 · 30 天 · ¥15.92')
    expect(wholesaleItemWords({ item_type: 'ReBind', item_code: 'ReBind:5', pack_cards: 5, list_minor: 1250, unit_minor: 1000 })).toBe('换机码 · 5 张 · ¥10.00 一份')
    expect(wholesaleTermsWords(8000, 10)).toBe('八折 · 起订 10 张')
    expect(wholesaleTermsWords(8500, null)).toBe('八五折')
    expect(wholesaleCountsWords({ total: 20, unused: 12, redeemed: 8, expired: 0, revoked: 0 })).toBe('未兑 12 · 已兑 8')
    expect(wholesaleCountsWords({ total: 20, unused: 10, redeemed: 7, expired: 2, revoked: 1 })).toBe('未兑 10 · 已兑 7 · 过期 2 · 吊销 1')
  })
})
