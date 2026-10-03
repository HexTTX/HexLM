<script setup lang="ts">
// WholesaleCodesDialog: the numbers of the cards of a paid wholesale order that can still be
// redeemed (FD 32.6). They are worked out when asked for, so the agent may come back for them until
// the cards are gone; each fetch that gives numbers is recorded for the owner.
import { ref, watch } from 'vue';
import { useClipboard } from '@vueuse/core';
import { Copy, Download, KeyRound, Loader2, RefreshCw } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import type { WholesaleOrder } from '@/types/wholesale';
import { getErrorMessage } from '@/utils/errors';

const props = defineProps<{
    // The order whose numbers to fetch, or null when closed.
    order: WholesaleOrder | null;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    // The batch of the order on the agent's card page.
    openBatch: [order: WholesaleOrder];
}>();

const toast = useToast();
const { copy } = useClipboard({ legacy: true });

const codes = ref<string[]>([]);
const loading = ref(false);
const loadError = ref('');

async function fetchCodes(order: WholesaleOrder) {
    loading.value = true;
    loadError.value = '';
    codes.value = [];
    try {
        const response = await api.post<{ codes: string[] }>(`/agent/wholesale/orders/${encodeURIComponent(order.purchase_id)}/codes`);
        if (props.order?.purchase_id === order.purchase_id) codes.value = response.data.codes ?? [];
    } catch (err: unknown) {
        if (props.order?.purchase_id === order.purchase_id) loadError.value = getErrorMessage(err, '卡号暂时取不到，请稍后再试');
    } finally {
        loading.value = false;
    }
}

watch(() => props.order, order => {
    if (order) void fetchCodes(order);
}, { immediate: true });

function copyAll() {
    copy(codes.value.join('\n'));
    toast.success('已复制全部卡号');
}

function downloadCodes() {
    const order = props.order;
    if (!order || codes.value.length === 0) return;
    const blob = new Blob([codes.value.join('\r\n') + '\r\n'], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `hexlm-wholesale-${order.order_code}.txt`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
}
</script>

<template>
    <Dialog v-if="order" :open="true" @update:open="value => emit('update:open', value)">
        <DialogContent data-testid="wholesale-codes-dialog" class="max-w-[560px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle data-testid="wholesale-codes-title" class="flex items-center">
                    <KeyRound class="w-5 h-5 mr-2 text-primary" />
                    取卡号
                </DialogTitle>
                <DialogDescription>订单 {{ order.order_code }} · {{ order.item_words }}</DialogDescription>
            </DialogHeader>
            <div data-testid="wholesale-codes-body" class="space-y-2">
                <div v-if="loading" class="flex h-24 items-center justify-center text-sm text-muted-foreground">
                    <Loader2 class="w-4 h-4 mr-2 animate-spin" />
                    正在取卡号
                </div>
                <div v-else-if="loadError" data-testid="wholesale-codes-error" class="flex h-24 flex-col items-center justify-center gap-3 text-sm text-muted-foreground">
                    {{ loadError }}
                    <Button data-testid="wholesale-codes-retry" variant="outline" size="sm" @click="fetchCodes(order)">
                        <RefreshCw class="w-3.5 h-3.5 mr-1.5" /> 重新取
                    </Button>
                </div>
                <p v-else-if="codes.length === 0" data-testid="wholesale-codes-none" class="py-6 text-center text-sm text-muted-foreground">这张单底下没有还能兑换的卡</p>
                <template v-else>
                    <p data-testid="wholesale-codes-count" class="text-xs text-muted-foreground">
                        <span class="max-sm:hidden">还能兑换的 {{ codes.length }} 张；卡没兑掉之前可以再来取，每取一次都会留记录</span>
                        <span class="sm:hidden">还能兑换的 {{ codes.length }} 张，可以再来取</span>
                    </p>
                    <ol data-testid="wholesale-codes" class="max-h-64 space-y-1 overflow-y-auto rounded-md border border-border/60 bg-muted/20 p-3 font-mono text-sm text-foreground">
                        <li v-for="code in codes" :key="code" class="select-all">{{ code }}</li>
                    </ol>
                </template>
            </div>
            <DialogFooter class="gap-2 sm:border-t sm:pt-4">
                <Button data-testid="wholesale-codes-batch" variant="ghost" class="sm:mr-auto" @click="emit('openBatch', order)">查看批次</Button>
                <Button data-testid="wholesale-codes-download" variant="outline" :disabled="codes.length === 0" @click="downloadCodes">
                    <Download class="w-4 h-4 mr-1.5" /> 下载 TXT
                </Button>
                <Button data-testid="wholesale-codes-copy" variant="outline" :disabled="codes.length === 0" @click="copyAll">
                    <Copy class="w-4 h-4 mr-1.5" /> 复制全部
                </Button>
                <Button data-testid="wholesale-codes-close" @click="emit('update:open', false)">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
