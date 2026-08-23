/******************************************************************************
 *  File: frontend/src/views/docs/DocsSdk.vue
 *  Description: Vue component DocsSdk for DocsSdk, with script setup and template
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
import { ref, onMounted, computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import {
    Package, Download, Github, FileCode, CheckCircle, ExternalLink,
    Code2, Terminal, Braces, Hash, Gem, Loader2, Copy, AlertCircle, RefreshCw
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { useToast } from '@/composables/useToast';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { docsApi } from '@/lib/axios';
import { getLoadErrorMessage } from '@/utils/errors';
import type { Component } from 'vue';
import { useMediaQuery } from '@vueuse/core';

const toast = useToast();
const route = useRoute();
const router = useRouter();
const { isCompactDesktopViewport } = useAdminViewport();
const isMobileViewport = useMediaQuery('(max-width: 639px)');
const docsSdkScrollbarAlignment = useScrollbarContentAlignment();

interface SdkItem {
    id: string;
    name: string;
    language: string;
    icon: string;
    version: string;
    size: string;
    updated: string;
    features: string[];
    download_url: string;
    github_url: string;
    doc_url: string;
    color: string;
    bg: string;
}

interface InstallCommand {
    language: string;
    command: string;
}

interface ChangelogItem {
    tag: string;
    sdk: string;
    version: string;
    desc: string;
    date: string;
}

// 图标映射
const iconMap: Record<string, Component> = {
    Hash,
    Braces,
    Code2,
    Terminal,
    FileCode,
    Gem
};

// 数据
const loading = ref(true);
const isRefreshing = ref(false);
const loadError = ref('');
const sdkList = ref<SdkItem[]>([]);
const installCommands = ref<InstallCommand[]>([]);
const changelog = ref<ChangelogItem[]>([]);

const hasSdkDocContent = computed(() =>
    sdkList.value.length > 0 || installCommands.value.length > 0 || changelog.value.length > 0
);

// 获取 SDK 文档
async function fetchSdkDocs(refresh = false) {
    const hadCachedContent = hasSdkDocContent.value;
    if (refresh && hadCachedContent) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
    }
    loadError.value = '';
    try {
        const res = await docsApi.get('/sdk');
        if (res.data) {
            sdkList.value = res.data.sdk_list || [];
            installCommands.value = res.data.install_commands || [];
            changelog.value = res.data.changelog || [];
        }
        return true;
    } catch (error) {
        console.error('获取 SDK 文档失败:', error);
        loadError.value = getLoadErrorMessage('SDK 文档');
        if (refresh && hadCachedContent) {
            toast.error(loadError.value);
        }
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
}

async function refreshSdkDocs() {
    const ok = await fetchSdkDocs(true);
    if (ok) {
        toast.success('SDK 文档已刷新');
    }
}

const totalSdks = computed(() => sdkList.value.length);
const selectedSdkId = computed(() => {
    const id = route.params.id;
    return typeof id === 'string' ? id : '';
});
const displayedSdkList = computed(() => {
    if (!selectedSdkId.value) {
        return sdkList.value;
    }

    const selected = sdkList.value.find(item => item.id === selectedSdkId.value);
    if (!selected) {
        return sdkList.value;
    }

    return [
        selected,
        ...sdkList.value.filter(item => item.id !== selected.id),
    ];
});
const selectedSdkName = computed(() => {
    const selected = sdkList.value.find(item => item.id === selectedSdkId.value);
    return selected?.name || '';
});
const missingSelectedSdk = computed(() =>
    !!selectedSdkId.value && sdkList.value.length > 0 && !selectedSdkName.value
);
const hasDownload = (sdk: SdkItem) => !!sdk.download_url;

const downloadSdk = (sdk: SdkItem) => {
    if (!sdk.download_url) {
        toast.warning('当前未提供可下载的 SDK 文件');
        return;
    }

    window.open(sdk.download_url, '_blank', 'noopener,noreferrer');
};

const openSdkDocs = (sdk: SdkItem) => {
    router.push(sdk.doc_url || `/docs/sdk/${sdk.id}`);
};

const copyCommand = (command: string) => {
    navigator.clipboard.writeText(command);
    toast.success('已复制');
};

onMounted(() => {
    fetchSdkDocs();
});
</script>

<template>
    <div :ref="docsSdkScrollbarAlignment.setScrollContainer" data-testid="docs-sdk-page" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
        <div :ref="docsSdkScrollbarAlignment.setContentContainer" data-testid="docs-sdk-content" class="space-y-3 md:space-y-4">
        <CompactDesktopRefreshButton
            data-testid="docs-sdk-header-refresh"
            label="刷新 SDK 文档"
            :loading="isRefreshing"
            @refresh="refreshSdkDocs"
        >
            <Button
                v-if="isMobileViewport"
                data-testid="docs-sdk-mobile-refresh-button"
                variant="outline"
                size="sm"
                class="h-8 text-xs"
                :disabled="isRefreshing"
                @click="refreshSdkDocs"
            >
                <RefreshCw class="mr-1.5 h-3.5 w-3.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <!-- 加载状态 -->
        <div v-if="loading" class="flex-1 flex items-center justify-center py-20">
            <Loader2 class="w-8 h-8 animate-spin text-muted-foreground" />
        </div>

        <div v-else-if="loadError && !hasSdkDocContent" class="py-12">
            <ListErrorState
                title="SDK 文档暂时不可用"
                :message="loadError"
                @retry="fetchSdkDocs"
            />
        </div>

        <template v-else>
            <!-- 说明 -->
            <Card class="app-content-panel shadow-none border-primary/20">
                <CardContent class="p-4">
                    <div data-testid="docs-sdk-summary-row" class="flex items-start gap-3 sm:items-start">
                        <FileCode class="w-5 h-5 text-primary mt-0.5 shrink-0" />
                        <div class="min-w-0 flex-1">
                            <div class="flex items-start justify-between mb-1 gap-3">
                                <div data-testid="docs-sdk-summary-heading" class="flex min-w-0 flex-wrap items-center gap-2">
                                    <h3 class="font-bold">多语言 SDK 支持</h3>
                                    <Badge variant="secondary" class="text-[10px]">{{ totalSdks }} 个 SDK</Badge>
                                    <Badge v-if="selectedSdkName" class="text-[10px] bg-primary/10 text-primary">
                                        当前查看 {{ selectedSdkName }}
                                    </Badge>
                                </div>
                                <Button
                                    v-if="!isCompactDesktopViewport && !isMobileViewport"
                                    data-testid="docs-sdk-refresh-button"
                                    variant="outline"
                                    size="sm"
                                    class="app-control-panel h-8 w-8 shrink-0 px-0 text-xs sm:w-auto sm:px-3"
                                    :disabled="isRefreshing"
                                    @click="refreshSdkDocs"
                                >
                                    <RefreshCw class="w-3.5 h-3.5 sm:mr-1.5" :class="{ 'animate-spin': isRefreshing }" />
                                    <span data-testid="docs-sdk-refresh-label" class="hidden sm:inline">刷新</span>
                                </Button>
                            </div>
                            <p class="text-sm text-muted-foreground">
                                我们提供多种主流编程语言的 SDK，封装了授权验证、卡密激活、云端存储等核心功能。
                                选择适合您项目的 SDK，按照文档快速集成。
                            </p>
                        </div>
                    </div>
                </CardContent>
            </Card>

            <StaleDataAlert
                v-if="loadError && hasSdkDocContent"
                title="当前显示的是上次成功加载的 SDK 文档"
                :message="loadError"
                @retry="refreshSdkDocs"
            />

            <Card v-if="missingSelectedSdk" class="shadow-none border-amber-500/30 bg-amber-500/5">
                <CardContent class="p-4 flex items-start space-x-3">
                    <AlertCircle class="w-5 h-5 text-amber-500 mt-0.5 shrink-0" />
                    <div class="space-y-1">
                        <p class="text-sm font-medium">未找到对应的 SDK 文档</p>
                        <p class="text-xs text-muted-foreground">
                            当前路径 <code class="font-mono">{{ selectedSdkId }}</code> 不存在，已切换为 SDK 总览列表。
                        </p>
                    </div>
                </CardContent>
            </Card>

            <!-- SDK列表 -->
            <ListEmptyState v-if="displayedSdkList.length === 0" :icon="Package" message="暂无可用 SDK" />
            <div v-else data-testid="docs-sdk-list-grid" class="grid grid-cols-1 gap-3 md:grid-cols-2 md:gap-4">
                <Card
                    v-for="sdk in displayedSdkList"
                    :key="sdk.id"
                    :class="cn(
                        'app-content-panel shadow-none transition-all',
                        selectedSdkId === sdk.id ? 'border-primary ring-1 ring-primary/20' : 'border-muted hover:border-primary/30'
                    )">
                    <CardContent class="p-4">
                        <div data-testid="docs-sdk-card-header" class="flex min-w-0 items-start justify-between gap-3 mb-4">
                            <div class="flex min-w-0 items-center gap-3">
                                <div :class="cn('shrink-0 p-2.5 rounded-xl', sdk.bg)">
                                    <component :is="iconMap[sdk.icon] || Package" :class="cn('w-6 h-6', sdk.color)" />
                                </div>
                                <div data-testid="docs-sdk-card-title" class="min-w-0">
                                    <h3 class="truncate font-bold">{{ sdk.name }}</h3>
                                    <p class="truncate text-xs text-muted-foreground">{{ sdk.language }}</p>
                                </div>
                            </div>
                            <Badge variant="secondary" class="shrink-0 text-[10px]">v{{ sdk.version }}</Badge>
                        </div>

                        <div class="flex flex-wrap gap-1.5 mb-4">
                            <div v-for="feature in sdk.features" :key="feature"
                                class="flex min-w-0 items-center gap-1 text-xs text-muted-foreground">
                                <CheckCircle class="w-3 h-3 shrink-0 text-green-500" />
                                <span class="min-w-0">{{ feature }}</span>
                            </div>
                        </div>

                        <div class="flex min-w-0 items-center justify-between gap-3 text-xs text-muted-foreground mb-4">
                            <span>大小: {{ sdk.size }}</span>
                            <span class="text-right">{{ hasDownload(sdk) ? `更新: ${sdk.updated}` : '下载暂未开放' }}</span>
                        </div>

                        <div data-testid="docs-sdk-card-actions" class="flex min-w-0 items-center gap-2">
                            <Button class="min-w-0 flex-1 h-8 text-xs" :disabled="!hasDownload(sdk)" @click="downloadSdk(sdk)">
                                <Download class="w-3.5 h-3.5 mr-1.5" /> 下载 SDK
                            </Button>
                            <TooltipButton v-if="sdk.github_url" variant="outline" size="icon" label="打开 GitHub" class="h-8 w-8" as="a" :href="sdk.github_url" target="_blank">
                                <Github class="w-4 h-4" />
                            </TooltipButton>
                            <TooltipButton variant="outline" size="icon" label="查看文档" class="h-8 w-8" @click="openSdkDocs(sdk)">
                                <ExternalLink class="w-4 h-4" />
                            </TooltipButton>
                        </div>
                    </CardContent>
                </Card>
            </div>

            <!-- 安装说明 -->
            <Card class="app-content-panel shadow-none border-muted">
                <CardContent class="p-4">
                    <h3 class="font-bold mb-4">快速安装</h3>
                    <ListEmptyState v-if="installCommands.length === 0" :icon="Copy" message="暂无安装命令" compact />
                    <div v-else class="grid grid-cols-1 gap-3 md:grid-cols-2 md:gap-4">
                        <div v-for="cmd in installCommands" :key="cmd.language" :data-testid="`docs-sdk-install-row-${cmd.language}`" class="min-w-0 space-y-2">
                            <p class="text-xs font-bold text-muted-foreground">{{ cmd.language }}</p>
                            <div class="flex min-w-0 items-center gap-2">
                                <pre class="min-w-0 flex-1 p-3 bg-zinc-950 text-zinc-100 rounded-lg text-sm font-mono overflow-x-auto">{{ cmd.command }}</pre>
                                <TooltipButton variant="ghost" size="icon" label="复制命令" class="h-8 w-8 shrink-0" @click="copyCommand(cmd.command)">
                                    <Copy class="w-4 h-4" />
                                </TooltipButton>
                            </div>
                        </div>
                    </div>
                </CardContent>
            </Card>

            <!-- 版本历史 -->
            <Card class="app-content-panel shadow-none border-muted">
                <CardContent class="p-4">
                    <h3 class="font-bold mb-4">最近更新</h3>
                    <ListEmptyState v-if="changelog.length === 0" :icon="RefreshCw" message="暂无更新记录" compact />
                    <div v-else class="space-y-3">
                        <div
                            v-for="(item, idx) in changelog"
                            :key="idx"
                            data-testid="docs-sdk-changelog-item"
                            class="flex flex-col gap-2 rounded-lg border border-border/50 bg-background/70 p-3 sm:flex-row sm:items-start sm:gap-3">
                            <div data-testid="docs-sdk-changelog-meta" class="flex items-center justify-between sm:contents">
                                <Badge :class="cn('shrink-0 text-[10px]',
                                    item.tag === 'NEW' ? 'bg-green-500/10 text-green-500' : 'bg-muted text-muted-foreground')">
                                    {{ item.tag }}
                                </Badge>
                                <span class="text-xs text-muted-foreground sm:order-3">{{ item.date }}</span>
                            </div>
                            <div class="min-w-0 flex-1">
                                <p class="text-sm font-medium">{{ item.sdk }} {{ item.version }}</p>
                                <p class="text-xs text-muted-foreground mt-1">{{ item.desc }}</p>
                            </div>
                        </div>
                    </div>
                </CardContent>
            </Card>
        </template>
        </div>
    </div>
</template>
