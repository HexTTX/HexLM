<script setup lang="ts">
// CouponFormDialog: creates a coupon or changes its terms. The code is set once; what it
// takes off, what it needs, how often it can be used, its term and the rows it takes can change and
// apply to later orders only.
import { computed, reactive, watch } from 'vue';
import { Loader2, Pencil, Ticket } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import SegmentedSlider, { type SegmentedSliderOption } from '@/components/SegmentedSlider.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { fenToYuanText, parseYuanToFen, priceAmountValid } from '@/types/pricing';
import {
    COUPON_CODE_PATTERN, COUPON_TOTAL_LIMIT_MAX, COUPON_USER_LIMIT_MAX, PROMOTION_NAME_MAX, fromLocalInput, parsePayRate, payRateText,
    toLocalInput, type Coupon, type CouponKind,
} from '@/types/promotion';
import PromotionRowPicker, { type PromotionRowOption, type PromotionRowScope } from './PromotionRowPicker.vue';

export interface CouponFormPayload {
    code?: string;
    name: string;
    kind: CouponKind;
    off_minor: number | null;
    rate_bps: number | null;
    cap_minor: number | null;
    min_spend_minor: number | null;
    price_ids: string[];
    total_limit: number | null;
    per_user_limit: number | null;
    start_at: string;
    end_at: string;
}

const props = defineProps<{
    open: boolean;
    // The coupon being edited; null creates a new one.
    coupon: Coupon | null;
    rows: PromotionRowOption[];
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: CouponFormPayload];
}>();

const KINDS: SegmentedSliderOption<CouponKind>[] = [
    { value: 'Amount', label: '减金额' },
    { value: 'Rate', label: '打折' },
];

const toast = useToast();
const form = reactive({
    code: '',
    name: '',
    kind: 'Amount' as CouponKind,
    off: '',
    rate: '',
    cap: '',
    minSpend: '',
    totalLimit: '',
    perUserLimit: '',
    startAt: '',
    endAt: '',
    scope: 'all' as PromotionRowScope,
    priceIDs: [] as string[],
});
const editing = computed(() => Boolean(props.coupon));
const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];

watch(() => props.open, open => {
    if (!open) return;
    const coupon = props.coupon;
    const now = new Date();
    Object.assign(form, {
        code: coupon?.code ?? '',
        name: coupon?.name ?? '',
        kind: coupon?.kind ?? 'Amount',
        off: coupon?.off_minor ? fenToYuanText(coupon.off_minor) : '',
        rate: coupon?.rate_bps ? payRateText(coupon.rate_bps) : '',
        cap: coupon?.cap_minor ? fenToYuanText(coupon.cap_minor) : '',
        minSpend: coupon?.min_spend_minor ? fenToYuanText(coupon.min_spend_minor) : '',
        totalLimit: coupon?.total_limit ? String(coupon.total_limit) : '',
        perUserLimit: coupon?.per_user_limit ? String(coupon.per_user_limit) : '',
        startAt: toLocalInput(coupon?.start_at ?? now),
        endAt: toLocalInput(coupon?.end_at ?? new Date(now.getTime() + 7 * 86_400_000)),
        scope: coupon?.price_ids.length ? 'some' : 'all',
        priceIDs: [...(coupon?.price_ids ?? [])],
    });
}, { immediate: true });

function focusFirstField(event: Event) {
    event.preventDefault();
    document.getElementById(editing.value ? 'coupon-form-name' : 'coupon-form-code')?.focus();
}

// An optional amount in yuan: empty is none, anything else must read.
function optionalFen(text: string): number | null | undefined {
    if (text.trim() === '') return null;
    const fen = parseYuanToFen(text);
    return fen !== null && priceAmountValid(fen) ? fen : undefined;
}

function optionalCount(text: string, max: number): number | null | undefined {
    if (text.trim() === '') return null;
    const value = Number(text.trim());
    return Number.isInteger(value) && value >= 1 && value <= max ? value : undefined;
}

