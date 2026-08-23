/******************************************************************************
 *  File: frontend/src/components/ListErrorState.vue
 *  Description: Vue component ListErrorState for ListErrorState, with script setup and template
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
import { computed } from 'vue';
import type { Component } from 'vue';
import { AlertTriangle } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';

const props = withDefaults(defineProps<{
    title: string;
    message: string;
    actionLabel?: string;
    icon?: Component;
    embedded?: boolean;
}>(), {
    actionLabel: '重新加载',
    icon: () => AlertTriangle,
    embedded: false,
});

defineEmits<{
    retry: [];
}>();

const containerClass = computed(() =>
    props.embedded
        ? 'rounded-lg border border-amber-500/20 bg-amber-500/5'
        : 'shadow-none border-muted'
);

const contentClass = computed(() =>
    props.embedded
        ? 'p-6 text-center'
        : 'p-6 flex flex-col items-center text-center space-y-3'
);

const iconClass = computed(() =>
    props.embedded
        ? 'w-12 h-12 mx-auto mb-3 text-amber-500/70'
        : 'w-8 h-8 text-amber-500'
);
</script>

<template>
    <component :is="embedded ? 'div' : Card" :class="containerClass">
        <component :is="embedded ? 'div' : CardContent" :class="contentClass">
            <component :is="icon" :class="iconClass" />
            <div class="max-w-full min-w-0 space-y-1">
                <p class="font-medium" :class="embedded ? 'text-sm text-foreground' : ''">{{ title }}</p>
                <p
                    data-state-message
                    class="max-w-full break-words text-sm text-muted-foreground"
                    :class="embedded ? 'text-xs mt-1' : ''"
                >
                    {{ message }}
                </p>
            </div>
            <Button variant="outline" size="sm" :class="embedded ? 'mt-4 h-8 text-xs' : ''" @click="$emit('retry')">
                {{ actionLabel }}
            </Button>
        </component>
    </component>
</template>
