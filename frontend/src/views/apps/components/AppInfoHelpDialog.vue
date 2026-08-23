/******************************************************************************
 *  File: frontend/src/views/apps/components/AppInfoHelpDialog.vue
 *  Description: Vue component AppInfoHelpDialog for AppInfoHelpDialog, with script setup and template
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
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { ChevronLeft, ChevronRight, HelpCircle } from 'lucide-vue-next';

interface Props {
    open: boolean;
    title: string;
    content: string[];
    paged: boolean;
    currentIndex: number;
}

interface Emits {
    (e: 'update:open', value: boolean): void;
    (e: 'update:current-index', value: number): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();
</script>

<template>
    <Dialog :open="props.open" @update:open="emit('update:open', $event)">
        <DialogContent class="max-w-[620px]">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ props.title }}
                    <span v-if="props.paged" class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ props.currentIndex + 1 }}/{{ props.content.length }})
                    </span>
                </DialogTitle>
            </DialogHeader>

            <div v-if="!props.paged" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9 space-y-3 text-sm text-muted-foreground">
                <p v-for="(text, index) in props.content" :key="index" class="leading-relaxed">
                    {{ text }}
                </p>
                <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                    功能说明
                </span>
            </div>

            <div v-else class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9">
                    <p class="min-h-[120px] whitespace-pre-line leading-relaxed">
                        {{ props.content[props.currentIndex] }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        功能说明
                    </span>
                </div>
                <div class="flex items-center justify-between border-t pt-4">
                    <Button
                        v-if="props.currentIndex > 0"
                        variant="ghost"
                        size="sm"
                        @click="emit('update:current-index', props.currentIndex - 1)"
                        class="h-8 text-xs">
                        <ChevronLeft class="w-4 h-4 mr-1" /> 上一条
                    </Button>
                    <div v-else></div>
                    <Button
                        v-if="props.currentIndex < props.content.length - 1"
                        variant="ghost"
                        size="sm"
                        @click="emit('update:current-index', props.currentIndex + 1)"
                        class="h-8 text-xs">
                        下一条 <ChevronRight class="w-4 h-4 ml-1" />
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
