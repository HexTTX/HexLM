/******************************************************************************
 *  File: frontend/src/views/apps/components/AppTrialConfigCard.vue
 *  Description: Vue component AppTrialConfigCard for AppTrialConfigCard, with script setup and template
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
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';
import { Gift, Lightbulb, PartyPopper, Shield, Target } from 'lucide-vue-next';

type SweepAnimation = 'none' | 'enabled' | 'disabled';

interface CardTypeOption {
    value: string;
    label: string;
}

interface Props {
    allowTrial: boolean;
    trialTime?: number;
    trialPoints?: number;
    trialCardType?: string;
    cardTypeOptions: CardTypeOption[];
    trialLimit?: number;
    trialLimitEnabled: boolean;
    trialLimitDisabled: boolean;
    allowTrialAnimation: SweepAnimation;
    trialLimitAnimation: SweepAnimation;
}

interface Emits {
    (e: 'show-help'): void;
    (e: 'toggle-allow-trial', value: boolean): void;
    (e: 'update:trialTime', value: number): void;
    (e: 'update:trialPoints', value: number): void;
    (e: 'update:trialCardType', value: string): void;
    (e: 'update:trialLimit', value: number): void;
    (e: 'toggle-trial-limit', value: boolean): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();
</script>

<template>
    <Card class="app-content-panel shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <Gift class="w-5 h-5 mr-2 text-primary" /> 试用配置
                </span>
                <Lightbulb @click="emit('show-help')" class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer transition-colors" />
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-4 pt-1">
            <div class="p-3 rounded-lg border" :class="!props.allowTrial ? 'opacity-50' : ''">
                <div class="flex items-center justify-between mb-2">
                    <span class="text-[10px] font-bold text-teal-700 uppercase tracking-wider flex items-center">
                        <PartyPopper class="w-3 h-3 mr-1.5" /> 试用福利
                    </span>
                    <div
                        @click="emit('toggle-allow-trial', !props.allowTrial)"
                        :class="cn(
                            'flex items-center justify-center px-3 h-6 rounded-md border transition-all cursor-pointer text-[10px] font-bold',
                            props.allowTrial ? 'border-teal-500 bg-teal-500/10 text-teal-600' : 'border-border/50 bg-background/70 text-muted-foreground hover:border-teal-500/20 hover:bg-background/90',
                            props.allowTrialAnimation === 'enabled' ? 'border-sweep-green' : '',
                            props.allowTrialAnimation === 'disabled' ? 'border-sweep-red' : ''
                        )">
                        {{ props.allowTrial ? '已启用' : '未启用' }}
                    </div>
                </div>
                <div class="grid grid-cols-2 gap-2">
                    <div class="space-y-1">
                        <Label for="trial-time" class="text-[9px] font-bold text-muted-foreground uppercase">赠送时长 (分)</Label>
                        <Input
                            id="trial-time"
                            type="number"
                            :model-value="props.trialTime"
                            class="h-8 text-sm"
                            :disabled="!props.allowTrial"
                            @update:model-value="emit('update:trialTime', Number($event))"
                        />
                    </div>
                    <div class="space-y-1">
                        <Label for="trial-points" class="text-[9px] font-bold text-muted-foreground uppercase">赠送点数</Label>
                        <Input
                            id="trial-points"
                            type="number"
                            :model-value="props.trialPoints"
                            class="h-8 text-sm"
                            :disabled="!props.allowTrial"
                            @update:model-value="emit('update:trialPoints', Number($event))"
                        />
                    </div>
                </div>
                <div class="space-y-1 mt-2">
                    <Label for="trial-card-type-select" class="text-[9px] font-bold text-muted-foreground uppercase">赠送卡类模版</Label>
                    <Select aria-label="赠送卡类模版" :model-value="props.trialCardType" :disabled="!props.allowTrial" @update:model-value="emit('update:trialCardType', String($event))">
                        <SelectTrigger id="trial-card-type-select" data-testid="trial-card-type-select" aria-label="赠送卡类模版" class="h-8 w-full min-w-0 text-sm">
                            <SelectValue placeholder="选择赠送的卡类..." />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem v-for="opt in props.cardTypeOptions" :key="opt.value" :value="opt.value">
                                {{ opt.label }}
                            </SelectItem>
                        </SelectContent>
                    </Select>
                </div>
            </div>

            <div class="p-3 rounded-lg border" :class="!props.allowTrial ? 'opacity-50' : ''">
                <span class="text-[10px] font-bold text-amber-700 uppercase tracking-wider flex items-center mb-2">
                    <Target class="w-3 h-3 mr-1.5" /> 试用限制
                </span>
                <div class="grid grid-cols-2 gap-2">
                    <div class="space-y-1">
                        <Label for="trial-limit" class="text-[9px] font-bold text-muted-foreground uppercase">限制次数</Label>
                        <div :class="['rounded-md', props.trialLimitAnimation === 'enabled' ? 'border-sweep-green' : '', props.trialLimitAnimation === 'disabled' ? 'border-sweep-red' : '']">
                            <Input
                                id="trial-limit"
                                type="number"
                                :model-value="props.trialLimit"
                                :disabled="props.trialLimitDisabled || !props.allowTrial"
                                class="h-8 text-sm font-mono"
                                min="1"
                                @update:model-value="emit('update:trialLimit', Number($event))"
                            />
                        </div>
                    </div>
                    <div
                        @click="props.allowTrial && emit('toggle-trial-limit', !props.trialLimitEnabled)"
                        :class="cn(
                            'flex min-w-0 items-center justify-center px-2 h-8 rounded-md border-2 transition-all mt-auto',
                            !props.allowTrial ? 'cursor-not-allowed' : 'cursor-pointer',
                            props.trialLimitEnabled && props.allowTrial ? 'border-amber-500 bg-amber-500/10' : 'border-border/50 bg-background/70 hover:border-amber-500/20 hover:bg-background/90',
                            props.trialLimitAnimation === 'enabled' ? 'border-sweep-green' : '',
                            props.trialLimitAnimation === 'disabled' ? 'border-sweep-red' : ''
                        )">
                        <Shield :class="cn('w-3.5 h-3.5 mr-1 transition-colors', props.trialLimitEnabled && props.allowTrial ? 'text-amber-600' : 'text-muted-foreground')" />
                        <span data-testid="trial-limit-toggle-label" :class="cn('whitespace-nowrap text-xs sm:text-sm font-bold transition-colors', props.trialLimitEnabled && props.allowTrial ? 'text-amber-600' : 'text-muted-foreground')">启用限制</span>
                    </div>
                </div>
                <p class="text-[10px] text-muted-foreground mt-2">限制每设备/IP 可试用的次数，防止刷试用</p>
            </div>
        </CardContent>
    </Card>
</template>
