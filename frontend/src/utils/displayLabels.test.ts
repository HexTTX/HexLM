import { describe, expect, it } from 'vitest'
import {
  getActivationSourceLabel,
  getCardTypeLabel,
  getLicenseUserStatusLabel,
  getOrderSourceLabel,
  getScriptErrorLevelLabel,
  getWebhookDeliveryStatusLabel
} from './displayLabels'

describe('display labels', () => {
  it('localizes card types while preserving custom Chinese names', () => {
    expect(getCardTypeLabel('time')).toBe('时卡')
    expect(getCardTypeLabel('points')).toBe('点卡')
    expect(getCardTypeLabel('month')).toBe('月卡')
    expect(getCardTypeLabel('unbind')).toBe('换绑卡')
    expect(getCardTypeLabel('自定义套餐')).toBe('自定义套餐')
  })

  it('localizes activation and order sources', () => {
    expect(getActivationSourceLabel('manual')).toBe('手动激活')
    expect(getActivationSourceLabel('card')).toBe('卡密激活')
    expect(getOrderSourceLabel('shop')).toBe('商城')
    expect(getOrderSourceLabel('')).toBe('官方商城')
  })

  it('localizes statuses and script warning aliases', () => {
    expect(getScriptErrorLevelLabel('warning')).toBe('警告')
    expect(getWebhookDeliveryStatusLabel('success')).toBe('成功')
    expect(getWebhookDeliveryStatusLabel('processing')).toBe('投递中')
    expect(getLicenseUserStatusLabel('active')).toBe('正常')
    expect(getLicenseUserStatusLabel('locked')).toBe('已锁定')
  })
})
