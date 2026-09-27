/******************************************************************************
 *  File: frontend/src/components/BatchConfirmDialog.vue
 *  Description: Vue component BatchConfirmDialog for BatchConfirmDialog, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-23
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

interface ConfirmAction {
    type: string;
    label: string;
    description: string;
    color: string;
    icon: Component;
}

withDefaults(defineProps<{
    open: boolean;
    action: ConfirmAction | null;
    selectedCount: number;
    isProcessing: boolean;
    objectLabel?: string;
    contentClass?: string;
    dataTestId?: string;
    headerMetaLabel?: string;
    headerMetaValue?: string | number;
    headerMetaUnit?: string;
}>(), {
    objectLabel: '个用户',
    contentClass: 'max-w-[520px] sm:p-6',
    dataTestId: 'batch-confirm',
    headerMetaUnit: '',
});

const emit = defineEmits<{
    'update:open': [value: boolean];
    confirm: [];
}>();
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent :data-testid="`${dataTestId}-dialog`" :class="contentClass">
            <DialogHeader class="sm:border-b sm:pb-4" :class="headerMetaLabel && headerMetaValue !== undefined ? 'sm:flex-row sm:items-end sm:justify-between sm:gap-x-4' : ''">
                <div class="min-w-0">
                    <DialogTitle :data-testid="`${dataTestId}-title`" class="flex items-center" :class="action?.color">
                        <component :is="action?.icon" class="w-5 h-5 mr-2" />
                        确认{{ action?.label }}
                    </DialogTitle>
                    <DialogDescription>
                        确定要对 {{ selectedCount }} {{ objectLabel }}执行{{ action?.label }}操作
                    </DialogDescription>
                </div>
                <div
                    v-if="headerMetaLabel && headerMetaValue !== undefined"
                    :data-testid="`${dataTestId}-header-meta`"
                    class="shrink-0 self-end whitespace-nowrap text-sm sm:pb-0.5"
                >
                    <span class="text-xs text-muted-foreground">{{ headerMetaLabel }}</span>
                    <span class="ml-1 font-bold tabular-nums text-orange-600">
                        {{ headerMetaValue }}<span v-if="headerMetaUnit" class="ml-0.5">{{ headerMetaUnit }}</span>
                    </span>
                </div>
            </DialogHeader>
            <div class="flex flex-col gap-3 text-sm text-muted-foreground sm:flex-row sm:items-center sm:gap-4">
                <div :data-testid="`${dataTestId}-panel`" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-1 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">操作说明</p>
                    <p class="text-xs text-muted-foreground/70">
                        {{ action?.description }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        操作说明
                    </span>
                </div>
                <div :data-testid="`${dataTestId}-actions`" class="flex items-center justify-end gap-2 sm:ml-auto sm:shrink-0">
                    <Button variant="outline" :disabled="isProcessing" @click="emit('update:open', false)">取消</Button>
                    <Button
                        :variant="action?.type === 'delete' ? 'destructive' : 'default'"
                        :disabled="isProcessing"
                        @click="emit('confirm')"
                    >
                        <Loader2 v-if="isProcessing" class="w-4 h-4 mr-2 animate-spin" />
                        确认{{ action?.label }}
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
