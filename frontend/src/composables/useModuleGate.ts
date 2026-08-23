/******************************************************************************
 *  File: frontend/src/composables/useModuleGate.ts
 *  Description: Frontend module for useModuleGate, exporting ModuleGateAppConfig, useModuleGate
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

import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { useUserStore } from '@/stores/user';

export interface ModuleGateAppConfig {
    agent_enabled?: boolean;
    cloud_enabled?: boolean;
    market_enabled?: boolean;
    promotion_enabled?: boolean;
    login_mode?: string;
}

interface UseModuleGateOptions {
    disabledWhen: (appConfig: ModuleGateAppConfig) => boolean;
    configTab?: string;
    skipForAgent?: boolean;
    initialAppConfig?: ModuleGateAppConfig;
}

export function useModuleGate(options: UseModuleGateOptions) {
    const router = useRouter();
    const appStore = useAppStore();
    const userStore = useUserStore();

    const moduleDisabled = ref(false);
    const moduleLoading = ref(true);
    const isAgent = computed(() => userStore.user?.role === 'agent');
    let initialAppConfig = options.initialAppConfig;

    const checkModuleStatus = async () => {
        moduleLoading.value = true;
        moduleDisabled.value = false;

        if (options.skipForAgent && isAgent.value) {
            moduleLoading.value = false;
            return;
        }

        if (!appStore.currentAppId) {
            moduleLoading.value = false;
            return;
        }

        try {
            if (initialAppConfig) {
                moduleDisabled.value = options.disabledWhen(initialAppConfig);
                initialAppConfig = undefined;
            } else {
                const res = await api.get(`/apps/${appStore.currentAppId}`);
                moduleDisabled.value = options.disabledWhen((res.data || {}) as ModuleGateAppConfig);
            }
        } catch (error) {
            console.error('检查模块状态失败:', error);
        } finally {
            moduleLoading.value = false;
        }
    };

    const goToAppConfig = () => {
        router.push({
            path: '/apps/info',
            query: { id: appStore.currentAppId, tab: options.configTab || 'trial' }
        });
    };

    return {
        moduleDisabled,
        moduleLoading,
        checkModuleStatus,
        goToAppConfig
    };
}
