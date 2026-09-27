/******************************************************************************
 *  File: frontend/src/views/license/SessionMonitor.vue
 *  Description: Vue component SessionMonitor for SessionMonitor, with script setup and template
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
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { useRoute, useRouter } from 'vue-router';
import api from '@/lib/axios';
import { formatDateTime } from '@/utils/formatters';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Label } from '@/components/ui/label';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import UserIdentity from '@/components/UserIdentity.vue';
import IPLocationText from '@/components/IPLocationText.vue';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
    DialogFooter,
} from '@/components/ui/dialog';
import {
    MonitorPlay, RefreshCw,
    Eye, LogOut, AlertTriangle, Smartphone, Monitor,
    Laptop, Globe, Clock, Zap, HelpCircle, Lightbulb, ChevronLeft, ChevronRight, XCircle,
    Settings, Info
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { useToast } from '@/composables/useToast';
import { useAppStore } from '@/stores/app';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { getErrorMessage } from '@/utils/errors';

const router = useRouter();
const route = useRoute();
const toast = useToast();
const appStore = useAppStore();
const { isWideDesktopViewport } = useAdminViewport();
const sessionMonitorScrollbarAlignment = useScrollbarContentAlignment();

// 设备绑定状态提示
const bindDeviceDisabled = ref(false);
const showBindWarning = ref(true);
let componentActive = true;
let bindDeviceRequestController: AbortController | null = null;
let bindDeviceRequestSeq = 0;

const checkBindDeviceStatus = async () => {
    if (!appStore.currentAppId) {
        bindDeviceRequestController?.abort();
        bindDeviceRequestController = null;
        bindDeviceRequestSeq += 1;
        return;
    }
    const requestSeq = ++bindDeviceRequestSeq;
    bindDeviceRequestController?.abort();
    const requestController = new AbortController();
    bindDeviceRequestController = requestController;
    try {
        const res = await api.get(`/apps/${appStore.currentAppId}`, { signal: requestController.signal });
        if (!componentActive || requestController.signal.aborted || requestSeq !== bindDeviceRequestSeq) return;
        bindDeviceDisabled.value = !res.data.bind_device;
    } catch (error) {
        if (!componentActive || requestController.signal.aborted || requestSeq !== bindDeviceRequestSeq || (error as { code?: string } | null)?.code === 'ERR_CANCELED') return;
        console.error('检查设备绑定状态失败:', error);
    } finally {
        if (bindDeviceRequestController === requestController) bindDeviceRequestController = null;
    }
};

const goToAppConfig = () => {
    router.push({ path: '/apps/info', query: { id: appStore.currentAppId, tab: 'security' } });
};

const dismissWarning = () => {
    showBindWarning.value = false;
};

interface Session {
    id: string;
    session_id?: string;
    user_id: string;
    username: string;
    device: string;
    device_id?: string;
    device_info?: string;
    user_agent?: string;
    device_type: 'mobile' | 'desktop' | 'laptop';
    ip: string;
    location: string;
    carrier?: string;
    status: 'online' | 'offline';
    version: string;
    client_version?: string;
    login_at: string;
    last_active: string;
    created_at?: string;
    updated_at?: string;
    last_heartbeat_at?: string;
    duration: number | null; // 分钟
}

type SessionStatusFilter = 'all' | 'online' | 'offline';

interface SessionQueryParams {
    app_id?: string | null;
    status?: Exclude<SessionStatusFilter, 'all'>;
    keyword?: string;
}

const sessions = ref<Session[]>([]);
const loading = ref(false);
const loadError = ref('');
const sessionDesktopGridContainerRef = ref<HTMLElement | null>(null);
const sessionDesktopGridStyle = ref<Record<string, string>>({});

const normalizeStatusFilter = (value: unknown): SessionStatusFilter => {
    return value === 'online' || value === 'offline' ? value : 'all';
};

const searchQuery = ref('');
const statusFilter = ref<SessionStatusFilter>(normalizeStatusFilter(route.query.status));
const statusOptions: Array<{ value: SessionStatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'online', label: '在线' },
    { value: 'offline', label: '离线' }
];
const { hasAppHeaderActions } = useTeleportTargetAvailability();
const isRefreshing = ref(false);
const showDetailDialog = ref(false);
const selectedSession = ref<Session | null>(null);
const showKickDialog = ref(false);
const kickTarget = ref<Session | null>(null);
const kickingSession = ref(false);
const expandedMobileSessionId = ref<string | null>(null);
let sessionsRequestSeq = 0;
let sessionsRequestController: AbortController | null = null;


const filteredSessions = computed(() => sessions.value);
const sessionListLabel = computed(() => {
    if (statusFilter.value === 'online') return '在线会话';
    if (statusFilter.value === 'offline') return '离线会话';
    return '会话';
});

const toggleMobileSession = (sessionId: string) => {
    expandedMobileSessionId.value = expandedMobileSessionId.value === sessionId ? null : sessionId;
};

const isMobileSessionExpanded = (sessionId: string) => expandedMobileSessionId.value === sessionId;

const syncSessionDesktopGrid = () => {
    if (typeof window === 'undefined' || !isWideDesktopViewport.value || !sessionDesktopGridContainerRef.value) {
        sessionDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    if (!searchField || !filters) {
        sessionDesktopGridStyle.value = {};
        return;
    }

    const listRect = sessionDesktopGridContainerRef.value.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    const controlsShareARow = Math.abs(searchRect.top - filterRect.top) <= 2;
    if (!controlsShareARow || listRect.width === 0) {
        sessionDesktopGridStyle.value = {};
        return;
    }

    const statusDivider = (searchRect.right + filterRect.left) / 2 - listRect.left;
    const statusWidth = 88;
    const informationWidth = statusDivider - statusWidth;
    const actionsWidth = listRect.width - statusDivider;
    // Two icon buttons (view + kick) need more room than a single overflow trigger.
    if (informationWidth < 700 || actionsWidth < 72) {
        sessionDesktopGridStyle.value = {};
        return;
    }

    const userWidth = Math.round(informationWidth * (1.1 / 3.2));
    const deviceWidth = Math.round(informationWidth * (0.8 / 3.2));
    const durationWidth = Math.round(informationWidth * (0.7 / 3.2));
    const versionWidth = informationWidth - userWidth - deviceWidth - durationWidth;
    sessionDesktopGridStyle.value = {
        gridTemplateColumns: `${userWidth}px ${deviceWidth}px ${durationWidth}px ${versionWidth}px ${statusWidth}px ${actionsWidth}px`
    };
};

const loadSessions = async (refresh = false) => {
    if (!appStore.currentAppId) {
        sessionsRequestController?.abort();
        sessionsRequestController = null;
        sessionsRequestSeq += 1;
        sessions.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = sessions.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        sessions.value = [];
    }
    loadError.value = '';
    const requestSeq = ++sessionsRequestSeq;
    sessionsRequestController?.abort();
    const requestController = new AbortController();
    sessionsRequestController = requestController;
    try {
        const params: SessionQueryParams = { app_id: appStore.currentAppId };
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (searchQuery.value.trim()) params.keyword = searchQuery.value;
        const res = await api.get('sessions', { params, signal: requestController.signal });
        if (!componentActive || requestSeq !== sessionsRequestSeq) return false;
        sessions.value = (res.data.items || []).map((item: Partial<Session>) => normalizeSession(item));
        return true;
    } catch (error: unknown) {
        if (requestController.signal.aborted || (error as { code?: string } | null)?.code === 'ERR_CANCELED' || !componentActive || requestSeq !== sessionsRequestSeq) return false;
        loadError.value = getErrorMessage(error, '加载会话失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        if (sessionsRequestController === requestController) {
            sessionsRequestController = null;
            loading.value = false;
            isRefreshing.value = false;
        }
    }
};


// 自动刷新
let refreshInterval: number | null = null;
onMounted(() => {
    checkBindDeviceStatus();
    loadSessions();
    window.addEventListener('resize', syncSessionDesktopGrid);
    void nextTick(syncSessionDesktopGrid);
    refreshInterval = window.setInterval(() => {
        loadSessions(true);
    }, 60000);
});
onUnmounted(() => {
    sessionsRequestController?.abort();
    bindDeviceRequestController?.abort();
    sessionsRequestController = null;
    bindDeviceRequestController = null;
    componentActive = false;
    sessionsRequestSeq += 1;
    bindDeviceRequestSeq += 1;
    if (refreshInterval) clearInterval(refreshInterval);
    window.removeEventListener('resize', syncSessionDesktopGrid);
});

watch(() => appStore.currentAppId, () => {
    checkBindDeviceStatus();
    showBindWarning.value = true;
    loadSessions();
});

watch(() => route.query.status, (value) => {
    const nextStatus = normalizeStatusFilter(value);
    if (statusFilter.value !== nextStatus) {
        statusFilter.value = nextStatus;
    }
});

const debouncedLoadSessions = useDebounceFn(() => {
    loadSessions();
}, 300);

watch([statusFilter, searchQuery], () => {
    debouncedLoadSessions();
});

watch(sessions, () => {
    void nextTick(syncSessionDesktopGrid);
}, { flush: 'post' });

const statusConfig = {
    online: { label: '在线', color: 'text-green-600', bg: 'bg-green-500/10', dot: 'bg-green-500' },
    offline: { label: '离线', color: 'text-gray-500', bg: 'bg-gray-500/10', dot: 'bg-gray-500' }
};

const deviceIcons = {
    mobile: Smartphone,
    desktop: Monitor,
    laptop: Laptop
};

const parseTimestamp = (value?: string | null): number | null => {
    if (!value) return null;
    const timestamp = new Date(value).getTime();
    return Number.isFinite(timestamp) ? timestamp : null;
};

const inferDeviceType = (session: Partial<Session>): Session['device_type'] => {
    if (session.device_type === 'mobile' || session.device_type === 'desktop' || session.device_type === 'laptop') {
        return session.device_type;
    }

    const deviceText = `${session.device || ''} ${session.device_info || ''} ${session.user_agent || ''}`.toLowerCase();
    if (/android|iphone|ipad|mobile/.test(deviceText)) return 'mobile';
    if (/laptop|notebook/.test(deviceText)) return 'laptop';
    return 'desktop';
};

const calculateDurationMinutes = (session: Partial<Session>, loginAt: string, lastActive: string): number | null => {
    if (Number.isFinite(session.duration) && session.duration !== null && session.duration! >= 0) {
        return Math.floor(session.duration!);
    }

    const loginTimestamp = parseTimestamp(loginAt);
    if (loginTimestamp === null) return null;

    const activeTimestamp = parseTimestamp(lastActive);
    const endTimestamp: number | null = session.status === 'online' ? Date.now() : activeTimestamp;
    const safeEndTimestamp = endTimestamp !== null && endTimestamp >= loginTimestamp
        ? endTimestamp
        : activeTimestamp;

    if (safeEndTimestamp === null || safeEndTimestamp < loginTimestamp) return null;
    return Math.floor((safeEndTimestamp - loginTimestamp) / 60000);
};

const normalizeSession = (session: Partial<Session>): Session => {
    const loginAt = session.login_at || session.created_at || '';
    const lastActive = session.last_active || session.last_heartbeat_at || session.updated_at || '';
    const device = session.device || session.device_info || session.device_id || '未知设备';

    return {
        id: session.id || session.session_id || '',
        session_id: session.session_id,
        user_id: session.user_id || '',
        username: session.username || '未知用户',
        device,
        device_id: session.device_id,
        device_info: session.device_info,
        user_agent: session.user_agent,
        device_type: inferDeviceType(session),
        ip: session.ip || '-',
        location: session.location || '',
        carrier: session.carrier,
        status: session.status === 'offline' ? 'offline' : 'online',
        version: session.version || session.client_version || '未上报',
        client_version: session.client_version,
        login_at: loginAt,
        last_active: lastActive,
        created_at: session.created_at,
        last_heartbeat_at: session.last_heartbeat_at,
        duration: calculateDurationMinutes(session, loginAt, lastActive)
    };
};

const formatDuration = (minutes: number | null | undefined): string => {
    if (typeof minutes !== 'number' || !Number.isFinite(minutes) || minutes < 0) return '未知';
    if (minutes < 60) return `${minutes}m`;
    const hours = Math.floor(minutes / 60);
    const mins = minutes % 60;
    return mins > 0 ? `${hours}h ${mins}m` : `${hours}h`;
};

const getTimeSince = (dateStr: string): string => {
    const activeAt = new Date(dateStr).getTime();
    if (!Number.isFinite(activeAt)) return '未知';
    const diff = Math.max(0, Date.now() - activeAt);
    const minutes = Math.floor(diff / 60000);
    if (minutes < 1) return '刚刚';
    if (minutes < 60) return `${minutes}分钟前`;
    const hours = Math.floor(minutes / 60);
    if (hours < 24) return `${hours}小时前`;
    const days = Math.floor(hours / 24);
    // Exact day counts only within one week; older activity uses coarse buckets.
    if (days < 7) return `${days}天前`;
    if (days < 15) return '一周前';
    if (days < 30) return '半月前';
    if (days < 180) return '一月前';
    if (days < 365) return '半年前';
    if (days < 365 * 2) return '一年前';
    if (days < 365 * 3) return '两年前';
    return '三年前';
};

const refreshData = async () => {
    const loaded = await loadSessions(true);
    if (loaded) {
        toast.success(`${sessionListLabel.value}已刷新`);
    }
};

const viewDetail = (session: Session) => {
    selectedSession.value = session;
    showDetailDialog.value = true;
};

const confirmKick = (session: Session) => {
    if (kickingSession.value) return;
    kickTarget.value = session;
    showKickDialog.value = true;
};

const closeKickDialog = (open: boolean) => {
    if (kickingSession.value) return;
    showKickDialog.value = open;
    if (!open) {
        kickTarget.value = null;
    }
};

const kickSession = async () => {
    if (!kickTarget.value || kickingSession.value) return;
    kickingSession.value = true;
    try {
        await api.post(`/sessions/${kickTarget.value.id}/kick`);
        toast.success(`已踢出用户 ${kickTarget.value.username}`);
        await loadSessions();
        showKickDialog.value = false;
        kickTarget.value = null;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '操作失败'));
    } finally {
        kickingSession.value = false;
    }
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '会话监控说明',
        content: [
            '【实时监控】展示当前用户会话状态，包括设备信息、IP地址、会话时长等。',
            '【状态说明】在线=心跳正常；离线=已断开连接或心跳超时。',
            '【强制下线】管理员可强制踢出异常会话，用户需重新登录。',
            '【安全提示】注意监控同一账号多设备登录、异地登录等异常情况。'
        ],
        paged: true,
        currentIndex: 0
    };
};
</script>

<template>
    <div data-testid="session-monitor-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <!-- 页面头部：刷新 -->
        <Teleport to="#page-header-actions" defer>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton
                label="会话监控说明"
                variant="ghost"
                size="icon"
                class="h-9 w-9 text-amber-400/70 hover:text-amber-400"
                @click="showHelp"
            >
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">会话监控说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="session-monitor-header-refresh" label="刷新会话监控" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshData">
            <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="refreshData" :disabled="!appStore.currentAppId">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <!-- 设备绑定未启用提示横幅 -->
        <div v-if="bindDeviceDisabled && showBindWarning"
            data-testid="session-bind-warning"
            class="flex flex-col items-start gap-3 p-3 rounded-lg bg-amber-500/10 border border-amber-500/30 animate-in slide-in-from-top duration-300 sm:flex-row sm:items-center sm:justify-between">
            <div class="flex min-w-0 items-start gap-3 sm:items-center">
                <Info class="w-5 h-5 text-amber-500 flex-shrink-0" />
                <div>
                    <p class="text-sm font-medium text-amber-700">设备绑定未启用</p>
                    <p class="text-xs text-amber-600/80">用户可在多设备同时登录，会话监控仅供参考</p>
                </div>
            </div>
            <div data-testid="session-bind-warning-actions" class="flex w-full items-center justify-end gap-2 sm:w-auto">
                <Button variant="outline" size="sm" class="app-control-panel h-7 text-xs border-amber-500/30 text-amber-700 hover:bg-amber-500/10" @click="goToAppConfig">
                    <Settings class="w-3 h-3 mr-1" /> 前往配置
                </Button>
                <TooltipButton label="关闭提示" variant="ghost" size="icon" class="h-7 w-7 text-amber-600 hover:text-amber-700 hover:bg-amber-500/10" @click="dismissWarning">
                    <XCircle class="w-4 h-4" />
                </TooltipButton>
            </div>
        </div>

        <!-- 搜索和筛选 -->
        <ListSearchToolbar
            v-model="searchQuery"
            search-id="session-search"
            search-label="搜索会话"
            search-placeholder="搜索用户名、设备、IP地址..."
            mobile-search-placeholder="搜索会话..."
            :disabled="!appStore.currentAppId"
            filter-variant="tabs"
            mobile-inline-controls
        >
            <template #filters>
                <Label id="session-status-filter-label" for="session-status-filter" class="sr-only">筛选会话状态</Label>
                <Select id="session-status-filter" :model-value="statusFilter" @update:model-value="value => statusFilter = value as SessionStatusFilter">
                    <SelectTrigger
                        id="session-status-filter-trigger"
                        data-testid="session-status-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-labelledby="session-status-filter-label"
                        aria-label="筛选会话状态"
                        :disabled="!appStore.currentAppId"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
                        <SelectItem v-for="opt in statusOptions" :key="opt.value" :value="opt.value">
                            {{ opt.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    :model-value="statusFilter"
                    :options="statusOptions"
                    ariaLabel="筛选会话状态"
                    test-id="session-status-filter-tabs"
                    option-test-id-prefix="session-status-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => statusFilter = value as SessionStatusFilter"
                />
            </template>
        </ListSearchToolbar>

        <div
            :ref="sessionMonitorScrollbarAlignment.setScrollContainer"
            data-testid="session-monitor-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
        <div :ref="sessionMonitorScrollbarAlignment.setContentContainer" data-testid="session-monitor-content" class="space-y-3 md:space-y-4">
        <ListLoadingState v-if="loading" />

        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="MonitorPlay" message="暂无会话，请先创建应用" />

        <ListErrorState
            v-else-if="loadError && filteredSessions.length === 0"
            :title="`${sessionListLabel}暂时不可用`"
            :message="loadError"
            @retry="loadSessions"
        />

        <!-- 会话列表 -->
        <div v-else-if="filteredSessions.length > 0" data-testid="session-card-list" class="space-y-3 sm:space-y-4">
            <StaleDataAlert
                v-if="loadError"
                :title="`当前显示的是上次成功加载的${sessionListLabel}`"
                :message="loadError"
                @retry="refreshData"
            />

            <Card class="app-content-panel shadow-none border-muted">
                <CardContent class="p-0">
                    <div ref="sessionDesktopGridContainerRef" data-testid="session-desktop-grid-container">
                    <div
                        v-for="session in filteredSessions"
                        :key="session.id"
                        data-testid="session-card"
                        :class="cn(
                            'group relative p-3 transition-colors hover:bg-muted/30 sm:p-0',
                            'border-b last:border-b-0',
                            session.status === 'online' && 'max-sm:border-l-4 max-sm:border-l-green-500'
                        )"
                        :aria-expanded="isMobileSessionExpanded(session.id)"
                        @click="toggleMobileSession(session.id)"
                    >
                        <div
                            data-testid="session-card-main"
                            :style="sessionDesktopGridStyle"
                            class="flex flex-col gap-2 sm:grid sm:grid-cols-[minmax(190px,1.1fr)_minmax(130px,0.8fr)_minmax(110px,0.7fr)_minmax(100px,0.6fr)_76px_80px] sm:items-center sm:gap-0 xl:grid-cols-[minmax(260px,1.1fr)_minmax(180px,0.8fr)_minmax(150px,0.7fr)_minmax(132px,0.6fr)_88px_88px]"
                        >
                            <div data-testid="session-card-body" class="w-full min-w-0 sm:contents">
                                <div data-testid="session-card-user" class="flex items-start gap-2 pr-20 sm:items-center sm:gap-3 sm:px-3 sm:py-[5px] sm:pr-3">
                                    <div class="relative min-w-0 sm:hidden">
                                        <UserIdentity
                                            :seed="session.user_id"
                                            :name="session.username"
                                            :id-text="session.user_id"
                                            size="md"
                                            class="min-w-0"
                                            name-class="font-bold"
                                        />
                                        <span :class="cn('absolute left-7 top-7 w-3 h-3 rounded-full border-2 border-background', statusConfig[session.status].dot)"></span>
                                    </div>
                                    <UserIdentity
                                        :seed="session.user_id"
                                        :name="session.username"
                                        :id-text="session.user_id"
                                        size="sm"
                                        class="hidden min-w-0 sm:flex"
                                        name-class="font-medium"
                                    />
                                    <Badge
                                        data-testid="session-card-mobile-status-badge"
                                        :class="cn('absolute right-24 top-3 h-5 text-[10px] sm:hidden', statusConfig[session.status].bg, statusConfig[session.status].color)"
                                    >
                                        {{ statusConfig[session.status].label }}
                                    </Badge>
                                </div>
                                <div data-testid="session-card-device-location-row" class="mt-1 grid w-full grid-cols-[minmax(0,1fr)_max-content] items-center gap-3 text-[11px] text-muted-foreground sm:mt-0 sm:flex sm:w-auto sm:flex-col sm:items-start sm:gap-1 sm:border-l sm:border-border/60 sm:px-3 sm:py-[5px]">
                                    <span class="flex min-w-0 items-center truncate">
                                        <component :is="deviceIcons[session.device_type]" class="w-3 h-3 mr-1" /> {{ session.device }}
                                    </span>
                                    <span data-testid="session-card-mobile-location" class="flex min-w-0 items-center justify-end truncate text-right sm:justify-start sm:text-left">
                                        <Globe class="w-3 h-3 mr-1" />
                                        <IPLocationText :ip="session.ip" :location="session.location" :carrier="session.carrier" location-only class="px-0 py-0" />
                                    </span>
                                </div>
                                <div data-testid="session-card-compact-details" class="mt-2 grid grid-cols-2 gap-x-3 gap-y-1 text-xs sm:hidden">
                                    <span class="flex min-w-0 items-center truncate text-blue-600">
                                        <Clock class="w-3.5 h-3.5 mr-1 shrink-0" /> {{ formatDuration(session.duration) }}
                                    </span>
                                    <span data-testid="session-card-mobile-active" class="min-w-0 truncate text-right text-[10px] text-muted-foreground">
                                        活跃于 {{ getTimeSince(session.last_active) }}
                                    </span>
                                    <span class="col-span-2 truncate text-[10px] text-muted-foreground">
                                        登录于 {{ formatDateTime(session.login_at) }}
                                    </span>
                                </div>
                            </div>

                            <div data-testid="session-card-metrics" class="grid w-full shrink-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-3 sm:contents">
                                <div data-testid="session-card-desktop-health" class="hidden min-w-0 text-left sm:contents">
                                    <div data-testid="session-card-duration" class="flex min-w-0 items-center justify-between gap-2 px-3 py-3 sm:border-l sm:border-border/60 sm:py-[5px]">
                                        <span class="flex min-w-0 items-center truncate text-sm text-blue-600 sm:text-foreground">
                                            <Clock class="mr-1 h-3.5 w-3.5 shrink-0" /> {{ formatDuration(session.duration) }}
                                        </span>
                                        <span data-testid="session-card-desktop-active" class="w-[5.75rem] shrink-0 truncate text-right text-[10px] text-muted-foreground">
                                            最后活跃 {{ getTimeSince(session.last_active) }}
                                        </span>
                                    </div>
                                    <div data-testid="session-card-version" class="flex min-w-0 items-center justify-center px-3 py-3 sm:border-l sm:border-border/60 sm:py-[5px]">
                                        <span :class="cn('flex min-w-0 items-center justify-center truncate text-sm sm:text-foreground', session.version ? 'text-green-600' : 'text-amber-600')">
                                            <Zap class="mr-1 h-3.5 w-3.5 shrink-0" /> {{ session.version || '未上报' }}
                                        </span>
                                    </div>
                                </div>
                            </div>
                            <div data-testid="session-card-desktop-status" class="hidden min-w-0 items-center justify-center sm:flex sm:border-l sm:border-border/60 sm:py-[5px]">
                                <Badge :class="cn('shrink-0 text-[10px]', statusConfig[session.status].bg, statusConfig[session.status].color)">
                                    {{ statusConfig[session.status].label }}
                                </Badge>
                            </div>
                            <div data-testid="session-card-actions" class="absolute right-2.5 top-2.5 flex items-center gap-0.5 sm:static sm:w-full sm:justify-end sm:justify-self-stretch sm:border-l sm:border-border/60 sm:py-[5px] sm:pr-3" @click.stop>
                                <TooltipButton
                                    data-testid="session-view-detail-button"
                                    label="查看详情"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 opacity-100 text-muted-foreground transition-opacity hover:text-foreground sm:opacity-50 sm:group-hover:opacity-100"
                                    @click="viewDetail(session)"
                                >
                                    <Eye class="h-4 w-4" />
                                </TooltipButton>
                                <TooltipButton
                                    data-testid="session-force-offline-button"
                                    label="强制下线"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 opacity-100 text-muted-foreground transition-opacity hover:text-destructive sm:opacity-50 sm:group-hover:opacity-100"
                                    @click="confirmKick(session)"
                                >
                                    <LogOut class="h-4 w-4" />
                                </TooltipButton>
                            </div>
                        </div>
                        <div
                            v-if="isMobileSessionExpanded(session.id)"
                            data-testid="session-card-expanded-details"
                            class="mt-2 grid grid-cols-2 gap-x-3 gap-y-2 rounded-md bg-background/35 px-2.5 py-2 text-xs text-muted-foreground sm:hidden"
                        >
                            <span class="min-w-0 truncate">IP {{ session.ip }}</span>
                            <span data-testid="session-card-expanded-right" class="min-w-0 truncate text-right">
                                <span data-testid="session-card-expanded-version">
                                    版本 {{ session.version }}
                                </span>
                            </span>
                            <span class="min-w-0 truncate">会话 {{ session.session_id || session.id }}</span>
                            <span data-testid="session-card-expanded-right" class="min-w-0 truncate text-right">设备ID {{ session.device_id || '-' }}</span>
                        </div>
                    </div>
                    </div>
                </CardContent>
            </Card>
        </div>

        <!-- 空状态 -->
        <ListEmptyState v-else :icon="MonitorPlay" :message="`暂无${sessionListLabel}`" />
        </div>
        </div>
    </div>

    <!-- 详情弹窗 -->
    <Dialog :open="showDetailDialog" @update:open="showDetailDialog = $event">
        <DialogContent class="max-w-lg sm:max-w-2xl sm:p-6 max-sm:grid-rows-[auto_minmax(0,1fr)_auto] max-sm:gap-3 max-sm:overflow-hidden max-sm:p-3">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <MonitorPlay class="w-5 h-5 mr-2 text-primary" />
                    会话详情
                </DialogTitle>
                <DialogDescription class="hidden sm:block">查看会话状态、设备环境与健康信息。</DialogDescription>
            </DialogHeader>
            <div v-if="selectedSession" data-testid="session-detail-scroll-area" class="min-h-0 space-y-4 max-sm:overflow-y-auto max-sm:pr-1 max-sm:space-y-2">
                <div data-testid="session-detail-desktop-overview" class="hidden space-y-3 sm:block">
                    <section data-testid="session-detail-desktop-overview-panel" class="flex items-center justify-between gap-6 rounded-lg border border-border/60 bg-muted/10 p-4 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0">
                        <div class="min-w-0">
                            <p class="mb-2 text-xs text-muted-foreground">会话用户</p>
                            <UserIdentity :seed="selectedSession.user_id" :name="selectedSession.username" :id-text="selectedSession.user_id" />
                        </div>
                        <div class="grid shrink-0 grid-cols-2 divide-x divide-border/60 text-right text-sm">
                            <div class="px-4">
                                <p class="text-xs text-muted-foreground">会话状态</p>
                                <Badge :class="cn('mt-1 text-xs', statusConfig[selectedSession.status].bg, statusConfig[selectedSession.status].color)">
                                    {{ statusConfig[selectedSession.status].label }}
                                </Badge>
                            </div>
                            <div class="px-4">
                                <p class="text-xs text-muted-foreground">会话时长</p>
                                <p class="mt-1 font-semibold text-primary">{{ formatDuration(selectedSession.duration) }}</p>
                            </div>
                        </div>
                    </section>
                    <div data-testid="session-detail-desktop-diagnostics" class="grid grid-cols-2 gap-6">
                        <section data-testid="session-detail-desktop-network-panel" class="rounded-lg border border-border/60 bg-muted/10 p-4 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:border-t sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
                            <p class="mb-2 text-xs font-medium text-muted-foreground">设备与网络</p>
                            <dl data-testid="session-detail-network-fields" class="divide-y divide-border/60 text-sm">
                                <div class="flex min-w-0 items-center justify-between gap-4 py-2.5 first:pt-0 last:pb-0">
                                    <dt class="shrink-0 text-xs text-muted-foreground">设备</dt>
                                    <dd class="min-w-0 truncate text-right font-medium">{{ selectedSession.device }}</dd>
                                </div>
                                <div class="flex min-w-0 items-center justify-between gap-4 py-2.5 first:pt-0 last:pb-0">
                                    <dt class="shrink-0 text-xs text-muted-foreground">网络位置</dt>
                                    <dd class="min-w-0 truncate text-right font-medium"><IPLocationText :ip="selectedSession.ip" :location="selectedSession.location" :carrier="selectedSession.carrier" location-only class="max-w-full px-0 py-0" /></dd>
                                </div>
                                <div data-testid="session-detail-ip-field" class="flex min-w-0 items-center justify-between gap-4 py-2.5 first:pt-0 last:pb-0">
                                    <dt class="shrink-0 text-xs text-muted-foreground">IP 地址</dt>
                                    <dd class="min-w-0 truncate text-right font-medium">{{ selectedSession.ip || '未上报' }}</dd>
                                </div>
                            </dl>
                        </section>
                        <section class="rounded-lg border border-border/60 bg-muted/10 p-4 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:border-t sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
                            <p class="mb-2 text-xs font-medium text-muted-foreground">会话健康</p>
                            <dl data-testid="session-detail-health-fields" class="divide-y divide-border/60 text-sm">
                                <div class="flex min-w-0 items-center justify-between gap-4 py-2.5 first:pt-0 last:pb-0">
                                    <dt class="shrink-0 text-xs text-muted-foreground">客户端版本</dt>
                                    <dd :class="cn('min-w-0 truncate text-right font-medium', selectedSession.version ? 'text-foreground' : 'text-amber-600')">{{ selectedSession.version || '未上报' }}</dd>
                                </div>
                                <div class="flex min-w-0 items-center justify-between gap-4 py-2.5 first:pt-0 last:pb-0">
                                    <dt class="shrink-0 text-xs text-muted-foreground">最后活跃</dt>
                                    <dd class="min-w-0 truncate text-right font-medium">{{ formatDateTime(selectedSession.last_active) }}</dd>
                                </div>
                                <div data-testid="session-detail-login-time-field" class="flex min-w-0 items-center justify-between gap-4 py-2.5 first:pt-0 last:pb-0">
                                    <dt class="shrink-0 text-xs text-muted-foreground">登录时间</dt>
                                    <dd class="min-w-0 truncate text-right font-medium">{{ formatDateTime(selectedSession.login_at) }}</dd>
                                </div>
                            </dl>
                        </section>
                    </div>
                </div>
                <div data-testid="session-detail-user-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 max-sm:pt-3 sm:hidden">
                    <div data-testid="session-detail-user-grid" class="grid grid-cols-2 gap-4 text-sm max-sm:gap-x-4 max-sm:gap-y-2">
                        <div class="col-span-2 min-w-0 space-y-1">
                            <p data-testid="session-detail-user-label" class="text-muted-foreground max-sm:hidden">用户ID</p>
                            <UserIdentity :seed="selectedSession.user_id" :name="selectedSession.username" :id-text="selectedSession.user_id" />
                        </div>
                        <div data-testid="session-detail-status-field" class="flex min-w-0 items-center justify-between gap-2 max-sm:space-y-0 sm:block sm:space-y-1">
                            <p class="text-muted-foreground">状态</p>
                            <Badge :class="cn('shrink-0 text-xs', statusConfig[selectedSession.status].bg, statusConfig[selectedSession.status].color)">
                                {{ statusConfig[selectedSession.status].label }}
                            </Badge>
                        </div>
                        <div data-testid="session-detail-duration-field" class="flex min-w-0 items-center justify-between gap-2 max-sm:space-y-0 sm:block sm:space-y-1">
                            <p class="text-muted-foreground">会话时长</p>
                            <p class="shrink-0 text-right font-medium text-primary">{{ formatDuration(selectedSession.duration) }}</p>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        用户信息
                    </span>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:hidden">
                    <div data-testid="session-detail-device-grid" class="grid grid-cols-2 gap-4 text-sm max-sm:gap-x-4 max-sm:gap-y-2">
                        <div class="min-w-0 space-y-1">
                            <p class="text-muted-foreground">设备</p>
                            <p class="truncate font-medium">{{ selectedSession.device }}</p>
                        </div>
                        <div class="min-w-0 space-y-1">
                            <p class="text-muted-foreground">客户端版本</p>
                            <p class="truncate font-medium">{{ selectedSession.version }}</p>
                        </div>
                        <div class="min-w-0 space-y-1">
                            <p class="text-muted-foreground">IP 地址</p>
                            <IPLocationText :ip="selectedSession.ip" :location="selectedSession.location" :carrier="selectedSession.carrier" location-only class="max-w-full" />
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        设备环境
                    </span>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:hidden">
                    <div data-testid="session-detail-time-grid" class="grid grid-cols-2 gap-4 text-sm max-sm:gap-x-4 max-sm:gap-y-2">
                        <div class="min-w-0 space-y-1">
                            <p class="text-muted-foreground">登录时间</p>
                            <p class="truncate font-medium">{{ formatDateTime(selectedSession.login_at) }}</p>
                        </div>
                        <div class="min-w-0 space-y-1">
                            <p class="text-muted-foreground">最后活跃</p>
                            <p class="truncate font-medium">{{ formatDateTime(selectedSession.last_active) }}</p>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400">
                        会话时间
                    </span>
                </div>
            </div>
            <DialogFooter data-testid="session-detail-footer" class="shrink-0 sm:border-t sm:pt-3">
                <div class="flex flex-row-reverse justify-start gap-2 sm:flex-row sm:justify-end">
                    <Button variant="outline" @click="showDetailDialog = false">关闭</Button>
                    <Button variant="destructive" @click="confirmKick(selectedSession!); showDetailDialog = false">
                        <LogOut class="w-4 h-4 mr-2" /> 强制下线
                    </Button>
                </div>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 踢出确认弹窗 -->
    <ActionConfirmDialog
        :open="showKickDialog"
        title="确认强制下线"
        description="该操作会立即使目标会话失效。"
        confirm-text="确认下线"
        confirm-variant="destructive"
        :is-processing="kickingSession"
        :icon="AlertTriangle"
        icon-class="text-destructive"
        @update:open="closeKickDialog"
        @confirm="kickSession"
    >
        <div data-testid="session-kick-confirm-panel" class="rounded-lg border border-destructive/30 bg-destructive/5 px-3 pb-3 pt-6 sm:flex-1 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0">
            <div data-testid="session-kick-risk-section" class="relative sm:border-0 sm:bg-transparent">
                <p>会话将立即失效，用户需重新登录。</p>
                <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-destructive/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-destructive/80 sm:hidden">
                    风险提示
                </span>
            </div>
            <div data-testid="session-kick-target-field" class="relative mt-3 flex items-center justify-between gap-4 border-t border-destructive/20 pt-3 sm:border-border/60">
                <span class="text-muted-foreground">目标用户</span>
                <span class="min-w-0 truncate text-right font-semibold text-foreground">{{ kickTarget?.username }}</span>
            </div>
        </div>
    </ActionConfirmDialog>

    <!-- 帮助弹窗 -->
    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
        <DialogContent class="max-w-[620px] sm:max-w-[640px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ infoDialog.title }}
                    <span v-if="infoDialog.paged" class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ infoDialog.currentIndex + 1 }}/{{ infoDialog.content.length }})
                    </span>
                </DialogTitle>
                <DialogDescription class="hidden sm:block">了解会话状态、排查与处置规则。</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground sm:space-y-5">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">功能说明</p>
                    <p class="min-h-[80px] whitespace-pre-line leading-relaxed">
                        {{ infoDialog.content[infoDialog.currentIndex] }}
                    </p>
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
</template>
