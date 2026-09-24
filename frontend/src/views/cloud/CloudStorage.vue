/******************************************************************************
 *  File: frontend/src/views/cloud/CloudStorage.vue
 *  Description: Vue component CloudStorage for CloudStorage, with script setup and template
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

<script setup lang="ts">
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import {
    Database, Eye, Trash2, RefreshCw, FileJson, Copy,
    MoreHorizontal, Lightbulb, HelpCircle, ChevronLeft, ChevronRight, Archive,
    Image as ImageIcon, FileText, Film, Music,
    Pencil, ExternalLink
} from 'lucide-vue-next';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { useAppStore } from '@/stores/app';
import { useListViewport } from '@/composables/useListViewport';
import {
    DESKTOP_PORTRAIT_VIEWPORT_QUERY,
    useAdminViewport,
    WIDE_DESKTOP_VIEWPORT_QUERY,
} from '@/composables/useAdminViewport';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { formatDateTime } from '@/utils/formatters';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import HoverTooltip from '@/components/HoverTooltip.vue';
import type { Component } from 'vue';

const toast = useToast();
const appStore = useAppStore();
const { isDesktopListViewport } = useListViewport();
const { isWideDesktopViewport, isDesktopPortraitViewport } = useAdminViewport();
const cloudStorageScrollbarAlignment = useScrollbarContentAlignment();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.cloud_enabled,
    configTab: 'trial'
});

type FileCategory = 'image' | 'video' | 'audio' | 'document' | 'other';
type FileCategoryFilter = 'all' | FileCategory;

interface CloudStorageFile {
    id: string;
    app_id: string;
    name: string;
    path: string;
    url: string;
    type: string;
    size: number;
    hash: string;
    category: FileCategory;
    is_public: boolean;
    download_count: number;
    created_at: string;
    updated_at: string;
}

interface CloudStorageParams {
    page: number;
    page_size: number;
    app_id?: string;
}

interface RawCloudStorageFile {
    id?: string | number;
    app_id?: string;
    name?: string;
    path?: string;
    url?: string;
    type?: string;
    size?: number;
    hash?: string;
    category?: FileCategory;
    is_public?: boolean;
    download_count?: number;
    created_at?: string;
    updated_at?: string;
}

interface CloudStorageResponse {
    total?: number;
    items?: RawCloudStorageFile[];
}

const files = ref<CloudStorageFile[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
const syncing = ref(false);
const searchQuery = ref('');
const categoryFilter = ref<FileCategoryFilter>('all');
const cloudStorageDesktopGridContainerRef = ref<HTMLElement | null>(null);
const cloudStorageDesktopGridStyle = ref<Record<string, string>>({});
let cloudStorageDesktopGridFrame: number | null = null;
let cloudStorageDesktopGridObserver: ResizeObserver | null = null;
let cloudStorageDesktopGridObservedTargets: HTMLElement[] = [];
const expandedMobileFileId = ref<string | null>(null);

const hasDesktopGridViewport = () => (
    isWideDesktopViewport.value
    || isDesktopPortraitViewport.value
    || Boolean(window.matchMedia?.(WIDE_DESKTOP_VIEWPORT_QUERY).matches)
    || Boolean(window.matchMedia?.(DESKTOP_PORTRAIT_VIEWPORT_QUERY).matches)
);

const toggleMobileFile = (fileId: string) => {
    expandedMobileFileId.value = expandedMobileFileId.value === fileId ? null : fileId;
};

const isMobileFileExpanded = (fileId: string) => expandedMobileFileId.value === fileId;

const categoryOptions: Array<{ value: FileCategoryFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'image', label: '图片' },
    { value: 'document', label: '文档' },
    { value: 'video', label: '视频' },
    { value: 'audio', label: '音频' },
    { value: 'other', label: '其他' },
];

const categoryConfig: Record<FileCategory, { label: string; icon: Component; color: string; bg: string }> = {
    image: { label: '图片', icon: ImageIcon, color: 'text-blue-500', bg: 'bg-blue-500/10' },
    document: { label: '文档', icon: FileText, color: 'text-emerald-500', bg: 'bg-emerald-500/10' },
    video: { label: '视频', icon: Film, color: 'text-violet-500', bg: 'bg-violet-500/10' },
    audio: { label: '音频', icon: Music, color: 'text-amber-500', bg: 'bg-amber-500/10' },
    other: { label: '其他', icon: Archive, color: 'text-muted-foreground', bg: 'bg-muted/50' },
};

const normalizeFileCategory = (category?: string): FileCategory => {
    return category && Object.prototype.hasOwnProperty.call(categoryConfig, category)
        ? category as FileCategory
        : 'other';
};

const getCategoryMeta = (category?: string) => {
    return categoryConfig[normalizeFileCategory(category)];
};

const loadFiles = async (refresh = false) => {
    const request = latestAppRequest.start();
    if (!request.appId) {
        files.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = files.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        files.value = [];
    }
    loadError.value = '';
    try {
        const loadedFiles: CloudStorageFile[] = [];
        let page = 1;
        let total = 0;
        let fetched = 0;

        do {
            const params: CloudStorageParams = {
                page,
                page_size: 100,
                app_id: request.appId,
            };
            const res = await api.get<CloudStorageResponse>('cloud/storage', { params });
            if (!request.isCurrent()) return false;
            const items = res.data.items || [];
            total = res.data.total ?? items.length;
            fetched += items.length;
            if (items.length === 0 && fetched < total) {
                throw new Error('cloud storage page returned no items');
            }
            loadedFiles.push(...items.map((item) => ({
                id: String(item.id ?? ''),
                app_id: item.app_id || '',
                name: item.name || '',
                path: item.path || '',
                url: item.url || '',
                type: item.type || 'application/octet-stream',
                size: item.size ?? 0,
                hash: item.hash || '',
                category: normalizeFileCategory(item.category),
                is_public: item.is_public === true,
                download_count: item.download_count ?? 0,
                created_at: item.created_at || '',
                updated_at: item.updated_at || '',
            })));
            page += 1;
        } while (fetched < total && fetched > 0);

        files.value = loadedFiles;
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '加载云文件失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
};

const refreshFiles = async () => {
    const loaded = await loadFiles(true);
    if (loaded) {
        toast.success('云文件已刷新');
    }
};

const formatSize = (bytes: number) => {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
    return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`;
};

const filteredFiles = computed(() => {
    const keyword = searchQuery.value.trim().toLowerCase();

    return files.value.filter((file) => {
        const matchesCategory = categoryFilter.value === 'all' || file.category === categoryFilter.value;
        if (!matchesCategory) {
            return false;
        }

        if (!keyword) {
            return true;
        }

        return [
            file.name,
            file.path,
            file.type,
            file.hash,
            getCategoryMeta(file.category).label,
        ].some(field => field.toLowerCase().includes(keyword));
    });
});

const syncCloudStorageDesktopGrid = () => {
    if (typeof window === 'undefined' || !hasDesktopGridViewport() || !cloudStorageDesktopGridContainerRef.value) {
        cloudStorageDesktopGridStyle.value = {};
        return;
    }
    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) return;
    const listRect = cloudStorageDesktopGridContainerRef.value.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    if (listRect.width === 0) return;
    const toolbarMidpoint = (searchRect.right + filterRect.left) / 2 - listRect.left;
    if (!isDesktopPortraitViewport.value) {
        const fileWidth = 320;
        const typeWidth = 140;
        const categoryWidth = 70;
        const sizeWidth = 74;
        const updatedWidth = 122;
        const pathWidth = toolbarMidpoint - fileWidth - typeWidth - categoryWidth;
        const actionsWidth = listRect.width - toolbarMidpoint - sizeWidth - updatedWidth;
        if (pathWidth < 180 || actionsWidth < 56) return;
        cloudStorageDesktopGridStyle.value = { gridTemplateColumns: `${fileWidth}px ${typeWidth}px ${Math.round(pathWidth * 100) / 100}px ${categoryWidth}px ${sizeWidth}px ${updatedWidth}px ${actionsWidth}px` };
        return;
    }

    const isNarrowPortrait = listRect.width < 800;
    const fileWidth = isNarrowPortrait ? 120 : 280;
    const typeWidth = isNarrowPortrait ? 64 : 80;
    const categoryWidth = 64;
    const sizeWidth = 64;
    const updatedWidth = 90;
    const pathWidth = toolbarMidpoint - fileWidth - typeWidth;
    const actionsWidth = listRect.width - toolbarMidpoint - categoryWidth - sizeWidth - updatedWidth;
    if (pathWidth < (isNarrowPortrait ? 80 : 180) || actionsWidth < 56) return;
    cloudStorageDesktopGridStyle.value = { gridTemplateColumns: `${fileWidth}px ${typeWidth}px ${Math.round(pathWidth * 100) / 100}px ${categoryWidth}px ${sizeWidth}px ${updatedWidth}px ${Math.round(actionsWidth * 100) / 100}px` };
};

const scheduleCloudStorageDesktopGridSync = () => {
    if (typeof window === 'undefined' || cloudStorageDesktopGridFrame !== null) return;
    cloudStorageDesktopGridFrame = window.requestAnimationFrame(() => {
        cloudStorageDesktopGridFrame = null;
        syncCloudStorageDesktopGrid();
    });
};

const observeCloudStorageDesktopGrid = () => {
    if (typeof window === 'undefined' || !hasDesktopGridViewport() || typeof ResizeObserver === 'undefined' || !cloudStorageDesktopGridContainerRef.value) return;
    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) return;
    const targets = [cloudStorageDesktopGridContainerRef.value, searchField, filters];
    if (cloudStorageDesktopGridObserver && targets.every(target => cloudStorageDesktopGridObservedTargets.includes(target))) return;
    cloudStorageDesktopGridObserver?.disconnect();
    cloudStorageDesktopGridObservedTargets = targets;
    cloudStorageDesktopGridObserver = new ResizeObserver(() => {
        syncCloudStorageDesktopGrid();
        scheduleCloudStorageDesktopGridSync();
    });
    targets.forEach(target => cloudStorageDesktopGridObserver?.observe(target));
};

const syncAndObserveCloudStorageDesktopGrid = () => {
    observeCloudStorageDesktopGrid();
    syncCloudStorageDesktopGrid();
    scheduleCloudStorageDesktopGridSync();
};

const detailDialogOpen = ref(false);
const editDialogOpen = ref(false);
const viewingFile = ref<CloudStorageFile | null>(null);
const editingFile = ref<{ name: string; category: FileCategory }>({
    name: '',
    category: 'other',
});

const viewDetail = (file: CloudStorageFile) => {
    viewingFile.value = file;
    detailDialogOpen.value = true;
};

const openEditDialog = (file: CloudStorageFile) => {
    viewingFile.value = file;
    editingFile.value = {
        name: file.name,
        category: file.category,
    };
    editDialogOpen.value = true;
};

const saveFile = async () => {
    if (!viewingFile.value) return;
    if (!editingFile.value.name.trim()) {
        toast.warning('请输入文件名称');
        return;
    }

    try {
        await api.put(`/cloud/storage/${viewingFile.value.id}`, {
            name: editingFile.value.name.trim(),
            category: editingFile.value.category,
        });
        toast.success('文件信息已更新');
        editDialogOpen.value = false;
        loadFiles();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败'));
    }
};

// 删除确认弹窗
const deleteDialogOpen = ref(false);
const deletingFile = ref<CloudStorageFile | null>(null);
const deletingFileId = ref('');

const confirmDeleteFile = (file: CloudStorageFile) => {
    deletingFile.value = file;
    deleteDialogOpen.value = true;
};

const doDeleteFile = async () => {
    if (!deletingFile.value || deletingFileId.value) return;
    const file = deletingFile.value;
    deletingFileId.value = file.id;
    try {
        await api.delete(`/cloud/storage/${file.id}`);
        toast.deleted('文件已删除');
        loadFiles();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败'));
    } finally {
        deletingFileId.value = '';
        deleteDialogOpen.value = false;
        deletingFile.value = null;
    }
};

const copyText = async (text: string, message: string) => {
    try {
        await navigator.clipboard.writeText(text);
        toast.success(message);
    } catch {
        toast.error('复制失败');
    }
};

const exportMetadata = (file: CloudStorageFile) => {
    const blob = new Blob([JSON.stringify(file, null, 2)], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `${file.name || 'cloud-file'}-metadata.json`;
    link.click();
    URL.revokeObjectURL(url);
    toast.success('文件记录已导出');
};

const openFileUrl = (file: CloudStorageFile) => {
    if (!file.url) {
        toast.warning('当前文件没有可访问链接');
        return;
    }
    window.open(file.url, '_blank', 'noopener,noreferrer');
};

const refreshAll = async () => {
    const appID = appStore.currentAppId;
    if (!appID) return;

    syncing.value = true;
    toast.processing('正在同步文件索引...');
    try {
        await api.post('cloud/storage/sync', {}, {
            params: { app_id: appID },
        });
        const loaded = await loadFiles(true);
        if (loaded) {
            toast.success('同步完成');
        } else {
            toast.warning('同步完成，但文件列表刷新失败');
        }
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '同步失败'));
    } finally {
        syncing.value = false;
    }
};

const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '云文件说明',
        content: [
            '【文件索引】\n同步会扫描应用存储目录，把新文件写入索引，同时清理已经不存在的文件记录。',
            '【文件分类】\n系统会根据扩展名自动识别图片、文档、视频、音频和其他类型，也支持手动调整分类。',
            '【元信息管理】\n当前页面可维护文件名称与分类，便于后台检索和运营整理。',
            '【访问能力】\n如果文件记录带有 URL，可直接打开访问；没有 URL 时仍可复制路径、哈希和导出记录。'
        ],
        paged: true,
        currentIndex: 0
    };
};

watch(() => appStore.currentAppId, () => {
    checkModuleStatus();
    loadFiles();
});

watch(files, () => {
    void nextTick(syncAndObserveCloudStorageDesktopGrid);
}, { flush: 'post' });
watch([isWideDesktopViewport, isDesktopPortraitViewport], () => {
    void nextTick(syncAndObserveCloudStorageDesktopGrid);
}, { flush: 'post' });
watch([moduleLoading, moduleDisabled], ([isLoading, isDisabled]) => {
    if (!isLoading && !isDisabled) {
        void nextTick(syncAndObserveCloudStorageDesktopGrid);
    }
});

onMounted(() => {
    checkModuleStatus();
    loadFiles();
    window.addEventListener('resize', syncAndObserveCloudStorageDesktopGrid);
    void nextTick(syncAndObserveCloudStorageDesktopGrid);
});

onUnmounted(() => {
    window.removeEventListener('resize', syncAndObserveCloudStorageDesktopGrid);
    cloudStorageDesktopGridObserver?.disconnect();
    cloudStorageDesktopGridObserver = null;
    cloudStorageDesktopGridObservedTargets = [];
    if (cloudStorageDesktopGridFrame !== null) {
        window.cancelAnimationFrame(cloudStorageDesktopGridFrame);
        cloudStorageDesktopGridFrame = null;
    }
});
</script>

<template>
    <ModuleDisabledState
        v-if="moduleLoading || moduleDisabled"
        :loading="moduleLoading"
        :disabled="moduleDisabled"
        title="云端业务已禁用"
        description="当前应用的云端业务未启用。如需使用云文件功能，请前往应用配置中开启「云端业务」选项。"
        @configure="goToAppConfig"
    />

    <div v-else data-testid="cloud-storage-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <Teleport to="#page-header-actions" defer>
            <div class="flex items-center gap-2">
                <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshAll" :disabled="!appStore.currentAppId || syncing">
                    <RefreshCw :class="cn('w-3.5 h-3.5 mr-1.5', syncing && 'animate-spin')" /> 同步
                </Button>
            </div>
        </Teleport>

        <Teleport v-if="hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
            <Button
                data-testid="cloud-storage-mobile-sync-button"
                variant="outline"
                size="icon"
                class="app-control-panel h-8 w-8 !flex-none sm:hidden"
                aria-label="同步云端存档"
                :disabled="!appStore.currentAppId || syncing"
                @click="refreshAll"
            >
                <RefreshCw :class="cn('w-3.5 h-3.5', syncing && 'animate-spin')" />
            </Button>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton
                label="云端存档说明"
                variant="ghost"
                size="icon"
                class="h-9 w-9 text-amber-400/70 hover:text-amber-400"
                @click="showHelp"
            >
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">云端存档说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="cloud-storage-header-refresh" label="刷新云端存档" :loading="isRefreshing" :disabled="!appStore.currentAppId || syncing" @refresh="refreshFiles">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshFiles" :disabled="!appStore.currentAppId || isRefreshing || syncing">
                <RefreshCw :class="cn('w-3.5 h-3.5 mr-1.5', isRefreshing && 'animate-spin')" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>


        <ListSearchToolbar
            v-model="searchQuery"
            search-id="storage-search"
            search-label="搜索文件"
            search-placeholder="搜索文件名、路径或哈希..."
            :disabled="!appStore.currentAppId"
            filter-variant="tabs"
            mobile-inline-controls
        >
            <template #filters>
                <Label id="cloud-storage-category-filter-label" for="cloud-storage-category-filter" class="sr-only">筛选文件分类</Label>
                <Select id="cloud-storage-category-filter" :model-value="categoryFilter" @update:model-value="value => categoryFilter = value as FileCategoryFilter">
                    <SelectTrigger
                        id="cloud-storage-category-filter-trigger"
                        data-testid="cloud-storage-category-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-labelledby="cloud-storage-category-filter-label"
                        aria-label="筛选文件分类"
                        :disabled="!appStore.currentAppId"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
                        <SelectItem v-for="option in categoryOptions" :key="option.value" :value="option.value">
                            {{ option.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    :model-value="categoryFilter"
                    :options="categoryOptions"
                    ariaLabel="筛选文件分类"
                    test-id="cloud-storage-category-filter-tabs"
                    option-test-id-prefix="cloud-storage-category-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => categoryFilter = value as FileCategoryFilter"
                />
            </template>
        </ListSearchToolbar>

        <div
            :ref="cloudStorageScrollbarAlignment.setScrollContainer"
            data-testid="cloud-storage-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
        <div :ref="cloudStorageScrollbarAlignment.setContentContainer" data-testid="cloud-storage-content" class="space-y-3 md:space-y-4">
        <ListLoadingState v-if="loading" />

        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="Database" message="暂无云文件，请先创建应用" compact />

        <ListErrorState
            v-else-if="loadError && filteredFiles.length === 0"
            title="云文件暂时不可用"
            :message="loadError"
            @retry="loadFiles"
        />

        <div v-else-if="filteredFiles.length > 0" class="space-y-4">
            <StaleDataAlert
                v-if="loadError"
                title="当前显示的是上次成功加载的云文件"
                :message="loadError"
                @retry="refreshFiles"
            />

            <div v-if="!isDesktopListViewport" class="space-y-3 sm:hidden">
                <Card
                    v-for="file in filteredFiles"
                    :key="file.id"
                    data-testid="cloud-storage-mobile-card"
                    :aria-expanded="isMobileFileExpanded(file.id)"
                    class="app-content-panel cursor-pointer border-muted shadow-none transition-all hover:border-primary/30"
                    @click="toggleMobileFile(file.id)"
                >
                    <CardContent class="p-3">
                        <div class="flex items-start gap-3">
                            <div :class="cn('flex h-9 w-9 shrink-0 items-center justify-center rounded-lg', getCategoryMeta(file.category).bg)">
                                <component :is="getCategoryMeta(file.category).icon" :class="cn('h-4 w-4', getCategoryMeta(file.category).color)" />
                            </div>
                            <div class="min-w-0 flex-1">
                                <div class="flex items-start justify-between gap-2">
                                    <p class="min-w-0 truncate text-sm font-medium">{{ file.name }}</p>
                                    <div data-testid="cloud-storage-mobile-actions" class="shrink-0" @click.stop>
                                        <DropdownMenu>
                                            <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8">
                                                <MoreHorizontal class="h-4 w-4" />
                                            </TooltipDropdownMenuTriggerButton>
                                            <DropdownMenuContent align="end">
                                                <DropdownMenuItem @click="viewDetail(file)">
                                                    <Eye class="w-4 h-4 mr-2" /> 查看详情
                                                </DropdownMenuItem>
                                                <DropdownMenuItem @click="openEditDialog(file)">
                                                    <Pencil class="w-4 h-4 mr-2" /> 编辑信息
                                                </DropdownMenuItem>
                                                <DropdownMenuItem @click="copyText(file.path, '已复制文件路径')">
                                                    <Copy class="w-4 h-4 mr-2" /> 复制路径
                                                </DropdownMenuItem>
                                                <DropdownMenuItem v-if="file.hash" @click="copyText(file.hash, '已复制文件哈希')">
                                                    <FileJson class="w-4 h-4 mr-2" /> 复制哈希
                                                </DropdownMenuItem>
                                                <DropdownMenuItem v-if="file.url" @click="openFileUrl(file)">
                                                    <ExternalLink class="w-4 h-4 mr-2" /> 打开链接
                                                </DropdownMenuItem>
                                                <DropdownMenuItem @click="exportMetadata(file)">
                                                    <Archive class="w-4 h-4 mr-2" /> 导出记录
                                                </DropdownMenuItem>
                                                <DropdownMenuItem @click="confirmDeleteFile(file)" class="text-destructive">
                                                    <Trash2 class="w-4 h-4 mr-2" /> 删除
                                                </DropdownMenuItem>
                                            </DropdownMenuContent>
                                        </DropdownMenu>
                                    </div>
                                </div>
                                <div data-testid="cloud-storage-mobile-summary" class="mt-2 grid grid-cols-2 gap-x-3 gap-y-1 text-xs text-muted-foreground">
                                    <span class="flex items-center gap-1.5"><Badge :class="cn('h-5 text-[10px]', getCategoryMeta(file.category).bg, getCategoryMeta(file.category).color)">{{ getCategoryMeta(file.category).label }}</Badge></span>
                                    <span class="text-right">{{ formatSize(file.size) }}</span>
                                    <span>{{ file.is_public ? '公开存档' : '私有存档' }}</span>
                                    <span class="text-right">下载 {{ file.download_count }}</span>
                                </div>
                            </div>
                        </div>
                        <div
                            v-if="isMobileFileExpanded(file.id)"
                            data-testid="cloud-storage-mobile-details"
                            class="mt-3 space-y-1.5 rounded-md bg-background/35 px-2.5 py-2 text-xs text-muted-foreground"
                        >
                            <p class="break-all"><span class="text-foreground">路径</span> {{ file.path || '-' }}</p>
                            <p class="break-all"><span class="text-foreground">类型</span> {{ file.type }}</p>
                            <p><span class="text-foreground">更新</span> {{ formatDateTime(file.updated_at || file.created_at) }}</p>
                            <p class="break-all"><span class="text-foreground">哈希</span> {{ file.hash || '-' }}</p>
                        </div>
                    </CardContent>
                </Card>
            </div>

            <Card v-if="isDesktopListViewport" data-testid="cloud-storage-desktop-table" class="app-content-panel hidden border-muted shadow-none sm:block">
            <CardContent class="p-0">
                <div ref="cloudStorageDesktopGridContainerRef" data-testid="cloud-storage-desktop-grid-container" class="divide-y">
                        <div v-for="file in filteredFiles" :key="file.id" data-testid="cloud-storage-desktop-row" :style="cloudStorageDesktopGridStyle" class="grid items-center transition-colors hover:bg-muted/30 sm:grid-cols-[minmax(200px,1.4fr)_80px_minmax(160px,1fr)_64px_64px_90px_56px] xl:grid-cols-[320px_140px_minmax(180px,1fr)_70px_74px_122px_76px]">
                            <div class="min-w-0 px-3 py-2">
                                <div class="flex min-w-0 items-center gap-2.5">
                                    <div :class="cn('flex h-8 w-8 shrink-0 items-center justify-center rounded-md', getCategoryMeta(file.category).bg)">
                                        <component :is="getCategoryMeta(file.category).icon" :class="cn('h-4 w-4', getCategoryMeta(file.category).color)" />
                                    </div>
                                    <div class="min-w-0"><p class="truncate text-sm font-semibold">{{ file.name }}</p><p class="mt-0.5 truncate text-[10px] text-muted-foreground">{{ file.is_public ? '公开存档' : '私有存档' }} · 下载 {{ file.download_count }}</p></div>
                                </div>
                            </div>
                            <div class="truncate border-l border-border/60 px-2 py-2 text-center text-xs text-muted-foreground">{{ file.type }}</div>
                            <div class="truncate border-l border-border/60 px-3 py-2 font-mono text-xs">{{ file.path }}</div>
                            <div class="flex justify-center border-l border-border/60 py-2"><Badge :class="cn('h-5 text-[10px]', getCategoryMeta(file.category).bg, getCategoryMeta(file.category).color)">{{ getCategoryMeta(file.category).label }}</Badge></div>
                            <div class="border-l border-border/60 py-2 text-center text-sm">{{ formatSize(file.size) }}</div>
                            <div class="border-l border-border/60 px-2 py-2 text-center text-xs text-muted-foreground">{{ formatDateTime(file.updated_at || file.created_at) }}</div>
                            <div class="flex justify-end border-l border-border/60 p-3 py-2">
                                <DropdownMenu>
                                    <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8">
                                        <MoreHorizontal class="w-4 h-4" />
                                    </TooltipDropdownMenuTriggerButton>
                                    <DropdownMenuContent align="end">
                                        <DropdownMenuItem @click="viewDetail(file)">
                                            <Eye class="w-4 h-4 mr-2" /> 查看详情
                                        </DropdownMenuItem>
                                        <DropdownMenuItem @click="openEditDialog(file)">
                                            <Pencil class="w-4 h-4 mr-2" /> 编辑信息
                                        </DropdownMenuItem>
                                        <DropdownMenuItem @click="copyText(file.path, '已复制文件路径')">
                                            <Copy class="w-4 h-4 mr-2" /> 复制路径
                                        </DropdownMenuItem>
                                        <DropdownMenuItem v-if="file.hash" @click="copyText(file.hash, '已复制文件哈希')">
                                            <FileJson class="w-4 h-4 mr-2" /> 复制哈希
                                        </DropdownMenuItem>
                                        <DropdownMenuItem v-if="file.url" @click="openFileUrl(file)">
                                            <ExternalLink class="w-4 h-4 mr-2" /> 打开链接
                                        </DropdownMenuItem>
                                        <DropdownMenuItem @click="exportMetadata(file)">
                                            <Archive class="w-4 h-4 mr-2" /> 导出记录
                                        </DropdownMenuItem>
                                        <DropdownMenuItem @click="confirmDeleteFile(file)" class="text-destructive">
                                            <Trash2 class="w-4 h-4 mr-2" /> 删除
                                        </DropdownMenuItem>
                                    </DropdownMenuContent>
                                </DropdownMenu>
                            </div>
                        </div>
                </div>
            </CardContent>
        </Card>
        </div>

        <ListEmptyState v-else :icon="Database" message="暂无云文件记录" compact />
        </div>
    </div>

    <Dialog :open="detailDialogOpen" @update:open="v => detailDialogOpen = v">
        <DialogContent data-testid="cloud-storage-detail-content" class="max-w-2xl sm:max-w-[720px] sm:gap-3" v-if="viewingFile">
            <DialogHeader class="max-sm:space-y-0 sm:space-y-1">
                <DialogTitle class="flex items-center text-base font-semibold">
                    <component :is="getCategoryMeta(viewingFile.category).icon" class="w-5 h-5 mr-2 text-primary" />
                    {{ viewingFile.name }}
                </DialogTitle>
                <DialogDescription data-testid="cloud-storage-detail-description" class="max-sm:hidden">查看云文件索引和元信息</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 sm:space-y-3">
                <div data-testid="cloud-storage-detail-metadata-grid" class="grid grid-cols-2 gap-3 text-sm sm:gap-x-6 sm:gap-y-0 sm:border-y sm:border-border/60">
                    <div data-testid="cloud-storage-detail-category" class="flex min-w-0 items-baseline justify-between gap-2 rounded-lg border border-border/50 bg-background/70 p-3 sm:items-center sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-2">
                        <p class="mb-0 shrink-0 text-xs text-muted-foreground">分类</p>
                        <p class="min-w-0 truncate text-right font-medium">{{ getCategoryMeta(viewingFile.category).label }}</p>
                    </div>
                    <div data-testid="cloud-storage-detail-size" class="flex min-w-0 items-baseline justify-between gap-2 rounded-lg border border-border/50 bg-background/70 p-3 sm:items-center sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-2">
                        <p class="mb-0 shrink-0 text-xs text-muted-foreground">大小</p>
                        <p class="min-w-0 truncate text-right font-medium">{{ formatSize(viewingFile.size) }}</p>
                    </div>
                    <div data-testid="cloud-storage-detail-type" class="flex min-w-0 items-baseline justify-between gap-2 rounded-lg border border-border/50 bg-background/70 p-3 sm:items-center sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-2">
                        <p class="mb-0 shrink-0 text-xs text-muted-foreground">类型</p>
                        <HoverTooltip :content="viewingFile.type">
                            <p data-testid="cloud-storage-detail-type-value" class="min-w-0 truncate text-right font-medium">{{ viewingFile.type }}</p>
                        </HoverTooltip>
                    </div>
                    <div data-testid="cloud-storage-detail-public" class="flex min-w-0 items-baseline justify-between gap-2 rounded-lg border border-border/50 bg-background/70 p-3 sm:items-center sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-2">
                        <p class="mb-0 shrink-0 text-xs text-muted-foreground">公开状态</p>
                        <p class="min-w-0 truncate text-right font-medium">{{ viewingFile.is_public ? '公开' : '非公开' }}</p>
                    </div>
                </div>

                <div data-testid="cloud-storage-detail-path-row" class="space-y-2 sm:grid sm:grid-cols-[72px_minmax(0,1fr)_auto] sm:items-center sm:gap-3 sm:space-y-0">
                    <div class="flex items-center justify-between sm:contents">
                        <p class="text-xs font-bold opacity-70 uppercase">存储路径</p>
                        <Button variant="ghost" size="sm" class="h-7 text-xs sm:order-3" @click="copyText(viewingFile.path, '已复制文件路径')">
                            <Copy class="w-3.5 h-3.5 mr-1.5" /> 复制
                        </Button>
                    </div>
                    <div class="rounded-lg border border-border/50 bg-background/70 px-3 py-2 text-xs font-mono break-all sm:order-2 sm:truncate">{{ viewingFile.path }}</div>
                </div>

                <div v-if="viewingFile.hash" class="space-y-2 sm:grid sm:grid-cols-[72px_minmax(0,1fr)_auto] sm:items-center sm:gap-3 sm:space-y-0">
                    <div class="flex items-center justify-between sm:contents">
                        <p class="text-xs font-bold opacity-70 uppercase">文件哈希</p>
                        <Button variant="ghost" size="sm" class="h-7 text-xs sm:order-3" @click="copyText(viewingFile.hash, '已复制文件哈希')">
                            <Copy class="w-3.5 h-3.5 mr-1.5" /> 复制
                        </Button>
                    </div>
                    <div class="rounded-lg border border-border/50 bg-background/70 px-3 py-2 text-xs font-mono break-all sm:order-2 sm:truncate">{{ viewingFile.hash }}</div>
                </div>

                <div v-if="viewingFile.url" class="space-y-2 sm:grid sm:grid-cols-[72px_minmax(0,1fr)_auto] sm:items-center sm:gap-3 sm:space-y-0">
                    <div class="flex items-center justify-between sm:contents">
                        <p class="text-xs font-bold opacity-70 uppercase">访问链接</p>
                        <Button variant="ghost" size="sm" class="h-7 text-xs sm:order-3" @click="openFileUrl(viewingFile)">
                            <ExternalLink class="w-3.5 h-3.5 mr-1.5" /> 打开
                        </Button>
                    </div>
                    <div class="rounded-lg border border-border/50 bg-background/70 px-3 py-2 text-xs font-mono break-all sm:order-2 sm:truncate">{{ viewingFile.url }}</div>
                </div>

                <div data-testid="cloud-storage-detail-time-grid" class="text-xs text-muted-foreground space-y-1 sm:grid sm:grid-cols-2 sm:gap-6 sm:space-y-0 sm:border-t sm:border-border/60 sm:pt-2">
                    <p class="flex items-center justify-between gap-3"><span>创建时间</span><span class="text-right">{{ formatDateTime(viewingFile.created_at) }}</span></p>
                    <p class="flex items-center justify-between gap-3"><span>更新时间</span><span class="text-right">{{ formatDateTime(viewingFile.updated_at || viewingFile.created_at) }}</span></p>
                </div>
            </div>
            <DialogFooter class="sm:pt-0">
                <Button variant="outline" @click="exportMetadata(viewingFile)">
                    <Archive class="w-4 h-4 mr-1.5" /> 导出记录
                </Button>
                <Button variant="outline" @click="detailDialogOpen = false">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <Dialog :open="editDialogOpen" @update:open="v => editDialogOpen = v">
        <DialogContent data-testid="cloud-storage-edit-content" class="max-w-[620px] sm:max-w-[560px] sm:gap-3" v-if="viewingFile">
            <DialogHeader class="max-sm:space-y-0 sm:space-y-1">
                <DialogTitle class="flex items-center text-base font-semibold">
                    <Pencil class="w-5 h-5 mr-2 text-primary" />
                    编辑文件信息
                </DialogTitle>
                <DialogDescription data-testid="cloud-storage-edit-description" class="max-sm:hidden">调整文件名称和分类，不会修改实际文件内容。</DialogDescription>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 sm:overflow-visible sm:pr-0">
                <div data-testid="cloud-storage-edit-form-section" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:border-t sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-3">
                    <div data-testid="cloud-storage-edit-form-grid" class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_160px] sm:gap-3">
                        <div class="space-y-1.5">
                            <Label for="cloud-storage-edit-name" class="block text-xs font-bold opacity-70 uppercase">文件名称</Label>
                            <Input id="cloud-storage-edit-name" v-model="editingFile.name" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" placeholder="输入文件名称" />
                        </div>
                        <div class="space-y-1.5">
                            <Label id="cloud-storage-edit-category-label" for="cloud-storage-edit-category" class="block text-xs font-bold opacity-70 uppercase">文件分类</Label>
                            <Select id="cloud-storage-edit-category" v-model="editingFile.category">
                                <SelectTrigger id="cloud-storage-edit-category-trigger" aria-labelledby="cloud-storage-edit-category-label" :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="image">图片</SelectItem>
                                    <SelectItem value="document">文档</SelectItem>
                                    <SelectItem value="video">视频</SelectItem>
                                    <SelectItem value="audio">音频</SelectItem>
                                    <SelectItem value="other">其他</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                    </div>
                </div>
            </div>
            <DialogFooter data-testid="cloud-storage-edit-footer" class="sm:pt-0">
                <Button variant="outline" @click="editDialogOpen = false">取消</Button>
                <Button @click="saveFile">保存</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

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
                <DialogDescription class="sr-only">查看云文件功能说明</DialogDescription>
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

    <!-- 删除确认弹窗 -->
    <ConfirmDeleteDialog
        :open="deleteDialogOpen"
        :object-name="deletingFile?.name ?? ''"
        object-label="文件"
        :is-processing="deletingFileId !== ''"
        @update:open="v => deleteDialogOpen = v"
        @confirm="doDeleteFile"
    />
        </div>
</template>
