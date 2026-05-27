<script setup lang="ts">
import { ArrowRight, CheckCircle, Clock, Copy, RefreshCw, XCircle } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { cn } from '@/lib/utils';

defineProps<{
    responseData: string | null;
    responseStatus: 'success' | 'error' | null;
    responseStatusCode: number;
    responseTime: number;
    responseDecryptNotice: string;
    isLoading: boolean;
}>();

const emit = defineEmits<{
    'copy-response': [];
}>();
</script>

<template>
    <Card class="shadow-none border-muted">
        <CardContent class="p-4">
            <div class="flex items-center justify-between mb-3">
                <div class="flex items-center space-x-2">
                    <ArrowRight class="w-4 h-4 text-primary" />
                    <span class="font-bold">响应结果</span>
                    <Badge
                        v-if="responseStatus"
                        :class="cn(
                            'text-[10px]',
                            responseStatus === 'success'
                                ? 'bg-green-500/10 text-green-500'
                                : 'bg-red-500/10 text-red-500'
                        )"
                    >
                        <component :is="responseStatus === 'success' ? CheckCircle : XCircle" class="w-3 h-3 mr-1" />
                        {{ responseStatusCode || '-' }}
                    </Badge>
                    <span v-if="responseTime > 0" class="text-xs text-muted-foreground">
                        <Clock class="w-3 h-3 inline mr-1" />{{ responseTime }}ms
                    </span>
                </div>
                <Button
                    v-if="responseData"
                    variant="outline"
                    size="sm"
                    class="h-7 text-xs"
                    @click="emit('copy-response')"
                >
                    <Copy class="w-3 h-3 mr-1" /> 复制
                </Button>
            </div>

            <div v-if="isLoading" class="h-48 flex items-center justify-center">
                <RefreshCw class="w-6 h-6 animate-spin text-muted-foreground" />
            </div>
            <div v-else-if="responseData" class="relative">
                <p v-if="responseDecryptNotice" class="mb-2 text-xs text-blue-600">
                    {{ responseDecryptNotice }}
                </p>
                <pre class="p-4 bg-zinc-950 text-zinc-100 rounded-lg overflow-auto max-h-80 text-sm font-mono whitespace-pre-wrap break-all"><code>{{ responseData }}</code></pre>
            </div>
            <div v-else class="h-48 flex items-center justify-center text-muted-foreground">
                <p class="text-sm">点击"发送"按钮查看响应</p>
            </div>
        </CardContent>
    </Card>
</template>
