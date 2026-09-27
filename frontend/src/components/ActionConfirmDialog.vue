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
    // Renders the shared "操作说明" panel used by ConfirmDeleteDialog / BatchConfirmDialog.
    notice?: string;
    // A shorter wording of the notice for phones, where the full one would wrap onto extra lines.
    noticeShort?: string;
    noticeLabel?: string;
    dataTestId?: string;
    // Keeps the confirm button disabled until the caller's own check passes (e.g. type-to-confirm).
    confirmDisabled?: boolean;
}>(), {
    cancelText: '取消',
    confirmVariant: 'default',
    isProcessing: false,
    contentClass: 'max-w-[520px] sm:p-6',
    noticeLabel: '操作说明',
    dataTestId: 'action-confirm',
});

const emit = defineEmits<{
    'update:open': [value: boolean];
    confirm: [];
}>();
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent :data-testid="`${dataTestId}-dialog`" :class="contentClass">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle :data-testid="`${dataTestId}-title`" class="flex items-center gap-2" :class="iconClass">
                    <component :is="icon" v-if="icon" class="w-5 h-5" />
                    {{ title }}
                </DialogTitle>
                <!-- Optional #aside sits at the right end of the description row (stacked under it on phones). -->
                <div v-if="!hideDescription && $slots.aside" :data-testid="`${dataTestId}-description-row`" class="flex flex-col items-center gap-1 sm:flex-row sm:items-baseline sm:justify-between sm:gap-3">
                    <DialogDescription>
                        {{ description }}
                    </DialogDescription>
                    <span :data-testid="`${dataTestId}-aside`" class="shrink-0 text-xs text-muted-foreground">
                        <slot name="aside" />
                    </span>
                </div>
                <DialogDescription v-else-if="!hideDescription">
                    {{ description }}
                </DialogDescription>
                <DialogDescription v-else class="sr-only">
                    {{ description }}
                </DialogDescription>
            </DialogHeader>
            <!-- Optional #body holds extra inputs (e.g. type-to-confirm) above the notice and action row. -->
            <div v-if="$slots.body" :data-testid="`${dataTestId}-body`">
                <slot name="body" />
            </div>
            <div class="flex flex-col gap-3 text-sm text-muted-foreground sm:flex-row sm:items-center sm:gap-6 sm:space-y-0">
                <div v-if="notice" :data-testid="`${dataTestId}-panel`" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9 sm:space-y-1 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">{{ noticeLabel }}</p>
                    <p v-if="noticeShort" class="text-xs text-muted-foreground/70">
                        <span :data-testid="`${dataTestId}-notice-short`" class="sm:hidden">{{ noticeShort }}</span>
                        <span class="hidden sm:inline">{{ notice }}</span>
                    </p>
                    <p v-else class="text-xs text-muted-foreground/70">{{ notice }}</p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        {{ noticeLabel }}
                    </span>
                </div>
                <slot />
                <div :data-testid="`${dataTestId}-actions`" class="flex items-center justify-end gap-2 sm:ml-auto sm:shrink-0">
                    <Button variant="outline" :disabled="isProcessing" @click="emit('update:open', false)">
                        {{ cancelText }}
                    </Button>
                    <Button
                        :variant="confirmVariant"
                        :disabled="isProcessing || confirmDisabled"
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
