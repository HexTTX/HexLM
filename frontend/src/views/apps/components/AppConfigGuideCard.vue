<script setup lang="ts">
import { Card } from '@/components/ui/card';
import { HelpCircle } from 'lucide-vue-next';

interface Props {
    tips: string[];
    currentIndex: number;
}

const props = defineProps<Props>();
</script>

<template>
    <Card class="bg-muted/5 border-dashed border-2 border-muted-foreground/20 p-4 flex items-start space-x-4 hover:border-primary/30 hover:bg-primary/5 transition-all duration-200 backdrop-blur-sm">
        <HelpCircle class="w-5 h-5 text-primary mt-0.5 flex-shrink-0" />
        <div class="space-y-1 min-w-0 flex-1">
            <div class="flex items-center space-x-2">
                <h4 class="font-bold text-sm">配置向导</h4>
                <span class="text-[10px] text-muted-foreground/60">{{ props.currentIndex + 1 }}/{{ props.tips.length }}</span>
            </div>
            <div class="relative h-10 overflow-hidden">
                <TransitionGroup name="tip-slide">
                    <p
                        v-for="(tip, index) in props.tips"
                        :key="index"
                        v-show="index === props.currentIndex"
                        class="text-xs text-muted-foreground leading-relaxed absolute inset-0">
                        {{ tip }}
                    </p>
                </TransitionGroup>
            </div>
        </div>
    </Card>
</template>
