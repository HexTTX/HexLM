<script setup lang="ts">
import { computed } from 'vue';
import { Search } from 'lucide-vue-next';
import { Input } from '@/components/ui/input';

const props = withDefaults(defineProps<{
    modelValue: string;
    searchId: string;
    searchLabel: string;
    searchPlaceholder: string;
    disabled?: boolean;
}>(), {
    disabled: false,
});

const emit = defineEmits<{
    'update:modelValue': [value: string];
}>();

const searchValue = computed({
    get: () => props.modelValue,
    set: (value: string) => emit('update:modelValue', value),
});
</script>

<template>
    <div class="flex flex-wrap items-stretch gap-2 sm:items-center" :class="{ 'opacity-50 pointer-events-none': disabled }">
        <div data-testid="list-search-field" class="relative w-full min-w-0 flex-none sm:min-w-[220px] sm:flex-1">
            <Search class="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted-foreground" />
            <Input
                :id="searchId"
                v-model="searchValue"
                :aria-label="searchLabel"
                :placeholder="searchPlaceholder"
                class="h-9 pl-9"
                :disabled="disabled"
            />
        </div>
        <div v-if="$slots.filters" data-testid="list-search-filters" class="flex w-full flex-wrap items-center gap-2 border rounded-lg p-1 sm:w-auto">
            <slot name="filters" />
        </div>
        <slot name="actions" />
    </div>
</template>
