<script setup lang="ts">
// CardBatchSourceBadge: which road a batch came by. The source is a category, not a state, so every
// source shares one neutral style and only the text differs.
import { Badge } from '@/components/ui/badge';
import { CARD_BATCH_SOURCE_LABELS, type CardBatchSource } from '@/types/cardBatch';

defineProps<{
    source: CardBatchSource;
}>();
</script>

<template>
    <Badge data-testid="card-batch-source" variant="outline" class="h-5 shrink-0 border-border/70 text-xs font-normal text-muted-foreground">
        {{ CARD_BATCH_SOURCE_LABELS[source] }}
    </Badge>
</template>
