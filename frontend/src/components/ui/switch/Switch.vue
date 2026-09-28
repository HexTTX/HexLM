/******************************************************************************
 *  File: frontend/src/components/ui/switch/Switch.vue
 *  Description: Vue component Switch for Switch, with script setup and template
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
import type { SwitchRootEmits, SwitchRootProps } from "reka-ui"
import type { HTMLAttributes } from "vue"
import { computed } from "vue"
import {
  SwitchRoot,
  SwitchThumb,
} from "reka-ui"
import { cn } from "@/lib/utils"

const props = defineProps<SwitchRootProps & { class?: HTMLAttributes["class"] }>()

const emits = defineEmits<SwitchRootEmits>()

const switchClass = computed(() =>
  cn(
    'peer inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border-2 border-transparent shadow-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:cursor-not-allowed disabled:opacity-50 data-[state=checked]:bg-primary data-[state=unchecked]:bg-input',
    props.class,
  )
)

// 使用 computed getter/setter 确保响应式正确工作
const checkedModel = computed({
  get: () => props.modelValue ?? false,
  set: (val) => emits('update:modelValue', val)
})
</script>

<template>
  <SwitchRoot
    v-model="checkedModel"
    :id="props.id"
    :disabled="props.disabled"
    :required="props.required"
    :name="props.name"
    :value="props.value"
    :class="switchClass"
  >
    <SwitchThumb
      :class="cn('pointer-events-none block h-4 w-4 rounded-full border border-border bg-background shadow-lg ring-0 transition-transform data-[state=checked]:translate-x-4 data-[state=unchecked]:translate-x-0')"
    >
      <slot name="thumb" />
    </SwitchThumb>
  </SwitchRoot>
</template>
