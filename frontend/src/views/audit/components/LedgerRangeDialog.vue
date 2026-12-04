<script setup lang="ts">
// LedgerRangeDialog: picks the business days the sales ledger covers, at most 366 of them.
import { computed, reactive, watch } from 'vue';
import { CalendarRange } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { LEDGER_RANGE_MAX_DAYS, rangeDays } from '@/types/salesLedger';

const props = defineProps<{
    open: boolean;
    // The range shown now, offered as the starting point.
    from: string;
    to: string;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    apply: [from: string, to: string];
}>();

const form = reactive({ from: '', to: '' });
const inputClass = ['app-control-panel ledger-date-input h-9 w-full min-w-0 rounded-md font-mono tabular-nums sm:h-8', dialogInputClass];

watch(() => props.open, open => {
    if (open) Object.assign(form, { from: props.from, to: props.to });
}, { immediate: true });

const problem = computed(() => {
    if (!form.from || !form.to) return '请填起止两天';
    const days = rangeDays(form.from, form.to);
    if (Number.isNaN(days)) return '日期不对';
    if (days < 1) return '截止不能早于起始';
    if (days > LEDGER_RANGE_MAX_DAYS) return `最长 ${LEDGER_RANGE_MAX_DAYS} 天`;
    return '';
});

function focusFirst(event: Event) {
    event.preventDefault();
    document.getElementById('ledger-range-from')?.focus();
}

function apply() {
    if (problem.value) return;
    emit('apply', form.from, form.to);
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="emit('update:open', $event)">
        <DialogContent data-testid="ledger-range-dialog" :show-close="false" class="max-w-[440px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirst">
            <DialogHeaderRow test-id="ledger-range" :icon="CalendarRange" title="自定日期" description="按业务时区的自然日，最长 366 天" />
            <div data-testid="ledger-range-body" class="space-y-1.5 sm:border-y sm:border-border/60 sm:py-2">
                <div class="grid grid-cols-2 gap-3">
                    <div class="space-y-1.5">
                        <Label for="ledger-range-from" class="block text-xs font-medium text-muted-foreground">起始日</Label>
                        <Input id="ledger-range-from" v-model="form.from" data-testid="ledger-range-from" type="date" :max="form.to || undefined" :class="inputClass" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="ledger-range-to" class="block text-xs font-medium text-muted-foreground">截止日</Label>
                        <Input id="ledger-range-to" v-model="form.to" data-testid="ledger-range-to" type="date" :min="form.from || undefined" :class="inputClass" />
                    </div>
                </div>
                <p data-testid="ledger-range-problem" :class="['h-4 truncate text-[11px]', problem ? 'text-warning' : 'text-muted-foreground']">
                    {{ problem || `共 ${rangeDays(form.from, form.to)} 天，两头都算` }}
                </p>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="ledger-range-apply" class="sm:h-8 sm:px-3 sm:py-0" :disabled="Boolean(problem)" @click="apply">确定</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>

<style>
input.ledger-date-input[type="date"] {
    color-scheme: light dark;
}

input.ledger-date-input[type="date"]::-webkit-calendar-picker-indicator {
    cursor: pointer;
    opacity: 0.72;
}

input.ledger-date-input[type="date"]::-webkit-calendar-picker-indicator:hover {
    opacity: 1;
}
</style>
