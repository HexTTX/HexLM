<script setup lang="ts">
import type { PrimitiveProps } from "reka-ui"
import type { HTMLAttributes } from "vue"
import type { ButtonVariants } from "."
import { computed } from "vue"
import { Primitive } from "reka-ui"
import { cn } from "@/lib/utils"
import { buttonVariants } from "."

interface Props extends PrimitiveProps {
  variant?: ButtonVariants["variant"]
  size?: ButtonVariants["size"]
  class?: HTMLAttributes["class"]
  type?: "button" | "submit" | "reset"
  disabled?: boolean
  tooltip?: string
  title?: string
  ariaLabel?: string
}

const props = withDefaults(defineProps<Props>(), {
  as: "button",
  type: "button",
})

const buttonClass = computed(() =>
  cn(buttonVariants({ variant: props.variant, size: props.size }), props.class)
)
</script>

<template>
  <Primitive
    :as="as"
    :as-child="asChild"
    :class="buttonClass"
    :type="type"
    :disabled="disabled"
    :title="tooltip || title"
    :aria-label="ariaLabel || tooltip || title"
  >
    <slot />
  </Primitive>
</template>
