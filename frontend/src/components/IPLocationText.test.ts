/******************************************************************************
 *  File: frontend/src/components/IPLocationText.test.ts
 *  Description: Frontend module for IPLocationText test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import IPLocationText from './IPLocationText.vue'
import ThemedTooltipText from './ThemedTooltipText.vue'

describe('IPLocationText', () => {
  it('renders IP with compact location', () => {
    const wrapper = mount(IPLocationText, {
      props: {
        ip: '113.16.1.2',
        location: '广西玉林',
        carrier: '中国电信'
      }
    })

    expect(wrapper.text()).toContain('113.16.1.2 [广西玉林]')
    const text = wrapper.get('[data-testid="ip-location-text"]')

    expect(text.classes()).toContain('ip-carrier-telecom')
    expect(text.attributes('title')).toBeUndefined()
    expect(wrapper.find('[data-testid="ip-location-tooltip"]').exists()).toBe(true)
    expect(wrapper.getComponent(ThemedTooltipText).props('contentClass')).toContain('max-sm:hidden')
  })

  it('renders location only for narrow detail fields', () => {
    const wrapper = mount(IPLocationText, {
      props: {
        ip: '113.16.1.2',
        location: '广西玉林电信',
        carrier: '中国电信',
        locationOnly: true
      }
    })

    const text = wrapper.get('[data-testid="ip-location-text"]')

    expect(text.text()).toBe('广西玉林电信')
    expect(text.classes()).toContain('ip-carrier-telecom')
  })

  it('falls back to unknown location without carrier theme', () => {
    const wrapper = mount(IPLocationText, {
      props: {
        ip: '8.8.8.8',
        location: '',
        carrier: ''
      }
    })

    const text = wrapper.get('[data-testid="ip-location-text"]')

    expect(text.text()).toBe('8.8.8.8 [未知地区]')
    expect(text.classes()).not.toContain('ip-carrier-telecom')
    expect(text.classes()).not.toContain('ip-carrier-mobile')
    expect(text.classes()).not.toContain('ip-carrier-unicom')
    expect(text.classes()).not.toContain('ip-carrier-broadnet')
  })

  it.each([
    ['中国移动', 'ip-carrier-mobile'],
    ['中国联通', 'ip-carrier-unicom'],
    ['中国广电', 'ip-carrier-broadnet']
  ])('applies carrier theme for %s', (carrier, className) => {
    const wrapper = mount(IPLocationText, {
      props: {
        ip: '120.85.1.2',
        location: '广东广州',
        carrier
      }
    })

    expect(wrapper.get('[data-testid="ip-location-text"]').classes()).toContain(className)
  })

  it.each(['中国电信', '中国移动', '中国联通', '中国广电'])('uses contrast-safe theme tokens without a text background for %s', (carrier) => {
    const wrapper = mount(IPLocationText, {
      props: {
        ip: '120.85.1.2',
        location: '广东广州',
        carrier
      }
    })

    const text = wrapper.get('[data-testid="ip-location-text"]')
    expect(text.classes()).toContain('text-foreground')
    expect(text.classes()).not.toContain('bg-muted')
  })

  it('renders empty text when IP is missing', () => {
    const wrapper = mount(IPLocationText, {
      props: {
        ip: '',
        location: '未知地区'
      }
    })

    expect(wrapper.text()).toBe('-')
  })

  it('keeps a long IPv6 address available through the tooltip', () => {
    const ip = '240e:3b7:3275:f090:d2a3:7d1a:dd90:c3b6'
    const wrapper = mount(IPLocationText, {
      props: {
        ip,
        location: '广西玉林',
        carrier: '中国电信'
      }
    })

    const display = `${ip} [广西玉林]`
    const text = wrapper.get('[data-testid="ip-location-text"]')

    expect(text.text()).toBe(display)
    expect(text.classes()).toContain('inline-block')
    expect(text.classes()).not.toContain('inline-flex')
    expect(text.classes()).toContain('truncate')
    expect(wrapper.getComponent(ThemedTooltipText).props('tooltip')).toBe(display)
  })
})
