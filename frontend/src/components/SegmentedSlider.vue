<script setup lang="ts" generic="T extends string">
// SegmentedSlider: single-choice tiles with a sliding selection pill (same motion as the page tabs).
import { computed, type Component } from 'vue';
import { cn } from '@/lib/utils';

export interface SegmentedSliderOption<V extends string> {
    value: V;
    label: string;
    icon?: Component;
    // A greyed-out option stays in place but cannot be chosen.
    disabled?: boolean;
}

const props = withDefaults(defineProps<{
    modelValue: T;
    options: SegmentedSliderOption<T>[];
    ariaLabelledby?: string;
    dataTestId?: string;
}>(), {
    ariaLabelledby: undefined,
    dataTestId: 'segmented-slider',
});

const emit = defineEmits<{
    'update:modelValue': [value: T];
}>();

const selectedIndex = computed(() => Math.max(0, props.options.findIndex(option => option.value === props.modelValue)));

// Options sit edge to edge inside the track's 0.25rem padding; the pill spans one option and moves one width per step.
const pillStyle = computed(() => {
    const count = Math.max(1, props.options.length);
    return {
        width: `calc((100% - 0.5rem) / ${count})`,
        transform: `translateX(${selectedIndex.value * 100}%)`,
    };
});

const select = (value: T) => {
    if (props.options.find(option => option.value === value)?.disabled) return;
    if (value !== props.modelValue) emit('update:modelValue', value);
};

// Arrow keys move the selection like a native radio group, stepping over greyed-out options.
const onKeydown = (event: KeyboardEvent) => {
    const step = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? 1 : event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 0;
    const count = props.options.length;
    if (!step || count === 0) return;
    event.preventDefault();
    for (let offset = 1; offset < count; offset++) {
        const next = props.options[(selectedIndex.value + step * offset + count * offset) % count];
        if (next && !next.disabled) {
            select(next.value);
            return;
        }
    }
};
</script>

<template>
    <div
        role="radiogroup"
        :aria-labelledby="props.ariaLabelledby"
        :data-testid="props.dataTestId"
        class="relative grid h-9 rounded-lg border border-border/60 bg-background/40 p-1"
        :style="{ gridTemplateColumns: `repeat(${props.options.length}, minmax(0, 1fr))` }"
        @keydown="onKeydown"
    >
        <span
            aria-hidden="true"
            :data-testid="`${props.dataTestId}-pill`"
            class="pointer-events-none absolute inset-y-1 left-1 z-0 rounded-md border border-primary bg-primary/10 transition-transform duration-[400ms] ease-[cubic-bezier(0.32,0.72,0,1)] motion-reduce:transition-none"
            :style="pillStyle"
        />
        <button
            v-for="(option, index) in props.options"
            :key="option.value"
            type="button"
            role="radio"
            :aria-checked="index === selectedIndex"
            :tabindex="index === selectedIndex ? 0 : -1"
            :disabled="option.disabled"
            :data-testid="`${props.dataTestId}-${option.value}`"
            :class="cn(
                'relative z-10 flex h-full w-full items-center justify-center gap-1.5 rounded-md px-2 text-xs font-bold transition-colors',
                index === selectedIndex ? 'text-primary' : option.disabled ? 'cursor-not-allowed text-muted-foreground opacity-50' : 'text-muted-foreground hover:text-foreground'
            )"
            @click="select(option.value)"
        >
            <component :is="option.icon" v-if="option.icon" class="w-3.5 h-3.5" /> {{ option.label }}
        </button>
    </div>
</template>
