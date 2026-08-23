/******************************************************************************
 *  File: frontend/src/components/shop/ShopPaymentQRCode.test.ts
 *  Description: Frontend module for ShopPaymentQRCode test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { toDataURL } from 'qrcode'
import ShopPaymentQRCode from './ShopPaymentQRCode.vue'

vi.mock('qrcode', () => ({
  toDataURL: vi.fn(),
}))

const mockedToDataURL = vi.mocked(toDataURL)

describe('ShopPaymentQRCode', () => {
  it('renders a generated QR image', async () => {
    mockedToDataURL.mockImplementationOnce((() => Promise.resolve('data:image/png;base64,generated-qr')) as typeof toDataURL)

    const wrapper = mount(ShopPaymentQRCode, { props: { value: 'https://pay.example.test/order-1' } })
    await flushPromises()

    expect(mockedToDataURL).toHaveBeenCalledWith('https://pay.example.test/order-1', expect.objectContaining({
      errorCorrectionLevel: 'M',
      margin: 1,
      width: 192,
    }))
    expect(wrapper.get('img').attributes('src')).toBe('data:image/png;base64,generated-qr')
    expect(wrapper.get('img').attributes('alt')).toBe('支付二维码')
  })

  it('shows a recoverable error when QR generation fails', async () => {
    mockedToDataURL.mockImplementationOnce((() => Promise.reject(new Error('invalid payload'))) as typeof toDataURL)

    const wrapper = mount(ShopPaymentQRCode, { props: { value: 'invalid-payload' } })
    await flushPromises()

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.text()).toContain('二维码生成失败')
  })
})
