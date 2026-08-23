/******************************************************************************
 *  File: frontend/src/components/BackendDownBanner.test.ts
 *  Description: Frontend module for BackendDownBanner test, with helpers and types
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

import { ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import BackendDownBanner from './BackendDownBanner.vue'

const mockBackendDown = ref(false)

vi.mock('@/composables/useBackendHealth', () => ({
    useBackendHealth: () => ({ backendDown: mockBackendDown }),
}))

describe('BackendDownBanner', () => {
    it('renders nothing while the backend is reachable', () => {
        mockBackendDown.value = false
        const wrapper = mount(BackendDownBanner)
        expect(wrapper.find('[data-testid="backend-down-banner"]').exists()).toBe(false)
    })

    it('shows the banner while the backend is unreachable', async () => {
        mockBackendDown.value = true
        const wrapper = mount(BackendDownBanner)
        await wrapper.vm.$nextTick()
        expect(wrapper.find('[data-testid="backend-down-banner"]').exists()).toBe(true)
        expect(wrapper.text()).toContain('后端连接中断')
    })

    it('hides the banner once the backend recovers', async () => {
        mockBackendDown.value = true
        const wrapper = mount(BackendDownBanner)
        await wrapper.vm.$nextTick()
        expect(wrapper.find('[data-testid="backend-down-banner"]').exists()).toBe(true)

        mockBackendDown.value = false
        await wrapper.vm.$nextTick()
        expect(wrapper.find('[data-testid="backend-down-banner"]').exists()).toBe(false)
    })
})
