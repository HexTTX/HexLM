<script setup lang="ts">
// LedgerPeriodCard: the days the sales ledger covers and what they add up to. It pages a month at
// a time up to the current one, or shows a chosen range with the way back to months. The owner's
// totals count commission payouts too; an agent's own ledger has none, and no chosen ranges.
import { computed } from 'vue';
import { CalendarRange, ChevronLeft, ChevronRight, Undo2 } from 'lucide-vue-next';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { formatFen } from '@/types/pricing';
import { isWholeMonth, monthWords, rangeWords, type LedgerSummary } from '@/types/salesLedger';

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

const monthly = computed(() => isWholeMonth(props.from, props.to));
const atThisMonth = computed(() => !props.thisMonth || props.from >= props.thisMonth);
const periodWords = computed(() => (monthly.value ? monthWords(props.from) : rangeWords(props.from, props.to, props.thisMonth.slice(0, 4))));
const net = computed(() => (props.summary.net_minor < 0 ? `−${formatFen(-props.summary.net_minor)}` : formatFen(props.summary.net_minor)));
</script>

<template>
    <Card data-testid="ledger-period-card" class="app-content-panel shadow-none border-muted">
        <CardContent class="flex flex-col gap-3 p-3 sm:flex-row sm:items-center sm:justify-between">
            <div data-testid="ledger-period" class="flex min-w-0 items-center gap-1.5">
                <template v-if="monthly">
                    <TooltipButton data-testid="ledger-previous-month" label="上一月" variant="ghost" size="icon" class="h-8 w-8" @click="emit('shift', -1)">
                        <ChevronLeft class="h-4 w-4" />
                    </TooltipButton>
                    <span data-testid="ledger-period-words" class="min-w-[7.5rem] text-center text-sm font-semibold text-foreground">{{ periodWords }}</span>
                    <TooltipButton data-testid="ledger-next-month" label="下一月" variant="ghost" size="icon" class="h-8 w-8" :disabled="atThisMonth" @click="emit('shift', 1)">
                        <ChevronRight class="h-4 w-4" />
                    </TooltipButton>
                    <Button v-if="!agentView" data-testid="ledger-custom-range" variant="outline" size="sm" class="ml-1 h-8 px-2.5 text-xs" @click="emit('custom')">
                        <CalendarRange class="mr-1.5 h-3.5 w-3.5" /> 自定日期
                    </Button>
                </template>
                <template v-else>
                    <span data-testid="ledger-period-words" class="truncate text-sm font-semibold text-foreground">{{ periodWords }}</span>
                    <Button data-testid="ledger-edit-range" variant="ghost" size="sm" class="h-8 px-2 text-xs" @click="emit('custom')">改日期</Button>
                    <Button data-testid="ledger-back-to-months" variant="outline" size="sm" class="h-8 px-2.5 text-xs" @click="emit('monthly')">
                        <Undo2 class="mr-1.5 h-3.5 w-3.5" /> 回到按月
                    </Button>
                </template>
            </div>
            <dl data-testid="ledger-summary" :class="['grid gap-2 sm:flex sm:gap-6', agentView ? 'grid-cols-3' : 'grid-cols-2']">
                <div class="min-w-0 space-y-0.5 sm:text-right">
                    <dt class="truncate text-[11px] text-muted-foreground">收款 · {{ summary.receipt_count }} 笔</dt>
                    <dd data-testid="ledger-summary-receipts" class="truncate font-mono text-sm font-semibold text-foreground">{{ formatFen(summary.receipt_minor) }}</dd>
                </div>
                <div class="min-w-0 space-y-0.5 sm:text-right">
                    <dt class="truncate text-[11px] text-muted-foreground">退款 · {{ summary.refund_count }} 笔</dt>
                    <dd data-testid="ledger-summary-refunds" class="truncate font-mono text-sm font-semibold text-foreground">{{ formatFen(summary.refund_minor) }}</dd>
                </div>
                <div v-if="!agentView" class="min-w-0 space-y-0.5 sm:text-right">
                    <dt class="truncate text-[11px] text-muted-foreground">佣金 · {{ summary.commission_count }} 笔</dt>
                    <dd data-testid="ledger-summary-commissions" class="truncate font-mono text-sm font-semibold text-foreground">{{ formatFen(summary.commission_minor) }}</dd>
                </div>
                <div class="min-w-0 space-y-0.5 sm:text-right">
                    <dt class="truncate text-[11px] text-muted-foreground">净额</dt>
                    <dd data-testid="ledger-summary-net" class="truncate font-mono text-sm font-semibold text-primary">{{ net }}</dd>
                </div>
            </dl>
        </CardContent>
    </Card>
</template>
