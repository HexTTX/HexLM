/******************************************************************************
 *  File: frontend/src/components/ModuleDisabledState.vue
 *  Description: Vue component ModuleDisabledState for ModuleDisabledState, with script setup and template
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
import { AlertTriangle, Loader2, Settings } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';

defineProps<{
    loading: boolean;
    disabled: boolean;
    title: string;
    description: string;
}>();

const emit = defineEmits<{
    configure: [];
}>();
</script>

<template>
    <div v-if="loading" class="flex-1 flex items-center justify-center">
        <Loader2 class="h-8 w-8 animate-spin text-muted-foreground" />
    </div>

    <div v-else-if="disabled" class="flex-1 flex items-center justify-center p-8">
        <div class="text-center max-w-md">
            <div class="w-20 h-20 mx-auto mb-6 rounded-full bg-amber-500/10 flex items-center justify-center">
                <AlertTriangle class="w-10 h-10 text-amber-500" />
            </div>
            <h2 class="text-xl font-bold mb-2">{{ title }}</h2>
            <p class="text-muted-foreground mb-6 leading-relaxed">
                {{ description }}
            </p>
            <Button class="h-10 px-6" @click="emit('configure')">
                <Settings class="w-4 h-4 mr-2" /> 前往配置
            </Button>
        </div>
    </div>
</template>
