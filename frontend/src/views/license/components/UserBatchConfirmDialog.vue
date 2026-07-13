<script setup lang="ts">
import type { Component } from 'vue';
import { AlertTriangle, Loader2 } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';

interface ConfirmAction {
    type: 'delete' | 'hide' | 'unhide' | 'active' | 'expired' | 'banned' | 'frozen' | 'unfreeze';
    label: string;
    description: string;
    color: string;
    icon: Component;
}

defineProps<{
    open: boolean;
    action: ConfirmAction | null;
    selectedCount: number;
    isProcessing: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    confirm: [];
}>();
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center" :class="action?.color">
                    <AlertTriangle class="w-5 h-5 mr-2" />
                    确认{{ action?.label }}
                </DialogTitle>
                <DialogDescription>
                    确定要对 {{ selectedCount }} 个用户执行{{ action?.label }}操作
                </DialogDescription>
            </DialogHeader>
            <div class="flex flex-col gap-3 text-sm text-muted-foreground sm:flex-row sm:items-center sm:gap-4">
                <div data-testid="user-batch-confirm-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-1 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">操作说明</p>
                    <p class="text-xs text-muted-foreground/70">
                        {{ action?.description }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        操作说明
                    </span>
                </div>
                <div data-testid="user-batch-confirm-actions" class="flex items-center justify-end gap-2 sm:ml-auto sm:shrink-0">
                    <Button variant="outline" @click="emit('update:open', false)">取消</Button>
                    <Button
                        :variant="action?.type === 'delete' ? 'destructive' : 'default'"
                        @click="emit('confirm')"
                        :disabled="isProcessing"
                    >
                        <Loader2 v-if="isProcessing" class="w-4 h-4 mr-2 animate-spin" />
                        确认{{ action?.label }}
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
