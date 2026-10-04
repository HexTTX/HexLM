<script setup lang="ts">
// LedgerPeriodNav: the days a ledger view covers. It pages a month at a time up to the current one,
// or shows a chosen range with the way back to months. The sales ledger and the business board's
// revenue break share it.
import { computed } from 'vue';
import { CalendarRange, ChevronLeft, ChevronRight, Undo2 } from 'lucide-vue-next';
import { Button, TooltipButton } from '@/components/ui/button';
import { isWholeMonth, monthWords, rangeWords } from '@/types/salesLedger';

const props = withDefaults(defineProps<{
    from: string;
    to: string;
    // The first day of the current month, as the server counts it; empty until it said.
    thisMonth: string;
    // Whether a range of chosen days may be picked; an agent's views page by month only.
    customRange?: boolean;
    testPrefix?: string;
}>(), {
    customRange: true,
    testPrefix: 'ledger',
});

const emit = defineEmits<{
    shift: [months: number];
    custom: [];
    monthly: [];
}>();

const monthly = computed(() => isWholeMonth(props.from, props.to));
const atThisMonth = computed(() => !props.thisMonth || props.from >= props.thisMonth);
const periodWords = computed(() => (monthly.value ? monthWords(props.from) : rangeWords(props.from, props.to, props.thisMonth.slice(0, 4))));
</script>

<template>
    <div :data-testid="`${testPrefix}-period`" class="flex min-w-0 items-center gap-1.5">
        <template v-if="monthly">
            <TooltipButton :data-testid="`${testPrefix}-previous-month`" label="上一月" variant="ghost" size="icon" class="h-8 w-8" @click="emit('shift', -1)">
                <ChevronLeft class="h-4 w-4" />
            </TooltipButton>
            <span :data-testid="`${testPrefix}-period-words`" class="min-w-[7.5rem] text-center text-sm font-semibold text-foreground">{{ periodWords }}</span>
            <TooltipButton :data-testid="`${testPrefix}-next-month`" label="下一月" variant="ghost" size="icon" class="h-8 w-8" :disabled="atThisMonth" @click="emit('shift', 1)">
                <ChevronRight class="h-4 w-4" />
            </TooltipButton>
            <Button v-if="customRange" :data-testid="`${testPrefix}-custom-range`" variant="outline" size="sm" class="ml-1 h-8 px-2.5 text-xs" @click="emit('custom')">
                <CalendarRange class="mr-1.5 h-3.5 w-3.5" /> 自定日期
            </Button>
        </template>
        <template v-else>
            <span :data-testid="`${testPrefix}-period-words`" class="truncate text-sm font-semibold text-foreground">{{ periodWords }}</span>
            <Button :data-testid="`${testPrefix}-edit-range`" variant="ghost" size="sm" class="h-8 px-2 text-xs" @click="emit('custom')">改日期</Button>
            <Button :data-testid="`${testPrefix}-back-to-months`" variant="outline" size="sm" class="h-8 px-2.5 text-xs" @click="emit('monthly')">
                <Undo2 class="mr-1.5 h-3.5 w-3.5" /> 回到按月
            </Button>
        </template>
    </div>
</template>
