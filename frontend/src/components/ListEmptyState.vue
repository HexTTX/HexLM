/******************************************************************************
 *  File: frontend/src/components/ListEmptyState.vue
 *  Description: Vue component ListEmptyState for ListEmptyState, with script setup and template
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

withDefaults(defineProps<{
    icon: Component;
    message: string;
    // Optional second line that says why the list is empty.
    description?: string;
    compact?: boolean;
}>(), {
    description: '',
    compact: false,
});
</script>

<template>
    <div class="min-w-0 text-center text-muted-foreground" :class="compact ? 'py-12' : 'py-16'">
        <component :is="icon" class="w-12 h-12 mx-auto mb-4 text-muted-foreground/30" />
        <p class="mx-auto max-w-full break-words text-sm">
            {{ message }}
        </p>
        <p v-if="description" data-testid="list-empty-description" class="mx-auto mt-1 max-w-full break-words text-xs text-muted-foreground/80">
            {{ description }}
        </p>
        <div v-if="$slots.default" class="mt-4">
            <slot />
        </div>
    </div>
</template>
