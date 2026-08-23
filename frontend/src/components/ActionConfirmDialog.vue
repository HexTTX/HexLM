/******************************************************************************
 *  File: frontend/src/components/ActionConfirmDialog.vue
 *  Description: Vue component ActionConfirmDialog for ActionConfirmDialog, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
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
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';

withDefaults(defineProps<{
    open: boolean;
    title: string;
    description?: string;
    confirmText: string;
    cancelText?: string;
    confirmVariant?: 'destructive' | 'default' | 'outline';
    isProcessing?: boolean;
    icon?: Component;
    iconClass?: string;
    hideDescription?: boolean;
    contentClass?: string;
}>(), {
    cancelText: '取消',
    confirmVariant: 'default',
    isProcessing: false,
    contentClass: 'max-w-[520px] sm:p-6',
});

const emit = defineEmits<{
    'update:open': [value: boolean];
    confirm: [];
}>();
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent :class="contentClass">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center gap-2" :class="iconClass">
                    <component :is="icon" v-if="icon" class="w-5 h-5" />
                    {{ title }}
                </DialogTitle>
                <DialogDescription v-if="!hideDescription">
                    {{ description }}
                </DialogDescription>
                <DialogDescription v-else class="sr-only">
                    {{ description }}
                </DialogDescription>
            </DialogHeader>
            <div class="flex flex-col gap-3 text-sm text-muted-foreground sm:flex-row sm:items-center sm:gap-6 sm:space-y-0">
                <slot />
                <div class="flex items-center justify-end gap-2 sm:ml-auto sm:shrink-0">
                    <Button variant="outline" :disabled="isProcessing" @click="emit('update:open', false)">
                        {{ cancelText }}
                    </Button>
                    <Button
                        :variant="confirmVariant"
                        :disabled="isProcessing"
                        @click="emit('confirm')"
                    >
                        <Loader2 v-if="isProcessing" class="w-4 h-4 mr-2 animate-spin" />
                        {{ confirmText }}
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
