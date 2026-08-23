/******************************************************************************
 *  File: frontend/src/components/ListSearchToolbar.vue
 *  Description: Vue component ListSearchToolbar for ListSearchToolbar, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { Search } from 'lucide-vue-next';
import { Input } from '@/components/ui/input';

const props = withDefaults(defineProps<{
    modelValue: string;
    searchId: string;
    searchLabel: string;
    searchPlaceholder: string;
    mobileSearchPlaceholder?: string;
    disabled?: boolean;
    filterVariant?: 'segmented' | 'chips' | 'tabs';
    mobileInlineControls?: boolean;
}>(), {
    disabled: false,
    filterVariant: 'segmented',
    mobileInlineControls: false,
});

const emit = defineEmits<{
    'update:modelValue': [value: string];
}>();

const isMobileViewport = ref(false);
let mobileMediaQuery: MediaQueryList | null = null;

const updateMobileViewport = () => {
    isMobileViewport.value = Boolean(mobileMediaQuery?.matches);
};

onMounted(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return;
    mobileMediaQuery = window.matchMedia('(max-width: 639px)');
    updateMobileViewport();
    mobileMediaQuery.addEventListener?.('change', updateMobileViewport);
});

onUnmounted(() => {
    mobileMediaQuery?.removeEventListener?.('change', updateMobileViewport);
});

const searchValue = computed({
    get: () => props.modelValue,
    set: (value: string) => emit('update:modelValue', value),
});

const searchPlaceholderText = computed(() => (
    isMobileViewport.value && props.mobileSearchPlaceholder
        ? props.mobileSearchPlaceholder
        : props.searchPlaceholder
));

const searchFieldClasses = computed(() => [
    'relative min-w-0 sm:min-w-[220px] sm:flex-1',
    props.mobileInlineControls ? 'flex-1' : 'w-full flex-none',
]);

const filterClasses = computed(() => {
    if (props.filterVariant === 'tabs') {
        return [
            'flex items-center gap-2',
            props.mobileInlineControls
                ? 'w-auto shrink-0 sm:w-auto sm:overflow-visible'
                : 'w-full sm:w-auto',
        ];
    }

    if (props.filterVariant === 'chips') {
        return [
            'flex items-center',
            props.mobileInlineControls
                ? 'w-auto shrink-0 gap-2 sm:w-auto sm:gap-2 sm:rounded-lg sm:border sm:p-1 sm:overflow-visible [&::-webkit-scrollbar]:hidden'
                : '-mx-1 w-full gap-1.5 overflow-x-auto px-1 py-0.5 [scrollbar-width:none] sm:mx-0 sm:w-auto sm:overflow-visible sm:px-0 [&::-webkit-scrollbar]:hidden',
        ];
    }

    if (props.mobileInlineControls) {
        return [
            'flex w-auto shrink-0 items-center gap-2 sm:w-auto sm:rounded-lg sm:border sm:p-1',
        ];
    }

    return [
        'flex w-full flex-wrap items-center gap-2 border rounded-lg p-1 sm:w-auto',
    ];
});
</script>

<template>
    <div class="flex flex-wrap items-stretch gap-2 sm:items-center" :class="{ 'opacity-50 pointer-events-none': disabled }">
        <div data-testid="list-search-field" :class="searchFieldClasses">
            <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
            <Input
                :id="searchId"
                v-model="searchValue"
                :aria-label="searchLabel"
                :placeholder="searchPlaceholderText"
                class="app-control-panel h-9 pl-9"
                :disabled="disabled"
            />
        </div>
        <div
            v-if="$slots.filters"
            data-testid="list-search-filters"
            :class="filterClasses"
        >
            <slot name="filters" />
        </div>
        <slot name="actions" />
    </div>
</template>
