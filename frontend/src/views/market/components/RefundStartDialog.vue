<script setup lang="ts">
// RefundStartDialog: refunds an order on the owner's own initiative.
// The order is found by its order number, which may collide across lines, so every match is
// listed; only fulfilled store and in-app orders paid online, and console orders, can be picked. The
// refund goes to the channel at once, after the order number is typed again to confirm; a console
// order's money went back offline, so it is booked as refunded instead.
import { computed, ref, watch } from 'vue';
import { Loader2, Search, Undo2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import api from '@/lib/axios';
import { dialogInputClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { cn } from '@/lib/utils';
import { formatFen } from '@/types/pricing';
import { REFUND_BLOCK_LABELS, REFUND_CHANNEL_LABELS, REFUND_TEXT_MAX, refundedOffline, type RefundCandidate } from '@/types/refund';
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';

const props = defineProps<{
    open: boolean;
    submitting: boolean;
    // An order number to look up as soon as the dialog opens, from the order page's refund button.
    initialOrder?: string;
}>();

const emit = defineEmits<{
    'update:open': [open: boolean];
    start: [purchaseId: string, reason: string, confirm: string];
    // An order that already has an ask under way: open that ask instead.
    openAsk: [askId: string];
}>();

const orderCode = ref('');
const searched = ref('');
const candidates = ref<RefundCandidate[]>([]);
const searching = ref(false);
const searchError = ref('');
const picked = ref('');
const reason = ref('');
const confirming = ref(false);
const confirmText = ref('');

watch(() => props.open, open => {
    if (!open) return;
    orderCode.value = searched.value = reason.value = picked.value = confirmText.value = searchError.value = '';
    candidates.value = [];
    confirming.value = false;
    const initial = props.initialOrder?.trim() ?? '';
    if (initial) {
        orderCode.value = initial;
        void search();
    }
}, { immediate: true });
watch(() => props.submitting, (now, before) => {
    if (before && !now) {
        confirming.value = false;
        confirmText.value = '';
    }
});

const selected = computed(() => candidates.value.find(candidate => candidate.purchase_id === picked.value) ?? null);
const trimmedReason = computed(() => reason.value.trim());
const reasonTooLong = computed(() => [...trimmedReason.value].length > REFUND_TEXT_MAX);
const canSubmit = computed(() => selected.value !== null && trimmedReason.value !== '' && !reasonTooLong.value && !props.submitting);
const confirmBlocked = computed(() => !selected.value || confirmText.value.trim() !== selected.value.order_code);
const offline = computed(() => selected.value !== null && refundedOffline(selected.value));
const confirmCopy = computed(() => {
    const amount = formatFen(selected.value?.amount_minor ?? 0);
    return offline.value
        ? {
            title: '登记已退', button: '登记已退',
            notice: `钱已在线下退回 ${amount}：登记后这一单直接转已退款，不经过待审，并收回这一单给的权益。`,
            short: '登记后转已退款，收回权益。',
        }
        : {
            title: '提交退款', button: '提交退款',
            notice: `提交渠道原路退回 ${amount} 到付款账户，不经过待审；退成后收回这一单给的权益。`,
            short: '提交渠道原路退回，退成后收回权益。',
        };
});

async function search() {
    const code = orderCode.value.trim();
    if (!code || searching.value) return;
    searching.value = true;
    try {
        const response = await api.get<{ items: RefundCandidate[] }>('/market/refunds/orders', { params: { order: code } });
        candidates.value = response.data.items ?? [];
        searched.value = code;
        searchError.value = '';
        picked.value = candidates.value.find(candidate => candidate.can_refund)?.purchase_id ?? '';
    } catch (err: unknown) {
        searchError.value = getErrorMessage(err, '订单暂时查不到，请稍后再试');
    } finally {
        searching.value = false;
    }
}

function submit() {
    if (!canSubmit.value) return;
    confirmText.value = '';
    confirming.value = true;
}

function confirm() {
    const candidate = selected.value;
    if (!candidate || confirmBlocked.value || props.submitting) return;
    emit('start', candidate.purchase_id, trimmedReason.value, confirmText.value.trim());
}
</script>

<template>
    <Dialog :open="open" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="refund-start-dialog" :show-close="false" class="max-w-[560px] sm:gap-2 sm:p-6">
            <DialogHeaderRow
                test-id="refund-start-dialog"
                :icon="Undo2"
                title="发起退款"
                description="按订单号找到已履约的网店或端内单，提交即原路退款"
                phone-description="找到订单，提交即原路退款"
            />
            <div class="max-h-[60vh] space-y-3 overflow-y-auto sm:border-y sm:border-border/60 sm:py-2">
                <div class="space-y-1.5">
                    <Label for="refund-start-order" class="text-xs font-medium text-muted-foreground">订单号</Label>
                    <div class="flex gap-2">
                        <Input
                            id="refund-start-order"
                            v-model="orderCode"
                            data-testid="refund-start-order"
                            autocomplete="off"
                            placeholder="8 位订单号，区分大小写"
                            :class="['app-control-panel h-9 min-w-0 flex-1 rounded-md font-mono', dialogInputClass]"
                            @keydown.enter.prevent="search"
                        />
                        <Button data-testid="refund-start-search" variant="outline" class="h-9 shrink-0" :disabled="!orderCode.trim() || searching" @click="search">
                            <Loader2 v-if="searching" class="w-4 h-4 mr-1.5 animate-spin" />
                            <Search v-else class="w-4 h-4 mr-1.5" />
                            查找
                        </Button>
                    </div>
                    <p v-if="searchError" data-testid="refund-start-error" class="text-xs text-destructive">{{ searchError }}</p>
                    <p v-else-if="searched && candidates.length === 0" data-testid="refund-start-none" class="text-xs text-muted-foreground">没有找到这个订单号的单</p>
                </div>

                <div v-if="candidates.length > 0" data-testid="refund-start-candidates" role="radiogroup" aria-label="选择要退款的订单" class="space-y-2">
                    <label
                        v-for="candidate in candidates"
                        :key="candidate.purchase_id"
                        data-testid="refund-start-candidate"
                        :class="cn(
                            'flex items-start gap-2.5 rounded-md border bg-muted/15 p-2.5 text-xs',
                            candidate.can_refund ? 'cursor-pointer border-border/70 hover:border-primary/40' : 'border-border/50 opacity-60',
                            picked === candidate.purchase_id && 'border-primary bg-primary/5',
                        )"
                    >
                        <input
                            v-model="picked"
                            type="radio"
                            name="refund-start-candidate"
                            class="mt-0.5 accent-primary"
                            :value="candidate.purchase_id"
                            :disabled="!candidate.can_refund"
                        />
                        <span class="min-w-0 flex-1 space-y-0.5">
                            <span class="flex min-w-0 items-center gap-1.5">
                                <span class="min-w-0 truncate font-medium text-foreground">{{ candidate.item_words }}</span>
                                <span class="shrink-0 font-mono font-semibold tabular-nums text-foreground">{{ formatFen(candidate.amount_minor) }}</span>
                            </span>
                            <span class="block truncate text-muted-foreground">
                                {{ candidate.app_name }} · {{ REFUND_CHANNEL_LABELS[candidate.channel] ?? candidate.channel }} · {{ candidate.paid_at ? formatDateTime(candidate.paid_at) : '未付款' }}
                            </span>
                            <span v-if="candidate.can_refund && refundedOffline(candidate)" data-testid="refund-start-offline" class="block truncate text-muted-foreground">
                                <span class="max-sm:hidden">线下已退：钱已在线下退回，这里只登记</span>
                                <span class="sm:hidden">线下已退，这里只登记</span>
                            </span>
                            <span v-if="!candidate.can_refund" data-testid="refund-start-block" class="flex items-center gap-1.5 text-warning">
                                {{ REFUND_BLOCK_LABELS[candidate.block] ?? '不能从这里退' }}
                                <button
                                    v-if="candidate.open_ask_id"
                                    type="button"
                                    data-testid="refund-start-open-ask"
                                    class="text-primary hover:underline"
                                    @click.prevent="emit('openAsk', candidate.open_ask_id)"
                                >
                                    去处理
                                </button>
                            </span>
                        </span>
                    </label>
                </div>

                <div v-if="selected" class="space-y-1.5">
                    <div class="flex items-center justify-between">
                        <Label for="refund-start-reason" class="text-xs font-medium text-muted-foreground">退款理由</Label>
                        <span :class="['font-mono text-[11px] tabular-nums', reasonTooLong ? 'text-destructive' : 'text-muted-foreground']">{{ [...reason].length }} / {{ REFUND_TEXT_MAX }}</span>
                    </div>
                    <Textarea
                        id="refund-start-reason"
                        v-model="reason"
                        data-testid="refund-start-reason"
                        rows="3"
                        placeholder="比如：用户找客服要求退款"
                        :class="cn('app-control-panel', dialogTextareaClass, 'min-h-[76px] resize-none text-sm')"
                        :disabled="submitting"
                    />
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="refund-start-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="!canSubmit" @click="submit">{{ confirmCopy.button }}</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <ActionConfirmDialog
        v-if="confirming && selected"
        :open="true"
        :title="confirmCopy.title"
        :description="`订单 ${selected.order_code} · ${formatFen(selected.amount_minor)}`"
        :notice="confirmCopy.notice"
        :notice-short="confirmCopy.short"
        :confirm-text="confirmCopy.button"
        :icon="Undo2"
        :is-processing="submitting"
        :confirm-disabled="confirmBlocked"
        data-test-id="refund-start-confirm"
        @update:open="value => { if (!value && !submitting) confirming = false; }"
        @confirm="confirm"
    >
        <template #body>
            <div class="space-y-1.5">
                <Label for="refund-start-confirm-code" class="block text-xs font-medium text-muted-foreground">输入订单号确认</Label>
                <p class="select-all break-all font-mono text-xs text-muted-foreground">{{ selected.order_code }}</p>
                <Input
                    id="refund-start-confirm-code"
                    v-model="confirmText"
                    data-testid="refund-start-confirm-code"
                    autocomplete="off"
                    :class="['app-control-panel h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]"
                />
            </div>
        </template>
    </ActionConfirmDialog>
</template>
