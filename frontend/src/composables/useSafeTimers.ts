/******************************************************************************
 *  File: frontend/src/composables/useSafeTimers.ts
 *  Description: Frontend module for useSafeTimers, exporting SafeTimeoutHandle, SafeIntervalHandle, useSafeTimers
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { onUnmounted } from 'vue';

export type SafeTimeoutHandle = ReturnType<typeof setTimeout>;
export type SafeIntervalHandle = ReturnType<typeof setInterval>;

type TimerCallback = () => unknown;

export function useSafeTimers() {
    const timeoutHandles = new Set<SafeTimeoutHandle>();
    const intervalHandles = new Set<SafeIntervalHandle>();

    const clearSafeTimeout = (handle: SafeTimeoutHandle | null | undefined) => {
        if (!handle) return;
        clearTimeout(handle);
        timeoutHandles.delete(handle);
    };

    const clearSafeInterval = (handle: SafeIntervalHandle | null | undefined) => {
        if (!handle) return;
        clearInterval(handle);
        intervalHandles.delete(handle);
    };

    const setSafeTimeout = (callback: TimerCallback, delay?: number) => {
        const handle = setTimeout(() => {
            timeoutHandles.delete(handle);
            callback();
        }, delay);
        timeoutHandles.add(handle);
        return handle;
    };

    const setSafeInterval = (callback: TimerCallback, delay?: number) => {
        const handle = setInterval(callback, delay);
        intervalHandles.add(handle);
        return handle;
    };

    const clearAllTimers = () => {
        timeoutHandles.forEach(handle => clearTimeout(handle));
        intervalHandles.forEach(handle => clearInterval(handle));
        timeoutHandles.clear();
        intervalHandles.clear();
    };

    onUnmounted(clearAllTimers);

    return {
        setSafeTimeout,
        setSafeInterval,
        clearSafeTimeout,
        clearSafeInterval,
        clearAllTimers,
    };
}
