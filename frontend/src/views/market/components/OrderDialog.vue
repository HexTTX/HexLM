<script setup lang="ts">
// OrderDialog: one order with what it sold, how it was paid and who bought it, and the steps its
// entry and state allow. A console order waiting for its money is voided or booked as paid; booking
// hands out what it sold and is confirmed by typing the order number. A
// fulfilled order is refunded from the refund page.
import { computed, ref, watch } from 'vue';
import { Ban, Copy, Layers, Lightbulb, Loader2, Receipt, Undo2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { usePermission } from '@/composables/usePermission';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { cn } from '@/lib/utils';
import { endUserDisplayName } from '@/types/endUser';
import { PAY_CHANNEL_LABELS, PAY_WALLET_LABELS, type PayChannel, type PayWallet } from '@/types/merchantConfig';
import {
    OFFLINE_REF_MAX, ORDER_OVERDUE_CLASS, ORDER_OVERDUE_LABEL, ORDER_SOURCE_FILTERS, ORDER_STATUS_CLASSES, ORDER_STATUS_LABELS,
    REFUND_UNDER_WAY, isConsoleOrder, orderDiscountLine, parseSeatOrderCode, seatOrderLine, type Order,
} from '@/types/order';
import { formatFen } from '@/types/pricing';
import { REFUND_STATUS_LABELS, type RefundStatus } from '@/types/refund';
import { wholesaleCards, wholesalePackCards } from '@/types/wholesale';
import { formatDateTime } from '@/utils/formatters';

const props = defineProps<{
    item: Order | null;
    submitting: boolean;
    // Opened from the sales ledger, which moves no money: no booking, voiding or refunding, only
    // the links to the card batch and the refund ask.
    readonly?: boolean;
}>();

const emit = defineEmits<{
    'update:open': [open: boolean];
    void: [];
    markPaid: [offlineRef: string, confirm: string];
    // Opens the refund page's start dialog on this order.
    refund: [];
    // Opens the refund ask already on this order.
    openAsk: [askId: string];
    // Opens the card batch this order minted.
    openBatch: [];
}>();

const toast = useToast();
const { can } = usePermission();
const canVoidOrder = computed(() => can('pricing:update'));
const canMarkPaidAction = computed(() => can('order:mark-paid'));
const canWriteRefund = computed(() => can('refund:write'));

const offlineRef = ref('');
const voiding = ref(false);
const confirmingPaid = ref(false);
const confirmText = ref('');
watch(() => props.item?.purchase_id, () => {
    offlineRef.value = confirmText.value = '';
    voiding.value = confirmingPaid.value = false;
});
// A step finished or failed: its confirmation closes, and the typed reference stays for a retry.
watch(() => props.submitting, (now, before) => {
    if (before && !now) {
        voiding.value = confirmingPaid.value = false;
        confirmText.value = '';
    }
});

const awaiting = computed(() => !props.readonly && (canVoidOrder.value || canMarkPaidAction.value) && props.item !== null && props.item.status === 'Created' && isConsoleOrder(props.item));
const trimmedRef = computed(() => offlineRef.value.trim());
const refTooLong = computed(() => trimmedRef.value.length > OFFLINE_REF_MAX);
const canMarkPaid = computed(() => canMarkPaidAction.value && trimmedRef.value !== '' && !refTooLong.value && !props.submitting);
const confirmBlocked = computed(() => !props.item || confirmText.value.trim() !== props.item.order_code);
const refundUnderWay = computed(() => props.item !== null && REFUND_UNDER_WAY.includes(props.item.refund_status));
// A fulfilled order is refunded from the refund page: online orders through their channel, console
// orders by booking the money returned offline.
const refundAction = computed(() => {
    const item = props.item;
    if (props.readonly || !canWriteRefund.value || !item || item.status !== 'Fulfilled' || refundUnderWay.value) return '';
    if (item.source === 'direct') return '登记已退';
    return item.source === 'shop' || item.source === 'in_app' ? '退款' : '';
});

const state = computed(() => {
    const item = props.item;
    if (!item) return { label: '', class: '' };
    return item.overdue
        ? { label: ORDER_OVERDUE_LABEL, class: ORDER_OVERDUE_CLASS }
        : {
            label: ORDER_STATUS_LABELS[item.status] ?? item.status,
            class: ORDER_STATUS_CLASSES[item.status] ?? 'border-border/70 bg-transparent font-normal text-muted-foreground',
        };
});

const orderFacts = computed(() => {
    const item = props.item;
    if (!item) return [];
    const facts: Array<{ key: string; label: string; value: string; mono?: boolean }> = [
        { key: 'app', label: '软件线', value: item.app_name || item.app_id },
        { key: 'source', label: '入口', value: ORDER_SOURCE_FILTERS.find(option => option.value === item.source)?.label ?? item.source },
        { key: 'item', label: '商品', value: item.item_words },
    ];
    const seats = seatOrderLine(item);
    if (seats) facts.push({ key: 'seats', label: '席位', value: seats });
    // A wholesale order is bought in packs; a pack of rebind codes holds several cards.
    if (item.source === 'wholesale') {
        const cards = wholesaleCards(item);
        const packs = wholesalePackCards(item.item_type, item.item_code) > 1 ? `${item.quantity} 份 · ` : '';
        facts.push({ key: 'quantity', label: '数量', value: `${packs}${cards} 张`, mono: true });
    }
    const discount = orderDiscountLine(item);
    if (discount) facts.push({ key: 'discount', label: '优惠', value: discount });
    facts.push(
        { key: 'amount', label: '金额', value: formatFen(item.amount_minor), mono: true },
        { key: 'purchased', label: '下单时刻', value: formatDateTime(item.purchased_at), mono: true },
    );
    if (item.fulfilled_at) facts.push({ key: 'fulfilled', label: '履约时刻', value: formatDateTime(item.fulfilled_at), mono: true });
    return facts;
});

const payFacts = computed(() => {
    const item = props.item;
    if (!item) return [];
    if (isConsoleOrder(item)) {
        return [
            { key: 'pay', label: '付款方式', value: '线下', mono: false },
            { key: 'offline-ref', label: '线下流水号', value: item.platform_txn_id || '还没登记', mono: Boolean(item.platform_txn_id) },
            { key: 'paid', label: '登记时刻', value: item.paid_at ? formatDateTime(item.paid_at) : '—', mono: Boolean(item.paid_at) },
        ];
    }
    const wallet = PAY_WALLET_LABELS[item.wallet as PayWallet] ?? item.wallet;
    const channel = PAY_CHANNEL_LABELS[item.pay_channel as PayChannel] ?? item.pay_channel;
    return [
        { key: 'pay', label: '付款方式', value: wallet && channel ? `${wallet} · ${channel}` : '—', mono: false },
        { key: 'out-trade-no', label: '商户单号', value: item.out_trade_no || '—', mono: Boolean(item.out_trade_no) },
        { key: 'txn', label: '平台流水号', value: item.platform_txn_id || '—', mono: Boolean(item.platform_txn_id) },
        { key: 'paid', label: '付款时刻', value: item.paid_at ? formatDateTime(item.paid_at) : '—', mono: Boolean(item.paid_at) },
    ];
});

// Who bought it; facts the order does not have are left out, and so is the panel when none are left.
const buyerFacts = computed(() => {
    const item = props.item;
    if (!item) return [];
    const facts: Array<{ key: string; label: string; value: string }> = [];
    if (item.buyer) facts.push({ key: 'buyer', label: '用户', value: endUserDisplayName(item.buyer) });
    if (item.advertiser) facts.push({ key: 'advertiser', label: '广告主', value: item.advertiser });
    if (item.buyer_org_name) facts.push({ key: 'org', label: '企业', value: item.buyer_org_name });
    if (item.buyer_agent_name) facts.push({ key: 'agent', label: '游商', value: item.buyer_agent_name });
    if (item.sold_by_agent_name) facts.push({ key: 'sold-by', label: '记给游商', value: item.sold_by_agent_name });
    if (item.created_by_name) facts.push({ key: 'created-by', label: '开单人', value: item.created_by_name });
    return facts;
});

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
    const first = awaiting.value
        ? document.getElementById('order-offline-ref')
        : document.querySelector<HTMLElement>('[data-testid="order-dialog-footer"] button:last-child');
    first?.focus();
}

