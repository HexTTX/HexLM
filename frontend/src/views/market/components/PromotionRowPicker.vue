<script setup lang="ts">
// PromotionRowPicker: which price rows a coupon or a sale takes: all of them, or the rows ticked
// from those the line sells in the store or the app. An empty pick stands for all rows, so the form
// also holds the scope, to tell all rows from some rows with none ticked yet.
import { computed } from 'vue';
import SegmentedSlider, { type SegmentedSliderOption } from '@/components/SegmentedSlider.vue';
import { cn } from '@/lib/utils';
import { formatFen } from '@/types/pricing';

export interface PromotionRowOption {
    price_id: string;
    words: string;
    amount_minor: number;
}

export type PromotionRowScope = 'all' | 'some';

const props = defineProps<{
    modelValue: string[];
    scope: PromotionRowScope;
    rows: PromotionRowOption[];
    testId: string;
}>();

const emit = defineEmits<{
    'update:modelValue': [value: string[]];
    'update:scope': [value: PromotionRowScope];
}>();

const SCOPES: SegmentedSliderOption<PromotionRowScope>[] = [
    { value: 'all', label: '全部价目' },
    { value: 'some', label: '挑几行' },
];

const picked = computed(() => new Set(props.modelValue));

function pickScope(value: PromotionRowScope) {
    emit('update:scope', value);
    if (value === 'all') emit('update:modelValue', []);
}

function toggle(priceID: string, checked: boolean) {
    const next = new Set(picked.value);
    if (checked) next.add(priceID);
    else next.delete(priceID);
    emit('update:modelValue', props.rows.map(row => row.price_id).filter(id => next.has(id)));
}
</script>

<template>
    <div class="space-y-1.5">
        <span :id="`${testId}-label`" class="block text-xs font-medium text-muted-foreground">认哪些</span>
        <SegmentedSlider
            :model-value="scope"
            :options="SCOPES"
            :aria-labelledby="`${testId}-label`"
            :data-test-id="testId"
            class="sm:h-8"
            @update:model-value="pickScope"
        />
        <div v-if="scope === 'some'" :data-testid="`${testId}-rows`" class="max-h-40 space-y-1 overflow-y-auto">
            <p v-if="rows.length === 0" class="py-2 text-[11px] text-muted-foreground">这条线还没有在网店或端内卖的价目</p>
            <label
                v-for="row in rows"
                :key="row.price_id"
                :data-testid="`${testId}-row`"
                :class="cn(
                    'flex h-9 cursor-pointer items-center gap-2.5 rounded-md border px-3 text-xs sm:h-8',
                    picked.has(row.price_id) ? 'border-primary/40 bg-primary/5' : 'border-border/70 hover:border-primary/30',
                )"
            >
                <input
                    type="checkbox"
                    class="h-3.5 w-3.5 shrink-0 accent-primary"
                    :checked="picked.has(row.price_id)"
                    @change="toggle(row.price_id, ($event.target as HTMLInputElement).checked)"
                >
                <span class="min-w-0 truncate text-foreground">{{ row.words }}</span>
                <span class="ml-auto shrink-0 font-mono tabular-nums text-muted-foreground">{{ formatFen(row.amount_minor) }}</span>
            </label>
        </div>
    </div>
</template>
