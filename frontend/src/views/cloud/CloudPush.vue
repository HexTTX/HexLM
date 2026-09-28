/******************************************************************************
 *  File: frontend/src/views/cloud/CloudPush.vue
 *  Description: Vue component CloudPush for CloudPush, with script setup and template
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
import { useRouter } from 'vue-router';
import { SENDER_TAB_PATH } from '@/views/system/settingsPaths';
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import { Label } from '@/components/ui/label';
import { Input } from '@/components/ui/input';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import {
    Bell, Plus, Send, Clock, Users, User, CheckCircle, XCircle,
    Eye, Trash2, MessageSquare, Ban,
    Lightbulb, HelpCircle, ChevronDown, ChevronLeft, ChevronRight, MoreHorizontal,
    Megaphone, Calendar, Mail, Smartphone, Terminal, RefreshCw, Settings2
} from 'lucide-vue-next';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { useAppStore } from '@/stores/app';
import { useListViewport } from '@/composables/useListViewport';
import { useAdminViewport } from '@/composables/useAdminViewport';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { formatDateTime } from '@/utils/formatters';
import ModuleDisabledState from '@/components/ModuleDisabledState.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { useModuleGate } from '@/composables/useModuleGate';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import HoverTooltip from '@/components/HoverTooltip.vue';
import type { Component } from 'vue';

const toast = useToast();
const appStore = useAppStore();
const { isDesktopListViewport } = useListViewport();
const { isWideDesktopViewport, isDesktopPortraitViewport } = useAdminViewport();
const cloudPushScrollbarAlignment = useScrollbarContentAlignment();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const { moduleDisabled, moduleLoading, checkModuleStatus, goToAppConfig } = useModuleGate({
    disabledWhen: app => !app.cloud_enabled,
    configTab: 'trial'
});

type PushTargetType = 'all' | 'user' | 'device';
type PushTarget = PushTargetType | string;
type PushStatusType = 'sent' | 'pending' | 'failed' | 'cancelled' | 'scheduled';
type PushMessageType = 'notification' | 'message' | 'command';

interface PushMessage {
    id: string;
    title: string;
    content: string;
    data: string;
    type: PushMessageType;
    target: PushTarget;
    target_value: string;
    status: PushStatusType;
    stats: {
        total: number;
        available: number;
        opened: number;
        failed: number;
    };
    scheduled_at: string | null;
    sent_at: string | null;
    created_at: string;
    failure_reason: string;
}

type PushStatusFilter = 'all' | PushStatusType;

interface CloudPushParams {
    page: number;
    page_size: number;
    app_id?: string;
}

interface RawPushMessage {
    id?: string | number;
    title?: string;
    content?: string;
    data?: string;
    type?: PushMessageType;
    target_type?: string;
    target_value?: string;
    status?: PushStatusType;
    total_count?: number;
    success_count?: number;
    read_count?: number;
    fail_count?: number;
    scheduled_at?: string | null;
    sent_at?: string | null;
    created_at?: string;
    failure_reason?: string;
}

interface CloudPushResponse {
    total?: number;
    items?: RawPushMessage[];
}

// 数据状态
const messages = ref<PushMessage[]>([]);
const loading = ref(false);
const loadError = ref('');
const isRefreshing = ref(false);
const searchQuery = ref('');
const router = useRouter();
const goNotifyConfig = () => router.push(SENDER_TAB_PATH);
const statusFilter = ref<PushStatusFilter>('all');
const expandedMobileMessageId = ref<string | null>(null);
const expandedDesktopMessageId = ref<string | null>(null);
const cloudPushDesktopGridContainerRef = ref<HTMLElement | null>(null);
const cloudPushDesktopGridStyle = ref<Record<string, string>>({});
let cloudPushDesktopGridObserver: ResizeObserver | null = null;
let cloudPushDesktopGridObservedTargets: HTMLElement[] = [];
let cloudPushDesktopGridFrame: number | null = null;

const statusOptions: Array<{ value: PushStatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'sent', label: '已发送' },
    { value: 'pending', label: '待发送' },
    { value: 'scheduled', label: '已计划' },
    { value: 'failed', label: '失败' },
    { value: 'cancelled', label: '已取消' }
];

const isFutureSchedule = (value?: string | null) => {
    if (!value) return false;
    const timestamp = Date.parse(value.replace(' ', 'T'));
    return !Number.isNaN(timestamp) && timestamp > Date.now();
};

const normalizePushStatus = (status?: string, scheduledAt?: string | null): PushStatusType => {
    if (status === 'sent' || status === 'failed' || status === 'cancelled') {
        return status;
    }

    if (status === 'pending' && isFutureSchedule(scheduledAt)) {
        return 'scheduled';
    }

    return 'pending';
};

// 加载推送列表
const loadMessages = async (refresh = false) => {
    const request = latestAppRequest.start();
    if (!request.appId) {
        messages.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }

    const hadCachedItems = messages.value.length > 0;
    if (refresh && hadCachedItems) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        messages.value = [];
    }
    loadError.value = '';
    try {
        const loadedMessages: PushMessage[] = [];
        let page = 1;
        let total = 0;
        let fetched = 0;

        do {
            const params: CloudPushParams = {
                page,
                page_size: 100,
                app_id: request.appId,
            };
            const res = await api.get<CloudPushResponse>('cloud/pushes', { params });
            if (!request.isCurrent()) return false;
            const items = res.data.items || [];
            total = res.data.total ?? items.length;
            fetched += items.length;
            if (items.length === 0 && fetched < total) {
                throw new Error('cloud push page returned no items');
            }
            loadedMessages.push(...items.map((m) => ({
                id: String(m.id ?? ''),
                title: m.title || '',
                content: m.content || '',
                data: m.data || '',
                type: (m.type || 'notification') as PushMessageType,
                target: m.target_type || 'all',
                target_value: m.target_value || '',
                status: normalizePushStatus(m.status, m.scheduled_at),
                stats: {
                    total: m.total_count ?? 0,
                    available: m.success_count ?? 0,
                    opened: m.read_count ?? 0,
                    failed: m.fail_count ?? 0
                },
                scheduled_at: m.scheduled_at || null,
                sent_at: m.sent_at || null,
                created_at: m.created_at || '',
                failure_reason: m.failure_reason || ''
            })));
            page += 1;
        } while (fetched < total && fetched > 0);

        messages.value = loadedMessages;
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '加载推送记录失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
};

const refreshMessages = async () => {
    const loaded = await loadMessages(true);
    if (loaded) {
        toast.success('推送记录已刷新');
    }
};

const targetConfig: Record<PushTargetType, { label: string; icon: Component; color: string; bg: string }> = {
    all: { label: '全体用户', icon: Users, color: 'text-blue-500', bg: 'bg-blue-500/10' },
    user: { label: '指定用户', icon: User, color: 'text-green-500', bg: 'bg-green-500/10' },
    device: { label: '指定设备', icon: Smartphone, color: 'text-purple-500', bg: 'bg-purple-500/10' }
};

const statusConfig: Record<PushStatusType, { label: string; icon: Component; color: string; bg: string }> = {
    sent: { label: '已发送', icon: CheckCircle, color: 'text-green-500', bg: 'bg-green-500/10' },
    pending: { label: '待发送', icon: Clock, color: 'text-blue-500', bg: 'bg-blue-500/10' },
    scheduled: { label: '已计划', icon: Calendar, color: 'text-amber-500', bg: 'bg-amber-500/10' },
    failed: { label: '发送失败', icon: XCircle, color: 'text-red-500', bg: 'bg-red-500/10' },
    cancelled: { label: '已取消', icon: Ban, color: 'text-muted-foreground', bg: 'bg-muted/50' }
};

const messageTypeConfig: Record<PushMessageType, { label: string; icon: Component; color: string; bg: string }> = {
    notification: { label: '通知', icon: Bell, color: 'text-blue-500', bg: 'bg-blue-500/10' },
    message: { label: '消息', icon: MessageSquare, color: 'text-emerald-500', bg: 'bg-emerald-500/10' },
    command: { label: '命令', icon: Terminal, color: 'text-violet-500', bg: 'bg-violet-500/10' }
};

const getTargetMeta = (target: PushTarget) => targetConfig[target as PushTargetType] || {
    label: `未支持目标 (${target || 'unknown'})`,
    icon: XCircle,
    color: 'text-red-500',
    bg: 'bg-red-500/10'
};
const getFailureReasonLabel = (reason: string) => {
    switch (reason) {
        case 'unsupported_target_type':
            return '不支持的目标类型';
        case 'invalid_target_value':
            return '目标值无效';
        default:
            return reason;
    }
};
const getStatusMeta = (status: PushStatusType) => statusConfig[status] || statusConfig.pending;
const getMessageTypeMeta = (type: PushMessageType) => messageTypeConfig[type] || messageTypeConfig.notification;

const filteredMessages = computed(() => {
    const keyword = searchQuery.value.trim().toLowerCase();

    return messages.value.filter((msg) => {
        const matchesStatus = statusFilter.value === 'all' || msg.status === statusFilter.value;
        if (!matchesStatus) {
            return false;
        }

        if (!keyword) {
            return true;
        }

        return [
            msg.title,
            msg.content,
            msg.target_value,
            getMessageTypeMeta(msg.type).label,
            getTargetMeta(msg.target).label
        ].some(field => field.toLowerCase().includes(keyword));
    });
});

const toggleDesktopMessage = (messageId: string) => {
    expandedDesktopMessageId.value = expandedDesktopMessageId.value === messageId ? null : messageId;
};

const syncCloudPushDesktopGrid = () => {
    if (typeof window === 'undefined' || (!isWideDesktopViewport.value && !isDesktopPortraitViewport.value) || !cloudPushDesktopGridContainerRef.value) {
        cloudPushDesktopGridStyle.value = {};
        return;
    }

    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    const configButton = document.querySelector<HTMLElement>('[data-testid="cloud-push-config-button"]');
    if (!searchField || !filters || !configButton) return;

    const listRect = cloudPushDesktopGridContainerRef.value.getBoundingClientRect();
    const searchRect = searchField.getBoundingClientRect();
    const filterRect = filters.getBoundingClientRect();
    const configRect = configButton.getBoundingClientRect();
    if (Math.abs(searchRect.top - filterRect.top) > 2 || Math.abs(filterRect.top - configRect.top) > 2 || listRect.width === 0) return;

    const statsDivider = (searchRect.right + filterRect.left) / 2 - listRect.left;
    const actionDivider = (filterRect.right + configRect.left) / 2 - listRect.left;
    // Keep narrow portrait rails usable when the browser leaves less room for
    // the content panel, while preserving the established desktop widths.
    const isNarrowPortrait = isDesktopPortraitViewport.value && listRect.width < 800;
    const compactInformationWidth = isNarrowPortrait ? 120 : 200;
    const compactStatusWidth = isNarrowPortrait ? 70 : 88;
    const compactTargetWidth = isNarrowPortrait ? 80 : 110;
    const compactColumnsWidth = compactInformationWidth + compactStatusWidth + compactTargetWidth;
    const remainingWidth = statsDivider - compactColumnsWidth;
    const actionsWidth = listRect.width - actionDivider;
    const statWidth = (actionDivider - statsDivider) / 4;
    if (remainingWidth < -40 || statWidth < 48 || actionsWidth < 80) return;

    const distributableWidth = Math.max(remainingWidth, 0);
    const informationWidth = remainingWidth < 0 ? compactInformationWidth + remainingWidth : compactInformationWidth + distributableWidth * 0.6;
    const statusWidth = compactStatusWidth;
    const targetWidth = compactTargetWidth + distributableWidth * 0.4;
    const gridWidth = (value: number) => Math.round(value * 100) / 100;
    cloudPushDesktopGridStyle.value = {
        gridTemplateColumns: `${gridWidth(informationWidth)}px ${gridWidth(targetWidth)}px ${gridWidth(statusWidth)}px ${gridWidth(statWidth)}px ${gridWidth(statWidth)}px ${gridWidth(statWidth)}px ${gridWidth(statWidth)}px ${gridWidth(actionsWidth)}px`
    };
};

const scheduleCloudPushDesktopGridSync = () => {
    if (typeof window === 'undefined' || cloudPushDesktopGridFrame !== null) return;
    cloudPushDesktopGridFrame = window.requestAnimationFrame(() => {
        cloudPushDesktopGridFrame = null;
        syncCloudPushDesktopGrid();
    });
};

const observeCloudPushDesktopGrid = () => {
    if (typeof window === 'undefined' || (!isWideDesktopViewport.value && !isDesktopPortraitViewport.value) || typeof ResizeObserver === 'undefined' || !cloudPushDesktopGridContainerRef.value) return;
    const searchField = document.querySelector<HTMLElement>('[data-testid="list-search-field"]');
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]');
    const configButton = document.querySelector<HTMLElement>('[data-testid="cloud-push-config-button"]');
    if (!searchField || !filters || !configButton) return;
    const targets = [cloudPushDesktopGridContainerRef.value, searchField, filters, configButton];
    if (cloudPushDesktopGridObserver && targets.every(target => cloudPushDesktopGridObservedTargets.includes(target))) return;
    cloudPushDesktopGridObserver?.disconnect();
    cloudPushDesktopGridObservedTargets = targets;
    cloudPushDesktopGridObserver = new ResizeObserver(() => {
        syncCloudPushDesktopGrid();
        scheduleCloudPushDesktopGridSync();
    });
    targets.forEach(target => cloudPushDesktopGridObserver?.observe(target));
};

const syncAndObserveCloudPushDesktopGrid = () => {
    observeCloudPushDesktopGrid();
    syncCloudPushDesktopGrid();
    scheduleCloudPushDesktopGridSync();
};

const dataPlaceholder = computed(() =>
    newMessage.value.type === 'command'
        ? '{"action":"refresh_config"}'
        : '{"url":"https://example.com"}'
);

// 新建推送弹窗
const createDialogOpen = ref(false);
const detailDialogOpen = ref(false);
const desktopDataExpanded = ref(false);
const newMessage = ref({
    title: '',
    content: '',
    data: '',
    type: 'notification' as PushMessageType,
    target: 'all' as PushTargetType,
    target_value: '',
    scheduled: false,
    scheduled_at: ''
});
const viewingMessage = ref<PushMessage | null>(null);

const openCreateDialog = () => {
    desktopDataExpanded.value = false;
    newMessage.value = {
        title: '',
        content: '',
        data: '',
        type: 'notification',
        target: 'all',
        target_value: '',
        scheduled: false,
        scheduled_at: ''
    };
    createDialogOpen.value = true;
};

const formatScheduledAt = (value: string) => {
    if (!value) return '';
    return `${value.replace('T', ' ')}:00`;
};

const sendPush = async () => {
    if (!newMessage.value.title.trim()) {
        toast.warning('请填写推送标题');
        return;
    }
    if (!newMessage.value.content.trim() && !newMessage.value.data.trim()) {
        toast.warning('请至少填写推送内容或附加数据');
        return;
    }
    if (newMessage.value.target !== 'all' && !newMessage.value.target_value.trim()) {
        toast.warning('请填写推送目标');
        return;
    }
    if (newMessage.value.scheduled && !newMessage.value.scheduled_at) {
        toast.warning('请选择定时发送时间');
        return;
    }
    try {
        const res = await api.post('cloud/pushes', {
            app_id: appStore.currentAppId,
            title: newMessage.value.title.trim(),
            content: newMessage.value.content.trim(),
            data: newMessage.value.data.trim(),
            type: newMessage.value.type,
            target_type: newMessage.value.target,
            target_value: newMessage.value.target_value.trim(),
            scheduled_at: newMessage.value.scheduled ? formatScheduledAt(newMessage.value.scheduled_at) : null
        });

        if (!newMessage.value.scheduled && res.data?.id) {
            await api.post(`cloud/pushes/${res.data.id}/send`);
        }

        toast.success(newMessage.value.scheduled ? '推送已计划' : '推送已发送');
        createDialogOpen.value = false;
        loadMessages();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '发送失败'));
    }
};

const viewDetail = (msg: PushMessage) => {
    viewingMessage.value = msg;
    detailDialogOpen.value = true;
};

const toggleMobileMessage = (messageId: string) => {
    expandedMobileMessageId.value = expandedMobileMessageId.value === messageId ? null : messageId;
};

const isMobileMessageExpanded = (messageId: string) => expandedMobileMessageId.value === messageId;

const handleMessageCardClick = (msg: PushMessage) => {
    if (window.matchMedia('(max-width: 639px)').matches) {
        toggleMobileMessage(msg.id);
        return;
    }

    viewDetail(msg);
};

const cancelScheduled = async (msg: PushMessage) => {
    try {
        await api.post(`/cloud/pushes/${msg.id}/cancel`);
        toast.disabled('已取消计划推送');
        loadMessages();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '取消失败'));
    }
};

const sendNow = async (msg: PushMessage) => {
    try {
        await api.post(`/cloud/pushes/${msg.id}/send`);
        toast.success('推送已发送');
        loadMessages();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '发送失败'));
    }
};

const retryPush = async (msg: PushMessage) => {
    try {
        await api.post(`/cloud/pushes/${msg.id}/retry`);

        if (!isFutureSchedule(msg.scheduled_at)) {
            await api.post(`/cloud/pushes/${msg.id}/send`);
            toast.success('已重新发送');
        } else {
            toast.success('已重新加入计划队列');
        }

        loadMessages();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '重试失败'));
    }
};

const deletePush = async (msg: PushMessage) => {
    try {
        await api.delete(`/cloud/pushes/${msg.id}`);
        toast.deleted('推送已删除');
        loadMessages();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败'));
    }
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const showHelp = () => {
    infoDialog.value = {
        open: true,
        title: '消息推送说明',
        content: [
            '【推送目标】\n• 全体用户: 向所有注册用户推送\n• 指定用户: 向特定用户ID推送\n• 指定设备: 向特定设备ID推送',
            '【推送统计】\n• 可拉取数: 服务端已匹配、可供客户端拉取的数量\n• 打开数: 用户点击查看的数量\n• 已读率: 衡量客户端打开情况',
            '【定时推送】\n可设置未来时间发送，适合活动预热、节日祝福等场景。',
            '【注意事项】\n• 避免频繁推送，以免被用户关闭通知权限\n• 内容简洁明了，标题吸引眼球\n• 重要通知建议选择用户活跃时段'
        ],
        paged: true,
        currentIndex: 0
    };
};

// 监听
watch(() => appStore.currentAppId, () => {
    checkModuleStatus();
    loadMessages();
});
watch(messages, () => {
    void nextTick(syncAndObserveCloudPushDesktopGrid);
}, { flush: 'post' });
watch([moduleLoading, moduleDisabled], ([isLoading, isDisabled]) => {
    if (!isLoading && !isDisabled) {
        void nextTick(syncAndObserveCloudPushDesktopGrid);
    }
});
onMounted(() => {
    checkModuleStatus();
    loadMessages();
    window.addEventListener('resize', syncAndObserveCloudPushDesktopGrid);
    void nextTick(syncAndObserveCloudPushDesktopGrid);
});
onUnmounted(() => {
    window.removeEventListener('resize', syncAndObserveCloudPushDesktopGrid);
    cloudPushDesktopGridObserver?.disconnect();
    cloudPushDesktopGridObserver = null;
    cloudPushDesktopGridObservedTargets = [];
    if (cloudPushDesktopGridFrame !== null) {
        window.cancelAnimationFrame(cloudPushDesktopGridFrame);
        cloudPushDesktopGridFrame = null;
    }
});
</script>

<template>
    <ModuleDisabledState
        v-if="moduleLoading || moduleDisabled"
        :loading="moduleLoading"
        :disabled="moduleDisabled"
        title="云端业务已禁用"
        description="当前应用的云端业务未启用。如需使用消息推送功能，请前往应用配置中开启「云端业务」选项。"
        @configure="goToAppConfig"
    />

    <!-- 正常内容 -->
    <div v-else data-testid="cloud-push-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">

        <Teleport v-if="hasAppFilterActions" to="#app-filter-actions" defer>
            <TooltipButton
                v-if="appStore.currentAppId"
                data-testid="cloud-push-mobile-create-button"
                label="新建"
                variant="default"
                size="icon"
                class="h-8 w-8 !flex-none sm:hidden"
                @click="openCreateDialog"
            >
                <Plus class="w-3.5 h-3.5" />
            </TooltipButton>
        </Teleport>

        <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
            <TooltipButton
                label="消息推送说明"
                variant="ghost"
                size="icon"
                class="h-9 w-9 text-amber-400/70 hover:text-amber-400"
                @click="showHelp"
            >
                <Lightbulb class="w-4 h-4" />
                <span class="sr-only">消息推送说明</span>
            </TooltipButton>
        </Teleport>

        <CompactDesktopRefreshButton data-testid="cloud-push-header-refresh" label="刷新消息推送" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshMessages">
            <Button size="sm" variant="outline" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || !appStore.currentAppId" @click="refreshMessages">
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
            </Button>
        </CompactDesktopRefreshButton>

        <Teleport to="#page-header-actions" defer>
            <div class="flex items-center gap-2">
                <Button
                    v-if="appStore.currentAppId"
                    data-testid="cloud-push-desktop-create-button"
                    size="sm"
                    class="hidden h-8 text-xs sm:inline-flex"
                    @click="openCreateDialog"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建
                </Button>
            </div>
        </Teleport>


        <!-- 搜索和筛选 -->
        <ListSearchToolbar
            v-model="searchQuery"
            search-id="push-search"
            search-label="搜索推送"
            search-placeholder="搜索推送标题或内容..."
            :disabled="!appStore.currentAppId"
            filter-variant="tabs"
            mobile-inline-controls
        >
            <template #filters>
                <Label
                    id="cloud-push-status-filter-label"
                    for="cloud-push-status-filter"
                    class="sr-only"
                >
                    筛选推送状态
                </Label>
                <Select
                    id="cloud-push-status-filter"
                    :model-value="statusFilter"
                    @update:model-value="value => statusFilter = value as PushStatusFilter"
                >
                    <SelectTrigger
                        id="cloud-push-status-filter-trigger"
                        aria-labelledby="cloud-push-status-filter-label"
                        data-testid="cloud-push-status-filter-select"
                        class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                        aria-label="筛选推送状态"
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
                    ariaLabel="筛选推送状态"
                    test-id="cloud-push-status-filter-tabs"
                    option-test-id-prefix="cloud-push-status-filter-chip"
                    class="hidden sm:inline-flex"
                    :disabled="!appStore.currentAppId"
                    @update:model-value="value => statusFilter = value as PushStatusFilter"
                />
            </template>
            <template #actions>
                <Button data-testid="cloud-push-config-button" variant="outline" size="sm" class="h-8 text-xs" @click="goNotifyConfig"><Settings2 class="w-3.5 h-3.5 mr-1.5" /> 配置
                </Button>
            </template>
        </ListSearchToolbar>

        <div
            :ref="cloudPushScrollbarAlignment.setScrollContainer"
            data-testid="cloud-push-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
        <div :ref="cloudPushScrollbarAlignment.setContentContainer" data-testid="cloud-push-content" class="space-y-3 md:space-y-4">
        <ListLoadingState v-if="loading" />

        <ListEmptyState v-else-if="!appStore.currentAppId" :icon="Bell" message="暂无推送记录，请先创建应用" compact />

        <ListErrorState
            v-else-if="loadError && filteredMessages.length === 0"
            title="推送记录暂时不可用"
            :message="loadError"
            @retry="loadMessages"
        />

        <!-- 推送列表 -->
        <div v-else-if="filteredMessages.length > 0" class="space-y-4">
            <StaleDataAlert
                v-if="loadError"
                title="当前显示的是上次成功加载的推送记录"
                :message="loadError"
                @retry="refreshMessages"
            />

            <div v-if="!isDesktopListViewport" class="space-y-3 sm:hidden">
            <Card v-for="msg in filteredMessages" :key="msg.id"
                data-testid="cloud-push-card"
                :class="cn('app-content-panel overflow-hidden shadow-none border-muted hover:border-primary/30 transition-all cursor-pointer', msg.status === 'failed' && 'border-red-500/30')"
                :aria-expanded="isMobileMessageExpanded(msg.id)"
                @click="handleMessageCardClick(msg)">
                <CardContent class="relative min-w-0 overflow-hidden p-4">
                    <div class="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                        <div class="flex min-w-0 items-start space-x-4 flex-1 pr-9 sm:pr-0">
                            <div :class="cn('shrink-0 p-2.5 rounded-xl', getTargetMeta(msg.target).bg)">
                                <component :is="getTargetMeta(msg.target).icon" :class="cn('w-5 h-5', getTargetMeta(msg.target).color)" />
                            </div>
                            <div class="flex-1 min-w-0">
                                <div class="mb-1 flex flex-wrap items-center gap-2">
                                    <h3 class="font-bold truncate">{{ msg.title }}</h3>
                                    <Badge :class="cn('text-[10px] h-4', getMessageTypeMeta(msg.type).bg, getMessageTypeMeta(msg.type).color)">
                                        <component :is="getMessageTypeMeta(msg.type).icon" class="w-3 h-3 mr-1" />
                                        {{ getMessageTypeMeta(msg.type).label }}
                                    </Badge>
                                    <Badge :class="cn('hidden h-4 text-[10px] sm:inline-flex', getStatusMeta(msg.status).bg, getStatusMeta(msg.status).color)">
                                        <component :is="getStatusMeta(msg.status).icon" class="w-3 h-3 mr-1" />
                                        {{ getStatusMeta(msg.status).label }}
                                    </Badge>
                                </div>
                                <p class="text-sm text-muted-foreground line-clamp-1 mb-2">{{ msg.content || '仅附加数据' }}</p>
                                <p v-if="msg.failure_reason" data-testid="cloud-push-failure-reason" class="text-xs text-red-500">
                                    {{ getFailureReasonLabel(msg.failure_reason) }}
                                </p>
                                <div class="hidden items-center space-x-4 text-xs text-muted-foreground sm:flex">
                                    <span class="flex items-center">
                                        <component :is="getTargetMeta(msg.target).icon" class="w-3 h-3 mr-1" />
                                        {{ getTargetMeta(msg.target).label }}
                                        <span v-if="msg.target_value" class="ml-1">({{ msg.target_value }})</span>
                                    </span>
                                    <span v-if="msg.status === 'scheduled'" class="flex items-center text-amber-500">
                                        <Calendar class="w-3 h-3 mr-1" /> 计划: {{ msg.scheduled_at ? formatDateTime(msg.scheduled_at) : '-' }}
                                    </span>
                                    <span v-else class="flex items-center">
                                        <Clock class="w-3 h-3 mr-1" /> {{ msg.sent_at ? formatDateTime(msg.sent_at) : '-' }}
                                    </span>
                                </div>
                            </div>
                        </div>

                        <div data-testid="cloud-push-mobile-summary" class="space-y-2 border-t border-border/50 pt-2 text-xs text-muted-foreground sm:hidden">
                            <div data-testid="cloud-push-mobile-target-row" class="flex min-w-0 items-center justify-between gap-2">
                                <span class="flex min-w-0 items-center gap-1.5 truncate">
                                <component :is="getTargetMeta(msg.target).icon" class="h-3 w-3 shrink-0" />
                                <span class="truncate">{{ getTargetMeta(msg.target).label }}{{ msg.target_value ? ` (${msg.target_value})` : '' }}</span>
                                </span>
                                <Badge data-testid="cloud-push-mobile-status" :class="cn('h-5 shrink-0 whitespace-nowrap text-[10px]', getStatusMeta(msg.status).bg, getStatusMeta(msg.status).color)">
                                    <component :is="getStatusMeta(msg.status).icon" class="mr-1 h-3 w-3" />
                                    {{ getStatusMeta(msg.status).label }}
                                </Badge>
                            </div>
                            <div class="flex items-center gap-1.5">
                                <Calendar v-if="msg.status === 'scheduled'" class="h-3 w-3 shrink-0 text-amber-500" />
                                <Clock v-else class="h-3 w-3 shrink-0" />
                                <span>{{ msg.status === 'scheduled' ? '计划' : '发送' }}: {{ msg.status === 'scheduled' ? (msg.scheduled_at ? formatDateTime(msg.scheduled_at) : '-') : (msg.sent_at ? formatDateTime(msg.sent_at) : '-') }}</span>
                            </div>
                            <div v-if="msg.status === 'sent'" class="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] gap-3 rounded-md border border-border/50 bg-background/70 px-2.5 py-2">
                                <span class="flex min-w-0 items-center justify-between gap-2"><span class="truncate">目标数</span><b class="shrink-0 text-foreground">{{ msg.stats.total.toLocaleString() }}</b></span>
                                <span class="flex min-w-0 items-center justify-between gap-2"><span class="truncate">可拉取</span><b class="shrink-0 text-green-600">{{ msg.stats.available.toLocaleString() }}</b></span>
                            </div>
                        </div>

                        <div v-if="msg.status === 'sent'" data-testid="cloud-push-card-actions" class="absolute right-3 top-3 flex items-center justify-end sm:hidden" @click.stop>
                            <DropdownMenu>
                                <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8">
                                    <MoreHorizontal class="w-4 h-4" />
                                </TooltipDropdownMenuTriggerButton>
                                <DropdownMenuContent align="end">
                                    <DropdownMenuItem @click="viewDetail(msg)">
                                        <Eye class="w-4 h-4 mr-2" /> 查看详情
                                    </DropdownMenuItem>
                                    <DropdownMenuItem @click="deletePush(msg)" class="text-destructive">
                                        <Trash2 class="w-4 h-4 mr-2" /> 删除
                                    </DropdownMenuItem>
                                </DropdownMenuContent>
                            </DropdownMenu>
                        </div>

                        <!-- 桌面统计数据保持原有横向布局。 -->
                        <div v-if="msg.status === 'sent'" data-testid="cloud-push-desktop-stats" class="hidden items-center space-x-6 sm:flex" @click.stop>
                            <div class="grid grid-cols-2 lg:grid-cols-4 gap-4 text-center">
                                <div>
                                    <p class="text-sm font-bold">{{ msg.stats.total.toLocaleString() }}</p>
                                    <p class="text-[10px] text-muted-foreground">目标数</p>
                                </div>
                                <div>
                                    <p class="text-sm font-bold text-green-600">{{ msg.stats.available.toLocaleString() }}</p>
                                    <p class="text-[10px] text-muted-foreground">可拉取</p>
                                </div>
                                <div>
                                    <p class="text-sm font-bold text-blue-600">{{ msg.stats.opened.toLocaleString() }}</p>
                                    <p class="text-[10px] text-muted-foreground">打开</p>
                                </div>
                                <div>
                                    <p class="text-sm font-bold" :class="msg.stats.failed > 0 ? 'text-red-500' : 'text-muted-foreground'">
                                        {{ msg.stats.failed }}
                                    </p>
                                    <p class="text-[10px] text-muted-foreground">失败</p>
                                </div>
                            </div>
                            <DropdownMenu>
                                <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8">
                                    <MoreHorizontal class="w-4 h-4" />
                                </TooltipDropdownMenuTriggerButton>
                                <DropdownMenuContent align="end">
                                    <DropdownMenuItem @click="viewDetail(msg)">
                                        <Eye class="w-4 h-4 mr-2" /> 查看详情
                                    </DropdownMenuItem>
                                    <DropdownMenuItem @click="deletePush(msg)" class="text-destructive">
                                        <Trash2 class="w-4 h-4 mr-2" /> 删除
                                    </DropdownMenuItem>
                                </DropdownMenuContent>
                            </DropdownMenu>
                        </div>

                        <!-- 计划中的操作 -->
                        <div v-else-if="msg.status === 'scheduled'" class="flex items-center space-x-2" @click.stop>
                            <Button size="sm" variant="outline" class="h-8 text-xs" @click="cancelScheduled(msg)">
                                取消计划
                            </Button>
                        </div>

                        <div v-else-if="msg.status === 'pending'" class="flex items-center space-x-2" @click.stop>
                            <Button size="sm" class="h-8 text-xs" @click="sendNow(msg)">
                                立即发送
                            </Button>
                            <TooltipButton label="删除推送" size="sm" variant="ghost" class="h-8 w-8 text-destructive" @click="deletePush(msg)">
                                <Trash2 class="w-4 h-4" />
                            </TooltipButton>
                        </div>

                        <!-- 失败的操作 -->
                        <div v-else-if="msg.status === 'failed'" class="flex items-center space-x-2" @click.stop>
                            <Button size="sm" variant="outline" class="h-8 text-xs" @click="retryPush(msg)">
                                重试
                            </Button>
                            <TooltipButton label="删除推送" size="sm" variant="ghost" class="h-8 w-8 text-destructive" @click="deletePush(msg)">
                                <Trash2 class="w-4 h-4" />
                            </TooltipButton>
                        </div>

                        <div v-else-if="msg.status === 'cancelled'" class="flex items-center space-x-2" @click.stop>
                            <Button size="sm" variant="outline" class="h-8 text-xs" @click="retryPush(msg)">
                                重新加入
                            </Button>
                            <Button size="sm" variant="outline" class="h-8 text-xs" @click="deletePush(msg)">
                                删除记录
                            </Button>
                        </div>
                    </div>
                    <div
                        v-if="isMobileMessageExpanded(msg.id)"
                        data-testid="cloud-push-mobile-details"
                        class="mt-3 grid grid-cols-2 gap-x-3 gap-y-2 rounded-md bg-background/35 px-2.5 py-2 text-xs text-muted-foreground sm:hidden"
                    >
                        <span class="col-span-2 min-w-0 truncate">目标 {{ getTargetMeta(msg.target).label }}{{ msg.target_value && !getTargetMeta(msg.target).label.includes(`(${msg.target_value})`) ? ` (${msg.target_value})` : '' }}</span>
                        <span v-if="msg.failure_reason" class="col-span-2 min-w-0 truncate text-red-500">失败原因 {{ getFailureReasonLabel(msg.failure_reason) }}</span>
                        <template v-if="msg.status === 'sent'">
                            <span class="text-blue-600">打开 {{ msg.stats.opened.toLocaleString() }}</span>
                            <span class="text-right" :class="msg.stats.failed > 0 ? 'text-red-500' : ''">失败 {{ msg.stats.failed }}</span>
                        </template>
                        <span class="col-span-2 min-w-0 truncate">创建于 {{ formatDateTime(msg.created_at) }}</span>
                    </div>
                </CardContent>
            </Card>
            </div>

            <Card v-if="isDesktopListViewport" class="app-content-panel hidden border-muted shadow-none sm:block">
                <CardContent class="p-0">
                    <div ref="cloudPushDesktopGridContainerRef" data-testid="cloud-push-desktop-grid-container" class="divide-y">
                        <div
                            v-for="msg in filteredMessages"
                            :key="msg.id"
                            data-testid="cloud-push-desktop-row"
                            :style="cloudPushDesktopGridStyle"
                            :aria-expanded="expandedDesktopMessageId === msg.id"
                            :class="cn('group hidden cursor-pointer items-center transition-colors hover:bg-muted/30 sm:grid sm:grid-cols-[minmax(180px,1.5fr)_minmax(120px,1fr)_70px_48px_48px_48px_48px_112px] sm:py-0', msg.status === 'failed' && 'bg-destructive/[0.02]')"
                            @click="toggleDesktopMessage(msg.id)"
                        >
                            <div class="min-w-0 px-3 py-2">
                                <div class="flex min-w-0 items-center gap-2">
                                    <component :is="getMessageTypeMeta(msg.type).icon" :class="cn('h-3.5 w-3.5 shrink-0', getMessageTypeMeta(msg.type).color)" />
                                    <p class="truncate text-sm font-semibold text-foreground">{{ msg.title }}</p>
                                </div>
                                <p class="mt-0.5 truncate text-[10px] text-muted-foreground">{{ msg.content || '仅附加数据' }}</p>
                            </div>
                            <div data-testid="cloud-push-desktop-target" class="min-w-0 border-l border-border/60 px-2 py-2 text-center text-xs text-muted-foreground">
                                <p class="truncate">{{ getTargetMeta(msg.target).label }}</p>
                                <p class="truncate text-[10px] text-muted-foreground/70">{{ msg.target_value || '默认范围' }}</p>
                            </div>
                            <div data-testid="cloud-push-desktop-status" class="flex min-w-0 items-center justify-center border-l border-border/60 py-2">
                                <Badge :class="cn('h-5 shrink-0 text-[10px]', getStatusMeta(msg.status).bg, getStatusMeta(msg.status).color)">{{ getStatusMeta(msg.status).label }}</Badge>
                            </div>
                            <div class="min-w-0 border-l border-border/60 px-1 py-2 text-center"><p class="text-sm font-semibold">{{ msg.stats.total.toLocaleString() }}</p><p class="text-[10px] text-muted-foreground">目标</p></div>
                            <div class="min-w-0 border-l border-border/60 px-1 py-2 text-center"><p class="text-sm font-semibold text-green-600">{{ msg.stats.available.toLocaleString() }}</p><p class="text-[10px] text-muted-foreground">可拉取</p></div>
                            <div class="min-w-0 border-l border-border/60 px-1 py-2 text-center"><p class="text-sm font-semibold text-blue-600">{{ msg.stats.opened.toLocaleString() }}</p><p class="text-[10px] text-muted-foreground">打开</p></div>
                            <div class="min-w-0 border-l border-border/60 px-1 py-2 text-center"><p :class="cn('text-sm font-semibold', msg.stats.failed > 0 ? 'text-destructive' : 'text-muted-foreground')">{{ msg.stats.failed }}</p><p class="text-[10px] text-muted-foreground">失败</p></div>
                            <div data-testid="cloud-push-desktop-actions" class="flex min-w-0 items-center justify-end gap-1 border-l border-border px-2 py-2" @click.stop>
                                <TooltipButton v-if="msg.status === 'pending'" label="立即发送" variant="ghost" size="icon" class="h-8 w-8" @click="sendNow(msg)"><Send class="h-3.5 w-3.5" /><span class="sr-only">立即发送</span></TooltipButton>
                                <TooltipButton v-else-if="msg.status === 'scheduled'" label="取消计划" variant="ghost" size="icon" class="h-8 w-8" @click="cancelScheduled(msg)"><Calendar class="h-3.5 w-3.5" /><span class="sr-only">取消计划</span></TooltipButton>
                                <TooltipButton v-else-if="msg.status === 'failed' || msg.status === 'cancelled'" :label="msg.status === 'failed' ? '重试推送' : '重新加入'" variant="ghost" size="icon" class="h-8 w-8" @click="retryPush(msg)"><RefreshCw class="h-3.5 w-3.5" /></TooltipButton>
                                <DropdownMenu>
                                    <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8 text-muted-foreground hover:text-foreground"><MoreHorizontal class="h-4 w-4" /></TooltipDropdownMenuTriggerButton>
                                    <DropdownMenuContent align="end">
                                        <DropdownMenuItem @click="viewDetail(msg)"><Eye class="mr-2 h-4 w-4" /> 查看详情</DropdownMenuItem>
                                        <DropdownMenuItem @click="deletePush(msg)" class="text-destructive"><Trash2 class="mr-2 h-4 w-4" /> 删除</DropdownMenuItem>
                                    </DropdownMenuContent>
                                </DropdownMenu>
                                <TooltipButton :label="expandedDesktopMessageId === msg.id ? '收起详情' : '展开详情'" variant="ghost" size="icon" class="h-8 w-8" @click="toggleDesktopMessage(msg.id)"><ChevronDown :class="cn('h-4 w-4 transition-transform', expandedDesktopMessageId === msg.id && 'rotate-180')" /></TooltipButton>
                            </div>
                            <div
                                v-if="expandedDesktopMessageId === msg.id"
                                data-testid="cloud-push-desktop-details"
                                :style="cloudPushDesktopGridStyle"
                                class="col-span-full grid border-t border-border/60 bg-muted/10 py-2 text-xs text-muted-foreground sm:grid-cols-[minmax(180px,1.5fr)_minmax(120px,1fr)_70px_48px_48px_48px_48px_112px]"
                            >
                                <HoverTooltip :content="msg.id">
                                    <p class="min-w-0 truncate px-3"><span class="mr-1 text-muted-foreground/70">推送 ID</span>{{ msg.id }}</p>
                                </HoverTooltip>
                                <p data-testid="cloud-push-desktop-created-at" class="min-w-0 truncate px-2 text-center text-[10px]"><span class="mr-1 text-muted-foreground/70">创建时间</span>{{ formatDateTime(msg.created_at) }}</p>
                                <p data-testid="cloud-push-desktop-sent-at" class="col-span-3 min-w-0 truncate px-2 text-center text-[10px]"><span class="mr-1 text-muted-foreground/70">{{ msg.status === 'scheduled' ? '计划时间' : '发送时间' }}</span>{{ msg.status === 'scheduled' ? (msg.scheduled_at ? formatDateTime(msg.scheduled_at) : '-') : (msg.sent_at ? formatDateTime(msg.sent_at) : '-') }}</p>
                                <p data-testid="cloud-push-desktop-data" class="col-span-3 min-w-0 truncate px-2 text-center text-[10px]"><span class="mr-1 text-muted-foreground/70">附加数据</span>{{ msg.data || '-' }}</p>
                            </div>
                        </div>
                    </div>
                </CardContent>
            </Card>
        </div>

        <!-- 空状态 -->
        <ListEmptyState v-else :icon="Bell" message="暂无推送记录" compact />
        </div>
    </div>

    <!-- 新建推送弹窗 -->
    <Dialog :open="createDialogOpen" @update:open="v => createDialogOpen = v">
        <DialogContent data-testid="cloud-push-create-content" :show-close="false" class="max-w-[620px] sm:max-w-[760px] sm:gap-2">
            <DialogHeaderRow test-id="cloud-push-create" :icon="Megaphone" title="新建推送" description="配置推送标题、内容和目标范围" class="max-sm:pr-1" />
            <div class="max-h-[72vh] overflow-y-auto pr-1 sm:overflow-visible sm:pr-0">
                <div class="space-y-3 sm:hidden">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <div class="space-y-3">
                        <div class="space-y-1.5">
                            <Label id="cloud-push-mobile-title-label" for="cloud-push-mobile-title" class="block text-xs font-bold opacity-70 uppercase">推送标题</Label>
                            <Input id="cloud-push-mobile-title" v-model="newMessage.title" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" placeholder="输入推送标题..." />
                        </div>
                        <div class="space-y-1.5">
                            <Label id="cloud-push-mobile-content-label" for="cloud-push-mobile-content" class="block text-xs font-bold opacity-70 uppercase">推送内容</Label>
                            <Textarea id="cloud-push-mobile-content" v-model="newMessage.content" rows="4" :class="['w-full min-w-0 rounded-md', dialogTextareaClass]" placeholder="输入推送内容..." />
                        </div>
                        <div class="space-y-1.5">
                            <Label id="cloud-push-mobile-data-label" for="cloud-push-mobile-data" class="block text-xs font-bold opacity-70 uppercase">附加数据</Label>
                            <Textarea id="cloud-push-mobile-data" v-model="newMessage.data" rows="3" :class="['w-full min-w-0 rounded-md', dialogTextareaClass]" :placeholder="dataPlaceholder" />
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        消息内容
                    </span>
                </div>

                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <div class="grid gap-2 sm:grid-cols-2">
                        <div class="space-y-1.5">
                            <Label id="cloud-push-mobile-type-label" for="cloud-push-mobile-type" class="block text-xs font-bold opacity-70 uppercase">推送类型</Label>
                            <Select id="cloud-push-mobile-type" v-model="newMessage.type">
                                <SelectTrigger id="cloud-push-mobile-type-trigger" aria-labelledby="cloud-push-mobile-type-label" :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="notification">通知</SelectItem>
                                    <SelectItem value="message">消息</SelectItem>
                                    <SelectItem value="command">命令</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div class="space-y-1.5">
                            <Label id="cloud-push-mobile-target-label" for="cloud-push-mobile-target" class="block text-xs font-bold opacity-70 uppercase">推送目标</Label>
                            <Select id="cloud-push-mobile-target" v-model="newMessage.target">
                                <SelectTrigger id="cloud-push-mobile-target-trigger" aria-labelledby="cloud-push-mobile-target-label" :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="all">全体用户</SelectItem>
                                    <SelectItem value="user">指定用户</SelectItem>
                                    <SelectItem value="device">指定设备</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div v-if="newMessage.target !== 'all'" class="space-y-1.5 sm:col-span-2">
                            <Label id="cloud-push-mobile-target-value-label" for="cloud-push-mobile-target-value" class="block text-xs font-bold opacity-70 uppercase">
                                {{ newMessage.target === 'device' ? '设备ID' : '用户ID' }}
                            </Label>
                            <Input
                                id="cloud-push-mobile-target-value"
                                v-model="newMessage.target_value"
                                :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]"
                                :placeholder="newMessage.target === 'device' ? 'device_12345' : 'user_12345'"
                            />
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        投递范围
                    </span>
                </div>

                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <div class="space-y-3">
                        <div class="space-y-1.5">
                            <div class="block text-xs font-bold opacity-70 uppercase">发送模式</div>
                            <label
                                for="scheduled"
                                class="flex cursor-pointer items-center gap-2 rounded-lg border border-border/50 bg-background/70 px-3 py-2 text-sm transition-colors hover:border-primary/30 hover:bg-background/90"
                            >
                                <input type="checkbox" v-model="newMessage.scheduled" id="scheduled" class="rounded" />
                                <span>定时发送</span>
                            </label>
                        </div>
                        <div v-if="newMessage.scheduled" class="space-y-1.5">
                            <Label id="cloud-push-mobile-scheduled-at-label" for="cloud-push-mobile-scheduled-at" class="block text-xs font-bold opacity-70 uppercase">发送时间</Label>
                            <Input id="cloud-push-mobile-scheduled-at" type="datetime-local" v-model="newMessage.scheduled_at" :class="['cloud-push-datetime-input h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400">
                        发送设置
                    </span>
                </div>
                </div>

                <div data-testid="cloud-push-desktop-form" class="hidden divide-y divide-border/60 border-y border-border/60 sm:block">
                    <div class="space-y-3 py-2">
                        <div data-testid="cloud-push-desktop-primary-grid" class="grid grid-cols-[minmax(0,1fr)_140px_160px] gap-3">
                            <div class="space-y-1.5">
                                <Label id="cloud-push-desktop-title-label" for="cloud-push-desktop-title" class="block text-xs font-bold opacity-70 uppercase">推送标题</Label>
                                <Input id="cloud-push-desktop-title" v-model="newMessage.title" :class="['h-8 w-full min-w-0 rounded-md', dialogInputClass]" placeholder="输入推送标题..." />
                            </div>
                            <div class="space-y-1.5">
                                <Label id="cloud-push-desktop-type-label" for="cloud-push-desktop-type" class="block text-xs font-bold opacity-70 uppercase">推送类型</Label>
                                <Select id="cloud-push-desktop-type" v-model="newMessage.type">
                                    <SelectTrigger id="cloud-push-desktop-type-trigger" aria-labelledby="cloud-push-desktop-type-label" :class="['h-8 w-full min-w-0 py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="notification">通知</SelectItem>
                                        <SelectItem value="message">消息</SelectItem>
                                        <SelectItem value="command">命令</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div class="space-y-1.5">
                                <Label id="cloud-push-desktop-target-label" for="cloud-push-desktop-target" class="block text-xs font-bold opacity-70 uppercase">推送目标</Label>
                                <Select id="cloud-push-desktop-target" v-model="newMessage.target">
                                    <SelectTrigger id="cloud-push-desktop-target-trigger" aria-labelledby="cloud-push-desktop-target-label" :class="['h-8 w-full min-w-0 py-0', dialogSelectTriggerClass]"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="all">全体用户</SelectItem>
                                        <SelectItem value="user">指定用户</SelectItem>
                                        <SelectItem value="device">指定设备</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div v-if="newMessage.target !== 'all'" class="col-span-3 grid grid-cols-[140px_minmax(0,1fr)] items-center gap-3">
                                <Label id="cloud-push-desktop-target-value-label" for="cloud-push-desktop-target-value" class="text-xs font-bold opacity-70 uppercase">{{ newMessage.target === 'device' ? '设备ID' : '用户ID' }}</Label>
                                <Input id="cloud-push-desktop-target-value" v-model="newMessage.target_value" :class="['h-8 w-full min-w-0 rounded-md', dialogInputClass]" :placeholder="newMessage.target === 'device' ? 'device_12345' : 'user_12345'" />
                            </div>
                        </div>

                        <div class="space-y-1.5">
                            <Label id="cloud-push-desktop-content-label" for="cloud-push-desktop-content" class="block text-xs font-bold opacity-70 uppercase">推送内容</Label>
                            <Textarea id="cloud-push-desktop-content" v-model="newMessage.content" rows="3" :class="['w-full min-w-0 rounded-md', dialogTextareaClass]" placeholder="输入推送内容..." />
                        </div>
                    </div>

                    <div class="py-2">
                        <button data-testid="cloud-push-desktop-data-toggle" type="button" class="flex h-6 w-full items-center justify-between text-sm font-medium transition-colors hover:text-primary" @click="desktopDataExpanded = !desktopDataExpanded">
                            <span>附加数据</span>
                            <ChevronDown :class="cn('h-4 w-4 text-muted-foreground transition-transform', desktopDataExpanded && 'rotate-180')" />
                        </button>
                        <div v-if="desktopDataExpanded" data-testid="cloud-push-desktop-data-field" class="pt-2">
                            <Label id="cloud-push-desktop-data-label" for="cloud-push-desktop-data" class="sr-only">附加数据</Label>
                            <Textarea id="cloud-push-desktop-data" v-model="newMessage.data" rows="2" :class="['w-full min-w-0 rounded-md', dialogTextareaClass]" :placeholder="dataPlaceholder" />
                        </div>
                    </div>

                    <div class="py-2">
                        <button data-testid="cloud-push-desktop-schedule-toggle" type="button" class="flex h-6 w-full items-center justify-between text-sm font-medium transition-colors hover:text-primary" @click="newMessage.scheduled = !newMessage.scheduled">
                            <span class="flex items-center gap-2"><Clock class="h-4 w-4 text-muted-foreground" /> 定时发送</span>
                            <span class="flex items-center gap-2 text-xs text-muted-foreground">{{ newMessage.scheduled ? '已开启' : '立即发送' }}<ChevronDown :class="cn('h-4 w-4 transition-transform', newMessage.scheduled && 'rotate-180')" /></span>
                        </button>
                        <div v-if="newMessage.scheduled" data-testid="cloud-push-desktop-schedule-field" class="grid grid-cols-[96px_minmax(0,1fr)] items-center gap-3 pt-2">
                            <Label id="cloud-push-desktop-scheduled-at-label" for="cloud-push-desktop-scheduled-at" class="text-xs font-bold opacity-70 uppercase">发送时间</Label>
                            <Input id="cloud-push-desktop-scheduled-at" type="datetime-local" v-model="newMessage.scheduled_at" :class="['cloud-push-datetime-input h-8 w-full min-w-0 rounded-md', dialogInputClass]" />
                        </div>
                    </div>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="createDialogOpen = false">取消</Button>
                <Button class="sm:h-8 sm:px-3 sm:py-0" @click="sendPush">
                    <Send class="w-4 h-4 mr-1.5" />
                    {{ newMessage.scheduled ? '计划推送' : '立即发送' }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 详情弹窗 -->
    <Dialog :open="detailDialogOpen" @update:open="v => detailDialogOpen = v">
        <DialogContent data-testid="cloud-push-detail-content" class="max-w-[860px] max-sm:grid-rows-[auto_minmax(0,1fr)_auto] max-sm:gap-3 max-sm:overflow-hidden max-sm:p-3 sm:max-w-[760px] sm:gap-3" v-if="viewingMessage">
            <DialogHeader class="sm:space-y-1">
                <DialogTitle class="flex items-center text-base font-semibold">
                    <Mail class="mr-2 h-4 w-4 text-primary" />
                    推送详情
                </DialogTitle>
                <DialogDescription class="sr-only">查看推送消息详细信息和统计数据</DialogDescription>
            </DialogHeader>
            <div data-testid="cloud-push-detail-scroll-area" class="min-h-0 max-sm:overflow-y-auto max-sm:pr-1">
                <div class="grid gap-4 max-sm:gap-2 sm:grid-cols-[minmax(0,1.25fr)_minmax(240px,0.75fr)] sm:gap-6">
                <div class="space-y-4 max-sm:space-y-2 sm:space-y-0 sm:divide-y sm:divide-border/60 sm:border-y sm:border-border/60">
                    <div data-testid="cloud-push-detail-basic-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 max-sm:pt-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-3">
                        <h3 class="font-bold text-lg">{{ viewingMessage.title }}</h3>
                        <div class="flex items-center space-x-2 mt-2">
                            <Badge :class="cn('text-[10px]', getMessageTypeMeta(viewingMessage.type).bg, getMessageTypeMeta(viewingMessage.type).color)">
                                {{ getMessageTypeMeta(viewingMessage.type).label }}
                            </Badge>
                            <Badge :class="cn('text-[10px]', getTargetMeta(viewingMessage.target).bg, getTargetMeta(viewingMessage.target).color)">
                                {{ getTargetMeta(viewingMessage.target).label }}
                            </Badge>
                            <Badge :class="cn('text-[10px]', getStatusMeta(viewingMessage.status).bg, getStatusMeta(viewingMessage.status).color)">
                                {{ getStatusMeta(viewingMessage.status).label }}
                            </Badge>
                        </div>
                        <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                            基本信息
                        </span>
                    </div>
                    <div data-testid="cloud-push-detail-message-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-4 pb-4 pt-7 max-sm:px-3 max-sm:pb-3 max-sm:pt-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-3">
                        <p class="text-sm">{{ viewingMessage.content }}</p>
                        <span class="pointer-events-none absolute right-4 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 max-sm:inline-flex sm:hidden dark:text-cyan-400">
                            推送内容
                        </span>
                    </div>
                    <div v-if="viewingMessage.failure_reason" data-testid="cloud-push-detail-failure-panel" class="relative rounded-lg border border-red-500/20 bg-red-500/5 px-4 pb-4 pt-7 max-sm:px-3 max-sm:pb-3 max-sm:pt-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-3">
                        <p class="text-sm text-red-500">{{ getFailureReasonLabel(viewingMessage.failure_reason) }}</p>
                        <span class="pointer-events-none absolute right-4 top-2 inline-flex items-center rounded-md bg-red-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-red-600 max-sm:inline-flex sm:hidden dark:text-red-400">
                            失败原因
                        </span>
                    </div>
                    <div v-if="viewingMessage.data" data-testid="cloud-push-detail-data-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-4 pb-4 pt-7 max-sm:px-3 max-sm:pb-3 max-sm:pt-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-3">
                        <pre class="text-xs whitespace-pre-wrap break-all">{{ viewingMessage.data }}</pre>
                        <span class="pointer-events-none absolute right-4 top-2 inline-flex items-center rounded-md bg-blue-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-blue-600 max-sm:inline-flex sm:hidden dark:text-blue-400">
                            附加数据
                        </span>
                    </div>
                </div>
                <div class="space-y-4 max-sm:space-y-2 sm:space-y-0 sm:divide-y sm:divide-border/60 sm:border-y sm:border-border/60">
                    <div data-testid="cloud-push-detail-stats-panel" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-8 max-sm:pt-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-3" v-if="viewingMessage.status === 'sent'">
                        <div data-testid="cloud-push-detail-stats-grid" class="grid grid-cols-2 gap-1.5 text-sm">
                            <div data-testid="cloud-push-detail-stat-total" class="rounded-sm border border-border/50 bg-background/70 px-2 py-1.5 text-center max-sm:flex max-sm:items-center max-sm:justify-between max-sm:gap-2 max-sm:text-left sm:bg-transparent">
                                <p data-testid="cloud-push-detail-stat-value" class="text-base font-bold leading-tight max-sm:order-2 max-sm:shrink-0">{{ viewingMessage.stats.total.toLocaleString() }}</p>
                                <p data-testid="cloud-push-detail-stat-label" class="mt-0.5 text-[10px] text-muted-foreground max-sm:order-1 max-sm:mt-0">目标数</p>
                            </div>
                            <div data-testid="cloud-push-detail-stat-delivered" class="rounded-sm border border-green-500/20 bg-green-500/10 px-2 py-1.5 text-center max-sm:flex max-sm:items-center max-sm:justify-between max-sm:gap-2 max-sm:text-left sm:border-border/50 sm:bg-transparent">
                                <p data-testid="cloud-push-detail-stat-value" class="text-base font-bold leading-tight text-green-600 max-sm:order-2 max-sm:shrink-0">{{ viewingMessage.stats.available.toLocaleString() }}</p>
                                <p data-testid="cloud-push-detail-stat-label" class="mt-0.5 text-[10px] text-muted-foreground max-sm:order-1 max-sm:mt-0">可拉取</p>
                            </div>
                            <div data-testid="cloud-push-detail-stat-opened" class="rounded-sm border border-blue-500/20 bg-blue-500/10 px-2 py-1.5 text-center max-sm:flex max-sm:items-center max-sm:justify-between max-sm:gap-2 max-sm:text-left sm:border-border/50 sm:bg-transparent">
                                <p data-testid="cloud-push-detail-stat-value" class="text-base font-bold leading-tight text-blue-600 max-sm:order-2 max-sm:shrink-0">{{ viewingMessage.stats.opened.toLocaleString() }}</p>
                                <p data-testid="cloud-push-detail-stat-label" class="mt-0.5 text-[10px] text-muted-foreground max-sm:order-1 max-sm:mt-0">用户打开</p>
                            </div>
                            <div data-testid="cloud-push-detail-stat-failed" class="rounded-sm border border-red-500/20 bg-red-500/10 px-2 py-1.5 text-center max-sm:flex max-sm:items-center max-sm:justify-between max-sm:gap-2 max-sm:text-left sm:border-border/50 sm:bg-transparent">
                                <p data-testid="cloud-push-detail-stat-value" class="text-base font-bold leading-tight text-red-500 max-sm:order-2 max-sm:shrink-0">{{ viewingMessage.stats.failed }}</p>
                                <p data-testid="cloud-push-detail-stat-label" class="mt-0.5 text-[10px] text-muted-foreground max-sm:order-1 max-sm:mt-0">发送失败</p>
                            </div>
                        </div>
                        <span data-testid="cloud-push-detail-stats-label" class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 max-sm:hidden sm:hidden dark:text-amber-400">
                            投递统计
                        </span>
                    </div>
                    <div class="relative rounded-lg border border-border/60 bg-muted/10 px-4 pb-4 pt-4 text-xs text-muted-foreground space-y-1 max-sm:px-3 max-sm:pb-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-3">
                        <p data-testid="cloud-push-detail-time-grid" class="flex min-w-0 items-center justify-between gap-2">
                            <span>创建时间</span><span class="shrink-0 text-right">{{ formatDateTime(viewingMessage.created_at) }}</span>
                        </p>
                        <p v-if="viewingMessage.scheduled_at" class="flex min-w-0 items-center justify-between gap-2">
                            <span>计划时间</span><span class="shrink-0 text-right">{{ formatDateTime(viewingMessage.scheduled_at) }}</span>
                        </p>
                        <p v-if="viewingMessage.sent_at" class="flex min-w-0 items-center justify-between gap-2">
                            <span>发送时间</span><span class="shrink-0 text-right">{{ formatDateTime(viewingMessage.sent_at) }}</span>
                        </p>
                        <span data-testid="cloud-push-detail-time-label" class="pointer-events-none absolute right-4 top-2 inline-flex items-center rounded-md bg-slate-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-slate-600 max-sm:hidden sm:hidden dark:text-slate-400">
                            时间信息
                        </span>
                    </div>
                </div>
                </div>
            </div>
            <DialogFooter data-testid="cloud-push-detail-footer" class="shrink-0">
                <Button variant="outline" @click="detailDialogOpen = false">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <!-- 帮助弹窗 -->
    <Dialog :open="infoDialog.open" @update:open="v => infoDialog.open = v">
        <DialogContent class="max-w-[620px]">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <HelpCircle class="w-5 h-5 mr-2 text-primary" />
                    {{ infoDialog.title }}
                    <span v-if="infoDialog.paged" class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ infoDialog.currentIndex + 1 }}/{{ infoDialog.content.length }})
                    </span>
                </DialogTitle>
                <DialogDescription class="sr-only">查看消息推送功能说明</DialogDescription>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <p class="min-h-[80px] whitespace-pre-line leading-relaxed">
                        {{ infoDialog.content[infoDialog.currentIndex] }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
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
        </div>
</template>


<style>
input.cloud-push-datetime-input[type="datetime-local"] {
    color-scheme: light dark;
}

input.cloud-push-datetime-input[type="datetime-local"]::-webkit-calendar-picker-indicator {
    cursor: pointer;
    opacity: 0.72;
}

input.cloud-push-datetime-input[type="datetime-local"]::-webkit-calendar-picker-indicator:hover {
    opacity: 1;
}
</style>
