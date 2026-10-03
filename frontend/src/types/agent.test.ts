import { describe, expect, it } from 'vitest'
import {
  agentUplineOptions, bpsText, checkLadderDraft, ladderSummary, ladderToDraft, parsePercentToBps, parseWholesaleDiscount,
  parseWholesaleMinQty, wholesaleDiscountWords, wholesaleSummary, type Agent,
} from './agent'

function agent(id: string, parent: string | null): Agent {
  return {
    id, name: id, contact: '', phone: '', email: '', username: id, status: 'active', kind: 'Promoter', parent_agent_id: parent,
    parent_name: '', child_count: 0, rate_ladder: [], wholesale_discount_bps: null, wholesale_min_qty: null, link_lines: [],
    authorized_apps: [], granted_cfg: [], remark: '', last_active_at: null, created_at: '', updated_at: '',
  }
}

describe('agent terms helpers', () => {
  it('writes rates and discounts the way the page says them', () => {
    expect(bpsText(500)).toBe('5')
    expect(bpsText(1250)).toBe('12.5')
    expect(bpsText(825)).toBe('8.25')
    expect(bpsText(805)).toBe('8.05')
    expect(parsePercentToBps('12.5')).toBe(1250)
    expect(parsePercentToBps('100')).toBe(10000)
    expect(parsePercentToBps('100.01')).toBeNull()
    expect(parsePercentToBps('8.125')).toBeNull()
    expect(wholesaleDiscountWords(8000)).toBe('八折')
    expect(wholesaleDiscountWords(8500)).toBe('八五折')
    expect(wholesaleDiscountWords(8250)).toBe('8.25折')
    expect(wholesaleDiscountWords(10000)).toBe('原价')
    expect(wholesaleSummary({ wholesale_discount_bps: 8000, wholesale_min_qty: null })).toBe('批发八折')
    expect(wholesaleSummary({ wholesale_discount_bps: null, wholesale_min_qty: 10 })).toBe('未设批发折扣')
    expect(ladderSummary([])).toBe('未设阶梯')
    expect(ladderSummary([{ threshold_minor: 0, rate_bps: 500, keep_minor: 0 }])).toBe('1 档 · 5%')
  })

  it('checks a ladder row by row and turns it back into fen and basis points', () => {
    const good = checkLadderDraft([
      { threshold: '0', rate: '5', keep: '' },
      { threshold: '5000', rate: '8', keep: '3000' },
      { threshold: '20000.5', rate: '12', keep: '20000.5' },
    ])
    expect(good.errors).toEqual(['', '', ''])
    expect(good.ladder).toEqual([
      { threshold_minor: 0, rate_bps: 500, keep_minor: 0 },
      { threshold_minor: 500000, rate_bps: 800, keep_minor: 300000 },
      { threshold_minor: 2000050, rate_bps: 1200, keep_minor: 2000050 },
    ])
    expect(ladderToDraft(good.ladder!)).toEqual([
      { threshold: '0', rate: '5', keep: '' },
      { threshold: '5000', rate: '8', keep: '3000' },
      { threshold: '20000.50', rate: '12', keep: '20000.50' },
    ])

    const errorsOf = (...rows: Array<[string, string, string]>) => {
      const check = checkLadderDraft(rows.map(([threshold, rate, keep]) => ({ threshold, rate, keep })))
      expect(check.ladder).toBeNull()
      return check.errors
    }
    expect(errorsOf(['0', '101', ''], ['1000', '8', '500'])).toEqual(['费率填 0 到 100，最多两位小数', ''])
    expect(errorsOf(['0', '5', ''], ['0', '8', '1'])).toEqual(['', '门槛要高于上一档'])
    expect(errorsOf(['0', '5', ''], ['1000', '5', '500'])).toEqual(['', '费率要高于上一档'])
    expect(errorsOf(['0', '5', ''], ['1000', '8', '1000.01'])).toEqual(['', '保级线要高于零、不高于本档门槛'])
    expect(errorsOf(['0', '5', ''], ['1000', '8', ''])).toEqual(['', '保级线要高于零、不高于本档门槛'])
    expect(errorsOf(['0', '5', ''], ['1000', '8', '500'], ['1000.5x', '9', '1'])).toEqual(['', '', '门槛填元，最多两位小数'])
    // A row after an unreadable one is still checked against the row before it.
    expect(errorsOf(['0', '5', ''], ['', '8', '500'], ['2000', '9', '1000'])).toEqual(['', '门槛填元，最多两位小数', ''])
    expect(checkLadderDraft([])).toEqual({ ladder: [], errors: [] })
  })

  it('reads wholesale terms, empty meaning not set', () => {
    expect(parseWholesaleDiscount('')).toEqual({ bps: null, valid: true })
    expect(parseWholesaleDiscount('80')).toEqual({ bps: 8000, valid: true })
    expect(parseWholesaleDiscount('0.5').valid).toBe(false)
    expect(parseWholesaleDiscount('101').valid).toBe(false)
    expect(parseWholesaleMinQty('10')).toEqual({ qty: 10, valid: true })
    expect(parseWholesaleMinQty('0').valid).toBe(false)
  })

  it('offers uplines outside the agent and his downline, greying those three levels down', () => {
    // a → b → c and x → y
    const agents = [agent('a', null), agent('b', 'a'), agent('c', 'b'), agent('x', null), agent('y', 'x')]
    expect(agentUplineOptions(agents, null).map(option => [option.id, option.full])).toEqual([
      ['a', false], ['b', false], ['c', true], ['x', false], ['y', false],
    ])
    expect(agentUplineOptions(agents, 'b').map(option => [option.id, option.full])).toEqual([
      ['a', false], ['x', false], ['y', true],
    ])
    expect(agentUplineOptions(agents, 'a').map(option => [option.id, option.full])).toEqual([
      ['x', true], ['y', true],
    ])
  })
})
