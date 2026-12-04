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
import { ArrowLeft, Loader2 } from 'lucide-vue-next';
import HexLMBrandMark from '@/components/HexLMBrandMark.vue';

interface Props {
    saving: boolean;
    showSaveActions?: boolean;
}

interface Emits {
    (e: 'back'): void;
    (e: 'discard'): void;
    (e: 'save'): void;
}

const props = withDefaults(defineProps<Props>(), {
    showSaveActions: true,
});
const emit = defineEmits<Emits>();
</script>

<template>
    <div data-testid="app-info-footer-bar" class="app-shell-panel min-h-14 border-t border-border flex items-center justify-between gap-2 px-3 py-2 flex-shrink-0 relative sm:h-14 sm:px-6 sm:py-0">
        <Button variant="ghost" size="sm" @click="emit('back')" class="h-9 text-xs font-bold text-muted-foreground hover:text-primary hover:bg-primary/5 px-2 transition-colors sm:px-3">
            <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回概况
        </Button>
        <!-- The same centred brand as the admin layout footer, on every width. -->
        <div data-testid="app-info-footer-brand" class="pointer-events-none absolute left-1/2 flex -translate-x-1/2 items-center gap-2 text-muted-foreground">
            <HexLMBrandMark class="w-7 h-7 animate-heartbeat" />
            <span class="text-base font-black tracking-tight">Hex<span class="text-hexlm-brand-accent">LM</span></span>
        </div>
        <div v-if="props.showSaveActions" class="flex min-w-0 items-center gap-2">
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
