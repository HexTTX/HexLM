/******************************************************************************
 *  File: frontend/src/views/apps/components/AppDeviceSecurityCard.vue
 *  Description: Vue component AppDeviceSecurityCard for AppDeviceSecurityCard, with script setup and template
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
import { Clock, Fingerprint, Lightbulb, Lock, ShieldCheck, Users } from 'lucide-vue-next';

type SweepAnimation = 'none' | 'enabled' | 'disabled';

interface CaptchaOption {
    value: string;
    label: string;
}

interface Props {
    captchaOptions: CaptchaOption[];
    captchaScenes: string[];
    captchaAnimation: string;
    allowRegisterChecked: boolean;
    bindDeviceChecked: boolean;
    bindDeviceAnimation: SweepAnimation;
    expiredLoginChecked: boolean;
    expiredLoginAnimation: SweepAnimation;
    allowRegisterAnimation: SweepAnimation;
    adaptiveHeartbeatChecked: boolean;
    adaptiveHeartbeatAnimation: SweepAnimation;
    heartbeatInterval?: number;
    minHeartbeat?: number;
    maxHeartbeat?: number;
    allowMultiInstance?: boolean;
    allowMultiDevice?: boolean;
    maxInstances?: number;
    maxDevices?: number;
    maxInstancesDisabled: boolean;
    maxDevicesDisabled: boolean;
    multiInstanceAnimation: SweepAnimation;
    multiDeviceAnimation: SweepAnimation;
}

interface Emits {
    (e: 'show-help'): void;
    (e: 'toggle-captcha', value: string): void;
    (e: 'toggle-bind-device', value: boolean): void;
    (e: 'toggle-expired-login', value: boolean): void;
    (e: 'toggle-allow-register', value: boolean): void;
    (e: 'toggle-adaptive-heartbeat', value: boolean): void;
    (e: 'update:heartbeatInterval', value: number): void;
    (e: 'update:minHeartbeat', value: number): void;
    (e: 'update:maxHeartbeat', value: number): void;
    (e: 'toggle-multi-instance', value: boolean): void;
    (e: 'update:maxInstances', value: number): void;
    (e: 'toggle-multi-device', value: boolean): void;
    (e: 'update:maxDevices', value: number): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();
</script>

<template>
    <Card class="app-content-panel min-w-0 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <Fingerprint class="w-5 h-5 mr-2 text-primary" /> 设备安全
                </span>
                <Lightbulb @click="emit('show-help')" class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer transition-colors" />
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-4 pt-1">
            <div class="p-3 rounded-lg border">
                <div class="flex items-center justify-between mb-2">
                    <span class="text-[10px] font-bold text-sky-700 uppercase tracking-wider flex items-center">
                        <ShieldCheck class="w-3 h-3 mr-1.5" /> 验证场景
                    </span>
                    <span class="text-[9px] text-muted-foreground">开启后需发送验证码</span>
                </div>
                <div class="grid grid-cols-2 md:grid-cols-4 gap-2">
                    <div
                        v-for="opt in props.captchaOptions"
                        :key="opt.value"
                        @click="opt.value === 'register' && !props.allowRegisterChecked ? null : emit('toggle-captcha', opt.value)"
                        :class="cn(
                            'flex items-center justify-center px-2 h-9 rounded-md border-2 transition-all relative',
                            opt.value === 'register' && !props.allowRegisterChecked ? 'border-border/40 bg-background/50 cursor-not-allowed' : 'cursor-pointer',
                            props.captchaScenes.includes(opt.value) && !(opt.value === 'register' && !props.allowRegisterChecked)
                                ? 'border-sky-500 bg-sky-500/10'
                                : 'border-border/50 bg-background/70 hover:border-sky-500/20 hover:bg-background/90',
                            props.captchaAnimation === opt.value ? (props.captchaScenes.includes(opt.value) ? 'border-sweep-green' : 'border-sweep-red') : '',
                            opt.value === 'register' && !props.allowRegisterChecked ? 'opacity-50' : ''
                        )">
                        <span :class="cn(
                            'text-xs font-bold transition-colors',
                            props.captchaScenes.includes(opt.value) && !(opt.value === 'register' && !props.allowRegisterChecked)
                                ? 'text-sky-600'
                                : 'text-muted-foreground'
                        )">{{ opt.label }}</span>
                        <div
                            v-if="opt.value === 'register' && !props.allowRegisterChecked"
                            class="absolute inset-0 flex items-center justify-center bg-background/80 rounded-md">
                            <span class="text-[8px] text-muted-foreground text-center px-1">不允许注册</span>
                        </div>
                    </div>
                </div>
            </div>

            <div class="p-3 rounded-lg border">
                <div class="flex items-center justify-between mb-2">
                    <span class="text-[10px] font-bold text-indigo-700 uppercase tracking-wider flex items-center">
                        <Lock class="w-3 h-3 mr-1.5" /> 登录控制
                    </span>
                </div>
                <div data-testid="device-security-login-grid" class="grid grid-cols-2 md:grid-cols-3 gap-2">
                    <div
                        @click="emit('toggle-bind-device', !props.bindDeviceChecked)"
                        :class="cn(
                            'flex items-center justify-center px-2 h-9 rounded-md border-2 transition-all cursor-pointer',
                            props.bindDeviceChecked ? 'border-indigo-500 bg-indigo-500/10' : 'border-border/50 bg-background/70 hover:border-indigo-500/20 hover:bg-background/90',
                            props.bindDeviceAnimation === 'enabled' ? 'border-sweep-green' : '',
                            props.bindDeviceAnimation === 'disabled' ? 'border-sweep-red' : ''
                        )">
                        <span :class="cn('text-xs font-bold transition-colors', props.bindDeviceChecked ? 'text-indigo-600' : 'text-muted-foreground')">绑定机器</span>
                    </div>
                    <div
                        @click="emit('toggle-expired-login', !props.expiredLoginChecked)"
                        :class="cn(
                            'flex items-center justify-center px-2 h-9 rounded-md border-2 transition-all cursor-pointer',
                            props.expiredLoginChecked ? 'border-indigo-500 bg-indigo-500/10' : 'border-border/50 bg-background/70 hover:border-indigo-500/20 hover:bg-background/90',
                            props.expiredLoginAnimation === 'enabled' ? 'border-sweep-green' : '',
                            props.expiredLoginAnimation === 'disabled' ? 'border-sweep-red' : ''
                        )">
                        <span :class="cn('text-xs font-bold transition-colors', props.expiredLoginChecked ? 'text-indigo-600' : 'text-muted-foreground')">逾期可登</span>
                    </div>
                    <div
                        data-testid="device-security-allow-register"
                        @click="emit('toggle-allow-register', !props.allowRegisterChecked)"
                        :class="cn(
                            'col-span-2 md:col-span-1 flex items-center justify-center px-2 h-9 rounded-md border-2 transition-all cursor-pointer',
                            props.allowRegisterChecked ? 'border-indigo-500 bg-indigo-500/10' : 'border-border/50 bg-background/70 hover:border-indigo-500/20 hover:bg-background/90',
                            props.allowRegisterAnimation === 'enabled' ? 'border-sweep-green' : '',
                            props.allowRegisterAnimation === 'disabled' ? 'border-sweep-red' : ''
                        )">
                        <span :class="cn('text-xs font-bold transition-colors', props.allowRegisterChecked ? 'text-indigo-600' : 'text-muted-foreground')">允许注册</span>
                    </div>
                </div>
            </div>

            <div data-testid="device-security-advanced-grid" class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div data-testid="device-security-heartbeat-card" class="min-w-0 p-3 rounded-lg border">
                    <div class="flex items-center justify-between mb-2">
                        <span class="text-[10px] font-bold text-violet-700 uppercase tracking-wider flex items-center">
                            <Clock class="w-3 h-3 mr-1.5" /> 心跳配置
                        </span>
                    </div>
                    <div class="grid grid-cols-2 gap-2">
                        <div class="space-y-1 relative">
                            <Label for="device-heartbeat-interval" class="text-[9px] font-bold text-muted-foreground uppercase">心跳间隙 (秒)</Label>
                            <div v-if="props.adaptiveHeartbeatChecked" class="absolute inset-0 top-4 flex items-center justify-center bg-background/80 rounded-md z-10">
                                <span class="text-[10px] text-violet-600 font-medium text-center px-1">自适应模式<br/>动态调整</span>
                            </div>
                            <Input id="device-heartbeat-interval" type="number" :model-value="props.heartbeatInterval" class="h-8 text-sm" :disabled="props.adaptiveHeartbeatChecked" @update:model-value="emit('update:heartbeatInterval', Number($event))" />
                        </div>
                        <div
                            @click="emit('toggle-adaptive-heartbeat', !props.adaptiveHeartbeatChecked)"
                            :class="cn(
                                'flex items-center justify-center px-2 h-8 rounded-md border-2 transition-all cursor-pointer mt-auto',
                                props.adaptiveHeartbeatChecked ? 'border-violet-500 bg-violet-500/10' : 'border-border/50 bg-background/70 hover:border-violet-500/20 hover:bg-background/90',
                                props.adaptiveHeartbeatAnimation === 'enabled' ? 'border-sweep-green' : '',
                                props.adaptiveHeartbeatAnimation === 'disabled' ? 'border-sweep-red' : ''
                            )">
                            <span :class="cn('whitespace-nowrap text-xs sm:text-sm font-bold transition-colors', props.adaptiveHeartbeatChecked ? 'text-violet-600' : 'text-muted-foreground')">自适应心跳</span>
                        </div>
                    </div>
                    <div class="grid grid-cols-2 gap-2 mt-2">
                        <div class="space-y-1">
                            <Label for="device-heartbeat-min" class="text-[9px] font-bold text-muted-foreground uppercase">最小阈值 (秒)</Label>
                            <div :class="['rounded-md', props.adaptiveHeartbeatAnimation === 'enabled' ? 'border-sweep-green' : '', props.adaptiveHeartbeatAnimation === 'disabled' ? 'border-sweep-red' : '']">
                                <Input id="device-heartbeat-min" type="number" :model-value="props.minHeartbeat" placeholder="30" class="h-8 text-sm" :disabled="!props.adaptiveHeartbeatChecked" @update:model-value="emit('update:minHeartbeat', Number($event))" />
                            </div>
                        </div>
                        <div class="space-y-1">
                            <Label for="device-heartbeat-max" class="text-[9px] font-bold text-muted-foreground uppercase">最大阈值 (秒)</Label>
                            <div :class="['rounded-md', props.adaptiveHeartbeatAnimation === 'enabled' ? 'border-sweep-green' : '', props.adaptiveHeartbeatAnimation === 'disabled' ? 'border-sweep-red' : '']">
                                <Input id="device-heartbeat-max" type="number" :model-value="props.maxHeartbeat" placeholder="300" class="h-8 text-sm" :disabled="!props.adaptiveHeartbeatChecked" @update:model-value="emit('update:maxHeartbeat', Number($event))" />
                            </div>
                        </div>
                    </div>
                </div>

                <div data-testid="device-security-concurrency-card" class="min-w-0 p-3 rounded-lg border">
                    <div class="flex items-center justify-between mb-2">
                        <span class="text-[10px] font-bold text-rose-700 uppercase tracking-wider flex items-center">
                            <Users class="w-3 h-3 mr-1.5" /> 并发会话
                        </span>
                    </div>
                    <div class="grid grid-cols-2 gap-2">
                        <div class="space-y-1">
                            <Label for="device-max-instances" class="text-[9px] font-bold text-muted-foreground uppercase">最大实例数</Label>
                            <Input id="device-max-instances" type="number" :model-value="props.maxInstances" class="h-9 text-sm font-mono" min="1" placeholder="1=单实例" :disabled="props.maxInstancesDisabled" @update:model-value="emit('update:maxInstances', Number($event))" />
                        </div>
                        <div class="space-y-1">
                            <span class="text-[9px] font-bold text-muted-foreground uppercase invisible">占位</span>
                            <div
                                @click="emit('toggle-multi-instance', !props.allowMultiInstance)"
                                :class="cn(
                                    'flex items-center justify-center px-2 h-9 rounded-md border-2 transition-all cursor-pointer',
                                    props.allowMultiInstance ? 'border-rose-500 bg-rose-500/10' : 'border-border/50 bg-background/70 hover:border-rose-500/20 hover:bg-background/90',
                                    props.multiInstanceAnimation === 'enabled' ? 'border-sweep-green' : '',
                                    props.multiInstanceAnimation === 'disabled' ? 'border-sweep-red' : ''
                                )">
                                <span :class="cn('whitespace-nowrap text-xs sm:text-sm font-bold transition-colors', props.allowMultiInstance ? 'text-rose-600' : 'text-muted-foreground')">允许多开</span>
                            </div>
                        </div>
                    </div>
                    <div class="grid grid-cols-2 gap-2 mt-2">
                        <div class="space-y-1">
                            <Label for="device-max-devices" class="text-[9px] font-bold text-muted-foreground uppercase">最大设备数</Label>
                            <Input id="device-max-devices" type="number" :model-value="props.maxDevices" class="h-9 text-sm font-mono" min="1" placeholder="1=单设备" :disabled="props.maxDevicesDisabled" @update:model-value="emit('update:maxDevices', Number($event))" />
                        </div>
                        <div class="space-y-1">
                            <span class="text-[9px] font-bold text-muted-foreground uppercase invisible">占位</span>
                            <div
                                @click="emit('toggle-multi-device', !props.allowMultiDevice)"
                                :class="cn(
                                    'flex items-center justify-center px-2 h-9 rounded-md border-2 transition-all cursor-pointer',
                                    props.allowMultiDevice ? 'border-rose-500 bg-rose-500/10' : 'border-border/50 bg-background/70 hover:border-rose-500/20 hover:bg-background/90',
                                    props.multiDeviceAnimation === 'enabled' ? 'border-sweep-green' : '',
                                    props.multiDeviceAnimation === 'disabled' ? 'border-sweep-red' : ''
                                )">
                                <span :class="cn('whitespace-nowrap text-xs sm:text-sm font-bold transition-colors', props.allowMultiDevice ? 'text-rose-600' : 'text-muted-foreground')">允许多机</span>
                            </div>
                        </div>
                    </div>
                </div>
            </div>
        </CardContent>
    </Card>
</template>
