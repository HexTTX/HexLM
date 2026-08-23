/******************************************************************************
 *  File: frontend/src/components/HexLMBrandMark.vue
 *  Description: Vue component HexLMBrandMark for HexLMBrandMark, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-10
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { HEXLM_BRAND_MARK_PATHS } from '@/lib/theme-brand-mark'

interface Props {
  viewBox?: string
}

const props = withDefaults(defineProps<Props>(), {
  viewBox: '0 0 200 200',
})
</script>

<template>
  <svg
    :viewBox="props.viewBox"
    xmlns="http://www.w3.org/2000/svg"
    aria-hidden="true"
    focusable="false"
  >
    <path fill="var(--hexlm-brand-accent, hsl(160 84% 33%))" :d="HEXLM_BRAND_MARK_PATHS.accent" />
    <path fill="var(--hexlm-brand-outline, currentColor)" :d="HEXLM_BRAND_MARK_PATHS.outline" />
  </svg>
</template>
