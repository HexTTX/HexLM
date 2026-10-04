<script setup lang="ts">
// StoreItemCard: one item a store sells, picked by clicking it; one order takes one item. An item
// on a running sale shows its sale price over the price it came down from (FD 26.2).
import { computed } from 'vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { cn } from '@/lib/utils';
import { wholesaleDiscountWords } from '@/types/agent';
import { formatYuan, storeItemTitle, type StoreItem } from '@/types/store';

const props = defineProps<{
    item: StoreItem;
    selected: boolean;
}>();

const emit = defineEmits<{
    select: [item: StoreItem];
}>();

const words = computed(() => storeItemTitle(props.item));
const features = computed(() => props.item.features.join('、'));
const saleBadge = computed(() => (props.item.sale_rate_bps ? `限时${wholesaleDiscountWords(props.item.sale_rate_bps)}` : ''));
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
        <span class="flex w-full min-w-0 items-start justify-between gap-2">
            <span data-testid="store-item-name" :class="cn('text-sm font-semibold', props.selected ? 'text-primary' : 'text-foreground')">{{ words }}</span>
            <span v-if="saleBadge" data-testid="store-item-sale" class="shrink-0 rounded bg-primary/10 px-1.5 py-0.5 text-[10px] font-semibold text-primary">{{ saleBadge }}</span>
        </span>
        <span class="flex w-full items-end justify-between gap-2">
            <HoverTooltip :content="features ? `含 ${features}` : ''">
                <span data-testid="store-item-features" class="min-w-0 truncate text-xs text-muted-foreground">{{ features ? `含 ${features}` : '' }}</span>
            </HoverTooltip>
            <span class="flex shrink-0 items-baseline gap-1.5">
                <span v-if="props.item.list_minor" data-testid="store-item-list-price" class="font-mono text-xs text-muted-foreground line-through">{{ formatYuan(props.item.list_minor) }}</span>
                <span data-testid="store-item-price" class="font-mono text-base font-bold text-foreground">{{ formatYuan(props.item.amount_minor) }}</span>
            </span>
        </span>
    </button>
</template>
