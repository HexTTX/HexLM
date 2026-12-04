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
import { computed, defineAsyncComponent, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { Component } from 'vue';
import { CreditCard, KeyRound, Send, ShieldCheck, UserCog, Webhook } from 'lucide-vue-next';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import SystemAccountManagement from './SystemAccountManagement.vue';
import SystemSecuritySettings from './SystemSecuritySettings.vue';

// Credentials brought in from outside services live here as tabs; their pages load on demand.
const SystemMerchantConfigs = defineAsyncComponent(() => import('./SystemMerchantConfigs.vue'));
const SystemMerchantConfigForm = defineAsyncComponent(() => import('./SystemMerchantConfigForm.vue'));
const SystemSenderConfigs = defineAsyncComponent(() => import('./SystemSenderConfigs.vue'));
const SystemSenderConfigForm = defineAsyncComponent(() => import('./SystemSenderConfigForm.vue'));
const SystemOAuthApps = defineAsyncComponent(() => import('./SystemOAuthApps.vue'));
const SystemOAuthAppForm = defineAsyncComponent(() => import('./SystemOAuthAppForm.vue'));
const SystemWebhookLines = defineAsyncComponent(() => import('./SystemWebhookLines.vue'));
const SystemWebhookForm = defineAsyncComponent(() => import('./SystemWebhookForm.vue'));
const SystemWebhookDeliveries = defineAsyncComponent(() => import('./SystemWebhookDeliveries.vue'));
import { useAdminViewport } from '@/composables/useAdminViewport';
import { usePermission } from '@/composables/usePermission';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';

type SettingsTabKey = 'account' | 'security' | 'payments' | 'sender' | 'oauth' | 'webhooks';

interface SettingsTab {
    key: SettingsTabKey;
    label: string;
    icon: Component;
    visible?: () => boolean;
}

const route = useRoute();
const router = useRouter();
const { isWideDesktopViewport } = useAdminViewport();
const { can, isSuperAdmin } = usePermission();
const systemSettingsScrollbarAlignment = useScrollbarContentAlignment();

const allSettingsTabs: SettingsTab[] = [
    // The admin console itself, then credentials from outside services in the order users meet them
    // (sign in, pay, receive codes), then events pushed out to the owner's own systems.
    { key: 'account', label: '账户管理', icon: UserCog, visible: () => isSuperAdmin.value },
    { key: 'security', label: '安全配置', icon: ShieldCheck, visible: () => can('system:view') },
    { key: 'oauth', label: '登录应用', icon: KeyRound, visible: () => can('system:view') },
    { key: 'payments', label: '收款配置', icon: CreditCard, visible: () => can('payment:view') },
    { key: 'sender', label: '发信通道', icon: Send, visible: () => can('system:view') },
    { key: 'webhooks', label: '网络钩子', icon: Webhook, visible: () => can('system:view') },
];

const settingsTabs = computed<SettingsTab[]>(() =>
    allSettingsTabs.filter((tab) => (tab.visible ? tab.visible() : true)),
);

const isAllowedTabKey = (value: unknown): value is SettingsTabKey =>
    settingsTabs.value.some((tab) => tab.key === value);

const defaultTabKey = computed<SettingsTabKey>(() => settingsTabs.value[0]?.key ?? 'security');

const activeTab = ref<SettingsTabKey>(
    isAllowedTabKey(route.query.tab) ? route.query.tab : defaultTabKey.value,
);

// Picking a tab drops its add or edit sub-view; a link that already names the tab keeps it.
watch(activeTab, (tab) => {
    const current = isAllowedTabKey(route.query.tab) ? route.query.tab : defaultTabKey.value;
    if (current === tab) return;
    router.replace({ query: { ...route.query, tab: tab === 'account' ? undefined : tab, view: undefined, id: undefined } });
});

// The 收款配置, 发信通道 and 登录应用 tabs show their list, the add form or the edit form of one item.
const subViewId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''));
const subView = computed<'list' | 'add' | 'edit'>(() => {
    if (route.query.view === 'add') return 'add';
    if (route.query.view === 'edit' && subViewId.value) return 'edit';
    return 'list';
});

watch([() => route.query.tab, settingsTabs], ([tab]) => {
    const nextTab = isAllowedTabKey(tab) ? tab : defaultTabKey.value;
    if (activeTab.value !== nextTab) activeTab.value = nextTab;
});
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
                            class="system-settings-nav-tabs-list grid w-full grid-cols-6 gap-0.5 rounded-lg border-0 bg-transparent p-2 sm:gap-1 xl:flex xl:flex-col xl:items-stretch"
                        >
                            <TabsTrigger
                                v-for="tab in settingsTabs"
                                :key="tab.key"
                                :value="tab.key"
                                :data-testid="`system-settings-tab-${tab.key}`"
                                class="flex h-9 w-full items-center justify-center gap-1.5 rounded-md px-0 text-center text-xs font-medium transition-colors sm:gap-2 sm:px-2 sm:text-sm"
                                @click="activeTab = tab.key"
                            >
                                <!-- One row keeps the sliding indicator on its axis; phones drop the icon and the side
                                     padding so four characters fit a sixth of a 360px screen. -->
                                <component :is="tab.icon" class="hidden h-4 w-4 shrink-0 sm:block" />
                                <span class="truncate">{{ tab.label }}</span>
                            </TabsTrigger>
                        </TabsList>
                    </Tabs>
                </div>
            </aside>
            <section class="app-content-panel flex min-w-0 flex-1 rounded-lg border border-border/70 p-2 text-card-foreground shadow-sm" data-testid="system-settings-content">
                <SystemAccountManagement v-if="activeTab === 'account'" />
                <SystemSecuritySettings v-else-if="activeTab === 'security'" />
                <template v-else-if="activeTab === 'payments'">
                    <SystemMerchantConfigForm v-if="subView === 'add' && can('payment:update')" key="add" />
                    <SystemMerchantConfigForm v-else-if="subView === 'edit' && can('payment:update')" :key="`edit-${subViewId}`" :config-id="subViewId" />
                    <SystemMerchantConfigs v-else />
                </template>
                <template v-else-if="activeTab === 'webhooks'">
                    <SystemWebhookForm v-if="subView === 'edit'" :key="`edit-${subViewId}`" :app-id="subViewId" />
                    <SystemWebhookDeliveries v-else-if="route.query.view === 'deliveries'" />
                    <SystemWebhookLines v-else />
                </template>
                <template v-else-if="activeTab === 'sender'">
                    <SystemSenderConfigForm v-if="subView === 'add'" key="add" />
                    <SystemSenderConfigForm v-else-if="subView === 'edit'" :key="`edit-${subViewId}`" :config-id="subViewId" />
                    <SystemSenderConfigs v-else />
                </template>
                <template v-else>
                    <SystemOAuthAppForm v-if="subView === 'add'" key="add" />
                    <SystemOAuthAppForm v-else-if="subView === 'edit'" :key="`edit-${subViewId}`" :issuer="subViewId" />
                    <SystemOAuthApps v-else />
                </template>
            </section>
        </div>
    </div>
</template>
