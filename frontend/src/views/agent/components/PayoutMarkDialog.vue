<script setup lang="ts">
// PayoutMarkDialog: marks one agent's payout of this month paid with the reference of the offline
// transfer. A mark is never undone, so the dialog says so up front.
import { computed, ref, watch } from 'vue';
import { Banknote } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { PAYOUT_REF_MAX, commissionFen, type PayoutDue } from '@/types/commission';

const props = defineProps<{
    item: PayoutDue | null;
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payoutRef: string];
}>();

const payoutRef = ref('');

watch(() => props.item, item => {
    if (item) payoutRef.value = '';
});

const ready = computed(() => payoutRef.value.trim() !== '' && !props.submitting);

const facts = computed(() => {
    const item = props.item;
    if (!item) return [];
    const amount = item.clawback_count > 0 ? `${commissionFen(item.amount_minor)}（含扣回 ${commissionFen(item.clawback_minor)}）` : commissionFen(item.amount_minor);
    return [
        { key: 'agent', label: '游商', value: item.agent_name, mono: false },
        { key: 'count', label: '笔数', value: `${item.count} 笔`, mono: true },
        { key: 'amount', label: '金额', value: amount, mono: true },
    ];
});

function focusFirst(event: Event) {
    event.preventDefault();
    document.getElementById('payout-mark-ref')?.focus();
}

function submit() {
    if (!ready.value) return;
    emit('submit', payoutRef.value.trim());
}
</script>

<template>
    <Dialog v-if="item" :open="true" @update:open="emit('update:open', $event)">
        <DialogContent data-testid="payout-mark-dialog" :show-close="false" class="max-w-[440px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirst">
            <DialogHeaderRow test-id="payout-mark" :icon="Banknote" title="标已打款" description="线下打完款再标，标了不能撤" />
            <form data-testid="payout-mark-body" class="space-y-2 sm:border-y sm:border-border/60 sm:py-2" @submit.prevent="submit">
                <dl data-testid="payout-mark-facts" class="space-y-1 rounded-md border border-border/60 bg-muted/15 p-2.5">
                    <div v-for="fact in facts" :key="fact.key" class="flex items-center justify-between gap-3">
                        <dt class="shrink-0 text-xs text-muted-foreground">{{ fact.label }}</dt>
                        <dd :data-testid="`payout-mark-${fact.key}`" :class="['min-w-0 truncate text-right text-xs text-foreground', fact.mono && 'font-mono tabular-nums']">{{ fact.value }}</dd>
                    </div>
                </dl>
                <div class="space-y-1.5">
                    <Label for="payout-mark-ref" class="block text-xs font-medium text-muted-foreground">打款流水号</Label>
                    <Input
                        id="payout-mark-ref"
                        v-model="payoutRef"
                        data-testid="payout-mark-ref"
                        :maxlength="PAYOUT_REF_MAX"
                        placeholder="银行或支付平台的转账流水号"
                        autocomplete="off"
                        :class="['app-control-panel h-9 w-full rounded-md font-mono sm:h-8', dialogInputClass]"
                    />
                </div>
            </form>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="payout-mark-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="!ready" @click="submit">标已打款</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
