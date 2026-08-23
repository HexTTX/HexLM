/******************************************************************************
 *  File: frontend/src/views/market/PaymentChannel.vue
 *  Description: Vue component PaymentChannel for PaymentChannel, with script setup and template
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

﻿<script setup lang="ts">
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { ref, watch, onMounted, type Component } from 'vue';
import { useRouter } from 'vue-router';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { useListViewport } from '@/composables/useListViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.vue';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import {
    CreditCard, Settings, Wallet, QrCode, Coins, Landmark, UserCheck, TestTube2,
    CheckCircle, XCircle, AlertTriangle,
    Lightbulb, HelpCircle, ChevronLeft, ChevronRight, Shield, RefreshCw,
    Plus, Trash2, Loader2
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { useToast } from '@/composables/useToast';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import ThemedTooltipText from '@/components/ThemedTooltipText.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import { getErrorMessage } from '@/utils/errors';

const router = useRouter();
const toast = useToast();
const appStore = useAppStore();
const { isDesktopListViewport } = useListViewport();
const paymentChannelScrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.market_enabled,
    configTab: 'trial'
});

interface PaymentChannel {
    id: string;
    name: string;
    code: string;
    icon: IconType;
    enabled: boolean;
    fee_rate: number;
    min_amount: number;
    max_amount: number;
    daily_limit: number;
    status: PaymentChannelStatus;
    remark?: string; // 备注
    config: Record<string, string>;
    // 健康检查
    health_status: HealthStatus;
    health_message?: string;
    latency_ms: number;
    last_health_check?: string;
    stats: {
        today_count: number;
        today_amount: number;
        total_count: number;
        total_amount: number;
        success_rate: number;
    };
}

type IconType = 'wechat' | 'alipay' | 'union' | 'unionpay' | 'crypto' | 'usdt' | 'card' | 'manual';
type PaymentChannelStatus = 'active' | 'inactive' | 'error' | 'testing';
type HealthStatus = 'healthy' | 'unhealthy' | 'unknown';
type PaymentChannelResponse = Partial<Omit<PaymentChannel, 'icon' | 'status' | 'health_status' | 'config'>> & {
    icon?: string;
    status?: string;
    health_status?: string;
    config?: string | Record<string, string | number | boolean>;
};

const channels = ref<PaymentChannel[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);

const iconComponents: Record<IconType, Component> = {
    wechat: QrCode,
    alipay: Wallet,
    union: Landmark,
    unionpay: Landmark,
    crypto: Coins,
    usdt: Coins,
    card: CreditCard,
    manual: UserCheck
};

const iconColors: Record<IconType, { text: string; bg: string; border: string }> = {
    wechat: { text: 'text-green-500', bg: 'bg-green-500/10', border: 'border-green-500/30' },
    alipay: { text: 'text-blue-500', bg: 'bg-blue-500/10', border: 'border-blue-500/30' },
    union: { text: 'text-red-500', bg: 'bg-red-500/10', border: 'border-red-500/30' },
    unionpay: { text: 'text-red-500', bg: 'bg-red-500/10', border: 'border-red-500/30' },
    crypto: { text: 'text-amber-500', bg: 'bg-amber-500/10', border: 'border-amber-500/30' },
    usdt: { text: 'text-amber-500', bg: 'bg-amber-500/10', border: 'border-amber-500/30' },
    card: { text: 'text-purple-500', bg: 'bg-purple-500/10', border: 'border-purple-500/30' },
    manual: { text: 'text-cyan-500', bg: 'bg-cyan-500/10', border: 'border-cyan-500/30' }
};

const statusConfig: Record<PaymentChannelStatus, { label: string; icon: Component; color: string; bg: string }> = {
    active: { label: '已启用', icon: CheckCircle, color: 'text-green-500', bg: 'bg-green-500/10' },
    inactive: { label: '已禁用', icon: XCircle, color: 'text-red-500', bg: 'bg-red-500/10' },
    error: { label: '已异常', icon: XCircle, color: 'text-red-500', bg: 'bg-red-500/10' },
    testing: { label: '测试中', icon: AlertTriangle, color: 'text-amber-500', bg: 'bg-amber-500/10' }
};

// 健康状态配置
const healthConfig: Record<HealthStatus, { label: string; color: string; bg: string; dot: string }> = {
    healthy: { label: '正常', color: 'text-green-500', bg: 'bg-green-500/10', dot: 'bg-green-500' },
    unhealthy: { label: '异常', color: 'text-red-500', bg: 'bg-red-500/10', dot: 'bg-red-500' },
    unknown: { label: '未知', color: 'text-gray-400', bg: 'bg-gray-500/10', dot: 'bg-gray-400' }
};

// 删除确认弹窗
const deleteDialogOpen = ref(false);
const deletingChannel = ref<PaymentChannel | null>(null);
const deletingChannelId = ref('');
const testingChannelIds = ref<Set<string>>(new Set());
const togglingChannelIds = ref<Set<string>>(new Set());

const setChannelAction = (target: typeof testingChannelIds | typeof togglingChannelIds, channelID: string, active: boolean) => {
    const next = new Set(target.value);
    if (active) {
        next.add(channelID);
    } else {
        next.delete(channelID);
    }
    target.value = next;
};

const isTestingChannel = (channelID: string) => testingChannelIds.value.has(channelID);
const isTogglingChannel = (channelID: string) => togglingChannelIds.value.has(channelID);

const openDeleteDialog = (channel: PaymentChannel) => {
    deletingChannel.value = channel;
    deleteDialogOpen.value = true;
};


const deleteChannel = async () => {
    if (!deletingChannel.value || deletingChannelId.value) return;

    deletingChannelId.value = deletingChannel.value.id;
    try {
        await api.delete(`/payment/channels/${deletingChannel.value.id}`);
        channels.value = channels.value.filter(ch => ch.id !== deletingChannel.value!.id);
        toast.deleted(`${deletingChannel.value.name}已删除`);
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '删除失败'));
    } finally {
        deletingChannelId.value = '';
        deleteDialogOpen.value = false;
        deletingChannel.value = null;
    }
};



const normalizeIcon = (icon: string | undefined): IconType => {
    return icon && icon in iconComponents ? icon as IconType : 'card';
};

const normalizeStatus = (status: string | undefined): PaymentChannelStatus => {
    return status && status in statusConfig ? status as PaymentChannelStatus : 'inactive';
};

const normalizeHealthStatus = (status: string | undefined): HealthStatus => {
    return status && status in healthConfig ? status as HealthStatus : 'unknown';
};

const parseChannelConfig = (config: PaymentChannelResponse['config']): Record<string, string | number | boolean> => {
    if (!config) return {};
    if (typeof config === 'string') {
        try {
            const parsed = JSON.parse(config);
            return typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed) ? parsed : {};
        } catch {
            return {};
        }
    }
    return config;
};

const channelDailyLimit = (channel: PaymentChannelResponse, config: Record<string, string | number | boolean>) => {
    if (typeof channel.daily_limit === 'number') return channel.daily_limit;
    const raw = config.channel_daily_limit;
    if (typeof raw === 'number') return raw;
    if (typeof raw === 'string' && raw.trim() !== '') {
        const parsed = Number(raw);
        return Number.isFinite(parsed) ? parsed : 0;
    }
    return 0;
};

const normalizeChannel = (channel: PaymentChannelResponse): PaymentChannel => {
    const status = normalizeStatus(channel.status);
    const isEnabled = status !== 'inactive';
    const config = parseChannelConfig(channel.config);

    return {
        id: channel.id ?? '',
        name: channel.name ?? '',
        code: channel.code ?? '',
        icon: normalizeIcon(channel.icon),
        enabled: isEnabled,
        fee_rate: channel.fee_rate ?? 0,
        min_amount: channel.min_amount ?? 0,
        max_amount: channel.max_amount ?? 0,
        daily_limit: channelDailyLimit(channel, config),
        status,
        remark: channel.remark,
        config: config as Record<string, string>,
        health_status: normalizeHealthStatus(channel.health_status),
        health_message: channel.health_message,
        latency_ms: channel.latency_ms ?? 0,
        last_health_check: channel.last_health_check,
        stats: {
            today_count: channel.stats?.today_count ?? 0,
            today_amount: channel.stats?.today_amount ?? 0,
            total_count: channel.stats?.total_count ?? 0,
            total_amount: channel.stats?.total_amount ?? 0,
            success_rate: channel.stats?.success_rate ?? 0,
        },
    };
};

const loadChannels = async (refresh = false) => {
    if (!appStore.currentAppId) {
        channels.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = channels.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        channels.value = [];
    }
    loadError.value = '';
    try {
        const res = await api.get('payment/channels', { params: { app_id: appStore.currentAppId } });
        const items = (res.data.items || res.data.data || []) as PaymentChannelResponse[];
        channels.value = items.map(normalizeChannel);
        return true;
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '加载收款渠道失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
};

const refreshChannels = async () => {
    const loaded = await loadChannels(true);
    if (loaded) {
        toast.success('收款渠道已刷新');
    }
};

watch(() => appStore.currentAppId, () => {
    checkModuleStatus();
    loadChannels();
});

onMounted(() => {
    checkModuleStatus();
    loadChannels();
});

const formatMoney = (amount: number) => {
    if (amount >= 10000) return `¥${(amount / 10000).toFixed(1)}万`;
    return `¥${amount.toLocaleString()}`;
};

const formatLimit = (amount: number) => amount > 0 ? `¥${amount.toLocaleString()}` : '不限';

const toggleChannel = async (channel: PaymentChannel, index: number) => {
    const current = channels.value[index];
    if (!current || !channel.id) return;
    if (isTogglingChannel(channel.id)) return;
    const previous = { ...current };

    const newEnabled = !current.enabled;
    const newStatus = newEnabled ? 'active' : 'inactive';

    // 创建全新数组，替换目标元素
    channels.value = channels.value.map((ch, i) =>
        i === index
            ? { ...ch, enabled: newEnabled, status: newStatus }
            : { ...ch }
    );

    newEnabled ? toast.enabled(`${channel.name}已启用`) : toast.disabled(`${channel.name}已禁用`);

    // 同步到后端
    setChannelAction(togglingChannelIds, channel.id, true);
    try {
        await api.put(`/payment/channels/${channel.id}`, { status: newStatus });
    } catch (error: unknown) {
        channels.value = channels.value.map((ch, i) => i === index ? previous : ch);
        toast.error(getErrorMessage(error, '同步状态失败'));
    } finally {
        setChannelAction(togglingChannelIds, channel.id, false);
    }
};

const testChannel = async (channel: PaymentChannel) => {
    if (!channel.id) {
        toast.error('渠道ID无效');
        return;
    }
    if (isTestingChannel(channel.id)) return;
    toast.processing(`正在测试 ${channel.name}...`);
    setChannelAction(testingChannelIds, channel.id, true);
    try {
        const res = await api.post(`/payment/channels/${channel.id}/test`);
        if (res.data?.success === false) {
            toast.error(res.data.message || '测试失败');
            return;
        }
        toast.success('测试成功：支付通道正常');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '测试失败'));
    } finally {
        setChannelAction(testingChannelIds, channel.id, false);
    }
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '收款渠道说明',
        content: [
            '【微信支付/支付宝】\n主流支付方式，需要企业资质申请官方接口，手续费约0.6%。',
            '【云闪付】\n银联快捷支付，手续费较低（0.38%），需要银联商户认证。',
            '【USDT加密货币】\n支持TRC20/ERC20网络，汇率实时获取，适合跨境收款。',
            '【卡密支付】\n用户使用已购买的卡密进行支付，无手续费，库存需提前充足。',
            '【人工收款】\n客服确认收款后手动发货，适合大额订单或特殊需求。'
        ],
        paged: true,
        currentIndex: 0
    };
};

</script>

<template>
    <ModuleDisabledState
        v-if="moduleLoading || moduleDisabled"
        :loading="moduleLoading"
        :disabled="moduleDisabled"
        title="商城功能已禁用"
        description="当前应用的商城功能未启用。如需使用收款渠道功能，请前往应用配置中开启「商城」选项。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
    <div v-else data-testid="payment-channel-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div
            :ref="paymentChannelScrollbarAlignment.setScrollContainer"
            data-testid="payment-channel-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
        <div :ref="paymentChannelScrollbarAlignment.setContentContainer" data-testid="payment-channel-content" class="space-y-3 md:space-y-4">
        <Teleport v-if="hasAppFilterActions" to="#app-filter-actions" defer>
            <TooltipButton
                v-if="appStore.currentAppId"
                data-testid="payment-channel-mobile-add-button"
                label="新建"
                variant="default"
                size="icon"
                class="h-8 w-8 !flex-none sm:hidden"
                @click="router.push('/market/payment/add')"
            >
                <Plus class="w-3.5 h-3.5" />
            </TooltipButton>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton label="收款渠道说明" variant="ghost" size="icon" class="h-9 w-9 text-amber-400/70 hover:text-amber-400" @click="showHelp">
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">收款渠道说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="payment-channel-header-refresh" label="刷新收款渠道" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshChannels">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || !appStore.currentAppId" @click="refreshChannels">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <!-- Teleport 桌面端新建动作到 Tabs 右侧 -->
        <Teleport to="#page-header-actions" defer>
            <div class="flex items-center gap-2">
                <Button
                    v-if="appStore.currentAppId"
                    data-testid="payment-channel-desktop-add-button"
                    size="sm"
                    class="hidden h-8 text-xs sm:inline-flex"
                    @click="router.push('/market/payment/add')"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建
                </Button>
            </div>
        </Teleport>

        <div
            v-if="!loading && !loadError && channels.length === 0"
            data-testid="payment-channel-empty-state-offset"
            aria-hidden="true"
            class="h-9"
        />

        <ListLoadingState v-if="loading" />

        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="CreditCard" message="暂无收款渠道，请先创建应用" compact />

        <ListErrorState
            v-else-if="loadError && channels.length === 0"
            title="收款渠道暂时不可用"
            :message="loadError"
            @retry="loadChannels"
        />

        <!-- 渠道列表 -->
        <div v-else-if="channels.length > 0" class="space-y-4">
            <StaleDataAlert
                v-if="loadError"
                title="当前显示的是上次成功加载的收款渠道"
                :message="loadError"
                @retry="refreshChannels"
            />

            <Card v-if="isDesktopListViewport" class="app-content-panel hidden border-muted shadow-none sm:block">
                <CardContent class="p-0">
                    <div class="divide-y">
                        <div v-for="channel in channels" :key="channel.id" data-testid="payment-channel-desktop-row" class="group hidden items-center sm:grid sm:grid-cols-[minmax(0,1.5fr)_90px_120px_90px_76px_112px] sm:py-0">
                            <div class="min-w-0 px-3 py-2"><div class="flex min-w-0 items-center gap-2"><component :is="iconComponents[channel.icon] || CreditCard" :class="cn('h-4 w-4 shrink-0', iconColors[channel.icon]?.text || 'text-muted-foreground')" /><p class="truncate text-sm font-semibold text-foreground">{{ channel.name }}</p></div><p class="mt-0.5 truncate text-[10px] text-muted-foreground">手续费 {{ channel.fee_rate }}% · 单笔 {{ formatLimit(channel.min_amount) }}-{{ formatLimit(channel.max_amount) }}</p></div>
                            <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center"><p class="truncate text-sm font-semibold text-foreground">{{ channel.stats?.today_count || 0 }}</p><p class="text-[10px] text-muted-foreground">今日笔数</p></div>
                            <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center"><p class="truncate text-sm font-semibold text-foreground">{{ formatMoney(channel.stats?.today_amount || 0) }}</p><p class="text-[10px] text-muted-foreground">今日金额</p></div>
                            <div class="min-w-0 border-l border-border/60 px-2 py-2 text-center"><p class="truncate text-sm font-semibold text-foreground">{{ channel.stats?.success_rate || 0 }}%</p><p class="text-[10px] text-muted-foreground">成功率</p></div>
                            <div class="flex min-w-0 items-center justify-center border-l border-border/60 py-2"><Badge :class="cn('h-5 shrink-0 text-[10px]', statusConfig[channel.status]?.bg, statusConfig[channel.status]?.color)">{{ statusConfig[channel.status]?.label || channel.status }}</Badge></div>
                            <div data-testid="payment-channel-desktop-actions" class="flex min-w-0 items-center justify-end gap-0.5 border-l border-border px-2 py-2">
                                <TooltipButton
                                    label="测试渠道"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 opacity-100 text-muted-foreground transition-opacity hover:text-foreground sm:opacity-50 sm:group-hover:opacity-100"
                                    :disabled="!channel.enabled || isTestingChannel(channel.id)"
                                    @click="testChannel(channel)"
                                >
                                    <TestTube2 class="h-3.5 w-3.5" />
                                </TooltipButton>
                                <TooltipButton
                                    label="渠道配置"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 opacity-100 text-muted-foreground transition-opacity hover:text-foreground sm:opacity-50 sm:group-hover:opacity-100"
                                    :disabled="!channel.enabled"
                                    @click="channel.id && router.push(`/market/payment/edit/${channel.id}`)"
                                >
                                    <Settings class="h-3.5 w-3.5" />
                                </TooltipButton>
                                <TooltipButton
                                    label="删除渠道"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 opacity-100 text-muted-foreground transition-opacity hover:text-destructive sm:opacity-50 sm:group-hover:opacity-100"
                                    @click="openDeleteDialog(channel)"
                                >
                                    <Trash2 class="h-3.5 w-3.5" />
                                </TooltipButton>
                            </div>
                        </div>
                    </div>
                </CardContent>
            </Card>

            <div v-if="!isDesktopListViewport" class="grid gap-4 sm:hidden">
            <Card v-for="(channel, index) in channels" :key="channel.id"
                data-testid="payment-channel-mobile-card"
                @click="toggleChannel(channel, index)"
                :class="cn(
                    'app-content-panel overflow-hidden shadow-none border-muted transition-all duration-200 border-l-[3px] cursor-pointer',
                    channel.enabled ? 'border-l-green-500' : 'border-l-muted-foreground/30',
                    !channel.enabled && 'opacity-50',
                    channel.enabled && 'hover:border-primary/30 hover:border-l-green-500 hover:shadow-md hover:shadow-primary/5 hover:scale-[1.01]'
                )">
                <CardContent class="min-w-0 overflow-hidden p-4">
                    <!-- 头部 -->
                    <div class="flex items-start justify-between mb-4">
                        <div class="flex items-center space-x-3 min-w-0 flex-1">
                            <div class="relative">
                                <div :class="cn('p-2.5 rounded-xl shrink-0', iconColors[channel.icon]?.bg || 'bg-muted')">
                                    <component :is="iconComponents[channel.icon] || CreditCard"
                                        :class="cn('w-5 h-5', iconColors[channel.icon]?.text || 'text-muted-foreground')" />
                                </div>
                                <!-- 健康状态指示灯 -->
                                <TooltipProvider v-if="channel.enabled">
                                    <Tooltip>
                                        <TooltipTrigger as-child>
                                            <div
                                                :class="cn('absolute -top-1 -right-1 w-3 h-3 rounded-full border-2 border-background',
                                                    healthConfig[channel.health_status]?.dot || 'bg-gray-400')"
                                                :data-testid="`payment-channel-health-tooltip-${channel.id}`"
                                            />
                                        </TooltipTrigger>
                                        <TooltipContent side="top" class="text-xs">
                                            {{ healthConfig[channel.health_status]?.label || '未知' }}{{ channel.latency_ms ? ` · ${channel.latency_ms}ms` : '' }}
                                        </TooltipContent>
                                    </Tooltip>
                                </TooltipProvider>
                            </div>
                            <div class="min-w-0">
                                <div class="flex items-center space-x-2">
                                    <h3 class="truncate font-bold">{{ channel.name }}</h3>
                                    <Badge :class="cn('text-[10px] h-4 shrink-0', statusConfig[channel.status]?.bg, statusConfig[channel.status]?.color)">
                                        <component :is="statusConfig[channel.status]?.icon || CheckCircle" class="w-3 h-3 mr-1" />
                                        {{ statusConfig[channel.status]?.label || channel.status }}
                                    </Badge>
                                </div>
                                <p class="mt-0.5 truncate text-xs text-muted-foreground">
                                    手续费 {{ channel.fee_rate }}% · 单笔 {{ formatLimit(channel.min_amount) }}-{{ formatLimit(channel.max_amount) }} · 每日 {{ formatLimit(channel.daily_limit) }}
                                </p>
                            </div>
                        </div>
                        <!-- 右侧：备注 -->
                        <div data-testid="payment-channel-mobile-remark" class="ml-2 hidden shrink-0 sm:block">
                            <ThemedTooltipText
                                v-if="channel.remark"
                                :text="channel.remark"
                                :tooltip="channel.remark"
                                :tooltip-test-id="`payment-channel-remark-tooltip-${channel.id}`"
                                text-class="text-xs text-muted-foreground/70 max-w-[120px] truncate block text-right"
                            />
                        </div>
                    </div>

                    <!-- 统计数据 -->
                    <div data-testid="payment-channel-mobile-stats" class="mb-3 grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] gap-2 rounded-lg border border-border/50 bg-background/70 p-2.5 text-xs sm:mb-4 sm:grid-cols-2 md:grid-cols-4 sm:p-3">
                        <div class="flex min-w-0 items-center justify-between gap-2 sm:flex sm:flex-col sm:items-center sm:text-center">
                            <p class="truncate text-[10px] text-muted-foreground sm:order-2">今日笔数</p>
                            <p class="shrink-0 text-sm font-bold sm:order-1">{{ channel.stats?.today_count || 0 }}</p>
                        </div>
                        <div class="flex min-w-0 items-center justify-between gap-2 sm:flex sm:flex-col sm:items-center sm:text-center">
                            <p class="truncate text-[10px] text-muted-foreground sm:order-2">今日金额</p>
                            <p class="shrink-0 text-sm font-bold sm:order-1">{{ formatMoney(channel.stats?.today_amount || 0) }}</p>
                        </div>
                        <div class="flex min-w-0 items-center justify-between gap-2 sm:flex sm:flex-col sm:items-center sm:text-center">
                            <p class="truncate text-[10px] text-muted-foreground sm:order-2">累计笔数</p>
                            <p class="shrink-0 text-sm font-bold sm:order-1">{{ ((channel.stats?.total_count || 0) / 1000).toFixed(1) }}K</p>
                        </div>
                        <div class="flex min-w-0 items-center justify-between gap-2 sm:flex sm:flex-col sm:items-center sm:text-center">
                            <p class="truncate text-[10px] text-muted-foreground sm:order-2">成功率</p>
                            <p class="shrink-0 text-sm font-bold text-green-600 sm:order-1">{{ channel.stats?.success_rate || 0 }}%</p>
                        </div>
                    </div>

                    <!-- 操作按钮：测试渠道、渠道配置 -->
                    <div class="flex min-w-0 items-center gap-2">
                        <Button variant="outline" size="sm" class="h-8 min-w-0 flex-1 text-xs" @click.stop="testChannel(channel)" :disabled="!channel.enabled || isTestingChannel(channel.id)">
                            <Loader2 v-if="isTestingChannel(channel.id)" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
                            <TestTube2 v-else class="w-3.5 h-3.5 mr-1.5" />
                            测试渠道
                        </Button>
                        <Button variant="outline" size="sm" class="h-8 min-w-0 flex-1 text-xs" @click.stop="channel.id && router.push(`/market/payment/edit/${channel.id}`)" :disabled="!channel.enabled">
                            <Settings class="w-3.5 h-3.5 mr-1.5" /> 渠道配置
                        </Button>
                        <Button
                            variant="outline"
                            size="sm"
                            data-testid="payment-channel-delete-button"
                            class="h-8 w-8 shrink-0 px-0 text-destructive hover:text-destructive sm:w-auto sm:px-3"
                            @click.stop="openDeleteDialog(channel)"
                            :disabled="deletingChannelId === channel.id"
                        >
                            <Loader2 v-if="deletingChannelId === channel.id" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
                            <Trash2 v-else class="mr-0 h-3.5 w-3.5 sm:mr-1.5" />
                            <span class="hidden sm:inline">删除</span>
                        </Button>
                    </div>
                </CardContent>
            </Card>
            </div>
        </div>

        <!-- 空状态 -->
        <ListEmptyState v-else :icon="CreditCard" message="暂无收款渠道" compact />

        <!-- 安全提示 -->
        <Card v-if="channels.length > 0 && !loading" class="shadow-none border-amber-500/30 bg-amber-500/5">
            <CardContent class="p-4">
                <div class="flex items-start space-x-3">
                    <Shield class="w-5 h-5 text-amber-500 mt-0.5" />
                    <div>
                        <h4 class="font-bold text-sm mb-1">安全提示</h4>
                        <ul class="text-xs text-muted-foreground space-y-1">
                            <li>* 请勿将API密钥、私钥等敏感信息泄露给他人</li>
                            <li>* 建议定期更换支付密钥，确保资金安全</li>
                            <li>* 回调地址请确保使用HTTPS，并做好签名验证</li>
                        </ul>
                    </div>
                </div>
            </CardContent>
        </Card>
        </div>
        </div>
    </div>

    <!-- 帮助弹窗 -->
    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
        <DialogContent class="max-w-[620px] sm:max-w-[500px] sm:gap-4">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ infoDialog.title }}
                    <span v-if="infoDialog.paged" class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ infoDialog.currentIndex + 1 }}/{{ infoDialog.content.length }})
                    </span>
                </DialogTitle>
                <DialogDescription class="sr-only">查看收款渠道功能说明</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground sm:space-y-3">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0">
                    <p class="min-h-[80px] whitespace-pre-line leading-relaxed sm:min-h-0">{{ infoDialog.content[infoDialog.currentIndex] }}</p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        功能说明
                    </span>
                </div>
                <div v-if="infoDialog.paged && infoDialog.content.length > 1" class="flex items-center justify-between border-t pt-4">
                    <Button v-if="infoDialog.currentIndex > 0" variant="ghost" size="sm" @click="infoDialog.currentIndex--" class="h-8 text-xs">
                        <ChevronLeft class="w-4 h-4 mr-1" /> 上一条
                    </Button>
                    <div v-else></div>
                    <Button v-if="infoDialog.currentIndex < infoDialog.content.length - 1" variant="ghost" size="sm" @click="infoDialog.currentIndex++" class="h-8 text-xs">
                        下一条 <ChevronRight class="w-4 h-4 ml-1" />
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>

    <!-- 删除确认弹窗 -->
    <ConfirmDeleteDialog
        :open="deleteDialogOpen"
        :object-name="deletingChannel?.name ?? ''"
        object-label="渠道"
        :is-processing="deletingChannelId !== ''"
        @update:open="v => deleteDialogOpen = v"
        @confirm="deleteChannel"
    />
</template>
