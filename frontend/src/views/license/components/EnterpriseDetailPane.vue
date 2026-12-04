<script setup lang="ts">
// EnterpriseDetailPane: one organization with its seat counts and actions on top and its tabs below,
// which follow its member mode; on phones it takes the whole page with a way back to the list.
import { computed, reactive, watch, type Component } from 'vue';
import { useClipboard } from '@vueuse/core';
import {
    AlertTriangle, Ban, Building2, CalendarPlus, ChevronLeft, CircleCheck, CirclePlus, Copy, Fingerprint, History, KeySquare, MonitorSmartphone, MoreHorizontal, Pencil,
    RefreshCw, ShieldUser, Trash2, Users,
} from 'lucide-vue-next';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useToast } from '@/composables/useToast';
import {
    ENTERPRISE_STATE_CLASSES,
    ENTERPRISE_STATE_LABELS,
    enterpriseSeatSummary,
    enterpriseState,
    enterpriseTabs,
    isPerUser,
    type Enterprise,
    type EnterpriseTab,
} from '@/types/enterprise';
import { formatDateTime } from '@/utils/formatters';
import EnterpriseAdminsTab from './EnterpriseAdminsTab.vue';
import EnterpriseCredentialsTab from './EnterpriseCredentialsTab.vue';
import EnterpriseDevicesTab from './EnterpriseDevicesTab.vue';
import EnterpriseMembersTab from './EnterpriseMembersTab.vue';
import EnterpriseProviderTab from './EnterpriseProviderTab.vue';
import EnterpriseSeatLogTab from './EnterpriseSeatLogTab.vue';
import { OWNER_ENTERPRISE_PORTAL, type EnterprisePortal } from './enterprisePortal';
import type { EnterpriseFooterCount } from './EnterpriseToolbar.vue';

const TAB_COUNT_UNITS: Partial<Record<EnterpriseTab, string>> = {
    credentials: '套',
    devices: '台',
    members: '人',
    seats: '条',
    admins: '个',
};

const TABS: Array<{ value: EnterpriseTab; label: string; icon: Component }> = [
    { value: 'credentials', label: '共用凭据', icon: KeySquare },
    { value: 'devices', label: '设备名单', icon: MonitorSmartphone },
    { value: 'members', label: '成员名单', icon: Users },
    { value: 'provider', label: '身份来源', icon: Fingerprint },
    { value: 'seats', label: '席位记录', icon: History },
    { value: 'admins', label: '管理账号', icon: ShieldUser },
];

const props = withDefaults(defineProps<{
    enterprise: Enterprise | null;
    tab: EnterpriseTab;
    appId: string;
    notFound: boolean;
    loadError: string;
    // Phones show the pane on its own, with a way back to the list.
    showBack: boolean;
    portal?: EnterprisePortal;
}>(), {
    portal: () => OWNER_ENTERPRISE_PORTAL,
});

const emit = defineEmits<{
    'switch-tab': [tab: EnterpriseTab];
    back: [];
    retry: [];
    edit: [];
    // Open a seat order for this organization.
    renew: [];
    'add-seats': [];
    disable: [];
    enable: [];
    delete: [];
    changed: [];
    refresh: [];
    'footer-count': [value: EnterpriseFooterCount | null];
}>();

const toast = useToast();
const { copy } = useClipboard();

const state = computed(() => props.enterprise ? enterpriseState(props.enterprise) : 'active');
const tabs = computed(() => {
    const shown = enterpriseTabs(props.enterprise, props.portal.tabs);
    return TABS.filter(item => shown.includes(item.value));
});
const availableTabSet = computed(() => new Set(tabs.value.map(item => item.value)));

// Keep visited tab panes mounted so switching back never unmounts them or flashes a spinner.
const visitedTabs = reactive(new Set<EnterpriseTab>([props.tab]));
watch(() => props.tab, next => {
    visitedTabs.add(next);
}, { immediate: true });

const tabCounts = reactive<Partial<Record<EnterpriseTab, number | null>>>({});
function setTabCount(tab: EnterpriseTab, count: number | null) {
    tabCounts[tab] = count;
}

