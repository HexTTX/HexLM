import { describe, expect, it } from 'vitest'

import {
  shopOrderStatusLabel,
  shopOrderStatusMessage,
} from './shopOrderPresentation'

describe('shop order presentation', () => {
  it('presents recharging as an independent processing state', () => {
    const order = {
      status: 'recharging',
      payment_init_status: 'ready',
    }

    expect(shopOrderStatusLabel(order)).toBe('充值中')
    expect(shopOrderStatusMessage(order, 'fallback')).toBe('系统正在处理充值，请稍候刷新查看结果。')
  })
})
