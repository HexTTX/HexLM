/******************************************************************************
 *  File: frontend/src/views/apps/components/AppSecuritySettingsCard.vue
 *  Description: Vue component AppSecuritySettingsCard for AppSecuritySettingsCard, with script setup and template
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
import { cn } from '@/lib/utils';
import { Key, Lightbulb, RotateCcw, ShieldCheck } from 'lucide-vue-next';

type SweepAnimation = 'none' | 'enabled' | 'disabled';

interface AuthMethodOption {
    value: string;
    label: string;
}

interface Props {
    unbindDisabled: boolean;
    defaultUnbindQuota?: number;
    unbindCostTime?: number;
    unbindCost?: number;
    maxUnbindsDaily?: number;
    authMethodOptions: AuthMethodOption[];
    authMethods: string[];
    authMethodWarning: string;
    authMethodAnimation: string;
    resetFailLockMinutes?: number;
    resetFailMaxAttempts?: number;
    resetDailyLimit?: number;
    resetCodeCooldown?: number;
    resetCodeDailyLimit?: number;
    resetLimitCycleDays?: number;
    hasCodeBasedAuth: boolean;
    codeAuthAnimation: SweepAnimation;
}

interface Emits {
    (e: 'show-help'): void;
    (e: 'update:defaultUnbindQuota', value: number): void;
    (e: 'update:unbindCostTime', value: number): void;
    (e: 'update:unbindCost', value: number): void;
    (e: 'update:maxUnbindsDaily', value: number): void;
    (e: 'toggle-auth-method', value: string): void;
    (e: 'update:resetFailLockMinutes', value: number): void;
    (e: 'update:resetFailMaxAttempts', value: number): void;
    (e: 'update:resetDailyLimit', value: number): void;
    (e: 'update:resetCodeCooldown', value: number): void;
    (e: 'update:resetCodeDailyLimit', value: number): void;
    (e: 'update:resetLimitCycleDays', value: number): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();
</script>

<template>
    <Card class="app-content-panel shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <ShieldCheck class="w-5 h-5 mr-2 text-primary" /> 安全设置
                </span>
                <Lightbulb @click="emit('show-help')" class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer transition-colors" />
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-4 pt-1">
            <div class="p-3 rounded-lg border relative" :class="props.unbindDisabled ? 'opacity-60' : ''">
                <div class="flex items-center justify-between mb-2">
                    <span class="text-[10px] font-bold text-orange-700 uppercase tracking-wider flex items-center">
                        <RotateCcw class="w-3 h-3 mr-1.5" /> 转绑设置
                    </span>
                    <span class="text-[9px] text-muted-foreground">用户更换设备时生效</span>
                </div>
                <div v-if="props.unbindDisabled" class="absolute inset-0 flex items-center justify-center bg-background/80 rounded-lg z-10">
                    <div class="text-center px-4">
                        <p class="text-sm font-bold text-orange-600">已允许多机登录</p>
                        <p class="text-[10px] text-muted-foreground mt-1">用户可同时多设备在线，无需转绑</p>
                    </div>
                </div>
                <div class="grid grid-cols-2 md:grid-cols-4 gap-2">
                    <div class="space-y-1">
                        <Label for="security-default-unbind-quota" class="text-[9px] font-bold text-muted-foreground uppercase">免费配额</Label>
                        <Input id="security-default-unbind-quota" type="number" :model-value="props.defaultUnbindQuota" class="h-8 text-sm font-mono" min="0" :disabled="props.unbindDisabled" @update:model-value="emit('update:defaultUnbindQuota', Number($event))" />
                    </div>
                    <div class="space-y-1">
                        <Label for="security-unbind-cost-time" class="text-[9px] font-bold text-muted-foreground uppercase">扣除时长</Label>
                        <Input id="security-unbind-cost-time" type="number" :model-value="props.unbindCostTime" class="h-8 text-sm font-mono" min="0" :disabled="props.unbindDisabled" @update:model-value="emit('update:unbindCostTime', Number($event))" />
                    </div>
                    <div class="space-y-1">
                        <Label for="security-unbind-cost" class="text-[9px] font-bold text-muted-foreground uppercase">扣除点数</Label>
                        <Input id="security-unbind-cost" type="number" :model-value="props.unbindCost" class="h-8 text-sm font-mono" min="0" :disabled="props.unbindDisabled" @update:model-value="emit('update:unbindCost', Number($event))" />
                    </div>
                    <div class="space-y-1">
                        <Label for="security-max-unbinds-daily" class="text-[9px] font-bold text-muted-foreground uppercase">每日上限</Label>
                        <Input id="security-max-unbinds-daily" type="number" :model-value="props.maxUnbindsDaily" class="h-8 text-sm font-mono" :disabled="props.unbindDisabled" @update:model-value="emit('update:maxUnbindsDaily', Number($event))" />
                    </div>
                </div>
            </div>

            <div class="p-3 rounded-lg border">
                <div class="flex items-center justify-between mb-2">
                    <span class="text-[10px] font-bold text-teal-700 uppercase tracking-wider flex items-center">
                        <Key class="w-3 h-3 mr-1.5" /> 用户鉴权
                    </span>
                    <span class="text-[9px] text-muted-foreground">用户鉴权验证方式</span>
                </div>
                <div class="grid grid-cols-2 md:grid-cols-3 gap-2 mb-3">
                    <div
                        v-for="opt in props.authMethodOptions"
                        :key="opt.value"
                        @click="emit('toggle-auth-method', opt.value)"
                        :class="cn(
                            'flex items-center justify-center px-2 h-8 rounded-md border-2 transition-all cursor-pointer',
                            props.authMethodWarning === opt.value ? 'border-yellow-500 bg-yellow-500/20 shake-warning' :
                                props.authMethods.includes(opt.value) ? 'border-teal-500 bg-teal-500/10' : 'border-border/50 bg-background/70 hover:border-teal-500/20 hover:bg-background/90',
                            props.authMethodAnimation === opt.value ? (props.authMethods.includes(opt.value) ? 'border-sweep-green' : 'border-sweep-red') : ''
                        )">
                        <span :class="cn(
                            'text-xs font-bold transition-colors',
                            props.authMethodWarning === opt.value ? 'text-yellow-600' :
                                props.authMethods.includes(opt.value) ? 'text-teal-600' : 'text-muted-foreground'
                        )">{{ opt.label }}</span>
                    </div>
                </div>
                <div data-testid="security-reset-policy-grid" class="grid grid-cols-2 md:grid-cols-3 gap-2">
                    <div class="space-y-1">
                        <Label for="security-reset-fail-lock" class="text-[9px] font-bold text-muted-foreground uppercase">失败锁定(分)</Label>
                        <Input id="security-reset-fail-lock" type="number" :model-value="props.resetFailLockMinutes" class="h-8 text-sm font-mono" min="5" @update:model-value="emit('update:resetFailLockMinutes', Number($event))" />
                    </div>
                    <div class="space-y-1">
                        <Label for="security-reset-max-attempts" class="text-[9px] font-bold text-muted-foreground uppercase">最大失败次数</Label>
                        <Input id="security-reset-max-attempts" type="number" :model-value="props.resetFailMaxAttempts" class="h-8 text-sm font-mono" min="3" @update:model-value="emit('update:resetFailMaxAttempts', Number($event))" />
                    </div>
                    <div data-testid="security-reset-daily-limit" class="col-span-2 space-y-1 md:col-span-1">
                         <Label for="security-reset-daily-limit" class="text-[9px] font-bold text-muted-foreground uppercase">重置上限</Label>
                         <Input id="security-reset-daily-limit" type="number" :model-value="props.resetDailyLimit" class="h-8 text-sm font-mono" min="1" @update:model-value="emit('update:resetDailyLimit', Number($event))" />
                    </div>
                </div>
                <div data-testid="security-code-policy-grid" class="grid grid-cols-2 md:grid-cols-3 gap-2 mt-2">
                    <div class="space-y-1">
                         <Label for="security-reset-code-cooldown" class="text-[9px] font-bold text-muted-foreground uppercase">验证码冷却(秒)</Label>
                        <div :class="['rounded-md', props.codeAuthAnimation === 'enabled' ? 'border-sweep-green' : '', props.codeAuthAnimation === 'disabled' ? 'border-sweep-red' : '']">
                            <Input id="security-reset-code-cooldown" type="number" :model-value="props.resetCodeCooldown" class="h-8 text-sm font-mono" min="30" :disabled="!props.hasCodeBasedAuth" @update:model-value="emit('update:resetCodeCooldown', Number($event))" />
                        </div>
                    </div>
                    <div class="space-y-1">
                         <Label for="security-reset-code-daily-limit" class="text-[9px] font-bold text-muted-foreground uppercase">每日验证码</Label>
                        <div :class="['rounded-md', props.codeAuthAnimation === 'enabled' ? 'border-sweep-green' : '', props.codeAuthAnimation === 'disabled' ? 'border-sweep-red' : '']">
                            <Input id="security-reset-code-daily-limit" type="number" :model-value="props.resetCodeDailyLimit" class="h-8 text-sm font-mono" min="1" :disabled="!props.hasCodeBasedAuth" @update:model-value="emit('update:resetCodeDailyLimit', Number($event))" />
                        </div>
                    </div>
                    <div data-testid="security-reset-cycle-days" class="col-span-2 space-y-1 md:col-span-1">
                         <Label for="security-reset-cycle-days" class="text-[9px] font-bold text-muted-foreground uppercase">重置周期(天)</Label>
                         <Input id="security-reset-cycle-days" type="number" :model-value="props.resetLimitCycleDays" class="h-8 text-sm font-mono" min="1" placeholder="1=每日,7=每周" @update:model-value="emit('update:resetLimitCycleDays', Number($event))" />
                    </div>
                </div>
            </div>
        </CardContent>
    </Card>
</template>
