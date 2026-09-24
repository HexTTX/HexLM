/******************************************************************************
 *  File: frontend/src/views/cloud/CloudConfig.vue
 *  Description: Vue component CloudConfig for CloudConfig, with script setup and template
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
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuSeparator,
    TooltipDropdownMenuTriggerButton,
} from '@/components/ui/dropdown-menu';
import {
    Sliders, Plus, Edit, Trash2, Save, Copy, RefreshCw,
    Lightbulb, HelpCircle, ChevronLeft, ChevronRight, FileJson, MoreHorizontal
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { useConfirm } from '@/composables/useConfirm';
import { useAppStore } from '@/stores/app';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { formatDateTime } from '@/utils/formatters';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import CloudConfigKeyReconciliationCases from './CloudConfigKeyReconciliationCases.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import { useAdminViewport } from '@/composables/useAdminViewport';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';

const toast = useToast();
const { confirm } = useConfirm();
const appStore = useAppStore();
const { isCompactDesktopViewport, isWideDesktopViewport } = useAdminViewport();
const cloudConfigScrollbarAlignment = useScrollbarContentAlignment();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.cloud_enabled,
    configTab: 'trial'
});

interface ConfigItem {
    id: string;
    key: string;
    value: string;
    type: 'string' | 'number' | 'boolean' | 'json';
    status: 'active' | 'inactive';
    description: string;
    updated_at: string;
    version: number;
}

type ConfigStatus = ConfigItem['status'];
type ConfigStatusFilter = 'all' | ConfigStatus;

interface CloudConfigParams {
    page: number;
    page_size: number;
    app_id?: string;
    status?: ConfigStatus;
    keyword?: string;
}

interface RawConfigItem {
    id?: string | number;
    key?: string;
    value?: string;
    type?: ConfigItem['type'];
    status?: ConfigStatus;
    description?: string;
    updated_at?: string;
    version?: number;
}

interface CloudConfigResponse {
    total?: number;
    items?: RawConfigItem[];
}

interface CloudConfigKeyReconciliationCase {
    key?: string;
    config_ids?: string;
    status?: string;
}

interface CloudConfigKeyReconciliationResponse {
    items?: CloudConfigKeyReconciliationCase[];
}

// 数据状态
const configs = ref<ConfigItem[]>([]);
const reconciliationCases = ref<Array<{ key: string; config_ids: string }>>([]);
const reconciliationLoadError = ref('');
const resolvingConfigID = ref('');
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
const searchQuery = ref('');
const statusFilter = ref<ConfigStatusFilter>('all');
const cloudConfigDesktopGridContainerRef = ref<HTMLElement | null>(null);
const cloudConfigDesktopGridStyle = ref<Record<string, string>>({});
let cloudConfigDesktopGridObserver: ResizeObserver | null = null;
let cloudConfigDesktopGridObservedTargets: HTMLElement[] = [];
let cloudConfigDesktopGridFrame: number | null = null;
const statusOptions: Array<{ value: ConfigStatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'active', label: '启用' },
    { value: 'inactive', label: '停用' },
];

const normalizeCloudConfig = (config: RawConfigItem): ConfigItem => ({
    id: String(config.id ?? ''),
    key: config.key || '',
    value: config.value || '',
    type: config.type || 'string',
    status: config.status === 'inactive' ? 'inactive' : 'active',
    description: config.description || '',
    updated_at: config.updated_at || '',
    version: config.version ?? 1
});

const mapCloudConfigReconciliationCases = (items: CloudConfigKeyReconciliationCase[] = []) => items
    .filter(item => item.status === 'pending' && item.key && item.config_ids)
    .map(item => ({ key: item.key!, config_ids: item.config_ids! }));

const buildCloudConfigParams = (page: number, appId: string): CloudConfigParams => {
    const params: CloudConfigParams = { page, page_size: 100, app_id: appId };
    if (statusFilter.value !== 'all') params.status = statusFilter.value;
    const keyword = searchQuery.value.trim();
    if (keyword) params.keyword = keyword;
    return params;
};

const loadReconciliationCases = async (appId: string, isCurrent: () => boolean) => {
    try {
        const response = await api.get<CloudConfigKeyReconciliationResponse>('cloud/configs/reconciliation-cases', {
            params: { app_id: appId }
        });
        if (!isCurrent()) return false;
        reconciliationCases.value = mapCloudConfigReconciliationCases(response.data.items);
        reconciliationLoadError.value = '';
    } catch (err: unknown) {
        if (!isCurrent()) return false;
        reconciliationCases.value = [];
        reconciliationLoadError.value = getErrorMessage(err, '加载历史冲突失败');
    }
    return true;
};

const fetchCloudConfigPages = async (appId: string, isCurrent: () => boolean): Promise<ConfigItem[] | null> => {
    const loadedConfigs: ConfigItem[] = [];
    let page = 1;
    let total = 0;
    let fetched = 0;

    do {
        const params = buildCloudConfigParams(page, appId);
        const response = await api.get<CloudConfigResponse>('cloud/configs', { params });
        if (!isCurrent()) return null;
        const items = response.data.items || [];
        total = response.data.total ?? items.length;
        fetched += items.length;
        if (items.length === 0 && fetched < total) {
            throw new Error('cloud config page returned no items');
        }
        loadedConfigs.push(...items.map(normalizeCloudConfig));
        page += 1;
    } while (fetched < total && fetched > 0);

    return loadedConfigs;
};

// 加载配置
const loadConfigs = async (refresh = false) => {
    const request = latestAppRequest.start();
    if (!request.appId) {
        configs.value = [];
        reconciliationCases.value = [];
        reconciliationLoadError.value = '';
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (!await loadReconciliationCases(request.appId, request.isCurrent)) return false;

    const hadCachedItems = configs.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
    }
    loadError.value = '';
    try {
        const loadedConfigs = await fetchCloudConfigPages(request.appId, request.isCurrent);
        if (!request.isCurrent() || !loadedConfigs) return false;
        configs.value = loadedConfigs;
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '加载配置失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
};

const refreshConfigs = async () => {
    const loaded = await loadConfigs(true);
    if (loaded) {
        toast.success('云配置已刷新');
    }
};

const editDialogOpen = ref(false);
const isNewConfig = ref(false);
const editingConfig = ref<Partial<ConfigItem>>({});

type ConfigType = 'string' | 'number' | 'boolean' | 'json';

const typeConfig: Record<ConfigType, { label: string; color: string; bg: string }> = {
    string: { label: '字符串', color: 'text-blue-500', bg: 'bg-blue-500/10' },
    number: { label: '数字', color: 'text-green-500', bg: 'bg-green-500/10' },
    boolean: { label: '布尔', color: 'text-purple-500', bg: 'bg-purple-500/10' },
    json: { label: 'JSON', color: 'text-amber-500', bg: 'bg-amber-500/10' }
};

const statusConfig: Record<'active' | 'inactive', { label: string; color: string; bg: string }> = {
    active: { label: '启用', color: 'text-green-500', bg: 'bg-green-500/10' },
    inactive: { label: '停用', color: 'text-muted-foreground', bg: 'bg-muted' }
};

const filteredConfigs = computed(() => {
    const keyword = searchQuery.value.trim().toLowerCase();

    return configs.value.filter((config) => {
        const matchesStatus = statusFilter.value === 'all' || config.status === statusFilter.value;
        if (!matchesStatus) {
            return false;
        }

        if (!keyword) {
            return true;
        }

        return [config.key, config.value, config.description].some(field =>
            field.toLowerCase().includes(keyword)
        );
    });
});

const syncCloudConfigDesktopGrid = () => {
    if (typeof window === 'undefined' || (!isCompactDesktopViewport.value && !isWideDesktopViewport.value) || !cloudConfigDesktopGridContainerRef.value) {
        cloudConfigDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) {
        return;
    }

    // Grid rows live inside the scroll container padding. Use their containing
    // grid as the width boundary so the final action column cannot overflow it.
    const listRect = cloudConfigDesktopGridContainerRef.value.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    const controlsShareARow = Math.abs(searchRect.top - filterRect.top) < 5;
    if (!controlsShareARow || listRect.width === 0) {
        return;
    }

    const toolbarMidpoint = (searchRect.right + filterRect.left) / 2 - listRect.left;

    if (isCompactDesktopViewport.value) {
        const typeWidth = 72;
        const statusWidth = 72;
        const informationWidth = toolbarMidpoint - typeWidth;
        const actionsWidth = listRect.width - toolbarMidpoint - statusWidth;
        if (informationWidth < 420 || actionsWidth < 120) {
            return;
        }

        const keyWidth = Math.round(informationWidth * (1.25 / 3));
        const descriptionWidth = Math.round(informationWidth * (1 / 3));
        const valueWidth = informationWidth - keyWidth - descriptionWidth;
        cloudConfigDesktopGridStyle.value = {
            gridTemplateColumns: `${keyWidth}px ${descriptionWidth}px ${valueWidth}px ${typeWidth}px ${statusWidth}px ${actionsWidth}px`
        };
        return;
    }

    const typeDivider = toolbarMidpoint;
    const statusWidth = 88;
    const typeWidth = 88;
    const informationWidth = typeDivider - statusWidth - typeWidth;
    const actionsWidth = listRect.width - typeDivider;
    if (informationWidth < 420 || actionsWidth < 120) {
        return;
    }

    const keyWidth = Math.round(informationWidth * (1.25 / 3));
    const descriptionWidth = Math.round(informationWidth * (1 / 3));
    const valueWidth = informationWidth - keyWidth - descriptionWidth;
    cloudConfigDesktopGridStyle.value = {
        gridTemplateColumns: `${keyWidth}px ${descriptionWidth}px ${valueWidth}px ${statusWidth}px ${typeWidth}px ${actionsWidth}px`
    };
};

const scheduleCloudConfigDesktopGridSync = () => {
    if (typeof window === 'undefined' || cloudConfigDesktopGridFrame !== null) {
        return;
    }

    cloudConfigDesktopGridFrame = window.requestAnimationFrame(() => {
        cloudConfigDesktopGridFrame = null;
        syncCloudConfigDesktopGrid();
    });
};

const observeCloudConfigDesktopGrid = () => {
    if (typeof window === 'undefined' || (!isCompactDesktopViewport.value && !isWideDesktopViewport.value) || typeof ResizeObserver === 'undefined' || !cloudConfigDesktopGridContainerRef.value) {
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) {
        return;
    }

    const targets = [cloudConfigDesktopGridContainerRef.value, searchField, filters];
    if (cloudConfigDesktopGridObserver && targets.every(target => cloudConfigDesktopGridObservedTargets.includes(target))) {
        return;
    }

    cloudConfigDesktopGridObserver?.disconnect();
    cloudConfigDesktopGridObservedTargets = targets;
    cloudConfigDesktopGridObserver = new ResizeObserver(() => {
        syncCloudConfigDesktopGrid();
        scheduleCloudConfigDesktopGridSync();
    });
    targets.forEach(target => cloudConfigDesktopGridObserver?.observe(target));
};

const syncAndObserveCloudConfigDesktopGrid = () => {
    observeCloudConfigDesktopGrid();
    syncCloudConfigDesktopGrid();
    scheduleCloudConfigDesktopGridSync();
};

const openEditDialog = (config?: ConfigItem) => {
    if (config) {
        editingConfig.value = { ...config };
        isNewConfig.value = false;
    } else {
        editingConfig.value = {
            key: '',
            value: '',
            type: 'string',
            description: '',
            status: 'active'
        };
        isNewConfig.value = true;
    }
    editDialogOpen.value = true;
};

const saveConfig = async () => {
    if (!editingConfig.value.key) {
        toast.warning('请输入配置键名');
        return;
    }
    try {
        if (isNewConfig.value) {
            await api.post('cloud/configs', {
                app_id: appStore.currentAppId,
                key: editingConfig.value.key,
                value: editingConfig.value.value,
                type: editingConfig.value.type || 'string',
                description: editingConfig.value.description,
                status: editingConfig.value.status || 'active'
            });
            toast.success('配置已创建');
        } else {
            await api.put(`/cloud/configs/${editingConfig.value.id}`, {
                key: editingConfig.value.key,
                value: editingConfig.value.value,
                type: editingConfig.value.type || 'string',
                description: editingConfig.value.description,
                status: editingConfig.value.status || 'active'
            });
            toast.success('配置已更新');
        }
        editDialogOpen.value = false;
        loadConfigs();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败'));
    }
};

const deleteConfig = async (config: ConfigItem) => {
    try {
        await api.delete(`/cloud/configs/${config.id}`);
        toast.deleted('配置已删除');
        loadConfigs();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败'));
    }
};

const resolveCloudConfigKeyReconciliation = async (key: string, configID: string) => {
	if (!appStore.currentAppId) return;
	const confirmed = await confirm({
		title: '采用云配置',
		message: `确认采用 ${key} 的此配置值吗？`,
		type: 'info'
	});
	if (!confirmed) return;

	resolvingConfigID.value = configID;
	try {
		await api.post('cloud/configs/reconciliation-cases/resolve', {
			app_id: appStore.currentAppId,
			key,
			config_id: configID
		});
		toast.success('已启用选定的云配置');
		await loadConfigs();
	} catch (err: unknown) {
		toast.error(getErrorMessage(err, '处理历史冲突失败'));
	} finally {
		resolvingConfigID.value = '';
	}
};

const copyKey = (key: string) => {
    navigator.clipboard.writeText(key);
    toast.success('已复制配置键');
};

const formatValue = (config: ConfigItem) => {
    if (config.type === 'boolean') return config.value === 'true' ? '是' : '否';
    if (config.type === 'json') {
        try {
            const formatted = JSON.stringify(JSON.parse(config.value));
            return formatted.length > 30 ? `${formatted.slice(0, 30)}...` : formatted;
        } catch {
            return config.value;
        }
    }
    return config.value.length > 30 ? config.value.slice(0, 30) + '...' : config.value;
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '动态配置说明',
        content: [
            '【配置类型】\n• 字符串：普通文本配置\n• 数字：数值类型配置\n• 布尔：开关类型配置\n• JSON：复杂结构配置',
            '【加密配置】\n敏感信息如API密钥建议设为加密，加密后仅显示掩码，但程序可正常读取。',
            '【版本控制】\n每次修改配置会自动增加版本号，客户端可根据版本号判断是否需要更新本地缓存。',
            '【配置分组】\n合理分组便于管理，支持按分组筛选和批量操作。'
        ],
        paged: true,
        currentIndex: 0
    };
};

// 监听
watch(() => appStore.currentAppId, () => {
    checkModuleStatus();
    loadConfigs();
});
watch(configs, () => {
    void nextTick(syncAndObserveCloudConfigDesktopGrid);
}, { flush: 'post' });
watch([moduleLoading, moduleDisabled], ([isLoading, isDisabled]) => {
    if (!isLoading && !isDisabled) {
        void nextTick(syncAndObserveCloudConfigDesktopGrid);
    }
});
onMounted(() => {
    checkModuleStatus();
    loadConfigs();
    window.addEventListener('resize', syncAndObserveCloudConfigDesktopGrid);
    void nextTick(syncAndObserveCloudConfigDesktopGrid);
});
onUnmounted(() => {
    window.removeEventListener('resize', syncAndObserveCloudConfigDesktopGrid);
    cloudConfigDesktopGridObserver?.disconnect();
    cloudConfigDesktopGridObserver = null;
    cloudConfigDesktopGridObservedTargets = [];
    if (cloudConfigDesktopGridFrame !== null) {
        window.cancelAnimationFrame(cloudConfigDesktopGridFrame);
        cloudConfigDesktopGridFrame = null;
    }
});
</script>

<template>
    <ModuleDisabledState
        v-if="moduleLoading || moduleDisabled"
        :loading="moduleLoading"
        :disabled="moduleDisabled"
        title="云端业务已禁用"
        description="当前应用的云端业务未启用。如需使用云配置功能，请前往应用配置中开启「云端业务」选项。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
    <div v-else data-testid="cloud-config-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <Teleport v-if="hasAppFilterActions" to="#app-filter-actions" defer>
            <TooltipButton
                v-if="appStore.currentAppId"
                data-testid="cloud-config-mobile-add-button"
                label="添加"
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
                label="动态配置说明"
                variant="ghost"
                size="icon"
                class="h-9 w-9 text-amber-400/70 hover:text-amber-400"
                @click="showHelp"
            >
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">动态配置说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="cloud-config-header-refresh" label="刷新动态配置" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshConfigs">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || !appStore.currentAppId" @click="refreshConfigs">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <Teleport to="#page-header-actions" defer>
            <div class="flex items-center gap-2">
                <Button
                    v-if="appStore.currentAppId"
                    data-testid="cloud-config-desktop-add-button"
                    size="sm"
                    class="hidden h-8 text-xs sm:inline-flex"
                    @click="openEditDialog()"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 添加
                </Button>
            </div>
        </Teleport>

        <!-- 搜索和筛选 -->
        <ListSearchToolbar
            v-model="searchQuery"
            search-id="config-search"
            search-label="搜索配置"
            search-placeholder="搜索配置键名或描述..."
            mobile-search-placeholder="搜索配置..."
            :disabled="!appStore.currentAppId"
            filter-variant="tabs"
            mobile-inline-controls
        >
            <template #filters>
                <Label
                    id="cloud-config-status-filter-label"
                    for="cloud-config-status-filter"
                    class="sr-only"
                >
                    筛选配置状态
                </Label>
                <Select
                    id="cloud-config-status-filter"
                    :model-value="statusFilter"
                    @update:model-value="value => statusFilter = value as ConfigStatusFilter"
                >
                    <SelectTrigger
                        id="cloud-config-status-filter-trigger"
                        aria-labelledby="cloud-config-status-filter-label"
                        data-testid="cloud-config-status-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-label="筛选配置状态"
                        :disabled="!appStore.currentAppId"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
                        <SelectItem v-for="option in statusOptions" :key="option.value" :value="option.value">
                            {{ option.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    :model-value="statusFilter"
                    :options="statusOptions"
                    ariaLabel="筛选配置状态"
                    test-id="cloud-config-status-filter-tabs"
                    option-test-id-prefix="cloud-config-status-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => statusFilter = value as ConfigStatusFilter"
                />
            </template>
        </ListSearchToolbar>

        <div
            :ref="cloudConfigScrollbarAlignment.setScrollContainer"
            data-testid="cloud-config-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
        <div :ref="cloudConfigScrollbarAlignment.setContentContainer" data-testid="cloud-config-content" class="space-y-3 md:space-y-4">
        <CloudConfigKeyReconciliationCases
            v-if="reconciliationCases.length > 0"
            :cases="reconciliationCases"
            :configs="configs"
            :resolving-config-i-d="resolvingConfigID"
            @resolve="resolveCloudConfigKeyReconciliation"
        />
        <div v-else-if="reconciliationLoadError" class="flex items-center justify-between gap-3 border border-amber-500/40 bg-amber-500/5 p-3 text-sm">
            <span class="text-muted-foreground">{{ reconciliationLoadError }}</span>
            <Button size="sm" variant="outline" @click="loadConfigs">重试</Button>
        </div>

        <ListLoadingState v-if="loading" />

        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="FileJson" message="暂无配置项，请先创建应用" compact />

        <ListErrorState
            v-else-if="loadError && filteredConfigs.length === 0"
            title="云配置暂时不可用"
            :message="loadError"
            @retry="loadConfigs"
        />

        <!-- 配置列表 -->
        <div v-else-if="filteredConfigs.length > 0" class="space-y-4">
        <StaleDataAlert
            v-if="loadError"
            title="当前显示的是上次成功加载的云配置"
            :message="loadError"
            @retry="refreshConfigs"
        />
        <Card class="app-content-panel shadow-none border-muted">
            <CardContent class="p-0">
                <div ref="cloudConfigDesktopGridContainerRef" data-testid="cloud-config-desktop-grid-container" class="divide-y">
                    <div
                        v-for="config in filteredConfigs"
                        :key="config.id"
                        data-testid="cloud-config-row"
                        :style="cloudConfigDesktopGridStyle"
                        class="group relative flex flex-col items-stretch justify-between gap-2 p-3 pr-11 transition-colors hover:bg-muted/30 sm:grid sm:grid-cols-[minmax(170px,1.25fr)_minmax(120px,1fr)_minmax(140px,0.75fr)_72px_72px_120px] sm:items-center sm:gap-0 sm:p-0 xl:grid-cols-[minmax(260px,1.25fr)_minmax(200px,1fr)_minmax(180px,0.75fr)_88px_88px_120px]"
                    >
                        <div class="min-w-0 space-y-1.5 sm:hidden">
                            <div data-testid="cloud-config-mobile-header" class="flex min-w-0 items-start justify-between gap-3">
                                <div class="flex min-w-0 items-center gap-2">
                                    <code class="min-w-0 truncate text-sm font-mono font-medium">{{ config.key }}</code>
                                </div>
                                <Badge
                                    data-testid="cloud-config-mobile-status"
                                    :class="cn('h-5 shrink-0 text-[10px] sm:hidden', statusConfig[config.status].bg, statusConfig[config.status].color)"
                                >
                                    {{ statusConfig[config.status].label }}
                                </Badge>
                            </div>
                            <p data-testid="cloud-config-mobile-description" class="line-clamp-1 text-xs text-muted-foreground sm:hidden">
                                {{ config.description || '-' }}
                            </p>
                        </div>
                        <div data-testid="cloud-config-mobile-meta" class="flex min-w-0 items-center gap-1.5 text-[10px] text-muted-foreground sm:hidden">
                            <span>v{{ config.version }}</span>
                            <span>·</span>
                            <span class="min-w-0 truncate">{{ formatDateTime(config.updated_at) }}</span>
                            <span>·</span>
                            <span>{{ typeConfig[config.type]?.label || config.type }}</span>
                        </div>
                        <div data-testid="cloud-config-desktop-key" class="hidden min-w-0 items-center gap-2 px-3 sm:flex sm:py-[5px]">
                            <code class="min-w-0 truncate font-mono text-sm font-medium">{{ config.key }}</code>
                        </div>
                        <div data-testid="cloud-config-desktop-description" class="hidden min-w-0 truncate border-l border-border/60 px-3 text-sm text-muted-foreground sm:block sm:py-[5px]">
                            {{ config.description || '-' }}
                        </div>
                        <div data-testid="cloud-config-desktop-value" class="hidden min-w-0 border-l border-border/60 px-3 sm:block sm:py-[5px]">
                            <p class="truncate text-sm font-medium text-foreground">{{ formatValue(config) }}</p>
                            <p class="mt-0.5 truncate text-[10px] text-muted-foreground">v{{ config.version }} · {{ formatDateTime(config.updated_at) }}</p>
                        </div>
                        <div data-testid="cloud-config-desktop-type" class="hidden min-w-0 items-center justify-center border-l border-border/60 sm:flex sm:py-[5px]">
                            <Badge :class="cn('h-5 shrink-0 text-[10px]', typeConfig[config.type]?.bg || 'bg-muted', typeConfig[config.type]?.color || 'text-muted-foreground')">
                                {{ typeConfig[config.type]?.label || config.type }}
                            </Badge>
                        </div>
                        <div data-testid="cloud-config-desktop-status" class="hidden min-w-0 items-center justify-center border-l border-border/60 sm:flex sm:py-[5px]">
                            <Badge :class="cn('h-5 shrink-0 text-[10px]', statusConfig[config.status].bg, statusConfig[config.status].color)">
                                {{ statusConfig[config.status].label }}
                            </Badge>
                        </div>
                        <div data-testid="cloud-config-desktop-actions" class="hidden min-w-[120px] items-center justify-end gap-1 border-l border-border px-2 sm:flex sm:py-[5px]">
                            <TooltipButton data-testid="cloud-config-desktop-copy-button" label="复制键名" variant="ghost" size="icon" class="hidden h-8 w-8 shrink-0 sm:inline-flex" @click="copyKey(config.key)">
                                <Copy class="w-3 h-3" />
                            </TooltipButton>
                            <TooltipButton data-testid="cloud-config-desktop-edit-button" label="编辑配置" variant="ghost" size="icon" class="hidden h-8 w-8 shrink-0 sm:inline-flex" @click="openEditDialog(config)">
                                <Edit class="w-4 h-4" />
                            </TooltipButton>
                            <TooltipButton data-testid="cloud-config-desktop-delete-button" label="删除配置" variant="ghost" size="icon" class="hidden h-8 w-8 shrink-0 text-destructive sm:inline-flex" @click="deleteConfig(config)">
                                <Trash2 class="w-4 h-4" />
                            </TooltipButton>
                        </div>
                        <div data-testid="cloud-config-mobile-actions" class="absolute right-2.5 top-2.5 sm:hidden" @click.stop>
                            <DropdownMenu>
                                <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8">
                                    <MoreHorizontal class="w-4 h-4" />
                                </TooltipDropdownMenuTriggerButton>
                                <DropdownMenuContent align="end">
                                    <DropdownMenuItem @click="openEditDialog(config)">
                                        <Edit class="w-4 h-4 mr-2" /> 编辑配置
                                    </DropdownMenuItem>
                                    <DropdownMenuSeparator />
                                    <DropdownMenuItem class="text-destructive" @click="deleteConfig(config)">
                                        <Trash2 class="w-4 h-4 mr-2" /> 删除配置
                                    </DropdownMenuItem>
                                </DropdownMenuContent>
                            </DropdownMenu>
                        </div>
                    </div>
                </div>
            </CardContent>
        </Card>
        </div>

        <!-- 空状态 -->
        <ListEmptyState v-else :icon="FileJson" message="暂无配置项" compact />
        </div>
        </div>

    <!-- 编辑配置弹窗 -->
    <Dialog :open="editDialogOpen" @update:open="v => editDialogOpen = v">
        <DialogContent class="max-w-[620px] sm:max-w-[660px] sm:px-6 sm:py-5">
            <DialogHeader class="max-sm:-mb-1 sm:border-b sm:pb-3">
                <DialogTitle class="flex items-center">
                    <Sliders class="w-5 h-5 mr-2 text-primary" />
                    {{ isNewConfig ? '添加配置' : '编辑配置' }}
                </DialogTitle>
                <DialogDescription data-testid="cloud-config-edit-description" class="sr-only">设置配置键名、数据类型和值</DialogDescription>
            </DialogHeader>
            <div data-testid="cloud-config-edit-form" class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 max-sm:space-y-2 sm:space-y-0 sm:divide-y sm:divide-border">
                <div data-testid="cloud-config-edit-basic-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 max-sm:p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0 sm:pb-3">
                    <div data-testid="cloud-config-edit-basic-layout" class="space-y-3 sm:grid sm:grid-cols-[1.35fr_1fr] sm:gap-3 sm:space-y-0">
                        <div class="space-y-1.5">
                            <Label for="cloud-config-key" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">配置键名</Label>
                            <Input id="cloud-config-key" v-model="editingConfig.key" :class="['h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]" placeholder="如: app_name" :disabled="!isNewConfig" />
                        </div>
                        <div data-testid="cloud-config-edit-basic-fields" class="grid grid-cols-2 gap-2">
                            <div class="space-y-1.5">
                                <Label id="cloud-config-type-label" for="cloud-config-type" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">数据类型</Label>
                                <Select id="cloud-config-type" v-model="editingConfig.type">
                                    <SelectTrigger id="cloud-config-type-trigger" aria-labelledby="cloud-config-type-label" :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="string">字符串</SelectItem>
                                        <SelectItem value="number">数字</SelectItem>
                                        <SelectItem value="boolean">布尔</SelectItem>
                                        <SelectItem value="json">JSON</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div class="space-y-1.5">
                                <Label id="cloud-config-status-label" for="cloud-config-status" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">配置状态</Label>
                                <Select id="cloud-config-status" v-model="editingConfig.status">
                                    <SelectTrigger id="cloud-config-status-trigger" aria-labelledby="cloud-config-status-label" :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="active">启用</SelectItem>
                                        <SelectItem value="inactive">停用</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                        </div>
                    </div>
                </div>

                <div data-testid="cloud-config-edit-content-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 max-sm:p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0 sm:pt-3">
                    <div data-testid="cloud-config-edit-content-layout" class="space-y-3 sm:grid sm:grid-cols-2 sm:gap-3 sm:space-y-0">
                        <div :class="cn('space-y-1.5', editingConfig.type === 'json' && 'sm:col-span-2')">
                            <Label for="cloud-config-value" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">配置值</Label>
                            <Textarea v-if="editingConfig.type === 'json'" id="cloud-config-value" v-model="editingConfig.value" rows="4" :class="['w-full min-w-0 rounded-md font-mono text-sm', dialogTextareaClass]" placeholder='{"key": "value"}' />
                            <Input v-else-if="editingConfig.type === 'boolean'" id="cloud-config-value" v-model="editingConfig.value" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" placeholder="true 或 false" />
                            <Input v-else id="cloud-config-value" v-model="editingConfig.value" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" :type="editingConfig.type === 'number' ? 'number' : 'text'" />
                        </div>
                        <div :class="cn('space-y-1.5', editingConfig.type === 'json' && 'sm:col-span-2')">
                            <Label for="cloud-config-description" class="block text-xs font-bold opacity-70 uppercase sm:font-medium sm:normal-case sm:opacity-100">描述说明</Label>
                            <Input id="cloud-config-description" v-model="editingConfig.description" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" placeholder="配置项用途说明..." />
                        </div>
                    </div>
                </div>
            </div>
            <DialogFooter class="sm:border-t sm:pt-3">
                <Button variant="outline" @click="editDialogOpen = false">取消</Button>
                <Button @click="saveConfig">
                    <Save class="w-4 h-4 mr-1.5" /> 保存
                </Button>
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
                <DialogDescription class="sr-only">查看动态配置功能说明</DialogDescription>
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
