/******************************************************************************
 *  File: frontend/src/views/license/components/UserHelpDialog.vue
 *  Description: Vue component UserHelpDialog for UserHelpDialog, with script setup and template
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
import { ChevronLeft, ChevronRight, HelpCircle } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';

const props = defineProps<{
    open: boolean;
    title: string;
    content: string[];
    paged: boolean;
    currentIndex: number;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    'update:currentIndex': [value: number];
}>();

const goPrevious = () => {
    if (props.currentIndex > 0) {
        emit('update:currentIndex', props.currentIndex - 1);
    }
};

const goNext = () => {
    if (props.currentIndex < props.content.length - 1) {
        emit('update:currentIndex', props.currentIndex + 1);
    }
};
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent class="max-w-[620px]">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ title }}
                    <span v-if="paged" class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ currentIndex + 1 }}/{{ content.length }})
                    </span>
                </DialogTitle>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <p class="min-h-[80px] whitespace-pre-line leading-relaxed">
                        {{ content[currentIndex] }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        功能说明
                    </span>
                </div>
                <div v-if="paged && content.length > 1" class="flex items-center justify-between border-t pt-4">
                    <Button v-if="currentIndex > 0" variant="ghost" size="sm" @click="goPrevious" class="h-8 text-xs">
                        <ChevronLeft class="w-4 h-4 mr-1" /> 上一条
                    </Button>
                    <div v-else></div>
                    <Button v-if="currentIndex < content.length - 1" variant="ghost" size="sm" @click="goNext" class="h-8 text-xs">
                        下一条 <ChevronRight class="w-4 h-4 ml-1" />
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
