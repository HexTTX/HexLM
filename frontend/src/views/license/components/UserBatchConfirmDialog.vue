<script setup lang="ts">
import type { Component } from 'vue';
import { AlertTriangle, Loader2 } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';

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
        <DialogContent class="max-w-[520px]">
            <DialogHeader>
                <DialogTitle class="flex items-center" :class="action?.color">
                    <AlertTriangle class="w-5 h-5 mr-2" />
                    确认{{ action?.label }}
                </DialogTitle>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <p>
                        确定要对 <span class="font-bold text-foreground">{{ selectedCount }}</span> 个用户执行
                        <span class="font-bold" :class="action?.color">{{ action?.label }}</span> 操作吗？
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        操作对象
                    </span>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <p class="text-xs text-muted-foreground/70">
                        {{ action?.description }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        操作说明
                    </span>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" @click="emit('update:open', false)">取消</Button>
                <Button
                    :variant="action?.type === 'delete' ? 'destructive' : 'default'"
                    @click="emit('confirm')"
                    :disabled="isProcessing"
                >
                    <Loader2 v-if="isProcessing" class="w-4 h-4 mr-2 animate-spin" />
                    确认{{ action?.label }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
