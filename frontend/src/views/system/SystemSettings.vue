/******************************************************************************
 *  File: frontend/src/views/system/SystemSettings.vue
 *  Description: Vue component SystemSettings for SystemSettings, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-04
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { Component } from 'vue';
import { ShieldCheck, UserCog, Webhook } from 'lucide-vue-next';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import SystemAccountManagement from './SystemAccountManagement.vue';
import SystemWebhooks from './SystemWebhooks.vue';
import SystemSecuritySettings from './SystemSecuritySettings.vue';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';

type SettingsTabKey = 'account' | 'webhooks' | 'security';

interface SettingsTab {
    key: SettingsTabKey;
    label: string;
    icon: Component;
}

const route = useRoute();
const router = useRouter();
const { isWideDesktopViewport } = useAdminViewport();
const systemSettingsScrollbarAlignment = useScrollbarContentAlignment();

const isSettingsTabKey = (value: unknown): value is SettingsTabKey =>
    value === 'account' || value === 'webhooks' || value === 'security';

const activeTab = ref<SettingsTabKey>(
    isSettingsTabKey(route.query.tab) ? route.query.tab : 'account',
);

watch(activeTab, (tab) => {
    router.replace({ query: { ...route.query, tab: tab === 'account' ? undefined : tab } });
});

watch(() => route.query.tab, (tab) => {
    const nextTab = isSettingsTabKey(tab) ? tab : 'account';
    if (activeTab.value !== nextTab) activeTab.value = nextTab;
});

const settingsTabs: SettingsTab[] = [
    { key: 'account', label: '账户管理', icon: UserCog },
    { key: 'webhooks', label: '网络钩子', icon: Webhook },
    { key: 'security', label: '安全配置', icon: ShieldCheck },
];
</script>

<template>
    <div :ref="systemSettingsScrollbarAlignment.setScrollContainer" class="flex min-w-0 flex-1 overflow-x-hidden overflow-y-auto p-3 md:overflow-x-visible md:p-4" data-testid="system-settings-page">
        <div :ref="systemSettingsScrollbarAlignment.setContentContainer" class="flex min-w-0 flex-1 flex-col items-stretch gap-4 xl:flex-row" data-testid="system-settings-scroll-content">
            <aside class="block w-full shrink-0 md:block xl:w-44 xl:self-stretch" data-testid="system-settings-nav">
                <div class="app-content-panel flex flex-1 flex-col rounded-lg border border-border/70 text-card-foreground shadow-sm xl:h-full" data-testid="system-settings-nav-card">
                    <Tabs v-model="activeTab" :orientation="isWideDesktopViewport ? 'vertical' : 'horizontal'" class="w-full">
                        <TabsList
                            data-testid="system-settings-nav-list"
                            aria-label="系统设置导航"
                            class="system-settings-nav-tabs-list grid w-full grid-cols-3 gap-1 rounded-lg border-0 bg-transparent p-2 xl:flex xl:flex-col xl:items-stretch"
                        >
                            <TabsTrigger
                                v-for="tab in settingsTabs"
                                :key="tab.key"
                                :value="tab.key"
                                :data-testid="`system-settings-tab-${tab.key}`"
                                class="flex h-9 w-full items-center justify-center gap-1.5 rounded-md px-2 text-center text-xs font-medium transition-colors sm:gap-2 sm:text-sm"
                                @click="activeTab = tab.key"
                            >
                                <component :is="tab.icon" class="h-4 w-4 shrink-0" />
                                <span class="truncate">{{ tab.label }}</span>
                            </TabsTrigger>
                        </TabsList>
                    </Tabs>
                </div>
            </aside>
            <section class="app-content-panel flex min-w-0 flex-1 rounded-lg border border-border/70 p-2 text-card-foreground shadow-sm" data-testid="system-settings-content">
                <SystemAccountManagement v-if="activeTab === 'account'" />
                <SystemWebhooks v-else-if="activeTab === 'webhooks'" />
                <SystemSecuritySettings v-else />
            </section>
        </div>
    </div>
</template>
