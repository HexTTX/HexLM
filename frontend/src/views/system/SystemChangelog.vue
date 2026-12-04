/******************************************************************************
 *  File: frontend/src/views/system/SystemChangelog.vue
 *  Description: Vue component SystemChangelog for SystemChangelog, with script setup and template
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
import { ref, onBeforeUnmount, onMounted, computed, nextTick } from 'vue';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.vue';
import {
    History, Rocket, Bug, Sparkles, AlertTriangle, ChevronDown, ChevronUp,
    Calendar, GitCommit, Loader2, RefreshCw, Plus, Trash2, PlusCircle,
    Eye, GripVertical, Zap, Lightbulb, Check, Shield
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import api from '@/lib/axios';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useToast } from '@/composables/useToast';
import { getErrorMessage, getLoadErrorMessage } from '@/utils/errors';
import type { Component } from 'vue';

const toast = useToast();
const { isCompactDesktopViewport, isWideDesktopViewport } = useAdminViewport();
const changelogScrollContainer = ref<HTMLElement | null>(null);
const changelogScrollbarWidth = ref(0);

const changelogContentStyle = computed(() =>
    changelogScrollbarWidth.value > 0 ? { marginRight: `-${changelogScrollbarWidth.value}px` } : undefined
);

function syncChangelogScrollbarWidth() {
    const container = changelogScrollContainer.value;
    changelogScrollbarWidth.value = container ? Math.max(0, container.offsetWidth - container.clientWidth) : 0;
}

const isRefreshing = ref(false);
const refreshChangelog = async () => {
    isRefreshing.value = true;
    const ok = await loadChangelog();
    isRefreshing.value = false;
    if (ok) {
        toast.success('更新日志已刷新');
    }
};

interface ChangeItem {
    type: 'feature' | 'fix' | 'improve' | 'breaking' | 'security' | 'perf' | 'refactor';
    desc: string;
}

interface VersionLog {
    id?: number;
    version: string;
    date: string;
    tag: 'latest' | 'stable' | 'beta' | null;
    changes: ChangeItem[];
}

interface ChangelogStatistics {
    total: number;
    feature: number;
    fix: number;
    improve: number;
}

const changelog = ref<VersionLog[]>([]);
const changelogStats = ref<ChangelogStatistics>({ total: 0, feature: 0, fix: 0, improve: 0 });
const loading = ref(false);
const hasMore = ref(true);
const page = ref(1);
const loadError = ref('');
const expandedVersions = ref<string[]>([]);

const expandLatestVersion = () => {
    const latestVersion = changelog.value[0]?.version;
    expandedVersions.value = latestVersion ? [latestVersion] : [];
};

const summarizeChangelogItems = (items: VersionLog[]): ChangelogStatistics => {
    const stats: ChangelogStatistics = { total: items.length, feature: 0, fix: 0, improve: 0 };
    for (const item of items) {
        for (const change of item.changes) {
            if (change.type === 'feature') stats.feature++;
            if (change.type === 'fix') stats.fix++;
            if (change.type === 'improve') stats.improve++;
        }
    }
    return stats;
};

const applyChangelogStats = (items: VersionLog[], responseStats?: Partial<ChangelogStatistics>) => {
    const fallbackStats = summarizeChangelogItems(items);
    if (responseStats && typeof responseStats.total === 'number') {
        changelogStats.value = {
            total: responseStats.total,
            feature: typeof responseStats.feature === 'number' ? responseStats.feature : fallbackStats.feature,
            fix: typeof responseStats.fix === 'number' ? responseStats.fix : fallbackStats.fix,
            improve: typeof responseStats.improve === 'number' ? responseStats.improve : fallbackStats.improve
        };
        return;
    }

    changelogStats.value = fallbackStats;
};

// 更新日志编辑仅在前端开发环境中开放。
const canManageChangelog = computed(() => import.meta.env.DEV);

// 加载更新日志
const loadChangelog = async (loadMore = false): Promise<boolean> => {
    const targetPage = loadMore ? page.value + 1 : 1;
    const hadCachedItems = changelog.value.length > 0;

    loading.value = true;
    loadError.value = '';
    try {
        const res = await api.get('system/changelog', { params: { page: targetPage } });
        const items = res.data.items || [];
        if (loadMore) {
            changelog.value.push(...items);
        } else {
            changelog.value = items;
            expandLatestVersion();
        }
        applyChangelogStats(changelog.value, res.data.stats);
        page.value = targetPage;
        hasMore.value = items.length >= 10;
        return true;
    } catch (err) {
        console.error('加载更新日志失败', err);
        loadError.value = getLoadErrorMessage('更新日志');
        if (loadMore) {
            toast.error('加载更早版本失败');
        } else if (hadCachedItems) {
            toast.error(loadError.value);
        }
        return false;
    } finally {
        loading.value = false;
        await nextTick();
        syncChangelogScrollbarWidth();
    }
};

const typeConfig: Record<string, { label: string; icon: Component; color: string; bg: string; border: string }> = {
    feature: { label: '新功能', icon: Sparkles, color: 'text-green-500', bg: 'bg-green-500/10', border: 'border-green-500/30' },
    fix: { label: '修复', icon: Bug, color: 'text-blue-500', bg: 'bg-blue-500/10', border: 'border-blue-500/30' },
    improve: { label: '优化', icon: Rocket, color: 'text-purple-500', bg: 'bg-purple-500/10', border: 'border-purple-500/30' },
    breaking: { label: '破坏性', icon: AlertTriangle, color: 'text-red-500', bg: 'bg-red-500/10', border: 'border-red-500/30' },
    security: { label: '安全', icon: Shield, color: 'text-amber-500', bg: 'bg-amber-500/10', border: 'border-amber-500/30' },
    perf: { label: '性能', icon: Zap, color: 'text-orange-500', bg: 'bg-orange-500/10', border: 'border-orange-500/30' },
    refactor: { label: '重构', icon: GitCommit, color: 'text-cyan-500', bg: 'bg-cyan-500/10', border: 'border-cyan-500/30' }
};

const fallbackTypeConfig = { label: '其他', icon: GitCommit, color: 'text-muted-foreground', bg: 'bg-muted', border: 'border-border' };
const getTypeConfig = (type: string) => typeConfig[type] ?? fallbackTypeConfig;

const tagConfig: Record<string, { label: string; color: string; bg: string }> = {
    latest: { label: '最新', color: 'text-green-500', bg: 'bg-green-500/10' },
    stable: { label: '稳定', color: 'text-blue-500', bg: 'bg-blue-500/10' },
    beta: { label: '测试', color: 'text-amber-500', bg: 'bg-amber-500/10' }
};

const getDisplayTag = (log: VersionLog, index: number) => {
    if (log.tag === 'latest' && index > 0) return 'stable';
    return log.tag;
};

const hasDisplayTag = (log: VersionLog, index: number) => Boolean(getDisplayTag(log, index));
const getDisplayTagClass = (log: VersionLog, index: number) => {
    const tag = getDisplayTag(log, index) || '';
    const config = tagConfig[tag];
    return cn('shrink-0 text-[10px]', config?.bg || '', config?.color || '');
};
const getDisplayTagLabel = (log: VersionLog, index: number) => {
    const tag = getDisplayTag(log, index) || '';
    return tagConfig[tag]?.label || tag;
};

const toggleVersion = (version: string) => {
    expandedVersions.value = expandedVersions.value.includes(version) ? [] : [version];
};

// ========== 发布日志弹窗 ==========
const publishDialogOpen = ref(false);
const publishing = ref(false);
const publishForm = ref({
    version: '',
    date: new Date().toISOString().split('T')[0],
    tag: '' as string,
    changes: [{ type: 'feature' as ChangeItem['type'], desc: '' }]
});

// 计算建议的下一个版本号
const suggestedVersion = computed(() => {
    if (changelog.value.length === 0) return '1.0.0';
    const latestEntry = changelog.value[0];
    if (!latestEntry) return '1.0.0';
    const latest = latestEntry.version;
    const parts = latest.split('.').map(Number);
    if (parts.length === 3 && parts[2] !== undefined) {
        parts[2] += 1; // 递增补丁版本
        const newVersion = parts.join('.');
        // 检查新版本号是否已存在
        if (changelog.value.some(l => l.version === newVersion)) {
            // 如果已存在，继续递增
            parts[2] += 1;
            return parts.join('.');
        }
        return newVersion;
    }
    return '';
});

// 版本号验证
const versionError = computed(() => {
    if (!publishForm.value.version) return '';
    const pattern = /^\d+\.\d+\.\d+$/;
    if (!pattern.test(publishForm.value.version)) {
        return '格式应为 x.y.z';
    }
    // 检查是否已存在
    if (changelog.value.some(l => l.version === publishForm.value.version)) {
        return '版本已存在';
    }
    return '';
});

// 有效的更新内容数量
const validChangesCount = computed(() => {
    return publishForm.value.changes.filter(c => c.desc.trim()).length;
});

// 预览数据
const previewData = computed(() => ({
    version: publishForm.value.version || suggestedVersion.value,
    date: publishForm.value.date,
    tag: publishForm.value.tag === 'none' ? null : (publishForm.value.tag || null),
    changes: publishForm.value.changes.filter(c => c.desc.trim())
}));

// 是否可以发布
const canPublish = computed(() => {
    return publishForm.value.version &&
           !versionError.value &&
           validChangesCount.value > 0;
});

const openPublishDialog = () => {
    publishForm.value = {
        version: suggestedVersion.value,
        date: new Date().toISOString().split('T')[0],
        tag: 'none',
        changes: [{ type: 'feature', desc: '' }]
    };
    publishDialogOpen.value = true;
};

const addChangeItem = (type: ChangeItem['type'] = 'feature') => {
    publishForm.value.changes.push({ type, desc: '' });
    // 自动聚焦到新添加的输入框
    setTimeout(() => {
        const inputs = document.querySelectorAll('.change-input');
        const lastInput = inputs[inputs.length - 1] as HTMLInputElement;
        lastInput?.focus();
    }, 50);
};

const removeChangeItem = (index: number) => {
    if (publishForm.value.changes.length > 1) {
        publishForm.value.changes.splice(index, 1);
    }
};

// 快捷添加指定类型
const quickAddType = (type: ChangeItem['type']) => {
    addChangeItem(type);
};

// 处理输入框回车
const handleInputKeydown = (e: KeyboardEvent, index: number) => {
    if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault();
        // 如果当前行有内容，添加新行
        const currentChange = publishForm.value.changes[index];
        if (currentChange?.desc.trim()) {
            addChangeItem(currentChange.type);
        }
    }
};

// 拖拽排序
const dragIndex = ref<number | null>(null);
const dragOverIndex = ref<number | null>(null);

const onDragStart = (index: number) => {
    dragIndex.value = index;
};

const onDragOver = (e: DragEvent, index: number) => {
    e.preventDefault();
    dragOverIndex.value = index;
};

const onDrop = (index: number) => {
    if (dragIndex.value !== null && dragIndex.value !== index) {
        const item = publishForm.value.changes.splice(dragIndex.value, 1)[0];
        if (!item) {
            dragOverIndex.value = null;
            dragIndex.value = null;
            return;
        }
        publishForm.value.changes.splice(index, 0, item);
    }
    dragIndex.value = null;
    dragOverIndex.value = null;
};

const onDragEnd = () => {
    dragIndex.value = null;
    dragOverIndex.value = null;
};

const handlePublish = async () => {
    if (!canPublish.value) {
        if (!publishForm.value.version) {
            toast.warning('请输入版本号');
        } else if (versionError.value) {
            toast.warning(versionError.value);
        } else if (validChangesCount.value === 0) {
            toast.warning('请至少添加一条更新内容');
        }
        return;
    }

    publishing.value = true;
    try {
        const tagValue = publishForm.value.tag === 'none' ? null : (publishForm.value.tag || null);
        await api.post('system/changelog', {
            version: publishForm.value.version,
            date: publishForm.value.date,
            tag: tagValue,
            changes: publishForm.value.changes.filter(c => c.desc.trim())
        });
        toast.success('发布成功');
        publishDialogOpen.value = false;
        loadChangelog();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '发布失败'));
    } finally {
        publishing.value = false;
    }
};

onMounted(() => {
    window.addEventListener('resize', syncChangelogScrollbarWidth);
    loadChangelog();
});

onBeforeUnmount(() => {
    window.removeEventListener('resize', syncChangelogScrollbarWidth);
});

const deleteDialogOpen = ref(false);
const changelogToDelete = ref<VersionLog | null>(null);
const deletingChangelog = ref(false);

const openDeleteDialog = (log: VersionLog) => {
    if (!log.id) return;
    changelogToDelete.value = log;
    deleteDialogOpen.value = true;
};

const closeDeleteDialog = () => {
    deleteDialogOpen.value = false;
    changelogToDelete.value = null;
};

// 删除日志
const handleDelete = async () => {
    const log = changelogToDelete.value;
    if (!log?.id) return;
    deletingChangelog.value = true;
    try {
        await api.delete(`/system/changelog/${log.id}`);
        toast.deleted('删除成功');
        closeDeleteDialog();
        loadChangelog();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败'));
    } finally {
        deletingChangelog.value = false;
    }
};
</script>

<template>
    <!-- Teleport 页面操作到 MainLayout（defer 等待目标渲染） -->
    <Teleport to="#page-header-actions" defer>
        <Button
            v-if="canManageChangelog && isWideDesktopViewport"
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs xl:inline-flex"
            @click="openPublishDialog"
        >
            <Plus class="w-3.5 h-3.5 mr-1.5" /> 发布日志
        </Button>
    </Teleport>

    <CompactDesktopRefreshButton
        data-testid="system-changelog-header-refresh"
        label="刷新更新日志"
        :loading="isRefreshing"
        @refresh="refreshChangelog"
    />

    <Teleport to="#page-header-actions" defer>
        <Button
            v-if="isWideDesktopViewport"
            size="sm"
            variant="outline"
            class="app-control-panel hidden h-8 text-xs xl:inline-flex"
            data-testid="system-changelog-refresh"
            :disabled="isRefreshing"
            @click="refreshChangelog"
        >
            <RefreshCw :class="cn('w-3.5 h-3.5 mr-1.5', isRefreshing && 'animate-spin')" /> 刷新
        </Button>
    </Teleport>

    <Teleport v-if="isCompactDesktopViewport && canManageChangelog" to="#page-footer-actions" defer>
        <div class="flex w-full items-center justify-start">
            <Button
                size="sm"
                class="h-8 text-xs"
                @click="openPublishDialog"
            >
                <Plus class="w-3.5 h-3.5 mr-1.5" /> 发布日志
            </Button>
        </div>
    </Teleport>

    <div ref="changelogScrollContainer" data-testid="system-changelog-page" class="flex-1 overflow-x-hidden overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
        <!-- 让内容面板覆盖非叠加滚动条预留的宽度，与头部操作区保持同一右边界。 -->
        <div data-testid="system-changelog-content" :style="changelogContentStyle" class="space-y-3 md:space-y-4">
            <!-- 统计 -->
        <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
            <Card class="app-content-panel shadow-none border-muted">
                <CardContent class="p-2.5 text-center md:p-3" data-testid="changelog-stat-total">
                    <p class="font-mono text-xl font-bold tabular-nums text-primary md:text-2xl">{{ changelogStats.total }}</p>
                    <p class="text-[10px] text-muted-foreground">版本总数</p>
                </CardContent>
            </Card>
            <Card class="app-content-panel shadow-none border-muted border-green-500/20">
                <CardContent class="p-2.5 text-center md:p-3" data-testid="changelog-stat-feature">
                    <p class="font-mono text-xl font-bold tabular-nums text-green-600 md:text-2xl">
                        {{ changelogStats.feature }}
                    </p>
                    <p class="text-[10px] text-muted-foreground">新功能</p>
                </CardContent>
            </Card>
            <Card class="app-content-panel shadow-none border-muted border-blue-500/20">
                <CardContent class="p-2.5 text-center md:p-3" data-testid="changelog-stat-fix">
                    <p class="font-mono text-xl font-bold tabular-nums text-blue-600 md:text-2xl">
                        {{ changelogStats.fix }}
                    </p>
                    <p class="text-[10px] text-muted-foreground">问题修复</p>
                </CardContent>
            </Card>
            <Card class="app-content-panel shadow-none border-muted border-purple-500/20">
                <CardContent class="p-2.5 text-center md:p-3" data-testid="changelog-stat-improve">
                    <p class="font-mono text-xl font-bold tabular-nums text-purple-600 md:text-2xl">
                        {{ changelogStats.improve }}
                    </p>
                    <p class="text-[10px] text-muted-foreground">性能优化</p>
                </CardContent>
            </Card>
        </div>

        <div v-if="loadError && changelog.length > 0" class="py-1">
            <StaleDataAlert
                title="当前显示的是上次成功加载的数据"
                :message="loadError"
                @retry="loadChangelog()"
            />
        </div>

        <!-- 版本列表 -->
        <div v-if="changelog.length > 0" class="space-y-3 py-1">
            <Card
                v-for="(log, index) in changelog"
                :key="log.version"
                :data-testid="`changelog-version-card-${log.version}`"
                class="app-content-panel overflow-hidden shadow-none border-muted transition-all duration-200 cursor-pointer hover:border-primary/30 md:hover:scale-[1.01]"
            >
                <CardContent class="p-0">
                    <button
                        @click="toggleVersion(log.version)"
                        :data-testid="`changelog-version-toggle-${log.version}`"
                        class="w-full p-3 flex flex-col gap-3 hover:bg-muted/30 transition-colors md:flex-row md:items-center md:justify-between md:p-4"
                    >
                        <div
                            class="flex w-full items-center justify-between gap-3 md:w-auto md:justify-start md:space-x-3"
                            :data-testid="`changelog-version-primary-${log.version}`"
                        >
                            <div class="flex items-center space-x-2">
                                <GitCommit class="w-4 h-4 text-primary" />
                                <span class="font-mono text-base font-semibold tabular-nums">v{{ log.version }}</span>
                                <Badge v-if="hasDisplayTag(log, index)" :class="cn('whitespace-nowrap', getDisplayTagClass(log, index))">
                                    {{ getDisplayTagLabel(log, index) }}
                                </Badge>
                            </div>
                            <div class="flex items-center gap-2 font-mono text-xs tabular-nums text-muted-foreground md:hidden">
                                <Calendar class="w-3 h-3" />
                                <span>{{ log.date }}</span>
                                <component :is="expandedVersions.includes(log.version) ? ChevronUp : ChevronDown"
                                    class="w-4 h-4" />
                            </div>
                        </div>
                        <div
                            class="flex w-full items-center justify-between gap-3 md:w-auto md:justify-end md:space-x-4"
                            :data-testid="`changelog-version-meta-${log.version}`"
                        >
                            <div
                                class="order-3 flex min-w-0 flex-1 items-center gap-1 md:order-none md:flex-none md:space-x-1"
                                :data-testid="`changelog-version-badges-${log.version}`"
                            >
                                <Badge v-for="type in ['feature', 'fix', 'improve', 'breaking']" :key="type"
                                    v-show="log.changes.some(c => c.type === type)"
                                    :class="cn('shrink-0 font-mono text-[8px] tabular-nums px-1', typeConfig[type]?.bg || '', typeConfig[type]?.color || '')">
                                    {{ log.changes.filter(c => c.type === type).length }}
                                </Badge>
                            </div>
                            <div class="hidden items-center space-x-1 font-mono text-xs tabular-nums text-muted-foreground md:flex">
                                <Calendar class="w-3 h-3" />
                                <span>{{ log.date }}</span>
                            </div>
                            <!-- 开发环境：删除按钮 -->
                            <TooltipButton v-if="canManageChangelog && log.id" label="删除日志" variant="ghost" size="icon" class="h-7 w-7 text-destructive"
                                @click.stop="openDeleteDialog(log)">
                                <Trash2 class="w-3.5 h-3.5" />
                            </TooltipButton>
                            <component :is="expandedVersions.includes(log.version) ? ChevronUp : ChevronDown"
                                class="hidden w-4 h-4 text-muted-foreground md:block" />
                        </div>
                    </button>

                    <Transition name="collapse-panel-fade">
                    <div
                        v-if="expandedVersions.includes(log.version)"
                        class="collapse-panel-transition collapse-panel-fade px-4 pb-4 border-t"
                        :data-testid="`changelog-version-${log.version}`"
                    >
                        <div class="pt-4 space-y-2">
                            <div v-for="(change, idx) in log.changes" :key="idx"
                                :data-testid="`changelog-change-${log.version}-${idx}`"
                                class="flex flex-col items-start gap-2 p-2 rounded-lg hover:bg-muted/30 transition-colors md:grid md:grid-cols-[80px_minmax(0,1fr)] md:gap-3">
                                <Badge :class="cn('whitespace-nowrap text-[10px] shrink-0', getTypeConfig(change.type).bg, getTypeConfig(change.type).color)">
                                    <component :is="getTypeConfig(change.type).icon" class="w-3 h-3 mr-1" />
                                    {{ getTypeConfig(change.type).label || change.type }}
                                </Badge>
                                <span class="text-sm">{{ change.desc }}</span>
                            </div>
                        </div>
                    </div>
                    </Transition>
                </CardContent>
            </Card>
        </div>

        <!-- 加载更多 -->
        <div v-if="hasMore" class="text-center py-4">
            <Button variant="outline" class="text-xs" :disabled="loading" @click="loadChangelog(true)">
                <Loader2 v-if="loading" class="w-3 h-3 mr-1.5 animate-spin" />
                加载更早版本
            </Button>
        </div>

        <!-- 加载中 -->
        <ListLoadingState v-if="loading && changelog.length === 0" message="加载中..." />

        <!-- 加载失败 -->
        <div v-else-if="loadError && changelog.length === 0" class="py-12">
            <ListErrorState
                title="更新日志暂时不可用"
                :message="loadError"
                @retry="loadChangelog()"
            />
        </div>

        <!-- 暂无数据 -->
            <ListEmptyState v-else-if="!loading && changelog.length === 0" :icon="History" message="暂无更新日志" compact />
        </div>
    </div>

    <!-- 删除确认弹窗 -->
    <ConfirmDeleteDialog
        :open="deleteDialogOpen"
        :object-name="changelogToDelete?.version ?? ''"
        object-label="更新日志"
        :is-processing="deletingChangelog"
        @update:open="v => !v && closeDeleteDialog()"
        @confirm="handleDelete"
    />

    <!-- 发布日志弹窗 -->
    <Dialog :open="publishDialogOpen" @update:open="v => publishDialogOpen = v">
        <DialogContent data-testid="changelog-publish-dialog" :show-close="false" class="max-w-2xl max-h-[85vh] overflow-hidden flex flex-col sm:gap-2">
            <DialogHeaderRow test-id="changelog-publish" :icon="GitCommit" title="发布更新日志" description="填写版本信息和更新内容，支持拖拽排序、回车快速添加" class="flex-shrink-0 pr-1" />

            <div class="flex-1 overflow-y-auto space-y-4 pr-1">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <div class="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                        <div class="space-y-1.5">
                            <Label for="changelog-version" class="block text-xs font-medium text-muted-foreground">版本号</Label>
                            <div class="relative">
                                <Input
                                    id="changelog-version"
                                    v-model="publishForm.version"
                                    :placeholder="suggestedVersion"
                                    :class="cn('app-control-panel h-9 w-full min-w-0 rounded-md font-mono tabular-nums sm:h-8', versionError && 'border-red-500 focus-visible:ring-red-500')"
                                />
                                <Check v-if="publishForm.version && !versionError" class="absolute right-2.5 top-1/2 -translate-y-1/2 w-4 h-4 text-green-500" />
                            </div>
                            <p v-if="versionError" class="text-[10px] text-red-500">{{ versionError }}</p>
                            <p v-else-if="!publishForm.version" class="font-mono text-[10px] tabular-nums text-muted-foreground">建议: {{ suggestedVersion }}</p>
                        </div>
                        <div class="space-y-1.5">
                            <Label for="changelog-date" class="block text-xs font-medium text-muted-foreground">发布日期</Label>
                            <Input id="changelog-date" v-model="publishForm.date" type="date" :class="['changelog-date-input h-9 w-full min-w-0 rounded-md font-mono tabular-nums sm:h-8', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="changelog-tag" class="block text-xs font-medium text-muted-foreground">版本标签</Label>
                            <Select id="changelog-tag" v-model="publishForm.tag">
                                <SelectTrigger :class="['h-9 w-full min-w-0 sm:h-8 sm:py-0', dialogSelectTriggerClass]"><SelectValue placeholder="无标签" /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="none">无标签</SelectItem>
                                    <SelectItem value="latest">
                                        <span class="flex items-center"><span class="w-2 h-2 rounded-full bg-green-500 mr-2"></span>最新</span>
                                    </SelectItem>
                                    <SelectItem value="stable">
                                        <span class="flex items-center"><span class="w-2 h-2 rounded-full bg-blue-500 mr-2"></span>稳定</span>
                                    </SelectItem>
                                    <SelectItem value="beta">
                                        <span class="flex items-center"><span class="w-2 h-2 rounded-full bg-amber-500 mr-2"></span>测试</span>
                                    </SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        基础信息
                    </span>
                </div>

                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 space-y-3">
                    <div class="flex items-center pl-8">
                        <div class="flex flex-wrap items-center gap-1">
                            <button
                                v-for="(config, type) in typeConfig" :key="type"
                                @click="quickAddType(type as ChangeItem['type'])"
                                :class="cn(
                                    'flex items-center gap-1 px-2 py-1 rounded-md text-[10px] font-medium transition-all',
                                    'border hover:scale-105',
                                    config.bg, config.color, config.border
                                )"
                            >
                                <component :is="config.icon" class="w-3 h-3" />
                                {{ config.label }}
                            </button>
                        </div>
                    </div>

                    <!-- 更新条目列表 -->
                    <div class="space-y-2 max-h-[200px] overflow-y-auto">
                        <div
                            v-for="(item, index) in publishForm.changes" :key="index"
                            draggable="true"
                            @dragstart="onDragStart(index)"
                            @dragover="(e: DragEvent) => onDragOver(e, index)"
                            @drop="onDrop(index)"
                            @dragend="onDragEnd"
                            :class="cn(
                                'flex items-center gap-2 p-2 rounded-lg border transition-all',
                                'hover:bg-background/70',
                                dragOverIndex === index && dragIndex !== index && 'border-primary border-dashed bg-primary/5',
                                dragIndex === index && 'opacity-50'
                            )"
                        >
                            <!-- 拖拽手柄 -->
                            <GripVertical class="w-4 h-4 text-muted-foreground/50 cursor-grab active:cursor-grabbing flex-shrink-0" />

                            <!-- 类型选择器 -->
                            <TooltipProvider>
                                <Tooltip>
                                    <TooltipTrigger as-child>
                                        <button
                                            @click="item.type = ({ feature: 'fix', fix: 'improve', improve: 'perf', perf: 'security', security: 'refactor', refactor: 'breaking', breaking: 'feature' } as const)[item.type]"
                                            :class="cn(
                                                'flex items-center gap-1 px-2 py-1 rounded text-[10px] font-medium transition-all flex-shrink-0',
                                                'border hover:scale-105',
                                                getTypeConfig(item.type).bg, getTypeConfig(item.type).color, getTypeConfig(item.type).border
                                            )"
                                            :aria-label="getTypeConfig(item.type).label || item.type"
                                            data-testid="changelog-change-type-button"
                                        >
                                            <component :is="getTypeConfig(item.type).icon" class="w-3 h-3" />
                                            {{ getTypeConfig(item.type).label || item.type }}
                                        </button>
                                    </TooltipTrigger>
                                    <TooltipContent side="bottom" class="text-xs">点击切换类型</TooltipContent>
                                </Tooltip>
                            </TooltipProvider>

                            <!-- 内容输入 -->
                            <Label :for="`changelog-change-${index}`" class="sr-only">更新内容 {{ index + 1 }}</Label>
                            <Input
                                :id="`changelog-change-${index}`"
                                v-model="item.desc"
                                placeholder="输入更新内容，按 Enter 添加新行..."
                                :class="['h-9 flex-1 change-input rounded-md sm:h-8', dialogInputClass]"
                                @keydown="(e: KeyboardEvent) => handleInputKeydown(e, index)"
                            />

                            <!-- 删除按钮 -->
                            <TooltipButton
                                v-if="publishForm.changes.length > 1"
                                label="删除更新条目"
                                variant="ghost" size="icon"
                                class="h-9 w-9 text-muted-foreground hover:text-destructive flex-shrink-0 sm:h-8 sm:w-8"
                                @click="removeChangeItem(index)"
                            >
                                <Trash2 class="w-4 h-4" />
                            </TooltipButton>
                        </div>
                    </div>

                    <!-- 添加按钮 -->
                    <button
                        type="button"
                        class="w-full h-8 text-xs border border-dashed border-border rounded-md flex items-center justify-center gap-1.5 hover:bg-background/70 transition-colors text-muted-foreground hover:text-foreground"
                        @click="addChangeItem('feature')"
                    >
                        <PlusCircle class="w-3.5 h-3.5" /> 添加更新条目
                    </button>
                    <span class="pointer-events-none absolute right-3 top-2 !mt-0 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        更新内容
                    </span>
                </div>

                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 space-y-3">
                    <p data-testid="changelog-preview-heading" class="text-xs font-medium text-muted-foreground flex items-center">
                        <Eye class="w-3 h-3 mr-1.5" /> 发布预览
                    </p>
                    <Card class="shadow-none border-muted">
                        <CardContent class="p-3">
                            <div class="flex items-center space-x-3 mb-3">
                                <GitCommit class="w-4 h-4 text-primary" />
                                <span class="font-bold">v{{ previewData.version || '?.?.?' }}</span>
                                <Badge v-if="previewData.tag" :class="cn('text-[10px]', tagConfig[previewData.tag]?.bg, tagConfig[previewData.tag]?.color)">
                                    {{ tagConfig[previewData.tag]?.label }}
                                </Badge>
                                <span class="text-xs text-muted-foreground ml-auto">{{ previewData.date }}</span>
                            </div>
                            <div v-if="previewData.changes.length > 0" class="space-y-1.5">
                                <div v-for="(change, idx) in previewData.changes" :key="idx" class="flex items-start space-x-2">
                                    <Badge :class="cn('text-[10px] shrink-0', getTypeConfig(change.type).bg, getTypeConfig(change.type).color)">
                                        <component :is="getTypeConfig(change.type).icon" class="w-3 h-3 mr-1" />
                                        {{ getTypeConfig(change.type).label || change.type }}
                                    </Badge>
                                    <span class="text-sm">{{ change.desc }}</span>
                                </div>
                            </div>
                            <div v-else class="text-center py-4 text-muted-foreground text-sm">
                                暂无更新内容
                            </div>
                        </CardContent>
                    </Card>
                    <span class="pointer-events-none absolute right-3 top-2 !mt-0 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400">
                        发布预览
                    </span>
                </div>
            </div>

            <DialogFooter data-testid="changelog-publish-footer" class="flex-shrink-0 pt-4 border-t mt-4 sm:mt-0 sm:pt-2">
                <div class="flex items-center justify-between w-full">
                    <p class="text-xs text-muted-foreground">
                        <Lightbulb class="w-3 h-3 inline mr-1 text-amber-400/60" />
                        <span class="max-sm:hidden">点击类型标签可快速切换类型</span>
                        <span class="sm:hidden">点标签可切换类型</span>
                    </p>
                    <div class="flex items-center gap-2">
                        <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="publishDialogOpen = false">取消</Button>
                        <Button class="sm:h-8 sm:px-3 sm:py-0" @click="handlePublish" :disabled="publishing || !canPublish">
                            <Loader2 v-if="publishing" class="w-4 h-4 mr-1.5 animate-spin" />
                            <Check v-else class="w-4 h-4 mr-1.5" />
                            发布 v{{ publishForm.version || suggestedVersion }}
                        </Button>
                    </div>
                </div>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>

<style>
input.changelog-date-input[type="date"] {
    color-scheme: light dark;
}

input.changelog-date-input[type="date"]::-webkit-calendar-picker-indicator {
    cursor: pointer;
    opacity: 0.72;
}

input.changelog-date-input[type="date"]::-webkit-calendar-picker-indicator:hover {
    opacity: 1;
}

</style>
