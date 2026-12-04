/******************************************************************************
 *  File: frontend/src/views/docs/components/DocsHistoryPanel.vue
 *  Description: Vue component DocsHistoryPanel for DocsHistoryPanel, with script setup and template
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
import { CheckCircle, History, Trash2, XCircle } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';

interface RequestHistory {
    id: number;
    method: string;
    name?: string;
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
    historyCardStyle?: Record<string, string>;
}>();

const emit = defineEmits<{
    'clear-history': [];
    'remove-history-item': [id: number];
    'open-history-detail': [item: RequestHistory];
}>();

const historyScrollbarAlignment = useScrollbarContentAlignment();

const methodColors: Record<string, { text: string; bg: string }> = {
    GET: { text: 'text-green-600', bg: 'bg-green-500/10' },
    POST: { text: 'text-blue-600', bg: 'bg-blue-500/10' },
    PUT: { text: 'text-amber-600', bg: 'bg-amber-500/10' },
    DELETE: { text: 'text-red-600', bg: 'bg-red-500/10' },
};
</script>

<template>
    <div data-testid="docs-history-panel" class="flex w-full flex-col md:min-h-0 md:w-72 md:shrink-0">
        <div data-testid="docs-history-card" :style="historyCardStyle" class="app-content-panel ml-3 mr-5 mb-3 flex flex-1 flex-col rounded-xl border border-border/70 md:ml-0 md:mr-4 md:mt-4 md:mb-4 md:min-h-0 md:rounded-md">
            <div data-testid="docs-history-header" class="flex items-center justify-between border-b border-border/60 p-4">
                <div class="flex items-center space-x-2">
                    <History class="w-4 h-4 text-muted-foreground" />
                    <span class="text-xs font-medium text-muted-foreground">请求历史</span>
                </div>
                <TooltipButton
                    variant="ghost"
                    size="icon"
                    label="清空历史"
                    class="h-6 w-6 text-muted-foreground hover:text-destructive"
                    @click="emit('clear-history')"
                >
                    <Trash2 class="w-3.5 h-3.5" />
                </TooltipButton>
            </div>

            <div :ref="historyScrollbarAlignment.setScrollContainer" data-testid="docs-history-list" class="flex max-h-72 flex-1 overflow-x-hidden overflow-y-auto p-2 md:min-h-0 md:max-h-none">
                <div :ref="historyScrollbarAlignment.setContentContainer" data-testid="docs-history-list-content" class="min-w-0 flex-1">
                    <div v-if="requestHistory.length === 0" class="h-full flex items-center justify-center text-muted-foreground">
                        <p class="text-xs">暂无历史记录</p>
                    </div>
                    <div v-else class="space-y-1">
                        <div
                            v-for="item in requestHistory"
                            :key="item.id"
                            data-testid="docs-history-item"
                            class="relative w-full rounded-lg group"
                        >
                            <button
                                type="button"
                                data-testid="docs-history-item-trigger"
                                class="w-full cursor-pointer rounded-lg p-2 text-left transition-colors hover:bg-muted/50"
                                @click="emit('open-history-detail', item)"
                            >
                                <div class="flex items-center justify-between mb-1 pr-7">
                                    <div class="flex items-center space-x-1">
                                        <Badge :class="cn('whitespace-nowrap font-mono text-[8px]', methodColors[item.method]?.bg || '', methodColors[item.method]?.text || '')">
                                            {{ item.method }}
                                        </Badge>
                                        <span v-if="item.name" class="max-w-24 truncate text-[10px] font-medium text-foreground">
                                            {{ item.name }}
                                        </span>
                                        <Badge v-if="(item.count || 1) > 1" variant="secondary" class="whitespace-nowrap font-mono text-[8px] tabular-nums">
                                            x{{ item.count }}
                                        </Badge>
                                    </div>
                                </div>
                                <div data-testid="docs-history-item-path-row" class="flex min-w-0 items-center justify-between gap-2">
                                    <p class="min-w-0 truncate font-mono text-xs">{{ item.path }}</p>
                                    <div class="flex shrink-0 items-center gap-1">
                                        <component
                                            :is="item.status === 'success' ? CheckCircle : XCircle"
                                            :class="cn('h-3 w-3', item.status === 'success' ? 'text-green-500' : 'text-red-500')"
                                        />
                                        <span class="font-mono text-[10px] tabular-nums text-muted-foreground">{{ item.statusCode }} / {{ item.time }}ms</span>
                                    </div>
                                </div>
                                <div
                                    data-testid="docs-history-item-meta"
                                    class="mt-1 flex items-center justify-between gap-2 text-[10px] text-muted-foreground"
                                >
                                    <div class="flex min-w-0 flex-wrap items-center gap-1">
                                        <span
                                            v-if="item.transport"
                                            class="rounded bg-muted px-1 py-0.5"
                                        >
                                            {{ item.transport === 'api' ? '管理客户端' : '原始客户端' }}
                                        </span>
                                        <span
                                            v-if="item.headers"
                                            class="rounded bg-muted px-1 py-0.5 font-mono tabular-nums"
                                        >
                                            {{ Object.keys(item.headers).length }} headers
                                        </span>
                                        <span
                                            v-if="item.actualBody"
                                            class="rounded bg-muted px-1 py-0.5 font-mono tabular-nums"
                                        >
                                            body {{ item.actualBody.length }}B
                                        </span>
                                    </div>
                                    <span class="shrink-0 font-mono tabular-nums">{{ item.timestamp }}</span>
                                </div>
                            </button>
                            <TooltipButton
                                data-testid="docs-history-item-delete-button"
                                label="删除历史"
                                variant="ghost"
                                size="icon"
                                class="absolute right-2 top-2 h-5 w-5 text-muted-foreground opacity-100 transition-opacity hover:text-destructive md:opacity-0 md:group-hover:opacity-100"
                                @click="emit('remove-history-item', item.id)"
                            >
                                <Trash2 class="w-3 h-3" />
                            </TooltipButton>
                        </div>
                    </div>
                </div>
            </div>
        </div>
    </div>
</template>
