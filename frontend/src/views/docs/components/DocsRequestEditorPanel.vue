/******************************************************************************
 *  File: frontend/src/views/docs/components/DocsRequestEditorPanel.vue
 *  Description: Vue component DocsRequestEditorPanel for DocsRequestEditorPanel, with script setup and template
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
import { computed } from 'vue';
import { Code2, Play, RefreshCw } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import { cn } from '@/lib/utils';

interface ApiPathItem {
    method: 'GET' | 'POST' | 'PUT' | 'DELETE';
    path: string;
    name: string;
    auth?: boolean;
}

const props = defineProps<{
    methods: string[];
    selectedMethod: string;
    selectedPath: string;
    requestBody: string;
    apiPathKeyword: string;
    filteredApiPaths: ApiPathItem[];
    quickApiCountLabel: string;
    loadingApiPaths: boolean;
    canSendRequest: boolean;
    isLoading: boolean;
    pathValidationMessage: string;
    requestHintMessage: string;
    showRequestBody: boolean;
}>();

const emit = defineEmits<{
    'update:selectedMethod': [value: string];
    'update:selectedPath': [value: string];
    'update:requestBody': [value: string];
    'update:apiPathKeyword': [value: string];
    'select-api': [apiItem: ApiPathItem];
    'send-request': [];
    'format-body': [];
}>();

const methodColors: Record<string, { text: string; bg: string }> = {
    GET: { text: 'text-green-600', bg: 'bg-green-500/10' },
    POST: { text: 'text-blue-600', bg: 'bg-blue-500/10' },
    PUT: { text: 'text-amber-600', bg: 'bg-amber-500/10' },
    DELETE: { text: 'text-red-600', bg: 'bg-red-500/10' },
};

const apiPathKeywordModel = computed({
    get: () => props.apiPathKeyword,
    set: (value: string) => emit('update:apiPathKeyword', value),
});

const selectedMethodModel = computed({
    get: () => props.selectedMethod,
    set: (value: string) => emit('update:selectedMethod', value),
});

const selectedPathModel = computed({
    get: () => props.selectedPath,
    set: (value: string) => emit('update:selectedPath', value),
});

const requestBodyModel = computed({
    get: () => props.requestBody,
    set: (value: string) => emit('update:requestBody', value),
});

const trimmedPath = computed(() => props.selectedPath.trim());
const hasPathPlaceholder = (path: string) => /\/:[^/]+/.test(path);
const isApiItemActive = (apiItem: ApiPathItem) =>
    props.selectedMethod === apiItem.method && trimmedPath.value === apiItem.path;
</script>

<template>
    <div class="space-y-4">
        <Card class="app-content-panel shadow-none border-muted">
            <CardContent class="p-3">
                <div class="flex items-center justify-between gap-3 mb-2">
                    <p class="text-xs font-medium text-muted-foreground">快速选择接口</p>
                    <span class="font-mono text-[10px] tabular-nums text-muted-foreground">{{ quickApiCountLabel }}</span>
                </div>
                <div class="space-y-2">
                    <Label for="docs-request-api-filter" class="sr-only">快速筛选接口</Label>
                    <Input
                        id="docs-request-api-filter"
                        v-model="apiPathKeywordModel"
                        placeholder="按名称、路径或方法筛选"
                        class="app-control-panel h-8 text-xs"
                    />
                    <div aria-hidden="true" class="h-2"></div>
                    <div v-if="loadingApiPaths" class="flex items-center justify-center py-6">
                        <RefreshCw class="w-4 h-4 animate-spin text-muted-foreground" />
                    </div>
                    <div v-else-if="filteredApiPaths.length === 0" class="flex items-center justify-center rounded-lg border border-dashed border-muted py-6 text-xs text-muted-foreground">
                        没有匹配的接口
                    </div>
                    <div v-else data-testid="docs-request-api-list" class="max-h-56 space-y-2 overflow-x-hidden overflow-y-auto pr-[3px] [scrollbar-gutter:stable] max-md:w-[calc(100%+0.8125rem)]">
                        <button
                            v-for="apiItem in filteredApiPaths"
                            :key="`${apiItem.method}:${apiItem.path}`"
                            @click="emit('select-api', apiItem)"
                            :class="cn(
                                'w-full rounded-lg border p-2 text-left transition-colors',
                                isApiItemActive(apiItem)
                                    ? 'border-primary bg-primary/5'
                                    : 'border-border/50 bg-background/70 hover:border-primary/20 hover:bg-background/90'
                            )"
                        >
                            <div class="flex min-w-0 items-center gap-2">
                                <Badge :class="cn('w-14 shrink-0 justify-center px-0 text-[10px] font-mono', methodColors[apiItem.method]?.bg || '', methodColors[apiItem.method]?.text || '')">
                                    {{ apiItem.method }}
                                </Badge>
                                <span class="min-w-0 flex-1 truncate text-xs font-medium">{{ apiItem.name }}</span>
                                <span class="flex shrink-0 flex-nowrap justify-end gap-1">
                                    <Badge
                                        v-if="hasPathPlaceholder(apiItem.path)"
                                        variant="secondary"
                                        class="whitespace-nowrap bg-blue-500/10 text-[9px] text-blue-600 dark:text-blue-400"
                                    >
                                        补参
                                    </Badge>
                                    <Badge
                                        v-if="apiItem.auth"
                                        variant="outline"
                                        class="whitespace-nowrap border-orange-500/40 bg-orange-500/10 text-[9px] text-orange-600 dark:text-orange-400"
                                    >
                                        认证
                                    </Badge>
                                </span>
                            </div>
                            <p class="mt-1 truncate font-mono text-[11px] text-muted-foreground">{{ apiItem.path }}</p>
                        </button>
                    </div>
                </div>
            </CardContent>
        </Card>

        <Card class="app-content-panel shadow-none border-muted">
            <CardContent class="p-3 space-y-4 md:p-4">
                <div data-testid="docs-request-path-row" class="grid grid-cols-[6.5rem_minmax(0,1fr)] gap-2 md:flex md:items-center md:gap-0 md:space-x-3">
                    <Label id="docs-request-method-label" for="docs-request-method" class="sr-only">请求方法</Label>
                    <Select id="docs-request-method" v-model="selectedMethodModel">
                        <SelectTrigger id="docs-request-method-trigger" aria-labelledby="docs-request-method-label" class="app-control-panel h-9 w-full font-mono text-xs md:w-28">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent class="min-w-[--reka-select-trigger-width]">
                            <SelectItem v-for="method in methods" :key="method" :value="method" class="font-mono text-xs">
                                {{ method }}
                            </SelectItem>
                        </SelectContent>
                    </Select>
                    <Input
                        id="api-path"
                        v-model="selectedPathModel"
                        aria-label="API路径"
                        placeholder="/api/v1/..."
                        class="app-control-panel h-9 flex-1 font-mono text-sm"
                    />
                    <Button
                        data-testid="docs-request-send-button"
                        class="col-span-2 h-9 w-full md:col-span-1 md:w-auto"
                        :disabled="!canSendRequest"
                        @click="emit('send-request')"
                    >
                        <RefreshCw v-if="isLoading" class="w-4 h-4 mr-1.5 animate-spin" />
                        <Play v-else class="w-4 h-4 mr-1.5" />
                        发送
                    </Button>
                </div>
                <p v-if="pathValidationMessage" class="text-xs text-amber-600">
                    {{ pathValidationMessage }}
                </p>
                <p v-else-if="requestHintMessage" class="text-xs text-muted-foreground">
                    {{ requestHintMessage }}
                </p>

                <div v-if="showRequestBody" class="space-y-2">
                    <div class="flex items-center justify-between">
                        <Label for="request-body" class="text-xs font-medium text-muted-foreground">请求体 (JSON)</Label>
                        <Button variant="ghost" size="sm" class="h-6 text-xs text-muted-foreground hover:text-foreground" @click="emit('format-body')">
                            <Code2 class="w-3 h-3 mr-1" /> 格式化
                        </Button>
                    </div>
                    <Textarea
                        id="request-body"
                        v-model="requestBodyModel"
                        aria-label="请求体"
                        rows="6"
                        class="app-control-panel border-border/70 bg-muted/40 font-mono text-sm"
                        placeholder="{}"
                    />
                </div>
            </CardContent>
        </Card>
    </div>
</template>
