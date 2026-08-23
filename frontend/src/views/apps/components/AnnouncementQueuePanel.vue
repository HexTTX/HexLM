/******************************************************************************
 *  File: frontend/src/views/apps/components/AnnouncementQueuePanel.vue
 *  Description: Vue component AnnouncementQueuePanel for AnnouncementQueuePanel, with script setup and template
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
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { cn } from '@/lib/utils';
import { formatDateTime } from '@/utils/formatters';
import {
    AlertCircle,
    Calendar,
    CheckCircle2,
    Clock,
    Lightbulb,
    ListTodo,
    Pause,
    Play,
    RefreshCw,
    Rocket,
    Timer,
    Users,
    X,
} from 'lucide-vue-next';

type ScheduledTaskStatus = 'pending' | 'sending' | 'completed' | 'failed' | 'paused';

interface ScheduledTask {
    id: string;
    title: string;
    content: string;
    category?: 'system' | 'user';
    target: string;
    scheduled_at: string;
    status: ScheduledTaskStatus;
    progress: number;
    created_at: string;
}

interface TaskStats {
    total: number;
    pending: number;
    sending: number;
    completed: number;
    failed: number;
}

interface Countdown {
    expired: boolean;
    text: string;
    days: number;
    hours: number;
    minutes: number;
    seconds: number;
}

interface Props {
    tasks: ScheduledTask[];
    loading: boolean;
    error: string;
    stats: TaskStats;
    getCountdown: (scheduledAt: string) => Countdown;
}

interface Emits {
    (e: 'refresh'): void;
    (e: 'retry-load'): void;
    (e: 'show-help'): void;
    (e: 'send-now', task: ScheduledTask): void;
    (e: 'pause-task', task: ScheduledTask): void;
    (e: 'retry-task', task: ScheduledTask): void;
    (e: 'cancel-task', task: ScheduledTask): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();

const taskStatusConfig = {
    pending: { label: '等待中', icon: Timer, color: 'text-amber-500', bg: 'bg-amber-500/10' },
    sending: { label: '发送中', icon: Rocket, color: 'text-blue-500', bg: 'bg-blue-500/10' },
    completed: { label: '已完成', icon: CheckCircle2, color: 'text-green-500', bg: 'bg-green-500/10' },
    failed: { label: '失败', icon: AlertCircle, color: 'text-red-500', bg: 'bg-red-500/10' },
    paused: { label: '已暂停', icon: Pause, color: 'text-muted-foreground', bg: 'bg-muted' },
};

const getCategoryLabel = (category: string) => {
    if (category === 'system') return '系统公告';
    if (category === 'user') return '用户公告';
    return category;
};
</script>

<template>
    <Card class="app-content-panel shadow-none border-muted/50">
        <CardHeader class="pb-2">
            <div data-testid="announcement-queue-header" class="flex items-center justify-between gap-2">
                <CardTitle data-testid="announcement-queue-title" class="min-w-0 truncate text-base font-bold flex items-center">
                    <ListTodo class="w-4 h-4 mr-2 text-primary" /> 定时任务队列
                </CardTitle>
                <Lightbulb
                    class="w-4 h-4 shrink-0 text-amber-400/60 hover:text-amber-400 cursor-pointer transition-colors"
                    @click="emit('show-help')"
                />
            </div>
        </CardHeader>
        <CardContent>
            <div data-testid="announcement-queue-toolbar" class="flex items-center justify-between gap-2 mb-3 rounded-lg border border-border/40 bg-background/45 px-3 py-2">
                <div data-testid="announcement-queue-stats" class="flex min-w-0 items-center gap-3 text-xs">
                    <span class="flex items-center text-amber-500">
                        <Timer class="w-3 h-3 mr-1" /> {{ props.stats.pending }}
                    </span>
                    <span class="flex items-center text-blue-500">
                        <Rocket class="w-3 h-3 mr-1" /> {{ props.stats.sending }}
                    </span>
                    <span class="flex items-center text-green-500">
                        <CheckCircle2 class="w-3 h-3 mr-1" /> {{ props.stats.completed }}
                    </span>
                    <span v-if="props.stats.failed > 0" class="flex items-center text-red-500">
                        <AlertCircle class="w-3 h-3 mr-1" /> {{ props.stats.failed }}
                    </span>
                </div>
                <Button variant="outline" size="sm" class="h-8 shrink-0 text-xs" :disabled="props.loading" @click="emit('refresh')">
                    <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': props.loading }" />
                    刷新队列
                </Button>
            </div>

            <div v-if="props.error && props.tasks.length > 0" class="mb-3">
                <StaleDataAlert
                    embedded
                    title="当前显示的是上次成功加载的任务队列"
                    :message="props.error"
                    @retry="emit('retry-load')"
                />
            </div>

            <ListLoadingState v-if="props.loading && props.tasks.length === 0" message="加载任务队列中..." />
            <ListErrorState
                v-else-if="props.error && props.tasks.length === 0"
                embedded
                title="任务队列暂时不可用"
                :message="props.error"
                @retry="emit('retry-load')"
            />
            <ListEmptyState v-else-if="props.tasks.length === 0" :icon="ListTodo" message="暂无定时任务" compact />
            <div v-else class="space-y-3">
                <div
                    v-for="task in props.tasks"
                    :key="task.id"
                    :class="cn('p-4 rounded-lg border transition-all', task.status === 'sending' ? 'border-blue-500/30 bg-blue-500/5' : task.status === 'completed' ? 'border-green-500/30 bg-green-500/5' : task.status === 'failed' ? 'border-red-500/30 bg-red-500/5' : 'border-border/50 bg-background/70 hover:border-primary/20 hover:bg-background/90')"
                >
                    <div data-testid="announcement-task-card-layout" class="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                        <div class="flex-1 min-w-0">
                            <div data-testid="announcement-task-title-row" class="flex flex-wrap items-center gap-1.5">
                                <component :is="taskStatusConfig[task.status].icon" :class="cn('w-4 h-4 shrink-0', taskStatusConfig[task.status].color)" />
                                <h4 class="min-w-0 flex-1 truncate text-sm font-bold sm:flex-none">{{ task.title }}</h4>
                                <Badge :class="cn('text-[10px] h-5', taskStatusConfig[task.status].bg, taskStatusConfig[task.status].color)">
                                    {{ taskStatusConfig[task.status].label }}
                                </Badge>
                                <Badge data-testid="announcement-task-category" variant="outline" class="ml-auto h-5 text-[10px] sm:ml-0">{{ getCategoryLabel(task.category || 'user') }}</Badge>
                            </div>

                            <div data-testid="announcement-task-content-row" class="mt-1.5 flex min-w-0 items-center justify-between gap-2">
                                <p class="min-w-0 flex-1 truncate text-xs text-muted-foreground">{{ task.content }}</p>
                                <span data-testid="announcement-task-mobile-target" class="shrink-0 text-[10px] text-muted-foreground sm:hidden">{{ task.target }}</span>
                            </div>

                            <div class="mt-3 space-y-2">
                                <div v-if="task.status === 'pending' || task.status === 'paused'" data-testid="announcement-task-timing-row" class="flex items-center justify-between gap-1.5 sm:flex-wrap sm:justify-start sm:gap-2">
                                    <span data-testid="announcement-task-scheduled-at" class="order-1 text-[10px] text-muted-foreground sm:order-2">
                                        <span class="hidden sm:inline">@ </span>{{ formatDateTime(task.scheduled_at) }}
                                    </span>
                                    <span data-testid="announcement-task-countdown" class="order-2 flex items-center gap-1.5 sm:order-1">
                                        <Clock :class="cn('h-3.5 w-3.5', props.getCountdown(task.scheduled_at).expired ? 'text-red-500' : 'text-primary')" />
                                        <span class="font-mono text-xs font-bold" :class="props.getCountdown(task.scheduled_at).expired ? 'text-red-500' : 'text-foreground'">
                                            {{ props.getCountdown(task.scheduled_at).text }}
                                        </span>
                                    </span>
                                </div>

                                <div v-if="task.status === 'sending'" class="space-y-1">
                                    <div class="flex items-center justify-between text-xs">
                                        <span class="text-muted-foreground">发送进度</span>
                                        <span class="font-mono font-bold text-blue-500">{{ Math.round(task.progress) }}%</span>
                                    </div>
                                    <div class="h-1.5 rounded-full bg-muted overflow-hidden">
                                        <div class="h-full bg-blue-500 rounded-full transition-all duration-300" :style="{ width: task.progress + '%' }"></div>
                                    </div>
                                </div>

                                <div v-if="task.status === 'completed'" class="flex items-center text-xs text-green-600">
                                    <CheckCircle2 class="w-3.5 h-3.5 mr-1" /> 任务执行成功
                                </div>
                                <div v-if="task.status === 'failed'" class="flex items-center text-xs text-red-500">
                                    <AlertCircle class="w-3.5 h-3.5 mr-1" /> 发送失败，进度 {{ Math.round(task.progress) }}%
                                </div>
                            </div>

                            <div data-testid="announcement-task-meta" class="mt-2 hidden gap-4 text-[10px] text-muted-foreground sm:flex sm:items-center">
                                <span class="flex items-center"><Calendar class="w-3 h-3 mr-1" /> {{ formatDateTime(task.created_at) }}</span>
                                <span class="flex items-center"><Users class="w-3 h-3 mr-1" /> {{ task.target }}</span>
                            </div>
                        </div>

                        <div data-testid="announcement-task-actions" class="grid grid-cols-3 gap-1 sm:flex sm:items-center sm:space-x-1 sm:ml-4">
                            <TooltipButton
                                v-if="task.status === 'pending' || task.status === 'paused'"
                                label="立即发送"
                                variant="ghost"
                                size="icon"
                                class="h-8 w-full text-primary hover:text-primary sm:w-8"
                                @click="emit('send-now', task)"
                            >
                                <Play class="w-4 h-4" />
                            </TooltipButton>

                            <TooltipButton
                                v-if="task.status === 'pending' || task.status === 'paused'"
                                :label="task.status === 'pending' ? '暂停任务' : '恢复任务'"
                                variant="ghost"
                                size="icon"
                                class="h-8 w-full text-muted-foreground sm:w-8"
                                @click="emit('pause-task', task)"
                            >
                                <Pause v-if="task.status === 'pending'" class="w-4 h-4" />
                                <Play v-else class="w-4 h-4" />
                            </TooltipButton>

                            <TooltipButton
                                v-if="task.status === 'failed'"
                                label="重试任务"
                                variant="ghost"
                                size="icon"
                                class="h-8 w-full text-amber-500 hover:text-amber-600 sm:w-8"
                                @click="emit('retry-task', task)"
                            >
                                <RefreshCw class="w-4 h-4" />
                            </TooltipButton>

                            <TooltipButton
                                v-if="task.status !== 'sending'"
                                label="取消任务"
                                variant="ghost"
                                size="icon"
                                class="h-8 w-full text-muted-foreground hover:text-destructive sm:w-8"
                                @click="emit('cancel-task', task)"
                            >
                                <X class="w-4 h-4" />
                            </TooltipButton>
                        </div>
                    </div>
                </div>
            </div>
        </CardContent>
    </Card>
</template>