const activeFooterCount = computed<EnterpriseFooterCount | null>(() => {
    if (!props.enterprise) return null;
    const unit = TAB_COUNT_UNITS[props.tab];
    const count = tabCounts[props.tab];
    if (!unit || count == null) return null;
    return { count, unit };
});
watch(activeFooterCount, value => emit('footer-count', value), { immediate: true });
// The enterprise admin keeps working on a disabled organization; the note says why machines stay out.
const disabledNotice = computed(() => props.portal.orgAdmin && props.enterprise?.status === 'disabled');
const endText = computed(() => {
    const enterprise = props.enterprise;
    if (enterprise?.seat_cap === 0) return '未开通';
    return enterprise?.expires_at ? `到期 ${formatDateTime(enterprise.expires_at, 'date')}` : '不到期';
});

function copyOrgId() {
    if (!props.enterprise?.organization_id) return;
    copy(props.enterprise.organization_id);
    toast.success('已复制企业 ID');
}

const underlineTabTriggerClass = 'relative h-10 shrink-0 rounded-none bg-transparent px-2.5 py-0 text-xs font-medium text-muted-foreground shadow-none transition-colors hover:text-foreground data-[state=active]:bg-transparent data-[state=active]:text-primary data-[state=active]:shadow-none sm:px-3 sm:text-sm';
</script>