function submit() {
    const code = form.code.trim();
    const name = form.name.trim();
    if (!editing.value && !COUPON_CODE_PATTERN.test(code)) {
        toast.warning('券码是 4 到 32 位字母或数字');
        return;
    }
    if (!name || [...name].length > PROMOTION_NAME_MAX) {
        toast.warning(`名称填 1 到 ${PROMOTION_NAME_MAX} 个字`);
        return;
    }
    let off: number | null = null;
    let rate: number | null = null;
    let cap: number | null | undefined = null;
    if (form.kind === 'Amount') {
        off = optionalFen(form.off) ?? null;
        if (off === null) {
            toast.warning('减多少以元填，0.01 到 1000000');
            return;
        }
    } else {
        rate = parsePayRate(form.rate);
        cap = optionalFen(form.cap);
        if (rate === null) {
            toast.warning('付几成填 1 到 99，80 即八折');
            return;
        }
        if (cap === undefined) {
            toast.warning('最多减以元填，0.01 到 1000000');
            return;
        }
    }
    const minSpend = optionalFen(form.minSpend);
    const totalLimit = optionalCount(form.totalLimit, COUPON_TOTAL_LIMIT_MAX);
    const perUserLimit = optionalCount(form.perUserLimit, COUPON_USER_LIMIT_MAX);
    if (minSpend === undefined) {
        toast.warning('门槛以元填，0.01 到 1000000');
        return;
    }
    if (totalLimit === undefined || perUserLimit === undefined) {
        toast.warning('次数填正整数');
        return;
    }
    const startAt = fromLocalInput(form.startAt);
    const endAt = fromLocalInput(form.endAt);
    if (!startAt || !endAt || endAt <= startAt) {
        toast.warning('有效期要填起止，截止晚于起始');
        return;
    }
    if (form.scope === 'some' && form.priceIDs.length === 0) {
        toast.warning('挑几行时至少勾一行');
        return;
    }
    emit('submit', {
        ...(editing.value ? {} : { code }),
        name, kind: form.kind, off_minor: off, rate_bps: rate, cap_minor: cap, min_spend_minor: minSpend,
        price_ids: form.scope === 'some' ? [...form.priceIDs] : [], total_limit: totalLimit, per_user_limit: perUserLimit,
        start_at: startAt, end_at: endAt,
    });
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="coupon-form-dialog" :show-close="false" class="max-w-[640px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirstField">
            <DialogHeaderRow test-id="coupon-form" :icon="editing ? Pencil : Ticket" :title="editing ? '编辑券' : '新建券'" description="券码只在网店与端内下单时认" />
            <div data-testid="coupon-form-body" class="max-h-[65vh] space-y-3 overflow-y-auto sm:border-y sm:border-border/60 sm:py-2">
                <div class="grid gap-3 sm:grid-cols-2">
                    <div class="space-y-1.5">
                        <Label for="coupon-form-code" class="block text-xs font-medium text-muted-foreground">券码</Label>
                        <Input
                            id="coupon-form-code"
                            v-model="form.code"
                            data-testid="coupon-form-code"
                            :disabled="editing"
                            maxlength="32"
                            autocomplete="off"
                            spellcheck="false"
                            placeholder="4 到 32 位字母或数字"
                            :class="[...inputClass, 'font-mono uppercase']"
                        />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="coupon-form-name" class="block text-xs font-medium text-muted-foreground">名称</Label>
                        <Input id="coupon-form-name" v-model="form.name" data-testid="coupon-form-name" :maxlength="PROMOTION_NAME_MAX" autocomplete="off" placeholder="只给后台看" :class="inputClass" />
                    </div>
                </div>

                <div class="grid gap-3 sm:grid-cols-2">
                    <div class="space-y-1.5">
                        <span id="coupon-form-kind-label" class="block text-xs font-medium text-muted-foreground">怎么减</span>
                        <SegmentedSlider v-model="form.kind" :options="KINDS" aria-labelledby="coupon-form-kind-label" data-test-id="coupon-form-kind" class="sm:h-8" />
                    </div>
                    <div v-if="form.kind === 'Amount'" class="space-y-1.5">
                        <Label for="coupon-form-off" class="block text-xs font-medium text-muted-foreground">减多少（元）</Label>
                        <Input id="coupon-form-off" v-model="form.off" data-testid="coupon-form-off" inputmode="decimal" autocomplete="off" placeholder="如 10" :class="[...inputClass, 'font-mono tabular-nums']" />
                    </div>
                    <div v-else class="grid grid-cols-2 gap-3">
                        <div class="space-y-1.5">
                            <Label for="coupon-form-rate" class="block text-xs font-medium text-muted-foreground">付几成（%）</Label>
                            <Input id="coupon-form-rate" v-model="form.rate" data-testid="coupon-form-rate" inputmode="decimal" autocomplete="off" placeholder="80 即八折" :class="[...inputClass, 'font-mono tabular-nums']" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="coupon-form-cap" class="block text-xs font-medium text-muted-foreground">最多减（元）</Label>
                            <Input id="coupon-form-cap" v-model="form.cap" data-testid="coupon-form-cap" inputmode="decimal" autocomplete="off" placeholder="选填" :class="[...inputClass, 'font-mono tabular-nums']" />
                        </div>
                    </div>
                </div>

                <div class="grid grid-cols-3 gap-3">
                    <div class="space-y-1.5">
                        <Label for="coupon-form-min-spend" class="block text-xs font-medium text-muted-foreground">满多少（元）</Label>
                        <Input id="coupon-form-min-spend" v-model="form.minSpend" data-testid="coupon-form-min-spend" inputmode="decimal" autocomplete="off" placeholder="选填" :class="[...inputClass, 'font-mono tabular-nums']" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="coupon-form-total" class="block text-xs font-medium text-muted-foreground">总共能用</Label>
                        <Input id="coupon-form-total" v-model="form.totalLimit" data-testid="coupon-form-total" inputmode="numeric" autocomplete="off" placeholder="不限" :class="[...inputClass, 'font-mono tabular-nums']" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="coupon-form-per-user" class="block text-xs font-medium text-muted-foreground">每人能用</Label>
                        <Input id="coupon-form-per-user" v-model="form.perUserLimit" data-testid="coupon-form-per-user" inputmode="numeric" autocomplete="off" placeholder="不限" :class="[...inputClass, 'font-mono tabular-nums']" />
                    </div>
                </div>
                <p data-testid="coupon-form-per-user-hint" class="text-[11px] text-muted-foreground">
                    <span class="sm:hidden">每人能用只管端内的单</span>
                    <span class="hidden sm:inline">每人能用只管端内的单，网店买家是匿名的，只扣总量</span>
                </p>

                <div class="grid gap-3 sm:grid-cols-2">
                    <div class="space-y-1.5">
                        <Label for="coupon-form-start" class="block text-xs font-medium text-muted-foreground">起始</Label>
                        <Input id="coupon-form-start" v-model="form.startAt" data-testid="coupon-form-start" type="datetime-local" :class="[...inputClass, 'promotion-time-input']" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="coupon-form-end" class="block text-xs font-medium text-muted-foreground">截止</Label>
                        <Input id="coupon-form-end" v-model="form.endAt" data-testid="coupon-form-end" type="datetime-local" :class="[...inputClass, 'promotion-time-input']" />
                    </div>
                </div>

                <PromotionRowPicker v-model="form.priceIDs" v-model:scope="form.scope" :rows="rows" test-id="coupon-form-rows" />
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="coupon-form-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    {{ editing ? '保存' : '创建' }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>

<style>
input.promotion-time-input[type="datetime-local"] {
    color-scheme: light dark;
}
</style>
