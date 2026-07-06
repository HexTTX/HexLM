<script setup lang="ts">
import type { HTMLAttributes } from 'vue';
import type { ButtonVariants } from '@/components/ui/button';
import Button from '@/components/ui/button/Button.vue';
import DropdownMenuTrigger from './DropdownMenuTrigger.vue';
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
        <DropdownMenuTrigger as-child>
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
        </DropdownMenuTrigger>
      </TooltipTrigger>
      <TooltipContent :side="side" class="text-xs">
        {{ label }}
      </TooltipContent>
    </Tooltip>
  </TooltipProvider>
</template>
