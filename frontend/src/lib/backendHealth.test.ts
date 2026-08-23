/******************************************************************************
 *  File: frontend/src/lib/backendHealth.test.ts
 *  Description: Frontend module for backendHealth test, with helpers and types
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

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

describe('backend health polling', () => {
    beforeEach(() => {
        vi.useFakeTimers()
        vi.resetModules()
    })

    afterEach(() => {
        vi.useRealTimers()
    })

    it('turns backendDown off and on following probe results', async () => {
        const mod = await import('./backendHealth')
        const probe = vi.fn().mockResolvedValueOnce(false).mockResolvedValueOnce(true)

        expect(mod.backendDown.value).toBe(false)

        mod.startBackendHealthCheck(probe, 10_000, 2_000)
        await vi.advanceTimersByTimeAsync(0)
        expect(probe).toHaveBeenCalledTimes(1)
        expect(mod.backendDown.value).toBe(true)

        // 下一次探测恢复后自动熄灭
        await vi.advanceTimersByTimeAsync(2_000)
        expect(mod.backendDown.value).toBe(false)

        mod.stopBackendHealthCheck()
    })

    it('polls at the normal interval and retries quickly after a failure', async () => {
        const mod = await import('./backendHealth')
        const probe = vi.fn().mockResolvedValue(true)

        mod.startBackendHealthCheck(probe, 10_000, 2_000)
        await vi.advanceTimersByTimeAsync(0)
        expect(probe).toHaveBeenCalledTimes(1)

        // 正常间隔后再次探测
        await vi.advanceTimersByTimeAsync(10_000)
        expect(probe).toHaveBeenCalledTimes(2)

        // 失败后按短间隔快速重试
        probe.mockResolvedValue(false)
        await vi.advanceTimersByTimeAsync(10_000)
        const callsAfterFailure = probe.mock.calls.length
        expect(callsAfterFailure).toBeGreaterThan(2)

        await vi.advanceTimersByTimeAsync(2_000)
        expect(probe.mock.calls.length).toBeGreaterThan(callsAfterFailure)

        mod.stopBackendHealthCheck()
    })

    it('stops polling when stopped', async () => {
        const mod = await import('./backendHealth')
        const probe = vi.fn().mockResolvedValue(true)

        mod.startBackendHealthCheck(probe, 10_000, 2_000)
        await vi.advanceTimersByTimeAsync(0)
        const calls = probe.mock.calls.length
        expect(probe).toHaveBeenCalled()

        mod.stopBackendHealthCheck()
        await vi.advanceTimersByTimeAsync(30_000)
        expect(probe).toHaveBeenCalledTimes(calls)
    })
})
