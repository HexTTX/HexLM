/******************************************************************************
 *  File: frontend/src/views/audit/ActivationLog.vue
 *  Description: Vue component ActivationLog for ActivationLog, with script setup and template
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
import { computed, ref, watch, onMounted } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import ListEmptyState from '@/components/ListEmptyState.vue';
import TableStatusRow from '@/components/TableStatusRow.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import UserIdentity from '@/components/UserIdentity.vue';
import IPLocationText from '@/components/IPLocationText.vue';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import {
    Search, Eye, Download, Clock,
    CreditCard, MapPin, Lightbulb, HelpCircle,
    ChevronDown, ChevronLeft, ChevronRight, RefreshCw, XCircle
} from 'lucide-vue-next';
import { useToast } from '@/composables/useToast';
import { useAppStore } from '@/stores/app';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { formatDateTime } from '@/utils/formatters';
import { getErrorMessage } from '@/utils/errors';
import { getActivationSourceLabel, getCardTypeLabel } from '@/utils/displayLabels';
import { collectPagedCsvRows, downloadCsv } from '@/utils/pagedCsvExport';
import api from '@/lib/axios';
import FilterTabs from '@/components/FilterTabs.vue';

const toast = useToast();
const appStore = useAppStore();
const { isWideDesktopViewport } = useAdminViewport();
const activationLogScrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

// 接口定义（匹配后端 ActivationLog 模型）
interface ActivationRecord {
    log_id: string;
    created_at: string;
    app_id: string;
    card_id: string;
    card_code: string;
    card_type: string;
    license_user_id: string;
    username: string;
    time_value: number;
    points_value: number;
    before_time: number;
    before_points: number;
    after_time: number;
    after_points: number;
    source: string;
    ip: string;
    location?: string;
    carrier?: string;
    user_id: string;
}

interface ActivationLogParams {
    app_id?: string | null;
    keyword?: string;
    source?: string;
    page_size?: number;
}

// 数据状态
const records = ref<ActivationRecord[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
const total = ref(0);
const searchQuery = ref('');
const sourceFilter = ref('all');
type ActivationSourceOption = { value: string; label: string };

const sourceOptions: ActivationSourceOption[] = [
    { value: 'all', label: '全部' },
    { value: 'admin', label: '后台' },
    { value: 'shop', label: '商城' },
    { value: 'client', label: '客户端' },
    { value: 'payment_callback', label: '支付回调' },
    { value: 'auto_deliver', label: '自动发货' },
    { value: 'manual', label: '手动激活' },
    { value: 'card', label: '卡密激活' },
];
const activationQuickSourceOptions: ActivationSourceOption[] = [
    { value: 'all', label: '全部' },
    { value: 'admin', label: '后台' },
    { value: 'shop', label: '商城' },
    { value: 'client', label: '客户端' },
];
const activationAdditionalSourceOptions: ActivationSourceOption[] = [
    { value: 'payment_callback', label: '支付回调' },
    { value: 'auto_deliver', label: '自动发货' },
    { value: 'manual', label: '手动激活' },
    { value: 'card', label: '卡密激活' },
];
const additionalSourceFilter = computed<string | undefined>(() => (
    activationAdditionalSourceOptions.some(option => option.value === sourceFilter.value)
        ? sourceFilter.value
        : undefined
));
const updateAdditionalSource = (value: unknown) => {
    if (typeof value === 'string' && activationAdditionalSourceOptions.some(option => option.value === value)) {
        sourceFilter.value = value;
    }
};


// 加载数据
const loadRecords = async (refresh = false) => {
    if (!appStore.currentAppId) {
        records.value = [];
        total.value = 0;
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
        total.value = 0;
    }
    loadError.value = '';
    try {
        const params: ActivationLogParams = {};
        if (appStore.currentAppId) params.app_id = appStore.currentAppId;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value.trim();
        if (sourceFilter.value !== 'all') params.source = sourceFilter.value;

        const res = await api.get('logs/activation', { params });
        records.value = res.data.items || [];
        total.value = res.data.total || 0;
        return true;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '加载激活日志失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
};


const refreshRecords = async () => {
    const loaded = await loadRecords(true);
    if (loaded) {
        toast.success('激活日志已刷新');
    }
};

const detailDialogOpen = ref(false);
const viewingRecord = ref<ActivationRecord | null>(null);
const expandedRecordId = ref<string | null>(null);

const viewDetail = (record: ActivationRecord) => {
    viewingRecord.value = record;
    detailDialogOpen.value = true;
};

const toggleRecordDetail = (logId: string) => {
    expandedRecordId.value = expandedRecordId.value === logId ? null : logId;
};

const formatActivationValue = (record: ActivationRecord) => {
    const values: string[] = [];
    if (record.time_value) {
        values.push(`时长 +${record.time_value} 分钟`);
    }
    if (record.points_value) {
        values.push(`点数 +${record.points_value} 点`);
    }
    return values.join(' / ') || '-';
};

// 导出激活记录
const exportRecords = async () => {
    try {
        const params: ActivationLogParams = { app_id: appStore.currentAppId };
        if (searchQuery.value.trim()) params.keyword = searchQuery.value;
        if (sourceFilter.value !== 'all') params.source = sourceFilter.value;

        const headers = ['卡密码', '卡密类型', '用户名', '用户ID', '充值时长(分钟)', '充值点数', '变化前时长', '变化前点数', '变化后时长', '变化后点数', '来源', 'IP地址', '激活时间'];
        const { rows, count } = await collectPagedCsvRows<ActivationRecord>(
            async (page, pageSize) => {
                const res = await api.get('logs/activation', { params: { ...params, page, page_size: pageSize } });
                return { items: res.data.items || [], total: res.data.total };
            },
            (record) => [
                record.card_code || '',
                getCardTypeLabel(record.card_type),
                record.username || '',
                record.license_user_id || '',
                record.time_value || 0,
                record.points_value || 0,
                record.before_time || 0,
                record.before_points || 0,
                record.after_time || 0,
                record.after_points || 0,
                getActivationSourceLabel(record.source),
                record.ip || '',
                record.created_at || ''
            ],
        );

        downloadCsv(`激活日志_${new Date().toISOString().slice(0, 10)}.csv`, headers, rows);
        toast.success(`已导出 ${count} 条激活记录`);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '导出失败'));
    }
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '激活日志说明',
        content: [
            '【激活记录】记录所有卡密激活操作，包括激活时间、激活用户、充值内容等详细信息。',
            '【充值内容】激活卡密后会为用户账户充值时长（分钟）和/或点数，记录中显示充值前后的余额变化。',
            '【来源标识】记录激活来源，如「客户端」、「网页」等，便于追踪激活渠道。',
            '【导出功能】可将激活日志导出为 CSV 格式，包含完整的激活详情和余额变化记录。',
            '【统计数据】顶部卡片展示激活总数、今日激活、累计充值时长和点数等关键指标。'
        ],
        paged: true,
        currentIndex: 0
    };
};

// 监听应用切换
watch(() => appStore.currentAppId, () => {
    loadRecords();
});

// 监听筛选变化
const debouncedLoadRecords = useDebounceFn(() => {
    loadRecords();
}, 300);

watch([searchQuery, sourceFilter], () => {
    debouncedLoadRecords();
});

onMounted(() => {
    loadRecords();
});
</script>

<template>
    <div data-testid="activation-log-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <!-- 页面头部：导出和灯泡 -->
        <Teleport to="#page-header-actions" defer>
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="exportRecords" :disabled="records.length === 0">
                <Download class="w-3.5 h-3.5 mr-1.5" /> 导出
            </Button>
        </Teleport>

        <Teleport v-if="hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
            <Button
                data-testid="activation-mobile-export-button"
                variant="outline"
                size="icon"
                class="app-control-panel h-8 w-8 !flex-none sm:hidden"
                aria-label="导出激活日志"
                :disabled="records.length === 0"
                @click="exportRecords"
            >
                <Download class="w-3.5 h-3.5" />
            </Button>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton label="激活日志说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">激活日志说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="activation-log-header-refresh" label="刷新激活日志" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshRecords">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshRecords" :disabled="isRefreshing || !appStore.currentAppId">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <div class="flex flex-wrap items-stretch gap-2 sm:flex-nowrap sm:items-center xl:flex-wrap" :class="{ 'opacity-50 pointer-events-none': !appStore.currentAppId }">
            <div class="relative min-w-0 flex-1 sm:min-w-[220px] sm:flex-1">
                <label for="activation-search" class="sr-only">搜索激活记录</label>
                <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input id="activation-search" aria-label="搜索激活记录" v-model="searchQuery" placeholder="搜索卡密、用户名或用户ID..." class="app-control-panel h-9 pl-9" :disabled="!appStore.currentAppId" />
            </div>
            <div class="flex w-auto shrink-0 items-center gap-2 xl:w-auto">
                <label id="activation-source-filter-label" for="activation-source-filter" class="sr-only">筛选激活来源</label>
                <Select id="activation-source-filter" :model-value="sourceFilter" @update:model-value="value => sourceFilter = value as string">
                    <SelectTrigger
                        id="activation-source-filter-trigger"
                        data-testid="activation-source-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:w-20 xl:hidden"
                        aria-labelledby="activation-source-filter-label"
                        :disabled="!appStore.currentAppId"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end" class="min-w-32" data-testid="activation-source-filter-content">
                        <SelectItem v-for="opt in sourceOptions" :key="opt.value" :value="opt.value" class="whitespace-nowrap" :data-testid="`activation-source-filter-option-${opt.value}`">
                            {{ opt.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    :model-value="sourceFilter"
                    :options="activationQuickSourceOptions"
                    ariaLabel="筛选激活来源"
                    test-id="activation-source-filter-tabs"
                    option-test-id-prefix="activation-source-filter-chip"
                    class="hidden xl:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => sourceFilter = value"
                />
                <label id="activation-additional-source-filter-label" for="activation-additional-source-filter" class="sr-only">更多激活来源</label>
                <Select
                    id="activation-additional-source-filter"
                    data-testid="activation-additional-source-filter"
                    :model-value="additionalSourceFilter"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="updateAdditionalSource"
                >
                    <SelectTrigger
                        id="activation-additional-source-filter-trigger"
                        data-testid="activation-additional-source-filter-trigger"
                        class="app-control-panel hidden h-9 w-28 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 xl:flex"
                        aria-labelledby="activation-additional-source-filter-label"
                    >
                        <SelectValue placeholder="更多来源" />
                    </SelectTrigger>
                    <SelectContent align="end" class="min-w-28">
                        <SelectItem v-for="opt in activationAdditionalSourceOptions" :key="opt.value" :value="opt.value" class="whitespace-nowrap">
                            {{ opt.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
            </div>
        </div>

        <div :ref="activationLogScrollbarAlignment.setScrollContainer" data-testid="activation-log-list-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
        <div :ref="activationLogScrollbarAlignment.setContentContainer" data-testid="activation-log-content" class="space-y-3 md:space-y-4">
        <StaleDataAlert
            v-if="loadError && records.length > 0"
            title="当前显示的是上次成功加载的激活日志"
            :message="loadError"
            @retry="refreshRecords"
        />

        <ListEmptyState v-if="!appStore.currentAppId" :icon="CreditCard" message="暂无数据，请先创建应用" compact />

        <div v-else-if="records.length > 0 && !isWideDesktopViewport" class="space-y-2 xl:hidden">
            <div
                v-for="record in records"
                :key="record.log_id"
                data-testid="activation-log-mobile-card"
                class="app-content-panel overflow-hidden rounded-lg border border-border p-3 text-left transition-colors hover:bg-muted/30 xl:hidden"
                @click="toggleRecordDetail(record.log_id)"
            >
                <div class="sm:hidden">
                <div class="flex min-w-0 items-start gap-2">
                    <div class="min-w-0 flex-1">
                        <code class="block truncate text-sm font-mono font-medium text-foreground">{{ record.card_code }}</code>
                    </div>
                    <Badge variant="secondary" class="shrink-0 text-[10px]">{{ getActivationSourceLabel(record.source) }}</Badge>
                    <button
                        type="button"
                        data-testid="activation-log-mobile-toggle-button"
                        class="flex h-6 w-6 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground"
                        :aria-expanded="expandedRecordId === record.log_id"
                        :aria-label="expandedRecordId === record.log_id ? '收起激活详情' : '展开激活详情'"
                        @click.stop="toggleRecordDetail(record.log_id)"
                    >
                        <ChevronDown class="h-4 w-4 transition-transform" :class="{ 'rotate-180': expandedRecordId === record.log_id }" />
                    </button>
                </div>
                <div data-testid="activation-log-mobile-user-row" class="mt-1 flex w-full min-w-0 items-center justify-between gap-3 text-xs">
                    <p class="min-w-0 flex-1 truncate text-muted-foreground">{{ record.username || '-' }} · ID: {{ record.license_user_id || '-' }}</p>
                    <TooltipButton data-testid="activation-log-mobile-detail-button" label="查看完整详情" variant="ghost" size="icon" class="h-6 w-6 shrink-0" @click.stop="viewDetail(record)">
                        <Eye class="h-3.5 w-3.5" />
                    </TooltipButton>
                </div>
                <div data-testid="activation-log-mobile-value-row" class="mt-1 flex w-full min-w-0 items-center justify-between gap-3 text-xs">
                    <span class="truncate text-muted-foreground">{{ getCardTypeLabel(record.card_type) }}</span>
                    <div class="flex min-w-0 shrink-0 items-center gap-3">
                        <span v-if="record.time_value" class="text-blue-500">时长 +{{ record.time_value }} 分钟</span>
                        <span v-if="record.points_value" class="text-purple-500">点数 +{{ record.points_value }} 点</span>
                    </div>
                </div>
                <p class="mt-2 text-xs text-muted-foreground">{{ formatDateTime(record.created_at) }}</p>

                <div v-if="expandedRecordId === record.log_id" class="mt-3 space-y-3 border-t pt-3 text-xs">
                    <div class="grid grid-cols-2 gap-x-3 gap-y-2">
                        <div class="min-w-0">
                            <p class="text-muted-foreground">激活前余额</p>
                            <p class="mt-0.5 truncate">时长 {{ record.before_time }} 分钟</p>
                            <p class="mt-0.5 truncate">点数 {{ record.before_points }} 点</p>
                        </div>
                        <div class="min-w-0">
                            <p class="text-muted-foreground">激活后余额</p>
                            <p class="mt-0.5 truncate">时长 {{ record.after_time }} 分钟</p>
                            <p class="mt-0.5 truncate">点数 {{ record.after_points }} 点</p>
                        </div>
                        <div class="col-span-2 min-w-0">
                            <p class="text-muted-foreground">IP 地址</p>
                            <IPLocationText :ip="record.ip" :location="record.location" :carrier="record.carrier" class="mt-0.5 block truncate" />
                        </div>
                    </div>
                </div>
                </div>

                <div data-testid="activation-log-compact-card" class="hidden sm:block xl:hidden">
                    <div class="flex min-w-0 items-center gap-2">
                        <code class="min-w-0 flex-1 truncate font-mono text-sm font-medium text-foreground">{{ record.card_code }}</code>
                        <Badge variant="secondary" class="shrink-0 whitespace-nowrap text-[10px]">{{ getActivationSourceLabel(record.source) }}</Badge>
                        <TooltipButton label="查看完整详情" variant="ghost" size="icon" class="h-6 w-6 shrink-0" @click.stop="viewDetail(record)">
                            <Eye class="h-3.5 w-3.5" />
                        </TooltipButton>
                        <button
                            type="button"
                            class="flex h-6 w-6 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground"
                            :aria-expanded="expandedRecordId === record.log_id"
                            :aria-label="expandedRecordId === record.log_id ? '收起激活详情' : '展开激活详情'"
                            @click.stop="toggleRecordDetail(record.log_id)"
                        >
                            <ChevronDown class="h-4 w-4 transition-transform" :class="{ 'rotate-180': expandedRecordId === record.log_id }" />
                        </button>
                    </div>
                    <div class="mt-2 grid grid-cols-2 gap-x-6 gap-y-1.5 text-xs">
                        <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">用户</span><span class="min-w-0 flex-1 truncate text-right">{{ record.username || '-' }} · {{ record.license_user_id || '-' }}</span></div>
                        <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">类型</span><span class="min-w-0 flex-1 truncate text-right">{{ getCardTypeLabel(record.card_type) }}</span></div>
                        <div data-testid="activation-log-compact-value-row" class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">充值</span><span class="min-w-0 flex-1 truncate text-right">{{ formatActivationValue(record) }}</span></div>
                        <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">时间</span><span class="min-w-0 flex-1 truncate text-right">{{ formatDateTime(record.created_at) }}</span></div>
                    </div>
                    <div v-if="expandedRecordId === record.log_id" class="mt-2 grid grid-cols-2 gap-x-6 gap-y-1.5 border-t pt-2 text-xs">
                        <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">激活前</span><span class="min-w-0 flex-1 truncate text-right">时长 {{ record.before_time }} / 点数 {{ record.before_points }}</span></div>
                        <div class="flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">激活后</span><span class="min-w-0 flex-1 truncate text-right">时长 {{ record.after_time }} / 点数 {{ record.after_points }}</span></div>
                        <div class="col-span-2 flex min-w-0 items-center gap-2"><span class="shrink-0 text-muted-foreground">IP 地址</span><IPLocationText :ip="record.ip" :location="record.location" :carrier="record.carrier" class="min-w-0 flex-1 truncate text-right" /></div>
                    </div>
                </div>
            </div>
        </div>
        <div v-else-if="records.length === 0 && !loading && !loadError" class="py-12 text-center text-sm text-muted-foreground xl:hidden">暂无数据</div>
        <Card v-if="isWideDesktopViewport && (records.length > 0 || loading || loadError)" class="app-content-panel hidden shadow-none border-muted xl:block">
            <CardContent class="p-0">
                <div class="overflow-x-auto">
                <table data-testid="activation-log-desktop-table" class="w-full">
                    <thead class="bg-muted/30">
                        <tr class="text-xs text-muted-foreground">
                            <th class="text-left p-3 font-medium">用户</th>
                            <th class="text-left p-3 font-medium">卡密</th>
                            <th class="text-center p-3 font-medium">类型</th>
                            <th class="text-center p-3 font-medium">充值内容</th>
                            <th class="text-center p-3 font-medium">来源</th>
                            <th class="text-center p-3 font-medium">时间</th>
                            <th class="text-right p-3 font-medium">操作</th>
                        </tr>
                    </thead>
                    <tbody class="divide-y">
                        <TableStatusRow v-if="loading" :col-span="7" loading />
                        <TableStatusRow v-else-if="loadError && records.length === 0" :col-span="7" :icon="XCircle" title="激活日志暂时不可用" :message="loadError">
                            <Button variant="outline" size="sm" @click="refreshRecords">
                                <RefreshCw class="w-3.5 h-3.5 mr-1.5" />
                                重新加载
                            </Button>
                        </TableStatusRow>
                        <TableStatusRow v-else-if="records.length === 0" :col-span="7" message="暂无数据" />
                        <tr v-else v-for="record in records" :key="record.log_id" class="hover:bg-muted/30 transition-colors">
                            <td class="p-3">
                                <UserIdentity :seed="record.license_user_id" :name="record.username" :id-text="record.license_user_id" id-prefix="ID:" />
                            </td>
                            <td class="p-3"><code class="text-sm font-mono">{{ record.card_code }}</code></td>
                            <td class="p-3 text-center">
                                <Badge variant="outline" class="text-[10px]">{{ getCardTypeLabel(record.card_type) }}</Badge>
                            </td>
                            <td class="p-3 text-center text-xs">
                                <p v-if="record.time_value" class="text-blue-500">+{{ record.time_value }} 分钟</p>
                                <p v-if="record.points_value" class="text-purple-500">+{{ record.points_value }} 点数</p>
                            </td>
                            <td class="p-3 text-center">
                                <Badge variant="secondary" class="text-[10px]">{{ getActivationSourceLabel(record.source) }}</Badge>
                            </td>
                            <td class="p-3 text-center text-xs text-muted-foreground">{{ formatDateTime(record.created_at) }}</td>
                            <td class="p-3 text-right">
                                <TooltipButton label="查看详情" variant="ghost" size="icon" class="h-7 w-7" @click="viewDetail(record)">
                                    <Eye class="w-4 h-4" />
                                </TooltipButton>
                            </td>
                        </tr>
                    </tbody>
                </table>
                </div>
            </CardContent>
        </Card>
    </div>
    </div>

    <Dialog :open="detailDialogOpen" @update:open="v => detailDialogOpen = v">
        <DialogContent class="max-w-[620px] sm:max-w-[760px] sm:gap-3 sm:px-7 sm:py-4" v-if="viewingRecord">
            <DialogHeader class="sm:border-b sm:pb-3">
                <DialogTitle class="flex items-center">
                    <CreditCard class="w-5 h-5 mr-2 text-primary" /> 激活详情
                </DialogTitle>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 sm:hidden">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-4">
                    <div class="rounded-lg border border-border/50 bg-background/70 p-3">
                        <code class="font-mono font-bold">{{ viewingRecord.card_code }}</code>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        卡密信息
                    </span>
                </div>

                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-4">
                    <div class="grid gap-3 text-sm sm:grid-cols-2 sm:gap-x-8 sm:gap-y-3">
                        <UserIdentity :seed="viewingRecord.license_user_id" :name="viewingRecord.username" :id-text="viewingRecord.license_user_id" id-prefix="ID:" />
                        <div class="flex items-center space-x-2"><CreditCard class="w-4 h-4 text-muted-foreground" /><span>{{ getCardTypeLabel(viewingRecord.card_type) }}</span></div>
                        <div class="flex items-center space-x-2"><MapPin class="w-4 h-4 text-muted-foreground" /><IPLocationText :ip="viewingRecord.ip" :location="viewingRecord.location" :carrier="viewingRecord.carrier" /></div>
                        <div class="flex items-center space-x-2"><Clock class="w-4 h-4 text-muted-foreground" /><span>{{ formatDateTime(viewingRecord.created_at) }}</span></div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 sm:hidden dark:text-cyan-400">
                        激活记录
                    </span>
                </div>

                <div class="relative rounded-lg border border-blue-500/20 bg-blue-500/10 px-3 py-3 text-sm sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-4">
                    <div class="space-y-1 pr-24 sm:pr-0">
                        <p v-if="viewingRecord.time_value">时长: +{{ viewingRecord.time_value }} 分钟 ({{ viewingRecord.before_time }} → {{ viewingRecord.after_time }})</p>
                        <p v-if="viewingRecord.points_value">点数: +{{ viewingRecord.points_value }} ({{ viewingRecord.before_points }} → {{ viewingRecord.after_points }})</p>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-blue-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-blue-600 sm:hidden dark:text-blue-400">
                        权益变化
                    </span>
                </div>
            </div>
            <div data-testid="activation-log-detail-desktop" class="hidden text-sm sm:block">
                <div class="divide-y divide-border/60">
                    <div class="flex min-w-0 items-baseline justify-between gap-4 px-0 py-2"><span class="shrink-0 text-xs text-muted-foreground">卡密码</span><code class="min-w-0 truncate text-right font-mono font-semibold">{{ viewingRecord.card_code }}</code></div>
                    <div class="grid gap-x-8 gap-y-2 py-2 sm:grid-cols-2">
                        <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">卡密类型</span><span class="min-w-0 truncate text-right">{{ getCardTypeLabel(viewingRecord.card_type) }}</span></div>
                        <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">激活时间</span><span class="min-w-0 truncate text-right tabular-nums">{{ formatDateTime(viewingRecord.created_at) }}</span></div>
                        <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">激活用户</span><UserIdentity :seed="viewingRecord.license_user_id" :name="viewingRecord.username" :id-text="viewingRecord.license_user_id" id-prefix="ID:" class="min-w-0" /></div>
                        <div class="flex min-w-0 items-baseline justify-between gap-3"><span class="shrink-0 text-xs text-muted-foreground">激活 IP</span><IPLocationText :ip="viewingRecord.ip" :location="viewingRecord.location" :carrier="viewingRecord.carrier" class="min-w-0 text-right" /></div>
                    </div>
                    <div class="grid gap-x-8 gap-y-2 py-2 sm:grid-cols-2">
                        <div v-if="viewingRecord.time_value" data-testid="activation-log-detail-time-change" class="flex min-w-0 items-baseline justify-between gap-3 sm:col-span-2"><span class="shrink-0 text-xs text-muted-foreground">时长变化</span><span class="min-w-0 truncate text-right tabular-nums">+{{ viewingRecord.time_value }} 分钟 ({{ viewingRecord.before_time }} -> {{ viewingRecord.after_time }})</span></div>
                        <div v-if="viewingRecord.points_value" data-testid="activation-log-detail-points-change" class="flex min-w-0 items-baseline justify-between gap-4 sm:col-span-2"><span class="shrink-0 text-xs text-muted-foreground">点数变化</span><span class="min-w-0 truncate text-right tabular-nums">+{{ viewingRecord.points_value }} ({{ viewingRecord.before_points }} -> {{ viewingRecord.after_points }})</span></div>
                    </div>
                </div>
            </div>
            <DialogFooter class="sm:border-t sm:pt-3"><Button variant="outline" @click="detailDialogOpen = false">关闭</Button></DialogFooter>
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
