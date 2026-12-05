/******************************************************************************
 *  File: frontend/src/views/system/SystemStatus.vue
 *  Description: Vue component SystemStatus for SystemStatus, with script setup and template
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
import { ref, onMounted, onUnmounted, computed, watch } from 'vue';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import { useToast } from '@/composables/useToast';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useUserStore } from '@/stores/user';
import { useAppStore } from '@/stores/app';
import { useRouter } from 'vue-router';
import { markExplicitLogout, requestServerLogout } from '@/lib/session';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import {
    Tooltip,
    TooltipContent,
    TooltipTrigger,
} from '@/components/ui/tooltip';
import {
    Activity, Server, Database, Globe, Cpu, HardDrive, MemoryStick,
    CheckCircle, AlertTriangle, XCircle, RefreshCw, Clock, Wifi,
    ChevronUp, ChevronDown, LogOut, User as UserIcon
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import api, { authApi } from '@/lib/axios';
import { formatDateTime } from '@/utils/formatters';
import type { Component } from 'vue';

type OverallStatusKey = 'operational' | 'degraded' | 'outage';

interface RawServiceStatus {
    id: string;
    name: string;
    status: OverallStatusKey;
    latency?: number;
    uptime?: string;
    uptime_seconds?: number;
    start_time?: string;
    shared?: SharedStatus;
}

// Where shared state lives; only the cache row carries it.
interface SharedStatus {
    backend: 'redis' | 'memory';
    shape: 'single' | 'multi';
    breaker: 'closed' | 'open' | 'fallback';
    breaker_since?: string;
    instance_id?: string;
}

interface ServiceStatus extends RawServiceStatus {
    icon: Component;
}

// 格式化运行时间（动态格式）
const formatServiceUptime = (seconds: number): string => {
    if (seconds < 60) {
        return `${seconds} 秒`;
    } else if (seconds < 3600) {
        return `${Math.floor(seconds / 60)} 分钟`;
    } else if (seconds < 86400) {
        const hours = Math.floor(seconds / 3600);
        const mins = Math.floor((seconds % 3600) / 60);
        return mins > 0 ? `${hours} 小时 ${mins} 分` : `${hours} 小时`;
    } else {
        const days = Math.floor(seconds / 86400);
        return `已持续运行 ${days} 天`;
    }
};

const formatCompactServiceUptime = (seconds: number): string => {
    if (seconds < 60) {
        return `${seconds}s`;
    }
    if (seconds < 3600) {
        return `${Math.floor(seconds / 60)}m`;
    }
    if (seconds < 86400) {
        const hours = Math.floor(seconds / 3600);
        const mins = Math.floor((seconds % 3600) / 60);
        return mins > 0 ? `${hours}h ${mins}m` : `${hours}h`;
    }
    return `${Math.floor(seconds / 86400)}d`;
};

interface RawSystemMetric {
    id: string;
    name: string;
    value: number;
    process_value: number;
    used: string;
    total: string;
    max: number;
    unit: string;
}

interface SystemMetric extends RawSystemMetric {
    icon: Component;
    color: string;
}

interface RecentIncident {
    id: string | number;
    title: string;
    status: 'resolved' | 'investigating' | 'ongoing';
    time: string;
    desc: string;
}

interface MetricsResponse {
    metrics?: RawSystemMetric[];
}

interface ServicesResponse {
    services?: RawServiceStatus[];
    incidents?: RecentIncident[];
}

// 图标映射
const serviceIcons: Record<string, Component> = {
    api: Globe,
    auth: CheckCircle,
    db: Database,
    cache: MemoryStick,
    cdn: Wifi,
    storage: HardDrive
};

const metricIcons: Record<string, Component> = {
    cpu: Cpu,
    memory: MemoryStick,
    disk: HardDrive,
    goroutine: Activity
};

const metricColors: Record<string, string> = {
    cpu: 'bg-blue-500',
    memory: 'bg-green-500',
    disk: 'bg-amber-500',
    goroutine: 'bg-purple-500'
};

const services = ref<ServiceStatus[]>([]);
const metrics = ref<SystemMetric[]>([]);
const recentIncidents = ref<RecentIncident[]>([]);
const loadingMetrics = ref(false);
const loadingServices = ref(false);
const metricsLoadError = ref('');
const servicesLoadError = ref('');
const isRefreshing = ref(false);
let metricsRequestController: AbortController | null = null;
let servicesRequestController: AbortController | null = null;
let profileRequestController: AbortController | null = null;
let componentActive = true;

const isRequestCanceled = (error: unknown, signal: AbortSignal) => signal.aborted || (error as { code?: string } | null)?.code === 'ERR_CANCELED';
// 刷新模式配置
import type { ToastType } from '@/composables/useToast';

interface RefreshMode {
    value: string;
    label: string;
    metricsInterval: number;  // 硬件指标刷新间隔 (ms)
    servicesInterval: number; // 服务状态刷新间隔 (ms)
    dotClass: string;         // 状态灯样式
    toastType: ToastType;     // Toast 通知类型
}

const refreshModes: RefreshMode[] = [
    { value: 'realtime', label: '实时模式', metricsInterval: 1000, servicesInterval: 5000, dotClass: 'bg-red-500 animate-pulse', toastType: 'red' },
    { value: 'standard', label: '标准模式', metricsInterval: 3000, servicesInterval: 10000, dotClass: 'bg-blue-500', toastType: 'blue' },
    { value: 'balanced', label: '均衡模式', metricsInterval: 10000, servicesInterval: 30000, dotClass: 'bg-slate-400', toastType: 'gray' },
];

const selectedMode = ref('standard');
const defaultRefreshMode: RefreshMode = refreshModes[1] ?? refreshModes[0] ?? {
    value: 'standard',
    label: '标准模式',
    metricsInterval: 3000,
    servicesInterval: 10000,
    dotClass: 'bg-blue-500',
    toastType: 'blue'
};

const currentMode = computed<RefreshMode>(() => refreshModes.find(m => m.value === selectedMode.value) ?? defaultRefreshMode);
const statusWarnings = computed(() => [
    servicesLoadError.value && services.value.length > 0
        ? { key: 'services', title: '当前显示的是上次成功加载的服务状态', message: servicesLoadError.value }
        : null,
    metricsLoadError.value && metrics.value.length > 0
        ? { key: 'metrics', title: '当前显示的是上次成功加载的系统指标', message: metricsLoadError.value }
        : null,
].filter((item): item is { key: string; title: string; message: string } => Boolean(item)));

const toast = useToast();
const userStore = useUserStore();
const appStore = useAppStore();
const router = useRouter();
const systemStatusScrollbarAlignment = useScrollbarContentAlignment();

// 判断是否为代理商
const isAgent = computed(() => userStore.user?.role === 'agent');
const isMobileAccountExpanded = ref(false);

// API 基础路径
const apiBase = computed(() => isAgent.value ? '/agent/system' : '/system');

const hydrateCurrentUserEmail = async () => {
    if (!userStore.user || userStore.user.email) return;

    profileRequestController?.abort();
    const requestController = new AbortController();
    profileRequestController = requestController;
    try {
        const res = await authApi.get('/auth/me', { timeout: 5000, signal: requestController.signal });
        if (!componentActive || requestController.signal.aborted) return;
        userStore.updateUser({
            username: res.data.username,
            email: res.data.email || '',
        });
    } catch (error) {
        if (!componentActive || isRequestCanceled(error, requestController.signal)) return;
        console.error('Failed to hydrate current user profile:', error);
    } finally {
        if (profileRequestController === requestController) profileRequestController = null;
    }
};

const openCurrentProfile = () => {
    router.push(isAgent.value ? '/agent-portal/profile' : '/profile');
};

const handleMobileLogout = () => {
    const token = userStore.token;
    markExplicitLogout();
    if (token) void requestServerLogout(token);

    userStore.logout();
    appStore.reset();
    router.push('/login');
};

// 更新时间
const lastUpdated = ref(new Date());
const formattedTime = computed(() => {
    const d = lastUpdated.value;
    const pad = (n: number) => n.toString().padStart(2, '0');
    return `${d.getFullYear()}/${pad(d.getMonth() + 1)}/${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
});

// 加载系统指标（高频）
const loadMetrics = async (): Promise<boolean> => {
    if (isAgent.value) {
        metrics.value = [];
        metricsLoadError.value = '';
        return true;
    }

    metricsRequestController?.abort();
    const requestController = new AbortController();
    metricsRequestController = requestController;
    loadingMetrics.value = true;
    try {
        const res = await api.get<MetricsResponse>(`${apiBase.value}/metrics`, { signal: requestController.signal });
        if (!componentActive || requestController.signal.aborted) return false;
        if (res.data.metrics) {
            metrics.value = res.data.metrics.map((m) => ({
                ...m,
                icon: metricIcons[m.id] || Cpu,
                color: metricColors[m.id] || 'bg-gray-500'
            }));
        }
        metricsLoadError.value = '';
        lastUpdated.value = new Date();
        return true;
    } catch (err) {
        if (!componentActive || isRequestCanceled(err, requestController.signal)) return false;
        metricsLoadError.value = '系统指标刷新失败，请稍后重试';
        console.error('加载系统指标失败', err);
        return false;
    } finally {
        if (metricsRequestController === requestController) {
            metricsRequestController = null;
            loadingMetrics.value = false;
        }
    }
};

// 加载服务状态（低频）
const loadServices = async (): Promise<boolean> => {
    servicesRequestController?.abort();
    const requestController = new AbortController();
    servicesRequestController = requestController;
    loadingServices.value = true;
    try {
        const res = await api.get<ServicesResponse>(`${apiBase.value}/services`, { signal: requestController.signal });
        if (!componentActive || requestController.signal.aborted) return false;
        if (res.data.services) {
            services.value = res.data.services.map((s) => ({
                ...s,
                icon: serviceIcons[s.id] || Server
            }));
        }
        if (!isAgent.value && res.data.incidents) {
            recentIncidents.value = res.data.incidents;
        } else if (isAgent.value) {
            recentIncidents.value = [];
        }
        servicesLoadError.value = '';
        lastUpdated.value = new Date();
        return true;
    } catch (err) {
        if (!componentActive || isRequestCanceled(err, requestController.signal)) return false;
        servicesLoadError.value = '服务状态刷新失败，请稍后重试';
        console.error('加载服务状态失败', err);
        return false;
    } finally {
        if (servicesRequestController === requestController) {
            servicesRequestController = null;
            loadingServices.value = false;
        }
    }
};

// 手动刷新全部
const refreshAll = async () => {
    if (!componentActive) return;
    isRefreshing.value = true;
    try {
        const requests = [loadServices()];
        if (!isAgent.value) requests.unshift(loadMetrics());
        const results = await Promise.all(requests);
        if (!componentActive) return;
        const successCount = results.filter(Boolean).length;

        if (successCount === results.length) {
            toast.show('数据已刷新', currentMode.value.toastType);
        } else if (successCount > 0) {
            toast.warning('部分数据刷新失败');
        } else {
            toast.error('刷新失败，请重试');
        }
    } catch {
        toast.error('刷新失败，请重试');
    } finally {
        if (componentActive) isRefreshing.value = false;
    }
};

const statusConfig: Record<OverallStatusKey, { label: string; icon: Component; color: string; bg: string }> = {
    operational: { label: '正常运行', icon: CheckCircle, color: 'text-green-500', bg: 'bg-green-500/10' },
    degraded: { label: '性能下降', icon: AlertTriangle, color: 'text-amber-500', bg: 'bg-amber-500/10' },
    outage: { label: '服务中断', icon: XCircle, color: 'text-red-500', bg: 'bg-red-500/10' }
};

const servicePulseConfig: Record<OverallStatusKey, { dot: string; text: string }> = {
    operational: { dot: 'bg-green-500', text: '运行正常' },
    degraded: { dot: 'bg-amber-500', text: '性能下降' },
    outage: { dot: 'bg-red-500', text: '服务异常' },
};

const breakerSince = (shared: SharedStatus, withDate: boolean): string => {
    const since = shared.breaker_since ? new Date(shared.breaker_since) : null;
    if (!since || Number.isNaN(since.getTime()) || since.getFullYear() < 2000) return '';
    return withDate ? formatDateTime(shared.breaker_since || '') : since.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false });
};

// The line under the cache row: where shared state lives, or why it is not there right now.
const sharedLine = (shared: SharedStatus, full = false): string => {
    if (shared.breaker === 'fallback') return '已切内存，等 Redis 回来';
    if (shared.breaker === 'open') {
        const since = breakerSince(shared, full);
        return since ? `熔断中 · ${since} 起` : '熔断中';
    }
    const parts = [shared.backend === 'redis' ? 'Redis' : '内存', shared.shape === 'multi' ? '多实例' : '单机'];
    if (shared.shape === 'multi' && shared.instance_id) parts.push(`本实例 ${shared.instance_id}`);
    return parts.join(' · ');
};

const serviceStatusText = (service: ServiceStatus): string => {
    if (service.shared?.breaker === 'open') return '暂时不可用';
    if (service.shared?.breaker === 'fallback') return '降级';
    return servicePulseConfig[service.status]?.text || '状态未知';
};

const overallStatus = computed<OverallStatusKey>(() => {
    if (services.value.some(s => s.status === 'outage')) return 'outage';
    if (services.value.some(s => s.status === 'degraded')) return 'degraded';
    return 'operational';
});

// 平均延迟
const avgLatency = computed(() => {
    if (services.value.length === 0) return 0;
    const total = services.value.reduce((sum, s) => sum + (s.latency ?? 0), 0);
    return Math.round(total / services.value.length);
});

// 平均运行时间
const avgUptime = computed(() => {
    if (services.value.length === 0) return 0;
    const total = services.value.reduce((sum, s) => sum + (s.uptime_seconds ?? 0), 0);
    return Math.round(total / services.value.length);
});

// 异常状态横幅控制
const showStatusBanner = ref(false);
const dismissStatusBanner = () => {
    showStatusBanner.value = false;
};

// 服务状态卡片折叠控制
const isServicesCollapsed = ref(false);

const toggleServicesCollapse = () => {
    isServicesCollapsed.value = !isServicesCollapsed.value;
};

// 初始化状态显示
const initStatusDisplay = () => {
    // 服务状态卡片始终折叠
    isServicesCollapsed.value = true;

    if (overallStatus.value === 'operational') {
        // 正常状态：不显示任何提示
        showStatusBanner.value = false;
    } else {
        // 异常状态：显示警告横幅
        showStatusBanner.value = true;
    }
};

// 定时器（使用 ref 确保每个组件实例有自己的定时器）
const metricsTimer = ref<number | null>(null);
const servicesTimer = ref<number | null>(null);

// 启动定时器
const startTimers = () => {
    if (!componentActive || document.hidden) return;
    // 先清除旧的
    stopTimers();

    const mode = currentMode.value;

    if (!isAgent.value) {
        metricsTimer.value = window.setInterval(() => {
            if (!isRefreshing.value && !document.hidden) loadMetrics();
        }, mode.metricsInterval);
    }

    // 启动 Services 定时器
    servicesTimer.value = window.setInterval(() => {
        if (!isRefreshing.value && !document.hidden) loadServices();
    }, mode.servicesInterval);
};

// 停止定时器
const stopTimers = () => {
    if (metricsTimer.value !== null) {
        clearInterval(metricsTimer.value);
        metricsTimer.value = null;
    }
    if (servicesTimer.value !== null) {
        clearInterval(servicesTimer.value);
        servicesTimer.value = null;
    }
};

const handleVisibilityChange = () => {
    if (!componentActive) return;
    if (document.hidden) {
        stopTimers();
        return;
    }
    if (!isRefreshing.value) {
        void loadServices();
        if (!isAgent.value) void loadMetrics();
    }
    startTimers();
};

// 监听模式切换
watch(selectedMode, (newMode) => {
    startTimers();
    const mode = refreshModes.find(m => m.value === newMode);
    if (mode) {
        const detail = isAgent.value
            ? `服务 ${mode.servicesInterval / 1000}s`
            : `指标 ${mode.metricsInterval / 1000}s / 服务 ${mode.servicesInterval / 1000}s`;
        toast.show(`已切换至${mode.label}，${detail}`, mode.toastType);
    }
});

watch(overallStatus, (status, previousStatus) => {
    if (status === 'operational') {
        showStatusBanner.value = false;
        return;
    }

    if (previousStatus !== status) {
        showStatusBanner.value = true;
    }
});

onMounted(async () => {
    document.addEventListener('visibilitychange', handleVisibilityChange);
    const initialLoads = [loadServices(), hydrateCurrentUserEmail()];
    if (!isAgent.value) initialLoads.unshift(loadMetrics());
    await Promise.all(initialLoads);
    if (!componentActive) return;
    // 启动定时器
    startTimers();
    // 初始化状态显示
    initStatusDisplay();
});

onUnmounted(() => {
    document.removeEventListener('visibilitychange', handleVisibilityChange);
    metricsRequestController?.abort();
    servicesRequestController?.abort();
    profileRequestController?.abort();
    metricsRequestController = null;
    servicesRequestController = null;
    profileRequestController = null;
    componentActive = false;
    stopTimers();
});
</script>

<template>
    <div :ref="systemStatusScrollbarAlignment.setScrollContainer" data-testid="system-status-page" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
        <div :ref="systemStatusScrollbarAlignment.setContentContainer" data-testid="system-status-content" class="space-y-3 md:space-y-4">
        <!-- 工具栏 Teleport 到 Tabs 右侧 -->
        <Teleport to="#page-header-actions" defer>
            <div data-testid="system-status-header-actions" class="grid w-full grid-cols-[minmax(0,1fr)_auto] gap-2 md:flex md:w-full md:items-center xl:w-auto">
            <!-- 刷新模式选择 -->
            <div v-if="!isAgent" data-testid="system-status-mode-select" class="min-w-0 md:flex-1 xl:flex-none">
                <Select v-model="selectedMode" aria-label="刷新模式">
                    <SelectTrigger class="app-control-panel h-8 w-full text-xs border-muted hover:border-primary/50 hover:bg-muted/40 transition-all xl:w-32">
                        <div class="flex items-center">
                            <span :class="cn('w-2 h-2 rounded-full mr-2', currentMode.dotClass)"></span>
                            <SelectValue placeholder="选择模式" />
                        </div>
                    </SelectTrigger>
                    <SelectContent class="bg-background/95 backdrop-blur border-muted">
                        <SelectItem v-for="mode in refreshModes" :key="mode.value" :value="mode.value" class="text-xs">
                            <div class="flex items-center">
                                <span :class="cn('w-2 h-2 rounded-full mr-2', mode.dotClass)"></span>
                                {{ mode.label }}
                            </div>
                        </SelectItem>
                    </SelectContent>
                </Select>
            </div>

            <!-- 更新时间 -->
            <span data-testid="system-status-last-updated" class="flex items-center justify-end font-mono text-xs tabular-nums text-muted-foreground whitespace-nowrap md:justify-start">
                <Clock class="w-3 h-3 inline mr-1" />更新于 {{ formattedTime }}
            </span>

            </div>
        </Teleport>

        <CompactDesktopRefreshButton
            data-testid="system-status-header-refresh"
            label="刷新系统状态"
            :loading="isRefreshing"
            @refresh="refreshAll"
        >
            <Button data-testid="system-status-refresh-button" size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs md:inline-flex md:w-auto" :disabled="isRefreshing" @click="refreshAll">
                <RefreshCw :class="cn('w-3.5 h-3.5 mr-1.5', isRefreshing && 'animate-spin')" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <!-- 异常状态横幅提示 -->
        <div v-if="showStatusBanner && overallStatus !== 'operational'"
            :class="cn(
                'flex items-center justify-between p-3 rounded-lg border animate-in slide-in-from-top duration-300',
                overallStatus === 'outage' ? 'bg-red-500/10 border-red-500/30' : 'bg-amber-500/10 border-amber-500/30'
            )">
            <div class="flex items-center space-x-3">
                <component :is="statusConfig[overallStatus].icon"
                    :class="cn('w-5 h-5 flex-shrink-0', statusConfig[overallStatus].color)" />
                <div>
                    <p :class="cn('text-sm font-medium', overallStatus === 'outage' ? 'text-red-700 dark:text-red-400' : 'text-amber-700 dark:text-amber-400')">
                        {{ statusConfig[overallStatus].label }}
                    </p>
                    <p :class="cn('text-xs', overallStatus === 'outage' ? 'text-red-600/80 dark:text-red-500/80' : 'text-amber-600/80 dark:text-amber-500/80')">
                        {{ overallStatus === 'degraded' ? '部分服务性能下降，请检查服务状态' : '存在服务中断，请立即处理' }}
                    </p>
                </div>
            </div>
            <TooltipButton label="关闭提示" variant="ghost" size="icon" class="h-7 w-7 hover:bg-transparent"
                @click="dismissStatusBanner">
                <XCircle class="w-4 h-4 text-muted-foreground hover:text-foreground" />
            </TooltipButton>
        </div>

        <StaleDataAlert
            v-if="statusWarnings.length > 0"
            :items="statusWarnings"
            :disabled="isRefreshing"
            @retry="refreshAll"
        />

        <Card data-testid="mobile-status-account-card" class="app-content-panel overflow-hidden border-muted shadow-none md:hidden">
            <CardContent class="p-0">
                <button
                    data-testid="mobile-status-account-toggle"
                    type="button"
                    class="flex w-full items-center gap-3 p-3 text-left transition-colors hover:bg-muted/40"
                    :aria-expanded="isMobileAccountExpanded"
                    aria-controls="mobile-status-account-actions"
                    @click="isMobileAccountExpanded = !isMobileAccountExpanded"
                >
                    <IdenticonAvatar
                        :seed="userStore.user?.id || userStore.user?.username || 'user'"
                        :kind="isAgent ? 'agent' : 'admin'"
                        :label="`${userStore.user?.username || '用户'}头像`"
                        size="sm"
                    />
                    <span class="min-w-0 flex-1">
                        <span class="block truncate text-sm font-semibold text-foreground">{{ userStore.user?.username || '当前用户' }}</span>
                        <span class="block truncate text-xs text-muted-foreground">{{ userStore.user?.email || '未设置邮箱' }}</span>
                    </span>
                    <component :is="isMobileAccountExpanded ? ChevronUp : ChevronDown" class="h-4 w-4 shrink-0 text-muted-foreground" />
                </button>
                <div v-if="isMobileAccountExpanded" id="mobile-status-account-actions" data-testid="mobile-status-account-actions" class="grid grid-cols-2 gap-2 border-t border-border px-3 py-2.5">
                    <button data-testid="mobile-status-account-profile" type="button" class="inline-flex h-9 items-center justify-center gap-2 rounded-md border border-border text-sm font-medium text-foreground transition-colors hover:bg-muted" @click="openCurrentProfile">
                        <UserIcon class="h-4 w-4" />
                        个人资料
                    </button>
                    <button data-testid="mobile-status-account-logout" type="button" class="inline-flex h-9 items-center justify-center gap-2 rounded-md border border-destructive/35 text-sm font-medium text-destructive transition-colors hover:bg-destructive/10" @click="handleMobileLogout">
                        <LogOut class="h-4 w-4" />
                        退出登录
                    </button>
                </div>
            </CardContent>
        </Card>

        <!-- 服务状态 -->
        <Card data-testid="system-services-card" class="app-content-panel shadow-none border-muted overflow-hidden md:!mt-0">
            <CardContent class="p-0">
                <!-- 标题栏（可点击展开/折叠） -->
                <div class="p-4 cursor-pointer hover:bg-background/70 transition-colors" @click="toggleServicesCollapse">
                    <div data-testid="system-services-header" class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
                        <div class="flex items-center justify-between">
                            <h3 class="text-sm font-semibold flex items-center">
                                <Server class="w-4 h-4 mr-2 text-primary" /> 服务状态
                                <span class="ml-2 hidden font-mono text-xs tabular-nums text-muted-foreground font-normal md:inline">
                                ({{ services.length }} 个服务)
                            </span>
                            </h3>
                            <component
                                :is="isServicesCollapsed ? ChevronDown : ChevronUp"
                                class="w-4 h-4 text-muted-foreground transition-transform duration-300 md:hidden"
                            />
                        </div>
                        <div data-testid="system-services-mobile-summary" :class="['grid gap-2 text-xs md:hidden', isAgent ? 'grid-cols-1' : 'grid-cols-3']">
                            <div data-testid="system-services-mobile-services" class="flex items-center justify-between rounded-md bg-background/70 px-2 py-1.5">
                                <p class="text-muted-foreground">服务</p>
                                <p class="font-mono font-medium tabular-nums">{{ services.length }} 个</p>
                            </div>
                            <div v-if="!isAgent" data-testid="system-services-mobile-latency" class="flex items-center justify-between rounded-md bg-background/70 px-2 py-1.5">
                                <p class="text-muted-foreground">延迟</p>
                                <p class="font-mono font-medium tabular-nums">{{ avgLatency }}ms</p>
                            </div>
                            <div v-if="!isAgent" data-testid="system-services-mobile-uptime" class="flex items-center justify-between rounded-md bg-background/70 px-2 py-1.5">
                                <p class="text-muted-foreground">运行</p>
                                <p data-testid="system-services-mobile-uptime-value" class="font-mono font-medium tabular-nums">{{ formatCompactServiceUptime(avgUptime) }}</p>
                            </div>
                        </div>
                        <div v-if="!isAgent" data-testid="system-services-desktop-summary" class="hidden items-center space-x-3 text-xs text-muted-foreground md:flex">
                            <span>平均:</span>
                            <div class="flex items-center space-x-1">
                                <Activity class="w-3.5 h-3.5" />
                                <span>延迟 <span class="font-mono font-medium tabular-nums text-foreground">{{ avgLatency }}ms</span></span>
                            </div>
                            <div class="flex items-center space-x-1">
                                <Clock class="w-3.5 h-3.5" />
                                <span>运行 <span class="font-mono font-medium tabular-nums text-foreground">{{ formatServiceUptime(avgUptime) }}</span></span>
                            </div>
                            <component
                                :is="isServicesCollapsed ? ChevronDown : ChevronUp"
                                class="w-4 h-4 text-muted-foreground transition-transform duration-300"
                            />
                        </div>
                    </div>
                </div>

                <!-- 可折叠内容区域 -->
                <Transition name="collapse-panel-fade">
                <div
                    v-show="!isServicesCollapsed"
                    class="collapse-panel-transition collapse-panel-fade"
                    data-testid="system-services-collapse"
                >
                    <div class="p-4 pt-4">
                        <!-- 加载中 -->
                        <ListLoadingState v-if="loadingServices && services.length === 0" message="正在加载服务状态..." />
                        <!-- 服务列表 -->
                        <div v-else-if="services.length > 0" data-testid="system-services-grid" class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-3">
                            <Tooltip v-for="service in services" :key="service.id">
                                <TooltipTrigger as-child>
                                    <div :class="cn('p-3 rounded-lg border transition-all cursor-default', statusConfig[service.status]?.bg || 'bg-background/70', 'border-border/50 hover:border-primary/20')">
                                        <div class="flex items-center justify-between mb-2">
                                            <div class="flex items-center space-x-2">
                                                <component :is="service.icon" class="w-4 h-4 text-muted-foreground" />
                                                <span class="font-medium text-sm">{{ service.name }}</span>
                                            </div>
                                            <component :is="statusConfig[service.status]?.icon || CheckCircle" :class="cn('w-4 h-4', statusConfig[service.status]?.color || 'text-green-500')" />
                                        </div>
                                        <div v-if="!isAgent" class="flex items-center justify-between text-xs text-muted-foreground mb-1.5">
                                            <div class="flex items-center space-x-1.5">
                                                <span class="font-mono tabular-nums">延迟: {{ service.latency }}ms</span>
                                                <span
                                                    :class="cn('w-1.5 h-1.5 rounded-full animate-pulse', servicePulseConfig[service.status]?.dot || 'bg-slate-400')"></span>
                                            </div>
                                            <span
                                                :class="cn('whitespace-nowrap text-[10px]', statusConfig[service.status]?.color || 'text-muted-foreground')">
                                                {{ serviceStatusText(service) }}
                                            </span>
                                        </div>
                                        <div v-if="!isAgent" class="font-mono text-xs tabular-nums text-muted-foreground">
                                            {{ formatServiceUptime(service.uptime_seconds ?? 0) }}
                                        </div>
                                        <div
                                            v-if="!isAgent && service.shared"
                                            data-testid="system-service-shared"
                                            :class="cn('mt-1 truncate text-xs', service.shared.breaker === 'closed' ? 'text-muted-foreground' : statusConfig[service.status]?.color || 'text-muted-foreground')"
                                        >
                                            {{ sharedLine(service.shared) }}
                                        </div>
                                    </div>
                                </TooltipTrigger>
                                <TooltipContent v-if="!isAgent" side="bottom" class="text-xs">
                                    <p>启动时间: {{ formatDateTime(service.start_time || '') }}</p>
                                    <p v-if="service.shared">{{ sharedLine(service.shared, true) }}</p>
                                </TooltipContent>
                            </Tooltip>
                        </div>
                        <!-- 无数据 -->
                        <ListEmptyState v-else :icon="Server" message="暂无服务状态数据" compact />
                    </div>
                </div>
                </Transition>
            </CardContent>
        </Card>

        <!-- 系统指标 -->
        <Card v-if="!isAgent" class="app-content-panel shadow-none border-muted">
            <CardContent class="p-4">
                <h3 class="mb-4 flex items-center border-b border-border/60 pb-3 text-sm font-semibold">
                    <Cpu class="w-4 h-4 mr-2 text-primary" /> 系统指标
                </h3>
                <!-- 加载中 -->
                <ListLoadingState v-if="loadingMetrics && metrics.length === 0" message="正在加载系统指标..." />
                <!-- 指标列表 -->
                <div v-else-if="metrics.length > 0" data-testid="system-metrics-grid" class="grid xl:grid-cols-4 gap-4">
                    <div v-for="metric in metrics" :key="metric.name" class="space-y-2">
                        <div class="flex items-center justify-between">
                            <div class="flex items-center space-x-2">
                                <component :is="metric.icon" class="w-4 h-4 text-muted-foreground" />
                                <span class="text-sm">{{ metric.name }}</span>
                            </div>
                            <span class="font-mono text-sm font-semibold tabular-nums">{{ metric.value }}{{ metric.unit }}</span>
                        </div>
                        <!-- 双色进度条 -->
                        <div class="relative h-2 bg-muted rounded-full overflow-hidden">
                            <div :class="cn('absolute inset-y-0 left-0 rounded-full transition-all duration-300', metric.color)"
                                :style="{ width: `${(metric.value / metric.max) * 100}%` }"></div>
                            <div v-if="metric.process_value > 0"
                                class="absolute inset-y-0 left-0 rounded-full bg-primary transition-all duration-300"
                                :style="{ width: `${(metric.process_value / metric.max) * 100}%` }"></div>
                        </div>
                        <!-- 总量 / 已用 -->
                        <div class="flex items-center justify-between font-mono text-[10px] tabular-nums text-muted-foreground">
                            <span>{{ metric.total }} / {{ metric.used }}</span>
                            <span v-if="metric.process_value > 0" class="text-primary font-medium">程序 {{ metric.process_value }}{{ metric.unit }}</span>
                        </div>
                    </div>
                </div>
                <!-- 无数据 -->
                <ListEmptyState v-else :icon="Cpu" message="暂无系统指标数据" compact />
            </CardContent>
        </Card>

        <!-- 最近事件 -->
        <Card v-if="!isAgent" class="app-content-panel shadow-none border-muted">
            <CardContent class="p-4">
                <h3 class="mb-4 flex items-center border-b border-border/60 pb-3 text-sm font-semibold">
                    <AlertTriangle class="w-4 h-4 mr-2 text-primary" /> 最近事件
                </h3>
                <div v-if="recentIncidents.length > 0" class="space-y-3">
                    <div v-for="incident in recentIncidents" :key="incident.id"
                        class="rounded-lg border border-border/50 bg-muted/15 p-3 transition-colors hover:bg-muted/30">
                        <div class="flex items-center justify-between mb-1">
                            <span class="font-medium text-sm">{{ incident.title }}</span>
                            <div class="flex items-center space-x-2">
                                <Badge :class="cn('whitespace-nowrap text-[10px]',
                                    incident.status === 'resolved' ? 'bg-green-500/10 text-green-500' :
                                    incident.status === 'investigating' ? 'bg-amber-500/10 text-amber-500' : 'bg-red-500/10 text-red-500')">
                                    {{ incident.status === 'resolved' ? '已解决' :
                                       incident.status === 'investigating' ? '调查中' : '进行中' }}
                                </Badge>
                                <span class="font-mono text-xs tabular-nums text-muted-foreground">{{ incident.time }}</span>
                            </div>
                        </div>
                        <p class="text-xs text-muted-foreground">{{ incident.desc }}</p>
                    </div>
                </div>
                <div v-else data-testid="system-incidents-empty" class="text-center py-3 text-muted-foreground md:py-6">
                    <CheckCircle data-testid="system-incidents-empty-icon" class="hidden w-8 h-8 mx-auto mb-2 text-green-500/50 md:block" />
                    <p class="text-sm">系统运行正常，无异常事件</p>
                </div>
            </CardContent>
        </Card>
        </div>
    </div>
</template>
