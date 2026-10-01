import { describe, expect, it } from 'vitest'
import { merchantFixture } from '@/test/merchantConfig'
import {
  groupMerchantConfigs,
  merchantDailyCapText,
  merchantDefaultFor,
  merchantDeletable,
  merchantPickable,
  merchantTestResult,
  merchantUpdateBody,
} from './merchantDisplay'

describe('merchantDisplay', () => {
  it('groups by wallet with direct configs first, then by name, and keeps an empty wallet', () => {
    const groups = groupMerchantConfigs([
      merchantFixture({ merchant_config_id: 'agg', name: '甲 云购', pay_channel: 'Aggregator', app_id: '' }),
      merchantFixture({ merchant_config_id: 'b', name: '乙 微信' }),
      merchantFixture({ merchant_config_id: 'a', name: '甲 微信' }),
    ])

    expect(groups.map(group => group.label)).toEqual(['微信', '支付宝'])
    expect(groups[0]!.items.map(item => item.merchant_config_id)).toEqual(['a', 'b', 'agg'])
    expect(groups[1]!.items).toEqual([])
  })

  it('says the daily cap in yuan or 不限', () => {
    expect(merchantDailyCapText(500000)).toBe('每天 ¥5000.00')
    expect(merchantDailyCapText(1)).toBe('每天 ¥0.01')
    expect(merchantDailyCapText(null)).toBe('不限')
  })

  it('tells the test result with its time and failure reason', () => {
    expect(merchantTestResult(merchantFixture())).toEqual({ label: '未测', tone: 'muted', detail: '' })
    const passed = merchantTestResult(merchantFixture({ test_status: 'pass', tested_at: '2026-10-02T12:00:00+08:00' }))
    expect(passed.label).toBe('通过')
    expect(passed.detail).toMatch(/^测于 2026-10-02 \d{2}:00$/)
    const failed = merchantTestResult(merchantFixture({ test_status: 'fail', tested_at: '2026-10-02T12:00:00+08:00', test_message: '商户号与 AppID 不匹配' }))
    expect(failed.tone).toBe('destructive')
    expect(failed.detail).toMatch(/^测于 .+：商户号与 AppID 不匹配$/)
  })

  it('only lets an unused config that no line picks be deleted', () => {
    expect(merchantDeletable(merchantFixture())).toBe(true)
    expect(merchantDeletable(merchantFixture({ used: true }))).toBe(false)
    expect(merchantDeletable(merchantFixture({ picked_by: [{ app_id: 'Hex-1', name: '绘图工坊' }] }))).toBe(false)
  })

  it('falls to the enabled direct default, then the aggregator default', () => {
    const direct = merchantFixture({ merchant_config_id: 'direct', is_default: true })
    const aggregator = merchantFixture({ merchant_config_id: 'agg', pay_channel: 'Aggregator', is_default: true })
    expect(merchantDefaultFor([aggregator, direct], 'WeChat')?.merchant_config_id).toBe('direct')
    expect(merchantDefaultFor([aggregator, { ...direct, status: 'Disabled' }], 'WeChat')?.merchant_config_id).toBe('agg')
    expect(merchantDefaultFor([aggregator, direct], 'Alipay')).toBeNull()
  })

  it('offers only enabled configs of the wallet to pick', () => {
    const items = [
      merchantFixture({ merchant_config_id: 'on' }),
      merchantFixture({ merchant_config_id: 'off', status: 'Disabled' }),
      merchantFixture({ merchant_config_id: 'ali', pay_channel: 'Alipay', wallet: 'Alipay' }),
    ]
    expect(merchantPickable(items, 'WeChat').map(item => item.merchant_config_id)).toEqual(['on'])
  })

  it('builds an edit body that keeps the stored secrets and the rest of the config', () => {
    const body = merchantUpdateBody(merchantFixture({ daily_cap_minor: 1000, is_default: true }), { enabled: false, is_default: false })
    expect(body).toEqual({
      name: '公司 A 微信',
      merchant_key: '',
      merchant_key_serial: '3775B6A45ACD5888',
      api_v3_key: '',
      verify_mode: 'PubKey',
      channel_key_id: 'PUB_KEY_ID_0114232134912410000000000000',
      channel_key: '-----BEGIN PUBLIC KEY-----\nMIIB\n-----END PUBLIC KEY-----',
      daily_cap_minor: 1000,
      is_default: false,
      enabled: false,
    })
  })
})
