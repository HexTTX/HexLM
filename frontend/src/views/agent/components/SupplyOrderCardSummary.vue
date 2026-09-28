<script setup lang="ts">
// SupplyOrderCardSummary: the cards a processed supply order minted, counted by state, with the way
// to their batch and, for the agent who bought them, to the numbers that can still be redeemed.
// Card numbers are never shown here.
import { KeyRound, Layers } from 'lucide-vue-next';
import { useRouter } from 'vue-router';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { CARD_STATES, CARD_STATE_LABELS, type CardBatchCounts, type CardState } from '@/types/cardBatch';

const props = defineProps<{
    batchId: string;
    counts: CardBatchCounts;
    // The agent portal opens the batch on his own card page and may fetch numbers; the owner may not.
    agent: boolean;
}>();

const emit = defineEmits<{
    'fetch-codes': [];
}>();

const router = useRouter();

const stateClasses: Record<CardState, string> = {
    unused: 'text-primary',
    redeemed: 'text-success',
    expired: 'text-muted-foreground',
    revoked: 'text-destructive',
};

function openBatch() {
    void router.push({ path: props.agent ? '/agent-portal/cards' : '/license/cards', query: { batch: props.batchId } });
}
</script>

<template>
    <section data-testid="supply-order-cards" class="rounded-lg border border-border/60 bg-muted/10 p-3 max-sm:p-2.5">
        <div class="flex min-w-0 items-center justify-between gap-2">
            <p data-testid="supply-order-cards-total" class="min-w-0 truncate text-xs text-muted-foreground">
                卡密 共 <span class="font-semibold text-foreground tabular-nums">{{ counts.total }}</span> 张
            </p>
            <div class="flex shrink-0 items-center gap-2">
                <Button data-testid="supply-order-view-batch" variant="outline" size="sm" class="h-7 px-2 text-xs" @click="openBatch">
                    <Layers class="mr-1 h-3.5 w-3.5" /> 查看批次
                </Button>
                <Button v-if="agent" data-testid="supply-order-fetch-codes" size="sm" class="h-7 px-2 text-xs" @click="emit('fetch-codes')">
                    <KeyRound class="mr-1 h-3.5 w-3.5" /> 取卡号
                </Button>
            </div>
        </div>
        <div class="mt-2 grid grid-cols-4 gap-2">
            <div
                v-for="state in CARD_STATES"
                :key="state"
                :data-testid="`supply-order-count-${state}`"
                class="min-w-0 rounded-md border border-border/50 bg-background/70 px-1 py-1.5 text-center"
            >
                <p :class="cn('text-sm font-semibold tabular-nums', stateClasses[state])">{{ counts[state] }}</p>
                <p class="text-[10px] text-muted-foreground">{{ CARD_STATE_LABELS[state] }}</p>
            </div>
        </div>
    </section>
</template>
