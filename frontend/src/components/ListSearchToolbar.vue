<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { Search } from 'lucide-vue-next';
import { Input } from '@/components/ui/input';

interface DesktopGridPlacement {
    search: string;
    filters?: string;
    actions?: string;
}

const props = withDefaults(defineProps<{
    modelValue: string;
    searchId: string;
    searchLabel: string;
    searchPlaceholder: string;
    mobileSearchPlaceholder?: string;
    disabled?: boolean;
    filterVariant?: 'segmented' | 'chips';
    mobileInlineControls?: boolean;
    desktopGrid?: DesktopGridPlacement;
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

const toolbarClasses = computed(() => [
    'flex flex-wrap items-stretch gap-2 sm:items-center',
    props.desktopGrid && 'sm:col-span-full sm:grid sm:grid-cols-subgrid',
]);

const searchFieldClasses = computed(() => [
    'relative min-w-0 sm:min-w-[220px] sm:flex-1',
    props.mobileInlineControls ? 'flex-1' : 'w-full flex-none',
]);

const filterClasses = computed(() => {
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
    <div :class="[toolbarClasses, { 'opacity-50 pointer-events-none': disabled }]">
        <div data-testid="list-search-field" :class="searchFieldClasses" :style="desktopGrid ? { gridColumn: desktopGrid.search } : undefined">
            <Search class="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted-foreground" />
            <Input
                :id="searchId"
                v-model="searchValue"
                :aria-label="searchLabel"
                :placeholder="searchPlaceholderText"
                class="h-9 pl-9"
                :disabled="disabled"
            />
        </div>
        <div
            v-if="$slots.filters"
            data-testid="list-search-filters"
            :class="filterClasses"
            :style="desktopGrid?.filters ? { gridColumn: desktopGrid.filters } : undefined"
        >
            <slot name="filters" />
        </div>
        <div
            v-if="desktopGrid && $slots.actions"
            data-testid="list-search-actions"
            class="min-w-0 sm:flex sm:justify-end"
            :style="desktopGrid.actions ? { gridColumn: desktopGrid.actions } : undefined"
        >
            <slot name="actions" />
        </div>
        <slot v-else name="actions" />
    </div>
</template>
