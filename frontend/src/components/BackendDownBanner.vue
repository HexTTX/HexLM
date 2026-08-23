/******************************************************************************
 *  File: frontend/src/components/BackendDownBanner.vue
 *  Description: Vue component BackendDownBanner for BackendDownBanner, with script setup and template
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

<script setup lang="ts">
import { WifiOff } from 'lucide-vue-next';

import { useBackendHealth } from '@/composables/useBackendHealth';

const { backendDown } = useBackendHealth();
</script>

<template>
    <Transition
        enter-active-class="transition ease-out duration-200"
        enter-from-class="-translate-y-full opacity-0"
        enter-to-class="translate-y-0 opacity-100"
        leave-active-class="transition ease-in duration-150"
        leave-from-class="translate-y-0 opacity-100"
        leave-to-class="-translate-y-full opacity-0"
    >
        <div
            v-if="backendDown"
            data-testid="backend-down-banner"
            class="fixed inset-x-0 top-0 z-[100] flex items-center justify-center gap-2 border-b border-destructive/20 bg-destructive px-4 py-2 text-sm text-destructive-foreground"
        >
            <WifiOff class="h-4 w-4 shrink-0" aria-hidden="true" />
            <span>后端连接中断，正在尝试重新连接…</span>
        </div>
    </Transition>
</template>
