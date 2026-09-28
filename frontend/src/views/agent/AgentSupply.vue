/******************************************************************************
 *  File: frontend/src/views/agent/AgentSupply.vue
 *  Description: Vue component AgentSupply for AgentSupply, with script setup and template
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
import { useAppStore } from '@/stores/app';
import { useUserStore } from '@/stores/user';
import { useListViewport } from '@/composables/useListViewport';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import {
    Truck, Plus, Package, Clock, CheckCircle, XCircle, Loader2,
    AlertTriangle, Eye, X,
    Lightbulb, HelpCircle, ChevronLeft, ChevronRight, User, Hash, RefreshCw, Wrench
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { formatMoney, formatDateTime } from '@/utils/formatters';
import type { Agent, Product, SupplyOrder, SupplyOrderStatus } from '@/types';
import { supplyOrderStatusConfig } from '@/types';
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
import HoverTooltip from '@/components/HoverTooltip.vue';
import SupplyOrderCardSummary from './components/SupplyOrderCardSummary.vue';
import SupplyOrderCodesDialog from './components/SupplyOrderCodesDialog.vue';

const toast = useToast();
const appStore = useAppStore();
const userStore = useUserStore();
// 游商门户挂的也是这一页：只看他自己的供货单，不能处理、重试、修复或取消，能取卡号
const isAgent = computed(() => userStore.user?.role === 'agent');
const supplyApiBase = computed(() => isAgent.value ? '/agent/supply/orders' : 'agents/supply');
const { isDesktopListViewport } = useListViewport();
const { isWideDesktopViewport } = useAdminViewport();
const agentSupplyScrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.agent_enabled,
    configTab: 'trial',
    skipForAgent: true
});

// 数据状态
const orders = ref<SupplyOrder[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);

// 筛选状态（必须在 watch 之前定义）
const searchQuery = ref('');
type SupplyStatusFilter = 'all' | SupplyOrderStatus;
interface SupplyOrderParams {
    app_id?: string;
    status?: SupplyOrderStatus;
    keyword?: string;
}
const statusOptions: Array<{ value: SupplyStatusFilter; label: string }> = [
    { value: 'all', label: '全部订单' },
    { value: 'pending', label: '等待处理' },
    { value: 'processing', label: '正在处理' },
    { value: 'completed', label: '已经完成' },
    { value: 'failed', label: '处理失败' },
];
const statusFilter = ref<SupplyStatusFilter>('all');

// 加载供货订单
const loadOrders = async (refresh = false) => {
    if (moduleDisabled.value) {
        orders.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    if (!appStore.currentAppId) {
        orders.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = orders.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        orders.value = [];
    }
    loadError.value = '';
    try {
        const params: SupplyOrderParams = {};
        if (appStore.currentAppId) params.app_id = appStore.currentAppId;
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value.trim();

        const res = await api.get(supplyApiBase.value, { params });
        orders.value = res.data.items || [];
        return true;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '加载供货订单失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
        void nextTick(syncAndObserveSupplyDesktopGrid);
    }
};


const refreshOrders = async () => {
    const loaded = await loadOrders(true);
    if (loaded) {
        toast.success('供货订单已刷新');
    }
};

// 监听应用切换
watch(() => appStore.currentAppId, async () => {
    await checkModuleStatus();
    loadOrders();
});

// 监听筛选变化
const debouncedLoadOrders = useDebounceFn(() => {
    loadOrders();
}, 300);

watch([statusFilter, searchQuery], () => {
    debouncedLoadOrders();
});

onMounted(async () => {
    await checkModuleStatus();
    loadOrders();
    window.addEventListener('resize', syncAndObserveSupplyDesktopGrid);
    void nextTick(syncAndObserveSupplyDesktopGrid);
});

onUnmounted(() => {
    window.removeEventListener('resize', syncAndObserveSupplyDesktopGrid);
    supplyDesktopGridObserver?.disconnect();
    supplyDesktopGridObserver = null;
    supplyDesktopGridObservedTargets = [];
    if (supplyDesktopGridFrame !== null) {
        window.cancelAnimationFrame(supplyDesktopGridFrame);
        supplyDesktopGridFrame = null;
    }
});

onUpdated(() => {
    syncAndObserveSupplyDesktopGrid();
});

// 商品类型配置
const productTypeConfig: Record<string, { label: string; color: string; bg: string }> = {
    time: { label: '时长卡', color: 'text-blue-500', bg: 'bg-blue-500/10' },
    points: { label: '点数卡', color: 'text-green-500', bg: 'bg-green-500/10' },
    combo: { label: '套餐卡', color: 'text-purple-500', bg: 'bg-purple-500/10' },
    unbind: { label: '换绑卡', color: 'text-amber-500', bg: 'bg-amber-500/10' }
};

// 状态图标映射
const statusIcons = { pending: Clock, processing: Loader2, completed: CheckCircle, failed: XCircle };
const snapshotReviewStatusConfig = { label: '待处理', color: 'text-amber-500', bg: 'bg-amber-500/10' };

const supplyStatusConfigFor = (order: SupplyOrder) => (
    order.snapshot_status === 'manual_review'
        ? snapshotReviewStatusConfig
        : supplyOrderStatusConfig[order.status]
);

const supplyStatusIconFor = (order: SupplyOrder) => (
    order.snapshot_status === 'manual_review' ? AlertTriangle : statusIcons[order.status]
);

const filteredOrders = computed(() => orders.value);

watch(orders, () => {
    void nextTick(syncAndObserveSupplyDesktopGrid);
}, { flush: 'post' });

// 弹窗
const detailDialogOpen = ref(false);
const createDialogOpen = ref(false);
const viewingOrder = ref<SupplyOrder | null>(null);
const expandedDesktopOrderId = ref<SupplyOrder['id'] | null>(null);
const supplyDesktopGridStyle = ref<Record<string, string>>({});
let supplyDesktopGridObserver: ResizeObserver | null = null;
let supplyDesktopGridObservedTargets: HTMLElement[] = [];
let supplyDesktopGridFrame: number | null = null;

const syncSupplyDesktopGrid = () => {
    if (typeof window === 'undefined' || !isWideDesktopViewport.value) {
        supplyDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    const firstDesktopRow = document.querySelector<HTMLElement>('[data-testid="agent-supply-desktop-row"]');
    if (!searchField || !filters || !firstDesktopRow) return;

    const contentRect = firstDesktopRow.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    if (Math.abs(searchRect.top - filterRect.top) > 2 || contentRect.width === 0) return;

    const quantityWidth = 64;
    const amountWidth = 104;
    const statusWidth = 76;
    const amountDivider = (searchRect.right + filterRect.left) / 2 - contentRect.left;
    const flexibleWidth = amountDivider - quantityWidth;
    const actionsWidth = contentRect.width - amountDivider - amountWidth - statusWidth;
    if (flexibleWidth < 360 || actionsWidth < 76) return;

    const roundWidth = (width: number) => Math.round(width * 100) / 100;
    supplyDesktopGridStyle.value = {
        gridTemplateColumns: `${roundWidth(flexibleWidth * 1.6 / 3.6)}px ${roundWidth(flexibleWidth / 3.6)}px ${roundWidth(flexibleWidth / 3.6)}px ${quantityWidth}px ${amountWidth}px ${statusWidth}px ${roundWidth(actionsWidth)}px`
    };
};

const scheduleSupplyDesktopGridSync = () => {
    if (typeof window === 'undefined' || supplyDesktopGridFrame !== null) return;
    supplyDesktopGridFrame = window.requestAnimationFrame(() => {
        supplyDesktopGridFrame = null;
        syncSupplyDesktopGrid();
    });
};

const syncAndObserveSupplyDesktopGrid = () => {
    if (typeof window === 'undefined') return;
    if (!isWideDesktopViewport.value) {
        supplyDesktopGridStyle.value = {};
        supplyDesktopGridObserver?.disconnect();
        supplyDesktopGridObservedTargets = [];
        return;
    }
    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) return;

    syncSupplyDesktopGrid();
    scheduleSupplyDesktopGridSync();
    if (typeof ResizeObserver === 'undefined') return;

    const firstDesktopRow = document.querySelector<HTMLElement>('[data-testid="agent-supply-desktop-row"]');
    if (!firstDesktopRow) return;
    const targets = [firstDesktopRow, searchField, filters];
    if (!supplyDesktopGridObserver || !targets.every(target => supplyDesktopGridObservedTargets.includes(target))) {
        supplyDesktopGridObserver?.disconnect();
        supplyDesktopGridObservedTargets = targets;
        supplyDesktopGridObserver = new ResizeObserver(() => {
            syncSupplyDesktopGrid();
            scheduleSupplyDesktopGridSync();
        });
        targets.forEach(target => supplyDesktopGridObserver?.observe(target));
    }
};

const newOrder = ref({
    agent_id: '',
    product_id: '',
    quantity: 10,
    remark: ''
});
const createOptionsLoading = ref(false);
const createSaving = ref(false);
const createOptionsError = ref('');
const agents = ref<Agent[]>([]);
const products = ref<Product[]>([]);
const createOptionsPageSize = 100;

type PagedOptionResponse<T> = {
    data: {
        items?: T[];
        total?: number;
    };
};

const loadAllOptionPages = async <T>(fetchPage: (page?: number) => Promise<PagedOptionResponse<T>>) => {
    const firstResponse = await fetchPage();
    const firstItems = firstResponse.data.items || [];
    const reportedTotal = Number(firstResponse.data.total);
    const total = Number.isFinite(reportedTotal) ? Math.max(reportedTotal, firstItems.length) : firstItems.length;
    const pageCount = Math.max(1, Math.ceil(total / createOptionsPageSize));

    if (pageCount === 1) return firstItems;

    const remainingResponses = await Promise.all(
        Array.from({ length: pageCount - 1 }, (_, index) => fetchPage(index + 2))
    );
    return firstItems.concat(...remainingResponses.map(response => response.data.items || []));
};

const snapshotRepairDialogOpen = ref(false);
const snapshotRepairOrder = ref<SupplyOrder | null>(null);
const snapshotRepairProductId = ref('');
const snapshotRepairProducts = ref<Product[]>([]);
const snapshotRepairLoading = ref(false);
const snapshotRepairSaving = ref(false);
const snapshotActionOrderId = ref<SupplyOrder['id'] | null>(null);

const openSnapshotRepairDialog = async (order: SupplyOrder) => {
    if (!appStore.currentAppId) {
        toast.warning('请先选择应用');
        return;
    }

    snapshotRepairOrder.value = order;
    snapshotRepairProductId.value = '';
    snapshotRepairProducts.value = [];
    snapshotRepairDialogOpen.value = true;
    snapshotRepairLoading.value = true;
    try {
        const items = await loadAllOptionPages<Product>(page => api.get('/market/products', {
            params: {
                app_id: appStore.currentAppId!,
                status: 'active',
                ...(page ? { page } : {}),
                page_size: createOptionsPageSize
            }
        }));
        snapshotRepairProducts.value = items.filter(product => (
            product.app_id === appStore.currentAppId && product.status === 'active'
        ));
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '加载可用商品失败'));
    } finally {
        snapshotRepairLoading.value = false;
    }
};

const repairSnapshot = async () => {
    if (!snapshotRepairOrder.value || snapshotRepairSaving.value) return;
    if (!snapshotRepairProductId.value) {
        toast.warning('请选择用于修复快照的商品');
        return;
    }

    snapshotRepairSaving.value = true;
    try {
        await api.post(`/agents/supply/${snapshotRepairOrder.value.order_no}/snapshot`, {
            product_id: snapshotRepairProductId.value
        });
        toast.success('供货快照已修复');
        snapshotRepairDialogOpen.value = false;
        snapshotRepairOrder.value = null;
        await loadOrders();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '修复供货快照失败'));
    } finally {
        snapshotRepairSaving.value = false;
    }
};

const cancelManualReviewOrder = async (order: SupplyOrder) => {
    if (snapshotActionOrderId.value !== null) return;
    snapshotActionOrderId.value = order.id;
    try {
        await api.post(`/agents/supply/${order.order_no}/cancel`);
        toast.success('供货订单已取消');
        await loadOrders();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '取消供货订单失败'));
    } finally {
        snapshotActionOrderId.value = null;
    }
};

const viewDetail = async (order: SupplyOrder) => {
    viewingOrder.value = order;
    detailDialogOpen.value = true;
    try {
        const res = await api.get(`${supplyApiBase.value}/${encodeURIComponent(order.order_no)}`);
        if (viewingOrder.value?.order_no === order.order_no && res.data?.order_no === order.order_no) {
            viewingOrder.value = res.data as SupplyOrder;
        }
    } catch {
        // 刷新失败时保留列表里的这一行
    }
};

// 取卡号：每打开一次向服务端取一次，服务端记一行提卡审计
const codesOrderNo = ref('');
const openCodesDialog = () => {
    if (viewingOrder.value) codesOrderNo.value = viewingOrder.value.order_no;
};

const toggleDesktopOrder = (orderId: SupplyOrder['id']) => {
    expandedDesktopOrderId.value = expandedDesktopOrderId.value === orderId ? null : orderId;
};

const loadCreateOptions = async () => {
    if (!appStore.currentAppId) {
        agents.value = [];
        products.value = [];
        return false;
    }

    createOptionsLoading.value = true;
    createOptionsError.value = '';
    if (isAgent.value) {
        try {
            const res = await api.get('/agent/products', { params: { app_id: appStore.currentAppId } });
            agents.value = [];
            products.value = ((res.data.items || []) as Product[]).filter(product => product.status === 'active');
            return true;
        } catch (err: unknown) {
            createOptionsError.value = getErrorMessage(err, '加载商品失败，请稍后重试');
            toast.error(createOptionsError.value);
            return false;
        } finally {
            createOptionsLoading.value = false;
        }
    }
    try {
        const [agentRes, productRes] = await Promise.all([
            loadAllOptionPages<Agent>(page => api.get('agents', {
                params: {
                    status: 'active',
                    ...(page ? { page } : {}),
                    page_size: createOptionsPageSize
                }
            })),
            loadAllOptionPages<Product>(page => api.get('/market/products', {
                params: {
                    app_id: appStore.currentAppId,
                    status: 'active',
                    ...(page ? { page } : {}),
                    page_size: createOptionsPageSize
                }
            }))
        ]);
        agents.value = agentRes.filter(agent =>
            agent.status === 'active'
            && Array.isArray(agent.authorized_apps)
            && agent.authorized_apps.includes(appStore.currentAppId!)
        );
        products.value = productRes.filter(product => product.status === 'active');
        return true;
    } catch (err: unknown) {
        createOptionsError.value = getErrorMessage(err, '加载代理商或商品失败，请稍后重试');
        toast.error(createOptionsError.value);
        return false;
    } finally {
        createOptionsLoading.value = false;
    }
};

const openCreateDialog = async () => {
    newOrder.value = { agent_id: '', product_id: '', quantity: 10, remark: '' };
    createDialogOpen.value = true;
    await loadCreateOptions();
};

const createOrder = async () => {
    if (!appStore.currentAppId) {
        toast.warning('请先选择应用');
        return;
    }
    if (isAgent.value ? !newOrder.value.product_id : !newOrder.value.agent_id || !newOrder.value.product_id) {
        toast.warning(isAgent.value ? '请选择商品' : '请选择代理商和商品');
        return;
    }
    if (!Number.isFinite(newOrder.value.quantity) || newOrder.value.quantity < 1) {
        toast.warning('供货数量必须大于 0');
        return;
    }

    createSaving.value = true;
    try {
        await api.post(supplyApiBase.value, {
            app_id: appStore.currentAppId,
            ...(isAgent.value ? {} : { agent_id: newOrder.value.agent_id }),
            product_id: newOrder.value.product_id,
            quantity: Number(newOrder.value.quantity),
            remark: newOrder.value.remark || ''
        });
        toast.success('供货订单已创建');
        createDialogOpen.value = false;
        await loadOrders();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '创建供货订单失败'));
    } finally {
        createSaving.value = false;
    }
};

const processOrder = async (order: SupplyOrder) => {
    try {
        const res = await api.post(`/agents/supply/${order.order_no}/process`);
        toast.success(res.data?.message || '供货订单已处理');
        loadOrders();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '处理失败'));
    }
};

const retryOrder = async (order: SupplyOrder) => {
    try {
        await api.post(`/agents/supply/${order.order_no}/retry`);
        order.status = 'pending';
        toast.info('订单已重置');
        loadOrders();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '重置失败'));
    }
};

// 帮助
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '供货管理说明',
        content: [
            '【供货流程】\n1. 代理商提交供货申请\n2. 系统自动扣除代理商余额\n3. 处理后铸卡，代理商在供货订单详情里取卡号',
            '【价格计算】\n供货价格 = 商品原价 × 代理折扣\n例: 月卡29.9元 × 70% = 20.93元',
            '【失败处理】\n供货失败时余额会自动退回，可点击重试重新处理。',
            '【注意事项】\n• 请确保代理商余额充足\n• 大批量供货建议分批处理\n• 供货完成后卡密即时生效'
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
        description="当前应用的游商机构未启用。如需使用代理商供货功能，请前往应用配置中开启「游商机构」选项。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
    <div v-else data-testid="agent-supply-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <Teleport v-if="hasAppFilterActions" to="#app-filter-actions" defer>
            <TooltipButton
                v-if="appStore.currentAppId"
                data-testid="agent-supply-mobile-create-button"
                label="新建"
                variant="default"
                size="icon"
                class="h-8 w-8 !flex-none sm:hidden"
                @click="openCreateDialog"
            >
                <Plus class="w-3.5 h-3.5" />
            </TooltipButton>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton label="供货管理说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">供货管理说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="agent-supply-header-refresh" label="刷新供货订单" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshOrders">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshOrders" :disabled="isRefreshing || !appStore.currentAppId">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <Teleport to="#page-header-actions" defer>
            <div class="flex items-center gap-2">
                <Button
                    v-if="appStore.currentAppId"
                    data-testid="agent-supply-desktop-create-button"
                    size="sm"
                    class="hidden h-8 text-xs sm:inline-flex"
                    @click="openCreateDialog"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建
                </Button>
            </div>
        </Teleport>

        <!-- 搜索和筛选 -->
        <ListSearchToolbar
            v-model="searchQuery"
            search-id="supply-search"
            search-label="搜索供货订单"
            search-placeholder="搜索订单号、代理商或商品..."
            :disabled="!appStore.currentAppId"
            filter-variant="tabs"
            mobile-inline-controls
        >
            <template #filters>
                <Label id="agent-supply-status-filter-label" for="agent-supply-status-filter" class="sr-only">筛选供货状态</Label>
                <Select id="agent-supply-status-filter" :model-value="statusFilter" @update:model-value="value => statusFilter = value as SupplyStatusFilter">
                    <SelectTrigger
                        id="agent-supply-status-filter-trigger"
                        data-testid="agent-supply-status-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-labelledby="agent-supply-status-filter-label"
                        aria-label="筛选供货状态"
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
                    ariaLabel="筛选供货状态"
                    test-id="agent-supply-status-filter-tabs"
                    option-test-id-prefix="agent-supply-status-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => statusFilter = value as SupplyStatusFilter"
                />
            </template>
        </ListSearchToolbar>

        <div :ref="agentSupplyScrollbarAlignment.setScrollContainer" data-testid="agent-supply-list-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
        <div :ref="agentSupplyScrollbarAlignment.setContentContainer" data-testid="agent-supply-content" class="space-y-3 md:space-y-4">
        <!-- 加载状态 -->
        <ListLoadingState v-if="loading" />

        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="Truck" message="暂无供货订单，请先创建应用" compact />

        <ListErrorState
            v-else-if="loadError && filteredOrders.length === 0"
            title="供货订单暂时不可用"
            :message="loadError"
            @retry="loadOrders"
        />

        <!-- 订单列表 -->
        <div v-else-if="filteredOrders.length > 0" class="space-y-4">
            <StaleDataAlert
                v-if="loadError"
                title="当前显示的是上次成功加载的供货订单"
                :message="loadError"
                @retry="refreshOrders"
            />

            <div v-if="!isDesktopListViewport" class="space-y-3 sm:hidden">
                <Card v-for="order in filteredOrders" :key="order.id" data-testid="agent-supply-mobile-card" class="app-content-panel overflow-hidden border-muted shadow-none sm:hidden">
                    <CardContent class="p-3"><div class="flex min-w-0 items-start justify-between gap-3"><div class="min-w-0 flex-1"><p class="truncate font-mono text-sm font-medium">{{ order.order_no }}</p><p class="mt-1 truncate text-xs text-muted-foreground">{{ order.agent_name }} · {{ order.product_name }}</p><div class="mt-2 flex items-center justify-between text-xs"><span>数量 {{ order.quantity }}</span><b>{{ formatMoney(order.total_price) }}</b></div></div><Badge :class="cn('shrink-0 text-[10px]', supplyStatusConfigFor(order).bg, supplyStatusConfigFor(order).color)">{{ supplyStatusConfigFor(order).label }}</Badge></div><div class="mt-3 flex items-center justify-between border-t pt-2 text-xs text-muted-foreground"><span>{{ formatDateTime(order.created_at) }}</span><div v-if="!isAgent && order.snapshot_status === 'manual_review'" class="flex items-center gap-1"><Button size="sm" variant="outline" class="h-7 px-2 text-xs" @click="openSnapshotRepairDialog(order)">修复</Button><Button size="sm" variant="destructive" class="h-7 px-2 text-xs" :disabled="snapshotActionOrderId !== null" @click="cancelManualReviewOrder(order)">取消</Button></div><Button v-else size="sm" variant="ghost" class="h-7" @click="viewDetail(order)">详情</Button></div></CardContent>
                </Card>
            </div>
            <Card v-if="isDesktopListViewport" class="app-content-panel hidden shadow-none border-muted sm:block">
            <CardContent class="p-0">
                <div class="divide-y">
                    <div
                        v-for="order in filteredOrders"
                        :key="order.id"
                        data-testid="agent-supply-desktop-row"
                        :data-grid-template="supplyDesktopGridStyle.gridTemplateColumns || ''"
                        :aria-expanded="expandedDesktopOrderId === order.id"
                        class="group hidden cursor-pointer items-center transition-colors hover:bg-muted/30 sm:grid sm:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)_minmax(0,1fr)_64px_104px_76px_108px] sm:py-0"
                        :style="supplyDesktopGridStyle"
                        @click="toggleDesktopOrder(order.id)"
                    >
                        <div data-testid="agent-supply-desktop-agent" class="min-w-0 px-3 py-2">
                            <div class="flex min-w-0 items-center gap-2">
                                <IdenticonAvatar :seed="order.agent_id || order.agent_name" kind="agent" size="sm" :label="`${order.agent_name || '代理商'}头像`" />
                                <div class="min-w-0"><p class="truncate text-sm font-medium">{{ order.agent_name }}</p><p class="mt-0.5 text-[10px] text-muted-foreground">代理商</p></div>
                            </div>
                        </div>
                        <div data-testid="agent-supply-desktop-order" class="min-w-0 border-l border-border/60 px-2 py-2">
                            <p class="truncate font-mono text-sm font-semibold">{{ order.order_no }}</p>
                            <p class="mt-0.5 truncate text-[10px] text-muted-foreground">{{ formatDateTime(order.created_at) }}</p>
                        </div>
                        <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center">
                            <p class="truncate text-sm font-medium">{{ order.product_name }}</p>
                            <p class="mt-0.5 text-[10px] text-muted-foreground">{{ productTypeConfig[order.product_type]?.label || order.product_type }}</p>
                        </div>
                        <div class="min-w-0 border-l border-border/60 px-1 py-2 text-center"><p class="text-sm font-semibold tabular-nums">{{ order.quantity }}</p><p class="text-[10px] text-muted-foreground">数量</p></div>
                        <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center"><p class="truncate text-sm font-semibold tabular-nums">{{ formatMoney(order.total_price) }}</p><p class="truncate text-[10px] text-muted-foreground">{{ formatMoney(order.unit_price) }}/张</p></div>
                        <div class="flex min-w-0 items-center justify-center border-l border-border/60 py-2"><Badge :class="cn('h-5 shrink-0 text-[10px]', supplyStatusConfigFor(order).bg, supplyStatusConfigFor(order).color)"><component :is="supplyStatusIconFor(order)" class="mr-1 h-3 w-3" />{{ supplyStatusConfigFor(order).label }}</Badge></div>
                        <div data-testid="agent-supply-desktop-actions" class="flex min-w-0 items-center justify-around gap-0 border-l border-border py-2" @click.stop>
                            <template v-if="!isAgent && order.snapshot_status === 'manual_review'">
                                <TooltipButton label="修复快照" variant="outline" size="icon" class="h-7 w-7" @click="openSnapshotRepairDialog(order)"><Wrench class="h-3.5 w-3.5" /></TooltipButton>
                                <TooltipButton label="取消供货订单" variant="destructive" size="icon" class="h-7 w-7" :disabled="snapshotActionOrderId !== null" @click="cancelManualReviewOrder(order)"><X class="h-3.5 w-3.5" /></TooltipButton>
                            </template>
                            <template v-else>
                                <Button v-if="!isAgent && order.status === 'pending'" size="sm" class="h-7 px-2 text-xs" @click="processOrder(order)">处理</Button>
                                <Button v-if="!isAgent && order.status === 'failed'" size="sm" variant="outline" class="h-7 px-2 text-xs" @click="retryOrder(order)">重试</Button>
                                <TooltipButton label="查看详情" variant="ghost" size="icon" class="h-7 w-7" @click="viewDetail(order)"><Eye class="h-4 w-4" /></TooltipButton>
                            </template>
                        </div>
                        <div v-if="expandedDesktopOrderId === order.id" data-testid="agent-supply-desktop-details" class="col-span-full hidden border-t border-border/60 bg-muted/10 py-2 text-xs text-muted-foreground sm:grid sm:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)_minmax(0,1fr)_64px_104px_76px_108px]" :style="supplyDesktopGridStyle">
                            <p class="min-w-0 truncate px-3"><span class="mr-1 text-muted-foreground/70">备注</span>{{ order.remark || '-' }}</p>
                            <p class="min-w-0 truncate px-2"><span class="mr-1 text-muted-foreground/70">商品类型</span>{{ productTypeConfig[order.product_type]?.label || order.product_type }}</p>
                            <p class="min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">完成</span>{{ order.completed_at ? formatDateTime(order.completed_at) : '-' }}</p>
                            <div aria-hidden="true" />
                            <p class="min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">卡密</span>{{ order.counts?.total ?? 0 }} 张</p>
                            <div aria-hidden="true" />
                            <p class="min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">单价</span>{{ formatMoney(order.unit_price) }}</p>
                        </div>
                    </div>
                </div>
            </CardContent>
        </Card>
        </div>

        <!-- 空状态 -->
        <ListEmptyState v-else-if="filteredOrders.length === 0" :icon="Truck" message="暂无供货订单" compact />
    </div>
    </div>

    <!-- 订单详情弹窗 -->
    <Dialog :open="detailDialogOpen" @update:open="v => detailDialogOpen = v">
        <DialogContent class="max-w-[620px] max-sm:gap-3 max-sm:p-3 sm:max-w-[560px] sm:gap-3" v-if="viewingOrder">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <Package class="w-5 h-5 mr-2 text-primary" />
                    订单详情
                </DialogTitle>
                <DialogDescription class="sr-only">查看供货订单详细信息和卡密张数</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 max-sm:space-y-2 sm:hidden">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 py-3 max-sm:px-2.5">
                    <div data-testid="agent-supply-detail-mobile-info" class="space-y-1 text-xs sm:hidden">
                        <div class="flex min-w-0 items-center gap-2 pr-20">
                            <User class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                            <span class="truncate font-medium">{{ viewingOrder.agent_name }}</span>
                        </div>
                        <div class="flex min-w-0 items-center gap-2">
                            <Hash class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                            <span class="break-all font-mono leading-4">{{ viewingOrder.order_no }}</span>
                        </div>
                    </div>
                    <div data-testid="agent-supply-detail-info-grid" class="hidden grid-cols-2 gap-4 pr-24 text-sm sm:grid">
                        <div class="flex min-w-0 items-center space-x-2">
                            <Hash class="w-4 h-4 text-muted-foreground" />
                            <span class="min-w-0 break-all font-mono leading-4">{{ viewingOrder.order_no }}</span>
                        </div>
                        <div class="flex min-w-0 items-center space-x-2">
                            <User class="w-4 h-4 text-muted-foreground" />
                            <span class="truncate">{{ viewingOrder.agent_name }}</span>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        订单信息
                    </span>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-11 max-sm:px-2.5 max-sm:py-2.5">
                    <div data-testid="agent-supply-detail-mobile-summary" class="grid grid-cols-2 gap-1.5 text-xs sm:hidden">
                        <div class="col-span-2 min-w-0 pr-20">
                            <span data-testid="agent-supply-detail-mobile-product" class="block truncate font-bold">{{ viewingOrder.product_name }}</span>
                        </div>
                        <div data-testid="agent-supply-detail-mobile-quantity" class="mt-1 flex items-center justify-between gap-2 rounded-md border border-border/50 bg-background/70 px-2 py-1.5">
                            <span class="text-muted-foreground">数量</span>
                            <span class="whitespace-nowrap font-bold">{{ viewingOrder.quantity }} 张</span>
                        </div>
                        <div data-testid="agent-supply-detail-mobile-total" class="mt-1 flex items-center justify-between gap-2 rounded-md border border-green-500/20 bg-green-500/10 px-2 py-1.5">
                            <span class="text-muted-foreground">总金额</span>
                            <span class="whitespace-nowrap font-bold text-green-600">{{ formatMoney(viewingOrder.total_price) }}</span>
                        </div>
                    </div>
                    <div data-testid="agent-supply-detail-summary-grid" class="hidden grid-cols-3 gap-3 sm:grid">
                        <div class="min-w-0 rounded-lg border border-border/50 bg-background/70 p-3 text-center">
                            <HoverTooltip :content="viewingOrder.product_name">
                                <p class="truncate font-bold">{{ viewingOrder.product_name }}</p>
                            </HoverTooltip>
                            <p class="text-[10px] text-muted-foreground">商品</p>
                        </div>
                        <div class="rounded-lg border border-border/50 bg-background/70 p-3 text-center">
                            <p class="whitespace-nowrap font-bold">{{ viewingOrder.quantity }} 张</p>
                            <p class="text-[10px] text-muted-foreground">数量</p>
                        </div>
                        <div class="rounded-lg border border-green-500/20 bg-green-500/10 p-3 text-center">
                            <p class="whitespace-nowrap font-bold text-green-600">{{ formatMoney(viewingOrder.total_price) }}</p>
                            <p class="text-[10px] text-muted-foreground">总金额</p>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        订单概况
                    </span>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 py-3 text-xs text-muted-foreground max-sm:px-2.5">
                    <div data-testid="agent-supply-detail-time-row" class="flex items-center justify-between gap-3 pr-24 max-sm:block max-sm:pr-0">
                        <span data-testid="agent-supply-detail-time-created" class="block whitespace-nowrap max-sm:pr-20">创建: {{ formatDateTime(viewingOrder.created_at) }}</span>
                        <span v-if="viewingOrder.completed_at" class="block sm:text-right">完成: {{ formatDateTime(viewingOrder.completed_at) }}</span>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        时间信息
                    </span>
                </div>
            </div>
            <div data-testid="agent-supply-detail-desktop-grid" class="hidden text-sm sm:block">
                <div class="mb-3 flex min-w-0 items-center gap-2">
                    <p class="min-w-0 truncate font-mono font-semibold">{{ viewingOrder.order_no }}</p>
                    <Badge :class="cn('h-5 shrink-0 text-[10px]', supplyStatusConfigFor(viewingOrder).bg, supplyStatusConfigFor(viewingOrder).color)">
                        <component :is="supplyStatusIconFor(viewingOrder)" class="mr-1 h-3 w-3" />{{ supplyStatusConfigFor(viewingOrder).label }}
                    </Badge>
                </div>
                <div class="divide-y border-y border-border/60">
                    <div class="grid grid-cols-2 gap-x-6 py-2">
                        <p class="grid min-w-0 grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">代理商</span><span class="truncate">{{ viewingOrder.agent_name }}</span></p>
                        <p class="grid min-w-0 grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">商品</span><span class="truncate">{{ viewingOrder.product_name }}</span></p>
                    </div>
                    <div class="grid grid-cols-2 gap-x-6 py-2">
                        <p class="grid min-w-0 grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">商品类型</span><span>{{ productTypeConfig[viewingOrder.product_type]?.label || viewingOrder.product_type }}</span></p>
                        <p class="grid min-w-0 grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">卡密数量</span><span class="tabular-nums">{{ viewingOrder.counts ? `${viewingOrder.counts.total} 张` : '未铸卡' }}</span></p>
                    </div>
                    <div class="grid grid-cols-2 gap-x-6 py-2">
                        <p class="grid min-w-0 grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">供货数量</span><span class="tabular-nums">{{ viewingOrder.quantity }} 张</span></p>
                        <p class="grid min-w-0 grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">总金额</span><span class="tabular-nums">{{ formatMoney(viewingOrder.total_price) }}</span></p>
                    </div>
                    <div class="grid grid-cols-2 gap-x-6 py-2">
                        <p class="grid min-w-0 grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">单价</span><span class="tabular-nums">{{ formatMoney(viewingOrder.unit_price) }}</span></p>
                        <p class="grid min-w-0 grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">创建时间</span><span class="truncate">{{ formatDateTime(viewingOrder.created_at) }}</span></p>
                    </div>
                    <div class="grid grid-cols-2 gap-x-6 py-2">
                        <p class="grid min-w-0 grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">完成时间</span><span class="truncate">{{ viewingOrder.completed_at ? formatDateTime(viewingOrder.completed_at) : '-' }}</span></p>
                        <p class="grid min-w-0 grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">备注</span><span class="truncate">{{ viewingOrder.remark || '-' }}</span></p>
                    </div>
                </div>
            </div>
            <SupplyOrderCardSummary
                v-if="viewingOrder.batch_id && viewingOrder.counts"
                :batch-id="viewingOrder.batch_id"
                :counts="viewingOrder.counts"
                :agent="isAgent"
                @fetch-codes="openCodesDialog"
            />
            <DialogFooter>
                <Button variant="outline" @click="detailDialogOpen = false">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <SupplyOrderCodesDialog v-if="isAgent" :order-no="codesOrderNo" @close="codesOrderNo = ''" />

    <!-- 历史供货快照修复弹窗 -->
    <Dialog :open="snapshotRepairDialogOpen" @update:open="v => snapshotRepairDialogOpen = v">
        <DialogContent v-if="snapshotRepairOrder" data-testid="agent-supply-snapshot-repair-dialog" :show-close="false" class="max-w-[620px] sm:max-w-[520px] sm:gap-3">
            <DialogHeaderRow
                test-id="agent-supply-snapshot-repair"
                :icon="Wrench"
                title="修复供货快照"
                description="选择在售商品，为该供货单重新冻结制卡快照"
                phone-description="选择在售商品，重新冻结制卡快照"
            />
            <div class="space-y-2">
                <Label id="agent-supply-snapshot-product-label" for="agent-supply-snapshot-product">商品</Label>
                <Select id="agent-supply-snapshot-product" v-model="snapshotRepairProductId" :disabled="snapshotRepairLoading">
                    <SelectTrigger id="agent-supply-snapshot-product-trigger" aria-labelledby="agent-supply-snapshot-product-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]">
                        <SelectValue placeholder="选择在售商品" />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem v-for="product in snapshotRepairProducts" :key="product.id" :value="product.id">
                            {{ product.name }} - {{ formatMoney(product.price) }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <p v-if="snapshotRepairLoading" class="text-xs text-muted-foreground">正在加载商品...</p>
                <p v-else-if="snapshotRepairProducts.length === 0" class="text-xs text-muted-foreground">当前应用暂无可用的在售商品</p>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="snapshotRepairSaving" @click="snapshotRepairDialogOpen = false">关闭</Button>
                <Button class="sm:h-8 sm:px-3 sm:py-0" :disabled="snapshotRepairLoading || snapshotRepairSaving || !snapshotRepairProductId" @click="repairSnapshot">确认修复</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 新建供货弹窗 -->
    <Dialog :open="createDialogOpen" @update:open="v => createDialogOpen = v">
        <DialogContent data-testid="agent-supply-create-dialog" :show-close="false" class="max-w-[620px] sm:max-w-[560px] sm:gap-2">
            <DialogHeaderRow test-id="agent-supply-create" :icon="Truck" title="新建供货" :description="isAgent ? '选择商品，配置供货数量' : '选择代理商和商品，配置供货数量'" class="pr-1" />
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 sm:max-h-[60vh] sm:space-y-2">
                <div data-testid="agent-supply-create-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:rounded-none sm:border-x-0 sm:border-y sm:bg-transparent sm:px-0 sm:py-2">
                    <div class="space-y-3 sm:grid sm:grid-cols-2 sm:gap-x-3 sm:gap-y-2 sm:space-y-0">
                        <div v-if="!isAgent" class="space-y-1.5">
                            <Label id="agent-supply-order-agent-label" for="agent-supply-order-agent" class="block text-xs font-bold opacity-70 uppercase">选择代理商</Label>
                            <Select id="agent-supply-order-agent" v-model="newOrder.agent_id">
                                <SelectTrigger id="agent-supply-order-agent-trigger" aria-labelledby="agent-supply-order-agent-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue placeholder="选择代理商" /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="agent in agents" :key="agent.id" :value="agent.id">
                                        {{ agent.name }} - 余额 {{ formatMoney(agent.balance) }}
                                    </SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div :class="['space-y-1.5', isAgent && 'sm:col-span-2']">
                            <Label id="agent-supply-order-product-label" for="agent-supply-order-product" class="block text-xs font-bold opacity-70 uppercase">选择商品</Label>
                            <Select id="agent-supply-order-product" v-model="newOrder.product_id">
                                <SelectTrigger id="agent-supply-order-product-trigger" aria-labelledby="agent-supply-order-product-label" :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue placeholder="选择商品" /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="product in products" :key="product.id" :value="product.id">
                                        {{ product.name }} - {{ formatMoney(product.price) }}
                                    </SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div class="grid gap-2 sm:col-span-2 sm:grid-cols-[180px_minmax(0,1fr)]">
                            <div class="space-y-1.5">
                                <Label for="agent-supply-order-quantity" class="block text-xs font-bold opacity-70 uppercase">数量</Label>
                                <Input id="agent-supply-order-quantity" type="number" v-model.number="newOrder.quantity" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" min="1" />
                            </div>
                            <div class="space-y-1.5">
                                <Label for="agent-supply-order-remark" class="block text-xs font-bold opacity-70 uppercase">备注</Label>
                                <Input id="agent-supply-order-remark" v-model="newOrder.remark" :class="['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass]" placeholder="可选" />
                            </div>
                        </div>
                        <div v-if="createOptionsLoading" class="text-xs text-muted-foreground sm:col-span-2">正在加载可供货代理商和商品...</div>
                        <div v-else-if="createOptionsError" class="text-xs text-destructive sm:col-span-2">{{ createOptionsError }}</div>
                        <div v-else-if="isAgent ? products.length === 0 : agents.length === 0 || products.length === 0" class="text-xs text-muted-foreground sm:col-span-2">
                            {{ isAgent ? '当前应用暂无可下单的在售商品' : '当前应用暂无可供货的正常代理商或在售商品' }}
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        供货信息
                    </span>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="createDialogOpen = false">取消</Button>
                <Button class="sm:h-8 sm:px-3 sm:py-0" @click="createOrder" :disabled="createSaving || createOptionsLoading">创建订单</Button>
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
                <DialogDescription class="sr-only">查看供货管理功能说明</DialogDescription>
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
        </div>
</template>
