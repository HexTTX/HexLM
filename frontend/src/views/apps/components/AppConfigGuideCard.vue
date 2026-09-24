/******************************************************************************
 *  File: frontend/src/views/apps/components/AppConfigGuideCard.vue
 *  Description: Vue component AppConfigGuideCard for AppConfigGuideCard, with script setup and template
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
import { Card } from '@/components/ui/card';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { HelpCircle } from 'lucide-vue-next';

interface Props {
    tips: string[];
    currentIndex: number;
}

const props = defineProps<Props>();
</script>

<template>
    <Card class="app-content-panel border-dashed border-2 p-3 flex items-start space-x-3 hover:border-primary/30 hover:bg-primary/5 transition-all duration-200">
        <HelpCircle class="w-5 h-5 text-primary mt-0.5 flex-shrink-0" />
        <div class="space-y-1 min-w-0 flex-1">
            <div class="flex items-center space-x-2">
                <h4 class="font-bold text-sm">配置向导</h4>
                <span class="text-[10px] text-muted-foreground/60">{{ props.currentIndex + 1 }}/{{ props.tips.length }}</span>
            </div>
            <HoverTooltip :content="props.tips[props.currentIndex] ?? ''" side="bottom">
                <div data-testid="app-config-guide-tip" class="relative h-5 overflow-hidden">
                    <Transition name="tip-slide" mode="out-in">
                        <p
                            :key="props.currentIndex"
                            class="text-xs text-muted-foreground leading-5 truncate absolute inset-0">
                            {{ props.tips[props.currentIndex] ?? '' }}
                        </p>
                    </Transition>
                </div>
            </HoverTooltip>
        </div>
    </Card>
</template>

<style scoped>
.tip-slide-enter-active { animation: tip-in 0.4s ease-out; }
.tip-slide-leave-active { animation: tip-out 0.3s ease-in forwards; position: absolute; }
@keyframes tip-in { from { opacity: 0; transform: translateY(10px); } to { opacity: 1; transform: translateY(0); } }
@keyframes tip-out { from { opacity: 1; transform: translateY(0); } to { opacity: 0; transform: translateY(-10px); } }
</style>
