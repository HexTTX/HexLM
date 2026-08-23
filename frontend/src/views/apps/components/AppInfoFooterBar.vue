/******************************************************************************
 *  File: frontend/src/views/apps/components/AppInfoFooterBar.vue
 *  Description: Vue component AppInfoFooterBar for AppInfoFooterBar, with script setup and template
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
import { Separator } from '@/components/ui/separator';
import { ArrowLeft, Loader2, ShieldCheck } from 'lucide-vue-next';
import HexLMBrandMark from '@/components/HexLMBrandMark.vue';

interface Props {
    saving: boolean;
}

interface Emits {
    (e: 'back'): void;
    (e: 'discard'): void;
    (e: 'save'): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();
</script>

<template>
    <div data-testid="app-info-footer-bar" class="app-shell-panel min-h-14 border-t border-border bg-card backdrop-blur flex items-center justify-between gap-2 px-3 py-2 shadow-[0_-4px_12px_rgba(0,0,0,0.03)] flex-shrink-0 relative sm:h-14 sm:px-6 sm:py-0">
        <Button variant="ghost" size="sm" @click="emit('back')" class="h-9 text-xs font-bold text-muted-foreground hover:text-primary hover:bg-primary/5 px-2 transition-colors sm:px-3">
            <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回概况
        </Button>
        <div data-testid="app-info-footer-status" class="absolute left-1/2 hidden -translate-x-1/2 items-center text-[10px] text-muted-foreground uppercase tracking-widest font-black md:flex">
            <ShieldCheck class="w-4 h-4 mr-2 text-primary animate-pulse" /> Security Sync Active
        </div>
        <div data-testid="app-info-mobile-footer-brand" class="pointer-events-none absolute left-1/2 flex -translate-x-1/2 items-center gap-2 text-primary sm:hidden">
            <HexLMBrandMark class="w-7 h-7 animate-heartbeat" />
            <span class="text-base font-black tracking-tight">HEX<span class="text-hexlm-brand-accent">LM</span></span>
        </div>
        <div class="flex min-w-0 items-center gap-2">
            <Button variant="ghost" size="sm" @click="emit('discard')" class="hidden h-9 text-xs px-4 hover:text-destructive hover:bg-destructive/5 transition-colors sm:inline-flex">放弃更改</Button>
            <Separator orientation="vertical" class="hidden h-4 sm:block" />
            <Button
                @click="emit('save')"
                :disabled="props.saving"
                size="sm"
                class="h-9 text-xs px-4 font-bold shadow-md bg-primary hover:bg-primary/90 hover:shadow-lg hover:shadow-primary/20 text-primary-foreground transition-all duration-200 sm:px-6">
                <Loader2 v-if="props.saving" class="mr-2 h-4 w-4 animate-spin" /> 保存配置
            </Button>
        </div>
    </div>
</template>
