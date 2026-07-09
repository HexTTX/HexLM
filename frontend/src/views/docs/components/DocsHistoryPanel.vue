<script setup lang="ts">
import { CheckCircle, History, Trash2, XCircle } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { cn } from '@/lib/utils';

interface RequestHistory {
    id: number;
    method: string;
    path: string;
    actualPath?: string;
    actualBody?: string;
    headers?: Record<string, string>;
    transport?: 'api' | 'toolApi';
    count?: number;
    status: 'success' | 'error';
    statusCode: number;
    time: number;
    timestamp: string;
}

defineProps<{
    requestHistory: RequestHistory[];
}>();

const emit = defineEmits<{
    'clear-history': [];
    'remove-history-item': [id: number];
    'open-history-detail': [item: RequestHistory];
}>();

const methodColors: Record<string, { text: string; bg: string }> = {
    GET: { text: 'text-green-600', bg: 'bg-green-500/10' },
    POST: { text: 'text-blue-600', bg: 'bg-blue-500/10' },
    PUT: { text: 'text-amber-600', bg: 'bg-amber-500/10' },
    DELETE: { text: 'text-red-600', bg: 'bg-red-500/10' },
};
</script>

<template>
    <div data-testid="docs-history-panel" class="flex w-full flex-col border-t md:w-72 md:border-t-0">
        <div class="p-4 border-b flex items-center justify-between">
            <div class="flex items-center space-x-2">
                <History class="w-4 h-4 text-muted-foreground" />
                <span class="text-xs font-bold opacity-70">请求历史</span>
            </div>
            <TooltipButton
                variant="ghost"
                size="icon"
                label="清空历史"
                class="h-6 w-6"
                @click="emit('clear-history')"
            >
                <Trash2 class="w-3.5 h-3.5" />
            </TooltipButton>
        </div>

        <div data-testid="docs-history-list" class="flex-1 max-h-72 overflow-y-auto p-2 md:max-h-none">
            <div v-if="requestHistory.length === 0" class="h-full flex items-center justify-center text-muted-foreground">
                <p class="text-xs">暂无历史记录</p>
            </div>
            <div v-else class="space-y-1">
                <div
                    v-for="item in requestHistory"
                    :key="item.id"
                    role="button"
                    tabindex="0"
                    class="w-full cursor-pointer p-2 rounded-lg hover:bg-muted/50 transition-colors text-left group"
                    @click="emit('open-history-detail', item)"
                    @keydown.enter.prevent="emit('open-history-detail', item)"
                    @keydown.space.prevent="emit('open-history-detail', item)"
                >
                    <div class="flex items-center justify-between mb-1">
                        <div class="flex items-center space-x-1">
                            <Badge :class="cn('text-[8px]', methodColors[item.method]?.bg || '', methodColors[item.method]?.text || '')">
                                {{ item.method }}
                            </Badge>
                            <Badge v-if="(item.count || 1) > 1" variant="secondary" class="text-[8px]">
                                x{{ item.count }}
                            </Badge>
                        </div>
                        <div class="flex items-center space-x-1">
                            <component
                                :is="item.status === 'success' ? CheckCircle : XCircle"
                                :class="cn('w-3 h-3', item.status === 'success' ? 'text-green-500' : 'text-red-500')"
                            />
                            <span class="text-[10px] text-muted-foreground">{{ item.statusCode }} / {{ item.time }}ms</span>
                            <TooltipButton
                                label="删除历史"
                                variant="ghost"
                                size="icon"
                                class="h-5 w-5 opacity-0 transition-opacity group-hover:opacity-100"
                                @click.stop="emit('remove-history-item', item.id)"
                            >
                                <Trash2 class="w-3 h-3" />
                            </TooltipButton>
                        </div>
                    </div>
                    <p class="text-xs font-mono truncate">{{ item.path }}</p>
                    <p
                        v-if="item.actualPath && item.actualPath !== item.path"
                        class="mt-0.5 text-[10px] font-mono text-muted-foreground truncate"
                    >
                        实发 {{ item.actualPath }}
                    </p>
                    <div
                        v-if="item.headers || item.actualBody"
                        class="mt-1 flex flex-wrap items-center gap-1 text-[10px] text-muted-foreground"
                    >
                        <span
                            v-if="item.transport"
                            class="rounded bg-muted px-1 py-0.5"
                        >
                            {{ item.transport === 'api' ? '管理客户端' : '原始客户端' }}
                        </span>
                        <span
                            v-if="item.headers"
                            class="rounded bg-muted px-1 py-0.5"
                        >
                            {{ Object.keys(item.headers).length }} headers
                        </span>
                        <span
                            v-if="item.actualBody"
                            class="rounded bg-muted px-1 py-0.5"
                        >
                            body {{ item.actualBody.length }}B
                        </span>
                    </div>
                    <p class="text-[10px] text-muted-foreground mt-0.5">{{ item.timestamp }}</p>
                </div>
            </div>
        </div>
    </div>
</template>
