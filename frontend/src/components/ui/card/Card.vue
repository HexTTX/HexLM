/******************************************************************************
 *  File: frontend/src/components/ui/card/Card.vue
 *  Description: Vue component Card for Card, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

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
