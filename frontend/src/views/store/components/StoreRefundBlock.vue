<script setup lang="ts">
// StoreRefundBlock: the refund part of an order page. It shows the latest ask with the
// seller's answer as written, and while the line allows it, offers to ask within the window after
// payment. Asking refunds nothing on the spot; the seller decides.
import { computed, ref, watch } from 'vue';
import { Loader2, Undo2 } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Textarea } from '@/components/ui/textarea';
import { STORE_REFUND_REASON_MAX, STORE_REFUND_STATUS_WORDS, type StoreRefundView } from '@/types/store';

const props = defineProps<{
    refund: StoreRefundView;
    submitting: boolean;
    error: string;
}>();

const emit = defineEmits<{
    ask: [reason: string];
}>();

const open = ref(false);
const reason = ref('');
const trimmed = computed(() => reason.value.trim());
const count = computed(() => [...reason.value].length);
const tooLong = computed(() => [...trimmed.value].length > STORE_REFUND_REASON_MAX);
const canSubmit = computed(() => trimmed.value !== '' && !tooLong.value && !props.submitting);
// The latest ask, unless the order itself already says it was refunded.
const shown = computed(() => (props.refund.status && props.refund.status !== 'Refunded' ? props.refund.status : null));

// A finished ask closes the dialog; a refused one keeps it open with what went wrong.
watch(() => props.submitting, (now, before) => {
    if (before && !now && !props.error) {
        open.value = false;
        reason.value = '';
    }
});

function submit() {
    if (canSubmit.value) emit('ask', trimmed.value);
}
</script>

<template>
    <div data-testid="order-refund" class="mt-4 space-y-2 border-t border-border/60 pt-4">
        <div v-if="shown" data-testid="order-refund-ask" class="space-y-1 text-sm">
            <p class="flex items-center gap-1.5">
                <Undo2 class="h-4 w-4 shrink-0 text-muted-foreground" />
                <span class="text-muted-foreground">退款申请</span>
                <span data-testid="order-refund-status" :class="shown === 'Rejected' ? 'text-warning' : 'text-foreground'">{{ STORE_REFUND_STATUS_WORDS[shown] }}</span>
            </p>
            <p v-if="refund.reason" data-testid="order-refund-reason" class="whitespace-pre-wrap break-words text-xs text-muted-foreground">你的理由：{{ refund.reason }}</p>
            <p v-if="shown === 'Rejected' && refund.verdict" data-testid="order-refund-verdict" class="whitespace-pre-wrap break-words text-xs text-foreground">卖家答复：{{ refund.verdict }}</p>
        </div>
        <div v-if="refund.can_ask" class="flex items-center justify-between gap-3">
            <p data-testid="order-refund-window" class="text-xs text-muted-foreground">付款后 {{ refund.window_hours }} 小时内可申请</p>
            <Button data-testid="order-refund-open" variant="outline" size="sm" class="h-8 shrink-0 text-xs" @click="open = true">
                {{ shown === 'Rejected' ? '再次申请' : '申请退款' }}
            </Button>
        </div>
    </div>

    <Dialog :open="open" @update:open="value => { if (!submitting) open = value; }">
        <DialogContent data-testid="order-refund-dialog" class="max-w-[360px]">
            <DialogHeader>
                <DialogTitle class="flex items-center gap-2 text-base">
                    <Undo2 class="h-4 w-4 text-primary" /> 申请退款
                </DialogTitle>
                <DialogDescription class="text-xs">卖家同意后，钱原路退回付款账户，卡号作废</DialogDescription>
            </DialogHeader>
            <form class="space-y-2" @submit.prevent="submit">
                <div class="flex items-center justify-between text-xs">
                    <label for="order-refund-reason" class="font-medium">退款理由</label>
                    <span data-testid="order-refund-count" :class="tooLong ? 'text-destructive' : 'text-muted-foreground'">{{ count }} / {{ STORE_REFUND_REASON_MAX }}</span>
                </div>
                <Textarea
                    id="order-refund-reason"
                    v-model="reason"
                    data-testid="order-refund-input"
                    rows="3"
                    placeholder="写下为什么要退，卖家会看到"
                    class="app-control-panel min-h-[76px] resize-none bg-background/70 text-sm"
                    :disabled="submitting"
                />
                <p v-if="error" data-testid="order-refund-error" class="text-xs text-destructive">{{ error }}</p>
                <Button type="submit" data-testid="order-refund-submit" class="w-full" :disabled="!canSubmit">
                    <Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />
                    提交申请
                </Button>
            </form>
        </DialogContent>
    </Dialog>
</template>
