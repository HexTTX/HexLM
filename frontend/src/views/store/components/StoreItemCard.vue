<script setup lang="ts">
// StoreItemCard: one item a store sells, picked by clicking it; one order takes one item. An item
// on a running sale shows its sale price over the price it came down from.
import { computed } from 'vue';
import { Check } from 'lucide-vue-next';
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
            'group relative flex min-h-[112px] w-full flex-col justify-between gap-3 rounded-xl border bg-card p-4 text-left transition-all duration-150',
            props.selected
                ? 'border-primary bg-primary/[0.06] ring-1 ring-primary/30 shadow-sm'
                : 'border-border/80 hover:border-primary/40 hover:bg-card/90',
        )"
        @click="emit('select', props.item)"
    >
        <span class="flex w-full min-w-0 items-start justify-between gap-2.5">
            <span class="min-w-0 flex-1 space-y-1">
                <span class="flex flex-wrap items-center gap-2">
                    <span data-testid="store-item-name" :class="cn('text-[15px] font-semibold leading-snug tracking-tight', props.selected ? 'text-foreground' : 'text-foreground/95')">{{ words }}</span>
                    <span v-if="saleBadge" data-testid="store-item-sale" class="shrink-0 whitespace-nowrap rounded-full bg-primary/15 px-2 py-0.5 text-[10px] font-semibold text-primary">{{ saleBadge }}</span>
                </span>
                <HoverTooltip :content="features ? `含 ${features}` : ''">
                    <span data-testid="store-item-features" class="block min-w-0 truncate text-xs text-muted-foreground">{{ features ? `含 ${features}` : '' }}</span>
                </HoverTooltip>
            </span>
            <span
                aria-hidden="true"
                :class="cn(
                    'mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full border transition-colors',
                    props.selected
                        ? 'border-primary bg-primary text-primary-foreground'
                        : 'border-border bg-background/60 group-hover:border-primary/50',
                )"
            >
                <Check v-if="props.selected" class="h-2.5 w-2.5 stroke-[3]" />
            </span>
        </span>
        <span class="flex w-full items-baseline justify-between gap-2 border-t border-border/40 pt-2.5">
            <span class="flex shrink-0 items-baseline gap-2">
                <span data-testid="store-item-price" :class="cn('font-mono text-lg font-bold tracking-tight tabular-nums', props.selected ? 'text-primary' : 'text-foreground')">{{ formatYuan(props.item.amount_minor) }}</span>
                <span v-if="props.item.list_minor" data-testid="store-item-list-price" class="font-mono text-xs tabular-nums text-muted-foreground/75 line-through">{{ formatYuan(props.item.list_minor) }}</span>
            </span>
            <span :class="cn('text-[11px] font-medium transition-colors', props.selected ? 'text-primary' : 'text-muted-foreground/60 group-hover:text-muted-foreground')">
                {{ props.selected ? '已选' : '选择' }}
            </span>
        </span>
    </button>
</template>
