import { describe, expect, it } from 'vitest'
import { cardRevokeSummary } from './cardBatch'

describe('cardRevokeSummary', () => {
  it('says what was taken back and who lost free device switches', () => {
    expect(cardRevokeSummary({ revoked: 1, reclaimed: 0 })).toBe('已吊销 1 张')
    expect(cardRevokeSummary({ revoked: 3, reclaimed: 2, restricted: 0 })).toBe('已吊销 3 张，其中 2 张已兑换、权益已扣回')
    // A used rebind card takes nothing back; its user is restricted instead.
    expect(cardRevokeSummary({ revoked: 2, reclaimed: 0, restricted: 1 })).toBe('已吊销 2 张，1 人已限制免费换机')
  })
})
