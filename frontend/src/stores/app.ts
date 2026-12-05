/******************************************************************************
 *  File: frontend/src/stores/app.ts
 *  Description: Frontend module for application, exporting App, useAppStore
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

import { defineStore } from 'pinia';
import { ref, computed } from 'vue';
import api, { publicApi } from '@/lib/axios';
import { hasPermission } from '@/composables/usePermission';
import { useUserStore } from '@/stores/user';

export interface App {
    name: string;
    app_id: string;
    store_id?: string;
    status: 'active' | 'inactive' | 'maintenance';
    // Comma-separated login modes the line serves, when the list carries them.
    login_mode?: string;
    // Whether the line's cloud primitives are open; manual in-client messages need them.
    cloud_enabled?: boolean;
}

export const useAppStore = defineStore('app', () => {
    const apps = ref<App[]>([]);
    const currentAppId = ref<string | null>(null);
    const loading = ref(false);
    const loadedForCacheKey = ref('');
    let appsRequestGeneration = 0;

    // 安装状态缓存
    const installed = ref<boolean | null>(null);
    let installStatusPromise: Promise<boolean> | null = null;

    const getAppsCacheKey = () => {
        const userStore = useUserStore();
        // Key by stable user identity instead of the rotating access token so a
        // token refresh mid-load neither discards the app list nor busts the cache.
        if (userStore.user) {
            const identity = userStore.user.id || userStore.user.username;
            return `${userStore.user.role}:${identity}`;
        }
        return userStore.token ? 'authenticated' : '';
    };

    const reset = () => {
        appsRequestGeneration += 1;
        apps.value = [];
        currentAppId.value = null;
        loading.value = false;
        loadedForCacheKey.value = '';
        installed.value = null;
    };

    const getFallbackAppId = () => {
        const activeApp = apps.value.find(app => app.status === 'active');
        return activeApp?.app_id ?? apps.value[0]?.app_id ?? null;
    };

    const currentApp = computed(() => {
        if (!currentAppId.value) return null;
        const app = apps.value.find(app => app.app_id === currentAppId.value);
        // 如果当前选中的应用不存在了，自动切换到第一个
        if (!app) {
            currentAppId.value = getFallbackAppId();
            return apps.value.find(a => a.app_id === currentAppId.value) || null;
        }
        return app || null;
    });

    const getAppsEndpoint = () => {
        const userStore = useUserStore();
        return userStore.user?.role === 'agent' ? '/agent/apps' : '/apps';
    };

    const applyApps = (data: App[]) => {
        apps.value = data || [];
        if (!currentAppId.value) {
            currentAppId.value = getFallbackAppId();
            return;
        }
        const exists = apps.value.some(app => app.app_id === currentAppId.value);
        if (!exists) {
            currentAppId.value = getFallbackAppId();
        }
    };

    const isCurrentAppsRequest = (requestGeneration: number, cacheKey: string) => {
        return requestGeneration === appsRequestGeneration && cacheKey === getAppsCacheKey();
    };

    const loadApps = async (forceRefresh: boolean) => {
        const userStore = useUserStore();
        if (userStore.user && userStore.user.role !== 'agent' && !hasPermission(userStore.user, 'app:view')) {
            apps.value = [];
            currentAppId.value = null;
            loading.value = false;
            return;
        }
        const cacheKey = getAppsCacheKey();
        if (!forceRefresh && apps.value.length > 0 && loadedForCacheKey.value === cacheKey) return;
        const requestGeneration = ++appsRequestGeneration;
        loading.value = true;
        try {
            const res = await api.get(getAppsEndpoint());
            if (!isCurrentAppsRequest(requestGeneration, cacheKey)) return;
            applyApps(res.data || []);
            loadedForCacheKey.value = cacheKey;
        } catch (error) {
            if (isCurrentAppsRequest(requestGeneration, cacheKey)) {
                console.error('Failed to fetch apps', error);
            }
        } finally {
            if (requestGeneration === appsRequestGeneration) {
                loading.value = false;
            }
        }
    };

    const fetchApps = () => loadApps(false);

    const refreshApps = () => loadApps(true);

    // 删除应用后调用
    const removeApp = (appId: string) => {
        apps.value = apps.value.filter(app => app.app_id !== appId);
        // 如果删除的是当前选中的应用，切换到其他应用
        if (currentAppId.value === appId) {
            currentAppId.value = getFallbackAppId();
        }
    };

    const setCurrentApp = (appId: string | null) => {
        currentAppId.value = appId;
    };

    // 检查安装状态（带缓存）
    const checkInstalled = (): Promise<boolean> => {
        // 已缓存直接返回
        if (installed.value !== null) {
            return Promise.resolve(installed.value);
        }

        if (installStatusPromise) return installStatusPromise;

        installStatusPromise = (async () => {
            try {
                const res = await publicApi.get('/api/install/status', { timeout: 5000 });
                installed.value = res.data?.installed === true;
                return installed.value;
            } catch {
                installed.value = true;
                return true;
            } finally {
                installStatusPromise = null;
            }
        })();

        return installStatusPromise;
    };

    // 设置安装状态（安装完成后调用）
    const setInstalled = (value: boolean) => {
        installed.value = value;
    };

    // 重置安装状态（登出时调用）
    const resetInstallStatus = () => {
        installed.value = null;
    };

    return {
        apps,
        currentAppId,
        currentApp,
        loading,
        fetchApps,
        refreshApps,
        removeApp,
        setCurrentApp,
        reset,
        // 安装状态管理
        installed,
        checkInstalled,
        setInstalled,
        resetInstallStatus
    };
});
