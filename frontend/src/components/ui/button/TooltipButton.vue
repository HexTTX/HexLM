/******************************************************************************
 *  File: frontend/src/components/ui/button/TooltipButton.vue
 *  Description: Vue component TooltipButton for TooltipButton, with script setup and template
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
import type { ButtonVariants } from '.';
import Button from './Button.vue';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';

type ButtonType = 'button' | 'submit' | 'reset';

interface Props {
  label: string;
  variant?: ButtonVariants['variant'];
  size?: ButtonVariants['size'];
  class?: HTMLAttributes['class'];
  type?: ButtonType;
  disabled?: boolean;
  side?: 'top' | 'right' | 'bottom' | 'left';
}

const props = withDefaults(defineProps<Props>(), {
  variant: 'ghost',
  size: 'icon',
  type: 'button',
  side: 'bottom',
});

defineOptions({ inheritAttrs: false });
</script>

<template>
  <TooltipProvider>
    <Tooltip>
      <TooltipTrigger as-child>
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
      </TooltipTrigger>
      <TooltipContent :side="side" class="text-xs">
        {{ label }}
      </TooltipContent>
    </Tooltip>
  </TooltipProvider>
</template>
