/******************************************************************************
 *  File: frontend/src/components/ui/button/StableTooltipButton.vue
 *  Description: Vue component StableTooltipButton for StableTooltipButton, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-07
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import type { HTMLAttributes } from 'vue';
import { computed } from 'vue';
import type { ButtonVariants } from '.';
import { cn } from '@/lib/utils';
import Button from './Button.vue';

type ButtonType = 'button' | 'submit' | 'reset';

interface Props {
  label: string;
  variant?: ButtonVariants['variant'];
  size?: ButtonVariants['size'];
  class?: HTMLAttributes['class'];
  type?: ButtonType;
  disabled?: boolean;
  side?: 'top' | 'bottom';
}

const props = withDefaults(defineProps<Props>(), {
  variant: 'ghost',
  size: 'icon',
  type: 'button',
  side: 'bottom',
});

const tooltipClass = computed(() =>
  cn(
    'pointer-events-none absolute left-1/2 z-floating -translate-x-1/2 whitespace-nowrap rounded-md bg-primary px-3 py-1.5 text-xs text-primary-foreground opacity-0 shadow-sm transition duration-150 group-hover/tooltip:opacity-100 group-focus-within/tooltip:opacity-100',
    props.side === 'top'
      ? 'bottom-full mb-1.5 translate-y-1 group-hover/tooltip:translate-y-0 group-focus-within/tooltip:translate-y-0'
      : 'top-full mt-1.5 -translate-y-1 group-hover/tooltip:translate-y-0 group-focus-within/tooltip:translate-y-0',
  )
);
</script>

<template>
  <span class="group/tooltip relative inline-flex">
    <Button
      v-bind="$attrs"
      :variant="variant"
      :size="size"
      :class="props.class"
      :type="type"
      :disabled="disabled"
      :aria-label="label"
    >
      <slot />
    </Button>
    <span :class="tooltipClass">
      {{ label }}
    </span>
  </span>
</template>
