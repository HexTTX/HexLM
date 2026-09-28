/******************************************************************************
 *  File: frontend/src/views/agent/AgentList.vue
 *  Description: Vue component AgentList for AgentList, with script setup and template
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

﻿<script setup lang="ts">
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { ref, computed, nextTick, onMounted, onUnmounted, onUpdated, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import {
    Users, Plus, Edit, Trash2, Eye, MoreHorizontal, TrendingUp,
    ShoppingCart, Crown, Medal, Award, UserCheck, UserX,
    Lightbulb, HelpCircle, ChevronLeft, ChevronRight, Phone, Mail, Calendar, Package,
    Check, RefreshCw, Loader2, KeyRound
} from 'lucide-vue-next';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { useAppStore } from '@/stores/app';
import { useListViewport } from '@/composables/useListViewport';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { formatMoneyShort, formatDateTime } from '@/utils/formatters';
import type { Agent, AgentGrant, AgentStatus } from '@/types';
import { AGENT_GRANT_OPTIONS, agentLevelConfig, agentStatusConfig } from '@/types';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import { accountPasswordMaxLength, validateAccountPassword } from '@/utils/passwordPolicy';

const toast = useToast();
const appStore = useAppStore();
const { isDesktopListViewport } = useListViewport();
const { isCompactDesktopViewport, isWideDesktopViewport } = useAdminViewport();
const agentListScrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.agent_enabled,
    configTab: 'trial'
});

// 代理等级图标映射
const levelIcons = { gold: Crown, silver: Medal, bronze: Award };

// 数据状态
const agents = ref<Agent[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);

const searchQuery = ref('');
type AgentStatusFilter = 'all' | AgentStatus;
interface AgentListParams {
    status?: AgentStatus;
    keyword?: string;
}
const statusOptions: Array<{ value: AgentStatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'active', label: '正常' },
    { value: 'pending', label: '待审核' },
    { value: 'inactive', label: '停用' },
];
const statusFilter = ref<AgentStatusFilter>('all');

// 加载代理商列表
const loadAgents = async (refresh = false) => {
    if (moduleDisabled.value) {
        agents.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = agents.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        agents.value = [];
    }
    loadError.value = '';
    try {
        const params: AgentListParams = {};
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value.trim();

        const res = await api.get('agents', { params });
        agents.value = res.data.items || [];
        return true;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '加载代理商列表失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
        void nextTick(syncAndObserveAgentDesktopGrid);
    }
};


const refreshAgents = async () => {
    const loaded = await loadAgents(true);
    if (loaded) {
        toast.success('代理商列表已刷新');
    }
};

// 加载应用列表
onMounted(async () => {
    await checkModuleStatus();
    appStore.fetchApps();
    loadAgents();
    window.addEventListener('resize', syncAndObserveAgentDesktopGrid);
    void nextTick(syncAndObserveAgentDesktopGrid);
});

onUnmounted(() => {
    window.removeEventListener('resize', syncAndObserveAgentDesktopGrid);
    agentDesktopGridObserver?.disconnect();
    agentDesktopGridObserver = null;
    agentDesktopGridObservedTargets = [];
    if (agentDesktopGridFrame !== null) {
        window.cancelAnimationFrame(agentDesktopGridFrame);
        agentDesktopGridFrame = null;
    }
});

onUpdated(() => {
    syncAndObserveAgentDesktopGrid();
});

// 监听应用切换
watch(() => appStore.currentAppId, async () => {
    await checkModuleStatus();
    loadAgents();
});

// 监听筛选变化
const debouncedLoadAgents = useDebounceFn(() => {
    loadAgents();
}, 300);

watch([statusFilter, searchQuery], () => {
    debouncedLoadAgents();
});

const filteredAgents = computed(() => agents.value);

watch(agents, () => {
    void nextTick(syncAndObserveAgentDesktopGrid);
}, { flush: 'post' });

// 编辑弹窗
const editDialogOpen = ref(false);
const detailDialogOpen = ref(false);
const isNewAgent = ref(false);
const editingAgent = ref<Partial<Agent> & { password?: string }>({});
const viewingAgent = ref<Agent | null>(null);
const saving = ref(false);
const expandedDesktopAgentId = ref<string | null>(null);
const agentDesktopGridStyle = ref<Record<string, string>>({});
let agentDesktopGridObserver: ResizeObserver | null = null;
let agentDesktopGridObservedTargets: HTMLElement[] = [];
let agentDesktopGridFrame: number | null = null;

const toggleDesktopAgent = (agentId: string) => {
    expandedDesktopAgentId.value = expandedDesktopAgentId.value === agentId ? null : agentId;
};


const syncAgentDesktopGrid = () => {
    if (typeof window === 'undefined' || !isWideDesktopViewport.value) {
        agentDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    const firstDesktopRow = document.querySelector<HTMLElement>('[data-testid="agent-desktop-row"]');
    if (!searchField || !filters || !firstDesktopRow) return;

    const contentRect = firstDesktopRow.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    if (Math.abs(searchRect.top - filterRect.top) > 2 || contentRect.width === 0) return;

    const statusDivider = (searchRect.right + filterRect.left) / 2 - contentRect.left;
    const levelWidth = 72;
    const discountWidth = 76;
    const commissionWidth = 76;
    const balanceWidth = 104;
    const statusWidth = 76;
    const primaryWidth = statusDivider - levelWidth - discountWidth - commissionWidth - balanceWidth;
    const actionsWidth = contentRect.width - statusDivider - statusWidth;
    if (primaryWidth < 180 || actionsWidth < 120) return;

    const roundWidth = (width: number) => Math.round(width * 100) / 100;
    agentDesktopGridStyle.value = {
        gridTemplateColumns: `${roundWidth(primaryWidth)}px ${levelWidth}px ${discountWidth}px ${commissionWidth}px ${balanceWidth}px ${statusWidth}px ${roundWidth(actionsWidth)}px`
    };
};

const scheduleAgentDesktopGridSync = () => {
    if (typeof window === 'undefined' || agentDesktopGridFrame !== null) return;
    agentDesktopGridFrame = window.requestAnimationFrame(() => {
        agentDesktopGridFrame = null;
        syncAgentDesktopGrid();
    });
};

const syncAndObserveAgentDesktopGrid = () => {
    if (typeof window === 'undefined') return;
    if (!isWideDesktopViewport.value) {
        agentDesktopGridStyle.value = {};
        agentDesktopGridObserver?.disconnect();
        agentDesktopGridObservedTargets = [];
        return;
    }
    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) return;

    syncAgentDesktopGrid();
    scheduleAgentDesktopGridSync();
    if (typeof ResizeObserver === 'undefined') return;

    const firstDesktopRow = document.querySelector<HTMLElement>('[data-testid="agent-desktop-row"]');
    if (!firstDesktopRow) return;
    const targets = [firstDesktopRow, searchField, filters];
    if (!agentDesktopGridObserver || !targets.every(target => agentDesktopGridObservedTargets.includes(target))) {
        agentDesktopGridObserver?.disconnect();
        agentDesktopGridObservedTargets = targets;
        agentDesktopGridObserver = new ResizeObserver(() => {
            syncAgentDesktopGrid();
            scheduleAgentDesktopGridSync();
        });
        targets.forEach(target => agentDesktopGridObserver?.observe(target));
    }
};

const openEditDialog = (agent?: Agent) => {
    if (agent) {
        editingAgent.value = { ...agent, password: '', authorized_apps: [...(agent.authorized_apps || [])], granted_cfg: [...(agent.granted_cfg || [])] };
        isNewAgent.value = false;
    } else {
        editingAgent.value = {
            name: '',
            contact: '',
            phone: '',
            email: '',
            username: '',
            password: '',
            level: 'bronze',
            status: 'active',
            commission_rate: 3,
            balance: 0,
            authorized_apps: [],
            granted_cfg: []
        };
        isNewAgent.value = true;
    }
    editDialogOpen.value = true;
};

// 切换应用授权
const toggleAppAuth = (appId: string, checked: boolean | 'indeterminate') => {
    if (!editingAgent.value.authorized_apps) {
        editingAgent.value.authorized_apps = [];
    }

    if (checked === true) {
        if (!editingAgent.value.authorized_apps.includes(appId)) {
            editingAgent.value.authorized_apps.push(appId);
        }
    } else {
        const index = editingAgent.value.authorized_apps.indexOf(appId);
        if (index > -1) {
            editingAgent.value.authorized_apps.splice(index, 1);
        }
    }
};

// 委托权限开关：默认关闭，保存时随代理商资料一起提交
const hasGrant = (grant: AgentGrant) => editingAgent.value.granted_cfg?.includes(grant) ?? false;
const setGrant = (grant: AgentGrant, enabled: boolean) => {
    const current = (editingAgent.value.granted_cfg || []).filter(item => item !== grant);
    editingAgent.value.granted_cfg = enabled ? [...current, grant] : current;
};

// 获取应用名称
const getAppName = (appId: string) => {
    return appStore.apps.find(app => app.app_id === appId)?.name || `应用${appId}`;
};

const viewDetail = (agent: Agent) => {
    viewingAgent.value = agent;
    detailDialogOpen.value = true;
};

const saveAgent = async () => {
    if (!editingAgent.value.name) {
        toast.warning('请输入代理商名称');
        return;
    }
    if (!editingAgent.value.username?.trim()) {
        toast.warning('请输入代理登录账号');
        return;
    }
    if (isNewAgent.value && !editingAgent.value.password?.trim()) {
        toast.warning('请输入代理登录密码');
        return;
    }
    const password = editingAgent.value.password?.trim() || '';
    if (password) {
        const passwordError = validateAccountPassword(password);
        if (passwordError) {
            toast.warning(passwordError);
            return;
        }
    }

    const payload = {
        ...editingAgent.value,
        name: editingAgent.value.name?.trim(),
        contact: editingAgent.value.contact?.trim() || '',
        phone: editingAgent.value.phone?.trim() || '',
        email: editingAgent.value.email?.trim() || '',
        username: editingAgent.value.username?.trim(),
        password,
        authorized_apps: [...(editingAgent.value.authorized_apps || [])],
        granted_cfg: AGENT_GRANT_OPTIONS.map(option => option.value).filter(hasGrant),
    };

    saving.value = true;
    try {
        if (isNewAgent.value) {
            await api.post('agents', payload);
            toast.success('代理商已创建');
        } else {
            await api.put(`/agents/${editingAgent.value.id}`, payload);
            toast.success('代理商已更新');
        }
        editDialogOpen.value = false;
        loadAgents();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败'));
    } finally {
        saving.value = false;
    }
};

const toggleStatus = async (agent: Agent) => {
    const newStatus: AgentStatus = agent.status === 'active' ? 'inactive' : 'active';
    try {
        await api.put(`/agents/${agent.id}/status`, { status: newStatus });
        agent.status = newStatus;
        newStatus === 'active' ? toast.enabled('代理商已启用') : toast.disabled('代理商已停用');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败'));
    }
};

// 删除确认弹窗
const deleteDialogOpen = ref(false);
const deletingAgent = ref<Agent | null>(null);
const deletingAgentId = ref('');

const confirmDelete = (agent: Agent) => {
    deletingAgent.value = agent;
    deleteDialogOpen.value = true;
};

const doDelete = async () => {
    if (!deletingAgent.value || deletingAgentId.value) return;
    const agent = deletingAgent.value;
    deletingAgentId.value = agent.id;
    try {
        await api.delete(`/agents/${agent.id}`);
        toast.deleted('代理商已删除');
        loadAgents();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败'));
    } finally {
        deletingAgentId.value = '';
        deleteDialogOpen.value = false;
        deletingAgent.value = null;
    }
};

// 帮助
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '代理商管理说明',
        content: [
            '【代理等级】\n• 金牌: 7折拿货，15%佣金\n• 银牌: 8折拿货，10%佣金\n• 铜牌: 9折拿货，5%佣金',
            '【审核流程】\n新代理商注册后需要审核，审核通过后方可进行提卡操作。',
            '【佣金结算】\n佣金自动累积到余额，代理商可申请提现，T+1到账。',
            '【注意事项】\n• 停用代理商将无法登录和提卡\n• 删除代理商前请确保余额已清零'
        ],
        paged: true,
        currentIndex: 0
    };
};
</script>

<template>
    <ModuleDisabledState
        v-if="moduleLoading || moduleDisabled"
        :loading="moduleLoading"
        :disabled="moduleDisabled"
        title="游商机构已禁用"
        description="当前应用的游商机构未启用。如需使用代理商管理功能，请前往应用配置中开启「游商机构」选项。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
    <div v-else data-testid="agent-list-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton label="代理管理说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">代理管理说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="agent-list-header-refresh" label="刷新代理商列表" :loading="isRefreshing" @refresh="refreshAgents">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshAgents" :disabled="isRefreshing">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <Teleport v-if="!isCompactDesktopViewport" to="#page-header-actions" defer>
            <div class="flex w-full items-center gap-2 sm:w-auto">
                <Button
                    v-if="appStore.currentAppId"
                    data-testid="agent-list-desktop-add-button"
                    size="sm"
                    class="hidden h-8 text-xs sm:inline-flex"
                    @click="openEditDialog()"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 添加
                </Button>
                <Button
                    v-if="appStore.currentAppId"
                    data-testid="agent-list-mobile-add-button"
                    size="sm"
                    class="h-8 w-full sm:hidden"
                    @click="openEditDialog()"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 添加
                </Button>
            </div>
        </Teleport>

        <!-- 搜索和筛选 -->
        <ListSearchToolbar
            v-model="searchQuery"
            search-id="agent-search"
            search-label="搜索代理商"
            search-placeholder="搜索代理商名称或联系人..."
            :disabled="!appStore.currentAppId"
            filter-variant="tabs"
            mobile-inline-controls
        >
            <template #filters>
                <Label
                    id="agent-status-filter-label"
                    for="agent-status-filter"
                    class="sr-only"
                >
                    筛选代理状态
                </Label>
                <Select
                    id="agent-status-filter"
                    :model-value="statusFilter"
                    @update:model-value="value => statusFilter = value as AgentStatusFilter"
                >
                    <SelectTrigger
                        id="agent-status-filter-trigger"
                        aria-labelledby="agent-status-filter-label"
                        data-testid="agent-status-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-label="筛选代理状态"
                        :disabled="!appStore.currentAppId"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
                        <SelectItem v-for="opt in statusOptions" :key="opt.value" :value="opt.value">
                            {{ opt.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    :model-value="statusFilter"
                    :options="statusOptions"
                    ariaLabel="筛选代理状态"
                    test-id="agent-status-filter-tabs"
                    option-test-id-prefix="agent-status-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => statusFilter = value as AgentStatusFilter"
                />
            </template>
            <template #actions>
                <Button
                    v-if="isCompactDesktopViewport && appStore.currentAppId"
                    data-testid="agent-list-compact-add-button"
                    size="sm"
                    class="hidden h-9 text-xs sm:inline-flex xl:hidden"
                    @click="openEditDialog()"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 添加
                </Button>
            </template>
        </ListSearchToolbar>

        <div :ref="agentListScrollbarAlignment.setScrollContainer" data-testid="agent-list-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
        <div :ref="agentListScrollbarAlignment.setContentContainer" data-testid="agent-list-content" class="space-y-3 md:space-y-4">
        <!-- 加载状态 -->
        <ListLoadingState v-if="loading" />

        <ListErrorState
            v-else-if="loadError && filteredAgents.length === 0"
            title="代理商列表暂时不可用"
            :message="loadError"
            @retry="loadAgents"
        />

        <!-- 代理列表 -->
        <div v-else-if="filteredAgents.length > 0" class="space-y-4">
            <StaleDataAlert
                v-if="loadError"
                title="当前显示的是上次成功加载的代理商列表"
                :message="loadError"
                @retry="refreshAgents"
            />

            <div v-if="!isDesktopListViewport" class="grid gap-4 sm:hidden">
            <Card v-for="agent in filteredAgents" :key="agent.id"
                data-testid="agent-mobile-card"
                :class="cn('app-content-panel shadow-none border-muted hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 hover:scale-[1.01] transition-all duration-200 cursor-pointer sm:hidden', agent.status === 'inactive' && 'opacity-60')"
                @click="viewDetail(agent)">
                <CardContent class="p-4">
                    <div class="flex items-start justify-between mb-3">
                        <div class="flex items-center space-x-3">
                            <IdenticonAvatar :seed="agent.id || agent.username" kind="agent" size="md" :label="`${agent.name || agent.username || '代理商'}头像`" :data-testid="`agent-mobile-avatar-${agent.id}`" />
                            <div>
                                <div class="flex items-center space-x-2">
                                    <h3 class="font-bold">{{ agent.name }}</h3>
                                    <Badge :class="cn('text-[10px] h-4', agentLevelConfig[agent.level]?.bg, agentLevelConfig[agent.level]?.color)">{{ agentLevelConfig[agent.level]?.label || agent.level }}</Badge>
                                    <Badge :class="cn('text-[10px] h-4', agentStatusConfig[agent.status]?.bg, agentStatusConfig[agent.status]?.color)">
                                        {{ agentStatusConfig[agent.status]?.label || agent.status }}
                                    </Badge>
                                </div>
                                <p class="text-xs text-muted-foreground">{{ agent.contact }} · {{ agent.phone }}</p>
                            </div>
                        </div>
                        <DropdownMenu>
                            <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8" @click.stop>
                                <MoreHorizontal class="w-4 h-4" />
                            </TooltipDropdownMenuTriggerButton>
                            <DropdownMenuContent align="end">
                                <DropdownMenuItem @click.stop="openEditDialog(agent)">
                                    <Edit class="w-4 h-4 mr-2" /> 编辑
                                </DropdownMenuItem>
                                <DropdownMenuItem @click.stop="toggleStatus(agent)">
                                    <component :is="agent.status === 'active' ? UserX : UserCheck" class="w-4 h-4 mr-2" />
                                    {{ agent.status === 'pending' ? '审核通过' : agent.status === 'active' ? '停用' : '启用' }}
                                </DropdownMenuItem>
                                <DropdownMenuItem @click.stop="confirmDelete(agent)" class="text-destructive">
                                    <Trash2 class="w-4 h-4 mr-2" /> 删除
                                </DropdownMenuItem>
                            </DropdownMenuContent>
                        </DropdownMenu>
                    </div>

                    <div class="mb-3 grid grid-cols-1 gap-2 rounded-lg border border-border/50 bg-background/70 p-2.5 sm:grid-cols-3 sm:p-3">
                        <div class="flex items-center justify-between gap-2 sm:block sm:text-center">
                            <p class="text-[10px] text-muted-foreground sm:order-2">拿货折扣</p><p class="text-sm font-bold sm:order-1">{{ agent.discount_rate }}%</p>
                        </div>
                        <div class="flex items-center justify-between gap-2 sm:block sm:text-center">
                            <p class="text-[10px] text-muted-foreground">佣金比例</p><p class="text-sm font-bold">{{ agent.commission_rate }}%</p>
                        </div>
                        <div class="flex items-center justify-between gap-2 sm:block sm:text-center">
                            <p class="text-[10px] text-muted-foreground">账户余额</p><p class="text-sm font-bold text-amber-600">{{ formatMoneyShort(agent.balance || 0) }}</p>
                        </div>
                    </div>

                    <div class="flex items-center justify-between text-xs text-muted-foreground">
                        <span class="flex items-center">
                            <ShoppingCart class="w-3 h-3 mr-1" /> {{ agent.total_orders || 0 }} 单
                        </span>
                        <span class="flex items-center">
                            <Package class="w-3 h-3 mr-1" /> {{ agent.authorized_apps?.length || 0 }} 应用
                        </span>
                        <span class="flex items-center">
                            <TrendingUp class="w-3 h-3 mr-1" /> {{ formatMoneyShort(agent.total_sales || 0) }}
                        </span>
                    </div>
                </CardContent>
            </Card>
            </div>
            <Card v-if="isDesktopListViewport" class="app-content-panel hidden border-muted shadow-none sm:block">
                <CardContent class="p-0">
                    <div class="divide-y">
                        <div
                            v-for="agent in filteredAgents"
                            :key="agent.id"
                            data-testid="agent-desktop-row"
                            :data-grid-template="agentDesktopGridStyle.gridTemplateColumns || ''"
                            :aria-expanded="expandedDesktopAgentId === agent.id"
                            :class="cn('group hidden cursor-pointer items-center transition-colors hover:bg-muted/30 sm:grid sm:grid-cols-[minmax(0,1.65fr)_72px_76px_76px_104px_76px_128px] sm:py-0', agent.status === 'inactive' && 'opacity-60')"
                            :style="agentDesktopGridStyle"
                            @click="toggleDesktopAgent(agent.id)"
                        >
                            <div class="min-w-0 px-3 py-2">
                                <div class="flex min-w-0 items-center gap-2">
                                    <IdenticonAvatar :seed="agent.id || agent.username" kind="agent" size="sm" :label="`${agent.name || agent.username || '代理商'}头像`" :data-testid="`agent-desktop-avatar-${agent.id}`" />
                                    <div class="min-w-0">
                                        <p class="truncate text-sm font-semibold text-foreground">{{ agent.name }}</p>
                                        <p class="mt-0.5 truncate text-[10px] text-muted-foreground">{{ agent.contact || '-' }} · {{ agent.phone || agent.email || '-' }}</p>
                                    </div>
                                </div>
                            </div>
                            <div class="flex min-w-0 items-center justify-center border-l border-border/60 px-1 py-2">
                                <Badge :class="cn('h-5 shrink-0 text-[10px]', agentLevelConfig[agent.level]?.bg, agentLevelConfig[agent.level]?.color)">{{ agentLevelConfig[agent.level]?.label || agent.level }}</Badge>
                            </div>
                            <div class="min-w-0 border-l border-border/60 px-1 py-2 text-center"><p class="truncate text-sm font-semibold">{{ agent.discount_rate }}%</p><p class="text-[10px] text-muted-foreground">拿货</p></div>
                            <div class="min-w-0 border-l border-border/60 px-1 py-2 text-center"><p class="truncate text-sm font-semibold">{{ agent.commission_rate }}%</p><p class="text-[10px] text-muted-foreground">佣金</p></div>
                            <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center"><p class="truncate text-sm font-semibold tabular-nums">{{ formatMoneyShort(agent.balance || 0) }}</p><p class="text-[10px] text-muted-foreground">余额</p></div>
                            <div class="flex min-w-0 items-center justify-center border-l border-border/60 py-2"><Badge :class="cn('h-5 shrink-0 text-[10px]', agentStatusConfig[agent.status]?.bg, agentStatusConfig[agent.status]?.color)">{{ agentStatusConfig[agent.status]?.label || agent.status }}</Badge></div>
                            <div data-testid="agent-desktop-actions" class="flex min-w-0 items-center justify-end gap-1 border-l border-border px-2 py-2" @click.stop>
                                <TooltipButton data-testid="agent-desktop-detail-button" label="详情" variant="ghost" size="icon" class="h-8 w-8" @click="viewDetail(agent)"><Eye class="h-3.5 w-3.5" /></TooltipButton>
                                <TooltipButton data-testid="agent-desktop-edit-button" label="编辑" variant="ghost" size="icon" class="h-8 w-8" @click="openEditDialog(agent)"><Edit class="h-3.5 w-3.5" /></TooltipButton>
                                <DropdownMenu>
                                    <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8"><MoreHorizontal class="w-4 h-4" /></TooltipDropdownMenuTriggerButton>
                                    <DropdownMenuContent align="end">
                                        <DropdownMenuItem @click="toggleStatus(agent)"><component :is="agent.status === 'active' ? UserX : UserCheck" class="mr-2 h-4 w-4" /> {{ agent.status === 'pending' ? '审核通过' : agent.status === 'active' ? '停用' : '启用' }}</DropdownMenuItem>
                                        <DropdownMenuItem class="text-destructive" @click="confirmDelete(agent)"><Trash2 class="mr-2 h-4 w-4" /> 删除</DropdownMenuItem>
                                    </DropdownMenuContent>
                                </DropdownMenu>
                            </div>
                            <div v-if="expandedDesktopAgentId === agent.id" data-testid="agent-desktop-details" class="col-span-full hidden border-t border-border/60 bg-muted/10 py-2 text-xs text-muted-foreground sm:grid sm:grid-cols-[minmax(0,1.65fr)_72px_76px_76px_104px_76px_128px]" :style="agentDesktopGridStyle">
                                <p class="min-w-0 truncate px-3"><span class="mr-1 text-muted-foreground/70">账号</span>{{ agent.username || '-' }}</p>
                                <p class="min-w-0 truncate px-1 text-center"><span class="mr-1 text-muted-foreground/70">应用</span>{{ agent.authorized_apps?.length || 0 }}</p>
                                <p class="min-w-0 truncate px-1 text-center"><span class="mr-1 text-muted-foreground/70">订单</span>{{ agent.total_orders || 0 }}</p>
                                <div aria-hidden="true" />
                                <p class="min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">销售</span>{{ formatMoneyShort(agent.total_sales || 0) }}</p>
                                <div aria-hidden="true" />
                                <div aria-hidden="true" />
                            </div>
                        </div>
                    </div>
                </CardContent>
            </Card>
        </div>

        <!-- 空状态 -->
        <ListEmptyState v-else :icon="Users" message="代理商是管理级，无需创建应用" compact />
    </div>
    </div>

    <!-- 编辑代理商弹窗 -->
    <Dialog :open="editDialogOpen" @update:open="v => editDialogOpen = v">
        <DialogContent data-testid="agent-edit-dialog" :show-close="false" class="max-w-[620px] max-sm:grid-rows-[auto_minmax(0,1fr)_auto] max-sm:gap-3 max-sm:overflow-hidden max-sm:p-3 sm:max-w-[560px] sm:gap-2">
            <DialogHeaderRow test-id="agent-edit" :icon="Users" :title="isNewAgent ? '添加代理商' : '编辑代理商'" description="设置代理商资料、账号、授权应用与委托权限" class="pr-1" />
            <div data-testid="agent-edit-scroll-area" class="max-h-[72vh] min-h-0 space-y-3 overflow-y-auto pr-1 max-sm:max-h-none max-sm:space-y-2 sm:max-h-[60vh] sm:space-y-0 sm:divide-y sm:divide-border/60 sm:border-y sm:border-border/60">
                <div data-testid="agent-edit-basic-panel" class="rounded-lg border border-border/60 bg-muted/10 p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-2">
                    <div data-testid="agent-edit-basic-fields" class="grid grid-cols-2 gap-2 sm:grid-cols-2">
                        <div class="space-y-1.5">
                            <Label id="agent-name-label" for="agent-name" class="block text-xs font-bold opacity-70 uppercase">代理名称</Label>
                            <Input id="agent-name" v-model="editingAgent.name" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="代理商名称" />
                        </div>
                        <div class="space-y-1.5">
                            <Label id="agent-contact-label" for="agent-contact" class="block text-xs font-bold opacity-70 uppercase">联系人</Label>
                            <Input id="agent-contact" v-model="editingAgent.contact" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="联系人姓名" />
                        </div>
                        <div class="space-y-1.5 max-sm:col-span-2">
                            <Label id="agent-phone-label" for="agent-phone" class="block text-xs font-bold opacity-70 uppercase">联系电话</Label>
                            <Input id="agent-phone" v-model="editingAgent.phone" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="手机号码" />
                        </div>
                        <div class="space-y-1.5 max-sm:col-span-2">
                            <Label id="agent-email-label" for="agent-email" class="block text-xs font-bold opacity-70 uppercase">邮箱</Label>
                            <Input id="agent-email" v-model="editingAgent.email" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="电子邮箱" />
                        </div>
                    </div>
                </div>

                <div data-testid="agent-edit-account-panel" class="rounded-lg border border-border/60 bg-muted/10 p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-2">
                    <div class="space-y-3">
                        <div class="grid gap-2 sm:grid-cols-2">
                            <div class="space-y-1.5">
                                <Label id="agent-username-label" for="agent-username" class="block text-xs font-bold opacity-70 uppercase">登录账号</Label>
                                <Input id="agent-username" v-model="editingAgent.username" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="代理登录账号" />
                            </div>
                            <div class="space-y-1.5">
                                <Label id="agent-password-label" for="agent-password" class="block text-xs font-bold opacity-70 uppercase">登录密码</Label>
                                <Input id="agent-password" v-model="editingAgent.password" type="password" data-testid="agent-password-input" :maxlength="accountPasswordMaxLength" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" :placeholder="isNewAgent ? '' : '留空则不修改'" />
                            </div>
                        </div>
                        <div data-testid="agent-edit-account-fields" class="grid grid-cols-2 gap-2 sm:grid-cols-3">
                            <div class="space-y-1.5">
                                <Label id="agent-level-label" for="agent-level" class="block text-xs font-bold opacity-70 uppercase">代理等级</Label>
                                <Select id="agent-level" v-model="editingAgent.level">
                                    <SelectTrigger id="agent-level-trigger" aria-labelledby="agent-level-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="gold">金牌代理</SelectItem>
                                        <SelectItem value="silver">银牌代理</SelectItem>
                                        <SelectItem value="bronze">铜牌代理</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div class="space-y-1.5">
                                <Label id="agent-status-label" for="agent-status" class="block text-xs font-bold opacity-70 uppercase">账号状态</Label>
                                <Select id="agent-status" v-model="editingAgent.status">
                                    <SelectTrigger id="agent-status-trigger" aria-labelledby="agent-status-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="active">正常</SelectItem>
                                        <SelectItem value="pending">待审核</SelectItem>
                                        <SelectItem value="inactive">停用</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div class="space-y-1.5 max-sm:col-span-2">
                                <Label id="agent-commission-label" for="agent-commission" class="block text-xs font-bold opacity-70 uppercase">佣金比例(%)</Label>
                                <Input id="agent-commission" type="number" v-model.number="editingAgent.commission_rate" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" />
                            </div>
                        </div>
                    </div>
                </div>

                <div class="rounded-lg border border-border/60 bg-muted/10 p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-2">
                    <div class="mb-3 flex items-center justify-between gap-2">
                        <div id="agent-authorized-apps-label" class="flex items-center text-xs font-bold opacity-70 uppercase">
                            <Package class="mr-1.5 h-3.5 w-3.5" /> 授权应用
                        </div>
                        <span class="text-[11px] text-muted-foreground">{{ editingAgent.authorized_apps?.length || 0 }} 个已选择</span>
                    </div>
                    <fieldset aria-labelledby="agent-authorized-apps-label" class="grid max-h-[168px] gap-2 overflow-y-auto border-0 p-0 sm:grid-cols-2">
                        <div v-if="appStore.apps.length === 0" class="rounded-md border border-dashed border-border/60 px-3 py-3 text-center text-xs text-muted-foreground">
                            暂无应用
                        </div>
                        <button
                            v-for="app in appStore.apps"
                            :key="app.app_id"
                            type="button"
                            class="flex items-center gap-2 rounded-md border px-3 py-2 text-left transition-colors"
                            :class="editingAgent.authorized_apps?.includes(app.app_id)
                                ? 'border-primary/40 bg-primary/10 text-foreground'
                                : 'border-border/50 bg-background/70 hover:border-primary/30 hover:bg-background/90'"
                            @click.stop.prevent="toggleAppAuth(app.app_id, !editingAgent.authorized_apps?.includes(app.app_id))"
                        >
                            <div
                                class="grid h-4 w-4 shrink-0 place-content-center rounded-sm border transition-colors"
                                :class="editingAgent.authorized_apps?.includes(app.app_id)
                                    ? 'border-primary bg-primary text-primary-foreground'
                                    : 'border-border/70 bg-background'"
                            >
                                <Check v-if="editingAgent.authorized_apps?.includes(app.app_id)" class="h-3 w-3" />
                            </div>
                            <span class="min-w-0 truncate text-sm">{{ app.name }}</span>
                        </button>
                    </fieldset>
                </div>

                <div data-testid="agent-edit-grants-panel" class="rounded-lg border border-border/60 bg-muted/10 p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-2">
                    <div class="mb-3 flex items-center justify-between gap-2">
                        <div id="agent-grants-label" class="flex items-center text-xs font-bold opacity-70 uppercase">
                            <KeyRound class="mr-1.5 h-3.5 w-3.5" /> 委托权限
                        </div>
                        <span class="text-[11px] text-muted-foreground">开启后游商可以代做</span>
                    </div>
                    <div data-testid="agent-edit-grants" role="group" aria-labelledby="agent-grants-label" class="grid grid-cols-2 gap-2">
                        <label
                            v-for="grant in AGENT_GRANT_OPTIONS"
                            :key="grant.value"
                            :for="`agent-grant-${grant.value}`"
                            :data-testid="`agent-grant-row-${grant.value}`"
                            class="flex h-9 min-w-0 cursor-pointer items-center justify-between gap-2 rounded-md border border-border/50 bg-background/70 px-3 sm:h-8"
                        >
                            <span class="min-w-0 truncate text-sm">{{ grant.label }}</span>
                            <Switch
                                :id="`agent-grant-${grant.value}`"
                                :data-testid="`agent-grant-${grant.value}`"
                                :model-value="hasGrant(grant.value)"
                                @update:model-value="setGrant(grant.value, $event)"
                            />
                        </label>
                    </div>
                </div>
            </div>
            <DialogFooter data-testid="agent-edit-footer" class="shrink-0 max-sm:flex-row max-sm:justify-between max-sm:gap-3">
                <Button variant="outline" class="max-sm:order-2 max-sm:flex-1 sm:h-8 sm:px-3 sm:py-0" @click="editDialogOpen = false">取消</Button>
                <Button class="max-sm:order-1 max-sm:flex-1 sm:h-8 sm:px-3 sm:py-0" @click="saveAgent" :disabled="saving">
                    <Loader2 v-if="saving" class="w-4 h-4 mr-2 animate-spin" />
                    保存
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 详情弹窗 -->
    <Dialog :open="detailDialogOpen" @update:open="v => detailDialogOpen = v">
        <DialogContent class="max-w-[620px] sm:max-w-[680px] lg:max-w-[760px] lg:px-7 lg:py-5 max-sm:gap-3" v-if="viewingAgent">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <component :is="levelIcons[viewingAgent.level] || Award" :class="cn('w-5 h-5 mr-2', agentLevelConfig[viewingAgent.level]?.color)" />
                    {{ viewingAgent.name }}
                    <Badge :class="cn('ml-2 text-[10px]', agentLevelConfig[viewingAgent.level]?.bg, agentLevelConfig[viewingAgent.level]?.color)">
                        {{ agentLevelConfig[viewingAgent.level]?.label || viewingAgent.level }}代理
                    </Badge>
                </DialogTitle>
                <DialogDescription class="sr-only">查看代理商详细信息和经营数据</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 sm:hidden">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-11">
                    <div class="grid grid-cols-2 gap-4">
                        <div class="flex items-center space-x-2 text-sm">
                            <Phone class="w-4 h-4 text-muted-foreground" />
                            <span>{{ viewingAgent.phone || '-' }}</span>
                        </div>
                        <div class="flex items-center space-x-2 text-sm">
                            <Mail class="w-4 h-4 text-muted-foreground" />
                            <span>{{ viewingAgent.email || '-' }}</span>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        联系信息
                    </span>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-11">
                    <div class="grid grid-cols-2 lg:grid-cols-4 gap-3">
                        <div class="rounded-lg border border-border/50 bg-background/70 p-3 text-center">
                            <p class="text-xl font-bold">{{ viewingAgent.discount_rate }}%</p>
                            <p class="text-[10px] text-muted-foreground">拿货折扣</p>
                        </div>
                        <div class="rounded-lg border border-border/50 bg-background/70 p-3 text-center">
                            <p class="text-xl font-bold">{{ viewingAgent.commission_rate }}%</p>
                            <p class="text-[10px] text-muted-foreground">佣金比例</p>
                        </div>
                        <div class="rounded-lg border border-amber-500/20 bg-amber-500/10 p-3 text-center">
                            <p class="text-xl font-bold text-amber-600">{{ formatMoneyShort(viewingAgent.balance || 0) }}</p>
                            <p class="text-[10px] text-muted-foreground">账户余额</p>
                        </div>
                        <div class="rounded-lg border border-green-500/20 bg-green-500/10 p-3 text-center">
                            <p class="text-xl font-bold text-green-600">{{ viewingAgent.total_orders || 0 }}</p>
                            <p class="text-[10px] text-muted-foreground">订单数</p>
                        </div>
                    </div>
                    <div class="mt-3 rounded-lg border border-blue-500/20 bg-blue-500/10 p-4">
                        <div class="flex items-center justify-between">
                            <span class="text-sm text-muted-foreground">累计销售额</span>
                            <span class="text-2xl font-bold text-blue-600">{{ formatMoneyShort(viewingAgent.total_sales || 0) }}</span>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        经营指标
                    </span>
                </div>
                <div class="rounded-lg border border-border/60 bg-muted/10 px-3 py-3">
                    <div class="flex items-start justify-between gap-3">
                        <div class="flex min-w-0 flex-1 flex-wrap gap-2">
                            <Badge v-if="!viewingAgent.authorized_apps?.length" variant="outline" class="text-xs text-muted-foreground">
                                暂无授权应用
                            </Badge>
                            <Badge v-for="appId in viewingAgent.authorized_apps" :key="appId" variant="secondary" class="text-xs">
                                {{ getAppName(appId) }}
                            </Badge>
                        </div>
                        <span class="shrink-0 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400">
                            授权应用
                        </span>
                    </div>
                </div>
                <div class="rounded-lg border border-border/60 bg-muted/10 px-3 py-3 text-xs text-muted-foreground">
                    <div class="flex items-start justify-between gap-3">
                        <div class="min-w-0 flex-1 space-y-1">
                            <span class="flex items-center"><Calendar class="w-3 h-3 mr-1" /> 入驻: {{ formatDateTime(viewingAgent.created_at) }}</span>
                            <span class="block">最后活跃: {{ viewingAgent.last_active_at ? formatDateTime(viewingAgent.last_active_at) : '-' }}</span>
                        </div>
                        <span class="shrink-0 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                            时间信息
                        </span>
                    </div>
                </div>
            </div>
            <div data-testid="agent-detail-desktop-grid" class="hidden space-y-5 text-sm sm:block">
                <div class="grid gap-5 lg:grid-cols-[minmax(0,1.1fr)_minmax(250px,0.9fr)] lg:gap-6">
                    <div data-testid="agent-detail-overview-panel" class="min-w-0">
                        <div class="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-start gap-x-4 gap-y-3">
                            <div class="min-w-0">
                                <p class="truncate text-base font-semibold">{{ viewingAgent.name }}</p>
                                <p class="mt-1 truncate font-mono text-xs text-muted-foreground">{{ viewingAgent.username || '-' }}</p>
                            </div>
                            <div data-testid="agent-detail-desktop-status" class="flex shrink-0 items-center gap-1.5">
                                <Badge :class="cn('h-5 text-[10px]', agentStatusConfig[viewingAgent.status]?.bg, agentStatusConfig[viewingAgent.status]?.color)">{{ agentStatusConfig[viewingAgent.status]?.label || viewingAgent.status }}</Badge>
                                <Badge :class="cn('h-5 text-[10px]', agentLevelConfig[viewingAgent.level]?.bg, agentLevelConfig[viewingAgent.level]?.color)">{{ agentLevelConfig[viewingAgent.level]?.label || viewingAgent.level }}</Badge>
                            </div>
                            <div class="col-span-2 grid min-w-0 gap-2 text-xs text-muted-foreground sm:grid-cols-2">
                                <p class="truncate"><span class="mr-2">联系人</span>{{ viewingAgent.contact || '-' }}</p>
                                <p class="truncate"><span class="mr-2">联系电话</span>{{ viewingAgent.phone || '-' }}</p>
                                <p class="truncate sm:col-span-2"><span class="mr-2">邮箱</span>{{ viewingAgent.email || '-' }}</p>
                            </div>
                        </div>
                    </div>
                    <div data-testid="agent-detail-metrics-panel" class="border-t border-border/60 pt-4 lg:border-y-0 lg:border-r-0 lg:border-l lg:pt-0 lg:pl-6">
                        <div class="grid grid-cols-2 gap-x-6 gap-y-3">
                            <div class="flex min-w-0 items-baseline justify-between gap-2"><span class="shrink-0 text-xs text-muted-foreground">拿货折扣</span><span class="truncate tabular-nums">{{ viewingAgent.discount_rate }}%</span></div>
                            <div class="flex min-w-0 items-baseline justify-between gap-2"><span class="shrink-0 text-xs text-muted-foreground">佣金比例</span><span class="truncate tabular-nums">{{ viewingAgent.commission_rate }}%</span></div>
                            <div class="flex min-w-0 items-baseline justify-between gap-2"><span class="shrink-0 text-xs text-muted-foreground">账户余额</span><span class="truncate tabular-nums">{{ formatMoneyShort(viewingAgent.balance || 0) }}</span></div>
                            <div class="flex min-w-0 items-baseline justify-between gap-2"><span class="shrink-0 text-xs text-muted-foreground">订单数量</span><span class="truncate tabular-nums">{{ viewingAgent.total_orders || 0 }}</span></div>
                            <div class="col-span-2 flex min-w-0 items-baseline justify-between gap-2"><span class="shrink-0 text-xs text-muted-foreground">累计销售</span><span class="truncate tabular-nums">{{ formatMoneyShort(viewingAgent.total_sales || 0) }}</span></div>
                        </div>
                    </div>
                </div>
                <div data-testid="agent-detail-records-panel" class="grid gap-x-8 gap-y-3 border-t border-border/60 pt-5 sm:grid-cols-2">
                    <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">授权应用</span><span class="min-w-0 truncate text-right">{{ viewingAgent.authorized_apps?.map(getAppName).join('、') || '-' }}</span></div>
                    <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">入驻时间</span><span class="min-w-0 truncate text-right tabular-nums">{{ formatDateTime(viewingAgent.created_at) }}</span></div>
                    <div class="flex min-w-0 items-baseline justify-between gap-3 sm:col-start-2"><span class="shrink-0 text-xs text-muted-foreground">最后活跃</span><span class="min-w-0 truncate text-right tabular-nums">{{ viewingAgent.last_active_at ? formatDateTime(viewingAgent.last_active_at) : '-' }}</span></div>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" @click="detailDialogOpen = false">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 帮助弹窗 -->
        <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
        <DialogContent class="max-w-[620px]">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ infoDialog.title }}
                    <span v-if="infoDialog.paged" class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ infoDialog.currentIndex + 1 }}/{{ infoDialog.content.length }})
                    </span>
                </DialogTitle>
                <DialogDescription class="sr-only">查看代理商管理功能说明</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9">
                    <p class="min-h-[80px] whitespace-pre-line leading-relaxed">
                        {{ infoDialog.content[infoDialog.currentIndex] }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        功能说明
                    </span>
                </div>
                <div v-if="infoDialog.paged && infoDialog.content.length > 1" class="flex items-center justify-between border-t pt-4">
                    <Button v-if="infoDialog.currentIndex > 0" variant="ghost" size="sm" @click="infoDialog.currentIndex--" class="h-8 text-xs">
                        <ChevronLeft class="w-4 h-4 mr-1" /> 上一条
                    </Button>
                    <div v-else></div>
                    <Button v-if="infoDialog.currentIndex < infoDialog.content.length - 1" variant="ghost" size="sm" @click="infoDialog.currentIndex++" class="h-8 text-xs">
                        下一条 <ChevronRight class="w-4 h-4 ml-1" />
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>

    <!-- 删除确认弹窗 -->
    <ConfirmDeleteDialog
        :open="deleteDialogOpen"
        :object-name="deletingAgent?.name ?? ''"
        object-label="代理"
        :is-processing="deletingAgentId !== ''"
        @update:open="v => deleteDialogOpen = v"
        @confirm="doDelete"
    />
        </div>
</template>
