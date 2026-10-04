import { describe, expect, it } from 'vitest'
import {
  buildPriceItemCode,
  featCodeValid,
  fenToYuanText,
  formatFen,
  groupPriceEntries,
  parseYuanToFen,
  priceAmountValid,
  priceEditionName,
  priceEntryMatches,
  priceGrant,
  priceListEntry,
  type PriceEdition,
  type PriceGrantDraft,
  type PriceRow,
} from './pricing'

const editions: PriceEdition[] = [
  { edition_id: 'ed-pro', code: 'pro', name: '专业版', rank: 2 },
  { edition_id: 'ed-basic', code: 'basic', name: '基础版', rank: 1 },
]

function row(item_type: string, item_code: string, edition_id = ''): PriceRow {
  return { price_id: `${item_type}-${item_code}-${edition_id}`, item_type, item_code, edition_id, amount_minor: 100, currency: 'CNY', channels: [], updated_at: '' }
}

const draft = (overrides: Partial<PriceGrantDraft>): PriceGrantDraft => ({
  timeTier: 'Mont', minutes: '', coinTier: 'King', coins: '', count: '', days: '', feat: '', ...overrides,
})

describe('priceGrant', () => {
  it('words every item type the way the list shows it', () => {
    expect(priceGrant('TIME', 'Mont').words).toBe('月卡 · 30 天')
    expect(priceGrant('TIME', 'Days').words).toBe('天卡 · 1 天')
    expect(priceGrant('TIME', 'Year').words).toBe('年卡 · 365 天')
    expect(priceGrant('TIME', 'Life').words).toBe('永久')
    expect(priceGrant('TIME', 'Time-Cstm:90').words).toBe('自定 · 90 分钟')
    expect(priceGrant('TIME', 'Time-Cstm:120').words).toBe('自定 · 2 小时')
    expect(priceGrant('TIME', 'Time-Cstm:4320').words).toBe('自定 · 3 天')
    expect(priceGrant('COIN', 'King:1000').words).toBe('王者 · 1000 点')
    expect(priceGrant('COIN', 'Coin-Cstm:500').words).toBe('自定 · 500 点')
    expect(priceGrant('ReBind', 'ReBind').words).toBe('换机码 · 1 张')
    expect(priceGrant('ReBind', 'ReBind:10').words).toBe('换机码 · 10 张')
    expect(priceGrant('Freeze', 'Freeze:15').words).toBe('冻结 · 15 天')
    expect(priceGrant('FeatCode', 'Feat:export_pdf').words).toBe('功能买断 · export_pdf')
    expect(priceGrant('BizAd', 'Ad:30').words).toBe('企业广告 · 30 天')
    expect(priceGrant('BizAd', 'Ad:30').amount).toBe(30)
    expect(priceGrant('SeatPack', 'Seat:365').words).toBe('席位包 · 365 天')
    expect(priceGrant('SeatPack', 'Seat:365').amount).toBe(365)
  })

  it('shows a code it cannot read as it is', () => {
    expect(priceGrant('TIME', 'Mont:3').words).toBe('Mont:3')
    expect(priceGrant('COIN', 'Bronze:10').words).toBe('Bronze:10')
    expect(priceGrant('Freeze', 'Freeze:x').words).toBe('Freeze:x')
    expect(priceGrant('BizAd', 'Ad').words).toBe('Ad')
    expect(priceGrant('SeatPack', 'Seats:5').words).toBe('Seats:5')
    expect(priceGrant('Unknown', 'Seat:5').words).toBe('Seat:5')
  })
})

