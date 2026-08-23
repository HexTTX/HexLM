/******************************************************************************
 *  File: frontend/src/views/apps/components/AppDeviceSecurityCard.test.ts
 *  Description: Frontend module for AppDeviceSecurityCard test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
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
import AppDeviceSecurityCard from './AppDeviceSecurityCard.vue'

function mountDeviceCard(overrides: Partial<InstanceType<typeof AppDeviceSecurityCard>['$props']> = {}) {
  return mount(AppDeviceSecurityCard, {
    props: {
      captchaOptions: [
        { value: 'login', label: '登录' },
        { value: 'register', label: '注册' }
      ],
      captchaScenes: ['login'],
      captchaAnimation: '',
      allowRegisterChecked: true,
      bindDeviceChecked: true,
      bindDeviceAnimation: 'none',
      expiredLoginChecked: false,
      expiredLoginAnimation: 'none',
      allowRegisterAnimation: 'none',
      adaptiveHeartbeatChecked: false,
      adaptiveHeartbeatAnimation: 'none',
      heartbeatInterval: 120,
      minHeartbeat: 30,
      maxHeartbeat: 300,
      allowMultiInstance: false,
      allowMultiDevice: false,
      maxInstances: 1,
      maxDevices: 1,
      maxInstancesDisabled: false,
      maxDevicesDisabled: false,
      multiInstanceAnimation: 'none',
      multiDeviceAnimation: 'none',
      ...overrides
    }
  })
}

function exactElementByText(wrapper: ReturnType<typeof mount>, selector: string, text: string) {
  const element = wrapper.findAll(selector)
    .filter(item => item.text().trim() === text)
    .sort((left, right) => left.text().length - right.text().length)[0]
  if (!element) throw new Error(`Element not found: ${text}`)
  return element
}

describe('AppDeviceSecurityCard', () => {
  it('guards register captcha when registration is disabled', async () => {
    const wrapper = mountDeviceCard({ allowRegisterChecked: false })

    expect(wrapper.text()).toContain('不允许注册')

    await exactElementByText(wrapper, 'span', '登录').trigger('click')
    await exactElementByText(wrapper, 'span', '注册').trigger('click')

    expect(wrapper.emitted('toggle-captcha')?.[0]).toEqual(['login'])
    expect(wrapper.emitted('toggle-captcha')).toHaveLength(1)
  })

  it('emits login control and heartbeat setting updates', async () => {
    const wrapper = mountDeviceCard()
    const inputs = wrapper.findAll('input')

    await exactElementByText(wrapper, 'span', '绑定机器').trigger('click')
    await exactElementByText(wrapper, 'span', '逾期可登').trigger('click')
    await exactElementByText(wrapper, 'span', '允许注册').trigger('click')
    await inputs[0]!.setValue('180')
    await exactElementByText(wrapper, 'span', '自适应心跳').trigger('click')

    expect(wrapper.emitted('toggle-bind-device')?.[0]).toEqual([false])
    expect(wrapper.emitted('toggle-expired-login')?.[0]).toEqual([true])
    expect(wrapper.emitted('toggle-allow-register')?.[0]).toEqual([false])
    expect(wrapper.emitted('update:heartbeatInterval')?.[0]).toEqual([180])
    expect(wrapper.emitted('toggle-adaptive-heartbeat')?.[0]).toEqual([true])
    expect(inputs[1]!.attributes('disabled')).toBeDefined()
    expect(inputs[2]!.attributes('disabled')).toBeDefined()
  })

  it('emits concurrency controls and respects limit-input disabled states', async () => {
    const wrapper = mountDeviceCard({
      maxInstancesDisabled: true,
      maxDevicesDisabled: true
    })
    const inputs = wrapper.findAll('input')

    await exactElementByText(wrapper, 'span', '允许多开').trigger('click')
    await exactElementByText(wrapper, 'span', '允许多机').trigger('click')

    expect(inputs[3]!.attributes('disabled')).toBeDefined()
    expect(inputs[4]!.attributes('disabled')).toBeDefined()
    expect(wrapper.emitted('toggle-multi-instance')?.[0]).toEqual([true])
    expect(wrapper.emitted('toggle-multi-device')?.[0]).toEqual([true])
  })

  it('keeps advanced security controls readable in phone portrait layout', () => {
    const wrapper = mountDeviceCard()

    expect(wrapper.get('[data-testid="device-security-advanced-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-1',
      'sm:grid-cols-2'
    ]))
    expect(wrapper.get('[data-testid="device-security-heartbeat-card"]').classes()).toContain('min-w-0')
    expect(wrapper.get('[data-testid="device-security-concurrency-card"]').classes()).toContain('min-w-0')

    expect(wrapper.get('[data-testid="device-security-login-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'md:grid-cols-3'
    ]))
    expect(wrapper.get('[data-testid="device-security-allow-register"]').classes()).toEqual(expect.arrayContaining([
      'col-span-2',
      'md:col-span-1'
    ]))

    for (const text of ['自适应心跳', '允许多开', '允许多机']) {
      expect(exactElementByText(wrapper, 'span', text).classes()).toEqual(expect.arrayContaining([
        'whitespace-nowrap',
        'text-xs',
        'sm:text-sm'
      ]))
    }
  })

  it('associates numeric settings with their visible labels', () => {
    const wrapper = mountDeviceCard()

    for (const id of [
      'device-heartbeat-interval',
      'device-heartbeat-min',
      'device-heartbeat-max',
      'device-max-instances',
      'device-max-devices'
    ]) {
      const input = wrapper.get(`#${id}`)
      expect(wrapper.get(`label[for="${id}"]`).attributes('for')).toBe(id)
      expect(input.attributes('type')).toBe('number')
    }
  })
})
