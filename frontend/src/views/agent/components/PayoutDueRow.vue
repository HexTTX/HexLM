<script setup lang="ts">
// PayoutDueRow: what one agent is owed in this month's payout (FD 33.2), marked paid from the row.
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { AGENT_KIND_LABELS } from '@/types/agent';
import { commissionFen, type PayoutDue } from '@/types/commission';
import { formatDateTime } from '@/utils/formatters';

defineProps<{
    item: PayoutDue;
}>();

const emit = defineEmits<{
    mark: [item: PayoutDue];
}>();
</script>

<template>
    <div data-testid="payout-due-row" class="flex items-center gap-3 px-3 py-2.5">
        <div class="min-w-0 flex-1 space-y-1">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="payout-due-agent" class="min-w-0 truncate text-sm font-medium text-foreground">{{ item.agent_name }}</span>
                <Badge data-testid="payout-due-kind" variant="outline" class="h-5 shrink-0 px-1.5 text-[10px] font-normal text-muted-foreground shadow-none">
                    {{ AGENT_KIND_LABELS[item.agent_kind] ?? item.agent_kind }}
                </Badge>
                <span data-testid="payout-due-amount" class="ml-auto shrink-0 font-mono text-sm font-semibold text-foreground">{{ commissionFen(item.amount_minor) }}</span>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="payout-due-count" class="shrink-0">{{ item.count }} 笔</span>
                <template v-if="item.clawback_count > 0">
                    <span aria-hidden="true">·</span>
                    <span data-testid="payout-due-clawback" class="shrink-0">含扣回 {{ item.clawback_count }} 笔 {{ commissionFen(item.clawback_minor) }}</span>
                </template>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="payout-due-earliest" class="min-w-0 truncate max-sm:hidden">最早计提 {{ formatDateTime(item.earliest_at, 'date') }}</span>
            </div>
        </div>
        <Button data-testid="payout-due-mark" size="sm" class="h-8 shrink-0 px-3 text-xs" @click="emit('mark', item)">标已打款</Button>
    </div>
</template>
