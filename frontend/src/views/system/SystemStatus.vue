<script setup lang="ts">
import { ref, onMounted, onUnmounted, computed, watch } from 'vue';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Textarea } from '@/components/ui/textarea';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Switch } from '@/components/ui/switch';
import { useToast } from '@/composables/useToast';
import { useUserStore } from '@/stores/user';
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
    CheckCircle, AlertTriangle, XCircle, RefreshCw, Clock, Wifi, Loader2,
    ChevronUp, ChevronDown, ShieldCheck, KeyRound
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import type { Component } from 'vue';

type OverallStatusKey = 'operational' | 'degraded' | 'outage';

interface RawServiceStatus {
    id: string;
    name: string;
    status: OverallStatusKey;
    latency: number;
    uptime: string;
    uptime_seconds: number;
    start_time: string;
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

interface AppKeyReencryptionFailure {
    app_id: string;
    name: string;
    field: string;
    error: string;
}

interface AppKeyReencryptionResult {
    dry_run: boolean;
    total_apps: number;
    checked_apps: number;
    reencrypted_apps: number;
    skipped_apps: number;
    total_fields: number;
    checked_fields: number;
    reencrypted_fields: number;
    failed_fields: number;
    failures: AppKeyReencryptionFailure[];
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
const jwtCollapsed = ref(true);
const jwtActing = ref<'rotate' | 'invalidate' | ''>('');
const appKeyActing = ref<'dry-run' | 'execute' | ''>('');
const appKeyConfirmText = ref('');
const appKeyReencryptResult = ref<AppKeyReencryptionResult | null>(null);
const savingSecurity = ref(false);
const jwtState = ref({
    version: 1,
    secret_preview: '',
    access_token_expire: 0,
    refresh_token_expire: 0,
});
const captchaState = ref({
    enabled: true,
    complexity: 'medium' as 'low' | 'medium' | 'high',
    lock_enabled: true,
    userip_window_seconds: 300,
    userip_max_fails: 5,
    userip_lock_seconds: 900,
    ip_window_seconds: 300,
    ip_max_fails: 20,
    ip_lock_seconds: 900,
});
const captchaLevels = [
    { value: 'low', label: '低复杂度' },
    { value: 'medium', label: '中复杂度' },
    { value: 'high', label: '高复杂度' },
] as const;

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

// 判断是否为代理商
const isAgent = computed(() => userStore.user?.role === 'agent');

// API 基础路径
const apiBase = computed(() => isAgent.value ? '/agent/system' : '/system');

// 更新时间
const lastUpdated = ref(new Date());
const formattedTime = computed(() => {
    const d = lastUpdated.value;
    const pad = (n: number) => n.toString().padStart(2, '0');
    return `${d.getFullYear()}/${pad(d.getMonth() + 1)}/${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
});

const loadJWTState = async (): Promise<boolean> => {
    // 代理商跳过安全配置加载
    if (isAgent.value) return true;
    
    try {
        const res = await api.get('system/security');
        Object.assign(jwtState.value, res.data.jwt);
        if (res.data.captcha) {
            captchaState.value.enabled = !!res.data.captcha.enabled;
            captchaState.value.complexity = res.data.captcha.complexity ?? 'medium';
            captchaState.value.lock_enabled = !!res.data.captcha.lock_enabled;
            captchaState.value.userip_window_seconds = res.data.captcha.userip_window_seconds ?? 300;
            captchaState.value.userip_max_fails = res.data.captcha.userip_max_fails ?? 5;
            captchaState.value.userip_lock_seconds = res.data.captcha.userip_lock_seconds ?? 900;
            captchaState.value.ip_window_seconds = res.data.captcha.ip_window_seconds ?? 300;
            captchaState.value.ip_max_fails = res.data.captcha.ip_max_fails ?? 20;
            captchaState.value.ip_lock_seconds = res.data.captcha.ip_lock_seconds ?? 900;
        }
        return true;
    } catch (err) {
        console.error('加载安全配置失败', err);
        return false;
    }
};

const saveCaptchaSettings = async () => {
    savingSecurity.value = true;
    try {
        await api.put('system/security', {
            captcha_enabled: captchaState.value.enabled,
            captcha_complexity: captchaState.value.complexity,
            captcha_lock_enabled: captchaState.value.lock_enabled,
            captcha_lock_userip_window_seconds: captchaState.value.userip_window_seconds,
            captcha_lock_userip_max_fails: captchaState.value.userip_max_fails,
            captcha_lock_userip_lock_seconds: captchaState.value.userip_lock_seconds,
            captcha_lock_ip_window_seconds: captchaState.value.ip_window_seconds,
            captcha_lock_ip_max_fails: captchaState.value.ip_max_fails,
            captcha_lock_ip_lock_seconds: captchaState.value.ip_lock_seconds,
        });
        toast.success('安全配置已保存');
        await loadJWTState();
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '保存失败'));
    } finally {
        savingSecurity.value = false;
    }
};

const doJWTAction = async (action: 'rotate' | 'invalidate') => {
    jwtActing.value = action;
    try {
        await api.post('system/security/jwt', { action });
        toast.success(action === 'rotate' ? 'JWT 已轮换' : '现有令牌已失效');
        await loadJWTState();
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '操作失败'));
    } finally {
        jwtActing.value = '';
    }
};

const runAppKeyReencryption = async (dryRun: boolean) => {
    if (!dryRun && appKeyConfirmText.value.trim() !== 'REENCRYPT') {
        toast.error('请输入 REENCRYPT 后再执行');
        return;
    }

    appKeyActing.value = dryRun ? 'dry-run' : 'execute';
    try {
        const res = await api.post<AppKeyReencryptionResult>('system/security/app-keys/reencrypt', {
            dry_run: dryRun,
            confirm: !dryRun,
        });
        appKeyReencryptResult.value = res.data;
        if (dryRun) {
            toast.success(res.data.failed_fields === 0 ? '应用密钥 dry-run 通过' : '应用密钥 dry-run 存在失败字段');
        } else {
            toast.success(res.data.failed_fields === 0 ? '应用密钥已重加密' : '应用密钥重加密完成但存在失败字段');
        }
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '应用密钥重加密失败'));
    } finally {
        appKeyActing.value = '';
    }
};

// 加载系统指标（高频）
const loadMetrics = async (): Promise<boolean> => {
    loadingMetrics.value = true;
    try {
        const res = await api.get<MetricsResponse>(`${apiBase.value}/metrics`);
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
        metricsLoadError.value = '系统指标刷新失败，请稍后重试';
        console.error('加载系统指标失败', err);
        return false;
    } finally {
        loadingMetrics.value = false;
    }
};

// 加载服务状态（低频）
const loadServices = async (): Promise<boolean> => {
    loadingServices.value = true;
    try {
        const res = await api.get<ServicesResponse>(`${apiBase.value}/services`);
        if (res.data.services) {
            services.value = res.data.services.map((s) => ({
                ...s,
                icon: serviceIcons[s.id] || Server
            }));
        }
        if (res.data.incidents) {
            recentIncidents.value = res.data.incidents;
        }
        servicesLoadError.value = '';
        lastUpdated.value = new Date();
        return true;
    } catch (err) {
        servicesLoadError.value = '服务状态刷新失败，请稍后重试';
        console.error('加载服务状态失败', err);
        return false;
    } finally {
        loadingServices.value = false;
    }
};

// 手动刷新全部
const refreshAll = async () => {
    isRefreshing.value = true;
    try {
        const results = await Promise.all([loadMetrics(), loadServices(), loadJWTState()]);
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
        isRefreshing.value = false;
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

const overallStatus = computed<OverallStatusKey>(() => {
    if (services.value.some(s => s.status === 'outage')) return 'outage';
    if (services.value.some(s => s.status === 'degraded')) return 'degraded';
    return 'operational';
});

// 平均延迟
const avgLatency = computed(() => {
    if (services.value.length === 0) return 0;
    const total = services.value.reduce((sum, s) => sum + s.latency, 0);
    return Math.round(total / services.value.length);
});

// 平均运行时间
const avgUptime = computed(() => {
    if (services.value.length === 0) return 0;
    const total = services.value.reduce((sum, s) => sum + s.uptime_seconds, 0);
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
    // 先清除旧的
    stopTimers();

    const mode = currentMode.value;

    // 启动 Metrics 定时器
    metricsTimer.value = window.setInterval(() => {
        if (!isRefreshing.value) loadMetrics();
    }, mode.metricsInterval);

    // 启动 Services 定时器
    servicesTimer.value = window.setInterval(() => {
        if (!isRefreshing.value) loadServices();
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

// 监听模式切换
watch(selectedMode, (newMode) => {
    startTimers();
    const mode = refreshModes.find(m => m.value === newMode);
    if (mode) {
        toast.show(`已切换至${mode.label}，指标 ${mode.metricsInterval / 1000}s / 服务 ${mode.servicesInterval / 1000}s`, mode.toastType);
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
    // 初始加载
    await Promise.all([loadMetrics(), loadServices(), loadJWTState()]);
    // 启动定时器
    startTimers();
    // 初始化状态显示
    initStatusDisplay();
});

onUnmounted(() => {
    stopTimers();
});
</script>

<template>
    <div class="flex-1 overflow-y-auto p-4 space-y-4 animate-in fade-in duration-300">
        <!-- 工具栏 Teleport 到 Tabs 右侧 -->
        <Teleport to="#page-header-actions" defer>
            <!-- 刷新模式选择 -->
            <Select v-model="selectedMode">
                <SelectTrigger class="w-32 h-8 text-xs bg-background/50 border-muted hover:border-primary/50 hover:bg-background/80 transition-all">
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

            <!-- 更新时间 -->
            <span class="text-xs text-muted-foreground whitespace-nowrap">
                <Clock class="w-3 h-3 inline mr-1" />更新于 {{ formattedTime }}
            </span>

            <!-- 刷新按钮 -->
            <Button size="sm" variant="outline" class="h-8 text-xs" :disabled="isRefreshing" @click="refreshAll">
                <RefreshCw :class="cn('w-3.5 h-3.5 mr-1.5', isRefreshing && 'animate-spin')" /> 刷新
            </Button>
        </Teleport>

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
            <Button variant="ghost" size="icon" tooltip="关闭提示" class="h-7 w-7 hover:bg-transparent"
                @click="dismissStatusBanner">
                <XCircle class="w-4 h-4 text-muted-foreground hover:text-foreground" />
            </Button>
        </div>

        <StaleDataAlert
            v-if="statusWarnings.length > 0"
            :items="statusWarnings"
            :disabled="isRefreshing"
            @retry="refreshAll"
        />

        <!-- 服务状态 -->
        <Card class="shadow-none border-muted overflow-hidden">
            <CardContent class="p-0">
                <!-- 标题栏（可点击展开/折叠） -->
                <div class="p-4 cursor-pointer hover:bg-background/70 transition-colors" @click="toggleServicesCollapse">
                    <div class="flex items-center justify-between">
                        <h3 class="font-bold flex items-center">
                            <Server class="w-4 h-4 mr-2 text-primary" /> 服务状态
                            <span class="ml-2 text-xs text-muted-foreground font-normal">
                                ({{ services.length }} 个服务)
                            </span>
                        </h3>
                        <div class="flex items-center space-x-3 text-xs text-muted-foreground">
                            <span>平均:</span>
                            <div class="flex items-center space-x-1">
                                <Activity class="w-3.5 h-3.5" />
                                <span>延迟 <span class="font-medium text-foreground">{{ avgLatency }}ms</span></span>
                            </div>
                            <div class="flex items-center space-x-1">
                                <Clock class="w-3.5 h-3.5" />
                                <span>运行 <span class="font-medium text-foreground">{{ formatServiceUptime(avgUptime) }}</span></span>
                            </div>
                            <component
                                :is="isServicesCollapsed ? ChevronDown : ChevronUp"
                                class="w-4 h-4 text-muted-foreground transition-transform duration-300"
                            />
                        </div>
                    </div>
                </div>

                <!-- 可折叠内容区域 -->
                <div v-show="!isServicesCollapsed">
                    <div class="p-4 pt-4">
                        <!-- 加载中 -->
                        <div v-if="loadingServices && services.length === 0" class="flex justify-center py-8">
                            <Loader2 class="w-6 h-6 animate-spin text-primary" />
                        </div>
                        <!-- 服务列表 -->
                        <div v-else-if="services.length > 0" class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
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
                                        <!-- 延迟 + 心跳指示 -->
                                        <div class="flex items-center justify-between text-xs text-muted-foreground mb-1.5">
                                            <div class="flex items-center space-x-1.5">
                                                <span>延迟: {{ service.latency }}ms</span>
                                                <span
                                                    :class="cn('w-1.5 h-1.5 rounded-full animate-pulse', servicePulseConfig[service.status]?.dot || 'bg-slate-400')"></span>
                                            </div>
                                            <span
                                                :class="cn('text-[10px]', statusConfig[service.status]?.color || 'text-muted-foreground')">
                                                {{ servicePulseConfig[service.status]?.text || '状态未知' }}
                                            </span>
                                        </div>
                                        <!-- 运行时间 -->
                                        <div class="text-xs text-muted-foreground">
                                            {{ formatServiceUptime(service.uptime_seconds) }}
                                        </div>
                                    </div>
                                </TooltipTrigger>
                                <TooltipContent side="bottom" class="text-xs">
                                    <p>启动时间: {{ service.start_time }}</p>
                                </TooltipContent>
                            </Tooltip>
                        </div>
                        <!-- 无数据 -->
                        <div v-else class="text-center py-8 text-muted-foreground text-sm">
                            暂无服务状态数据
                        </div>
                    </div>
                </div>
            </CardContent>
        </Card>

        <!-- 安全配置（仅管理员可见） -->
        <Card v-if="!isAgent" class="shadow-none border-muted overflow-hidden">
            <CardContent class="p-0">
                <div class="p-4 cursor-pointer hover:bg-background/70 transition-colors" @click="jwtCollapsed = !jwtCollapsed">
                    <div class="flex items-center justify-between gap-3">
                        <div>
                            <h3 class="font-bold flex items-center">
                                <ShieldCheck class="w-4 h-4 mr-2 text-primary" /> 安全配置
                            </h3>
                            <p class="text-xs text-muted-foreground mt-1">管理后台登录验证码配置，并保留 JWT 状态与安全操作</p>
                        </div>
                        <div class="flex items-center space-x-3 text-xs text-muted-foreground">
                            <Badge variant="secondary">v{{ jwtState.version }}</Badge>
                            <component
                                :is="jwtCollapsed ? ChevronDown : ChevronUp"
                                class="w-4 h-4 text-muted-foreground transition-transform duration-300"
                            />
                        </div>
                    </div>
                </div>

                <div v-show="!jwtCollapsed" class="p-4 pt-0 space-y-4">
                    <div class="rounded-lg border border-border/50 bg-background/70 p-4 space-y-4">
                        <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
                            <div>
                                <div class="text-sm font-medium">图形验证码</div>
                                <p class="text-xs text-muted-foreground mt-1">控制后台登录是否展示验证码，以及验证码复杂度档位。</p>
                            </div>
                            <div class="flex items-center gap-3">
                                <span class="text-sm text-muted-foreground">启用</span>
                                <Switch v-model="captchaState.enabled" @click.stop />
                            </div>
                        </div>

                        <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
                            <div class="space-y-1">
                                <div class="text-sm font-medium">验证码复杂度</div>
                                <p class="text-xs text-muted-foreground">低 / 中 / 高 三档会影响字符长度与干扰程度。</p>
                            </div>
                            <div class="flex items-center gap-3">
                                <Select v-model="captchaState.complexity">
                                    <SelectTrigger class="w-40" @click.stop>
                                        <SelectValue placeholder="选择复杂度" />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="level in captchaLevels" :key="level.value" :value="level.value">
                                            {{ level.label }}
                                        </SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                        </div>

                        <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between border-t pt-4">
                            <div>
                                <div class="text-sm font-medium">验证码失败锁定</div>
                                <p class="text-xs text-muted-foreground mt-1">按 用户名+IP 与纯 IP 双层统计错误次数，达到阈值后临时锁定登录。</p>
                            </div>
                            <div class="flex items-center gap-3">
                                <span class="text-sm text-muted-foreground">启用</span>
                                <Switch v-model="captchaState.lock_enabled" @click.stop />
                            </div>
                        </div>

                        <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
                            <div class="rounded-lg border bg-background/40 p-4 space-y-3">
                                <div class="text-sm font-medium">用户名 + IP</div>
                                <div class="grid grid-cols-3 gap-3">
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>窗口秒数</span>
                                        <input v-model.number="captchaState.userip_window_seconds" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>最大失败</span>
                                        <input v-model.number="captchaState.userip_max_fails" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>锁定秒数</span>
                                        <input v-model.number="captchaState.userip_lock_seconds" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                </div>
                            </div>

                            <div class="rounded-lg border bg-background/40 p-4 space-y-3">
                                <div class="text-sm font-medium">纯 IP 兜底</div>
                                <div class="grid grid-cols-3 gap-3">
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>窗口秒数</span>
                                        <input v-model.number="captchaState.ip_window_seconds" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>最大失败</span>
                                        <input v-model.number="captchaState.ip_max_fails" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>锁定秒数</span>
                                        <input v-model.number="captchaState.ip_lock_seconds" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                </div>
                            </div>
                        </div>

                        <div class="flex justify-end">
                            <Button size="sm" @click.stop="saveCaptchaSettings" :disabled="savingSecurity">
                                <Loader2 v-if="savingSecurity" class="w-4 h-4 mr-2 animate-spin" />
                                保存配置
                            </Button>
                        </div>
                    </div>

                    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
                        <div class="min-h-[88px] rounded-lg border border-border/50 bg-background/70 px-3 py-2.5">
                            <div class="flex items-center gap-2 text-xs text-muted-foreground">
                                <Clock class="w-3.5 h-3.5" />
                                Access Token
                            </div>
                            <div class="text-base font-bold mt-1.5">{{ jwtState.access_token_expire }} 秒</div>
                        </div>

                        <div class="min-h-[88px] rounded-lg border border-border/50 bg-background/70 px-3 py-2.5">
                            <div class="flex items-center gap-2 text-xs text-muted-foreground">
                                <Clock class="w-3.5 h-3.5" />
                                Refresh Token
                            </div>
                            <div class="text-base font-bold mt-1.5">{{ jwtState.refresh_token_expire }} 秒</div>
                        </div>

                        <div class="flex min-h-[88px] flex-col rounded-lg border border-border/50 bg-background/70 px-3 py-2.5">
                            <div>
                                <div class="flex items-center gap-2 text-xs text-muted-foreground">
                                    <KeyRound class="w-3.5 h-3.5" />
                                    密钥预览
                                </div>
                                <div class="font-mono text-xs mt-1.5 break-all leading-5">{{ jwtState.secret_preview }}</div>
                            </div>

                            <div class="mt-auto flex justify-end gap-2 pt-2">
                                <Button size="sm" @click.stop="doJWTAction('rotate')" :disabled="jwtActing !== ''">
                                    <Loader2 v-if="jwtActing === 'rotate'" class="w-4 h-4 mr-2 animate-spin" />
                                    轮换 JWT
                                </Button>
                                <Button size="sm" variant="destructive" @click.stop="doJWTAction('invalidate')" :disabled="jwtActing !== ''">
                                    <Loader2 v-if="jwtActing === 'invalidate'" class="w-4 h-4 mr-2 animate-spin" />
                                    现有令牌全部失效
                                </Button>
                            </div>
                        </div>
                    </div>

                    <div class="rounded-lg border border-border/50 bg-background/70 p-4 space-y-4">
                        <div class="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
                            <div class="space-y-1">
                                <div class="text-sm font-medium">应用密钥重加密</div>
                                <p class="text-xs text-muted-foreground">重新封装应用通信密钥、签名密钥和动态模式私钥密文。</p>
                            </div>
                            <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
                                <Button size="sm" variant="outline" @click.stop="runAppKeyReencryption(true)" :disabled="appKeyActing !== ''">
                                    <Loader2 v-if="appKeyActing === 'dry-run'" class="w-4 h-4 mr-2 animate-spin" />
                                    Dry-run
                                </Button>
                                <Button
                                    size="sm"
                                    variant="destructive"
                                    @click.stop="runAppKeyReencryption(false)"
                                    :disabled="appKeyActing !== '' || appKeyConfirmText.trim() !== 'REENCRYPT'"
                                >
                                    <Loader2 v-if="appKeyActing === 'execute'" class="w-4 h-4 mr-2 animate-spin" />
                                    执行重加密
                                </Button>
                            </div>
                        </div>

                        <div class="grid grid-cols-1 lg:grid-cols-[minmax(0,1fr)_240px] gap-3">
                            <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
                                <div class="rounded-md border bg-background/40 px-3 py-2">
                                    <div class="text-xs text-muted-foreground">应用</div>
                                    <div class="text-base font-semibold mt-1">{{ appKeyReencryptResult?.checked_apps ?? 0 }}/{{ appKeyReencryptResult?.total_apps ?? 0 }}</div>
                                </div>
                                <div class="rounded-md border bg-background/40 px-3 py-2">
                                    <div class="text-xs text-muted-foreground">字段</div>
                                    <div class="text-base font-semibold mt-1">{{ appKeyReencryptResult?.checked_fields ?? 0 }}/{{ appKeyReencryptResult?.total_fields ?? 0 }}</div>
                                </div>
                                <div class="rounded-md border bg-background/40 px-3 py-2">
                                    <div class="text-xs text-muted-foreground">已写回</div>
                                    <div class="text-base font-semibold mt-1">{{ appKeyReencryptResult?.reencrypted_fields ?? 0 }}</div>
                                </div>
                                <div class="rounded-md border bg-background/40 px-3 py-2">
                                    <div class="text-xs text-muted-foreground">失败</div>
                                    <div class="text-base font-semibold mt-1">{{ appKeyReencryptResult?.failed_fields ?? 0 }}</div>
                                </div>
                            </div>

                            <label class="space-y-1 text-xs text-muted-foreground">
                                <span>确认执行</span>
                                <input
                                    v-model="appKeyConfirmText"
                                    type="text"
                                    autocomplete="off"
                                    class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground"
                                    placeholder="REENCRYPT"
                                    @click.stop
                                />
                            </label>
                        </div>

                        <div v-if="appKeyReencryptResult?.failures.length" class="space-y-2">
                            <div class="text-xs font-medium text-destructive">失败明细</div>
                            <Textarea
                                readonly
                                class="min-h-[96px] font-mono text-xs"
                                :model-value="appKeyReencryptResult.failures.map(item => `${item.app_id} ${item.field}: ${item.error}`).join('\n')"
                            />
                        </div>
                    </div>
                </div>
            </CardContent>
        </Card>

        <!-- 系统指标 -->
        <Card class="shadow-none border-muted">
            <CardContent class="p-4">
                <h3 class="font-bold mb-4 flex items-center">
                    <Cpu class="w-4 h-4 mr-2 text-primary" /> 系统指标
                </h3>
                <!-- 加载中 -->
                <div v-if="loadingMetrics && metrics.length === 0" class="flex justify-center py-8">
                    <Loader2 class="w-6 h-6 animate-spin text-primary" />
                </div>
                <!-- 指标列表 -->
                <div v-else-if="metrics.length > 0" class="grid md:grid-cols-4 gap-4">
                    <div v-for="metric in metrics" :key="metric.name" class="space-y-2">
                        <div class="flex items-center justify-between">
                            <div class="flex items-center space-x-2">
                                <component :is="metric.icon" class="w-4 h-4 text-muted-foreground" />
                                <span class="text-sm">{{ metric.name }}</span>
                            </div>
                            <span class="text-sm font-bold">{{ metric.value }}{{ metric.unit }}</span>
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
                        <div class="flex items-center justify-between text-[10px] text-muted-foreground">
                            <span>{{ metric.total }} / {{ metric.used }}</span>
                            <span v-if="metric.process_value > 0" class="text-primary font-medium">程序 {{ metric.process_value }}{{ metric.unit }}</span>
                        </div>
                    </div>
                </div>
                <!-- 无数据 -->
                <div v-else class="text-center py-8 text-muted-foreground text-sm">
                    暂无系统指标数据
                </div>
            </CardContent>
        </Card>

        <!-- 最近事件 -->
        <Card class="shadow-none border-muted">
            <CardContent class="p-4">
                <h3 class="font-bold mb-4 flex items-center">
                    <AlertTriangle class="w-4 h-4 mr-2 text-primary" /> 最近事件
                </h3>
                <div v-if="recentIncidents.length > 0" class="space-y-3">
                    <div v-for="incident in recentIncidents" :key="incident.id"
                        class="rounded-lg border border-border/50 bg-background/70 p-3">
                        <div class="flex items-center justify-between mb-1">
                            <span class="font-medium text-sm">{{ incident.title }}</span>
                            <div class="flex items-center space-x-2">
                                <Badge :class="cn('text-[10px]',
                                    incident.status === 'resolved' ? 'bg-green-500/10 text-green-500' :
                                    incident.status === 'investigating' ? 'bg-amber-500/10 text-amber-500' : 'bg-red-500/10 text-red-500')">
                                    {{ incident.status === 'resolved' ? '已解决' :
                                       incident.status === 'investigating' ? '调查中' : '进行中' }}
                                </Badge>
                                <span class="text-xs text-muted-foreground">{{ incident.time }}</span>
                            </div>
                        </div>
                        <p class="text-xs text-muted-foreground">{{ incident.desc }}</p>
                    </div>
                </div>
                <div v-else class="text-center py-6 text-muted-foreground">
                    <CheckCircle class="w-8 h-8 mx-auto mb-2 text-green-500/50" />
                    <p class="text-sm">系统运行正常，无异常事件</p>
                </div>
            </CardContent>
        </Card>
    </div>
</template>