// What booking does and what voiding means, by entry: a wholesale order mints its cards and is
// never refunded.
const paidNotice = computed(() => {
    const item = props.item;
    if (!item) return { full: '', short: '' };
    if (item.source === 'wholesale') {
        return {
            full: `线下流水号 ${trimmedRef.value}。登记即在这张单底下铸 ${wholesaleCards(item)} 张卡，游商在批发订单里取卡号，这一单转已履约；登记后不能退。`,
            short: `登记即铸 ${wholesaleCards(item)} 张卡，登记后不能退。`,
        };
    }
    return {
        full: `线下流水号 ${trimmedRef.value}。登记即发放：${grantWords(item)}，这一单转已履约；发不出去就不登记。`,
        short: '登记即发放，这一单转已履约。',
    };
});

// What booking hands out: an ad nothing, a seat order seats or a longer term, anything else rights.
function grantWords(item: Order): string {
    if (item.advertiser) return '广告单只记一笔账';
    const seats = item.item_type === 'SeatPack' ? parseSeatOrderCode(item.item_code) : null;
    if (seats?.add) return `企业当场加 ${item.quantity} 席`;
    if (seats) return `企业到期日往后推 ${seats.periodDays} 天，席位改成 ${item.quantity} 席`;
    return '权益当场加到买家身上，换机码当场铸出';
}
const voidNotice = computed(() => (props.item?.source === 'wholesale'
    ? { full: '这张批发单还没登记收款。作废后转已关闭，不能再登记收款，也不会铸卡。', short: '作废后转已关闭，不会铸卡。' }
    : { full: '这一单还没登记收款。作废后转已关闭，不能再登记收款；钱要是已经收了，先登记收款，再到退款审批登记已退。', short: '作废后转已关闭，不能再登记收款。' }));

