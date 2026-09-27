<script setup lang="ts">
// CardBatchSourceBadge: which road a batch came by — shop, wholesale or a trial issue.
import { Badge } from '@/components/ui/badge';
import { cn } from '@/lib/utils';
import { CARD_BATCH_SOURCE_LABELS, type CardBatchSource } from '@/types/cardBatch';

defineProps<{
    source: CardBatchSource;
}>();

const sourceClasses: Record<CardBatchSource, string> = {
    shop: 'border-border/70 text-muted-foreground',
    wholesale: 'border-warning/30 text-warning',
    trial_issue: 'border-primary/30 text-primary',
};
</script>

<template>
    <Badge data-testid="card-batch-source" variant="outline" :class="cn('h-5 shrink-0 text-[10px]', sourceClasses[source])">
        {{ CARD_BATCH_SOURCE_LABELS[source] }}
    </Badge>
</template>
