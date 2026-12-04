<script setup lang="ts">
// LedgerPeriodCard: the days the sales ledger covers and what they add up to. It pages a month at
// a time up to the current one, or shows a chosen range with the way back to months. The owner's
// totals count commission payouts too; an agent's own ledger has none, and no chosen ranges.
import { computed } from 'vue';
import { Card, CardContent } from '@/components/ui/card';
import { formatFen } from '@/types/pricing';
import type { LedgerSummary } from '@/types/salesLedger';
import LedgerPeriodNav from './LedgerPeriodNav.vue';

const props = withDefaults(defineProps<{
    from: string;
    to: string;
    // The first day of the current month, as the server counts it; empty until it said.
    thisMonth: string;
    summary: LedgerSummary;
    agentView?: boolean;
}>(), {
    agentView: false,
});

const emit = defineEmits<{
    shift: [months: number];
    custom: [];
    monthly: [];
}>();

const net = computed(() => (props.summary.net_minor < 0 ? `−${formatFen(-props.summary.net_minor)}` : formatFen(props.summary.net_minor)));
</script>

<template>
    <Card data-testid="ledger-period-card" class="app-content-panel shadow-none border-muted">
        <CardContent class="flex flex-col gap-3 p-3 sm:flex-row sm:items-center sm:justify-between">
            <LedgerPeriodNav
                :from="from"
                :to="to"
                :this-month="thisMonth"
                :custom-range="!agentView"
                @shift="months => emit('shift', months)"
                @custom="emit('custom')"
                @monthly="emit('monthly')"
            />
            <dl data-testid="ledger-summary" :class="['grid gap-2 sm:flex sm:gap-6', agentView ? 'grid-cols-3' : 'grid-cols-2']">
                <div class="min-w-0 space-y-0.5 text-center">
                    <dt class="truncate font-mono text-[11px] tabular-nums text-muted-foreground">收款 · {{ summary.receipt_count }} 笔</dt>
                    <dd data-testid="ledger-summary-receipts" class="truncate font-mono text-sm font-semibold tabular-nums text-foreground">{{ formatFen(summary.receipt_minor) }}</dd>
                </div>
                <div class="min-w-0 space-y-0.5 text-center">
                    <dt class="truncate font-mono text-[11px] tabular-nums text-muted-foreground">退款 · {{ summary.refund_count }} 笔</dt>
                    <dd data-testid="ledger-summary-refunds" class="truncate font-mono text-sm font-semibold tabular-nums text-foreground">{{ formatFen(summary.refund_minor) }}</dd>
                </div>
                <div v-if="!agentView" class="min-w-0 space-y-0.5 text-center">
                    <dt class="truncate font-mono text-[11px] tabular-nums text-muted-foreground">佣金 · {{ summary.commission_count }} 笔</dt>
                    <dd data-testid="ledger-summary-commissions" class="truncate font-mono text-sm font-semibold tabular-nums text-foreground">{{ formatFen(summary.commission_minor) }}</dd>
                </div>
                <div class="min-w-0 space-y-0.5 text-center sm:text-right">
                    <dt class="truncate text-[11px] text-muted-foreground">净额</dt>
                    <dd data-testid="ledger-summary-net" class="truncate font-mono text-sm font-semibold tabular-nums text-primary">{{ net }}</dd>
                </div>
            </dl>
        </CardContent>
    </Card>
</template>
