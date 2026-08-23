/******************************************************************************
 *  File: frontend/src/composables/useBackendHealth.ts
 *  Description: Frontend module for useBackendHealth, exporting useBackendHealth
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

import { onMounted, onUnmounted } from 'vue';

import {
    backendDown,
    DEFAULT_HEALTH_INTERVAL_MS,
    HEALTH_RETRY_INTERVAL_MS,
    startBackendHealthCheck,
    stopBackendHealthCheck,
} from '@/lib/backendHealth';
import { pingBackend } from '@/lib/axios';

/**
 * 全局后端连通性检测。App 根组件调用一次后全站生效：
 * - 挂载时开始轮询 /ping，卸载时停止；
 * - backendDown 为 true 表示后端当前不可达（仅网络层失败）。
 */
export function useBackendHealth(
    intervalMs: number = DEFAULT_HEALTH_INTERVAL_MS,
    retryMs: number = HEALTH_RETRY_INTERVAL_MS,
) {
    onMounted(() => startBackendHealthCheck(pingBackend, intervalMs, retryMs));
    onUnmounted(stopBackendHealthCheck);

    return { backendDown };
}
