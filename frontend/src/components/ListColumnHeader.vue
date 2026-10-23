<script setup lang="ts">
// ListColumnHeader: the column titles above a row list, on the rows' own grid template so every title
// sits over its column. Shown from `showFrom` up; below it the rows are cards and need no titles.
import { cn } from '@/lib/utils';

export type ListColumnHeading = {
    label: string;
    align?: 'start' | 'center' | 'end';
};

const props = withDefaults(defineProps<{
    // The same grid-cols class the rows use, e.g. 'lg:grid-cols-[minmax(0,1fr)_96px]'.
    columns: string;
    headings: readonly (ListColumnHeading | string)[];
    showFrom?: 'sm' | 'md' | 'lg' | 'xl';
    dataTestId?: string;
}>(), {
    showFrom: 'lg',
});

const SHOW: Record<NonNullable<typeof props.showFrom>, string> = {
    sm: 'sm:grid',
    md: 'md:grid',
    lg: 'lg:grid',
    xl: 'xl:grid',
};

const ALIGN = { start: 'text-left', center: 'text-center', end: 'text-right' } as const;

const normalized = () => props.headings.map(heading => (typeof heading === 'string' ? { label: heading } : heading));
</script>

<template>
    <div
        :data-testid="props.dataTestId"
        aria-hidden="true"
        :class="cn('hidden border-b bg-muted/40 text-xs font-medium text-muted-foreground', SHOW[props.showFrom], props.columns)"
    >
        <div v-for="(heading, index) in normalized()" :key="index" :class="cn('truncate px-3 py-2', ALIGN[heading.align ?? 'start'])">
            {{ heading.label }}
        </div>
    </div>
</template>
