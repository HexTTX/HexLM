<script setup lang="ts">
// PayoutRecordRow: one payout mark. The owner's row says who marked it and leads to
// the commissions it settled; an agent's row only says what he was paid and with which transfer.
// A card below lg; from lg the owner's columns or the agent's, under the list's header.
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { commissionFen, type PayoutRecord } from '@/types/commission';
import { formatDateTime } from '@/utils/formatters';
import { AGENT_PAYOUT_RECORD_COLUMNS, PAYOUT_RECORD_COLUMNS } from './agentListGrids';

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
    <div
        data-testid="payout-record-row"
        :class="cn('flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:gap-0 lg:p-0', agentView ? AGENT_PAYOUT_RECORD_COLUMNS : PAYOUT_RECORD_COLUMNS)"
    >
        <div class="min-w-0 flex-1 space-y-1 lg:px-3 lg:py-2.5">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="payout-record-title" class="min-w-0 truncate text-sm font-medium text-foreground">
                    {{ agentView ? '佣金打款' : item.agent_name }}
                </span>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="payout-record-at" class="shrink-0 font-mono tabular-nums">{{ formatDateTime(item.settled_at) }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="payout-record-ref" class="min-w-0 truncate font-mono">{{ item.payout_ref }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="payout-record-count" class="shrink-0 font-mono tabular-nums">{{ item.count }} 笔</span>
                <template v-if="!agentView && item.settled_by_name">
                    <span aria-hidden="true" class="max-sm:hidden">·</span>
                    <span data-testid="payout-record-by" class="max-w-[25%] shrink-0 truncate max-sm:hidden">{{ item.settled_by_name }} 标记</span>
                </template>
            </div>
        </div>
        <span data-testid="payout-record-amount" class="shrink-0 font-mono text-sm font-semibold tabular-nums text-foreground lg:px-3 lg:text-right">{{ commissionFen(item.amount_minor) }}</span>
        <div v-if="!agentView" class="flex shrink-0 justify-end lg:items-center lg:justify-center lg:px-3">
            <Button
                data-testid="payout-record-open"
                variant="outline"
                size="sm"
                class="h-8 shrink-0 px-3 text-xs"
                @click="emit('open', item)"
            >
                明细
            </Button>
        </div>
    </div>
</template>
