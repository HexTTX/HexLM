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
import { TooltipButton } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { cn } from '@/lib/utils';
import { Clock, Coins, Copy, Key, Lightbulb, Settings2, Ticket, UserCircle } from 'lucide-vue-next';

type BillingMode = 'time' | 'point';
type LoginMode = 'account' | 'card';

interface Props {
    name?: string;
    description?: string;
    appId?: string;
    billingMode?: string;
    billingModeAnimation: string;
    loginModes: string[];
    loginModeWarning: string;
    loginModeAnimation: string;
}

interface Emits {
    (e: 'show-help'): void;
    (e: 'update:name', value: string): void;
    (e: 'copy-app-id'): void;
    (e: 'switch-billing-mode', value: BillingMode): void;
    (e: 'toggle-login-mode', value: LoginMode): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();
</script>

<template>
    <Card class="app-content-panel min-w-0 flex-1 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <Settings2 class="w-5 h-5 mr-2 text-primary" /> 业务配置
                </span>
                <Lightbulb @click="emit('show-help')" class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer transition-colors" />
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
                        <Label for="app-business-id" class="text-[10px] font-bold text-muted-foreground uppercase tracking-wider">软件 ID</Label>
                        <span class="text-[9px] font-mono text-muted-foreground/60">12B</span>
                    </div>
                    <div class="flex gap-1">
                        <Input id="app-business-id" :model-value="props.appId" readonly class="h-9 font-mono text-[10px] tracking-tight flex-1 bg-muted/10" />
                        <TooltipButton label="复制" variant="outline" size="icon" class="h-9 w-9 shrink-0 border-border/50 bg-background/70 hover:border-primary/20 hover:bg-background/90" @click="emit('copy-app-id')">
                            <Copy class="w-3.5 h-3.5" />
                        </TooltipButton>
                    </div>
                </div>
            </div>

            <div v-if="props.description?.trim()" class="rounded-lg border border-border/50 bg-muted/10 px-3 py-2">
                <p class="whitespace-pre-line text-xs leading-relaxed text-muted-foreground">
                    {{ props.description }}
                </p>
            </div>

            <div data-testid="app-business-modes-grid" class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div class="p-3 rounded-lg border bg-muted/10 border-emerald-500/20">
                    <span class="text-[10px] font-bold text-emerald-700 uppercase tracking-wider flex items-center mb-2">
                        <Coins class="w-3 h-3 mr-1.5" /> 收费模式
                    </span>
                    <div data-testid="app-business-billing-options" class="grid grid-cols-2 gap-2 sm:grid-cols-1">
                        <div
                            @click="emit('switch-billing-mode', 'point')"
                            :class="cn(
                                'flex items-center justify-center h-9 rounded-md border-2 transition-all cursor-pointer',
                                props.billingMode === 'point' ? 'border-emerald-500 bg-emerald-500/10' : 'border-border/50 bg-background/70 hover:border-emerald-500/20 hover:bg-background/90',
                                props.billingModeAnimation === 'point' ? 'border-sweep-green' : ''
                            )">
                            <span :class="cn('text-sm font-bold transition-colors flex items-center', props.billingMode === 'point' ? 'text-emerald-600' : 'text-muted-foreground')">
                                <Coins class="w-3.5 h-3.5 mr-1.5" /> 计点
                            </span>
                        </div>
                        <div
                            @click="emit('switch-billing-mode', 'time')"
                            :class="cn(
                                'flex items-center justify-center h-9 rounded-md border-2 transition-all cursor-pointer',
                                props.billingMode === 'time' ? 'border-emerald-500 bg-emerald-500/10' : 'border-border/50 bg-background/70 hover:border-emerald-500/20 hover:bg-background/90',
                                props.billingModeAnimation === 'time' ? 'border-sweep-green' : ''
                            )">
                            <span :class="cn('text-sm font-bold transition-colors flex items-center', props.billingMode === 'time' ? 'text-emerald-600' : 'text-muted-foreground')">
                                <Clock class="w-3.5 h-3.5 mr-1.5" /> 计时
                            </span>
                        </div>
                    </div>
                </div>

                <div class="p-3 rounded-lg border bg-muted/10 border-sky-500/20">
                    <span class="text-[10px] font-bold text-sky-700 uppercase tracking-wider flex items-center mb-2">
                        <Key class="w-3 h-3 mr-1.5" /> 授权方式
                    </span>
                    <div data-testid="app-business-login-options" class="grid grid-cols-2 gap-2 sm:grid-cols-1">
                        <div
                            @click="emit('toggle-login-mode', 'card')"
                            :class="cn(
                                'flex items-center justify-center h-9 rounded-md border-2 transition-all cursor-pointer',
                                props.loginModeWarning === 'card' ? 'border-yellow-500 bg-yellow-500/20 shake-warning' :
                                    props.loginModes.includes('card') ? 'border-sky-500 bg-sky-500/10' : 'border-border/50 bg-background/70 hover:border-sky-500/20 hover:bg-background/90',
                                props.loginModeAnimation === 'card' ? (props.loginModes.includes('card') ? 'border-sweep-green' : 'border-sweep-red') : ''
                            )">
                            <span :class="cn(
                                'text-sm font-bold transition-colors flex items-center',
                                props.loginModeWarning === 'card' ? 'text-yellow-600' :
                                    props.loginModes.includes('card') ? 'text-sky-600' : 'text-muted-foreground'
                            )">
                                <Ticket class="w-3.5 h-3.5 mr-1.5" /> 卡密
                            </span>
                        </div>
                        <div
                            @click="emit('toggle-login-mode', 'account')"
                            :class="cn(
                                'flex items-center justify-center h-9 rounded-md border-2 transition-all cursor-pointer',
                                props.loginModeWarning === 'account' ? 'border-yellow-500 bg-yellow-500/20 shake-warning' :
                                    props.loginModes.includes('account') ? 'border-sky-500 bg-sky-500/10' : 'border-border/50 bg-background/70 hover:border-sky-500/20 hover:bg-background/90',
                                props.loginModeAnimation === 'account' ? (props.loginModes.includes('account') ? 'border-sweep-green' : 'border-sweep-red') : ''
                            )">
                            <span :class="cn(
                                'text-sm font-bold transition-colors flex items-center',
                                props.loginModeWarning === 'account' ? 'text-yellow-600' :
                                    props.loginModes.includes('account') ? 'text-sky-600' : 'text-muted-foreground'
                            )">
                                <UserCircle class="w-3.5 h-3.5 mr-1.5" /> 账密
                            </span>
                        </div>
                    </div>
                </div>
            </div>
        </CardContent>
    </Card>
</template>