describe('groupPriceEntries', () => {
  it('groups by the line order and sorts each group by grant amount, then edition', () => {
    const rows = [
      row('FeatCode', 'Feat:watermark'),
      row('TIME', 'Life'),
      row('TIME', 'Year'),
      row('TIME', 'Mont', 'ed-pro'),
      row('TIME', 'Time-Cstm:90000'),
      row('TIME', 'Mont'),
      row('TIME', 'Mont', 'ed-basic'),
      row('TIME', 'Days'),
      row('TIME', 'Time-Cstm:60'),
      row('ReBind', 'ReBind:10'),
      row('ReBind', 'ReBind'),
      row('Freeze', 'Freeze:30'),
      row('Freeze', 'Freeze:7'),
      row('FeatCode', 'Feat:export_pdf'),
    ]
    const groups = groupPriceEntries(rows.map(item => priceListEntry(item, editions)), ['TIME', 'ReBind', 'Freeze', 'FeatCode'], editions)

    expect(groups.map(group => [group.label, group.entries.length])).toEqual([['时长', 8], ['换机码', 2], ['冻结', 2], ['功能买断', 2]])
    // Custom minutes sit among the fixed tiers by length; Life comes last; no edition before editions by rank.
    expect(groups[0]!.entries.map(entry => `${entry.row.item_code}${entry.row.edition_id ? `@${entry.editionName}` : ''}`)).toEqual([
      'Time-Cstm:60', 'Days', 'Mont', 'Mont@基础版', 'Mont@专业版', 'Time-Cstm:90000', 'Year', 'Life',
    ])
    expect(groups[1]!.entries.map(entry => entry.row.item_code)).toEqual(['ReBind', 'ReBind:10'])
    expect(groups[2]!.entries.map(entry => entry.row.item_code)).toEqual(['Freeze:7', 'Freeze:30'])
    expect(groups[3]!.entries.map(entry => entry.row.item_code)).toEqual(['Feat:export_pdf', 'Feat:watermark'])
  })

  it('sorts coins by count and keeps a type the line no longer sells at the end', () => {
    const rows = [row('COIN', 'King:1000'), row('COIN', 'Silv:100'), row('TIME', 'Mont'), row('COIN', 'Coin-Cstm:500')]
    const groups = groupPriceEntries(rows.map(item => priceListEntry(item, editions)), ['COIN', 'ReBind', 'FeatCode'], editions)

    expect(groups.map(group => group.type)).toEqual(['COIN', 'TIME'])
    expect(groups[0]!.entries.map(entry => entry.row.item_code)).toEqual(['Silv:100', 'Coin-Cstm:500', 'King:1000'])
  })
})

describe('price search and editions', () => {
  it('matches the words, the raw code and the edition name', () => {
    const entry = priceListEntry(row('TIME', 'Mont', 'ed-pro'), editions)
    expect(priceEntryMatches(entry, '月卡')).toBe(true)
    expect(priceEntryMatches(entry, 'mont')).toBe(true)
    expect(priceEntryMatches(entry, '专业')).toBe(true)
    expect(priceEntryMatches(entry, '年卡')).toBe(false)
  })

  it('names an edition that is no longer for sale', () => {
    expect(priceEditionName('', editions)).toBe('')
    expect(priceEditionName('ed-basic', editions)).toBe('基础版')
    expect(priceEditionName('ed-gone', editions)).toBe('已停售版本')
  })
})

describe('yuan and fen', () => {
  it('reads yuan with up to two decimals into whole fen without float drift', () => {
    expect(parseYuanToFen('29.9')).toBe(2990)
    expect(parseYuanToFen('29.90')).toBe(2990)
    expect(parseYuanToFen(' 30 ')).toBe(3000)
    expect(parseYuanToFen('0.01')).toBe(1)
    expect(parseYuanToFen('19.99')).toBe(1999)
    expect(parseYuanToFen('0.29')).toBe(29)
    expect(parseYuanToFen('1000000')).toBe(100_000_000)
  })

  it('rejects three decimals and anything that is not a plain amount', () => {
    for (const text of ['1.234', '', '.5', '5.', '-1', '1e3', '¥30', '30 元', '1,000']) {
      expect(parseYuanToFen(text), text).toBeNull()
    }
  })

  it('keeps prices within 0.01 to 1000000 yuan', () => {
    expect(priceAmountValid(0)).toBe(false)
    expect(priceAmountValid(1)).toBe(true)
    expect(priceAmountValid(100_000_000)).toBe(true)
    expect(priceAmountValid(100_000_001)).toBe(false)
  })

  it('shows fen as yuan', () => {
    expect(formatFen(2990)).toBe('¥29.90')
    expect(formatFen(3000)).toBe('¥30.00')
    expect(formatFen(1)).toBe('¥0.01')
    expect(fenToYuanText(3000)).toBe('30')
    expect(fenToYuanText(2990)).toBe('29.90')
    expect(fenToYuanText(5)).toBe('0.05')
  })
})

