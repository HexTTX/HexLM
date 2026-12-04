/******************************************************************************
 *  File: frontend/src/lib/backendHealth.ts
 *  Description: Frontend module for backendHealth, exporting DEFAULT_HEALTH_INTERVAL_MS, HEALTH_RETRY_INTERVAL_MS, BackendPingFn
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

import { ref } from 'vue';

export const DEFAULT_HEALTH_INTERVAL_MS = 10_000;
export const HEALTH_RETRY_INTERVAL_MS = 2_000;
export const HEALTH_RETRY_MAX_INTERVAL_MS = 30_000;

/**
 * 后端连通性探测。返回 true 表示后端可达。实现由调用方注入
 * （lib/axios.ts 的 pingBackend），本模块不直接发起 HTTP 请求，
 * 以保持 axios 实例集中边界。
 */
export type BackendPingFn = () => Promise<boolean>;

// 后端是否不可达（全站共享）。仅网络层失败（无响应 / 超时）才视为不可达；
// 后端返回 4xx/5xx 说明服务在线，不应点亮横幅。
export const backendDown = ref(false);

let timer: ReturnType<typeof setTimeout> | null = null;
let stopped = true;
let consecutiveFailures = 0;
let activeProbe: BackendPingFn | null = null;
let activeIntervalMs = DEFAULT_HEALTH_INTERVAL_MS;
let activeRetryMs = HEALTH_RETRY_INTERVAL_MS;
let activeMaxRetryMs = HEALTH_RETRY_MAX_INTERVAL_MS;
let visibilityBound = false;

function clearPendingTimer(): void {
    if (timer) {
        clearTimeout(timer);
        timer = null;
    }
}

function isPageHidden(): boolean {
    return typeof document !== 'undefined' && document.hidden === true;
}

export function computeHealthRetryDelay(
    failures: number,
    baseRetryMs: number,
    maxRetryMs: number = HEALTH_RETRY_MAX_INTERVAL_MS,
    randomFn: () => number = Math.random,
): number {
    if (failures <= 1) {
        return baseRetryMs;
    }
    const capped = Math.min(baseRetryMs * (2 ** (failures - 1)), maxRetryMs);
    // Apply +/-20% jitter so disconnected tabs do not retry in lockstep.
    const jitterFactor = 0.8 + randomFn() * 0.4;
    return Math.min(Math.max(Math.round(capped * jitterFactor), baseRetryMs), maxRetryMs);
}

async function pollingLoop(probe: BackendPingFn, intervalMs: number, retryMs: number, maxRetryMs: number): Promise<void> {
    if (stopped || isPageHidden()) return;
    const ok = await probe();
    backendDown.value = !ok;
    if (ok) {
        consecutiveFailures = 0;
    } else {
        consecutiveFailures += 1;
    }
    if (stopped || isPageHidden()) return;
    const nextDelay = ok
        ? intervalMs
        : computeHealthRetryDelay(consecutiveFailures, retryMs, maxRetryMs);
    clearPendingTimer();
    timer = setTimeout(() => void pollingLoop(probe, intervalMs, retryMs, maxRetryMs), nextDelay);
}

function handleVisibilityChange(): void {
    if (stopped || !activeProbe) return;
    if (isPageHidden()) {
        clearPendingTimer();
        return;
    }
    // Returning to the foreground resets retry backoff and probes immediately.
    consecutiveFailures = 0;
    clearPendingTimer();
    void pollingLoop(activeProbe, activeIntervalMs, activeRetryMs, activeMaxRetryMs);
}

export function startBackendHealthCheck(
    probe: BackendPingFn,
    intervalMs: number = DEFAULT_HEALTH_INTERVAL_MS,
    retryMs: number = HEALTH_RETRY_INTERVAL_MS,
    maxRetryMs: number = HEALTH_RETRY_MAX_INTERVAL_MS,
): void {
    if (!stopped || timer) return;
    stopped = false;
    consecutiveFailures = 0;
    activeProbe = probe;
    activeIntervalMs = intervalMs;
    activeRetryMs = retryMs;
    activeMaxRetryMs = maxRetryMs;
    if (typeof document !== 'undefined' && !visibilityBound) {
        document.addEventListener('visibilitychange', handleVisibilityChange);
        visibilityBound = true;
    }
    void pollingLoop(probe, intervalMs, retryMs, maxRetryMs);
}

export function stopBackendHealthCheck(): void {
    stopped = true;
    consecutiveFailures = 0;
    activeProbe = null;
    clearPendingTimer();
    if (typeof document !== 'undefined' && visibilityBound) {
        document.removeEventListener('visibilitychange', handleVisibilityChange);
        visibilityBound = false;
    }
}