function askMarkPaid() {
    if (!canMarkPaid.value) return;
    confirmText.value = '';
    confirmingPaid.value = true;
}

function confirmMarkPaid() {
    if (confirmBlocked.value || props.submitting) return;
    emit('markPaid', trimmedRef.value, confirmText.value.trim());
}
</script>

<template>
    <Dialog v-if="item" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="order-dialog" :show-close="false" class="max-w-[640px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirst">
            <DialogHeaderRow
                test-id="order-dialog"
                :icon="Receipt"
                title="交易订单"
                description="金额按下单那一刻的价目，改价不影响"
                phone-description="金额按下单时的价目"
            />
            <div data-testid="order-dialog-body" class="max-h-[60vh] space-y-3 overflow-y-auto sm:border-y sm:border-border/60 sm:py-2">
                <div class="flex min-w-0 flex-wrap items-center gap-2">
                    <Badge data-testid="order-dialog-status" :class="cn('h-5 shrink-0 whitespace-nowrap px-1.5 text-[10px] shadow-none', state.class)">
                        {{ state.label }}
                    </Badge>
                    <span class="text-xs text-muted-foreground">订单</span>
                    <span data-testid="order-dialog-code" class="select-all font-mono text-xs text-foreground">{{ item.order_code }}</span>
                    <TooltipButton data-testid="order-dialog-copy" label="复制订单号" variant="ghost" size="icon" class="h-6 w-6 text-muted-foreground hover:text-foreground" @click="copyOrderCode">
                        <Copy class="h-3.5 w-3.5" />
                    </TooltipButton>
                </div>

                <div class="grid gap-3 sm:grid-cols-2">
                    <section data-testid="order-dialog-order-facts" class="space-y-1.5 rounded-md border border-border/60 bg-muted/15 p-2.5">
                        <h3 class="text-xs font-medium text-muted-foreground">订单</h3>
                        <dl class="space-y-1">
                            <div v-for="fact in orderFacts" :key="fact.key" class="flex items-center justify-between gap-3">
                                <dt :class="factLabelClass">{{ fact.label }}</dt>
                                <dd :data-testid="`order-dialog-${fact.key}`" :class="cn(factValueClass, fact.mono && 'font-mono tabular-nums')">{{ fact.value }}</dd>
                            </div>
                        </dl>
                    </section>
                    <section data-testid="order-dialog-pay-facts" class="space-y-1.5 rounded-md border border-border/60 bg-muted/15 p-2.5">
                        <h3 class="text-xs font-medium text-muted-foreground">付款</h3>
                        <dl class="space-y-1">
                            <div v-for="fact in payFacts" :key="fact.key" class="flex items-center justify-between gap-3">
                                <dt :class="factLabelClass">{{ fact.label }}</dt>
                                <dd :data-testid="`order-dialog-${fact.key}`" :class="cn(factValueClass, fact.mono && 'font-mono tabular-nums')">{{ fact.value }}</dd>
                            </div>
                        </dl>
                    </section>
                </div>

                <section v-if="buyerFacts.length > 0 || item.note" data-testid="order-dialog-buyer-facts" class="space-y-1.5 rounded-md border border-border/60 bg-muted/15 p-2.5">
                    <h3 class="text-xs font-medium text-muted-foreground">买家</h3>
                    <!-- The column gap spans both panels' padding and the gap between them, so the columns line up with the panels above. -->
                    <dl v-if="buyerFacts.length > 0" data-testid="order-dialog-buyer-list" class="grid gap-x-8 gap-y-1 sm:grid-cols-2">
                        <div v-for="fact in buyerFacts" :key="fact.key" class="flex items-center justify-between gap-3">
                            <dt :class="factLabelClass">{{ fact.label }}</dt>
                            <dd :data-testid="`order-dialog-${fact.key}`" :class="factValueClass">{{ fact.value }}</dd>
                        </div>
                    </dl>
                    <p v-if="item.note" data-testid="order-dialog-note" class="whitespace-pre-wrap break-words border-t border-border/60 pt-1.5 text-xs text-foreground">{{ item.note }}</p>
                </section>

                <div v-if="item.card_total > 0" data-testid="order-dialog-cards" class="flex items-center justify-between gap-3 rounded-md bg-muted/40 px-2.5 py-1.5 text-xs">
                    <span class="flex min-w-0 items-center gap-2 text-muted-foreground">
                        <Layers class="h-3.5 w-3.5 shrink-0 text-primary" />
                        <span class="truncate">共 {{ item.card_total }} 张，已兑 {{ item.card_redeemed }} 张</span>
                    </span>
                    <button type="button" data-testid="order-dialog-open-batch" class="shrink-0 text-primary hover:underline" @click="emit('openBatch')">查看批次</button>
                </div>

                <div v-if="item.refund_status" data-testid="order-dialog-refund" class="flex items-center justify-between gap-3 rounded-md bg-muted/40 px-2.5 py-1.5 text-xs">
                    <span class="flex min-w-0 items-center gap-2 text-muted-foreground">
                        <Undo2 class="h-3.5 w-3.5 shrink-0 text-primary" />
                        <span class="truncate">退款申请：{{ REFUND_STATUS_LABELS[item.refund_status as RefundStatus] ?? item.refund_status }}</span>
                    </span>
                    <button type="button" data-testid="order-dialog-open-ask" class="shrink-0 text-primary hover:underline" @click="emit('openAsk', item.refund_ask_id)">去退款审批</button>
                </div>

                <template v-if="awaiting">
                    <div v-if="item.overdue" data-testid="order-dialog-overdue" class="flex gap-2 rounded-md bg-warning/10 p-2.5 text-xs text-warning">
                        <Lightbulb class="mt-0.5 h-3.5 w-3.5 shrink-0" />
                        <p class="max-sm:hidden">开单满一天还没登记收款：钱到了就登记，不付了就作废。</p>
                        <p class="sm:hidden">满一天没收款：到了就登记，不付就作废。</p>
                    </div>
                    <div class="space-y-1.5">
                        <div class="flex items-center justify-between">
                            <Label for="order-offline-ref" class="text-xs font-medium text-muted-foreground">线下流水号</Label>
                            <span data-testid="order-offline-ref-count" :class="['font-mono text-[11px] tabular-nums', refTooLong ? 'text-destructive' : 'text-muted-foreground']">{{ trimmedRef.length }} / {{ OFFLINE_REF_MAX }}</span>
                        </div>
                        <Input
                            id="order-offline-ref"
                            v-model="offlineRef"
                            data-testid="order-offline-ref"
                            autocomplete="off"
                            spellcheck="false"
                            placeholder="银行回单号这一类，同一个号只能登记一单"
                            :class="['app-control-panel h-9 w-full min-w-0 rounded-md font-mono sm:h-8', dialogInputClass]"
                            :disabled="submitting"
                            @keydown.enter.prevent="askMarkPaid"
                        />
                    </div>
                </template>
            </div>
            <DialogFooter data-testid="order-dialog-footer">
                <template v-if="awaiting">
                    <Button v-if="canVoidOrder" data-testid="order-void" variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="voiding = true">作废</Button>
                    <Button v-if="canMarkPaidAction" data-testid="order-mark-paid" class="sm:h-8 sm:px-3 sm:py-0" :disabled="!canMarkPaid" @click="askMarkPaid">
                        <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                        登记收款
                    </Button>
                </template>
                <template v-else>
                    <Button data-testid="order-dialog-close-button" variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="emit('update:open', false)">关闭</Button>
                    <Button v-if="refundAction" data-testid="order-refund" class="sm:h-8 sm:px-3 sm:py-0" @click="emit('refund')">{{ refundAction }}</Button>
                </template>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <ActionConfirmDialog
        v-if="item && voiding"
        :open="true"
        title="作废订单"
        :description="`订单 ${item.order_code} · ${formatFen(item.amount_minor)}`"
        :notice="voidNotice.full"
        :notice-short="voidNotice.short"
        confirm-text="作废"
        confirm-variant="destructive"
        :icon="Ban"
        :is-processing="submitting"
        data-test-id="order-void-confirm"
        @update:open="open => { if (!open && !submitting) voiding = false; }"
        @confirm="emit('void')"
    />

    <ActionConfirmDialog
        v-if="item && confirmingPaid"
        :open="true"
        title="登记收款"
        :description="`订单 ${item.order_code} · ${formatFen(item.amount_minor)}`"
        :notice="paidNotice.full"
        :notice-short="paidNotice.short"
        confirm-text="登记收款"
        :icon="Receipt"
        :is-processing="submitting"
        :confirm-disabled="confirmBlocked"
        data-test-id="order-paid-confirm"
        @update:open="open => { if (!open && !submitting) confirmingPaid = false; }"
        @confirm="confirmMarkPaid"
    >
        <template #body>
            <div class="space-y-1.5">
                <Label for="order-paid-confirm-code" class="block text-xs font-medium text-muted-foreground">输入订单号确认</Label>
                <p class="select-all break-all font-mono text-xs text-muted-foreground">{{ item.order_code }}</p>
                <Input
                    id="order-paid-confirm-code"
                    v-model="confirmText"
                    data-testid="order-paid-confirm-code"
                    autocomplete="off"
                    :class="['app-control-panel h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]"
                />
            </div>
        </template>
    </ActionConfirmDialog>
</template>
