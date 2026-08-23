/******************************************************************************
 *  File: frontend/src/views/agent/AgentAudit.vue
 *  Description: Vue component AgentAudit for AgentAudit, with script setup and template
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
import { useListViewport } from '@/composables/useListViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import {
    Eye, Download, CreditCard,
    Lightbulb, HelpCircle, ChevronLeft, ChevronRight,
    RefreshCw,
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { useToast } from '@/composables/useToast';
import type { AgentAuditRecord, AuditRecordStatus } from '@/types';
import { auditRecordStatusConfig } from '@/types';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';

const toast = useToast();
const appStore = useAppStore();
const { isDesktopListViewport } = useListViewport();
const auditScrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.agent_enabled,
    configTab: 'trial'
});

// 数据状态
const records = ref<AgentAuditRecord[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
let isInitialAppLoad = true;

const searchQuery = ref('');
type AuditStatusFilter = 'all' | AuditRecordStatus;
interface AuditRecordParams {
    app_id?: string;
    status?: AuditRecordStatus;
    keyword?: string;
}
interface AuditExportParams {
    app_id?: string;
    status?: AuditRecordStatus;
}
interface AgentAuditExportRecord {
    card_code: string;
    agent_name: string;
    product_name: string;
    fetch_time: string;
    status: AuditRecordStatus;
    use_user: string;
}
interface AgentAuditExportResponse {
    count: number;
    limit: number;
    truncated: boolean;
    records: AgentAuditExportRecord[];
}
const statusOptions: Array<{ value: AuditStatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'unused', label: '未使用' },
    { value: 'used', label: '已使用' },
    { value: 'expired', label: '已过期' },
];
const statusFilter = ref<AuditStatusFilter>('all');

const ensureCurrentApp = async () => {
    if (appStore.currentAppId) {
        return appStore.currentAppId;
    }

    if (appStore.apps.length === 0) {
        await appStore.fetchApps();
    }

    if (!appStore.currentAppId && appStore.apps.length > 0) {
        const fallbackApp = appStore.apps.find(app => app.status === 'active') || appStore.apps[0];
        appStore.setCurrentApp(fallbackApp?.app_id || null);
    }

    return appStore.currentAppId;
};

// 加载审计记录
const loadRecords = async (refresh = false) => {
    const currentAppId = await ensureCurrentApp();

    if (moduleDisabled.value) {
        records.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    if (!currentAppId) {
        records.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = records.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        records.value = [];
    }
    loadError.value = '';
    try {
        const params: AuditRecordParams = { app_id: currentAppId };
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value.trim();

        const res = await api.get('agents/audit', { params });
        records.value = res.data.items || [];
        return true;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '加载审计记录失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
        void nextTick(syncAndObserveAuditDesktopGrid);
    }
};


const refreshRecords = async () => {
    const loaded = await loadRecords(true);
    if (loaded) {
        toast.success('提卡审计已刷新');
    }
};

// 监听应用切换
watch(() => appStore.currentAppId, async () => {
    if (isInitialAppLoad) return;
    await checkModuleStatus();
    loadRecords();
});

// 监听筛选变化
const debouncedLoadRecords = useDebounceFn(() => {
    loadRecords();
}, 300);

watch([statusFilter, searchQuery], () => {
    debouncedLoadRecords();
});

onMounted(async () => {
    await ensureCurrentApp();
    await checkModuleStatus();
    await loadRecords();
    isInitialAppLoad = false;
    window.addEventListener('resize', syncAndObserveAuditDesktopGrid);
    void nextTick(syncAndObserveAuditDesktopGrid);
});

onUnmounted(() => {
    window.removeEventListener('resize', syncAndObserveAuditDesktopGrid);
    auditDesktopGridObserver?.disconnect();
    auditDesktopGridObserver = null;
    auditDesktopGridObservedTargets = [];
    if (auditDesktopGridFrame !== null) {
        window.cancelAnimationFrame(auditDesktopGridFrame);
        auditDesktopGridFrame = null;
    }
});

onUpdated(() => {
    syncAndObserveAuditDesktopGrid();
});

const filteredRecords = computed(() => records.value);

watch(records, () => {
    void nextTick(syncAndObserveAuditDesktopGrid);
}, { flush: 'post' });

const detailDialogOpen = ref(false);
const viewingRecord = ref<AgentAuditRecord | null>(null);
const expandedDesktopRecordId = ref<string | null>(null);
const exporting = ref(false);
const auditDesktopGridStyle = ref<Record<string, string>>({});
let auditDesktopGridObserver: ResizeObserver | null = null;
let auditDesktopGridObservedTargets: HTMLElement[] = [];
let auditDesktopGridFrame: number | null = null;

const syncAuditDesktopGrid = () => {
    if (typeof window === 'undefined' || !isDesktopListViewport.value) {
        auditDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    const firstDesktopRow = document.querySelector<HTMLElement>('[data-testid="agent-audit-desktop-row"]');
    if (!searchField || !filters || !firstDesktopRow) {
        return;
    }

    const contentRect = firstDesktopRow.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    const searchCenterY = searchRect.top + searchRect.height / 2;
    const filterCenterY = filterRect.top + filterRect.height / 2;
    if (Math.abs(searchCenterY - filterCenterY) > 2 || contentRect.width === 0) {
        return;
    }

    const timeStart = (searchRect.right + filterRect.left) / 2 - contentRect.left;
    const statusWidth = 68;
    const maxTimeWidth = 128;
    const minTimeWidth = 112;
    const flexibleWidth = timeStart;
    const availableTailWidth = contentRect.width - timeStart - statusWidth - 52;
    if (flexibleWidth <= 0 || availableTailWidth < minTimeWidth) {
        return;
    }
    const timeWidth = Math.min(maxTimeWidth, availableTailWidth);
    const actionsWidth = contentRect.width - timeStart - timeWidth - statusWidth;

    const roundWidth = (width: number) => Math.round(width * 100) / 100;
    auditDesktopGridStyle.value = {
        gridTemplateColumns: `${roundWidth(flexibleWidth * 1.55 / 3.55)}px ${roundWidth(flexibleWidth / 3.55)}px ${roundWidth(flexibleWidth / 3.55)}px ${timeWidth}px ${statusWidth}px ${roundWidth(actionsWidth)}px`
    };
};

const scheduleAuditDesktopGridSync = () => {
    if (typeof window === 'undefined' || auditDesktopGridFrame !== null) return;
    auditDesktopGridFrame = window.requestAnimationFrame(() => {
        auditDesktopGridFrame = null;
        syncAuditDesktopGrid();
    });
};

const syncAndObserveAuditDesktopGrid = () => {
    if (typeof window === 'undefined') return;
    if (!isDesktopListViewport.value) {
        auditDesktopGridStyle.value = {};
        auditDesktopGridObserver?.disconnect();
        auditDesktopGridObservedTargets = [];
        return;
    }
    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) return;

    syncAuditDesktopGrid();
    scheduleAuditDesktopGridSync();
    if (typeof ResizeObserver === 'undefined') return;

    const firstDesktopRow = document.querySelector<HTMLElement>('[data-testid="agent-audit-desktop-row"]');
    if (!firstDesktopRow) return;
    const targets = [firstDesktopRow, searchField, filters];
    if (!auditDesktopGridObserver || !targets.every(target => auditDesktopGridObservedTargets.includes(target))) {
        auditDesktopGridObserver?.disconnect();
        auditDesktopGridObservedTargets = targets;
        auditDesktopGridObserver = new ResizeObserver(() => {
            syncAuditDesktopGrid();
            scheduleAuditDesktopGridSync();
        });
        targets.forEach(target => auditDesktopGridObserver?.observe(target));
    }
};

const viewDetail = (record: AgentAuditRecord) => {
    viewingRecord.value = record;
    detailDialogOpen.value = true;
};

const toggleDesktopRecord = (recordId: string) => {
    expandedDesktopRecordId.value = expandedDesktopRecordId.value === recordId ? null : recordId;
};

const csvValue = (value: string | number | null | undefined) => `"${String(value ?? '').replace(/"/g, '""')}"`;

const exportRecords = async () => {
    if (!appStore.currentAppId) {
        toast.warning('请先选择应用');
        return;
    }

    exporting.value = true;
    try {
        const params: AuditExportParams = { app_id: appStore.currentAppId };
        if (statusFilter.value !== 'all') params.status = statusFilter.value;

        const res = await api.get('agents/audit/export', { params });
        const exportResponse: AgentAuditExportResponse = res.data;
        const exportData = exportResponse.records || [];
        if (exportData.length === 0) {
            toast.warning('没有可导出的提卡审计记录');
            return;
        }

        const headers = ['卡密', '代理商', '商品', '提取时间', '状态', '使用用户'];
        const rows = exportData.map(record => [
            record.card_code,
            record.agent_name,
            record.product_name,
            record.fetch_time,
            auditRecordStatusConfig[record.status]?.label || record.status,
            record.use_user || '-'
        ].map(csvValue).join(','));
        const csv = [headers.join(','), ...rows].join('\n');
        const blob = new Blob(['\uFEFF' + csv], { type: 'text/csv;charset=utf-8;' });
        const link = document.createElement('a');
        link.href = URL.createObjectURL(blob);
        link.download = `提卡审计_${new Date().toISOString().slice(0, 10)}.csv`;
        link.click();
        URL.revokeObjectURL(link.href);
        if (exportResponse.truncated) {
            toast.warning(`已导出前 ${exportResponse.limit} 条提卡审计记录，结果已截断`);
        } else {
            toast.success(`已导出 ${exportData.length} 条提卡审计记录`);
        }
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '导出提卡审计失败'));
    } finally {
        exporting.value = false;
    }
};

// 帮助
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '提卡审计说明',
        content: [
            '【审计用途】\n记录所有代理商提取的卡密流向，便于追溯和核查。',
            '【状态说明】\n• 未使用: 卡密已发放但未被激活\n• 已使用: 卡密已被用户激活使用\n• 已过期: 超过有效期未使用',
            '【数据导出】\n支持导出Excel格式，可按时间、代理商、状态等条件筛选导出。'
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
        title="代理商系统已禁用"
        description="当前应用的代理商系统未启用。如需使用代理商审计功能，请前往应用配置中开启「代理商系统」选项。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
    <div data-testid="agent-audit-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <!-- Teleport 按钮和帮助到 Tabs 右侧 -->
        <Teleport to="#page-header-actions" defer>
            <div class="flex items-center gap-2">
                <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="exportRecords" :disabled="exporting || filteredRecords.length === 0">
                    <Download class="w-3.5 h-3.5 mr-1.5" /> {{ exporting ? '导出中' : '导出' }}
                </Button>
            </div>
        </Teleport>

        <Teleport v-if="hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
            <Button
                data-testid="agent-audit-mobile-export-button"
                variant="outline"
                size="icon"
                class="app-control-panel h-8 w-8 !flex-none sm:hidden"
                aria-label="导出提卡审计"
                :disabled="exporting || filteredRecords.length === 0"
                @click="exportRecords"
            >
                <Download class="w-3.5 h-3.5" />
            </Button>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton label="提卡审计说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">提卡审计说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="agent-audit-header-refresh" label="刷新提卡审计" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshRecords">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshRecords" :disabled="isRefreshing || !appStore.currentAppId">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <ListSearchToolbar
            v-model="searchQuery"
            search-id="audit-search"
            search-label="搜索审计记录"
            search-placeholder="搜索卡密、代理商或订单号..."
            :disabled="!appStore.currentAppId"
            filter-variant="tabs"
            mobile-inline-controls
        >
            <template #filters>
                <Label id="agent-audit-status-filter-label" for="agent-audit-status-filter" class="sr-only">筛选提卡状态</Label>
                <Select id="agent-audit-status-filter" :model-value="statusFilter" @update:model-value="value => statusFilter = value as AuditStatusFilter">
                    <SelectTrigger
                        id="agent-audit-status-filter-trigger"
                        data-testid="agent-audit-status-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-labelledby="agent-audit-status-filter-label"
                        aria-label="筛选提卡状态"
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
                    ariaLabel="筛选提卡状态"
                    test-id="agent-audit-status-filter-tabs"
                    option-test-id-prefix="agent-audit-status-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => statusFilter = value as AuditStatusFilter"
                />
            </template>
        </ListSearchToolbar>

        <div :ref="auditScrollbarAlignment.setScrollContainer" data-testid="agent-audit-list-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
        <div :ref="auditScrollbarAlignment.setContentContainer" data-testid="agent-audit-content" class="space-y-3 md:space-y-4">
        <StaleDataAlert
            v-if="loadError && filteredRecords.length > 0"
            title="当前显示的是上次成功加载的提卡审计"
            :message="loadError"
            @retry="refreshRecords"
        />

        <ListEmptyState v-if="!appStore.currentAppId" :icon="CreditCard" message="暂无提卡审计，请先创建应用" compact />

        <div v-else-if="filteredRecords.length > 0 && !isDesktopListViewport" class="space-y-3 sm:hidden"><Card v-for="record in filteredRecords" :key="record.record_id" data-testid="agent-audit-mobile-card" class="app-content-panel border-muted shadow-none sm:hidden"><CardContent class="p-3"><div class="flex min-w-0 items-start justify-between gap-2"><div class="min-w-0"><code class="block truncate text-sm font-mono">{{ record.card_code }}</code><p class="mt-1 truncate text-xs text-muted-foreground">{{ record.agent_name }} · {{ record.product_name }}</p></div><Badge :class="cn('shrink-0 text-[10px]', auditRecordStatusConfig[record.status].bg, auditRecordStatusConfig[record.status].color)">{{ auditRecordStatusConfig[record.status].label }}</Badge></div><div class="mt-2 flex justify-between text-xs text-muted-foreground"><span>{{ formatDateTime(record.fetch_time) }}</span><span>{{ record.use_user || '未使用' }}</span></div></CardContent></Card></div>
        <div v-else-if="!loading && !loadError && (!isDesktopListViewport || filteredRecords.length === 0)" class="py-10 text-center text-sm text-muted-foreground">暂无提卡审计记录<br /><span class="text-xs">当前筛选条件下没有提卡审计记录</span></div>
        <Card v-if="isDesktopListViewport && (filteredRecords.length > 0 || loading || loadError)" class="app-content-panel hidden shadow-none border-muted sm:block">
            <CardContent class="p-0">
                <div v-if="loading" class="py-8 text-center text-sm text-muted-foreground">正在加载提卡审计记录...</div>
                <div v-else-if="loadError && filteredRecords.length === 0" class="py-8 text-center text-sm text-muted-foreground"><p>提卡审计加载失败</p><p class="mt-1 text-xs">{{ loadError }}</p><Button variant="outline" size="sm" class="mt-3 h-8 text-xs" @click="refreshRecords"><RefreshCw class="mr-1.5 h-3.5 w-3.5" />重新加载</Button></div>
                <div v-else-if="filteredRecords.length === 0" class="py-8 text-center text-sm text-muted-foreground">暂无提卡审计记录</div>
                <div v-else class="divide-y">
                    <div v-for="record in filteredRecords" :key="record.record_id" data-testid="agent-audit-desktop-row" :data-grid-template="auditDesktopGridStyle.gridTemplateColumns || ''" :aria-expanded="expandedDesktopRecordId === record.record_id" class="group hidden cursor-pointer items-center transition-colors hover:bg-muted/30 sm:grid sm:grid-cols-[minmax(0,1.55fr)_minmax(0,1fr)_minmax(0,1fr)_112px_68px_52px] sm:py-0" :style="auditDesktopGridStyle" @click="toggleDesktopRecord(record.record_id)">
                        <div data-testid="agent-audit-desktop-agent" class="min-w-0 px-3 py-2"><div class="flex min-w-0 items-center gap-2"><IdenticonAvatar :seed="record.agent_id || record.agent_name" kind="agent" size="sm" :label="`${record.agent_name || '代理商'}头像`" /><div class="min-w-0"><p class="truncate text-sm font-medium">{{ record.agent_name }}</p><p class="mt-0.5 text-[10px] text-muted-foreground">代理商</p></div></div></div>
                        <div data-testid="agent-audit-desktop-card" class="min-w-0 border-l border-border/60 px-2 py-2"><code class="block truncate text-sm font-semibold">{{ record.card_code }}</code><p class="mt-0.5 text-[10px] text-muted-foreground">卡密</p></div>
                        <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center"><p class="truncate text-sm font-medium">{{ record.product_name }}</p><p class="mt-0.5 text-[10px] text-muted-foreground">商品</p></div>
                        <div class="min-w-0 truncate border-l border-border/60 px-2 py-2 text-center text-xs tabular-nums text-muted-foreground">{{ formatDateTime(record.fetch_time) }}</div>
                        <div class="flex min-w-0 items-center justify-center border-l border-border/60 py-2"><Badge :class="cn('h-5 shrink-0 text-[10px]', auditRecordStatusConfig[record.status].bg, auditRecordStatusConfig[record.status].color)">{{ auditRecordStatusConfig[record.status].label }}</Badge></div>
                        <div data-testid="agent-audit-desktop-actions" class="flex items-center justify-center border-l border-border px-0 py-2" @click.stop><TooltipButton label="查看详情" variant="ghost" size="icon" class="h-7 w-7" @click="viewDetail(record)"><Eye class="h-4 w-4" /></TooltipButton></div>
                        <div v-if="expandedDesktopRecordId === record.record_id" data-testid="agent-audit-desktop-details" class="col-span-full hidden border-t border-border/60 bg-muted/10 py-2 text-xs text-muted-foreground sm:grid sm:grid-cols-[minmax(0,1.55fr)_minmax(0,1fr)_minmax(0,1fr)_112px_68px_52px]" :style="auditDesktopGridStyle"><p class="min-w-0 truncate px-3"><span class="mr-1 text-muted-foreground/70">供货单</span>{{ record.supply_order || '-' }}</p><p class="min-w-0 truncate px-2"><span class="mr-1 text-muted-foreground/70">使用用户</span>{{ record.use_user || '-' }}</p><div aria-hidden="true" /><p class="col-span-2 min-w-0 truncate px-2 text-center"><span class="mr-1 text-muted-foreground/70">使用时间</span>{{ record.use_time ? formatDateTime(record.use_time) : '-' }}</p><div aria-hidden="true" /></div>
                    </div>
                </div>
            </CardContent>
        </Card>
        </div>
        </div>
    </div>

    <Dialog :open="detailDialogOpen" @update:open="v => detailDialogOpen = v">
        <DialogContent class="max-w-[620px] sm:max-w-[520px] sm:gap-3" v-if="viewingRecord">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <CreditCard class="w-5 h-5 mr-2 text-primary" />
                    卡密详情
                </DialogTitle>
                <DialogDescription class="sr-only">查看卡密提取和使用详细信息</DialogDescription>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 sm:hidden">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9">
                    <div class="rounded-lg border border-border/50 bg-background/70 p-3">
                        <code class="text-lg font-mono font-bold">{{ viewingRecord.card_code }}</code>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        卡密信息
                    </span>
                </div>

                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 py-3">
                    <div class="grid gap-3 pr-24 text-sm sm:grid-cols-2">
                        <div><span class="text-muted-foreground">代理商:</span> {{ viewingRecord.agent_name }}</div>
                        <div><span class="text-muted-foreground">商品:</span> {{ viewingRecord.product_name }}</div>
                        <div><span class="text-muted-foreground">供货单:</span> {{ viewingRecord.supply_order }}</div>
                        <div><span class="text-muted-foreground">提取时间:</span> {{ formatDateTime(viewingRecord.fetch_time) }}</div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        提取记录
                    </span>
                </div>

                <div v-if="viewingRecord.use_time" class="relative rounded-lg border border-green-500/20 bg-green-500/10 px-3 py-3">
                    <div class="pr-24">
                        <p class="mb-1 text-sm font-medium text-green-600">使用信息</p>
                        <p class="text-xs">用户: {{ viewingRecord.use_user }}</p>
                        <p class="text-xs">时间: {{ formatDateTime(viewingRecord.use_time) }}</p>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-green-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-green-600 dark:text-green-400">
                        使用信息
                    </span>
                </div>
            </div>
            <div data-testid="agent-audit-detail-desktop-grid" class="hidden text-sm sm:block">
                <p class="mb-3 truncate font-mono font-semibold">{{ viewingRecord.card_code }}</p>
                <div class="divide-y border-y border-border/60">
                    <div class="grid grid-cols-2 gap-x-6 py-2"><p class="grid grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">代理商</span><span class="truncate">{{ viewingRecord.agent_name }}</span></p><p class="grid grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">商品</span><span class="truncate">{{ viewingRecord.product_name }}</span></p></div>
                    <div class="grid grid-cols-2 gap-x-6 py-2"><p class="grid grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">供货单</span><span class="truncate font-mono">{{ viewingRecord.supply_order || '-' }}</span></p><p class="grid grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">提取时间</span><span class="truncate">{{ formatDateTime(viewingRecord.fetch_time) }}</span></p></div>
                    <div class="grid grid-cols-2 gap-x-6 py-2"><p class="grid grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">使用用户</span><span class="truncate">{{ viewingRecord.use_user || '-' }}</span></p><p class="grid grid-cols-[72px_minmax(0,1fr)] gap-2"><span class="text-xs text-muted-foreground">使用时间</span><span class="truncate">{{ viewingRecord.use_time ? formatDateTime(viewingRecord.use_time) : '-' }}</span></p></div>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" @click="detailDialogOpen = false">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
        <DialogContent class="max-w-[620px]">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ infoDialog.title }}
                </DialogTitle>
                <DialogDescription class="sr-only">查看提卡审计功能说明</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9">
                    <p class="min-h-[80px] whitespace-pre-line leading-relaxed">{{ infoDialog.content[infoDialog.currentIndex] }}</p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        功能说明
                    </span>
                </div>
                <div v-if="infoDialog.content.length > 1" class="flex items-center justify-between border-t pt-4">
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
</template>