<template>
    <Card data-testid="enterprise-detail" class="app-content-panel flex min-h-0 flex-1 flex-col overflow-hidden shadow-none border-muted">
        <p v-if="disabledNotice" data-testid="enterprise-disabled-notice" class="mx-4 mt-4 flex items-center gap-2 rounded-md bg-warning/10 px-3 py-2 text-xs text-warning">
            <AlertTriangle class="h-3.5 w-3.5 shrink-0" />
            <span class="sm:hidden">企业已停用，机器登录不了</span>
            <span class="hidden sm:inline">企业已停用，机器登录不了；名单照样能改，会长启用后生效</span>
        </p>
        <div v-if="showBack" class="shrink-0 px-2 pt-2">
            <Button data-testid="enterprise-detail-back" variant="ghost" size="sm" class="h-8 px-2 text-xs text-muted-foreground hover:text-foreground" @click="emit('back')">
                <ChevronLeft class="w-4 h-4 mr-0.5" /> 企业列表
            </Button>
        </div>
        <div data-testid="enterprise-detail-header" :class="['flex min-w-0 shrink-0 items-center gap-3 px-4 pb-3', showBack ? 'pt-1' : 'pt-4']">
            <template v-if="enterprise">
                <div class="min-w-0 flex-1">
                    <div class="flex min-w-0 flex-wrap items-center gap-2">
                        <h2 data-testid="enterprise-detail-name" class="truncate text-base font-semibold text-foreground">{{ enterprise.name }}</h2>
                        <Badge data-testid="enterprise-detail-state" :class="['h-5 shrink-0 border-transparent text-[10px] shadow-none', ENTERPRISE_STATE_CLASSES[state]]">
                            {{ ENTERPRISE_STATE_LABELS[state] }}
                        </Badge>
                        <Badge variant="outline" class="h-5 shrink-0 border-border/70 text-[10px] font-normal text-muted-foreground">
                            {{ isPerUser(enterprise) ? '按人' : '共用' }}
                        </Badge>
                        <button
                            type="button"
                            data-testid="enterprise-detail-id-copy"
                            class="hidden h-5 shrink-0 items-center gap-1 rounded-md bg-muted/50 px-1.5 font-mono text-[10px] text-muted-foreground transition-colors hover:bg-muted hover:text-foreground sm:inline-flex"
                            @click="copyOrgId"
                        >
                            <span>{{ enterprise.organization_id }}</span>
                            <Copy class="h-2.5 w-2.5" />
                        </button>
                    </div>
                    <p data-testid="enterprise-detail-summary" class="mt-1 truncate text-xs tabular-nums text-muted-foreground">
                        <span class="sm:hidden">{{ enterpriseSeatSummary(enterprise, true) }}</span>
                        <span class="hidden sm:inline">{{ enterpriseSeatSummary(enterprise) }} · {{ endText }}</span>
                    </p>
                </div>
                <div v-if="portal.manageOrganization" data-testid="enterprise-detail-actions" class="flex shrink-0 items-center gap-1 sm:gap-1.5">
                    <template v-if="enterprise.status === 'active'">
                        <Button data-testid="enterprise-renew" variant="outline" size="sm" class="app-control-panel hidden h-8 px-2.5 text-xs sm:inline-flex" @click="emit('renew')">
                            <CalendarPlus class="w-3.5 h-3.5 mr-1.5" /> 续期
                        </Button>
                        <Button data-testid="enterprise-add-seats" variant="outline" size="sm" class="app-control-panel hidden h-8 px-2.5 text-xs sm:inline-flex" @click="emit('add-seats')">
                            <CirclePlus class="w-3.5 h-3.5 mr-1.5" /> 加购
                        </Button>
                        <span aria-hidden="true" class="mx-0.5 hidden h-4 w-px bg-border/70 sm:inline-block" />
                    </template>
                    <TooltipButton data-testid="enterprise-edit" label="编辑企业" variant="ghost" size="icon" class="hidden h-8 w-8 text-muted-foreground hover:text-foreground sm:inline-flex" @click="emit('edit')">
                        <Pencil class="w-4 h-4" />
                    </TooltipButton>
                    <TooltipButton v-if="enterprise.status === 'active'" data-testid="enterprise-disable" label="停用企业" variant="ghost" size="icon" class="hidden h-8 w-8 text-muted-foreground hover:text-destructive sm:inline-flex" @click="emit('disable')">
                        <Ban class="w-4 h-4" />
                    </TooltipButton>
                    <template v-else>
                        <TooltipButton data-testid="enterprise-enable" label="启用企业" variant="ghost" size="icon" class="hidden h-8 w-8 text-muted-foreground hover:text-primary sm:inline-flex" @click="emit('enable')">
                            <CircleCheck class="w-4 h-4" />
                        </TooltipButton>
                        <TooltipButton data-testid="enterprise-delete" label="删除企业" variant="ghost" size="icon" class="hidden h-8 w-8 text-muted-foreground hover:text-destructive sm:inline-flex" @click="emit('delete')">
                            <Trash2 class="w-4 h-4" />
                        </TooltipButton>
                    </template>
                    <!-- Phones get the same actions as icon buttons. -->
                    <TooltipButton data-testid="enterprise-mobile-edit" label="编辑" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground sm:hidden" @click="emit('edit')">
                        <Pencil class="w-4 h-4" />
                    </TooltipButton>
                    <TooltipButton v-if="enterprise.status === 'active'" data-testid="enterprise-mobile-disable" label="停用" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground sm:hidden" @click="emit('disable')">
                        <Ban class="w-4 h-4" />
                    </TooltipButton>
                    <template v-else>
                        <TooltipButton data-testid="enterprise-mobile-enable" label="启用" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground sm:hidden" @click="emit('enable')">
                            <CircleCheck class="w-4 h-4" />
                        </TooltipButton>
                        <TooltipButton data-testid="enterprise-mobile-delete" label="删除" variant="ghost" size="icon" class="h-8 w-8 text-destructive sm:hidden" @click="emit('delete')">
                            <Trash2 class="w-4 h-4" />
                        </TooltipButton>
                    </template>
                    <!-- Seat orders fold into a menu on phones. -->
                    <div v-if="enterprise.status === 'active'" class="sm:hidden">
                        <DropdownMenu>
                            <TooltipDropdownMenuTriggerButton data-testid="enterprise-mobile-menu" label="更多操作" class="h-8 w-8">
                                <MoreHorizontal class="h-4 w-4" />
                            </TooltipDropdownMenuTriggerButton>
                            <DropdownMenuContent align="end">
                                <DropdownMenuItem data-testid="enterprise-mobile-renew" @click="emit('renew')"><CalendarPlus class="mr-2 h-4 w-4" /> 续期</DropdownMenuItem>
                                <DropdownMenuItem data-testid="enterprise-mobile-add-seats" @click="emit('add-seats')"><CirclePlus class="mr-2 h-4 w-4" /> 加购</DropdownMenuItem>
                            </DropdownMenuContent>
                        </DropdownMenu>
                    </div>
                </div>
            </template>
            <div v-else class="h-10 flex-1" />
            <!-- Without the organization's own actions, the header keeps a way to reload it. -->
            <TooltipButton
                v-if="enterprise && !portal.manageOrganization"
                data-testid="enterprise-refresh"
                label="刷新"
                variant="ghost"
                size="icon"
                class="h-8 w-8 shrink-0 text-muted-foreground hover:text-foreground"
                @click="emit('refresh')"
            >
                <RefreshCw class="h-4 w-4" />
            </TooltipButton>
        </div>

        <div v-if="!enterprise" class="px-4 pb-4 pt-2">
            <ListEmptyState v-if="notFound" :icon="Building2" message="企业不存在或已删除" compact>
                <Button v-if="showBack" variant="outline" size="sm" @click="emit('back')">返回列表</Button>
            </ListEmptyState>
            <ListErrorState v-else-if="loadError" title="企业暂时不可用" :message="loadError" @retry="emit('retry')" />
            <ListLoadingState v-else />
        </div>

        <Tabs v-else :model-value="tab" class="flex min-h-0 flex-1 flex-col" @update:model-value="emit('switch-tab', String($event) as EnterpriseTab)">
            <div class="shrink-0 overflow-x-auto overflow-y-hidden border-b border-border/70 px-4 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
                <TabsList data-testid="enterprise-detail-tabs" class="hexlm-tabs-list--underline inline-flex h-10 w-max min-w-full justify-start gap-1 rounded-none bg-transparent p-0 sm:min-w-0">
                    <TabsTrigger
                        v-for="item in tabs"
                        :key="item.value"
                        :value="item.value"
                        :data-testid="`enterprise-detail-tab-${item.value}`"
                        :class="underlineTabTriggerClass"
                    >
                        <!-- Four tabs fit a phone only without their icons. -->
                        <component :is="item.icon" class="hidden w-3.5 h-3.5 mr-1.5 sm:inline" />
                        {{ item.label }}
                    </TabsTrigger>
                </TabsList>
            </div>
            <div data-testid="enterprise-detail-body" class="min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-4 pb-4 pt-3">
                <TabsContent :force-mount="true" value="members" class="mt-0 data-[state=inactive]:hidden">
                    <EnterpriseMembersTab
                        v-if="visitedTabs.has('members') && availableTabSet.has('members')"
                        :enterprise="enterprise"
                        :portal="portal"
                        :active="tab === 'members'"
                        @changed="emit('changed')"
                        @count-change="setTabCount('members', $event)"
                    />
                </TabsContent>
                <TabsContent :force-mount="true" value="provider" class="mt-0 data-[state=inactive]:hidden">
                    <EnterpriseProviderTab
                        v-if="visitedTabs.has('provider') && availableTabSet.has('provider')"
                        :enterprise="enterprise"
                        :portal="portal"
                        :active="tab === 'provider'"
                    />
                </TabsContent>
                <TabsContent :force-mount="true" value="credentials" class="mt-0 data-[state=inactive]:hidden">
                    <EnterpriseCredentialsTab
                        v-if="visitedTabs.has('credentials') && availableTabSet.has('credentials')"
                        :enterprise="enterprise"
                        :app-id="appId"
                        :portal="portal"
                        :active="tab === 'credentials'"
                        @changed="emit('changed')"
                        @count-change="setTabCount('credentials', $event)"
                    />
                </TabsContent>
                <TabsContent :force-mount="true" value="devices" class="mt-0 data-[state=inactive]:hidden">
                    <EnterpriseDevicesTab
                        v-if="visitedTabs.has('devices') && availableTabSet.has('devices')"
                        :enterprise="enterprise"
                        :portal="portal"
                        :active="tab === 'devices'"
                        @changed="emit('changed')"
                        @count-change="setTabCount('devices', $event)"
                    />
                </TabsContent>
                <TabsContent :force-mount="true" value="seats" class="mt-0 data-[state=inactive]:hidden">
                    <EnterpriseSeatLogTab
                        v-if="visitedTabs.has('seats') && availableTabSet.has('seats')"
                        :enterprise="enterprise"
                        :portal="portal"
                        :active="tab === 'seats'"
                        @count-change="setTabCount('seats', $event)"
                    />
                </TabsContent>
                <TabsContent v-if="portal.tabs.includes('admins')" :force-mount="true" value="admins" class="mt-0 data-[state=inactive]:hidden">
                    <EnterpriseAdminsTab
                        v-if="visitedTabs.has('admins') && availableTabSet.has('admins')"
                        :enterprise="enterprise"
                        :active="tab === 'admins'"
                        @count-change="setTabCount('admins', $event)"
                    />
                </TabsContent>
            </div>
        </Tabs>
    </Card>
</template>
