<script setup lang="ts">
import { Button } from '@/components/ui/button';
import { Separator } from '@/components/ui/separator';
import { ArrowLeft, Loader2, ShieldCheck } from 'lucide-vue-next';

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
    <div class="h-14 border-t border-border dark:border-white/10 bg-card dark:bg-slate-900/30 backdrop-blur flex items-center justify-between px-6 shadow-[0_-4px_12px_rgba(0,0,0,0.03)] flex-shrink-0 relative">
        <Button variant="ghost" size="sm" @click="emit('back')" class="h-9 text-xs font-bold text-muted-foreground hover:text-primary hover:bg-primary/5 px-3 transition-colors">
            <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回概况
        </Button>
        <div class="absolute left-1/2 -translate-x-1/2 flex items-center text-[10px] text-muted-foreground uppercase tracking-widest font-black">
            <ShieldCheck class="w-4 h-4 mr-2 text-primary animate-pulse" /> Security Sync Active
        </div>
        <div class="flex items-center space-x-2">
            <Button variant="ghost" size="sm" @click="emit('discard')" class="h-9 text-xs px-4 hover:text-destructive hover:bg-destructive/5 transition-colors">放弃更改</Button>
            <Separator orientation="vertical" class="h-4" />
            <Button
                @click="emit('save')"
                :disabled="props.saving"
                size="sm"
                class="h-9 text-xs px-6 font-bold shadow-md bg-primary hover:bg-primary/90 hover:shadow-lg hover:shadow-primary/20 text-primary-foreground transition-all duration-200">
                <Loader2 v-if="props.saving" class="mr-2 h-4 w-4 animate-spin" /> 保存配置
            </Button>
        </div>
    </div>
</template>
