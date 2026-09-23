/******************************************************************************
 *  File: frontend/src/views/apps/components/AppBusinessConfigCard.vue
 *  Description: Vue component AppBusinessConfigCard for AppBusinessConfigCard, with script setup and template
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
import type { Component } from 'vue';
import { TooltipButton } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { cn } from '@/lib/utils';
import SegmentedSlider, { type SegmentedSliderOption } from '@/components/SegmentedSlider.vue';
import { Building2, Clock, Coins, Copy, Key, Lightbulb, Settings2, ShieldAlert, Ticket, Usb, UserCircle } from 'lucide-vue-next';

type BillingMode = 'time' | 'point';
type LoginMode = 'account' | 'card' | 'hardkey';
type RiskLevel = 'relaxed' | 'standard' | 'strict';

interface Props {
    name?: string;
    appId?: string;
    billingMode?: string;
    billingModeAnimation: string;
    loginModes: string[];
    loginModeWarning: string;
    loginModeAnimation: string;
    enterpriseEnabled: boolean;
    enterpriseAnimation: string;
    riskLevel?: string;
}

interface Emits {
    (e: 'show-help'): void;
    (e: 'update:name', value: string): void;
    (e: 'copy-app-id'): void;
    (e: 'switch-billing-mode', value: BillingMode): void;
    (e: 'toggle-login-mode', value: LoginMode): void;
    (e: 'toggle-enterprise', value: boolean): void;
    (e: 'update:riskLevel', value: RiskLevel): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();

const BILLING_OPTIONS: { value: BillingMode; label: string; icon: Component }[] = [
    { value: 'point', label: '计点', icon: Coins },
    { value: 'time', label: '计时', icon: Clock },
];

// Account first, then card; enterprise and hardware follow.
const LOGIN_OPTIONS: { value: LoginMode; label: string; icon: Component }[] = [
    { value: 'account', label: '账密', icon: UserCircle },
    { value: 'card', label: '卡密', icon: Ticket },
];

const tileBase = 'flex h-9 w-full items-center justify-center gap-1.5 rounded-md border-2 px-2 text-sm font-bold transition-all';
const tileOn = 'border-primary bg-primary/10 text-primary';
const tileOff = 'border-border/50 bg-background/70 text-muted-foreground hover:border-primary/20 hover:bg-background/90';
const tileWarn = 'border-warning bg-warning/20 text-warning shake-warning';

const loginTileClass = (mode: LoginMode) => cn(
    tileBase,
    props.loginModeWarning === mode ? tileWarn : props.loginModes.includes(mode) ? tileOn : tileOff,
    props.loginModeAnimation === mode && (props.loginModes.includes(mode) ? 'border-sweep-green' : 'border-sweep-red'),
);

const RISK_OPTIONS: SegmentedSliderOption<RiskLevel>[] = [
    { value: 'relaxed', label: '宽松' },
    { value: 'standard', label: '标准' },
    { value: 'strict', label: '严格' },
];

const RISK_HINTS: Record<RiskLevel, string> = {
    relaxed: '判定阈值放宽，误伤更少',
    standard: '使用平台默认阈值',
    strict: '判定阈值收紧，拦截更积极',
};

const currentRiskLevel = (): RiskLevel => {
    const level = props.riskLevel;
    return level === 'relaxed' || level === 'strict' ? level : 'standard';
};
</script>

<template>
    <Card class="app-content-panel min-w-0 flex-1 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <Settings2 class="w-5 h-5 mr-2 text-primary" /> 业务配置
                </span>
                <TooltipButton label="业务配置说明" variant="ghost" size="icon" class="h-7 w-7 text-warning/70 hover:text-warning" @click="emit('show-help')">
                    <Lightbulb class="w-4 h-4" />
                </TooltipButton>
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-3 pt-1 sm:space-y-4">
            <div data-testid="app-business-fields-grid" class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div class="space-y-1.5">
                    <div class="flex items-center h-[14px]">
                        <Label for="app-business-name" class="text-[10px] font-bold text-muted-foreground uppercase tracking-wider">软件名称</Label>
                    </div>
                    <Input id="app-business-name" :model-value="props.name" class="h-9 font-medium" @update:model-value="emit('update:name', String($event))" />
                </div>
                <div class="space-y-1.5">
                    <div class="flex items-center justify-between h-[14px]">
                        <Label for="app-business-id" class="text-[10px] font-bold text-muted-foreground uppercase tracking-wider">软件标识</Label>
                        <span class="text-[10px] font-mono text-muted-foreground/60">12B</span>
                    </div>
                    <div class="flex gap-1">
                        <!-- Read-only value, not an input: <output> escapes the global dark-mode input background and reads as non-editable. -->
                        <output
                            id="app-business-id"
                            data-testid="app-business-id-value"
                            class="flex h-9 min-w-0 flex-1 cursor-default select-all items-center truncate rounded-md border border-dashed border-border/60 bg-background/40 px-3 font-mono text-[10px] tracking-tight text-muted-foreground"
                        >{{ props.appId }}</output>
                        <TooltipButton label="复制" variant="outline" size="icon" class="h-9 w-9 shrink-0 border-border/50 bg-background/70 hover:border-primary/20 hover:bg-background/90" @click="emit('copy-app-id')">
                            <Copy class="w-3.5 h-3.5" />
                        </TooltipButton>
                    </div>
                </div>
            </div>

            <!-- Billing : authorization = 35 : 65 from sm up; stacked on phones. -->
            <div data-testid="app-business-modes-grid" class="grid grid-cols-1 gap-3 sm:grid-cols-[minmax(0,35fr)_minmax(0,65fr)]">
                <div data-testid="app-business-billing-section" class="min-w-0 p-3 rounded-lg border bg-muted/10">
                    <span id="app-business-billing-label" class="text-[10px] font-bold text-primary uppercase tracking-wider flex items-center mb-2">
                        <Coins class="w-3 h-3 mr-1.5" /> 收费模式
                    </span>
                    <div data-testid="app-business-billing-options" role="radiogroup" aria-labelledby="app-business-billing-label" class="grid grid-cols-2 gap-2 sm:grid-cols-1">
                        <button
                            v-for="option in BILLING_OPTIONS"
                            :key="option.value"
                            type="button"
                            role="radio"
                            :aria-checked="props.billingMode === option.value"
                            :data-testid="`app-business-billing-${option.value}`"
                            :class="cn(
                                tileBase,
                                props.billingMode === option.value ? tileOn : tileOff,
                                props.billingModeAnimation === option.value && 'border-sweep-green'
                            )"
                            @click="emit('switch-billing-mode', option.value)"
                        >
                            <component :is="option.icon" class="w-3.5 h-3.5" /> {{ option.label }}
                        </button>
                    </div>
                </div>

                <div data-testid="app-business-login-section" class="min-w-0 p-3 rounded-lg border bg-muted/10">
                    <span id="app-business-login-label" class="text-[10px] font-bold text-primary uppercase tracking-wider flex items-center mb-2">
                        <Key class="w-3 h-3 mr-1.5" /> 授权方式
                    </span>
                    <div data-testid="app-business-login-options" role="group" aria-labelledby="app-business-login-label" class="grid grid-cols-2 gap-2">
                        <button
                            v-for="option in LOGIN_OPTIONS"
                            :key="option.value"
                            type="button"
                            :aria-pressed="props.loginModes.includes(option.value)"
                            :data-testid="`app-business-login-${option.value}`"
                            :class="loginTileClass(option.value)"
                            @click="emit('toggle-login-mode', option.value)"
                        >
                            <component :is="option.icon" class="w-3.5 h-3.5" /> {{ option.label }}
                        </button>
                        <button
                            type="button"
                            :aria-pressed="props.enterpriseEnabled"
                            data-testid="app-business-login-enterprise"
                            :class="cn(
                                tileBase,
                                props.enterpriseEnabled ? tileOn : tileOff,
                                props.enterpriseAnimation === 'enabled' && 'border-sweep-green',
                                props.enterpriseAnimation === 'disabled' && 'border-sweep-red'
                            )"
                            @click="emit('toggle-enterprise', !props.enterpriseEnabled)"
                        >
                            <Building2 class="w-3.5 h-3.5" /> 企业
                        </button>
                        <button
                            type="button"
                            :aria-pressed="props.loginModes.includes('hardkey')"
                            data-testid="app-business-login-hardkey"
                            :class="loginTileClass('hardkey')"
                            @click="emit('toggle-login-mode', 'hardkey')"
                        >
                            <Usb class="w-3.5 h-3.5" /> 硬件
                        </button>
                    </div>
                </div>
            </div>

            <div data-testid="app-business-risk-section" class="p-3 rounded-lg border bg-muted/10">
                <div class="flex items-center justify-between gap-2 mb-2">
                    <span id="app-business-risk-label" class="text-[10px] font-bold text-primary uppercase tracking-wider flex items-center">
                        <ShieldAlert class="w-3 h-3 mr-1.5" /> 风控档位
                    </span>
                    <span data-testid="app-business-risk-hint" class="text-[10px] text-muted-foreground text-right">{{ RISK_HINTS[currentRiskLevel()] }}</span>
                </div>
                <SegmentedSlider
                    :model-value="currentRiskLevel()"
                    :options="RISK_OPTIONS"
                    aria-labelledby="app-business-risk-label"
                    data-test-id="app-business-risk-level"
                    @update:model-value="emit('update:riskLevel', $event)"
                />
            </div>
        </CardContent>
    </Card>
</template>
