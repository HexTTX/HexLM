/******************************************************************************
 *  File: frontend/src/views/cloud/CloudFunctions.vue
 *  Description: Vue component CloudFunctions for CloudFunctions, with script setup and template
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
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import { Label } from '@/components/ui/label';
import { Input } from '@/components/ui/input';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import {
    Code2, Plus, Trash2, Play, Square,
    Terminal, FileCode, CheckCircle,
    Lightbulb, HelpCircle, ChevronDown, ChevronLeft, ChevronRight, MoreHorizontal, TriangleAlert,
    Settings, RefreshCw
} from 'lucide-vue-next';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { useAppStore } from '@/stores/app';
import { useListViewport } from '@/composables/useListViewport';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { formatDateTime } from '@/utils/formatters';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import HoverTooltip from '@/components/HoverTooltip.vue';
import type { Component } from 'vue';

const toast = useToast();
const appStore = useAppStore();
const { isDesktopListViewport } = useListViewport();
const { isCompactDesktopViewport, isWideDesktopViewport, isDesktopPortraitViewport } = useAdminViewport();
const cloudFunctionsScrollbarAlignment = useScrollbarContentAlignment();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const CLOUD_FUNCTION_MAX_CODE_BYTES = 64 * 1024;
const CLOUD_FUNCTION_MAX_TIMEOUT_SECONDS = 30;

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.cloud_enabled,
    configTab: 'trial'
});

interface CloudFunction {
    id: string;
    name: string;
    description: string;
    runtime: RuntimeType;
    trigger: 'manual';
    status: 'active' | 'inactive';
    code: string;
    timeout: number;
    stats: {
        total_calls: number;
        avg_duration: number;
    };
    last_run: string | null;
    created_at: string;
}

type RuntimeType = 'javascript' | 'unsupported';
type TriggerType = 'manual';
type StatusType = 'active' | 'inactive';
type StatusFilter = 'all' | StatusType;

interface CloudFunctionParams {
    page: number;
    page_size: number;
    app_id?: string;
    status?: StatusType;
}

interface RawCloudFunction {
    id?: string | number;
    name?: string;
    description?: string;
    runtime?: string;
    trigger_type?: string;
    status?: StatusType;
    code?: string;
    timeout?: number;
    invoke_count?: number;
    avg_duration?: number;
    last_invoked_at?: string | null;
    created_at?: string;
}

interface CloudFunctionsResponse {
    total?: number;
    items?: RawCloudFunction[];
}

interface CloudFunctionTriggerReconciliationCase {
    cloud_function_id?: string;
    original_trigger_type?: string;
    original_trigger_config?: string;
    reason?: string;
    status?: string;
}

interface CloudFunctionTriggerReconciliationResponse {
    items?: CloudFunctionTriggerReconciliationCase[];
}

interface CloudFunctionRunResponse {
    success?: boolean;
    error?: string;
}

// 数据状态
const functions = ref<CloudFunction[]>([]);
const reconciliationCases = ref<Array<{
    cloud_function_id: string;
    original_trigger_type: string;
    original_trigger_config: string;
    reason: string;
}>>([]);
const reconciliationLoadError = ref('');
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
const searchQuery = ref('');
const statusOptions: Array<{ value: StatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'active', label: '运行中' },
    { value: 'inactive', label: '已停用' },
];
const statusFilter = ref<StatusFilter>('all');
const expandedMobileFunctionId = ref<string | null>(null);
const expandedDesktopFunctionId = ref<string | null>(null);
const cloudFunctionsDesktopGridContainerRef = ref<HTMLElement | null>(null);
const cloudFunctionsDesktopGridStyle = ref<Record<string, string>>({});
let cloudFunctionsDesktopGridObserver: ResizeObserver | null = null;
let cloudFunctionsDesktopGridObservedTargets: HTMLElement[] = [];
let cloudFunctionsDesktopGridFrame: number | null = null;

const toggleMobileFunction = (functionId: string) => {
    expandedMobileFunctionId.value = expandedMobileFunctionId.value === functionId ? null : functionId;
};

const isMobileFunctionExpanded = (functionId: string) => expandedMobileFunctionId.value === functionId;

const toggleDesktopFunction = (functionId: string) => {
    expandedDesktopFunctionId.value = expandedDesktopFunctionId.value === functionId ? null : functionId;
};

const normalizeCloudFunction = (func: RawCloudFunction): CloudFunction => ({
    id: String(func.id ?? ''),
    name: func.name || '',
    description: func.description || '',
    runtime: func.runtime === 'javascript' || func.runtime === 'js' ? 'javascript' : 'unsupported',
    trigger: 'manual',
    status: func.status === 'active' ? 'active' : 'inactive',
    code: func.code || '',
    timeout: func.timeout || 30,
    stats: {
        total_calls: func.invoke_count ?? 0,
        avg_duration: func.avg_duration ?? 0,
    },
    last_run: func.last_invoked_at || null,
    created_at: func.created_at || ''
});

const mapCloudFunctionReconciliationCases = (items: CloudFunctionTriggerReconciliationCase[] = []) => items
    .filter(item => item.status === 'pending' && item.cloud_function_id)
    .map(item => ({
        cloud_function_id: item.cloud_function_id!,
        original_trigger_type: item.original_trigger_type || '（空）',
        original_trigger_config: item.original_trigger_config || '',
        reason: item.reason || 'legacy_trigger'
    }));

const buildCloudFunctionParams = (page: number, appId: string): CloudFunctionParams => {
    const params: CloudFunctionParams = { page, page_size: 100, app_id: appId };
    if (statusFilter.value !== 'all') params.status = statusFilter.value;
    return params;
};

const loadFunctionReconciliationCases = async (appId: string, isCurrent: () => boolean) => {
    try {
        const response = await api.get<CloudFunctionTriggerReconciliationResponse>('cloud/functions/reconciliation-cases', {
            params: { app_id: appId }
        });
        if (!isCurrent()) return false;
        reconciliationCases.value = mapCloudFunctionReconciliationCases(response.data.items);
        reconciliationLoadError.value = '';
    } catch (err: unknown) {
        if (!isCurrent()) return false;
        reconciliationCases.value = [];
        reconciliationLoadError.value = getErrorMessage(err, '加载云函数待对账项失败');
    }
    return true;
};

const fetchCloudFunctionPages = async (appId: string, isCurrent: () => boolean): Promise<CloudFunction[] | null> => {
    const loadedFunctions: CloudFunction[] = [];
    let page = 1;
    let total = 0;
    let fetched = 0;

    do {
        const params = buildCloudFunctionParams(page, appId);
        const response = await api.get<CloudFunctionsResponse>('cloud/functions', { params });
        if (!isCurrent()) return null;
        const items = response.data.items || [];
        total = response.data.total ?? items.length;
        fetched += items.length;
        if (items.length === 0 && fetched < total) {
            throw new Error('cloud function page returned no items');
        }
        loadedFunctions.push(...items.map(normalizeCloudFunction));
        page += 1;
    } while (fetched < total && fetched > 0);

    return loadedFunctions;
};

// 加载函数列表
const loadFunctions = async (refresh = false) => {
    const request = latestAppRequest.start();
    if (!request.appId) {
        functions.value = [];
        reconciliationCases.value = [];
        reconciliationLoadError.value = '';
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (!await loadFunctionReconciliationCases(request.appId, request.isCurrent)) return false;

    const hadCachedItems = functions.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        functions.value = [];
    }
    loadError.value = '';
    try {
        const loadedFunctions = await fetchCloudFunctionPages(request.appId, request.isCurrent);
        if (!request.isCurrent() || !loadedFunctions) return false;
        functions.value = loadedFunctions;
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '加载云函数失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
};

const refreshFunctions = async () => {
    const loaded = await loadFunctions(true);
    if (loaded) {
        toast.success('云函数已刷新');
    }
};

const runtimeConfig: Record<RuntimeType, { label: string; color: string; bg: string }> = {
    javascript: { label: 'JavaScript', color: 'text-yellow-600', bg: 'bg-yellow-500/10' },
    unsupported: { label: '暂不支持', color: 'text-muted-foreground', bg: 'bg-muted' }
};

const triggerConfig: Record<TriggerType, { label: string; icon: Component }> = {
    manual: { label: '手动运行', icon: Play }
};

const statusConfig: Record<StatusType, { label: string; color: string; bg: string; icon: Component }> = {
    active: { label: '运行中', color: 'text-green-500', bg: 'bg-green-500/10', icon: CheckCircle },
    inactive: { label: '已停用', color: 'text-muted-foreground', bg: 'bg-muted', icon: Square }
};

const filteredFunctions = computed(() => {
    const keyword = searchQuery.value.trim().toLowerCase();

    return functions.value.filter((func) => {
        const matchesStatus = statusFilter.value === 'all' || func.status === statusFilter.value;
        if (!matchesStatus) {
            return false;
        }

        if (!keyword) {
            return true;
        }

        return [
            func.name,
            func.description,
            runtimeConfig[func.runtime]?.label || '',
            triggerConfig[func.trigger]?.label || '',
        ].some(field => field.toLowerCase().includes(keyword));
    });
});

const syncCloudFunctionsDesktopGrid = () => {
    if (typeof window === 'undefined' || (!isCompactDesktopViewport.value && !isWideDesktopViewport.value) || !cloudFunctionsDesktopGridContainerRef.value) {
        cloudFunctionsDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) {
        return;
    }

    // Grid rows live inside the scroll container padding. Use their containing
    // grid as the width boundary so the final action column cannot overflow it.
    const listRect = cloudFunctionsDesktopGridContainerRef.value.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    const controlsShareARow = Math.abs(searchRect.top - filterRect.top) < 5;
    if (!controlsShareARow || listRect.width === 0) {
        return;
    }

    const toolbarMidpoint = (searchRect.right + filterRect.left) / 2 - listRect.left;
    const compactRuntimeWidth = 88;
    const compactTriggerWidth = 100;
    const compactCallsWidth = 84;
    const compactDurationWidth = 88;
    const compactStatusWidth = 88;
    const compactInformationWidth = 180;

    if (isCompactDesktopViewport.value) {
        const runtimeWidth = 80;
        const triggerWidth = 96;
        const callsWidth = 70;
        const durationWidth = 76;
        const statusWidth = 72;
        const informationWidth = toolbarMidpoint - runtimeWidth - triggerWidth - callsWidth - durationWidth;
        const actionsWidth = listRect.width - toolbarMidpoint - statusWidth;
        if (informationWidth < 200 || actionsWidth < 120) {
            cloudFunctionsDesktopGridStyle.value = {};
            return;
        }

        cloudFunctionsDesktopGridStyle.value = {
            gridTemplateColumns: `${informationWidth}px ${runtimeWidth}px ${triggerWidth}px ${callsWidth}px ${durationWidth}px ${statusWidth}px ${actionsWidth}px`
        };
        return;
    }

    const actionDivider = toolbarMidpoint;
    const compactColumnsWidth = compactInformationWidth + compactStatusWidth + compactRuntimeWidth + compactTriggerWidth + compactCallsWidth + compactDurationWidth;
    const remainingInformationWidth = actionDivider - compactColumnsWidth;
    const actionsWidth = listRect.width - actionDivider;
    if (remainingInformationWidth < -20 || actionsWidth < 120) {
        return;
    }

    // Keep the status badge compact while distributing spare room across the
    // informational columns, so its divider remains close to the badge.
    const distributableWidth = Math.max(remainingInformationWidth, 0);
    const informationWidth = remainingInformationWidth < 0
        ? compactInformationWidth + remainingInformationWidth
        : compactInformationWidth + distributableWidth * 0.43;
    const runtimeWidth = compactRuntimeWidth + distributableWidth * 0.14;
    const triggerWidth = compactTriggerWidth + distributableWidth * 0.16;
    const callsWidth = compactCallsWidth + distributableWidth * 0.135;
    const durationWidth = compactDurationWidth + distributableWidth * 0.135;
    const statusWidth = compactStatusWidth;

    cloudFunctionsDesktopGridStyle.value = {
        gridTemplateColumns: `${informationWidth}px ${runtimeWidth}px ${triggerWidth}px ${callsWidth}px ${durationWidth}px ${statusWidth}px ${actionsWidth}px`
    };
};

const scheduleCloudFunctionsDesktopGridSync = () => {
    if (typeof window === 'undefined' || cloudFunctionsDesktopGridFrame !== null) {
        return;
    }

    cloudFunctionsDesktopGridFrame = window.requestAnimationFrame(() => {
        cloudFunctionsDesktopGridFrame = null;
        syncCloudFunctionsDesktopGrid();
    });
};

const observeCloudFunctionsDesktopGrid = () => {
    if (typeof window === 'undefined' || (!isCompactDesktopViewport.value && !isWideDesktopViewport.value) || typeof ResizeObserver === 'undefined' || !cloudFunctionsDesktopGridContainerRef.value) {
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) {
        return;
    }

    const targets = [cloudFunctionsDesktopGridContainerRef.value, searchField, filters];
    if (cloudFunctionsDesktopGridObserver && targets.every(target => cloudFunctionsDesktopGridObservedTargets.includes(target))) {
        return;
    }

    cloudFunctionsDesktopGridObserver?.disconnect();
    cloudFunctionsDesktopGridObservedTargets = targets;
    cloudFunctionsDesktopGridObserver = new ResizeObserver(() => {
        syncCloudFunctionsDesktopGrid();
        scheduleCloudFunctionsDesktopGridSync();
    });
    targets.forEach(target => cloudFunctionsDesktopGridObserver?.observe(target));
};

const syncAndObserveCloudFunctionsDesktopGrid = () => {
    observeCloudFunctionsDesktopGrid();
    syncCloudFunctionsDesktopGrid();
    scheduleCloudFunctionsDesktopGridSync();
};

// 编辑弹窗
const editDialogOpen = ref(false);
const codeDialogOpen = ref(false);
const isNewFunction = ref(false);
const editingFunction = ref<Partial<CloudFunction>>({});

const openEditDialog = (func?: CloudFunction) => {
    if (func) {
        editingFunction.value = { ...func };
        isNewFunction.value = false;
    } else {
        editingFunction.value = {
            name: '',
            description: '',
            runtime: 'javascript',
            trigger: 'manual',
            status: 'inactive',
            code: 'function main(params) {\n  return {\n    success: true,\n    params,\n  };\n}',
            timeout: 30,
        };
        isNewFunction.value = true;
    }
    editDialogOpen.value = true;
};

const openCodeEditor = (func: CloudFunction) => {
    editingFunction.value = { ...func };
    codeDialogOpen.value = true;
};

const textByteLength = (value: string) => new TextEncoder().encode(value).length;

const validateFunctionLimits = () => {
    const timeout = editingFunction.value.timeout || 30;
    if (timeout > CLOUD_FUNCTION_MAX_TIMEOUT_SECONDS) {
        toast.warning(`超时时间不能超过 ${CLOUD_FUNCTION_MAX_TIMEOUT_SECONDS} 秒`);
        return false;
    }
    const code = editingFunction.value.code || '';
    if (textByteLength(code) > CLOUD_FUNCTION_MAX_CODE_BYTES) {
        toast.warning(`代码体积不能超过 ${CLOUD_FUNCTION_MAX_CODE_BYTES} bytes`);
        return false;
    }
    return true;
};

const saveFunction = async () => {
    if (!editingFunction.value.name) {
        toast.warning('请输入函数名称');
        return;
    }
    if (!validateFunctionLimits()) {
        return;
    }
    try {
        if (isNewFunction.value) {
            await api.post('cloud/functions', {
                app_id: appStore.currentAppId,
                name: editingFunction.value.name,
                description: editingFunction.value.description,
                runtime: 'javascript',
                trigger_type: 'manual',
                code: editingFunction.value.code,
                timeout: editingFunction.value.timeout || 30,
                status: editingFunction.value.status || 'inactive',
            });
            toast.success('函数已创建');
        } else {
            await api.put(`/cloud/functions/${editingFunction.value.id}`, {
                name: editingFunction.value.name,
                description: editingFunction.value.description,
                runtime: 'javascript',
                trigger_type: 'manual',
                code: editingFunction.value.code,
                timeout: editingFunction.value.timeout || 30,
                status: editingFunction.value.status || 'inactive',
            });
            toast.success('函数已更新');
        }
        editDialogOpen.value = false;
        loadFunctions();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败'));
    }
};

const saveCode = async () => {
    if (!validateFunctionLimits()) {
        return;
    }
    try {
        await api.put(`/cloud/functions/${editingFunction.value.id}`, { code: editingFunction.value.code });
        toast.success('代码已保存');
        codeDialogOpen.value = false;
        loadFunctions();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败'));
    }
};

const toggleStatus = async (func: CloudFunction) => {
    try {
        const newStatus = func.status === 'active' ? 'inactive' : 'active';
        await api.put(`/cloud/functions/${func.id}/status`, { status: newStatus });
        newStatus === 'active' ? toast.enabled('函数已启用') : toast.disabled('函数已停用');
        loadFunctions();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败'));
    }
};

const runFunction = async (func: CloudFunction) => {
    if (func.status !== 'active') {
        toast.warning('请先启用函数');
        return;
    }
    toast.processing(`正在执行 ${func.name}...`);
    try {
        const res = await api.post<CloudFunctionRunResponse>(`/cloud/functions/${func.id}/run`);
        if (res.data?.success === false) {
            toast.error(res.data.error || '执行失败');
            return;
        }
        toast.success('执行完成');
        loadFunctions();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '执行失败'));
    }
};

const deleteFunction = async (func: CloudFunction) => {
    try {
        await api.delete(`/cloud/functions/${func.id}`);
        toast.deleted('函数已删除');
        loadFunctions();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败'));
    }
};

const formatDuration = (ms: number) => {
    if (ms < 1000) return `${ms}ms`;
    return `${(ms / 1000).toFixed(1)}s`;
};

const formatCalls = (n: number) => {
    if (n >= 1000000) return `${(n / 1000000).toFixed(1)}M`;
    if (n >= 1000) return `${(n / 1000).toFixed(1)}K`;
    return n.toString();
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '云函数说明',
        content: [
            '【运行时】\n• JavaScript: Node.js环境\n• 其他运行时暂未开放',
            '【触发方式】\n• 手动运行: 仅由管理员通过运行命令执行',
            '【资源配置】\n• 超时时间: 函数最长执行时间\n• 内存配置: 函数可用内存大小，影响计费',
            '【监控指标】\n• 调用次数: 函数被调用的总次数\n• 平均耗时: 函数执行的平均时间\n• 错误率: 执行失败的比例'
        ],
        paged: true,
        currentIndex: 0
    };
};

// 监听
watch(() => appStore.currentAppId, () => {
    checkModuleStatus();
    loadFunctions();
});
watch(functions, () => {
    void nextTick(syncAndObserveCloudFunctionsDesktopGrid);
}, { flush: 'post' });
watch([moduleLoading, moduleDisabled], ([isLoading, isDisabled]) => {
    if (!isLoading && !isDisabled) {
        void nextTick(syncAndObserveCloudFunctionsDesktopGrid);
    }
});
onMounted(() => {
    checkModuleStatus();
    loadFunctions();
    window.addEventListener('resize', syncAndObserveCloudFunctionsDesktopGrid);
    void nextTick(syncAndObserveCloudFunctionsDesktopGrid);
});
onUnmounted(() => {
    window.removeEventListener('resize', syncAndObserveCloudFunctionsDesktopGrid);
    cloudFunctionsDesktopGridObserver?.disconnect();
    cloudFunctionsDesktopGridObserver = null;
    cloudFunctionsDesktopGridObservedTargets = [];
    if (cloudFunctionsDesktopGridFrame !== null) {
        window.cancelAnimationFrame(cloudFunctionsDesktopGridFrame);
        cloudFunctionsDesktopGridFrame = null;
    }
});
</script>

<template>
    <ModuleDisabledState
        v-if="moduleLoading || moduleDisabled"
        :loading="moduleLoading"
        :disabled="moduleDisabled"
        title="云端业务已禁用"
        description="当前应用的云端业务未启用。如需使用云函数功能，请前往应用配置中开启「云端业务」选项。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
    <div v-else data-testid="cloud-functions-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <Teleport v-if="hasAppFilterActions" to="#app-filter-actions" defer>
            <TooltipButton
                v-if="appStore.currentAppId"
                data-testid="cloud-functions-mobile-create-button"
                label="创建"
                variant="default"
                size="icon"
                class="h-8 w-8 !flex-none sm:hidden"
                @click="openEditDialog()"
            >
                <Plus class="w-3.5 h-3.5" />
            </TooltipButton>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton
                label="云端函数说明"
                variant="ghost"
                size="icon"
                class="h-9 w-9 text-amber-400/70 hover:text-amber-400"
                @click="showHelp"
            >
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">云端函数说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="cloud-functions-header-refresh" label="刷新云端函数" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshFunctions">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || !appStore.currentAppId" @click="refreshFunctions">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <Teleport to="#page-header-actions" defer>
            <div class="flex items-center gap-2">
                <Button
                    v-if="appStore.currentAppId"
                    data-testid="cloud-functions-desktop-create-button"
                    size="sm"
                    class="hidden h-8 text-xs sm:inline-flex"
                    @click="openEditDialog()"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 创建
                </Button>
            </div>
        </Teleport>


        <!-- 搜索和筛选 -->
        <ListSearchToolbar
            v-model="searchQuery"
            search-id="function-search"
            search-label="搜索函数"
            search-placeholder="搜索函数名称..."
            :disabled="!appStore.currentAppId"
            filter-variant="tabs"
            mobile-inline-controls
        >
            <template #filters>
                <Label
                    id="cloud-functions-status-filter-label"
                    for="cloud-functions-status-filter"
                    class="sr-only"
                >
                    筛选函数状态
                </Label>
                <Select
                    id="cloud-functions-status-filter"
                    :model-value="statusFilter"
                    @update:model-value="value => statusFilter = value as StatusFilter"
                >
                    <SelectTrigger
                        id="cloud-functions-status-filter-trigger"
                        aria-labelledby="cloud-functions-status-filter-label"
                        data-testid="cloud-functions-status-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-label="筛选函数状态"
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
                    ariaLabel="筛选函数状态"
                    test-id="cloud-functions-status-filter-tabs"
                    option-test-id-prefix="cloud-functions-status-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => statusFilter = value as StatusFilter"
                />
            </template>
        </ListSearchToolbar>

        <div
            :ref="cloudFunctionsScrollbarAlignment.setScrollContainer"
            data-testid="cloud-functions-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
        <div :ref="cloudFunctionsScrollbarAlignment.setContentContainer" data-testid="cloud-functions-content" class="space-y-3 md:space-y-4">
        <section
            v-if="reconciliationCases.length > 0"
            data-testid="cloud-function-reconciliation-cases"
            class="border border-amber-500/40 bg-amber-500/5 p-3"
            aria-live="polite"
        >
            <div class="flex items-start gap-2">
                <TriangleAlert class="mt-0.5 h-4 w-4 shrink-0 text-amber-600" aria-hidden="true" />
                <div class="min-w-0">
                    <p class="text-sm font-medium">云函数待对账</p>
                    <p class="mt-1 text-xs text-muted-foreground">历史自动触发配置已停用，请确认原配置后再启用为手动运行。</p>
                </div>
            </div>
            <div
                v-for="reconciliationCase in reconciliationCases"
                :key="reconciliationCase.cloud_function_id"
                class="mt-3 border-t border-amber-500/30 pt-3"
            >
                <div class="flex min-w-0 items-center justify-between gap-3">
                    <code class="truncate text-xs font-medium">{{ reconciliationCase.cloud_function_id }}</code>
                    <Badge variant="outline" class="shrink-0 text-[10px]">已停用 · 待对账</Badge>
                </div>
                <p class="mt-1 text-xs text-muted-foreground">原触发方式：{{ reconciliationCase.original_trigger_type }}</p>
                <pre class="mt-2 max-h-24 overflow-auto whitespace-pre-wrap break-all rounded-md border border-amber-500/20 bg-background/60 p-2 text-[11px] text-muted-foreground">{{ reconciliationCase.original_trigger_config || '（无触发配置）' }}</pre>
            </div>
        </section>
        <div v-else-if="reconciliationLoadError" class="flex items-center justify-between gap-3 border border-amber-500/40 bg-amber-500/5 p-3 text-sm">
            <span class="text-muted-foreground">{{ reconciliationLoadError }}</span>
            <Button size="sm" variant="outline" @click="loadFunctions">重试</Button>
        </div>

        <ListLoadingState v-if="loading" />

        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="Code2" message="暂无云函数，请先创建应用" compact />

        <ListErrorState
            v-else-if="loadError && filteredFunctions.length === 0"
            title="云函数暂时不可用"
            :message="loadError"
            @retry="loadFunctions"
        />

        <!-- 函数列表 -->
        <div v-else-if="filteredFunctions.length > 0" class="space-y-4">
            <StaleDataAlert
                v-if="loadError"
                title="当前显示的是上次成功加载的云函数"
                :message="loadError"
                @retry="refreshFunctions"
            />

            <div v-if="!isDesktopListViewport" class="grid gap-4 sm:hidden">
            <Card v-for="func in filteredFunctions" :key="func.id"
                data-testid="cloud-function-card"
                :class="cn(
                    'app-content-panel overflow-hidden shadow-none border-muted transition-all duration-200 cursor-pointer group',
                    'hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 hover:scale-[1.01]',
                    func.status === 'inactive' && 'opacity-60'
                )"
                :aria-expanded="isMobileFunctionExpanded(func.id)"
                @click="toggleMobileFunction(func.id)"
            >
                <CardContent data-testid="cloud-function-card-content" class="min-w-0 overflow-hidden p-4">
                    <!-- 头部 -->
                    <div class="flex items-start justify-between mb-3">
                        <div class="flex min-w-0 items-center space-x-3 flex-1">
                            <div :class="cn('shrink-0 p-2 rounded-lg', runtimeConfig[func.runtime].bg)">
                                <FileCode :class="cn('w-5 h-5', runtimeConfig[func.runtime].color)" />
                            </div>
                            <div class="min-w-0">
                                <div class="flex min-w-0 items-center space-x-2">
                                    <h3 class="truncate font-bold font-mono">{{ func.name }}</h3>
                                    <Badge :class="cn('hidden h-4 text-[10px] sm:inline-flex', statusConfig[func.status].bg, statusConfig[func.status].color)">
                                        <component :is="statusConfig[func.status].icon" class="w-3 h-3 mr-1" />
                                        {{ statusConfig[func.status].label }}
                                    </Badge>
                                </div>
                                <p class="mt-0.5 truncate text-xs text-muted-foreground">{{ func.description }}</p>
                            </div>
                        </div>
                        <!-- 下拉菜单 -->
                        <div data-testid="cloud-function-card-actions" class="flex shrink-0 flex-col items-end gap-1" @click.stop>
                            <DropdownMenu>
                                <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8 opacity-100 transition-opacity sm:opacity-0 sm:group-hover:opacity-100">
                                    <MoreHorizontal class="w-4 h-4" />
                                </TooltipDropdownMenuTriggerButton>
                                <DropdownMenuContent align="end">
                                    <DropdownMenuItem @click="openCodeEditor(func)">
                                        <Terminal class="w-4 h-4 mr-2" /> 编辑代码
                                    </DropdownMenuItem>
                                    <DropdownMenuItem @click="openEditDialog(func)">
                                        <Settings class="w-4 h-4 mr-2" /> 配置
                                    </DropdownMenuItem>
                                    <DropdownMenuItem @click="toggleStatus(func)">
                                        <component :is="func.status === 'active' ? Square : Play" class="w-4 h-4 mr-2" />
                                        {{ func.status === 'active' ? '停用' : '启用' }}
                                    </DropdownMenuItem>
                                    <DropdownMenuItem @click="deleteFunction(func)" class="text-destructive">
                                        <Trash2 class="w-4 h-4 mr-2" /> 删除
                                    </DropdownMenuItem>
                                </DropdownMenuContent>
                            </DropdownMenu>
                        </div>
                    </div>

                    <div data-testid="cloud-function-mobile-summary" class="space-y-2 sm:hidden">
                        <div data-testid="cloud-function-mobile-runtime-trigger" class="flex min-w-0 items-center justify-between gap-2">
                            <Badge :class="cn('min-w-0 truncate text-[10px]', runtimeConfig[func.runtime].bg, runtimeConfig[func.runtime].color)">
                                {{ runtimeConfig[func.runtime].label }}
                            </Badge>
                            <Badge data-testid="cloud-function-mobile-status" :class="cn('h-5 shrink-0 whitespace-nowrap text-[10px] sm:hidden', statusConfig[func.status].bg, statusConfig[func.status].color)">
                                <component :is="statusConfig[func.status].icon" class="mr-1 h-3 w-3" />
                                {{ statusConfig[func.status].label }}
                            </Badge>
                            <Badge variant="outline" class="shrink-0 text-[10px]">
                                <component :is="triggerConfig[func.trigger].icon" class="w-3 h-3 mr-1" />
                                {{ triggerConfig[func.trigger].label }}
                            </Badge>
                        </div>
                        <div class="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] gap-2 rounded-md border border-border/50 bg-background/70 p-2.5 text-xs">
                            <div data-testid="cloud-function-mobile-stat-total" class="flex min-w-0 items-center justify-between gap-2">
                                <span class="truncate text-muted-foreground">总调用</span>
                                <p class="shrink-0 text-sm font-bold">{{ formatCalls(func.stats.total_calls) }}</p>
                            </div>
                            <div data-testid="cloud-function-mobile-stat-duration" class="flex min-w-0 items-center justify-between gap-2">
                                <span class="truncate text-muted-foreground">平均耗时</span>
                                <p class="shrink-0 text-sm font-bold">{{ formatDuration(func.stats.avg_duration) }}</p>
                            </div>
                        </div>
                    </div>

                    <!-- 桌面标签与统计保持原有密度。 -->
                    <div class="hidden items-center space-x-2 mb-3 sm:flex">
                        <Badge :class="cn('text-[10px]', runtimeConfig[func.runtime].bg, runtimeConfig[func.runtime].color)">
                            {{ runtimeConfig[func.runtime].label }}
                        </Badge>
                        <Badge variant="outline" class="text-[10px]">
                            <component :is="triggerConfig[func.trigger].icon" class="w-3 h-3 mr-1" />
                            {{ triggerConfig[func.trigger].label }}
                        </Badge>
                        <span class="text-[10px] text-muted-foreground">{{ func.timeout }}s 超时</span>
                    </div>

                    <div data-testid="cloud-function-desktop-stats" class="hidden mb-3 grid-cols-2 lg:grid-cols-4 gap-2 rounded-lg border border-border/50 bg-background/70 p-3 sm:grid">
                        <div class="text-center">
                            <p class="text-sm font-bold">{{ formatCalls(func.stats.total_calls) }}</p>
                            <p class="text-[10px] text-muted-foreground">总调用</p>
                        </div>
                        <div class="text-center">
                            <p class="text-sm font-bold">{{ formatDuration(func.stats.avg_duration) }}</p>
                            <p class="text-[10px] text-muted-foreground">平均耗时</p>
                        </div>
                        <div class="text-center">
                            <p class="text-sm font-bold">手动</p>
                            <p class="text-[10px] text-muted-foreground">触发模式</p>
                        </div>
                        <div class="text-center">
                            <p class="text-sm font-bold">{{ func.last_run ? formatDateTime(func.last_run) : '-' }}</p>
                            <p class="text-[10px] text-muted-foreground">最后执行</p>
                        </div>
                    </div>

                    <div
                        v-if="isMobileFunctionExpanded(func.id)"
                        data-testid="cloud-function-mobile-details"
                        class="mt-3 grid grid-cols-2 gap-x-3 gap-y-2 rounded-md bg-background/35 px-2.5 py-2 text-xs text-muted-foreground sm:hidden"
                    >
                        <span class="min-w-0 truncate">超时 {{ func.timeout }}s</span>
                        <span class="min-w-0 truncate text-right">手动运行</span>
                        <span class="min-w-0 truncate">最后执行 {{ func.last_run ? formatDateTime(func.last_run) : '-' }}</span>
                        <span class="min-w-0 truncate text-right">创建于 {{ formatDateTime(func.created_at) }}</span>
                    </div>

                    <!-- 操作 -->
                    <div class="mt-3 flex items-center justify-between" @click.stop>
                        <span class="hidden text-[10px] text-muted-foreground sm:inline">创建于 {{ formatDateTime(func.created_at) }}</span>
                        <span class="text-[10px] text-muted-foreground sm:hidden">{{ isMobileFunctionExpanded(func.id) ? '收起详情' : '查看详情' }}</span>
                        <Button data-testid="cloud-function-run-button" size="sm" variant="outline" class="h-7 text-xs" @click="runFunction(func)" :disabled="func.status !== 'active'">
                            <Play class="w-3 h-3 mr-1" /> 执行
                        </Button>
                    </div>
                </CardContent>
            </Card>
            </div>

            <Card v-if="isDesktopListViewport" class="app-content-panel hidden shadow-none border-muted sm:block">
                <CardContent class="p-0">
                    <div ref="cloudFunctionsDesktopGridContainerRef" data-testid="cloud-functions-desktop-grid-container" class="divide-y">
                        <div
                            v-for="func in filteredFunctions"
                            :key="func.id"
                            data-testid="cloud-function-desktop-row"
                            :style="cloudFunctionsDesktopGridStyle"
                            :aria-expanded="expandedDesktopFunctionId === func.id"
                            :class="cn(
                                'group hidden cursor-pointer items-center transition-colors hover:bg-muted/30 sm:grid sm:grid-cols-[minmax(200px,1.6fr)_80px_96px_70px_76px_72px_120px] sm:py-0',
                                func.status === 'inactive' && 'opacity-60'
                            )"
                            @click="toggleDesktopFunction(func.id)"
                        >
                            <div class="min-w-0 px-3 py-2">
                                <p class="truncate font-mono text-sm font-semibold text-foreground">{{ func.name }}</p>
                                <p class="mt-0.5 truncate text-[10px] text-muted-foreground">{{ func.description || '未填写函数说明' }}</p>
                            </div>
                            <div class="flex min-w-0 items-center justify-center border-l border-border/60 py-2">
                                <Badge :class="cn('h-5 shrink-0 text-[10px]', runtimeConfig[func.runtime].bg, runtimeConfig[func.runtime].color)">
                                    {{ runtimeConfig[func.runtime].label }}
                                </Badge>
                            </div>
                            <div class="flex min-w-0 items-center justify-center gap-1 border-l border-border/60 px-2 py-2 text-xs text-muted-foreground">
                                <component :is="triggerConfig[func.trigger].icon" class="h-3.5 w-3.5 shrink-0" />
                                <span class="truncate">{{ triggerConfig[func.trigger].label }}</span>
                            </div>
                            <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center">
                                <p class="truncate text-sm font-semibold text-foreground">{{ formatCalls(func.stats.total_calls) }}</p>
                                <p class="text-[10px] text-muted-foreground">调用</p>
                            </div>
                            <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center">
                                <p class="truncate text-sm font-semibold text-foreground">{{ formatDuration(func.stats.avg_duration) }}</p>
                                <p class="text-[10px] text-muted-foreground">平均耗时</p>
                            </div>
                            <div data-testid="cloud-function-desktop-status" class="flex min-w-0 items-center justify-center border-l border-border/60 py-2">
                                <Badge :class="cn('h-5 shrink-0 text-[10px]', statusConfig[func.status].bg, statusConfig[func.status].color)">
                                    {{ statusConfig[func.status].label }}
                                </Badge>
                            </div>
                            <div data-testid="cloud-function-desktop-actions" class="flex min-w-[120px] items-center justify-end gap-1 border-l border-border px-2 py-2" @click.stop>
                                <TooltipButton label="执行函数" variant="ghost" size="icon" class="h-8 w-8 shrink-0" :disabled="func.status !== 'active'" @click="runFunction(func)">
                                    <Play class="h-3.5 w-3.5" />
                                </TooltipButton>
                                <DropdownMenu>
                                    <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8 shrink-0 text-muted-foreground hover:text-foreground">
                                        <MoreHorizontal class="w-4 h-4" />
                                    </TooltipDropdownMenuTriggerButton>
                                    <DropdownMenuContent align="end">
                                        <DropdownMenuItem @click="openCodeEditor(func)">
                                            <Terminal class="w-4 h-4 mr-2" /> 编辑
                                        </DropdownMenuItem>
                                        <DropdownMenuItem @click="openEditDialog(func)">
                                            <Settings class="w-4 h-4 mr-2" /> 配置
                                        </DropdownMenuItem>
                                        <DropdownMenuItem @click="toggleStatus(func)">
                                            <component :is="func.status === 'active' ? Square : Play" class="w-4 h-4 mr-2" />
                                            {{ func.status === 'active' ? '停用' : '启用' }}
                                        </DropdownMenuItem>
                                        <DropdownMenuItem @click="deleteFunction(func)" class="text-destructive">
                                            <Trash2 class="w-4 h-4 mr-2" /> 删除
                                        </DropdownMenuItem>
                                    </DropdownMenuContent>
                                </DropdownMenu>
                                <TooltipButton :label="expandedDesktopFunctionId === func.id ? '收起详情' : '展开详情'" variant="ghost" size="icon" class="h-8 w-8 shrink-0" @click="toggleDesktopFunction(func.id)">
                                    <ChevronDown :class="cn('h-4 w-4 transition-transform', expandedDesktopFunctionId === func.id && 'rotate-180')" />
                                </TooltipButton>
                            </div>
                            <div
                                v-if="expandedDesktopFunctionId === func.id"
                                data-testid="cloud-function-desktop-details"
                                :style="cloudFunctionsDesktopGridStyle"
                                :class="cn(
                                    'col-span-full grid border-t border-border/60 bg-muted/10 py-2 text-xs text-muted-foreground',
                                    isDesktopPortraitViewport && 'sm:grid-cols-[minmax(200px,1.6fr)_80px_96px_70px_76px_72px_120px]'
                                )"
                            >
                                <HoverTooltip :content="func.id">
                                    <p class="min-w-0 truncate px-3"><span class="mr-1 text-muted-foreground/70">函数 ID</span>{{ func.id }}</p>
                                </HoverTooltip>
                                <HoverTooltip :content="formatDateTime(func.created_at)">
                                    <p class="min-w-0 truncate px-2 text-center text-[10px]"><span class="mr-1 text-muted-foreground/70">创建时间</span>{{ formatDateTime(func.created_at) }}</p>
                                </HoverTooltip>
                                <div aria-hidden="true" />
                                <p class="min-w-0 truncate px-2 text-center text-[10px]"><span class="mr-1 text-muted-foreground/70">最后执行</span>{{ func.last_run ? formatDateTime(func.last_run) : '-' }}</p>
                                <div aria-hidden="true" />
                                <p class="min-w-0 truncate px-3 text-center"><span class="mr-1 text-muted-foreground/70">超时</span>{{ func.timeout }}s</p>
                                <div aria-hidden="true" />
                            </div>
                        </div>
                    </div>
                </CardContent>
            </Card>
        </div>

        <!-- 空状态 -->
        <ListEmptyState v-else :icon="Code2" message="暂无云函数" compact />
        </div>
    </div>

    <!-- 配置弹窗 -->
    <Dialog :open="editDialogOpen" @update:open="v => editDialogOpen = v">
        <DialogContent class="max-w-[620px] sm:max-w-[580px] sm:gap-3">
            <DialogHeader class="max-sm:-mb-1 sm:space-y-1">
                <DialogTitle class="flex items-center text-base font-semibold">
                    <Code2 class="mr-2 h-4 w-4 text-primary" />
                    {{ isNewFunction ? '创建函数' : '函数配置' }}
                </DialogTitle>
                <DialogDescription data-testid="cloud-function-edit-description" class="max-sm:hidden">配置云函数的基本信息和运行环境</DialogDescription>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 max-sm:space-y-2 sm:space-y-0 sm:divide-y sm:divide-border/60 sm:border-y sm:border-border/60">
                <div data-testid="cloud-function-edit-basic-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 max-sm:p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-3">
                    <div data-testid="cloud-function-edit-basic-heading" class="mb-2 hidden items-center justify-between sm:flex">
                        <p class="text-sm font-semibold text-foreground">基础信息</p>
                        <span class="text-xs text-muted-foreground">函数标识与说明</span>
                    </div>
                    <div data-testid="cloud-function-edit-basic-fields" class="space-y-3 sm:grid sm:grid-cols-2 sm:gap-3 sm:space-y-0">
                        <div class="space-y-1.5">
                            <Label id="cloud-function-name-label" for="cloud-function-name" class="block text-xs font-semibold text-muted-foreground">函数名称</Label>
                            <Input id="cloud-function-name" v-model="editingFunction.name" :class="['h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]" placeholder="myFunction" />
                        </div>
                        <div class="space-y-1.5">
                            <Label id="cloud-function-description-label" for="cloud-function-description" class="block text-xs font-semibold text-muted-foreground">描述说明</Label>
                            <Input id="cloud-function-description" v-model="editingFunction.description" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" placeholder="函数功能描述..." />
                        </div>
                    </div>
                </div>

                <div data-testid="cloud-function-edit-runtime-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 max-sm:p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-3">
                    <div data-testid="cloud-function-edit-runtime-heading" class="mb-2 hidden items-center justify-between sm:flex">
                        <p class="text-sm font-semibold text-foreground">运行配置</p>
                        <span class="text-xs text-muted-foreground">运行方式与限制</span>
                    </div>
                    <div data-testid="cloud-function-edit-runtime-fields" class="grid grid-cols-2 gap-2 sm:grid-cols-4 sm:gap-3">
                        <div class="space-y-1.5">
                            <Label id="cloud-function-runtime-label" for="cloud-function-runtime" class="block text-xs font-semibold text-muted-foreground">运行时</Label>
                            <Select id="cloud-function-runtime" v-model="editingFunction.runtime">
                                <SelectTrigger id="cloud-function-runtime-trigger" aria-labelledby="cloud-function-runtime-label" :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="javascript">JavaScript</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div class="space-y-1.5">
                            <Label id="cloud-function-trigger-label" for="cloud-function-trigger" class="block text-xs font-semibold text-muted-foreground">触发方式</Label>
                            <div id="cloud-function-trigger" data-testid="cloud-function-trigger-manual" class="flex h-9 w-full min-w-0 items-center gap-2 rounded-md border border-input bg-muted/30 px-3 text-sm text-foreground">
                                <span id="cloud-function-trigger-trigger" aria-labelledby="cloud-function-trigger-label" class="sr-only">手动运行</span>
                                <Play class="h-3.5 w-3.5" />
                                手动运行
                            </div>
                        </div>
                        <div class="space-y-1.5">
                            <Label id="cloud-function-timeout-label" for="cloud-function-timeout" class="block text-xs font-semibold text-muted-foreground">超时时间<span class="ml-1 hidden text-[10px] font-normal sm:inline">上限 {{ CLOUD_FUNCTION_MAX_TIMEOUT_SECONDS }} 秒</span></Label>
                            <Input id="cloud-function-timeout" type="number" :max="CLOUD_FUNCTION_MAX_TIMEOUT_SECONDS" v-model.number="editingFunction.timeout" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            <p class="text-[11px] text-muted-foreground sm:hidden">最多 {{ CLOUD_FUNCTION_MAX_TIMEOUT_SECONDS }} 秒</p>
                        </div>
                        <div class="space-y-1.5">
                            <Label id="cloud-function-status-label" for="cloud-function-status" class="block text-xs font-semibold text-muted-foreground">初始状态</Label>
                            <Select id="cloud-function-status" v-model="editingFunction.status">
                                <SelectTrigger id="cloud-function-status-trigger" aria-labelledby="cloud-function-status-label" :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="inactive">已停用</SelectItem>
                                    <SelectItem value="active">运行中</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                    </div>
                </div>
            </div>
            <DialogFooter class="sm:pt-1">
                <Button variant="outline" @click="editDialogOpen = false">取消</Button>
                <Button @click="saveFunction">保存</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 代码编辑弹窗 -->
    <Dialog :open="codeDialogOpen" @update:open="v => codeDialogOpen = v">
        <DialogContent class="max-w-3xl max-h-[80vh] overflow-hidden flex flex-col">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <Terminal class="w-5 h-5 mr-2 text-primary" />
                    编辑代码 - {{ editingFunction.name }}
                </DialogTitle>
                <DialogDescription class="sr-only">编辑云函数代码</DialogDescription>
            </DialogHeader>
            <div class="min-h-0 flex-1 space-y-4 overflow-y-auto pr-1">
                <Label id="cloud-function-code-label" for="cloud-function-code" class="sr-only">云函数代码</Label>
                <Textarea id="cloud-function-code" v-model="editingFunction.code" rows="16" class="max-h-[48vh] min-h-[320px] font-mono text-sm bg-zinc-950 text-zinc-100 border-zinc-800" />
                <div class="text-xs text-muted-foreground">
                    代码 {{ textByteLength(editingFunction.code || '') }} / {{ CLOUD_FUNCTION_MAX_CODE_BYTES }} bytes，超时上限 {{ CLOUD_FUNCTION_MAX_TIMEOUT_SECONDS }} 秒
                </div>
            </div>
            <DialogFooter class="flex-shrink-0 pt-4">
                <Button variant="outline" @click="codeDialogOpen = false">取消</Button>
                <Button @click="saveCode">保存代码</Button>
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
                <DialogDescription class="sr-only">查看云函数功能说明</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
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
