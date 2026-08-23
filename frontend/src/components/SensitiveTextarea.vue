/******************************************************************************
 *  File: frontend/src/components/SensitiveTextarea.vue
 *  Description: Vue component SensitiveTextarea for SensitiveTextarea, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-26
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { useAttrs } from 'vue'

defineOptions({
  inheritAttrs: false,
})

const props = withDefaults(defineProps<{
  modelValue: string
  visible: boolean
  id?: string
  class?: HTMLAttributes['class']
  mask?: string
}>(), {
  mask: '••••••••',
})

const emit = defineEmits<{
  (event: 'update:modelValue', value: string): void
}>()

const attrs = useAttrs()

function updateValue(event: Event) {
  emit('update:modelValue', (event.target as HTMLTextAreaElement).value)
}
</script>

<template>
  <textarea
    v-if="visible"
    v-bind="attrs"
    :id="props.id"
    :value="modelValue"
    :class="props.class"
    @input="updateValue"
  />
  <textarea
    v-else
    v-bind="attrs"
    :id="props.id"
    :value="modelValue ? mask : ''"
    :class="props.class"
    readonly
    data-sensitive-masked="true"
  />
</template>
