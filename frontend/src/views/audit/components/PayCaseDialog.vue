<script setup lang="ts">
// PayCaseDialog: both sides of one payment case and, while it is open, the conclusion that
// resolves it. Resolving writes the conclusion only; the purchase keeps its state.
import { computed, ref, watch } from 'vue';
import { Lightbulb, Loader2, Scale } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { dialogTextareaClass } from '@/lib/dialogFormStyles';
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
}>();

const resolution = ref('');
watch(() => props.item?.pay_case_id, () => { resolution.value = ''; });

const open = computed(() => props.item?.status === 'Open');
const trimmed = computed(() => resolution.value.trim());
const tooLong = computed(() => [...trimmed.value].length > PAY_CASE_RESOLUTION_MAX);
const canResolve = computed(() => open.value && trimmed.value !== '' && !tooLong.value && !props.submitting);
const count = computed(() => [...resolution.value].length);

const channelFacts = computed(() => {
    const item = props.item;
    if (!item) return [];
    return [
        { key: 'merchant', label: '收款配置', value: `${item.merchant_name || item.merchant_config_id} · ${PAY_CHANNEL_LABELS[item.pay_channel as PayChannel] ?? item.pay_channel}` },
        { key: 'merchant-id', label: '商户号', value: item.merchant_id, mono: true },
        { key: 'order', label: '商户单号', value: item.out_trade_no, mono: true },
        { key: 'txn', label: '平台流水号', value: item.platform_txn_id || '—', mono: Boolean(item.platform_txn_id) },
        { key: 'remote-amount', label: '渠道金额', value: item.remote_amount_minor !== null ? formatFen(item.remote_amount_minor) : '—' },
    ];
});

const localFacts = computed(() => {
    const item = props.item;
    if (!item || !item.purchase_id) return [];
    return [
        { key: 'display-code', label: '本地单号', value: item.display_code, mono: true },
        { key: 'status', label: '状态', value: PURCHASE_STATUS_LABELS[item.purchase_status] ?? item.purchase_status },
        { key: 'app', label: '软件线', value: item.app_name || item.app_id || '—' },
        { key: 'local-amount', label: '金额', value: item.local_amount_minor !== null ? formatFen(item.local_amount_minor) : '—' },
        { key: 'started', label: '选定支付方式', value: item.pay_started_at ? formatDateTime(item.pay_started_at) : '—' },
        { key: 'paid', label: '到账', value: item.paid_at ? formatDateTime(item.paid_at) : '—' },
    ];
});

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
                    <section data-testid="pay-case-dialog-channel" class="space-y-1.5 rounded-md border border-border/60 p-2.5">
                        <h3 class="text-xs font-bold opacity-70">渠道一侧</h3>
                        <dl class="space-y-1">
                            <div v-for="fact in channelFacts" :key="fact.key" class="flex items-center justify-between gap-3">
                                <dt :class="factLabelClass">{{ fact.label }}</dt>
                                <dd :data-testid="`pay-case-dialog-${fact.key}`" :class="cn(factValueClass, fact.mono && 'font-mono')">{{ fact.value }}</dd>
                            </div>
                        </dl>
                    </section>
                    <section data-testid="pay-case-dialog-local" class="space-y-1.5 rounded-md border border-border/60 p-2.5">
                        <h3 class="text-xs font-bold opacity-70">本地一侧</h3>
                        <p v-if="localFacts.length === 0" data-testid="pay-case-dialog-no-local" class="text-xs text-muted-foreground">本地没有这一单</p>
                        <dl v-else class="space-y-1">
                            <div v-for="fact in localFacts" :key="fact.key" class="flex items-center justify-between gap-3">
                                <dt :class="factLabelClass">{{ fact.label }}</dt>
                                <dd :data-testid="`pay-case-dialog-${fact.key}`" :class="cn(factValueClass, fact.mono && 'font-mono')">{{ fact.value }}</dd>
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

                <div v-if="open" class="space-y-1.5">
                    <div class="flex items-center justify-between">
                        <Label for="pay-case-resolution" class="text-xs font-bold opacity-70">结论</Label>
                        <span data-testid="pay-case-resolution-count" :class="['text-[11px]', tooLong ? 'text-destructive' : 'text-muted-foreground']">{{ count }} / {{ PAY_CASE_RESOLUTION_MAX }}</span>
                    </div>
                    <Textarea
                        id="pay-case-resolution"
                        v-model="resolution"
                        data-testid="pay-case-resolution"
                        rows="3"
                        placeholder="写下核对的结果与做了什么，比如：商户后台已原路退款"
                        :class="cn(dialogTextareaClass, 'min-h-[76px] resize-none text-sm')"
                        :disabled="submitting"
                    />
                </div>
                <section v-else data-testid="pay-case-dialog-resolution" class="space-y-1 rounded-md border border-border/60 p-2.5">
                    <h3 class="text-xs font-bold opacity-70">结论</h3>
                    <p data-testid="pay-case-dialog-resolution-text" class="whitespace-pre-wrap break-words text-sm text-foreground">{{ item.resolution }}</p>
                    <p data-testid="pay-case-dialog-resolved-by" class="text-xs text-muted-foreground">
                        {{ item.resolved_by_name || '—' }} · {{ item.resolved_at ? formatDateTime(item.resolved_at) : '—' }}
                    </p>
                </section>
            </div>
            <DialogFooter>
                <template v-if="open">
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
</template>
