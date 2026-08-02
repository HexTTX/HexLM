<script setup lang="ts">
import { computed, type HTMLAttributes } from 'vue';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { cn } from '@/lib/utils';

type FilterTabOption = {
    value: string;
    label: string;
};

const props = withDefaults(defineProps<{
    modelValue: string;
    options: readonly FilterTabOption[];
    ariaLabel: string;
    testId?: string;
    optionTestIdPrefix?: string;
    listClass?: HTMLAttributes['class'];
    triggerClass?: HTMLAttributes['class'];
    disabled?: boolean;
    class?: HTMLAttributes['class'];
}>(), {
    disabled: false,
});

const emit = defineEmits<{
    'update:modelValue': [value: string];
}>();

const model = computed({
    get: () => props.modelValue,
    set: (value: string) => emit('update:modelValue', value),
});

const handleTriggerClick = (event: MouseEvent, value: string) => {
    if (props.disabled || event.button !== 0 || event.ctrlKey) return;
    model.value = value;
};
</script>

<template>
    <Tabs v-model="model" :class="props.class">
        <TabsList
            :class="cn('hexlm-filter-tabs-list app-control-panel', props.listClass)"
            :aria-label="props.ariaLabel"
            :data-testid="props.testId"
        >
            <TabsTrigger
                v-for="option in props.options"
                :key="option.value"
                :value="option.value"
                :disabled="props.disabled"
                :class="cn('text-xs', props.triggerClass)"
                :data-testid="props.optionTestIdPrefix ? `${props.optionTestIdPrefix}-${option.value}` : undefined"
                @click="handleTriggerClick($event, option.value)"
            >
                {{ option.label }}
            </TabsTrigger>
        </TabsList>
    </Tabs>
</template>
