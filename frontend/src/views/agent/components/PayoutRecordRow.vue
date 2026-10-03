<script setup lang="ts">
// PayoutRecordRow: one payout mark (FD 33.5, 33.7). The owner's row says who marked it and leads to
// the commissions it settled; an agent's row only says what he was paid and with which transfer.
import { Button } from '@/components/ui/button';
import { commissionFen, type PayoutRecord } from '@/types/commission';
import { formatDateTime } from '@/utils/formatters';

withDefaults(defineProps<{
    item: PayoutRecord;
    agentView?: boolean;
}>(), {
    agentView: false,
});

const emit = defineEmits<{
    open: [item: PayoutRecord];
}>();
</script>

<template>
    <div data-testid="payout-record-row" class="flex items-center gap-3 px-3 py-2.5">
        <div class="min-w-0 flex-1 space-y-1">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="payout-record-title" class="min-w-0 truncate text-sm font-medium text-foreground">
                    {{ agentView ? '佣金打款' : item.agent_name }}
                </span>
                <span data-testid="payout-record-amount" class="ml-auto shrink-0 font-mono text-sm text-foreground">{{ commissionFen(item.amount_minor) }}</span>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="payout-record-at" class="shrink-0">{{ formatDateTime(item.settled_at) }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="payout-record-ref" class="min-w-0 truncate font-mono">{{ item.payout_ref }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="payout-record-count" class="shrink-0">{{ item.count }} 笔</span>
                <template v-if="!agentView && item.settled_by_name">
                    <span aria-hidden="true" class="max-sm:hidden">·</span>
                    <span data-testid="payout-record-by" class="max-w-[25%] shrink-0 truncate max-sm:hidden">{{ item.settled_by_name }} 标记</span>
                </template>
            </div>
        </div>
        <Button
            v-if="!agentView"
            data-testid="payout-record-open"
            variant="outline"
            size="sm"
            class="h-8 shrink-0 px-3 text-xs"
            @click="emit('open', item)"
        >
            明细
        </Button>
    </div>
</template>
