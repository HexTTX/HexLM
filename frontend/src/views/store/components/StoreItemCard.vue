<script setup lang="ts">
// StoreItemCard: one item a store sells, picked by clicking it; one order takes one item.
import { computed } from 'vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { cn } from '@/lib/utils';
import { formatYuan, storeItemWords, type StoreItem } from '@/types/store';

const props = defineProps<{
    item: StoreItem;
    selected: boolean;
}>();

const emit = defineEmits<{
    select: [item: StoreItem];
}>();

const words = computed(() => storeItemWords(props.item.item_type, props.item.item_code));
const features = computed(() => props.item.features.join('、'));
</script>

<template>
    <button
        type="button"
        role="radio"
        data-testid="store-item"
        :aria-checked="props.selected"
        :class="cn(
            'flex min-h-[88px] w-full flex-col items-start justify-between gap-2 rounded-lg border-2 bg-card p-3 text-left transition-colors',
            props.selected ? 'border-primary bg-primary/5' : 'border-border hover:border-primary/40',
        )"
        @click="emit('select', props.item)"
    >
        <span data-testid="store-item-name" :class="cn('text-sm font-semibold', props.selected ? 'text-primary' : 'text-foreground')">{{ words }}</span>
        <span class="flex w-full items-end justify-between gap-2">
            <HoverTooltip :content="features ? `含 ${features}` : ''">
                <span data-testid="store-item-features" class="min-w-0 truncate text-xs text-muted-foreground">{{ features ? `含 ${features}` : '' }}</span>
            </HoverTooltip>
            <span data-testid="store-item-price" class="shrink-0 font-mono text-base font-bold text-foreground">{{ formatYuan(props.item.amount_minor) }}</span>
        </span>
    </button>
</template>
