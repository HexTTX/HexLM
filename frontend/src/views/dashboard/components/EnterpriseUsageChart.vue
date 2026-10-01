<script setup lang="ts">
// EnterpriseUsageChart: thirty days of seat gate decisions as stacked columns, admissions at the
// bottom and the two kinds of refusal above; hovering a column spells the day out.
import { computed } from 'vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import type { SeatUsageDay } from '@/types/enterprise';

const props = defineProps<{
    days: SeatUsageDay[];
}>();

const peak = computed(() => Math.max(1, ...props.days.map(day => day.granted + day.unassigned + day.pool_full)));
const empty = computed(() => props.days.every(day => day.granted + day.unassigned + day.pool_full === 0));

function share(count: number): string {
    return `${(count / peak.value) * 100}%`;
}

function label(day: SeatUsageDay): string {
    return `${day.date.slice(5)} 准入 ${day.granted} 次 · 未上名单 ${day.unassigned} 次 · 席位已满 ${day.pool_full} 次`;
}

// The axis names the first, middle and last day only.
const axis = computed(() => {
    const days = props.days;
    if (days.length === 0) return [];
    return [days[0]!, days[Math.floor(days.length / 2)]!, days[days.length - 1]!].map(day => day.date.slice(5));
});
</script>

<template>
    <div data-testid="enterprise-usage-chart" class="space-y-1.5">
        <div class="relative flex h-32 items-end gap-[3px]" role="img" aria-label="近 30 天席位记录">
            <p v-if="empty" data-testid="enterprise-usage-empty" class="absolute inset-0 flex items-center justify-center text-xs text-muted-foreground">近 30 天没有席位记录</p>
            <HoverTooltip v-for="day in days" :key="day.date" :content="label(day)">
                <div data-testid="enterprise-usage-day" class="flex h-full min-w-0 flex-1 flex-col-reverse rounded-sm bg-muted/40">
                    <div class="w-full rounded-b-sm bg-success" :style="{ height: share(day.granted) }" />
                    <div class="w-full bg-warning/50" :style="{ height: share(day.unassigned) }" />
                    <div class="w-full rounded-t-sm bg-warning" :style="{ height: share(day.pool_full) }" />
                </div>
            </HoverTooltip>
        </div>
        <div class="flex justify-between text-[10px] text-muted-foreground">
            <span v-for="(date, index) in axis" :key="index">{{ date }}</span>
        </div>
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[10px] text-muted-foreground">
            <span class="flex items-center gap-1"><span class="h-2 w-2 rounded-sm bg-success" />准入</span>
            <span class="flex items-center gap-1"><span class="h-2 w-2 rounded-sm bg-warning/50" />未上名单</span>
            <span class="flex items-center gap-1"><span class="h-2 w-2 rounded-sm bg-warning" />席位已满</span>
        </div>
    </div>
</template>
