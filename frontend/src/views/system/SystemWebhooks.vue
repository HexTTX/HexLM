<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { cn } from '@/lib/utils';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import {
    Activity,
    BellRing,
    Bot,
    ClipboardList,
    ExternalLink,
    MessageCircle,
    MessageSquare,
    Plus,
    Radio,
    RefreshCw,
    RotateCcw,
    Send,
    Settings2,
    ShieldAlert,
    Smartphone,
    Webhook,
} from 'lucide-vue-next';
import type { Component } from 'vue';

type WebhookProvider = 'telegram' | 'dingtalk' | 'wecom' | 'feishu' | 'discord' | 'bark' | 'generic';
type WebhookStatus = 'active' | 'inactive';
type DeliveryStatus = 'success' | 'failed' | 'retrying';

interface WebhookChannel {
    id: string;
    name: string;
    provider: WebhookProvider;
    providerLabel: string;
    icon: Component;
    status: WebhookStatus;
    minLevel: 'info' | 'warning' | 'critical';
    eventTypes: string[];
    endpointLabel: string;
    configSummary: string[];
    successRate: number;
    lastDelivery: string;
    pending: number;
}

interface DeliveryLog {
    id: string;
    channel: string;
    eventType: string;
    level: 'info' | 'warning' | 'critical';
    status: DeliveryStatus;
    attempts: number;
    time: string;
}

interface RawWebhookChannel {
    channel_id: string;
    name: string;
    provider: WebhookProvider;
    enabled: boolean;
    status: WebhookStatus;
    min_level: 'info' | 'warning' | 'critical';
    event_types?: string;
    config?: string;
    updated_at?: string;
    last_test_at?: string;
}

interface RawWebhookDelivery {
    delivery_id: string;
    channel_id: string;
    event_type: string;
    level: 'info' | 'warning' | 'critical';
    status: DeliveryStatus;
    attempts: number;
    created_at?: string;
}

const channels = ref<WebhookChannel[]>([]);
const deliveryLogs = ref<DeliveryLog[]>([]);
const loading = ref(false);
const loadError = ref('');
const hasLoaded = ref(false);

const selectedChannelId = ref(channels.value[0]?.id ?? '');
const selectedChannel = computed(() => channels.value.find(channel => channel.id === selectedChannelId.value) ?? channels.value[0]);
const activeChannels = computed(() => channels.value.filter(channel => channel.status === 'active').length);
const pendingDeliveries = computed(() => channels.value.reduce((total, channel) => total + channel.pending, 0));
const failedDeliveries = computed(() => deliveryLogs.value.filter(log => log.status === 'failed').length);
const avgSuccessRate = computed(() => {
    const active = channels.value.filter(channel => channel.status === 'active');
    if (active.length === 0) return 0;
    return active.reduce((total, channel) => total + channel.successRate, 0) / active.length;
});

const hasStaleData = computed(() => Boolean(loadError.value && hasLoaded.value && channels.value.length > 0));

const providerPalette: Record<WebhookProvider, string> = {
    telegram: 'border-sky-500/30 bg-sky-500/10 text-sky-600 dark:text-sky-300',
    dingtalk: 'border-blue-500/30 bg-blue-500/10 text-blue-600 dark:text-blue-300',
    wecom: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-300',
    feishu: 'border-cyan-500/30 bg-cyan-500/10 text-cyan-600 dark:text-cyan-300',
    discord: 'border-indigo-500/30 bg-indigo-500/10 text-indigo-600 dark:text-indigo-300',
    bark: 'border-rose-500/30 bg-rose-500/10 text-rose-600 dark:text-rose-300',
    generic: 'border-zinc-500/30 bg-zinc-500/10 text-zinc-600 dark:text-zinc-300',
};

const providerMeta: Record<WebhookProvider, { label: string; icon: Component; fallbackEndpoint: string }> = {
    telegram: { label: 'Telegram', icon: Bot, fallbackEndpoint: 'api.telegram.org/bot***/sendMessage' },
    dingtalk: { label: '钉钉', icon: MessageCircle, fallbackEndpoint: 'oapi.dingtalk.com/robot/send' },
    wecom: { label: '企业微信', icon: MessageSquare, fallbackEndpoint: 'qyapi.weixin.qq.com/cgi-bin/webhook' },
    feishu: { label: '飞书', icon: Send, fallbackEndpoint: 'open.feishu.cn/open-apis/bot' },
    discord: { label: 'Discord', icon: Radio, fallbackEndpoint: 'discord.com/api/webhooks' },
    bark: { label: 'Bark', icon: Smartphone, fallbackEndpoint: 'Bark 服务器 / device key' },
    generic: { label: '通用 Webhook', icon: Webhook, fallbackEndpoint: 'https://hooks.example' },
};

