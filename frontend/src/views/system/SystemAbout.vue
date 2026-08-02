<script setup lang="ts">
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
import { useToast } from '@/composables/useToast';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import type { Component } from 'vue';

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
        loadError.value = '系统信息加载失败，请确认后端服务可用';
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
                            <svg class="w-11 h-11 md:w-14 md:h-14" viewBox="0 0 200 200" xmlns="http://www.w3.org/2000/svg">
                                <path fill="#33A95B" d="M102.3,74.78c14.89,9.06,15.28,25.6,14.68,36.06c-0.12,2.11,2.71,2.87,3.68,1c0.96-1.85,1.78-3.78,2.44-5.76c0.95-2.84,4.67-3.47,6.48-1.09c3.33,4.37,5.12,9.73,5.08,15.23c0,18.91-15.32,34.23-34.23,34.23s-34.21-15.32-34.21-34.21C68,104.13,90.44,91.21,95.42,77.23C96.43,74.42,99.76,73.23,102.3,74.78z"/>
                                <path fill="currentColor" d="M99.66,164.37c-5.37,0-11.18-0.92-16.89-2.68c-6.95-2.14-13.28-5.37-18.82-9.59c-9.67-7.36-21.28-21.31-21.72-45.96c-0.05-0.9-0.34-7.43,2.18-16.1c2.44-8.4,8.1-20.55,21.21-30.7c1.27-0.99,2.93-1.31,4.55-0.88c1.83,0.48,3.42,1.87,4.15,3.62c0.79,1.89,1.72,2.16,2.07,2.2c-0.03,0-0.06,0.01-0.01,0.01h0.01c0.43-0.12,2.37-0.79,4.88-3.48c4.95-5.33,8.07-14.12,9.82-20.55c0.41-1.52,1.46-2.83,2.87-3.61c1.4-0.77,2.99-0.93,4.47-0.47c3.61,1.13,10.15,4.59,16.71,10.64c5.28,4.87,12.27,13.06,15.61,24.41c0.46,1.55-0.43,3.18-1.98,3.64c-1.55,0.46-3.18-0.43-3.64-1.98c-2.96-10.07-9.23-17.39-13.96-21.76c-6.19-5.71-11.93-8.54-14.41-9.33c-0.01,0.01-0.02,0.01-0.02,0.02C89.7,67.77,78.43,69.95,77.17,70.11c-0.68,0.08-5.66,0.45-8.25-5.76c-0.01-0.03-0.04-0.06-0.06-0.09c-9.26,7.27-15.56,16.42-18.75,27.18c-2.42,8.19-2.03,14.31-2.02,14.37c0,0.05,0.01,0.11,0.01,0.16c0.16,9.51,2.14,18.03,5.87,25.33c3.24,6.33,7.79,11.76,13.54,16.14c10.73,8.18,23.53,11.07,32.2,11.07c0.23,0,0.45,0,0.67-0.01c8.21-0.14,15.75-1.73,22.43-4.72c5.88-2.63,11.12-6.36,15.58-11.08c10.55-11.16,14.89-25.92,14.51-35.58c-0.01-0.13-0.01-0.27,0-0.41c0.7-22.7-10.68-35.31-17.52-40.82c-1.26-1.01-1.46-2.86-0.45-4.12c1.01-1.26,2.86-1.46,4.12-0.45c3.77,3.03,9.13,8.29,13.3,16.2c4.58,8.67,6.73,18.55,6.40,29.36c0.43,10.89-4.39,27.43-16.11,39.83c-4.99,5.28-10.86,9.45-17.44,12.4c-7.40,3.31-15.72,5.08-24.72,5.24C100.21,164.37,99.93,164.37,99.66,164.37z"/>
                            </svg>
                        </div>
                        <div class="w-full min-w-0 flex-1">
                            <div class="flex flex-col gap-3 mb-3 md:flex-row md:items-start md:justify-between">
                                <div class="min-w-0 space-y-2">
                                    <div class="flex flex-wrap items-center justify-center gap-2 md:justify-start">
                                    <h1 class="text-2xl font-black">Hex<span class="text-emerald-500">LM</span></h1>
                                    <Badge class="text-xs">v{{ systemInfo.version }}</Badge>
                                        <Badge variant="outline" class="max-w-full text-xs">{{ systemInfo.license }}</Badge>
                                    </div>
                                    <p class="text-sm text-muted-foreground md:text-base">专业的软件授权管理平台，为您的软件产品提供安全、高效的授权验证解决方案。</p>
                                </div>
                                <Button v-if="!isCompactDesktopViewport" data-testid="system-about-refresh" variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs shrink-0 md:inline-flex" :disabled="isRefreshing" @click="refreshAboutInfo">
                                    <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" />
                                    刷新
                                </Button>
                            </div>
                            <div data-testid="system-about-meta-grid" class="grid grid-cols-2 gap-2 text-xs text-muted-foreground md:flex md:flex-wrap md:items-center md:gap-x-4 md:gap-y-1">
                                <span class="rounded-md border border-border/50 bg-background/60 px-2 py-1 md:border-0 md:bg-transparent md:p-0">构建日期: {{ systemInfo.build_date }}</span>
                                <span class="rounded-md border border-border/50 bg-background/60 px-2 py-1 md:border-0 md:bg-transparent md:p-0">构建号: {{ systemInfo.build_number }}</span>
                                <span class="rounded-md border border-border/50 bg-background/60 px-2 py-1 md:border-0 md:bg-transparent md:p-0">环境: {{ systemInfo.environment }}</span>
                                <span class="rounded-md border border-border/50 bg-background/60 px-2 py-1 md:border-0 md:bg-transparent md:p-0">平台: {{ systemInfo.platform }}</span>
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
                        <h3 class="font-bold mb-4 flex items-center">
                            <Code2 class="w-4 h-4 mr-2 text-primary" /> 技术栈
                        </h3>
                        <ListEmptyState v-if="techStack.length === 0" :icon="Code2" message="暂无技术栈说明" compact />
                        <div v-else data-testid="system-about-tech-grid" class="grid grid-cols-1 gap-2 sm:grid-cols-2">
                            <div v-for="tech in techStack" :key="tech.name"
                                class="flex min-w-0 items-center justify-between gap-2 rounded-lg border border-border/50 bg-background/70 p-2">
                                <div class="min-w-0 flex items-center space-x-2">
                                    <span class="font-medium text-sm">{{ tech.name }}</span>
                                    <Badge variant="secondary" class="text-[10px]">{{ tech.version }}</Badge>
                                </div>
                                <span class="text-xs text-muted-foreground">{{ tech.category }}</span>
                            </div>
                        </div>
                    </CardContent>
                </Card>

                <!-- 团队 -->
                <Card class="app-content-panel shadow-none border-muted">
                    <CardContent class="p-4">
                        <h3 class="font-bold mb-4 flex items-center">
                            <Users class="w-4 h-4 mr-2 text-primary" /> 团队
                        </h3>
                        <ListEmptyState v-if="teamMembers.length === 0" :icon="Users" message="暂无团队信息" compact />
                        <div v-else class="space-y-2">
                            <div v-for="member in teamMembers" :key="member.name"
                                class="flex items-center justify-between rounded-lg border border-border/50 bg-background/70 p-2">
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
                    <h3 class="font-bold mb-4 flex items-center">
                        <ExternalLink class="w-4 h-4 mr-2 text-primary" /> 相关链接
                    </h3>
                    <ListEmptyState v-if="links.length === 0" :icon="ExternalLink" message="暂无相关链接" compact />
                    <div v-else data-testid="system-about-links-grid" class="grid grid-cols-1 gap-2 md:grid-cols-4 md:gap-3">
                        <button v-for="link in links" :key="link.title" type="button" @click="openLink(link.url)"
                            class="rounded-lg border border-border/50 bg-background/70 p-3 text-left transition-colors hover:border-primary/20 hover:bg-background/90 cursor-pointer">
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
