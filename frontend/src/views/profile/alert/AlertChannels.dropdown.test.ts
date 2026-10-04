/******************************************************************************
 *  File: frontend/src/views/profile/alert/AlertChannels.dropdown.test.ts
 *  Description: Frontend module for AlertChannels dropdown test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-07
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import AlertChannels from './AlertChannels.vue'
import api from '@/lib/axios'

const toast = {
  success: vi.fn(),
  warning: vi.fn(),
  error: vi.fn(),
}

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  },
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast,
}))

const mockedApiGet = vi.mocked(api.get)
const componentSourcePath = resolve(process.cwd(), 'src/views/profile/alert/AlertChannels.vue')

const channelPayload = {
  total: 2,
  items: [
    {
      channel_id: 'wh_first',
      name: '第一渠道',
      provider: 'bark',
      enabled: true,
      status: 'active',
      min_level: 'warning',
      event_types: '[]',
      config: '{"bark_url":"https://api.day.app/key-one"}',
    },
    {
      channel_id: 'wh_second',
      name: '第二渠道',
      provider: 'telegram',
      enabled: true,
      status: 'active',
      min_level: 'warning',
      event_types: '[]',
      config: '{"bot_token":"token","chat_id":"chat"}',
    },
  ],
}

describe('AlertChannels saved channel actions dropdown', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    document.body.innerHTML = ''
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'me/alert-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      return Promise.resolve({ data: structuredClone(channelPayload) })
    })
  })

  it('opens the saved channel actions menu from the more button', async () => {
    const wrapper = mount(AlertChannels, {
      attachTo: document.body,
    })
    await flushPromises()

    expect(document.body.textContent).not.toContain('上移')

    await wrapper.get('[data-testid="webhook-saved-channel-actions-wh_second"]').trigger('click')
    await flushPromises()

    expect(document.body.textContent).toContain('上移')
    expect(document.body.textContent).toContain('下移')
    expect(document.body.textContent).toContain('删除')
  })

  it('does not block the saved channel actions trigger click event', () => {
    const source = readFileSync(componentSourcePath, 'utf8')

    expect(source).not.toMatch(
      /<TooltipDropdownMenuTriggerButton[\s\S]*webhook-saved-channel-actions[\s\S]*@click\.stop\.prevent/,
    )
  })
})
