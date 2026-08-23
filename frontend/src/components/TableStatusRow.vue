/******************************************************************************
 *  File: frontend/src/components/TableStatusRow.vue
 *  Description: Vue component TableStatusRow for TableStatusRow, with script setup and template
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
import type { Component } from 'vue';
import { Loader2 } from 'lucide-vue-next';

defineProps<{
    colSpan: number;
    loading?: boolean;
    icon?: Component;
    title?: string;
    message?: string;
    padded?: boolean;
}>();
</script>

<template>
    <tr>
        <td :colspan="colSpan" class="text-center" :class="padded ? 'p-16' : 'p-8'">
            <template v-if="loading">
                <Loader2 class="w-6 h-6 animate-spin mx-auto text-primary" />
                <p class="text-sm text-muted-foreground mt-2">加载中...</p>
            </template>
            <template v-else>
                <component v-if="icon" :is="icon" class="w-16 h-16 text-muted-foreground/30 mx-auto mb-4" />
                <h3 v-if="title" class="text-lg font-semibold mb-2">{{ title }}</h3>
                <p v-if="message" class="text-muted-foreground" :class="$slots.default ? 'mb-6' : ''">{{ message }}</p>
                <slot />
            </template>
        </td>
    </tr>
</template>
