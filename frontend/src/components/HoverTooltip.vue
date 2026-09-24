<script setup lang="ts">
// HoverTooltip: themed hover text for the single element passed in the default slot,
// used in place of the native `title` attribute.
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { cn } from '@/lib/utils';

const props = withDefaults(defineProps<{
    content?: string | number | null;
    side?: 'top' | 'right' | 'bottom' | 'left';
    // Keeps the trigger rendered but never opens the tooltip, e.g. while there is nothing to explain.
    disabled?: boolean;
    contentClass?: string;
}>(), {
    content: '',
    side: 'top',
    disabled: false,
    contentClass: '',
});
</script>

<template>
    <TooltipProvider>
        <Tooltip :disabled="props.disabled || !String(props.content ?? '').trim()">
            <TooltipTrigger as-child>
                <slot />
            </TooltipTrigger>
            <TooltipContent :side="props.side" :class="cn('max-w-sm break-words', props.contentClass)">
                {{ props.content }}
            </TooltipContent>
        </Tooltip>
    </TooltipProvider>
</template>
