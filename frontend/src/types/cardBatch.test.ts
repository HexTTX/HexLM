import { describe, expect, it } from 'vitest'
import { cardBatchGrantText, cardRevokeSummary } from './cardBatch'

describe('cardRevokeSummary', () => {
  it('says what was taken back and who lost free device switches', () => {
    expect(cardRevokeSummary({ revoked: 1, reclaimed: 0 })).toBe('已吊销 1 张')
    expect(cardRevokeSummary({ revoked: 3, reclaimed: 2, restricted: 0 })).toBe('已吊销 3 张，其中 2 张已兑换、权益已扣回')
    // A used rebind card takes nothing back; its user is restricted instead.
    expect(cardRevokeSummary({ revoked: 2, reclaimed: 0, restricted: 1 })).toBe('已吊销 2 张，1 人已限制免费换机')
  })
})

describe('cardBatchGrantText', () => {
  it('words a structured grant and falls back to the raw item code without one', () => {
    expect(cardBatchGrantText({ grant: { kind: 'time', tier: 'Time-Cstm', minutes: 90, permanent: false, coins: 0 }, item_code: 'Time-Cstm:90' })).toBe('90 分钟')
    expect(cardBatchGrantText({ grant: { kind: 'time', tier: 'Mont', minutes: 43200, permanent: false, coins: 0 }, item_code: 'Mont', edition_name: '专业版' })).toBe('专业版 · 月卡')
    expect(cardBatchGrantText({ grant: { kind: 'coin', tier: '', minutes: 0, permanent: false, coins: 500 }, item_code: 'Coin:500' })).toBe('500 币')
    expect(cardBatchGrantText({ grant: null, item_code: 'King:1000' })).toBe('King:1000')
    expect(cardBatchGrantText({ grant: null, item_code: '' })).toBe('未知内容')
    expect(cardBatchGrantText({ grant: null, item_code: 'ReBind:5' })).toBe('换机 1 次')
  })

  it('words a freeze by its days and a bought feature by its code', () => {
    expect(cardBatchGrantText({ grant: { kind: 'freeze', tier: '', minutes: 15 * 1440, permanent: false, coins: 0 }, item_code: 'Freeze:15' })).toBe('冻结 15 天')
    // A length that is not whole days falls back to hours or minutes.
    expect(cardBatchGrantText({ grant: { kind: 'freeze', tier: '', minutes: 90, permanent: false, coins: 0 }, item_code: 'Freeze:x' })).toBe('冻结 90 分钟')
    expect(cardBatchGrantText({ grant: { kind: 'feat', tier: '', minutes: 0, permanent: false, coins: 0, feat: 'export_pdf' }, item_code: 'Feat:export_pdf' })).toBe('功能买断 export_pdf')
    expect(cardBatchGrantText({ grant: { kind: 'feat', tier: '', minutes: 0, permanent: false, coins: 0 }, item_code: 'Feat:export_pdf' })).toBe('Feat:export_pdf')
  })
})
