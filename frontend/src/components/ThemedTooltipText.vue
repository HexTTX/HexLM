/******************************************************************************
 *  File: frontend/src/components/ThemedTooltipText.vue
 *  Description: Vue component ThemedTooltipText for ThemedTooltipText, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { computed, useAttrs } from 'vue';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { cn } from '@/lib/utils';

defineOptions({
    inheritAttrs: false,
});

const props = withDefaults(defineProps<{
    text?: string | number | null;
    tooltip?: string | number | null;
    emptyText?: string;
    textClass?: string;
    contentClass?: string;
    side?: 'top' | 'right' | 'bottom' | 'left';
    tooltipTestId?: string;
}>(), {
    text: '',
    tooltip: null,
    emptyText: '-',
    textClass: '',
    contentClass: '',
    side: 'top',
    tooltipTestId: 'themed-tooltip-text',
});

const attrs = useAttrs();
const displayText = computed(() => {
    const value = props.text === null || props.text === undefined ? '' : String(props.text);
    return value.trim() || props.emptyText;
});
const tooltipText = computed(() => {
    const value = props.tooltip === null || props.tooltip === undefined ? displayText.value : String(props.tooltip);
    return value.trim() || props.emptyText;
});
</script>

<template>
    <span :data-testid="tooltipTestId" class="contents">
        <TooltipProvider>
            <Tooltip>
                <TooltipTrigger as-child>
                    <span
                        v-bind="attrs"
                        :class="cn('inline-block max-w-full', textClass)"
                    >
                        {{ displayText }}
                    </span>
                </TooltipTrigger>
                <TooltipContent :side="side" :class="cn('max-w-sm break-words', contentClass)">
                    {{ tooltipText }}
                </TooltipContent>
            </Tooltip>
        </TooltipProvider>
    </span>
</template>