const statusText: Record<WebhookStatus, string> = {
    active: '启用',
    inactive: '停用',
};

const deliveryStatusText: Record<DeliveryStatus, string> = {
    success: '成功',
    failed: '失败',
    retrying: '重试中',
};

function selectChannel(channel: WebhookChannel) {
    selectedChannelId.value = channel.id;
}

async function loadWebhooks() {
    loading.value = true;
    loadError.value = '';
    try {
        const [channelRes, deliveryRes] = await Promise.all([
            api.get('/system/webhooks'),
            api.get('/system/webhook-deliveries'),
        ]);
        channels.value = normalizeWebhookChannels(channelRes.data?.items ?? []);
        deliveryLogs.value = normalizeWebhookDeliveries(deliveryRes.data?.items ?? [], channels.value);
        if (!channels.value.some(channel => channel.id === selectedChannelId.value)) {
            selectedChannelId.value = channels.value[0]?.id ?? '';
        }
        hasLoaded.value = true;
    } catch (error) {
        loadError.value = getErrorMessage(error, '网络钩子暂时不可用');
    } finally {
        loading.value = false;
    }
}

function normalizeWebhookChannels(items: RawWebhookChannel[]): WebhookChannel[] {
    return items.map((item) => {
        const provider = providerMeta[item.provider] ? item.provider : 'generic';
        const configSummary = summarizeWebhookConfig(item.config ?? '');
        return {
            id: item.channel_id,
            name: item.name,
            provider,
            providerLabel: providerMeta[provider].label,
            icon: providerMeta[provider].icon,
            status: item.enabled && item.status === 'active' ? 'active' : 'inactive',
            minLevel: item.min_level || 'warning',
            eventTypes: parseEventTypes(item.event_types),
            endpointLabel: configSummary[0] ?? providerMeta[provider].fallbackEndpoint,
            configSummary,
            successRate: 0,
            lastDelivery: formatShortTime(item.last_test_at || item.updated_at),
            pending: 0,
        };
    });
}

function normalizeWebhookDeliveries(items: RawWebhookDelivery[], channelItems: WebhookChannel[]): DeliveryLog[] {
    const nameByChannel = new Map(channelItems.map(channel => [channel.id, channel.name]));
    return items.slice(0, 6).map((item) => ({
        id: item.delivery_id,
        channel: nameByChannel.get(item.channel_id) ?? item.channel_id,
        eventType: item.event_type,
        level: item.level,
        status: item.status,
        attempts: item.attempts,
        time: formatShortTime(item.created_at),
    }));
}

function parseEventTypes(raw?: string): string[] {
    if (!raw || raw === 'null') return ['*'];
    try {
        const parsed = JSON.parse(raw);
        return Array.isArray(parsed) && parsed.length > 0 ? parsed : ['*'];
    } catch {
        return ['*'];
    }
}

function summarizeWebhookConfig(raw: string): string[] {
    if (!raw) return [];
    try {
        const data = JSON.parse(raw) as Record<string, unknown>;
        return Object.entries(data)
            .filter(([, value]) => typeof value === 'string' && value !== '')
            .map(([key, value]) => `${key}: ${value}`);
    } catch {
        return [];
    }
}

function formatShortTime(raw?: string) {
    if (!raw) return '-';
    const date = new Date(raw);
    if (Number.isNaN(date.getTime())) return raw;
    return date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false });
}

onMounted(loadWebhooks);
</script>

