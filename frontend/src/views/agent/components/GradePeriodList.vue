<script setup lang="ts">
// GradePeriodList: an agent's periods, the newest month first (FD 34.3): the month's net, the grade
// it left him in with that moment's rate, the streaks, and whether it moved the grade.
import { Badge } from '@/components/ui/badge';
import { netFen, periodMonth, periodMove, ratePercent, type AgentPeriod } from '@/types/grade';

defineProps<{
    periods: AgentPeriod[];
}>();
</script>

<template>
    <p v-if="periods.length === 0" data-testid="grade-periods-empty" class="py-6 text-center text-sm text-muted-foreground">还没有考核记录，下个月初出第一期</p>
    <div v-else data-testid="grade-periods" class="divide-y rounded-md border border-border/60">
        <div v-for="(period, index) in periods" :key="period.period_start" data-testid="grade-period" class="flex items-center gap-3 px-3 py-2">
            <div class="min-w-0 flex-1 space-y-0.5">
                <div class="flex min-w-0 items-center gap-2">
                    <span data-testid="grade-period-month" class="shrink-0 text-sm text-foreground">{{ periodMonth(period.period_start) }}</span>
                    <Badge
                        v-if="periodMove(periods, index)"
                        data-testid="grade-period-move"
                        :class="periodMove(periods, index) === 'up' ? 'h-5 border-transparent bg-success/10 px-1.5 text-[10px] text-success shadow-none' : 'h-5 border-transparent bg-warning/10 px-1.5 text-[10px] text-warning shadow-none'"
                    >
                        {{ periodMove(periods, index) === 'up' ? '升档' : '降档' }}
                    </Badge>
                    <span data-testid="grade-period-net" class="ml-auto shrink-0 font-mono text-sm text-foreground">{{ netFen(period.net_gmv_minor) }}</span>
                </div>
                <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                    <span data-testid="grade-period-grade" class="shrink-0">{{ period.grade === 0 ? '未设阶梯' : `第 ${period.grade} 档 · ${ratePercent(period.next_rate_bps)}` }}</span>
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
        </div>
    </div>
</template>
