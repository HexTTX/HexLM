<script setup lang="ts">
// MiddleEllipsis: a long value on one line that keeps its tail in view and cuts the middle when
// space runs out, so two links that differ only at the end still look different.
import { computed } from 'vue';

const props = withDefaults(defineProps<{
    text: string;
    // Characters kept at the end.
    tail?: number;
}>(), {
    tail: 10,
});

const parts = computed(() => {
    const cut = Math.max(0, props.text.length - props.tail);
    return { head: props.text.slice(0, cut), tail: props.text.slice(cut) };
});
</script>

<template>
    <span class="flex min-w-0 whitespace-nowrap">
        <span data-testid="middle-ellipsis-head" class="min-w-0 truncate">{{ parts.head }}</span>
        <span class="shrink-0">{{ parts.tail }}</span>
    </span>
</template>