<template>
    <div class="flex-1 overflow-y-auto p-4 space-y-4 animate-in fade-in duration-300">
        <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
            <div>
                <h1 class="text-xl font-semibold tracking-normal">网络钩子</h1>
                <p class="mt-1 text-sm text-muted-foreground">统一管理系统级外部通知，覆盖告警、支付异常、发版和审计事件。</p>
            </div>
            <div class="flex items-center gap-2">
                <Button data-testid="webhook-refresh" variant="outline" size="sm" class="h-8 text-xs" :disabled="loading" @click="loadWebhooks">
                    <RefreshCw :class="cn('mr-1.5 h-3.5 w-3.5', loading && 'animate-spin')" />
                    刷新
                </Button>
                <Button size="sm" class="h-8 text-xs">
                    <Plus class="mr-1.5 h-3.5 w-3.5" />
                    新建渠道
                </Button>
            </div>
        </div>

        <ListLoadingState v-if="loading && !hasLoaded" message="正在加载网络钩子..." />

        <ListEmptyState
            v-else-if="loadError && !hasLoaded"
            :icon="Webhook"
            :message="`网络钩子暂时不可用：${loadError}`"
        />

        <ListEmptyState
            v-else-if="!loading && channels.length === 0"
            :icon="Webhook"
            message="暂无网络钩子渠道"
            compact
        />

        <template v-else>
        <StaleDataAlert
            v-if="hasStaleData"
            title="当前显示的是上次成功加载的网络钩子"
            :message="loadError"
        />

        <div class="grid gap-3 md:grid-cols-4">
            <Card class="shadow-none border-muted">
                <CardContent class="p-4">
                    <div class="flex items-center justify-between">
                        <span class="text-xs text-muted-foreground">启用渠道</span>
                        <BellRing class="h-4 w-4 text-primary" />
                    </div>
                    <div class="mt-3 text-2xl font-semibold">{{ activeChannels }}</div>
                    <p class="mt-1 text-xs text-muted-foreground">共 {{ channels.length }} 个渠道</p>
                </CardContent>
            </Card>
            <Card class="shadow-none border-muted">
                <CardContent class="p-4">
                    <div class="flex items-center justify-between">
                        <span class="text-xs text-muted-foreground">投递健康</span>
                        <Activity class="h-4 w-4 text-emerald-500" />
                    </div>
                    <div class="mt-3 text-2xl font-semibold">{{ avgSuccessRate.toFixed(1) }}%</div>
                    <p class="mt-1 text-xs text-muted-foreground">近 24 小时成功率</p>
                </CardContent>
            </Card>
            <Card class="shadow-none border-muted">
                <CardContent class="p-4">
                    <div class="flex items-center justify-between">
                        <span class="text-xs text-muted-foreground">等待重试</span>
                        <RotateCcw class="h-4 w-4 text-amber-500" />
                    </div>
                    <div class="mt-3 text-2xl font-semibold">{{ pendingDeliveries }}</div>
                    <p class="mt-1 text-xs text-muted-foreground">队列中的投递任务</p>
                </CardContent>
            </Card>
            <Card class="shadow-none border-muted">
                <CardContent class="p-4">
                    <div class="flex items-center justify-between">
                        <span class="text-xs text-muted-foreground">失败记录</span>
                        <ShieldAlert class="h-4 w-4 text-destructive" />
                    </div>
                    <div class="mt-3 text-2xl font-semibold">{{ failedDeliveries }}</div>
                    <p class="mt-1 text-xs text-muted-foreground">需要人工查看</p>
                </CardContent>
            </Card>
        </div>

        <div class="grid gap-4 xl:grid-cols-[minmax(0,1fr)_380px]">
            <Card class="shadow-none border-muted">
                <CardContent class="p-0">
                    <div class="flex items-center justify-between border-b border-border/60 px-4 py-3">
                        <div>
                            <h2 class="text-sm font-semibold">渠道列表</h2>
                            <p class="mt-0.5 text-xs text-muted-foreground">按平台、事件和最低级别控制投递范围。</p>
                        </div>
                        <Badge variant="outline" class="text-[10px]">7 类 Provider</Badge>
                    </div>
                    <div class="divide-y divide-border/60">
                        <button
                            v-for="channel in channels"
                            :key="channel.id"
                            type="button"
                            :data-testid="`webhook-channel-${channel.providerLabel}`"
                            :class="cn(
                                'grid w-full grid-cols-[minmax(0,1.3fr)_110px_96px_92px] items-center gap-3 px-4 py-3 text-left transition-colors hover:bg-muted/50',
                                selectedChannel?.id === channel.id && 'bg-primary/5'
                            )"
                            @click="selectChannel(channel)"
                        >
                            <div class="flex min-w-0 items-center gap-3">
                                <div :class="cn('flex h-9 w-9 shrink-0 items-center justify-center rounded-md border', providerPalette[channel.provider])">
                                    <component :is="channel.icon" class="h-4 w-4" />
                                </div>
                                <div class="min-w-0">
                                    <div class="flex items-center gap-2">
                                        <span class="truncate text-sm font-medium">{{ channel.name }}</span>
                                        <Badge :variant="channel.status === 'active' ? 'default' : 'secondary'" class="text-[10px]">
                                            {{ statusText[channel.status] }}
                                        </Badge>
                                    </div>
                                    <p class="mt-1 truncate text-xs text-muted-foreground">{{ channel.endpointLabel }}</p>
                                </div>
                            </div>
                            <span class="text-xs text-muted-foreground">{{ channel.providerLabel }}</span>
                            <span class="text-xs text-muted-foreground">{{ channel.minLevel }}</span>
                            <span class="text-right text-xs font-medium">{{ channel.successRate ? `${channel.successRate}%` : '-' }}</span>
                        </button>
                    </div>
                </CardContent>
            </Card>

            <div class="space-y-4">
                <Card class="shadow-none border-muted">
                    <CardContent class="p-4">
                        <div class="flex items-start justify-between gap-3">
                            <div>
                                <h2 class="text-sm font-semibold">{{ selectedChannel?.name }}</h2>
                                <p class="mt-1 text-xs text-muted-foreground">{{ selectedChannel?.providerLabel }} 渠道配置预览</p>
                            </div>
                            <Button variant="outline" size="sm" class="h-8 text-xs">
                                <Settings2 class="mr-1.5 h-3.5 w-3.5" />
                                配置
                            </Button>
                        </div>

                        <div class="mt-4 space-y-3 text-sm">
                            <div class="flex items-center justify-between gap-3">
                                <span class="text-xs text-muted-foreground">最低级别</span>
                                <Badge variant="outline" class="text-[10px]">{{ selectedChannel?.minLevel }}</Badge>
                            </div>
                            <div class="flex items-center justify-between gap-3">
                                <span class="text-xs text-muted-foreground">最后投递</span>
                                <span class="text-xs">{{ selectedChannel?.lastDelivery }}</span>
                            </div>
                            <div>
                                <div class="mb-2 flex items-center justify-between">
                                    <span class="text-xs text-muted-foreground">订阅事件</span>
                                    <ExternalLink class="h-3.5 w-3.5 text-muted-foreground" />
                                </div>
                                <div class="flex flex-wrap gap-1.5">
                                    <Badge v-for="event in selectedChannel?.eventTypes" :key="event" variant="secondary" class="text-[10px]">
                                        {{ event }}
                                    </Badge>
                                </div>
                            </div>
                            <div class="space-y-1 rounded-md border border-dashed border-border/70 bg-muted/30 p-3 text-xs text-muted-foreground">
                                <div v-for="item in selectedChannel?.configSummary" :key="item">{{ item }}</div>
                                <div v-if="!selectedChannel?.configSummary.length">{{ selectedChannel?.endpointLabel }}</div>
                            </div>
                        </div>
                    </CardContent>
                </Card>

                <Card class="shadow-none border-muted">
                    <CardContent class="p-4">
                        <div class="mb-3 flex items-center justify-between">
                            <h2 class="flex items-center gap-2 text-sm font-semibold">
                                <ClipboardList class="h-4 w-4 text-primary" />
                                投递日志
                            </h2>
                            <Badge variant="outline" class="text-[10px]">最近 3 条</Badge>
                        </div>
                        <div class="space-y-2">
                            <ListEmptyState v-if="deliveryLogs.length === 0" :icon="ClipboardList" message="暂无投递日志" compact />
                            <div
                                v-else
                                v-for="log in deliveryLogs"
                                :key="log.id"
                                class="rounded-md border border-border/60 p-3"
                            >
                                <div class="flex items-center justify-between gap-2">
                                    <span class="truncate text-xs font-medium">{{ log.eventType }}</span>
                                    <Badge
                                        :class="cn(
                                            'text-[10px]',
                                            log.status === 'success' && 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-300',
                                            log.status === 'retrying' && 'bg-amber-500/10 text-amber-600 dark:text-amber-300',
                                            log.status === 'failed' && 'bg-destructive/10 text-destructive'
                                        )"
                                    >
                                        {{ deliveryStatusText[log.status] }}
                                    </Badge>
                                </div>
                                <div class="mt-2 flex items-center justify-between text-[11px] text-muted-foreground">
                                    <span>{{ log.channel }} · {{ log.level }}</span>
                                    <span>{{ log.time }} · {{ log.attempts }} 次</span>
                                </div>
                            </div>
                        </div>
                    </CardContent>
                </Card>
            </div>
        </div>
        </template>
    </div>
</template>
