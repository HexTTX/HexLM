<script setup lang="ts">
import { computed } from 'vue';
import { AlertTriangle, Code2, Play, RefreshCw, ShieldCheck, Fingerprint, LockKeyhole, KeyRound } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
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

const clientProtocolBadges = [
    { icon: ShieldCheck, label: '协议保护', tip: '自动附加应用标识、时间戳、Nonce 和客户端设备头。' },
    { icon: Fingerprint, label: '防重放', tip: '每次请求自动生成 X-Timestamp 与 X-Nonce，模拟客户端防重放链路。' },
    { icon: LockKeyhole, label: '自动加密', tip: '按当前应用加密模式自动处理 lightweight / static / dynamic 请求体。' },
    { icon: KeyRound, label: '自动解密', tip: '加密响应会按本次请求上下文自动尝试解密并展示明文。' },
];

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
const shouldShowClientProtocol = computed(() =>
    trimmedPath.value === '/ping' ||
    trimmedPath.value.startsWith('/ping?') ||
    trimmedPath.value.startsWith('/client') ||
    trimmedPath.value.startsWith('/public/client')
);

const hasPathPlaceholder = (path: string) => /\/:[^/]+/.test(path);
const isApiItemActive = (apiItem: ApiPathItem) =>
    props.selectedMethod === apiItem.method && trimmedPath.value === apiItem.path;
</script>

<template>
    <div class="space-y-4">
        <Card class="shadow-none border-amber-500/30 bg-amber-500/5">
            <CardContent class="flex items-start justify-between gap-3 p-3">
                <div class="flex min-w-0 items-start gap-2">
                    <AlertTriangle class="mt-0.5 h-4 w-4 flex-shrink-0 text-amber-500" />
                    <p class="text-xs text-amber-600 dark:text-amber-400">
                        此工具直接调用后端 API，请确保后端服务正在运行。部分接口需要登录认证。
                    </p>
                </div>
                <TooltipProvider v-if="shouldShowClientProtocol">
                    <div class="flex shrink-0 items-center gap-1">
                        <Tooltip v-for="badge in clientProtocolBadges" :key="badge.label">
                            <TooltipTrigger as-child>
                                <button
                                    type="button"
                                    class="inline-flex h-7 w-7 items-center justify-center rounded-md border border-amber-500/20 bg-background/70 text-amber-600 transition-colors hover:border-amber-500/40 hover:bg-background dark:text-amber-400"
                                    :aria-label="badge.label"
                                >
                                    <component :is="badge.icon" class="h-3.5 w-3.5" />
                                </button>
                            </TooltipTrigger>
                            <TooltipContent side="bottom" class="max-w-56 text-xs leading-5">
                                <p class="font-medium">{{ badge.label }}</p>
                                <p class="opacity-90">{{ badge.tip }}</p>
                            </TooltipContent>
                        </Tooltip>
                    </div>
                </TooltipProvider>
            </CardContent>
        </Card>

        <Card class="shadow-none border-muted">
            <CardContent class="p-3">
                <div class="flex items-center justify-between gap-3 mb-2">
                    <p class="text-xs font-bold text-muted-foreground">快速选择接口</p>
                    <span class="text-[10px] text-muted-foreground">{{ quickApiCountLabel }}</span>
                </div>
                <div class="space-y-2">
                    <Input
                        v-model="apiPathKeywordModel"
                        placeholder="按名称、路径或方法筛选"
                        class="h-8 text-xs"
                    />
                    <div aria-hidden="true" class="h-2"></div>
                    <div v-if="loadingApiPaths" class="flex items-center justify-center py-6">
                        <RefreshCw class="w-4 h-4 animate-spin text-muted-foreground" />
                    </div>
                    <div v-else-if="filteredApiPaths.length === 0" class="flex items-center justify-center rounded-lg border border-dashed border-muted py-6 text-xs text-muted-foreground">
                        没有匹配的接口
                    </div>
                    <div v-else class="max-h-56 space-y-2 overflow-y-auto pr-2 [scrollbar-gutter:stable]">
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

        <Card class="shadow-none border-muted">
            <CardContent class="p-4 space-y-4">
                <div class="flex items-center space-x-3">
                    <Select v-model="selectedMethodModel">
                        <SelectTrigger class="w-28 h-9">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem v-for="method in methods" :key="method" :value="method">
                                {{ method }}
                            </SelectItem>
                        </SelectContent>
                    </Select>
                    <Input
                        id="api-path"
                        v-model="selectedPathModel"
                        aria-label="API路径"
                        placeholder="/api/..."
                        class="h-9 flex-1 font-mono"
                    />
                    <Button class="h-9" :disabled="!canSendRequest" @click="emit('send-request')">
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
                        <Label class="text-xs font-bold opacity-70">请求体 (JSON)</Label>
                        <Button variant="ghost" size="sm" class="h-6 text-xs" @click="emit('format-body')">
                            <Code2 class="w-3 h-3 mr-1" /> 格式化
                        </Button>
                    </div>
                    <Textarea
                        id="request-body"
                        v-model="requestBodyModel"
                        aria-label="请求体"
                        rows="6"
                        class="font-mono text-sm"
                        placeholder="{}"
                    />
                </div>
            </CardContent>
        </Card>
    </div>
</template>
