/******************************************************************************
 *  File: frontend/src/components/ui/dropdown-menu/TooltipDropdownMenuTriggerButton.vue
 *  Description: Vue component TooltipDropdownMenuTriggerButton for TooltipDropdownMenuTriggerButton, with script setup and template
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
import type { CSSProperties, HTMLAttributes } from 'vue';
import { ref } from 'vue';
import type { ButtonVariants } from '@/components/ui/button';
import Button from '@/components/ui/button/Button.vue';
import DropdownMenuTrigger from './DropdownMenuTrigger.vue';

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

const triggerRef = ref<HTMLElement | null>(null);
const tooltipOpen = ref(false);
const tooltipStyle = ref<CSSProperties>({});

function updateTooltipPosition() {
  const trigger = triggerRef.value;
  if (!trigger) return;

  const rect = trigger.getBoundingClientRect();
  const offset = 6;

  if (props.side === 'top') {
    tooltipStyle.value = {
      left: `${rect.left + rect.width / 2}px`,
      top: `${rect.top - offset}px`,
      transform: 'translate(-50%, -100%)',
    };
    return;
  }

  if (props.side === 'left') {
    tooltipStyle.value = {
      left: `${rect.left - offset}px`,
      top: `${rect.top + rect.height / 2}px`,
      transform: 'translate(-100%, -50%)',
    };
    return;
  }

  if (props.side === 'right') {
    tooltipStyle.value = {
      left: `${rect.right + offset}px`,
      top: `${rect.top + rect.height / 2}px`,
      transform: 'translateY(-50%)',
    };
    return;
  }

  tooltipStyle.value = {
    left: `${rect.left + rect.width / 2}px`,
    top: `${rect.bottom + offset}px`,
    transform: 'translateX(-50%)',
  };
}

function showTooltip(event?: PointerEvent | FocusEvent) {
  if (event instanceof PointerEvent && event.pointerType === 'touch') return;
  updateTooltipPosition();
  tooltipOpen.value = true;
}

function hideTooltip() {
  tooltipOpen.value = false;
}

defineOptions({ inheritAttrs: false });
</script>

<template>
  <span
    ref="triggerRef"
    class="inline-flex"
    @pointerenter="showTooltip"
    @pointerleave="hideTooltip"
    @focusin="showTooltip"
    @focusout="hideTooltip"
  >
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
  </span>
  <Teleport to="body">
    <span
      v-if="tooltipOpen"
      class="pointer-events-none fixed z-floating whitespace-nowrap rounded-md bg-primary px-3 py-1.5 text-xs text-primary-foreground shadow-sm"
      :style="tooltipStyle"
    >
      {{ label }}
    </span>
  </Teleport>
</template>
