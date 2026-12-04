<script setup lang="ts">
// SaleFormDialog: creates a limited-time sale or changes one not begun: its name, the
// part of the price buyers pay, its term and the rows it takes.
import { computed, reactive, watch } from 'vue';
import { Loader2, Pencil, Timer } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { PROMOTION_NAME_MAX, fromLocalInput, parsePayRate, payRateText, toLocalInput, type PriceSale } from '@/types/promotion';
import PromotionRowPicker, { type PromotionRowOption, type PromotionRowScope } from './PromotionRowPicker.vue';

export interface SaleFormPayload {
    name: string;
    rate_bps: number;
    price_ids: string[];
    start_at: string;
    end_at: string;
}

const props = defineProps<{
    open: boolean;
    // The sale being edited; null creates a new one.
    sale: PriceSale | null;
    rows: PromotionRowOption[];
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: SaleFormPayload];
}>();

const toast = useToast();
const form = reactive({ name: '', rate: '', startAt: '', endAt: '', scope: 'all' as PromotionRowScope, priceIDs: [] as string[] });
const editing = computed(() => Boolean(props.sale));
const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];

watch(() => props.open, open => {
    if (!open) return;
    const sale = props.sale;
    const now = new Date();
    Object.assign(form, {
        name: sale?.name ?? '',
        rate: sale ? payRateText(sale.rate_bps) : '',
        startAt: toLocalInput(sale?.start_at ?? now),
        endAt: toLocalInput(sale?.end_at ?? new Date(now.getTime() + 7 * 86_400_000)),
        scope: sale?.price_ids.length ? 'some' : 'all',
        priceIDs: [...(sale?.price_ids ?? [])],
    });
}, { immediate: true });

function focusFirstField(event: Event) {
    event.preventDefault();
    document.getElementById('sale-form-name')?.focus();
}

function submit() {
    const name = form.name.trim();
    if (!name || [...name].length > PROMOTION_NAME_MAX) {
        toast.warning(`名称填 1 到 ${PROMOTION_NAME_MAX} 个字`);
        return;
    }
    const rate = parsePayRate(form.rate);
    if (rate === null) {
        toast.warning('付几成填 1 到 99，80 即八折');
        return;
    }
    const startAt = fromLocalInput(form.startAt);
    const endAt = fromLocalInput(form.endAt);
    if (!startAt || !endAt || endAt <= startAt) {
        toast.warning('起止都要填，截止晚于起始');
        return;
    }
    if (form.scope === 'some' && form.priceIDs.length === 0) {
        toast.warning('挑几行时至少勾一行');
        return;
    }
    emit('submit', { name, rate_bps: rate, price_ids: form.scope === 'some' ? [...form.priceIDs] : [], start_at: startAt, end_at: endAt });
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="sale-form-dialog" :show-close="false" class="max-w-[640px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirstField">
            <DialogHeaderRow test-id="sale-form" :icon="editing ? Pencil : Timer" :title="editing ? '编辑限时折扣' : '新建限时折扣'" description="到点自动按折后价卖" />
            <div data-testid="sale-form-body" class="max-h-[65vh] space-y-3 overflow-y-auto sm:border-y sm:border-border/60 sm:py-2">
                <div class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_9rem]">
                    <div class="space-y-1.5">
                        <Label for="sale-form-name" class="block text-xs font-medium text-muted-foreground">名称</Label>
                        <Input id="sale-form-name" v-model="form.name" data-testid="sale-form-name" :maxlength="PROMOTION_NAME_MAX" autocomplete="off" placeholder="如 国庆八折" :class="inputClass" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="sale-form-rate" class="block text-xs font-medium text-muted-foreground">付几成（%）</Label>
                        <Input id="sale-form-rate" v-model="form.rate" data-testid="sale-form-rate" inputmode="decimal" autocomplete="off" placeholder="80 即八折" :class="[...inputClass, 'font-mono tabular-nums']" />
                    </div>
                </div>
                <div class="grid gap-3 sm:grid-cols-2">
                    <div class="space-y-1.5">
                        <Label for="sale-form-start" class="block text-xs font-medium text-muted-foreground">开始</Label>
                        <Input id="sale-form-start" v-model="form.startAt" data-testid="sale-form-start" type="datetime-local" :class="[...inputClass, 'promotion-time-input']" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="sale-form-end" class="block text-xs font-medium text-muted-foreground">结束</Label>
                        <Input id="sale-form-end" v-model="form.endAt" data-testid="sale-form-end" type="datetime-local" :class="[...inputClass, 'promotion-time-input']" />
                    </div>
                </div>
                <PromotionRowPicker v-model="form.priceIDs" v-model:scope="form.scope" :rows="rows" test-id="sale-form-rows" />
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="sale-form-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    {{ editing ? '保存' : '创建' }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
