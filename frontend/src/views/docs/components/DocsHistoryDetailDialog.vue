<script setup lang="ts">
import { computed } from 'vue';
import { CheckCircle, ChevronLeft, ChevronRight, History, XCircle } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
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
                <div>
                    <DialogDescription class="text-xs leading-5">
                        查看本次请求的路径、协议头、请求体、响应结果和实发快照。
                    </DialogDescription>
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
                    <div class="grid h-8 grid-cols-2 rounded-md border border-primary/20 bg-primary/5 p-0.5">
                        <button
                            type="button"
                            :class="cn(
                                'rounded text-[11px] font-medium leading-6 transition-colors',
                                historyDetailTabModel === 'request'
                                    ? 'bg-primary text-primary-foreground shadow-sm'
                                    : 'text-muted-foreground hover:bg-primary/10 hover:text-primary'
                            )"
                            @click="historyDetailTabModel = 'request'"
                        >
                            请求
                        </button>
                        <button
                            type="button"
                            :class="cn(
                                'rounded text-[11px] font-medium leading-6 transition-colors',
                                historyDetailTabModel === 'response'
                                    ? 'bg-primary text-primary-foreground shadow-sm'
                                    : 'text-muted-foreground hover:bg-primary/10 hover:text-primary'
                            )"
                            @click="historyDetailTabModel = 'response'"
                        >
                            响应
                        </button>
                    </div>
                </div>

                <div v-if="historyDetailTabModel === 'request'" class="space-y-4">
                    <div class="grid gap-3 md:grid-cols-2">
                        <div class="space-y-2">
                            <Label class="text-xs text-muted-foreground">请求路径</Label>
                            <pre class="max-h-28 overflow-auto rounded-lg bg-zinc-950 p-3 text-xs text-zinc-100 whitespace-pre-wrap break-all"><code>{{ selectedHistoryDetail.path }}</code></pre>
                        </div>
                        <div class="space-y-2">
                            <Label class="text-xs text-muted-foreground">实发路径</Label>
                            <pre class="max-h-28 overflow-auto rounded-lg bg-zinc-950 p-3 text-xs text-zinc-100 whitespace-pre-wrap break-all"><code>{{ selectedHistorySnapshot.actualPath || selectedHistoryDetail.path }}</code></pre>
                        </div>
                    </div>

                    <div class="grid gap-3 md:grid-cols-2">
                        <div class="space-y-2">
                            <Label class="text-xs text-muted-foreground">原始请求体</Label>
                            <pre class="max-h-44 overflow-auto rounded-lg bg-zinc-950 p-3 text-xs text-zinc-100 whitespace-pre-wrap break-all"><code>{{ formatHistoryDetailValue(selectedHistoryDetail.body) }}</code></pre>
                        </div>
                        <div class="space-y-2">
                            <Label class="text-xs text-muted-foreground">实发请求体</Label>
                            <pre class="max-h-44 overflow-auto rounded-lg bg-zinc-950 p-3 text-xs text-zinc-100 whitespace-pre-wrap break-all"><code>{{ formatHistoryDetailValue(selectedHistorySnapshot.actualBody) }}</code></pre>
                        </div>
                    </div>

                    <div class="space-y-2">
                        <Label class="text-xs text-muted-foreground">请求头</Label>
                        <pre class="max-h-44 overflow-auto rounded-lg bg-zinc-950 p-3 text-xs text-zinc-100 whitespace-pre-wrap break-all"><code>{{ formatHistoryDetailValue(selectedHistorySnapshot.headers) }}</code></pre>
                    </div>
                </div>

                <div v-else class="space-y-2">
                    <div v-if="selectedHistorySnapshot.responseDecryptNotice" class="rounded-lg border border-blue-500/30 bg-blue-500/5 px-3 py-2 text-xs text-blue-600 dark:text-blue-400">
                        {{ selectedHistorySnapshot.responseDecryptNotice }}
                    </div>
                    <Label class="text-xs text-muted-foreground">响应结果</Label>
                    <pre class="max-h-[22rem] overflow-auto rounded-lg bg-zinc-950 p-3 text-xs text-zinc-100 whitespace-pre-wrap break-all"><code>{{ formatHistoryDetailValue(selectedHistorySnapshot.responseBody || '无响应快照') }}</code></pre>
                </div>

                <div class="flex flex-wrap items-center gap-2 text-[10px] text-muted-foreground">
                    <span class="rounded bg-muted px-2 py-1">{{ selectedHistorySnapshot.transport === 'api' ? '管理客户端' : '原始客户端' }}</span>
                    <span v-if="(selectedHistoryDetail.count || 1) > 1" class="rounded bg-muted px-2 py-1">重复 {{ selectedHistoryDetail.count }} 次</span>
                    <span class="rounded bg-muted px-2 py-1">{{ selectedHistorySnapshot.timestamp }}</span>
                </div>
            </div>

            <DialogFooter class="flex-row items-center justify-between gap-3 sm:justify-between">
                <span class="text-xs text-muted-foreground">{{ historyDetailPositionLabel }}</span>
                <div class="flex items-center gap-2">
                    <Button
                        v-if="canViewOlderHistory"
                        variant="outline"
                        size="sm"
                        class="h-8 text-xs"
                        @click="emit('show-older-history')"
                    >
                        <ChevronLeft class="mr-1 h-3.5 w-3.5" />
                        上一条
                    </Button>
                    <Button
                        v-if="canViewNewerHistory"
                        variant="outline"
                        size="sm"
                        class="h-8 text-xs"
                        @click="emit('show-newer-history')"
                    >
                        下一条
                        <ChevronRight class="ml-1 h-3.5 w-3.5" />
                    </Button>
                </div>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
