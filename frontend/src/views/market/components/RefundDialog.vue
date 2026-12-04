<script setup lang="ts">
// RefundDialog: one refund ask with the order it refunds, and the steps its state allows. A pending
// ask is approved or turned down; a failed refund is sent again, recorded as paid back, or declined.
// Steps that move money are confirmed by typing the order number.
import { computed, ref, watch } from 'vue';
import { Copy, Lightbulb, Loader2, Undo2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { usePermission } from '@/composables/usePermission';
import { useToast } from '@/composables/useToast';
import { dialogInputClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { cn } from '@/lib/utils';
import { endUserDisplayName } from '@/types/endUser';
import { PAY_CHANNEL_LABELS, PAY_WALLET_LABELS, type PayChannel, type PayWallet } from '@/types/merchantConfig';
import { formatFen } from '@/types/pricing';
import {
    REFUND_CHANNEL_LABELS, REFUND_ORIGIN_LABELS, REFUND_STATUS_CLASSES, REFUND_STATUS_LABELS, REFUND_TEXT_MAX, refundReclaimWords, type RefundAsk,
} from '@/types/refund';
import { formatDateTime } from '@/utils/formatters';

export type RefundMoneyStep = 'approve' | 'retry' | 'mark-refunded';

const props = defineProps<{
    item: RefundAsk | null;
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [open: boolean];
    // Steps that move money carry the typed order number; the others carry the answer.
    money: [step: RefundMoneyStep, verdict: string, confirm: string];
    reject: [verdict: string];
    decline: [verdict: string];
}>();

const toast = useToast();
const { can } = usePermission();
const canWriteRefund = computed(() => can('refund:write'));

const verdict = ref('');
const confirmStep = ref<RefundMoneyStep | null>(null);
const confirmText = ref('');
watch(() => props.item?.ask_id, () => {
    verdict.value = '';
    confirmStep.value = null;
    confirmText.value = '';
});
// A step finished or failed: the typed confirmation goes with it.
watch(() => props.submitting, (now, before) => {
    if (before && !now) {
        confirmStep.value = null;
        confirmText.value = '';
    }
});

const pending = computed(() => props.item?.status === 'Pending');
const failed = computed(() => props.item?.status === 'Failed');
const editable = computed(() => canWriteRefund.value && (pending.value || failed.value));
const trimmed = computed(() => verdict.value.trim());
const tooLong = computed(() => [...trimmed.value].length > REFUND_TEXT_MAX);
const count = computed(() => [...verdict.value].length);
const canTurnDown = computed(() => trimmed.value !== '' && !tooLong.value && !props.submitting);
const reclaim = computed(() => (props.item ? refundReclaimWords(props.item) : ''));

const orderFacts = computed(() => {
    const item = props.item;
    if (!item) return [];
    const wallet = PAY_WALLET_LABELS[item.wallet as PayWallet] ?? item.wallet;
    const channel = PAY_CHANNEL_LABELS[item.pay_channel as PayChannel] ?? item.pay_channel;
    const facts: Array<{ key: string; label: string; value: string; mono?: boolean }> = [
        { key: 'app', label: '软件线', value: item.app_name || item.app_id },
        { key: 'channel', label: '入口', value: REFUND_CHANNEL_LABELS[item.channel] ?? item.channel },
        { key: 'item', label: '商品', value: item.item_words },
        { key: 'amount', label: '金额', value: formatFen(item.amount_minor), mono: true },
        { key: 'pay', label: '付款方式', value: item.channel === 'Direct' ? '线下' : wallet && channel ? `${wallet} · ${channel}` : '—' },
        { key: 'paid', label: '付款时刻', value: item.paid_at ? formatDateTime(item.paid_at) : '—', mono: Boolean(item.paid_at) },
    ];
    if (item.buyer) facts.push({ key: 'buyer', label: '买家', value: endUserDisplayName(item.buyer) });
    if (item.card_total > 0) facts.push({ key: 'cards', label: '卡', value: `共 ${item.card_total} 张，已兑 ${item.card_redeemed} 张`, mono: true });
    return facts;
});

const askFacts = computed(() => {
    const item = props.item;
    if (!item) return [];
    const facts = [
        { key: 'ask-code', label: '申请号', value: item.display_code, mono: true },
        { key: 'origin', label: '来源', value: REFUND_ORIGIN_LABELS[item.origin], mono: false },
        { key: 'submitted', label: '提交时刻', value: formatDateTime(item.submitted_at), mono: true },
    ];
    if (item.created_by_name) facts.push({ key: 'created-by', label: '发起人', value: item.created_by_name, mono: false });
    return facts;
});

const confirmCopy = computed(() => {
    const item = props.item;
    if (!item || !confirmStep.value) return null;
    const money = `退回 ${formatFen(item.amount_minor)} 到付款账户。${reclaim.value}`;
    switch (confirmStep.value) {
    case 'approve':
        return { title: '批准退款', button: '批准退款', notice: `提交渠道原路${money}`, short: '提交渠道原路退回，退成后收回权益。' };
    case 'retry':
        return { title: '重新提交退款', button: '重新提交', notice: `沿用原来的退款单号再提交一次，原路${money}`, short: '沿用原退款单号再提交一次。' };
    default:
        return {
            title: '标记已退', button: '标记已退',
            notice: `只在钱已经从渠道商户后台或线下退回时用：这一单转已退款，${reclaim.value}`,
            short: '钱已在渠道或线下退回时用：转已退款并收回权益。',
        };
    }
});
const confirmBlocked = computed(() => !props.item || confirmText.value.trim() !== props.item.order_code);

const factLabelClass = 'shrink-0 text-xs text-muted-foreground';
const factValueClass = 'min-w-0 truncate text-right text-xs text-foreground';

async function copyOrderCode() {
    if (!props.item) return;
    try {
        await navigator.clipboard.writeText(props.item.order_code);
        toast.success('已复制');
    } catch {
        toast.error('复制失败，请手动选中');
    }
}

function focusFirst(event: Event) {
    event.preventDefault();
    const first = editable.value
        ? document.getElementById('refund-verdict')
        : document.querySelector<HTMLElement>('[data-testid="refund-dialog-close-button"]');
    first?.focus();
}

function askMoneyStep(step: RefundMoneyStep) {
    if (props.submitting || (step === 'approve' && tooLong.value)) return;
    confirmText.value = '';
    confirmStep.value = step;
}

function confirmMoneyStep() {
    const step = confirmStep.value;
    if (!step || confirmBlocked.value || props.submitting) return;
    emit('money', step, trimmed.value, confirmText.value.trim());
}

function turnDown() {
    if (!canTurnDown.value) return;
    if (pending.value) emit('reject', trimmed.value);
    else emit('decline', trimmed.value);
}
</script>

<template>
    <Dialog v-if="item" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="refund-dialog" :show-close="false" class="max-w-[640px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirst">
            <DialogHeaderRow
                test-id="refund-dialog"
                :icon="Undo2"
                title="退款申请"
                :description="item.channel === 'Direct' ? '后台单的钱在线下退回，这里只登记' : '一条申请退整单，钱原路退回付款账户'"
                :phone-description="item.channel === 'Direct' ? '钱在线下退回' : '退整单，钱原路退回'"
            />
            <div data-testid="refund-dialog-body" class="max-h-[60vh] space-y-3 overflow-y-auto sm:border-y sm:border-border/60 sm:py-2">
                <div class="flex min-w-0 flex-wrap items-center gap-2">
                    <Badge data-testid="refund-dialog-status" :class="cn('h-5 shrink-0 whitespace-nowrap px-1.5 text-[10px] shadow-none', REFUND_STATUS_CLASSES[item.status] ?? 'border-border/70 bg-transparent font-normal text-muted-foreground')">
                        {{ REFUND_STATUS_LABELS[item.status] ?? item.status }}
                    </Badge>
                    <span class="text-xs text-muted-foreground">订单</span>
                    <span data-testid="refund-dialog-order" class="select-all font-mono text-xs text-foreground">{{ item.order_code }}</span>
                    <TooltipButton data-testid="refund-dialog-copy" label="复制订单号" variant="ghost" size="icon" class="h-6 w-6 text-muted-foreground hover:text-foreground" @click="copyOrderCode">
                        <Copy class="h-3.5 w-3.5" />
                    </TooltipButton>
                </div>

                <div class="grid gap-3 sm:grid-cols-2">
                    <section data-testid="refund-dialog-order-facts" class="space-y-1.5 rounded-md border border-border/60 bg-muted/15 p-2.5">
                        <h3 class="text-xs font-medium text-muted-foreground">订单</h3>
                        <dl class="space-y-1">
                            <div v-for="fact in orderFacts" :key="fact.key" class="flex items-center justify-between gap-3">
                                <dt :class="factLabelClass">{{ fact.label }}</dt>
                                <dd :data-testid="`refund-dialog-${fact.key}`" :class="cn(factValueClass, fact.mono && 'font-mono tabular-nums')">{{ fact.value }}</dd>
                            </div>
                        </dl>
                    </section>
                    <section data-testid="refund-dialog-ask-facts" class="space-y-1.5 rounded-md border border-border/60 bg-muted/15 p-2.5">
                        <h3 class="text-xs font-medium text-muted-foreground">申请</h3>
                        <dl class="space-y-1">
                            <div v-for="fact in askFacts" :key="fact.key" class="flex items-center justify-between gap-3">
                                <dt :class="factLabelClass">{{ fact.label }}</dt>
                                <dd :data-testid="`refund-dialog-${fact.key}`" :class="cn(factValueClass, fact.mono && 'font-mono tabular-nums')">{{ fact.value }}</dd>
                            </div>
                        </dl>
                        <p data-testid="refund-dialog-reason" class="whitespace-pre-wrap break-words border-t border-border/60 pt-1.5 text-xs text-foreground">{{ item.reason }}</p>
                    </section>
                </div>

                <div data-testid="refund-dialog-reclaim" class="flex gap-2 rounded-md bg-muted/40 p-2.5 text-xs text-muted-foreground">
                    <Lightbulb class="mt-0.5 h-3.5 w-3.5 shrink-0 text-primary" />
                    <p class="max-sm:hidden">{{ item.status === 'Refunded' ? '已收回：' : '退成后：' }}{{ reclaim }}</p>
                    <p class="sm:hidden">{{ item.status === 'Refunded' ? '已收回：' : '退成后：' }}{{ refundReclaimWords(item, true) }}</p>
                </div>

                <section v-if="failed" data-testid="refund-dialog-failure" class="space-y-1 rounded-md border border-destructive/30 bg-destructive/5 p-2.5">
                    <h3 class="text-xs font-bold text-destructive">渠道的答复</h3>
                    <p data-testid="refund-dialog-fail-reason" class="whitespace-pre-wrap break-words text-xs text-foreground">{{ item.fail_reason || '没有给出原因' }}</p>
                </section>

                <section v-if="item.status === 'Refunding'" data-testid="refund-dialog-refunding" class="space-y-1 rounded-md border border-border/60 bg-muted/15 p-2.5 text-xs">
                    <p class="text-foreground">正在等渠道确认，每隔一段时间自动查一次</p>
                    <p class="text-muted-foreground">退款单号 <span class="font-mono">{{ item.out_refund_no }}</span> · <span class="font-mono tabular-nums">{{ item.reviewed_at ? formatDateTime(item.reviewed_at) : '—' }}</span> 提交</p>
                </section>

                <div v-if="editable" class="space-y-1.5">
                    <div class="flex items-center justify-between">
                        <Label for="refund-verdict" class="text-xs font-medium text-muted-foreground">{{ pending ? '答复买家' : '不退的理由' }}</Label>
                        <span data-testid="refund-verdict-count" :class="['font-mono text-[11px] tabular-nums', tooLong ? 'text-destructive' : 'text-muted-foreground']">{{ count }} / {{ REFUND_TEXT_MAX }}</span>
                    </div>
                    <Textarea
                        id="refund-verdict"
                        v-model="verdict"
                        data-testid="refund-verdict"
                        rows="3"
                        :placeholder="pending ? '驳回必须写，批准可不写；买家在订单页能看到' : '决定不退时写明原因；重新提交与标记已退不用写'"
                        :class="cn('app-control-panel', dialogTextareaClass, 'min-h-[76px] resize-none text-sm')"
                        :disabled="submitting"
                    />
                </div>
                <section v-else-if="item.status !== 'Refunding'" data-testid="refund-dialog-outcome" class="space-y-1 rounded-md border border-border/60 bg-muted/15 p-2.5">
                    <h3 class="text-xs font-medium text-muted-foreground">{{ item.status === 'Refunded' ? '已退款' : '已驳回' }}</h3>
                    <p v-if="item.verdict" data-testid="refund-dialog-verdict" class="whitespace-pre-wrap break-words text-sm text-foreground">{{ item.verdict }}</p>
                    <p data-testid="refund-dialog-resolved" class="text-xs text-muted-foreground">
                        {{ item.reviewed_by_name || '—' }} · <span class="font-mono tabular-nums">{{ item.resolved_at ? formatDateTime(item.resolved_at) : '—' }}</span>
                        <template v-if="item.status === 'Refunded' && item.out_refund_no"> · 退款单号 <span class="font-mono">{{ item.out_refund_no }}</span></template>
                    </p>
                </section>
            </div>
            <DialogFooter>
                <template v-if="pending">
                    <Button data-testid="refund-reject" variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="!canTurnDown" @click="turnDown">驳回</Button>
                    <Button data-testid="refund-approve" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting || tooLong" @click="askMoneyStep('approve')">
                        <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                        批准退款
                    </Button>
                </template>
                <template v-else-if="failed">
                    <Button data-testid="refund-decline" variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="!canTurnDown" @click="turnDown">不退了</Button>
                    <Button data-testid="refund-mark-refunded" variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="askMoneyStep('mark-refunded')">标记已退</Button>
                    <Button data-testid="refund-retry" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="askMoneyStep('retry')">
                        <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                        重新提交
                    </Button>
                </template>
                <Button v-else data-testid="refund-dialog-close-button" variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="emit('update:open', false)">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <ActionConfirmDialog
        v-if="item && confirmCopy"
        :open="true"
        :title="confirmCopy.title"
        :description="`订单 ${item.order_code} · ${formatFen(item.amount_minor)}`"
        :notice="confirmCopy.notice"
        :notice-short="confirmCopy.short"
        :confirm-text="confirmCopy.button"
        :icon="Undo2"
        :is-processing="submitting"
        :confirm-disabled="confirmBlocked"
        data-test-id="refund-confirm"
        @update:open="open => { if (!open && !submitting) confirmStep = null; }"
        @confirm="confirmMoneyStep"
    >
        <template #body>
            <div class="space-y-1.5">
                <Label for="refund-confirm-code" class="block text-xs font-medium text-muted-foreground">输入订单号确认</Label>
                <p class="select-all break-all font-mono text-xs text-muted-foreground">{{ item.order_code }}</p>
                <Input
                    id="refund-confirm-code"
                    v-model="confirmText"
                    data-testid="refund-confirm-code"
                    autocomplete="off"
                    :class="['app-control-panel h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]"
                />
            </div>
        </template>
    </ActionConfirmDialog>
</template>
