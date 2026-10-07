<script setup lang="ts">
// EnterpriseDetailPane: one organization with its seat counts and actions on top and its tabs below,
// which follow its member mode; on phones it takes the whole page with a way back to the list.
import { computed, type Component } from 'vue';
import {
    AlertTriangle, Ban, Building2, CalendarPlus, ChevronLeft, CircleCheck, CirclePlus, Fingerprint, History, KeySquare, MonitorSmartphone, MoreHorizontal, Pencil,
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
import { pageTabsTriggerClass } from '@/layout/pageActions';
import {
    ENTERPRISE_STATE_CLASSES,
    ENTERPRISE_STATE_LABELS,
    enterpriseSeatSummary,
    enterpriseState,
    enterpriseTabs,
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
}>();

const state = computed(() => props.enterprise ? enterpriseState(props.enterprise) : 'active');
const tabs = computed(() => {
    const shown = enterpriseTabs(props.enterprise, props.portal.tabs);
    return TABS.filter(item => shown.includes(item.value));
});
// The enterprise admin keeps working on a disabled organization; the note says why machines stay out.
const disabledNotice = computed(() => props.portal.orgAdmin && props.enterprise?.status === 'disabled');
const endText = computed(() => {
    const enterprise = props.enterprise;
    if (enterprise?.seat_cap === 0) return '未开通';
    return enterprise?.expires_at ? `到期 ${formatDateTime(enterprise.expires_at, 'date')}` : '不到期';
});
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
        <div data-testid="enterprise-detail-header" :class="['flex min-w-0 shrink-0 items-center gap-2 px-4', showBack ? 'pt-1' : 'pt-4']">
            <template v-if="enterprise">
                <div class="min-w-0 flex-1">
                    <div class="flex min-w-0 items-center gap-2">
                        <h2 data-testid="enterprise-detail-name" class="truncate text-base font-bold text-foreground">{{ enterprise.name }}</h2>
                        <Badge data-testid="enterprise-detail-state" :class="['h-5 shrink-0 border-transparent text-[10px] shadow-none', ENTERPRISE_STATE_CLASSES[state]]">
                            {{ ENTERPRISE_STATE_LABELS[state] }}
                        </Badge>
                    </div>
                    <p data-testid="enterprise-detail-summary" class="mt-0.5 truncate text-xs text-muted-foreground">
                        <span class="sm:hidden">{{ enterpriseSeatSummary(enterprise, true) }}</span>
                        <span class="hidden sm:inline">{{ enterpriseSeatSummary(enterprise) }} · {{ endText }}</span>
                    </p>
                </div>
                <div v-if="portal.manageOrganization" data-testid="enterprise-detail-actions" class="flex shrink-0 items-center gap-1 sm:gap-2">
                    <template v-if="enterprise.status === 'active'">
                        <Button data-testid="enterprise-renew" variant="outline" size="sm" class="hidden h-8 text-xs sm:inline-flex" @click="emit('renew')">
                            <CalendarPlus class="w-3.5 h-3.5 mr-1.5" /> 续期
                        </Button>
                        <Button data-testid="enterprise-add-seats" variant="outline" size="sm" class="hidden h-8 text-xs sm:inline-flex" @click="emit('add-seats')">
                            <CirclePlus class="w-3.5 h-3.5 mr-1.5" /> 加购
                        </Button>
                    </template>
                    <Button data-testid="enterprise-edit" variant="outline" size="sm" class="hidden h-8 text-xs sm:inline-flex" @click="emit('edit')">
                        <Pencil class="w-3.5 h-3.5 mr-1.5" /> 编辑
                    </Button>
                    <Button v-if="enterprise.status === 'active'" data-testid="enterprise-disable" variant="outline" size="sm" class="hidden h-8 text-xs sm:inline-flex" @click="emit('disable')">
                        <Ban class="w-3.5 h-3.5 mr-1.5" /> 停用
                    </Button>
                    <template v-else>
                        <Button data-testid="enterprise-enable" variant="outline" size="sm" class="hidden h-8 text-xs sm:inline-flex" @click="emit('enable')">
                            <CircleCheck class="w-3.5 h-3.5 mr-1.5" /> 启用
                        </Button>
                        <Button data-testid="enterprise-delete" variant="outline" size="sm" class="hidden h-8 text-xs text-destructive hover:text-destructive sm:inline-flex" @click="emit('delete')">
                            <Trash2 class="w-3.5 h-3.5 mr-1.5" /> 删除
                        </Button>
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
            <div class="shrink-0 overflow-x-auto overflow-y-hidden px-4 pb-1 pt-3 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
                <TabsList data-testid="enterprise-detail-tabs" class="inline-flex h-10 w-max min-w-full border p-[3px] xl:min-w-0">
                    <TabsTrigger
                        v-for="item in tabs"
                        :key="item.value"
                        :value="item.value"
                        :data-testid="`enterprise-detail-tab-${item.value}`"
                        :class="[pageTabsTriggerClass, 'flex-1']"
                    >
                        <!-- Four tabs fit a phone only without their icons. -->
                        <component :is="item.icon" class="hidden w-4 h-4 mr-1 sm:mr-2 sm:inline" />
                        {{ item.label }}
                    </TabsTrigger>
                </TabsList>
            </div>
            <div data-testid="enterprise-detail-body" class="min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-4 pb-4 pt-2">
                <TabsContent value="members" class="mt-0">
                    <EnterpriseMembersTab :enterprise="enterprise" :portal="portal" @changed="emit('changed')" />
                </TabsContent>
                <TabsContent value="provider" class="mt-0">
                    <EnterpriseProviderTab :enterprise="enterprise" :portal="portal" />
                </TabsContent>
                <TabsContent value="credentials" class="mt-0">
                    <EnterpriseCredentialsTab :enterprise="enterprise" :app-id="appId" :portal="portal" @changed="emit('changed')" />
                </TabsContent>
                <TabsContent value="devices" class="mt-0">
                    <EnterpriseDevicesTab :enterprise="enterprise" :portal="portal" @changed="emit('changed')" />
                </TabsContent>
                <TabsContent value="seats" class="mt-0">
                    <EnterpriseSeatLogTab :enterprise="enterprise" :portal="portal" />
                </TabsContent>
                <TabsContent v-if="portal.tabs.includes('admins')" value="admins" class="mt-0">
                    <EnterpriseAdminsTab :enterprise="enterprise" />
                </TabsContent>
            </div>
        </Tabs>
    </Card>
</template>
