<script setup lang="ts">
// SupplyOrderCodesDialog: hands the agent the numbers of his wholesale cards that can still be
// redeemed. Every opening fetches again and the server records each fetch for the owner, so the
// dialog never fetches on its own beyond the one call per opening or retry.
import { ref, watch } from 'vue';
import { useClipboard } from '@vueuse/core';
import { Copy, Download, KeyRound, Loader2, RefreshCw } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';

const props = defineProps<{
    // The supply order whose numbers to fetch; empty closes the dialog.
    orderNo: string;
}>();

const emit = defineEmits<{
    close: [];
}>();

const toast = useToast();
const { copy } = useClipboard();

const loading = ref(false);
const loadError = ref('');
const codes = ref<string[] | null>(null);
// The order whose numbers are fetched. Each fetch takes a number so a late answer to an earlier
// one is dropped.
const shownOrderNo = ref('');
let fetchSeq = 0;

watch(() => props.orderNo, orderNo => {
    if (!orderNo) return;
    shownOrderNo.value = orderNo;
    void fetchCodes();
}, { immediate: true });

async function fetchCodes() {
    const seq = ++fetchSeq;
    loading.value = true;
    loadError.value = '';
    codes.value = null;
    try {
        const response = await api.post(`/agent/supply/orders/${encodeURIComponent(shownOrderNo.value)}/codes`);
        if (seq !== fetchSeq) return;
        codes.value = response.data?.codes || [];
    } catch (err: unknown) {
        if (seq !== fetchSeq) return;
        loadError.value = getErrorMessage(err, '取卡号失败，请稍后再试');
    } finally {
        if (seq === fetchSeq) loading.value = false;
    }
}

async function copyAll() {
    try {
        await copy((codes.value || []).join('\n'));
        toast.success('已复制全部卡号');
    } catch {
        toast.error('复制失败，请改用下载 TXT');
    }
}

function downloadCodes() {
    const blob = new Blob([(codes.value || []).join('\r\n') + '\r\n'], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `hexlm-supply-${shownOrderNo.value}.txt`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
}
</script>

<template>
    <!-- Mounted only while open: it opens over the order detail dialog, and a portal mounted with the
         page would sit under that dialog. -->
    <Dialog v-if="orderNo" :open="true" @update:open="value => { if (!value) emit('close'); }">
        <DialogContent data-testid="supply-order-codes-dialog" :show-close="false" class="max-w-[560px] sm:gap-3 sm:p-6">
            <DialogHeaderRow
                test-id="supply-order-codes"
                :icon="KeyRound"
                title="取卡号"
                description="只给还能兑换的卡，每取一次都记入提卡审计"
                phone-description="只给能兑换的卡，每取一次都记审计"
            />

            <div data-testid="supply-order-codes-body" class="sm:border-y sm:border-border/60 sm:py-3">
                <div v-if="loading" class="flex h-32 items-center justify-center text-sm text-muted-foreground">
                    <Loader2 class="mr-2 h-4 w-4 animate-spin" />
                    正在取卡号
                </div>
                <div v-else-if="loadError" data-testid="supply-order-codes-error" class="flex h-32 flex-col items-center justify-center gap-3 text-center text-sm text-muted-foreground">
                    {{ loadError }}
                    <Button data-testid="supply-order-codes-retry" variant="outline" size="sm" @click="fetchCodes">
                        <RefreshCw class="mr-1.5 h-3.5 w-3.5" /> 重新获取
                    </Button>
                </div>
                <div v-else-if="codes && codes.length === 0" data-testid="supply-order-codes-empty" class="flex h-32 flex-col items-center justify-center gap-1 text-center">
                    <p class="text-sm font-medium">没有还能兑换的卡</p>
                    <p class="text-xs text-muted-foreground">这张单的卡都已兑换、吊销或过期</p>
                </div>
                <div v-else-if="codes" class="space-y-2">
                    <p data-testid="supply-order-codes-summary" class="text-xs text-muted-foreground">
                        还能兑换 <span class="font-semibold text-foreground tabular-nums">{{ codes.length }}</span> 张<span class="max-sm:hidden">；卡没兑掉之前可以再来取，已兑、吊销、过期的不再给</span>
                    </p>
                    <ol data-testid="supply-order-codes-list" class="max-h-56 space-y-1 overflow-y-auto rounded-lg border border-border/60 bg-muted/20 p-3 font-mono text-sm text-foreground">
                        <li v-for="code in codes" :key="code" class="select-all break-all">{{ code }}</li>
                    </ol>
                </div>
            </div>

            <DialogFooter>
                <template v-if="codes && codes.length > 0">
                    <Button data-testid="supply-order-codes-download" variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="downloadCodes">
                        <Download class="mr-1.5 h-4 w-4" /> 下载 TXT
                    </Button>
                    <Button data-testid="supply-order-codes-copy" variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="copyAll">
                        <Copy class="mr-1.5 h-4 w-4" /> 复制全部
                    </Button>
                </template>
                <Button data-testid="supply-order-codes-done" class="sm:h-8 sm:px-3 sm:py-0" @click="emit('close')">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
