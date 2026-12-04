<script setup lang="ts">
// GradePeriodList: an agent's periods, the newest month first: the month's net, the grade
// it left him in with that moment's rate, the streaks, and whether it moved the grade. It sits in a
// dialog and a card, so its columns start at sm; phones keep the net and the move at the far right.
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import { Badge } from '@/components/ui/badge';
import { cn } from '@/lib/utils';
import { netFen, periodMonth, periodMove, ratePercent, type AgentPeriod } from '@/types/grade';
import { GRADE_PERIOD_COLUMNS, GRADE_PERIOD_HEADINGS } from './agentListGrids';

defineProps<{
    periods: AgentPeriod[];
}>();
</script>

<template>
    <p v-if="periods.length === 0" data-testid="grade-periods-empty" class="py-6 text-center text-sm text-muted-foreground">还没有考核记录，下个月初出第一期</p>
    <div v-else data-testid="grade-periods" class="overflow-hidden rounded-md border border-border/60 bg-muted/15">
        <ListColumnHeader data-test-id="grade-periods-header" :columns="GRADE_PERIOD_COLUMNS" :headings="GRADE_PERIOD_HEADINGS" show-from="sm" />
        <div class="divide-y">
            <div
                v-for="(period, index) in periods"
                :key="period.period_start"
                data-testid="grade-period"
                :class="cn('flex items-center gap-3 px-3 py-2 transition-colors hover:bg-muted/30 sm:grid sm:gap-0 sm:p-0', GRADE_PERIOD_COLUMNS)"
            >
                <div class="min-w-0 flex-1 space-y-0.5 sm:px-3 sm:py-2">
                    <span data-testid="grade-period-month" class="block font-mono text-sm tabular-nums text-foreground">{{ periodMonth(period.period_start) }}</span>
                    <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                        <span data-testid="grade-period-grade" class="shrink-0 font-mono tabular-nums">{{ period.grade === 0 ? '未设阶梯' : `第 ${period.grade} 档 · ${ratePercent(period.next_rate_bps)}` }}</span>
                        <template v-if="period.low_streak > 0">
                            <span aria-hidden="true">·</span>
                            <span data-testid="grade-period-low" class="shrink-0">低于保级线 {{ period.low_streak }} 期</span>
                        </template>
                        <template v-if="period.zero_streak > 0">
                            <span aria-hidden="true">·</span>
                            <span data-testid="grade-period-zero" class="shrink-0">零成交 {{ period.zero_streak }} 期</span>
                        </template>
                    </div>
                </div>
                <span data-testid="grade-period-net" class="shrink-0 font-mono text-sm font-semibold tabular-nums text-foreground sm:px-3 sm:text-right">{{ netFen(period.net_gmv_minor) }}</span>
                <div data-testid="grade-period-move-cell" class="flex shrink-0 items-center justify-center sm:px-3">
                    <Badge
                        v-if="periodMove(periods, index)"
                        data-testid="grade-period-move"
                        :class="periodMove(periods, index) === 'up' ? 'h-5 whitespace-nowrap border-transparent bg-success/10 px-1.5 text-xs text-success shadow-none' : 'h-5 whitespace-nowrap border-transparent bg-warning/10 px-1.5 text-xs text-warning shadow-none'"
                    >
                        {{ periodMove(periods, index) === 'up' ? '升档' : '降档' }}
                    </Badge>
                    <!-- Keeps the column on wide screens; a card has nothing to align, so it shows nothing. -->
                    <span v-else class="hidden text-xs text-muted-foreground/55 sm:inline">—</span>
                </div>
            </div>
        </div>
    </div>
</template>
