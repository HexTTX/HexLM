/******************************************************************************
 *  File: frontend/src/views/docs/components/DocsResponsePanel.vue
 *  Description: Vue component DocsResponsePanel for DocsResponsePanel, with script setup and template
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
import { ArrowRight, CheckCircle, Clock, Copy, RefreshCw, XCircle } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { cn } from '@/lib/utils';
import HoverTooltip from '@/components/HoverTooltip.vue';

defineProps<{
    responseData: string | null;
    responseStatus: 'success' | 'error' | null;
    responseStatusCode: number;
    responseTime: number;
    requestPayloadEncoding: 'plaintext' | 'ciphertext' | null;
    responsePayloadEncoding: 'plaintext' | 'ciphertext' | null;
    isLoading: boolean;
}>();

const emit = defineEmits<{
    'copy-response': [];
}>();
</script>

<template>
    <Card class="app-content-panel shadow-none border-muted">
        <CardContent class="p-3 md:p-4">
            <div data-testid="docs-response-header" class="mb-3 flex h-7 items-center justify-between gap-3">
                <div class="flex min-w-0 items-center space-x-2">
                    <ArrowRight class="h-4 w-4 shrink-0 text-primary" />
                    <span class="whitespace-nowrap font-bold">响应结果</span>
                    <Badge
                        v-if="responseStatus"
                        :class="cn(
                            'shrink-0 text-[10px]',
                            responseStatus === 'success'
                                ? 'bg-green-500/10 text-green-500'
                                : 'bg-red-500/10 text-red-500'
                        )"
                    >
                        <component :is="responseStatus === 'success' ? CheckCircle : XCircle" class="w-3 h-3 mr-1" />
                        {{ responseStatusCode || '-' }}
                    </Badge>
                    <span v-if="responseTime > 0" class="shrink-0 whitespace-nowrap text-xs text-muted-foreground">
                        <Clock class="w-3 h-3 inline mr-1" />{{ responseTime }}ms
                    </span>
                </div>
                <div v-if="responseData" class="flex shrink-0 items-stretch gap-2">
                    <div data-testid="docs-response-protocol-status" class="hidden h-7 items-stretch gap-1 sm:flex">
                        <HoverTooltip :content="`请求${requestPayloadEncoding === 'ciphertext' ? '密文' : '明文'}`">
                            <span class="relative flex items-center px-2 text-xs text-muted-foreground">
                                请求
                                <span
                                    data-testid="docs-response-request-status"
                                    :class="requestPayloadEncoding === 'ciphertext' ? 'bg-green-500' : 'bg-orange-500'"
                                    class="absolute inset-x-0 bottom-0 h-0.5"
                                />
                            </span>
                        </HoverTooltip>
                        <HoverTooltip :content="`响应${responsePayloadEncoding === 'ciphertext' ? '密文' : '明文'}`">
                            <span class="relative flex items-center px-2 text-xs text-muted-foreground">
                                响应
                                <span
                                    data-testid="docs-response-response-status"
                                    :class="responsePayloadEncoding === 'ciphertext' ? 'bg-green-500' : 'bg-orange-500'"
                                    class="absolute inset-x-0 bottom-0 h-0.5"
                                />
                            </span>
                        </HoverTooltip>
                    </div>
                    <TooltipButton
                        data-testid="docs-response-copy-button"
                        label="复制响应"
                        variant="outline"
                        size="icon"
                        class="h-7 w-7 shrink-0 text-xs sm:w-auto sm:px-3"
                        @click="emit('copy-response')"
                    >
                        <Copy class="h-3 w-3 sm:mr-1" />
                        <span data-testid="docs-response-copy-label" class="hidden sm:inline">复制</span>
                    </TooltipButton>
                </div>
            </div>

            <div v-if="isLoading" class="h-48 flex items-center justify-center">
                <RefreshCw class="w-6 h-6 animate-spin text-muted-foreground" />
            </div>
            <div v-else-if="responseData" class="relative">
                <pre class="max-h-80 overflow-auto rounded-lg border border-border/70 bg-muted/40 p-4 font-mono text-sm text-foreground whitespace-pre-wrap break-all"><code>{{ responseData }}</code></pre>
            </div>
            <div v-else class="h-48 flex items-center justify-center text-muted-foreground">
                <p class="text-sm">点击"发送"按钮查看响应</p>
            </div>
        </CardContent>
    </Card>
</template>
