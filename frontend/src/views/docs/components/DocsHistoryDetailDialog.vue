/******************************************************************************
 *  File: frontend/src/views/docs/components/DocsHistoryDetailDialog.vue
 *  Description: Vue component DocsHistoryDetailDialog for DocsHistoryDetailDialog, with script setup and template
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
import { computed, ref, watch } from 'vue';
import { CheckCircle, ChevronDown, ChevronLeft, ChevronRight, History, XCircle } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { cn } from '@/lib/utils';

interface RequestHistorySnapshot {
    id: number;
    actualPath?: string;
    actualBody?: string;
    headers?: Record<string, string>;
    transport?: 'api' | 'toolApi';
    status: 'success' | 'error';
    statusCode: number;
    time: number;
    responseBody?: string;
    responseDecryptNotice?: string;
    requestPayloadEncoding?: 'plaintext' | 'ciphertext';
    responsePayloadEncoding?: 'plaintext' | 'ciphertext';
    timestamp: string;
}

interface RequestHistory {
    id: number;
    method: string;
    path: string;
    body?: string;
    count?: number;
}

const props = defineProps<{
    open: boolean;
    selectedHistoryDetail: RequestHistory | null;
    selectedHistorySnapshot: RequestHistorySnapshot | null;
    historyDetailTab: 'request' | 'response';
    historyDetailPositionLabel: string;
    canViewOlderHistory: boolean;
    canViewNewerHistory: boolean;
    formatHistoryDetailValue: (value: unknown) => string;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    'update:historyDetailTab': [value: 'request' | 'response'];
    'show-older-history': [];
    'show-newer-history': [];
}>();

const methodColors: Record<string, { text: string; bg: string }> = {
    GET: { text: 'text-green-600', bg: 'bg-green-500/10' },
    POST: { text: 'text-blue-600', bg: 'bg-blue-500/10' },
    PUT: { text: 'text-amber-600', bg: 'bg-amber-500/10' },
    DELETE: { text: 'text-red-600', bg: 'bg-red-500/10' },
};

const openModel = computed({
    get: () => props.open,
    set: (value: boolean) => emit('update:open', value),
});

const historyDetailTabModel = computed({
    get: () => props.historyDetailTab,
    set: (value: 'request' | 'response') => emit('update:historyDetailTab', value),
});

const actualPath = computed(() =>
    props.selectedHistorySnapshot?.actualPath || props.selectedHistoryDetail?.path || ''
);
const hasPathDifference = computed(() =>
    !!props.selectedHistoryDetail && actualPath.value !== props.selectedHistoryDetail.path
);
const isRequestBodyEmpty = computed(() =>
    !props.selectedHistoryDetail?.body?.trim() && !props.selectedHistorySnapshot?.actualBody?.trim()
);
const requestPayloadEncoding = computed(() => {
    const snapshot = props.selectedHistorySnapshot;
    if (!snapshot) {
        return 'plaintext';
    }

    return snapshot.requestPayloadEncoding
        || (Object.keys(snapshot.headers || {}).some(key => key.toLowerCase() === 'x-sign') ? 'ciphertext' : 'plaintext');
});
const responsePayloadEncoding = computed(() => {
    const snapshot = props.selectedHistorySnapshot;
    if (!snapshot) {
        return 'plaintext';
    }

    return snapshot.responsePayloadEncoding
        || (snapshot.responseDecryptNotice?.startsWith('已自动解密') ? 'ciphertext' : 'plaintext');
});
const requestBodyDetailsOpen = ref(false);

watch(() => props.open, (open) => {
    if (open) {
        requestBodyDetailsOpen.value = false;
    }
});
</script>

<template>
    <Dialog v-model:open="openModel">
        <DialogContent class="max-w-3xl">
            <DialogHeader>
                <div>
                    <DialogTitle class="flex items-center gap-2">
                        <History class="w-4 h-4 text-primary" />
                        请求历史详情
                    </DialogTitle>
                </div>
            </DialogHeader>

            <div v-if="selectedHistoryDetail && selectedHistorySnapshot" class="space-y-4">
                <div class="flex flex-wrap items-center justify-between gap-3">
                    <DialogDescription class="text-xs leading-5">
                        查看本次请求的路径、协议头、请求体、响应结果和实发快照。
                    </DialogDescription>
                    <div data-testid="docs-history-protocol-status" class="grid h-7 w-full grid-cols-2 gap-1 md:w-[calc((100%-2.25rem)/4)]">
                        <TooltipProvider>
                            <Tooltip>
                                <TooltipTrigger as-child>
                                    <span class="relative">
                                        <span
                                            data-testid="docs-history-request-status"
                                            :class="requestPayloadEncoding === 'ciphertext' ? 'bg-green-500' : 'bg-orange-500'"
                                            class="absolute inset-x-0 bottom-0 h-0.5"
                                        />
                                    </span>
                                </TooltipTrigger>
                                <TooltipContent>请求{{ requestPayloadEncoding === 'ciphertext' ? '密文' : '明文' }}</TooltipContent>
                            </Tooltip>
                            <Tooltip>
                                <TooltipTrigger as-child>
                                    <span class="relative">
                                        <span
                                            data-testid="docs-history-response-status"
                                            :class="responsePayloadEncoding === 'ciphertext' ? 'bg-green-500' : 'bg-orange-500'"
                                            class="absolute inset-x-0 bottom-0 h-0.5"
                                        />
                                    </span>
                                </TooltipTrigger>
                                <TooltipContent>响应{{ responsePayloadEncoding === 'ciphertext' ? '密文' : '明文' }}</TooltipContent>
                            </Tooltip>
                        </TooltipProvider>
                    </div>
                </div>

                <div class="grid grid-cols-2 gap-3 md:grid-cols-4">
                    <div class="flex h-8 items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5">
                        <p class="text-[10px] text-muted-foreground">方法</p>
                        <Badge :class="cn('shrink-0 text-[10px]', methodColors[selectedHistoryDetail.method]?.bg || '', methodColors[selectedHistoryDetail.method]?.text || '')">
                            {{ selectedHistoryDetail.method }}
                        </Badge>
                    </div>
                    <div class="flex h-8 items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5">
                        <p class="text-[10px] text-muted-foreground">状态</p>
                        <p :class="cn('flex shrink-0 items-center gap-1 text-xs font-medium leading-4', selectedHistorySnapshot.status === 'success' ? 'text-green-500' : 'text-red-500')">
                            <component :is="selectedHistorySnapshot.status === 'success' ? CheckCircle : XCircle" class="w-3.5 h-3.5" />
                            {{ selectedHistorySnapshot.statusCode }}
                        </p>
                    </div>
                    <div class="flex h-8 items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5">
                        <p class="text-[10px] text-muted-foreground">耗时</p>
                        <p class="shrink-0 text-xs font-medium leading-4">{{ selectedHistorySnapshot.time }}ms</p>
                    </div>
                    <div data-testid="docs-history-detail-tabs" class="h-8 rounded-md border border-primary/20 bg-primary/5">
                        <Tabs v-model="historyDetailTabModel" class="h-full w-full">
                            <TabsList class="docs-history-detail-tabs-list grid h-full w-full grid-cols-2 rounded-md border-0 bg-transparent p-0.5">
                                <TabsTrigger
                                    value="request"
                                    data-testid="docs-history-request-tab"
                                    class="h-full rounded py-0 text-[11px] leading-none"
                                    @click="historyDetailTabModel = 'request'"
                                >
                                    请求
                                </TabsTrigger>
                                <TabsTrigger
                                    value="response"
                                    data-testid="docs-history-response-tab"
                                    class="h-full rounded py-0 text-[11px] leading-none"
                                    @click="historyDetailTabModel = 'response'"
                                >
                                    响应
                                </TabsTrigger>
                            </TabsList>
                        </Tabs>
                    </div>
                </div>

                <div v-if="historyDetailTabModel === 'request'" class="space-y-4">
                    <div class="space-y-2">
                        <div data-testid="docs-history-path-heading" class="flex min-w-0 items-center justify-between gap-3">
                            <div class="shrink-0 text-xs text-muted-foreground">{{ hasPathDifference ? '实发路径' : '请求路径' }}</div>
                            <p v-if="hasPathDifference" class="flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
                                <span class="shrink-0">原始路径</span>
                                <code class="min-w-0 truncate font-mono">{{ selectedHistoryDetail.path }}</code>
                            </p>
                        </div>
                        <pre data-testid="docs-history-actual-path" class="max-h-28 overflow-auto rounded-lg border border-border/70 bg-muted/40 p-3 text-xs text-foreground whitespace-pre-wrap break-all"><code>{{ actualPath }}</code></pre>
                    </div>

                    <div v-if="isRequestBodyEmpty" class="flex items-center justify-between border-y border-border/60 py-1.5">
                        <div class="text-xs text-muted-foreground">请求体</div>
                        <Button
                            data-testid="docs-history-body-toggle"
                            variant="ghost"
                            size="icon"
                            class="h-7 w-7"
                            :aria-expanded="requestBodyDetailsOpen"
                            aria-label="展开请求体"
                            @click="requestBodyDetailsOpen = !requestBodyDetailsOpen"
                        >
                            <ChevronDown class="h-3.5 w-3.5" :class="requestBodyDetailsOpen && 'rotate-180'" />
                        </Button>
                    </div>

                    <div v-if="!isRequestBodyEmpty || requestBodyDetailsOpen" class="grid gap-3 md:grid-cols-2">
                        <div class="space-y-2">
                            <div class="text-xs text-muted-foreground">原始请求体</div>
                            <pre class="max-h-44 overflow-auto rounded-lg border border-border/70 bg-muted/40 p-3 text-xs text-foreground whitespace-pre-wrap break-all"><code>{{ formatHistoryDetailValue(selectedHistoryDetail.body) }}</code></pre>
                        </div>
                        <div class="space-y-2">
                            <div class="text-xs text-muted-foreground">实发请求体</div>
                            <pre class="max-h-44 overflow-auto rounded-lg border border-border/70 bg-muted/40 p-3 text-xs text-foreground whitespace-pre-wrap break-all"><code>{{ formatHistoryDetailValue(selectedHistorySnapshot.actualBody) }}</code></pre>
                        </div>
                    </div>

                    <div class="space-y-2">
                        <div class="text-xs text-muted-foreground">请求头</div>
                        <pre class="max-h-44 overflow-auto rounded-lg border border-border/70 bg-muted/40 p-3 text-xs text-foreground whitespace-pre-wrap break-all"><code>{{ formatHistoryDetailValue(selectedHistorySnapshot.headers) }}</code></pre>
                    </div>
                </div>

                <div v-else class="space-y-2">
                    <div class="text-xs text-muted-foreground">响应结果</div>
                    <pre class="max-h-[22rem] overflow-auto rounded-lg border border-border/70 bg-muted/40 p-3 text-xs text-foreground whitespace-pre-wrap break-all"><code>{{ formatHistoryDetailValue(selectedHistorySnapshot.responseBody || '无响应快照') }}</code></pre>
                </div>

                <div data-testid="docs-history-detail-meta" class="flex items-center justify-between gap-3 text-[10px] text-muted-foreground">
                    <span class="rounded bg-muted px-2 py-1">{{ historyDetailPositionLabel }}</span>
                    <div class="flex min-w-0 items-center gap-2">
                        <span class="shrink-0">{{ selectedHistorySnapshot.timestamp }}</span>
                        <span class="rounded bg-muted px-2 py-1">{{ selectedHistorySnapshot.transport === 'api' ? '管理客户端' : '原始客户端' }}</span>
                        <TooltipButton
                            v-if="canViewOlderHistory"
                            label="上一条"
                            variant="ghost"
                            size="icon"
                            class="h-6 w-6"
                            @click="emit('show-older-history')"
                        >
                            <ChevronLeft class="h-3.5 w-3.5" />
                        </TooltipButton>
                        <TooltipButton
                            v-if="canViewNewerHistory"
                            label="下一条"
                            variant="ghost"
                            size="icon"
                            class="h-6 w-6"
                            @click="emit('show-newer-history')"
                        >
                            <ChevronRight class="h-3.5 w-3.5" />
                        </TooltipButton>
                    </div>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>

<style scoped>
.docs-history-detail-tabs-list :deep(.hexlm-tabs-indicator) {
    inset-block-start: 0.125rem;
}
</style>
