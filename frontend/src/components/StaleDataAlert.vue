/******************************************************************************
 *  File: frontend/src/components/StaleDataAlert.vue
 *  Description: Vue component StaleDataAlert for StaleDataAlert, with script setup and template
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
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { RefreshCw } from 'lucide-vue-next';

const props = withDefaults(defineProps<{
    title?: string;
    message?: string;
    items?: Array<{
        key?: string;
        title: string;
        message: string;
    }>;
    actionLabel?: string;
    disabled?: boolean;
    embedded?: boolean;
}>(), {
    disabled: false,
    embedded: false,
    actionLabel: '重试',
    items: () => [],
    message: '',
    title: '',
});

defineEmits<{
    retry: [];
}>();

const containerClass = computed(() =>
    props.embedded
        ? 'rounded-lg border border-amber-500/20 bg-amber-500/5'
        : 'shadow-none border-amber-500/20 bg-amber-500/5'
);

const contentClass = computed(() =>
    props.embedded
        ? 'p-3 flex items-center justify-between gap-3'
        : 'p-4 flex items-center justify-between gap-3'
);

const hasItems = computed(() => props.items.length > 0);
</script>

<template>
    <component :is="embedded ? 'div' : Card" :class="containerClass">
        <component :is="embedded ? 'div' : CardContent" :class="contentClass">
            <div class="min-w-0" :class="hasItems ? 'space-y-2' : ''">
                <template v-if="hasItems">
                    <div v-for="item in items" :key="item.key ?? item.title" class="space-y-1">
                        <p class="text-sm font-medium">{{ item.title }}</p>
                        <p class="text-xs text-muted-foreground">{{ item.message }}</p>
                    </div>
                </template>
                <template v-else>
                    <p class="text-sm font-medium">{{ title }}</p>
                    <p class="text-xs text-muted-foreground">{{ message }}</p>
                </template>
            </div>
            <Button variant="outline" size="sm" class="h-8 text-xs shrink-0" :disabled="disabled" @click="$emit('retry')">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" />
                {{ actionLabel }}
            </Button>
        </component>
    </component>
</template>
