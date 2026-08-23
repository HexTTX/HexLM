/******************************************************************************
 *  File: frontend/src/components/ListLoadingState.vue
 *  Description: Vue component ListLoadingState for ListLoadingState, with script setup and template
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
import { Loader2 } from 'lucide-vue-next';

withDefaults(defineProps<{
    message?: string;
}>(), {
    message: '',
});
</script>

<template>
    <div class="flex min-w-0 flex-col items-center justify-center py-12 text-muted-foreground">
        <Loader2 class="w-8 h-8 animate-spin text-primary" />
        <p v-if="message" class="mx-auto mt-3 max-w-full break-words text-sm">{{ message }}</p>
    </div>
</template>
