<script setup lang="ts">
import type { HTMLAttributes } from "vue"
import { computed } from "vue"
import { cn } from "@/lib/utils"

const props = defineProps<{
  class?: HTMLAttributes["class"]
}>()

const cardClass = computed(() =>
  cn('rounded-xl border bg-card text-card-foreground shadow', props.class)
)
</script>

<template>
  <div :class="cardClass">
    <slot />
  </div>
</template>
