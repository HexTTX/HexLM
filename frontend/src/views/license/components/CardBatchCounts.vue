<script setup lang="ts">
// CardBatchCounts: how a batch splits by card state, as small badges; empty states are left out.
import { computed } from 'vue';
import { Badge } from '@/components/ui/badge';
import { cn } from '@/lib/utils';
import { CARD_STATES, CARD_STATE_LABELS, type CardBatchCounts, type CardState } from '@/types/cardBatch';

const props = defineProps<{
    counts: CardBatchCounts;
}>();

const stateClasses: Record<CardState, string> = {
    unused: 'bg-primary/10 text-primary',
    redeemed: 'bg-success/10 text-success',
    expired: 'bg-muted text-muted-foreground',
    revoked: 'bg-destructive/10 text-destructive',
};

const shown = computed(() => CARD_STATES.filter(state => props.counts[state] > 0));
</script>

<template>
    <div data-testid="card-batch-counts" class="flex min-w-0 flex-wrap items-center gap-1">
        <span data-testid="card-batch-total" class="mr-0.5 text-xs text-muted-foreground">共 <span class="font-semibold text-foreground">{{ counts.total }}</span> 张</span>
        <Badge
            v-for="state in shown"
            :key="state"
            :data-testid="`card-batch-count-${state}`"
            :class="cn('h-5 border-transparent px-1.5 text-[10px] shadow-none', stateClasses[state])"
        >
            {{ CARD_STATE_LABELS[state] }} {{ counts[state] }}
        </Badge>
    </div>
</template>
