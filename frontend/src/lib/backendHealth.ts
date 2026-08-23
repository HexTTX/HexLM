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

async function pollingLoop(probe: BackendPingFn, intervalMs: number, retryMs: number): Promise<void> {
    if (stopped) return;
    const ok = await probe();
    backendDown.value = !ok;
    if (stopped) return;
    // 失败时缩短轮询间隔，后端恢复后立即感知。
    timer = setTimeout(() => void pollingLoop(probe, intervalMs, retryMs), ok ? intervalMs : retryMs);
}

export function startBackendHealthCheck(
    probe: BackendPingFn,
    intervalMs: number = DEFAULT_HEALTH_INTERVAL_MS,
    retryMs: number = HEALTH_RETRY_INTERVAL_MS,
): void {
    if (!stopped || timer) return;
    stopped = false;
    void pollingLoop(probe, intervalMs, retryMs);
}

export function stopBackendHealthCheck(): void {
    stopped = true;
    if (timer) {
        clearTimeout(timer);
        timer = null;
    }
}