describe('buildPriceItemCode', () => {
  it('writes the code the server expects for each type', () => {
    expect(buildPriceItemCode('TIME', draft({ timeTier: 'Mont' }))).toEqual({ code: 'Mont' })
    expect(buildPriceItemCode('TIME', draft({ timeTier: 'Life' }))).toEqual({ code: 'Life' })
    expect(buildPriceItemCode('TIME', draft({ timeTier: 'Time-Cstm', minutes: '90' }))).toEqual({ code: 'Time-Cstm:90' })
    expect(buildPriceItemCode('COIN', draft({ coinTier: 'King', coins: '1000' }))).toEqual({ code: 'King:1000' })
    expect(buildPriceItemCode('ReBind', draft({ count: '1' }))).toEqual({ code: 'ReBind' })
    expect(buildPriceItemCode('ReBind', draft({ count: '10' }))).toEqual({ code: 'ReBind:10' })
    expect(buildPriceItemCode('Freeze', draft({ days: '15' }))).toEqual({ code: 'Freeze:15' })
    expect(buildPriceItemCode('FeatCode', draft({ feat: ' export_pdf ' }))).toEqual({ code: 'Feat:export_pdf' })
    expect(buildPriceItemCode('BizAd', draft({ days: '3650' }))).toEqual({ code: 'Ad:3650' })
    expect(buildPriceItemCode('SeatPack', draft({ days: '365' }))).toEqual({ code: 'Seat:365' })
  })

  it('refuses amounts out of bounds and malformed feature codes', () => {
    expect(buildPriceItemCode('TIME', draft({ timeTier: 'Time-Cstm', minutes: '5256001' }))).toEqual({ error: '分钟数要在 1 到 5256000 之间' })
    expect(buildPriceItemCode('TIME', draft({ timeTier: 'Time-Cstm', minutes: '1.5' }))).toHaveProperty('error')
    expect(buildPriceItemCode('COIN', draft({ coins: '1000000001' }))).toEqual({ error: '点数要在 1 到 10 亿之间' })
    expect(buildPriceItemCode('ReBind', draft({ count: '101' }))).toHaveProperty('error')
    expect(buildPriceItemCode('ReBind', draft({ count: '0' }))).toHaveProperty('error')
    expect(buildPriceItemCode('Freeze', draft({ days: '366' }))).toHaveProperty('error')
    expect(buildPriceItemCode('BizAd', draft({ days: '3651' }))).toEqual({ error: '投放天数要在 1 到 3650 之间' })
    expect(buildPriceItemCode('FeatCode', draft({ feat: 'Export' }))).toHaveProperty('error')
    expect(buildPriceItemCode('SeatPack', draft({}))).toEqual({ error: '周期天数要在 1 到 3650 之间' })
    expect(buildPriceItemCode('SeatPack', draft({ days: '3651' }))).toHaveProperty('error')
    expect(buildPriceItemCode('Unknown', draft({ days: '30' }))).toHaveProperty('error')
  })

  it('checks feature codes like the server', () => {
    expect(featCodeValid('export_pdf')).toBe(true)
    expect(featCodeValid('a')).toBe(true)
    expect(featCodeValid('pro-2')).toBe(true)
    expect(featCodeValid('2fa')).toBe(false)
    expect(featCodeValid('a'.repeat(33))).toBe(false)
    expect(featCodeValid('has space')).toBe(false)
  })
})
