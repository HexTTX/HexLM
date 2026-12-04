/******************************************************************************
 *  File: frontend/src/views/system/SystemAbout.vue
 *  Description: Vue component HexLM for HexLM, with script setup and template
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
import { ref, onMounted, computed } from 'vue';
import { useRouter } from 'vue-router';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import {
    Info, Shield, Zap, Globe, Users, ExternalLink,
    Github, Mail, MessageCircle, FileText, Code2, Loader2, RefreshCw
} from 'lucide-vue-next';
import api from '@/lib/axios';
import { getLoadErrorMessage } from '@/utils/errors';
import { useToast } from '@/composables/useToast';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import type { Component } from 'vue';
import HexLMBrandMark from '@/components/HexLMBrandMark.vue';

const router = useRouter();
const toast = useToast();
const { isCompactDesktopViewport } = useAdminViewport();
const systemAboutScrollbarAlignment = useScrollbarContentAlignment();

// 图标映射
const iconMap: Record<string, Component> = {
    Shield, Zap, Globe, Users, FileText, Github, MessageCircle, Mail
};

// 加载状态
const loading = ref(true);
const isRefreshing = ref(false);
const loadError = ref('');

// 系统信息
const systemInfo = ref({
    name: 'HexLM',
    version: '-',
    build_date: '-',
    build_number: '-',
    license: '-',
    environment: '-',
    go_version: '-',
    platform: '-'
});

// 核心特性
const features = ref<Array<{ icon: string; title: string; desc: string }>>([]);

// 技术栈
const techStack = ref<Array<{ name: string; version: string; category: string }>>([]);

// 团队成员
const teamMembers = ref<Array<{ name: string; role: string }>>([]);

// 相关链接
const links = ref<Array<{ icon: string; title: string; url: string; desc: string }>>([]);

const hasAboutContent = computed(() =>
    systemInfo.value.version !== '-' ||
    features.value.length > 0 ||
    techStack.value.length > 0 ||
    teamMembers.value.length > 0 ||
    links.value.length > 0
);

// 获取系统关于信息
async function fetchAboutInfo(refresh = false) {
    const hadCachedContent = hasAboutContent.value;
    if (refresh && hadCachedContent) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
    }
    loadError.value = '';
    try {
        const res = await api.get('system/about');
        if (res.data) {
            systemInfo.value = res.data.system_info || systemInfo.value;
            features.value = res.data.features || [];
            techStack.value = res.data.tech_stack || [];
            teamMembers.value = res.data.team_members || [];
            links.value = res.data.links || [];
        }
        return true;
    } catch (error) {
        console.error('获取系统信息失败:', error);
        loadError.value = getLoadErrorMessage('系统信息');
        if (refresh && hadCachedContent) {
            toast.error(loadError.value);
        }
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
}

async function refreshAboutInfo() {
    const ok = await fetchAboutInfo(true);
    if (ok) {
        toast.success('系统信息已刷新');
    }
}

const openLink = (url: string) => {
    if (!url) return;

    if (url.startsWith('http://') || url.startsWith('https://') || url.startsWith('mailto:')) {
        window.open(url, '_blank', 'noopener,noreferrer');
        return;
    }

    router.push(url);
};

onMounted(() => {
    fetchAboutInfo();
});
</script>

<template>
    <div :ref="systemAboutScrollbarAlignment.setScrollContainer" data-testid="system-about-page" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
        <div :ref="systemAboutScrollbarAlignment.setContentContainer" data-testid="system-about-content" class="space-y-3 md:space-y-4">
        <!-- 加载状态 -->
        <div v-if="loading" class="flex items-center justify-center h-64">
            <Loader2 class="w-8 h-8 animate-spin text-muted-foreground" />
        </div>

        <div v-else-if="loadError && !hasAboutContent" class="py-12">
            <ListErrorState
                title="系统信息暂时不可用"
                :message="loadError"
                @retry="fetchAboutInfo"
            />
        </div>

        <template v-else>
            <Teleport v-if="isCompactDesktopViewport" to="#app-header-actions" defer>
                <TooltipButton
                    data-testid="system-about-header-refresh"
                    label="刷新系统信息"
                    variant="ghost"
                    size="icon"
                    class="app-control-panel"
                    :disabled="isRefreshing"
                    @click="refreshAboutInfo"
                >
                    <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': isRefreshing }" />
                </TooltipButton>
            </Teleport>

            <!-- Logo & 基本信息 -->
            <Card class="app-content-panel shadow-none border-muted">
                <CardContent data-testid="system-about-hero-content" class="p-4 md:p-6">
                    <div data-testid="system-about-hero-layout" class="flex flex-col items-center gap-4 text-center md:flex-row md:items-center md:gap-6 md:text-left">
                        <div class="w-16 h-16 md:w-20 md:h-20 rounded-2xl bg-muted/50 flex items-center justify-center shrink-0">
                            <HexLMBrandMark class="w-11 h-11 md:w-14 md:h-14" />
                        </div>
                        <div class="w-full min-w-0 flex-1">
                            <div class="flex flex-col gap-3 mb-3 md:flex-row md:items-start md:justify-between">
                                <div class="min-w-0 space-y-2">
                                    <div class="flex flex-wrap items-center justify-center gap-2 md:justify-start">
                                    <h1 class="text-2xl font-black">Hex<span class="text-hexlm-brand-accent">LM</span></h1>
                                    <Badge class="whitespace-nowrap font-mono text-xs tabular-nums">v{{ systemInfo.version }}</Badge>
                                        <Badge variant="outline" class="max-w-full whitespace-nowrap text-xs">{{ systemInfo.license }}</Badge>
                                    </div>
                                    <p class="text-sm text-muted-foreground md:text-base">专业的软件授权管理平台，为您的软件产品提供安全、高效的授权验证解决方案。</p>
                                </div>
                                <Button v-if="!isCompactDesktopViewport" data-testid="system-about-refresh" variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs shrink-0 md:inline-flex" :disabled="isRefreshing" @click="refreshAboutInfo">
                                    <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" />
                                    刷新
                                </Button>
                            </div>
                            <div data-testid="system-about-meta-grid" class="grid grid-cols-2 gap-2 text-xs text-muted-foreground md:flex md:flex-wrap md:items-center md:gap-x-4 md:gap-y-1">
                                <span class="rounded-md border border-border/50 bg-muted/15 px-2 py-1 md:border-0 md:bg-transparent md:p-0">构建日期: <span class="font-mono tabular-nums">{{ systemInfo.build_date }}</span></span>
                                <span class="rounded-md border border-border/50 bg-muted/15 px-2 py-1 md:border-0 md:bg-transparent md:p-0">构建号: <span class="font-mono tabular-nums">{{ systemInfo.build_number }}</span></span>
                                <span class="rounded-md border border-border/50 bg-muted/15 px-2 py-1 md:border-0 md:bg-transparent md:p-0">环境: {{ systemInfo.environment }}</span>
                                <span class="rounded-md border border-border/50 bg-muted/15 px-2 py-1 md:border-0 md:bg-transparent md:p-0">平台: <span class="font-mono">{{ systemInfo.platform }}</span></span>
                            </div>
                        </div>
                    </div>
                </CardContent>
            </Card>

            <StaleDataAlert
                v-if="loadError && hasAboutContent"
                title="当前显示的是上次成功加载的系统信息"
                :message="loadError"
                @retry="refreshAboutInfo"
            />

            <!-- 核心特性 -->
            <ListEmptyState v-if="features.length === 0" :icon="Info" message="暂无核心特性说明" />
            <div v-else data-testid="system-about-feature-grid" class="grid grid-cols-2 gap-3 md:grid-cols-4">
                <Card v-for="feature in features" :key="feature.title" class="app-content-panel shadow-none border-muted">
                    <CardContent class="p-3 text-center md:p-4">
                        <div class="w-10 h-10 md:w-12 md:h-12 mx-auto rounded-xl bg-primary/10 flex items-center justify-center mb-2 md:mb-3">
                            <component :is="iconMap[feature.icon] || Info" class="w-5 h-5 md:w-6 md:h-6 text-primary" />
                        </div>
                        <h3 class="font-bold mb-1 text-sm md:text-base">{{ feature.title }}</h3>
                        <p class="text-[11px] leading-4 text-muted-foreground md:text-xs">{{ feature.desc }}</p>
                    </CardContent>
                </Card>
            </div>

            <div class="grid gap-4 xl:grid-cols-2">
                <!-- 技术栈 -->
                <Card class="app-content-panel shadow-none border-muted">
                    <CardContent class="p-4">
                        <h3 class="mb-4 flex items-center border-b border-border/60 pb-3 text-sm font-semibold">
                            <Code2 class="w-4 h-4 mr-2 text-primary" /> 技术栈
                        </h3>
                        <ListEmptyState v-if="techStack.length === 0" :icon="Code2" message="暂无技术栈说明" compact />
                        <div v-else data-testid="system-about-tech-grid" class="grid grid-cols-1 gap-2 sm:grid-cols-2">
                            <div v-for="tech in techStack" :key="tech.name"
                                class="flex min-w-0 items-center justify-between gap-2 rounded-lg border border-border/50 bg-muted/15 p-2 transition-colors hover:bg-muted/30">
                                <div class="min-w-0 flex items-center space-x-2">
                                    <span class="font-medium text-sm">{{ tech.name }}</span>
                                    <Badge variant="secondary" class="whitespace-nowrap font-mono text-[10px] tabular-nums">{{ tech.version }}</Badge>
                                </div>
                                <span class="text-xs text-muted-foreground">{{ tech.category }}</span>
                            </div>
                        </div>
                    </CardContent>
                </Card>

                <!-- 团队 -->
                <Card class="app-content-panel shadow-none border-muted">
                    <CardContent class="p-4">
                        <h3 class="mb-4 flex items-center border-b border-border/60 pb-3 text-sm font-semibold">
                            <Users class="w-4 h-4 mr-2 text-primary" /> 团队
                        </h3>
                        <ListEmptyState v-if="teamMembers.length === 0" :icon="Users" message="暂无团队信息" compact />
                        <div v-else class="space-y-2">
                            <div v-for="member in teamMembers" :key="member.name"
                                class="flex items-center justify-between rounded-lg border border-border/50 bg-muted/15 p-2 transition-colors hover:bg-muted/30">
                                <span class="font-medium text-sm">{{ member.name }}</span>
                                <span class="text-xs text-muted-foreground">{{ member.role }}</span>
                            </div>
                        </div>
                    </CardContent>
                </Card>
            </div>

            <!-- 相关链接 -->
            <Card class="app-content-panel shadow-none border-muted">
                <CardContent class="p-4">
                    <h3 class="mb-4 flex items-center border-b border-border/60 pb-3 text-sm font-semibold">
                        <ExternalLink class="w-4 h-4 mr-2 text-primary" /> 相关链接
                    </h3>
                    <ListEmptyState v-if="links.length === 0" :icon="ExternalLink" message="暂无相关链接" compact />
                    <div v-else data-testid="system-about-links-grid" class="grid grid-cols-1 gap-2 md:grid-cols-4 md:gap-3">
                        <button v-for="link in links" :key="link.title" type="button" @click="openLink(link.url)"
                            class="rounded-lg border border-border/50 bg-muted/15 p-3 text-left transition-colors hover:border-primary/20 hover:bg-muted/30 cursor-pointer">
                            <div class="flex items-center space-x-2 mb-2">
                                <component :is="iconMap[link.icon] || ExternalLink" class="w-4 h-4 text-primary" />
                                <span class="font-medium text-sm">{{ link.title }}</span>
                            </div>
                            <p class="text-xs text-muted-foreground">{{ link.desc }}</p>
                        </button>
                    </div>
                </CardContent>
            </Card>
        </template>
        </div>
    </div>
</template>
