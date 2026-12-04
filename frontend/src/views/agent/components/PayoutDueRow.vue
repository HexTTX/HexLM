<script setup lang="ts">
// PayoutDueRow: what one agent is owed in this month's payout, marked paid from the row. A card
// below lg; from lg the columns of PAYOUT_DUE_COLUMNS under the list's header.
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { AGENT_KIND_LABELS } from '@/types/agent';
import { commissionFen, type PayoutDue } from '@/types/commission';
import { formatDateTime } from '@/utils/formatters';
import { PAYOUT_DUE_COLUMNS } from './agentListGrids';

defineProps<{
    item: PayoutDue;
}>();

const emit = defineEmits<{
    mark: [item: PayoutDue];
}>();
</script>

<template>
    <div data-testid="payout-due-row" :class="cn('flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:gap-0 lg:p-0', PAYOUT_DUE_COLUMNS)">
        <div class="min-w-0 flex-1 space-y-1 lg:px-3 lg:py-2.5">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="payout-due-agent" class="min-w-0 truncate text-sm font-medium text-foreground">{{ item.agent_name }}</span>
                <!-- Cards have no columns, so the kind stays beside the name there. -->
                <Badge data-testid="payout-due-kind-inline" variant="outline" class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs font-normal text-muted-foreground shadow-none lg:hidden">
                    {{ AGENT_KIND_LABELS[item.agent_kind] ?? item.agent_kind }}
                </Badge>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="payout-due-count" class="shrink-0 font-mono tabular-nums">{{ item.count }} 笔</span>
                <template v-if="item.clawback_count > 0">
                    <span aria-hidden="true">·</span>
                    <span data-testid="payout-due-clawback" class="shrink-0 font-mono tabular-nums">含扣回 {{ item.clawback_count }} 笔 {{ commissionFen(item.clawback_minor) }}</span>
                </template>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="payout-due-earliest" class="min-w-0 truncate font-mono tabular-nums max-sm:hidden">最早计提 {{ formatDateTime(item.earliest_at, 'date') }}</span>
            </div>
        </div>
        <div data-testid="payout-due-kind-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:px-3">
            <Badge data-testid="payout-due-kind" variant="outline" class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs font-normal text-muted-foreground shadow-none">
                {{ AGENT_KIND_LABELS[item.agent_kind] ?? item.agent_kind }}
            </Badge>
        </div>
        <span data-testid="payout-due-amount" class="shrink-0 font-mono text-sm font-semibold tabular-nums text-foreground lg:px-3 lg:text-right">{{ commissionFen(item.amount_minor) }}</span>
        <div class="flex shrink-0 justify-end lg:items-center lg:justify-center lg:px-3">
            <Button data-testid="payout-due-mark" size="sm" class="h-8 shrink-0 px-3 text-xs" @click="emit('mark', item)">标已打款</Button>
        </div>
    </div>
</template>
