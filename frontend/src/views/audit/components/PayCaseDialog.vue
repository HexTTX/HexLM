<script setup lang="ts">
// PayCaseDialog: both sides of one payment case and, while it is open, the conclusion that
// resolves it. Resolving writes the conclusion only; the purchase keeps its state. Cases whose money
// should go back also offer to refund it the way it came, or to record a refund already made at the
// channel; either one resolves the case once it is done.
import { computed, ref, watch } from 'vue';
import { Lightbulb, Loader2, Scale, Undo2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { dialogInputClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { usePermission } from '@/composables/usePermission';
import { cn } from '@/lib/utils';
import { PAY_CHANNEL_LABELS, type PayChannel } from '@/types/merchantConfig';
import {
    PAY_CASE_FOUND_BY_LABELS, PAY_CASE_HINTS, PAY_CASE_HINTS_SHORT, PAY_CASE_KIND_LABELS, PAY_CASE_RESOLUTION_MAX, PURCHASE_STATUS_LABELS, type PayCase,
} from '@/types/payCase';
import { formatFen } from '@/types/pricing';
import { formatDateTime } from '@/utils/formatters';

const props = defineProps<{
    item: PayCase | null;
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [open: boolean];
    resolve: [resolution: string];
    // Refund the money the way it came, or record a refund made at the channel; both confirmed
    // with the order number.
    refund: [reason: string, confirm: string];
    record: [confirm: string];
}>();

// Which refund step a case kind offers, and only while the order it names is known.
const REFUND_STEP_BY_KIND: Partial<Record<PayCase['kind'], 'refund' | 'record'>> = {
    FulfillStuck: 'refund',
    ClosedButPaid: 'refund',
    RefundMissing: 'record',
};

const resolution = ref('');
const refundStep = ref<'refund' | 'record' | null>(null);
const refundReason = ref('');
const confirmCode = ref('');
watch(() => props.item?.pay_case_id, () => {
    resolution.value = '';
    refundStep.value = null;
});
// A step finished or failed: its confirmation goes with it.
watch(() => props.submitting, (now, before) => {
    if (before && !now) refundStep.value = null;
});

const { can } = usePermission();
const canResolveCase = computed(() => can('ledger:resolve'));
const canWriteRefund = computed(() => can('refund:write'));
const open = computed(() => props.item?.status === 'Open');
const editableOpen = computed(() => open.value && canResolveCase.value);
const trimmed = computed(() => resolution.value.trim());
const tooLong = computed(() => [...trimmed.value].length > PAY_CASE_RESOLUTION_MAX);
const canResolve = computed(() => editableOpen.value && trimmed.value !== '' && !tooLong.value && !props.submitting);
const count = computed(() => [...resolution.value].length);

const channelFacts = computed(() => {
    const item = props.item;
    if (!item) return [];
    return [
        { key: 'merchant', label: '收款配置', value: `${item.merchant_name || item.merchant_config_id} · ${PAY_CHANNEL_LABELS[item.pay_channel as PayChannel] ?? item.pay_channel}` },
        { key: 'merchant-id', label: '商户号', value: item.merchant_id, mono: true },
        { key: 'order', label: '商户单号', value: item.out_trade_no, mono: true },
        { key: 'txn', label: '平台流水号', value: item.platform_txn_id || '—', mono: Boolean(item.platform_txn_id) },
        { key: 'remote-amount', label: '渠道金额', value: item.remote_amount_minor !== null ? formatFen(item.remote_amount_minor) : '—', mono: item.remote_amount_minor !== null },
    ];
});

const localFacts = computed(() => {
    const item = props.item;
    if (!item || !item.purchase_id) return [];
    return [
        { key: 'display-code', label: '本地单号', value: item.display_code, mono: true },
        { key: 'status', label: '状态', value: PURCHASE_STATUS_LABELS[item.purchase_status] ?? item.purchase_status },
        { key: 'app', label: '软件线', value: item.app_name || item.app_id || '—' },
        { key: 'local-amount', label: '金额', value: item.local_amount_minor !== null ? formatFen(item.local_amount_minor) : '—', mono: item.local_amount_minor !== null },
        { key: 'started', label: '选定支付方式', value: item.pay_started_at ? formatDateTime(item.pay_started_at) : '—', mono: Boolean(item.pay_started_at) },
        { key: 'paid', label: '到账', value: item.paid_at ? formatDateTime(item.paid_at) : '—', mono: Boolean(item.paid_at) },
    ];
});

const offeredStep = computed(() => (open.value && canWriteRefund.value && props.item?.purchase_id ? REFUND_STEP_BY_KIND[props.item.kind] ?? null : null));
const refundReasonTrimmed = computed(() => refundReason.value.trim());
const refundBlocked = computed(() => {
    if (!props.item || confirmCode.value.trim() !== props.item.display_code) return true;
    return refundStep.value === 'refund' && (refundReasonTrimmed.value === '' || [...refundReasonTrimmed.value].length > PAY_CASE_RESOLUTION_MAX);
});

function askRefundStep() {
    const step = offeredStep.value;
    if (!step || props.submitting) return;
    refundReason.value = step === 'refund' ? `${PAY_CASE_KIND_LABELS[props.item!.kind]}，原路退款` : '';
    confirmCode.value = '';
    refundStep.value = step;
}

function confirmRefundStep() {
    if (refundBlocked.value || props.submitting) return;
    if (refundStep.value === 'refund') emit('refund', refundReasonTrimmed.value, confirmCode.value.trim());
    else if (refundStep.value === 'record') emit('record', confirmCode.value.trim());
}

const factLabelClass = 'shrink-0 text-xs text-muted-foreground';
const factValueClass = 'min-w-0 truncate text-right text-xs text-foreground';

function focusFirst(event: Event) {
    event.preventDefault();
    const first = open.value
        ? document.getElementById('pay-case-resolution')
        : document.querySelector<HTMLElement>('[data-testid="pay-case-dialog-close-button"]');
    first?.focus();
}

function submit() {
    if (!canResolve.value) return;
    emit('resolve', trimmed.value);
}
</script>

<template>
    <Dialog v-if="item" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="pay-case-dialog" :show-close="false" class="max-w-[640px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirst">
            <DialogHeaderRow
                test-id="pay-case-dialog"
                :icon="Scale"
                title="收款差异"
                description="结案只记结论，不改这一单的状态"
                phone-description="结案只记结论，不改单"
            />
            <div data-testid="pay-case-dialog-body" class="max-h-[60vh] space-y-3 overflow-y-auto sm:border-y sm:border-border/60 sm:py-2">
                <div class="flex min-w-0 flex-wrap items-center gap-2">
                    <Badge
                        data-testid="pay-case-dialog-kind"
                        :variant="open ? 'secondary' : 'outline'"
                        :class="['h-5 shrink-0 px-1.5 text-[10px] shadow-none', open ? 'border-transparent bg-warning/10 text-warning' : 'border-border/70 font-normal text-muted-foreground']"
                    >
                        {{ PAY_CASE_KIND_LABELS[item.kind] }}
                    </Badge>
                    <span class="text-xs text-muted-foreground">{{ PAY_CASE_FOUND_BY_LABELS[item.found_by] }}发现 · {{ formatDateTime(item.found_at) }}</span>
                </div>

                <div class="grid gap-3 sm:grid-cols-2">
                    <section data-testid="pay-case-dialog-channel" class="space-y-1.5 rounded-md border border-border/60 bg-muted/15 p-2.5">
                        <h3 class="text-xs font-medium text-muted-foreground">渠道一侧</h3>
                        <dl class="space-y-1">
                            <div v-for="fact in channelFacts" :key="fact.key" class="flex items-center justify-between gap-3">
                                <dt :class="factLabelClass">{{ fact.label }}</dt>
                                <dd :data-testid="`pay-case-dialog-${fact.key}`" :class="cn(factValueClass, fact.mono && 'font-mono tabular-nums')">{{ fact.value }}</dd>
                            </div>
                        </dl>
                    </section>
                    <section data-testid="pay-case-dialog-local" class="space-y-1.5 rounded-md border border-border/60 bg-muted/15 p-2.5">
                        <h3 class="text-xs font-medium text-muted-foreground">本地一侧</h3>
                        <p v-if="localFacts.length === 0" data-testid="pay-case-dialog-no-local" class="text-xs text-muted-foreground">本地没有这一单</p>
                        <dl v-else class="space-y-1">
                            <div v-for="fact in localFacts" :key="fact.key" class="flex items-center justify-between gap-3">
                                <dt :class="factLabelClass">{{ fact.label }}</dt>
                                <dd :data-testid="`pay-case-dialog-${fact.key}`" :class="cn(factValueClass, fact.mono && 'font-mono tabular-nums')">{{ fact.value }}</dd>
                            </div>
                        </dl>
                    </section>
                </div>

                <p v-if="item.detail" data-testid="pay-case-dialog-detail" class="whitespace-pre-wrap break-words text-xs text-foreground">{{ item.detail }}</p>

                <div data-testid="pay-case-dialog-hint" class="flex gap-2 rounded-md bg-muted/40 p-2.5 text-xs text-muted-foreground">
                    <Lightbulb class="mt-0.5 h-3.5 w-3.5 shrink-0 text-primary" />
                    <p class="max-sm:hidden">{{ PAY_CASE_HINTS[item.kind] }}</p>
                    <p class="sm:hidden">{{ PAY_CASE_HINTS_SHORT[item.kind] }}</p>
                </div>

                <div v-if="editableOpen" class="space-y-1.5">
                    <div class="flex items-center justify-between">
                        <Label for="pay-case-resolution" class="text-xs font-medium text-muted-foreground">结论</Label>
                        <span data-testid="pay-case-resolution-count" :class="['font-mono text-[11px] tabular-nums', tooLong ? 'text-destructive' : 'text-muted-foreground']">{{ count }} / {{ PAY_CASE_RESOLUTION_MAX }}</span>
                    </div>
                    <Textarea
                        id="pay-case-resolution"
                        v-model="resolution"
                        data-testid="pay-case-resolution"
                        rows="3"
                        placeholder="写下核对的结果与做了什么，比如：商户后台已原路退款"
                        :class="cn('app-control-panel', dialogTextareaClass, 'min-h-[76px] resize-none text-sm')"
                        :disabled="submitting"
                    />
                </div>
                <section v-else-if="!open" data-testid="pay-case-dialog-resolution" class="space-y-1 rounded-md border border-border/60 bg-muted/15 p-2.5">
                    <h3 class="text-xs font-medium text-muted-foreground">结论</h3>
                    <p data-testid="pay-case-dialog-resolution-text" class="whitespace-pre-wrap break-words text-sm text-foreground">{{ item.resolution }}</p>
                    <p data-testid="pay-case-dialog-resolved-by" class="text-xs text-muted-foreground">
                        {{ item.resolved_by_name || '—' }} · {{ item.resolved_at ? formatDateTime(item.resolved_at) : '—' }}
                    </p>
                </section>
            </div>
            <DialogFooter>
                <template v-if="editableOpen">
                    <Button v-if="offeredStep" data-testid="pay-case-refund" variant="outline" class="sm:mr-auto sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="askRefundStep">
                        <Undo2 class="w-4 h-4 mr-1.5" />{{ offeredStep === 'refund' ? '原路退款' : '补记已退' }}
                    </Button>
                    <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                    <Button data-testid="pay-case-resolve" class="sm:h-8 sm:px-3 sm:py-0" :disabled="!canResolve" @click="submit">
                        <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                        结案
                    </Button>
                </template>
                <Button v-else data-testid="pay-case-dialog-close-button" variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="emit('update:open', false)">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <ActionConfirmDialog
        v-if="item && refundStep"
        :open="true"
        :title="refundStep === 'refund' ? '原路退款' : '补记已退'"
        :description="`订单 ${item.display_code}${item.local_amount_minor !== null ? ` · ${formatFen(item.local_amount_minor)}` : ''}`"
        :notice="refundStep === 'refund'
            ? '提交渠道原路退回这笔钱，到退款审批里跟进；退成后这条差异自动结案。'
            : '只在钱已经从渠道商户后台退回时用：这一单转已退款并收回已发的权益，这条差异自动结案。'"
        :notice-short="refundStep === 'refund' ? '提交渠道原路退回，退成后自动结案。' : '钱已在渠道退回时用：转已退款并收回权益。'"
        :confirm-text="refundStep === 'refund' ? '原路退款' : '补记已退'"
        :icon="Undo2"
        :is-processing="submitting"
        :confirm-disabled="refundBlocked"
        data-test-id="pay-case-refund-confirm"
        @update:open="value => { if (!value && !submitting) refundStep = null; }"
        @confirm="confirmRefundStep"
    >
        <template #body>
            <div class="space-y-3">
                <div v-if="refundStep === 'refund'" class="space-y-1.5">
                    <Label for="pay-case-refund-reason" class="block text-xs font-medium text-muted-foreground">退款理由</Label>
                    <Textarea
                        id="pay-case-refund-reason"
                        v-model="refundReason"
                        data-testid="pay-case-refund-reason"
                        rows="2"
                        :class="cn('app-control-panel', dialogTextareaClass, 'min-h-[56px] resize-none text-sm')"
                    />
                </div>
                <div class="space-y-1.5">
                    <Label for="pay-case-refund-code" class="block text-xs font-medium text-muted-foreground">输入订单号确认</Label>
                    <p class="select-all break-all font-mono text-xs text-muted-foreground">{{ item.display_code }}</p>
                    <Input
                        id="pay-case-refund-code"
                        v-model="confirmCode"
                        data-testid="pay-case-refund-code"
                        autocomplete="off"
                        :class="['app-control-panel h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]"
                    />
                </div>
            </div>
        </template>
    </ActionConfirmDialog>
</template>