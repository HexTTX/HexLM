/******************************************************************************
 *  File: frontend/src/views/docs/DocsGuide.vue
 *  Description: Vue component DocsGuide for DocsGuide, with script setup and template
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
import { ref, onBeforeUnmount, onMounted, computed, nextTick, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import { Card, CardContent } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import {
    Copy, Loader2, RefreshCw, BookOpen, FileCode, HelpCircle
} from 'lucide-vue-next';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { getLoadErrorMessage } from '@/utils/errors';

const toast = useToast();
const route = useRoute();
const router = useRouter();

interface Step {
    id: number;
    title: string;
    desc: string;
    icon: string;
}

interface CodeExample {
    id: string;
    language: string;
    title: string;
    code: string;
}

interface FAQ {
    question: string;
    answer: string;
}

// 数据
const loading = ref(true);
const isRefreshing = ref(false);
const loadError = ref('');
const steps = ref<Step[]>([]);
const codeExamples = ref<CodeExample[]>([]);
const faqs = ref<FAQ[]>([]);
const activeTab = ref('');
const guideScrollContainer = ref<HTMLElement | null>(null);
const guideScrollbarWidth = ref(0);

const hasGuideContent = computed(() =>
    steps.value.length > 0 || codeExamples.value.length > 0 || faqs.value.length > 0
);
const guideContentStyle = computed(() =>
    guideScrollbarWidth.value > 0 ? { marginRight: `-${guideScrollbarWidth.value}px` } : undefined
);

function syncGuideScrollbarWidth() {
    const container = guideScrollContainer.value;
    guideScrollbarWidth.value = container ? Math.max(0, container.offsetWidth - container.clientWidth) : 0;
}

// 获取使用指南
async function fetchGuideDocs(refresh = false) {
    const hadCachedContent = hasGuideContent.value;
    if (refresh && hadCachedContent) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
    }
    loadError.value = '';
    try {
        const res = await api.get('/docs/guide');
        if (res.data) {
            steps.value = res.data.steps || [];
            codeExamples.value = res.data.code_examples || [];
            faqs.value = res.data.faqs || [];

            activeTab.value = resolveExampleTab(queryLang.value);
        }
        return true;
    } catch (error) {
        console.error('获取使用指南失败:', error);
        loadError.value = getLoadErrorMessage('使用指南');
        if (refresh && hadCachedContent) {
            toast.error(loadError.value);
        }
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
        await nextTick();
        syncGuideScrollbarWidth();
    }
}

async function refreshGuideDocs() {
    const ok = await fetchGuideDocs(true);
    if (ok) {
        toast.success('使用指南已刷新');
    }
}

const copyCode = (code: string) => {
    navigator.clipboard.writeText(code);
    toast.success('代码已复制');
};

// The example tab follows the lang query, so a link from the SDK page or a shared URL opens that language.
const queryLang = computed(() => (typeof route.query.lang === 'string' ? route.query.lang : ''));

function resolveExampleTab(lang: string) {
    if (codeExamples.value.some(example => example.id === lang)) {
        return lang;
    }
    return codeExamples.value[0]?.id ?? '';
}

function selectExampleTab(value: string | number) {
    const lang = String(value);
    activeTab.value = lang;
    if (lang !== queryLang.value) {
        router.replace({ query: { ...route.query, lang } });
    }
}

watch(queryLang, (lang) => {
    if (codeExamples.value.length > 0) {
        activeTab.value = resolveExampleTab(lang);
    }
});

onMounted(() => {
    window.addEventListener('resize', syncGuideScrollbarWidth);
    fetchGuideDocs();
});

onBeforeUnmount(() => {
    window.removeEventListener('resize', syncGuideScrollbarWidth);
});
</script>

<template>
    <div ref="guideScrollContainer" data-testid="docs-guide-page" class="flex-1 overflow-x-hidden overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
        <CompactDesktopRefreshButton
            data-testid="docs-guide-header-refresh"
            label="刷新接入指南"
            :loading="isRefreshing"
            @refresh="refreshGuideDocs"
        >
            <Button variant="outline" size="sm" class="app-control-panel h-8 text-xs" :disabled="isRefreshing" @click="refreshGuideDocs">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <!-- 让内容面板覆盖非叠加滚动条预留的宽度，与头部操作区保持同一右边界。 -->
        <div data-testid="docs-guide-content" :style="guideContentStyle" class="space-y-4">
            <!-- 加载状态 -->
            <div v-if="loading" class="flex-1 flex items-center justify-center py-20">
                <Loader2 class="w-8 h-8 animate-spin text-muted-foreground" />
            </div>

            <div v-else-if="loadError && !hasGuideContent" class="py-12">
                <ListErrorState
                    title="使用指南暂时不可用"
                    :message="loadError"
                    @retry="fetchGuideDocs"
                />
            </div>

            <template v-else>
                <StaleDataAlert
                    v-if="loadError && hasGuideContent"
                    title="当前显示的是上次成功加载的使用指南"
                    :message="loadError"
                    @retry="refreshGuideDocs"
                />

                <!-- 接入步骤 -->
                <Card class="app-content-panel shadow-none border-muted">
                    <CardContent class="p-5 md:p-6">
                        <h3 class="mb-4 border-b border-border/60 pb-3 text-base font-semibold">接入步骤</h3>
                        <ListEmptyState v-if="steps.length === 0" :icon="BookOpen" message="暂无接入步骤" compact />
                        <div v-else class="grid md:grid-cols-3 gap-4">
                            <div
                                v-for="step in steps"
                                :key="step.id"
                                class="flex items-start space-x-3 rounded-lg border border-border/50 bg-muted/15 p-4 transition-colors hover:bg-muted/30">
                                <div class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full border border-primary/20 bg-primary/10 font-mono text-xs font-semibold tabular-nums text-primary">
                                    {{ step.id }}
                                </div>
                                <div class="min-w-0">
                                    <h4 class="mb-1 text-sm font-medium">{{ step.title }}</h4>
                                    <p class="text-xs leading-relaxed text-muted-foreground">{{ step.desc }}</p>
                                </div>
                            </div>
                        </div>
                    </CardContent>
                </Card>

                <!-- 代码示例 -->
                <Card class="app-content-panel shadow-none border-muted">
                    <CardContent class="p-5 md:p-6">
                        <div class="mb-4 flex items-center justify-between border-b border-border/60 pb-3">
                            <h3 class="text-base font-semibold">代码示例</h3>
                        </div>

                        <ListEmptyState v-if="codeExamples.length === 0" :icon="FileCode" message="暂无代码示例" compact />
                        <Tabs v-else :model-value="activeTab" class="w-full" @update:model-value="selectExampleTab">
                            <TabsList class="mb-4">
                                <TabsTrigger v-for="example in codeExamples" :key="example.id"
                                    :value="example.id">
                                    {{ example.language }}
                                </TabsTrigger>
                            </TabsList>

                            <TabsContent v-for="example in codeExamples" :key="example.id"
                                :value="example.id">
                                <div class="space-y-2">
                                    <div class="flex items-center justify-between gap-2">
                                        <p class="text-sm font-medium text-muted-foreground">{{ example.title }}</p>
                                        <Button variant="outline" size="sm" class="app-control-panel h-7 shrink-0 text-xs" @click="copyCode(example.code)">
                                            <Copy class="w-3 h-3 mr-1.5" /> 复制代码
                                        </Button>
                                    </div>
                                    <div class="overflow-hidden rounded-lg border border-border/60">
                                        <pre class="p-4 bg-zinc-950 text-zinc-100 text-sm font-mono overflow-x-auto"><code>{{ example.code }}</code></pre>
                                    </div>
                                </div>
                            </TabsContent>
                        </Tabs>
                    </CardContent>
                </Card>

                <!-- 常见问题 -->
                <Card class="app-content-panel shadow-none border-muted">
                    <CardContent class="p-5 md:p-6">
                        <h3 class="mb-4 border-b border-border/60 pb-3 text-base font-semibold">常见问题</h3>
                        <ListEmptyState v-if="faqs.length === 0" :icon="HelpCircle" message="暂无常见问题" compact />
                        <div v-else class="space-y-3">
                            <div
                                v-for="(faq, idx) in faqs"
                                :key="idx"
                                class="rounded-lg border border-border/50 bg-muted/15 p-4 transition-colors hover:bg-muted/30">
                                <h4 class="mb-1.5 text-sm font-medium">Q: {{ faq.question }}</h4>
                                <p class="text-sm leading-relaxed text-muted-foreground">A: {{ faq.answer }}</p>
                            </div>
                        </div>
                    </CardContent>
                </Card>
            </template>
        </div>
    </div>
</template>
