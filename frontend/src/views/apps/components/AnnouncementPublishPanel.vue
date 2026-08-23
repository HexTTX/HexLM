/******************************************************************************
 *  File: frontend/src/views/apps/components/AnnouncementPublishPanel.vue
 *  Description: Vue component AnnouncementPublishPanel for AnnouncementPublishPanel, with script setup and template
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
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Separator } from '@/components/ui/separator';
import { Textarea } from '@/components/ui/textarea';
import { cn } from '@/lib/utils';
import {
    Clock,
    Hourglass,
    Lightbulb,
    Loader2,
    MessageSquare,
    MousePointerClick,
    Send,
    Settings2,
} from 'lucide-vue-next';

type AnnouncementCategory = 'system' | 'user';
type AnnouncementTarget = 'all' | 'online' | 'vip' | 'version';
type SendMode = 'now' | 'scheduled' | 'trigger';
type TriggerType = 'login' | 'idle' | 'days';

interface AnnouncementForm {
    title: string;
    content: string;
    category: AnnouncementCategory;
    target: AnnouncementTarget;
    target_version: string;
    send_mode: SendMode;
    scheduled_at: string;
    trigger_type: TriggerType;
    trigger_value: number;
    idle_minutes: number;
}

interface CategoryOption {
    value: AnnouncementCategory;
    label: string;
    desc: string;
    icon: Component;
}

interface AnnouncementTemplate {
    name: string;
    title: string;
    content: string;
    category: AnnouncementCategory;
}

interface SelectOption<T extends string = string> {
    value: T;
    label: string;
}

interface TriggerOption extends SelectOption<TriggerType> {
    desc: string;
}

interface Props {
    form: AnnouncementForm;
    categoryOptions: CategoryOption[];
    templates: AnnouncementTemplate[];
    targetOptions: SelectOption<AnnouncementTarget>[];
    triggerOptions: TriggerOption[];
    sendModeAnimation: string;
    sending: boolean;
}

interface Emits {
    (e: 'update:form', value: AnnouncementForm): void;
    (e: 'open-template', template: AnnouncementTemplate): void;
    (e: 'show-help', section: 'content' | 'settings'): void;
    (e: 'switch-send-mode', mode: SendMode): void;
    (e: 'submit'): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();

const updateForm = <K extends keyof AnnouncementForm>(key: K, value: AnnouncementForm[K]) => {
    emit('update:form', { ...props.form, [key]: value });
};
</script>

<template>
    <div data-testid="announcement-publish-root" class="grid min-w-0 gap-3 lg:grid-cols-2 lg:gap-4">
        <Card class="app-content-panel min-w-0 overflow-hidden shadow-none border-muted/50">
            <CardHeader class="pb-2">
                <CardTitle class="text-base font-bold flex items-center justify-between">
                    <span class="flex items-center">
                        <MessageSquare class="w-4 h-4 mr-2 text-primary" /> 公告内容
                    </span>
                    <Lightbulb
                        @click="emit('show-help', 'content')"
                        class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer transition-colors"
                    />
                </CardTitle>
            </CardHeader>
            <CardContent class="space-y-4">
                <div class="space-y-2">
                    <p class="text-xs font-bold opacity-70 uppercase">公告分类</p>
                    <div class="grid grid-cols-2 gap-2">
                        <div
                            v-for="opt in props.categoryOptions"
                            :key="opt.value"
                            @click="updateForm('category', opt.value)"
                            :class="cn('flex items-center p-2.5 rounded-lg border cursor-pointer transition-all', props.form.category === opt.value ? 'border-primary bg-primary/5 text-primary' : 'border-border/50 bg-background/70 hover:border-primary/20 hover:bg-background/90')"
                        >
                            <component :is="opt.icon" :class="cn('w-4 h-4 mr-2 flex-shrink-0', props.form.category === opt.value ? 'text-primary' : 'text-muted-foreground')" />
                            <div class="flex-1 min-w-0">
                                <div class="text-xs font-bold">{{ opt.label }}</div>
                                <div class="text-[10px] text-muted-foreground truncate">{{ opt.desc }}</div>
                            </div>
                        </div>
                    </div>
                </div>

                <Separator />

                <div class="space-y-2">
                    <p class="text-xs font-bold opacity-70 uppercase">快捷模板</p>
                    <div class="flex flex-wrap gap-1.5 justify-center">
                        <Button
                            v-for="template in props.templates"
                            :key="template.name"
                            type="button"
                            variant="outline"
                            size="sm"
                            class="h-7 text-[11px] px-2.5"
                            @click="emit('open-template', template)"
                        >
                            {{ template.name }}
                        </Button>
                    </div>
                </div>

                <Separator />

                <div class="space-y-3">
                    <div class="space-y-1.5">
                        <Label for="announcement-title" class="text-xs font-bold opacity-70 uppercase">公告标题</Label>
                        <Input
                            id="announcement-title"
                            :model-value="props.form.title"
                            placeholder="输入公告标题..."
                            class="h-9"
                            @update:model-value="updateForm('title', String($event))"
                        />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="announcement-content" class="text-xs font-bold opacity-70 uppercase">公告内容</Label>
                        <Textarea
                            id="announcement-content"
                            :model-value="props.form.content"
                            placeholder="输入公告内容..."
                            class="min-h-[120px] resize-none"
                            @update:model-value="updateForm('content', String($event))"
                        />
                    </div>
                </div>
            </CardContent>
        </Card>

        <Card class="app-content-panel min-w-0 overflow-hidden shadow-none border-muted/50">
            <CardHeader class="pb-2">
                <CardTitle class="text-base font-bold flex items-center justify-between">
                    <span class="flex items-center">
                        <Settings2 class="w-4 h-4 mr-2 text-primary" /> 发送设置
                    </span>
                    <Lightbulb
                        @click="emit('show-help', 'settings')"
                        class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer transition-colors"
                    />
                </CardTitle>
            </CardHeader>
            <CardContent class="space-y-4">
                <div data-testid="announcement-target-grid" class="grid gap-2 sm:grid-cols-2 sm:gap-3">
                    <div class="space-y-1.5">
                        <Label for="announcement-target" class="text-xs font-bold opacity-70 uppercase">发送对象</Label>
                        <Select aria-label="发送对象" :model-value="props.form.target" @update:model-value="updateForm('target', $event as AnnouncementTarget)">
                            <SelectTrigger id="announcement-target" aria-label="发送对象" class="h-9">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="opt in props.targetOptions" :key="opt.value" :value="opt.value">
                                    {{ opt.label }}
                                </SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                    <div v-if="props.form.target === 'version'" class="space-y-1.5">
                        <Label for="announcement-target-version" class="text-xs font-bold opacity-70 uppercase">指定版本</Label>
                        <Input
                            id="announcement-target-version"
                            :model-value="props.form.target_version"
                            placeholder="如 1.0.0"
                            class="h-9 font-mono"
                            @update:model-value="updateForm('target_version', String($event))"
                        />
                    </div>
                </div>

                <Separator />

                <div class="space-y-3">
                    <p class="text-xs font-bold opacity-70 uppercase">发送方式</p>
                    <div data-testid="announcement-send-mode-grid" class="grid grid-cols-3 gap-1.5 sm:gap-2">
                        <div
                            @click="emit('switch-send-mode', 'now')"
                            data-testid="announcement-send-mode-option"
                            :class="cn('flex min-w-0 items-center justify-center rounded-lg border cursor-pointer transition-all px-1.5 py-2 sm:px-2.5', props.form.send_mode === 'now' ? 'border-primary bg-primary/5 text-primary' : 'border-border/50 bg-background/70 hover:border-primary/20 hover:bg-background/90', props.sendModeAnimation === 'now' ? 'border-sweep-green' : '')"
                        >
                            <Send :class="cn('w-3.5 h-3.5 mr-1 shrink-0 sm:w-4 sm:h-4 sm:mr-2', props.form.send_mode === 'now' ? 'text-primary' : 'text-muted-foreground')" />
                            <span class="min-w-0 truncate text-[11px] font-bold sm:text-xs">立即发送</span>
                        </div>
                        <div
                            @click="emit('switch-send-mode', 'scheduled')"
                            data-testid="announcement-send-mode-option"
                            :class="cn('flex min-w-0 items-center justify-center rounded-lg border cursor-pointer transition-all px-1.5 py-2 sm:px-2.5', props.form.send_mode === 'scheduled' ? 'border-primary bg-primary/5 text-primary' : 'border-border/50 bg-background/70 hover:border-primary/20 hover:bg-background/90', props.sendModeAnimation === 'scheduled' ? 'border-sweep-green' : '')"
                        >
                            <Clock :class="cn('w-3.5 h-3.5 mr-1 shrink-0 sm:w-4 sm:h-4 sm:mr-2', props.form.send_mode === 'scheduled' ? 'text-primary' : 'text-muted-foreground')" />
                            <span class="min-w-0 truncate text-[11px] font-bold sm:text-xs">定时发送</span>
                        </div>
                        <div
                            @click="emit('switch-send-mode', 'trigger')"
                            data-testid="announcement-send-mode-option"
                            :class="cn('flex min-w-0 items-center justify-center rounded-lg border cursor-pointer transition-all px-1.5 py-2 sm:px-2.5', props.form.send_mode === 'trigger' ? 'border-primary bg-primary/5 text-primary' : 'border-border/50 bg-background/70 hover:border-primary/20 hover:bg-background/90', props.sendModeAnimation === 'trigger' ? 'border-sweep-green' : '')"
                        >
                            <MousePointerClick :class="cn('w-3.5 h-3.5 mr-1 shrink-0 sm:w-4 sm:h-4 sm:mr-2', props.form.send_mode === 'trigger' ? 'text-primary' : 'text-muted-foreground')" />
                            <span class="min-w-0 truncate text-[11px] font-bold sm:text-xs">触发发送</span>
                        </div>
                    </div>

                    <div v-if="props.form.send_mode === 'scheduled'" class="rounded-lg border border-border/50 bg-background/70 p-3">
                        <Label for="announcement-scheduled-at" class="text-xs font-bold text-muted-foreground">发送时间</Label>
                        <Input
                            id="announcement-scheduled-at"
                            type="datetime-local"
                            :model-value="props.form.scheduled_at"
                            class="h-9 mt-2"
                            @update:model-value="updateForm('scheduled_at', String($event))"
                        />
                    </div>

                    <div v-if="props.form.send_mode === 'trigger'" class="space-y-3 rounded-lg border border-border/50 bg-background/70 p-3">
                        <div class="space-y-1.5">
                            <Label for="announcement-trigger-type" class="text-xs font-bold text-muted-foreground">触发条件</Label>
                            <Select aria-label="触发条件" :model-value="props.form.trigger_type" @update:model-value="updateForm('trigger_type', $event as TriggerType)">
                                <SelectTrigger id="announcement-trigger-type" aria-label="触发条件" class="h-9">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="opt in props.triggerOptions" :key="opt.value" :value="opt.value">
                                        <div>
                                            <span class="font-medium">{{ opt.label }}</span>
                                            <span class="text-muted-foreground text-xs ml-2">{{ opt.desc }}</span>
                                        </div>
                                    </SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div v-if="props.form.trigger_type === 'idle'" class="space-y-1.5">
                            <Label for="announcement-idle-minutes" class="text-xs font-bold text-muted-foreground flex items-center">
                                <Hourglass class="w-3 h-3 mr-1" /> 空闲时长（分钟）
                            </Label>
                            <Input
                                id="announcement-idle-minutes"
                                type="number"
                                :model-value="props.form.idle_minutes"
                                data-testid="announcement-trigger-number"
                                class="h-9 w-full sm:w-24"
                                min="1"
                                @update:model-value="updateForm('idle_minutes', Number($event))"
                            />
                            <p class="text-[10px] text-muted-foreground">用户无操作超过此时长后推送</p>
                        </div>
                        <div v-if="props.form.trigger_type === 'days'" class="space-y-1.5">
                            <Label for="announcement-trigger-value" class="text-xs font-bold text-muted-foreground">连续使用天数</Label>
                            <Input
                                id="announcement-trigger-value"
                                type="number"
                                :model-value="props.form.trigger_value"
                                data-testid="announcement-trigger-number"
                                class="h-9 w-full sm:w-24"
                                @update:model-value="updateForm('trigger_value', Number($event))"
                            />
                        </div>
                    </div>
                </div>

                <Button @click="emit('submit')" :disabled="props.sending" class="w-full h-10 text-sm font-bold">
                    <Loader2 v-if="props.sending" class="mr-2 h-4 w-4 animate-spin" />
                    <Send v-else class="mr-2 h-4 w-4" />
                    {{ props.form.send_mode === 'now' ? '立即发送' : (props.form.send_mode === 'scheduled' ? '设置定时' : '创建触发规则') }}
                </Button>
            </CardContent>
        </Card>
    </div>
</template>
