/******************************************************************************
 *  File: frontend/src/views/apps/AppAnnouncement.vue
 *  Description: Vue component 系统维护 for 系统维护, with script setup and template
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
import { ref, onMounted, onUnmounted, computed, type Component } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import api from '@/lib/axios';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import {
    Megaphone, Send, History, Users, Loader2,
    ArrowLeft, Settings2, ShieldCheck,
    ListTodo, AlertCircle, Store
} from 'lucide-vue-next';
import { useToast } from '@/composables/useToast';
import { useSafeTimers, type SafeIntervalHandle } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { getErrorMessage } from '@/utils/errors';
import type { App } from '@/types';
import AnnouncementHelpDialog from './components/AnnouncementHelpDialog.vue';
import AnnouncementHistoryPanel, { type Announcement } from './components/AnnouncementHistoryPanel.vue';
import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.vue';
import AnnouncementPublishPanel from './components/AnnouncementPublishPanel.vue';
import AnnouncementQueuePanel from './components/AnnouncementQueuePanel.vue';
import AnnouncementTemplateDialog from './components/AnnouncementTemplateDialog.vue';
import ShopAnnouncementPanel from './components/ShopAnnouncementPanel.vue';

const route = useRoute();
const router = useRouter();
const toast = useToast();
const { setSafeTimeout, setSafeInterval, clearSafeInterval } = useSafeTimers();
const announcementScrollbarAlignment = useScrollbarContentAlignment();

// State
const loading = ref(true);
const app = ref<App | null>(null);
const announcementTab = ref('publish');
const announcementSending = ref(false);

const announcements = ref<Announcement[]>([]);

const announcementForm = ref({
    title: '',
    content: '',
    category: 'user' as 'system' | 'user',  // 系统公告(启动时)/用户公告(登录后)
    target: 'all' as 'all' | 'online' | 'vip' | 'version',
    target_version: '',
    send_mode: 'now' as 'now' | 'scheduled' | 'trigger',
    scheduled_at: '',
    trigger_type: 'login' as 'login' | 'idle' | 'days',
    trigger_value: 7,
    idle_minutes: 30  // 空闲多少分钟后推送
});

// 动画状态
const sendModeAnimation = ref<string>('');

const switchSendMode = (mode: 'now' | 'scheduled' | 'trigger') => {
    if (announcementForm.value.send_mode === mode) return;
    announcementForm.value.send_mode = mode;
    sendModeAnimation.value = mode;
    setSafeTimeout(() => sendModeAnimation.value = '', 600);
};

// 历史记录搜索和筛选
const historySearch = ref('');
const historyFilter = ref<'all' | 'sent' | 'scheduled'>('all');

const categoryOptions: Array<{ value: 'user' | 'system'; label: string; desc: string; icon: Component }> = [
    { value: 'user', label: '用户公告', desc: '登录后显示', icon: Users },
    { value: 'system', label: '系统公告', desc: '启动时显示', icon: AlertCircle },
];

// 公告模板
const announcementTemplates = [
    {
        name: '系统维护',
        title: '系统维护通知',
        content: '尊敬的用户：\n\n为了提供更好的服务体验，系统将于 {日期} {时间} 进行维护升级，预计维护时长约 {时长}。\n\n维护期间部分功能可能暂时无法使用，请提前做好准备。给您带来的不便，敬请谅解！\n\n感谢您的支持与理解。',
        category: 'system' as const
    },
    {
        name: '版本更新',
        title: '新版本发布通知',
        content: '尊敬的用户：\n\n我们很高兴地通知您，系统已更新至 v{版本号} 版本！\n\n本次更新内容：\n• {新功能1}\n• {新功能2}\n• {优化项}\n\n建议您更新至最新版本以获得更好的使用体验。如有问题请联系客服。',
        category: 'user' as const
    },
    {
        name: '活动通知',
        title: '限时活动通知',
        content: '尊敬的用户：\n\n{活动名称} 限时活动现已开启！\n\n活动时间：{开始时间} 至 {结束时间}\n\n活动内容：\n{活动详情}\n\n机会难得，不要错过！如有疑问请联系客服。',
        category: 'user' as const
    },
    {
        name: '停服公告',
        title: '服务暂停公告',
        content: '尊敬的用户：\n\n由于 {原因}，服务将暂时停止提供。\n\n预计恢复时间：{时间}\n\n我们正在积极处理，请耐心等待。给您带来的不便，深表歉意。\n\n如有紧急问题，请联系客服。',
        category: 'system' as const
    },
    {
        name: '功能下线',
        title: '功能调整通知',
        content: '尊敬的用户：\n\n感谢您一直以来对我们的支持！\n\n为了优化产品体验，我们将于 {日期} 起，正式下线 {功能名称} 功能。\n\n如有替代方案或疑问，请联系客服获取帮助。感谢您的理解与配合！',
        category: 'user' as const
    },
    {
        name: '欢迎公告',
        title: '欢迎使用本软件',
        content: '尊敬的用户：\n\n欢迎使用本软件！\n\n我们致力于为您提供优质的服务体验。如有任何问题或建议，欢迎随时联系客服反馈。\n\n祝您使用愉快！',
        category: 'user' as const
    }
];

// 模板弹窗状态
const templateDialogOpen = ref(false);
const currentTemplate = ref<typeof announcementTemplates[0] | null>(null);
const templateParams = ref<Record<string, string>>({});

// 时长预设选项
const durationOptions = ['10分钟', '30分钟', '1小时', '2小时', '3小时', '半天', '一天'];

const replaceTemplateParam = (content: string, key: string, value: string) =>
    content.split(`{${key}}`).join(value);

// 预览内容（计算属性）
const previewContent = computed(() => {
    if (!currentTemplate.value) return '';
    let content = currentTemplate.value.content;
    Object.entries(templateParams.value).forEach(([key, value]) => {
        content = replaceTemplateParam(content, key, value || `{${key}}`);
    });
    return content;
});

// 打开模板弹窗
const openTemplateDialog = (template: typeof announcementTemplates[0]) => {
    currentTemplate.value = template;
    // 初始化参数
    templateParams.value = {};
    // 根据模板内容提取占位符
    const matches = template.content.match(/\{([^{}]+)\}/g);
    if (matches) {
        matches.forEach(m => {
            const key = m.slice(1, -1);
            templateParams.value[key] = '';
        });
    }
    templateDialogOpen.value = true;
};

// 应用模板（带参数）
const applyTemplateWithParams = () => {
    if (!currentTemplate.value) return;
    
    let content = currentTemplate.value.content;
    // 替换占位符
    Object.entries(templateParams.value).forEach(([key, value]) => {
        content = replaceTemplateParam(content, key, value || key);
    });
    
    announcementForm.value.title = currentTemplate.value.title;
    announcementForm.value.content = content;
    announcementForm.value.category = currentTemplate.value.category;
    
    templateDialogOpen.value = false;
    toast.success('模板已应用');
};

const targetOptions: Array<{ value: 'all' | 'online' | 'vip' | 'version'; label: string }> = [
    { value: 'all', label: '全部用户' },
    { value: 'online', label: '当前在线' },
    { value: 'vip', label: 'VIP用户' },
    { value: 'version', label: '指定版本' },
];

const triggerOptions: Array<{ value: 'login' | 'idle' | 'days'; label: string; desc: string }> = [
    { value: 'login', label: '用户登录时', desc: '用户每次登录触发' },
    { value: 'idle', label: '空闲时推送', desc: '用户无操作一段时间后' },
    { value: 'days', label: '连续使用天数', desc: '如连续使用7天推送关怀' },
];

// 任务队列
interface ScheduledTask {
    id: string;
    title: string;
    content: string;
    category?: 'system' | 'user';
    target: string;
    scheduled_at: string;
    status: 'pending' | 'sending' | 'completed' | 'failed' | 'paused';
    progress: number; // 0-100
    created_at: string;
}

const scheduledTasks = ref<ScheduledTask[]>([]);
const loadingAnnouncements = ref(false);
const loadingTasks = ref(false);
const announcementsLoadError = ref('');
const tasksLoadError = ref('');

// 加载公告历史
const loadAnnouncements = async () => {
    if (!app.value) return;
    const hadCachedItems = announcements.value.length > 0;
    loadingAnnouncements.value = true;
    announcementsLoadError.value = '';
    try {
        const res = await api.get(`/apps/${app.value.app_id}/announcements`);
        announcements.value = res.data.items || [];
        return true;
    } catch (err) {
        console.error('加载公告失败', err);
        announcementsLoadError.value = '公告历史加载失败，请稍后重试';
        if (hadCachedItems) {
            toast.error(announcementsLoadError.value);
        }
        return false;
    } finally {
        loadingAnnouncements.value = false;
    }
};

// 加载定时任务
const loadScheduledTasks = async () => {
    if (!app.value) return;
    const hadCachedItems = scheduledTasks.value.length > 0;
    loadingTasks.value = true;
    tasksLoadError.value = '';
    try {
        const res = await api.get(`/apps/${app.value.app_id}/announcements/tasks`);
        scheduledTasks.value = res.data.items || [];
        return true;
    } catch (err) {
        console.error('加载任务队列失败', err);
        tasksLoadError.value = '任务队列加载失败，请稍后重试';
        if (hadCachedItems) {
            toast.error(tasksLoadError.value);
        }
        return false;
    } finally {
        loadingTasks.value = false;
    }
};

const now = ref(new Date());
let timerInterval: SafeIntervalHandle | null = null;

// 计算倒计时
const getCountdown = (scheduledAt: string) => {
    const target = new Date(scheduledAt).getTime();
    const current = now.value.getTime();
    const diff = target - current;

    if (diff <= 0) return { expired: true, text: '已到期', days: 0, hours: 0, minutes: 0, seconds: 0 };

    const days = Math.floor(diff / (1000 * 60 * 60 * 24));
    const hours = Math.floor((diff % (1000 * 60 * 60 * 24)) / (1000 * 60 * 60));
    const minutes = Math.floor((diff % (1000 * 60 * 60)) / (1000 * 60));
    const seconds = Math.floor((diff % (1000 * 60)) / 1000);

    let text = '';
    if (days > 0) text = `${days}天 ${hours}时 ${minutes}分`;
    else if (hours > 0) text = `${hours}时 ${minutes}分 ${seconds}秒`;
    else text = `${minutes}分 ${seconds}秒`;

    return { expired: false, text, days, hours, minutes, seconds };
};

// 任务操作
const pauseTask = async (task: ScheduledTask) => {
    try {
        const action = task.status === 'pending' ? 'pause' : 'resume';
        await api.post(`/announcements/tasks/${task.id}/${action}`);
        if (task.status === 'pending') {
            task.status = 'paused';
            toast.paused('任务已暂停');
        } else if (task.status === 'paused') {
            task.status = 'pending';
            toast.enabled('任务已恢复');
        }
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败'));
    }
};

const cancelTask = async (task: ScheduledTask) => {
    try {
        await api.delete(`/announcements/tasks/${task.id}`);
        const index = scheduledTasks.value.findIndex(t => t.id === task.id);
        if (index > -1) {
            scheduledTasks.value.splice(index, 1);
            toast.disabled('任务已取消');
        }
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '取消失败'));
    }
};

const retryTask = async (task: ScheduledTask) => {
    try {
        await api.post(`/announcements/tasks/${task.id}/retry`);
        task.status = 'pending';
        task.progress = 0;
        toast.processing('任务已重新加入队列');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '重试失败'));
    }
};

const sendNow = async (task: ScheduledTask) => {
    try {
        await api.post(`/announcements/tasks/${task.id}/send`);
        await Promise.all([loadScheduledTasks(), loadAnnouncements()]);
        toast.success(`"${task.title}" 发送完成`);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '发送失败'));
    }
};

// 统计数据
const taskStats = computed(() => ({
    total: scheduledTasks.value.length,
    pending: scheduledTasks.value.filter(t => t.status === 'pending').length,
    sending: scheduledTasks.value.filter(t => t.status === 'sending').length,
    completed: scheduledTasks.value.filter(t => t.status === 'completed').length,
    failed: scheduledTasks.value.filter(t => t.status === 'failed').length,
}));

// 任务队列按倒计时排序（紧急的在前）
const sortedTasks = computed(() => {
    return [...scheduledTasks.value].sort((a, b) => {
        // 发送中的排最前
        if (a.status === 'sending' && b.status !== 'sending') return -1;
        if (b.status === 'sending' && a.status !== 'sending') return 1;
        // 等待中的按时间排序
        if (a.status === 'pending' && b.status === 'pending') {
            return new Date(a.scheduled_at).getTime() - new Date(b.scheduled_at).getTime();
        }
        // 暂停的在等待后面
        if (a.status === 'paused' && b.status === 'pending') return 1;
        if (b.status === 'paused' && a.status === 'pending') return -1;
        // 完成和失败的在最后
        const statusOrder = { sending: 0, pending: 1, paused: 2, failed: 3, completed: 4 };
        return statusOrder[a.status] - statusOrder[b.status];
    });
});

// 筛选后的公告历史
const filteredAnnouncements = computed(() => {
    let result = announcements.value;
    // 状态筛选
    if (historyFilter.value !== 'all') {
        result = result.filter(a => a.status === historyFilter.value);
    }
    // 搜索
    if (historySearch.value.trim()) {
        const keyword = historySearch.value.toLowerCase();
        result = result.filter(a =>
            a.title.toLowerCase().includes(keyword) ||
            a.content.toLowerCase().includes(keyword)
        );
    }
    return result;
});

// 删除公告
const deleteDialogOpen = ref(false);
const deletingAnnouncement = ref<Announcement | null>(null);
const deletingAnnouncementId = ref('');

const requestDeleteAnnouncement = (ann: Announcement) => {
    deletingAnnouncement.value = ann;
    deleteDialogOpen.value = true;
};

const doDeleteAnnouncement = async () => {
    const ann = deletingAnnouncement.value;
    if (!ann || deletingAnnouncementId.value) return;
    deletingAnnouncementId.value = ann.id;
    try {
        await api.delete(`/announcements/${ann.id}`);
        const index = announcements.value.findIndex(a => a.id === ann.id);
        if (index > -1) {
            announcements.value.splice(index, 1);
            toast.deleted('公告已删除');
        }
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败'));
    } finally {
        deletingAnnouncementId.value = '';
        deleteDialogOpen.value = false;
        deletingAnnouncement.value = null;
    }
};

// 帮助信息
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});

const helpInfo = {
    content: {
        title: '公告内容说明',
        content: [
            '【公告分类】选择公告的显示时机。',
            '• 系统公告：启动时显示，适合系统维护、紧急通知等重要信息。',
            '• 用户公告：登录后显示，适合活动通知、功能更新等用户信息。'
        ]
    },
    settings: {
        title: '发送设置说明',
        content: [
            '【发送对象】选择公告的目标用户群体。\n• 全部用户：所有注册用户\n• 当前在线：仅推送给当前在线用户\n• VIP用户：仅付费会员可见\n• 指定版本：针对特定版本用户',
            '【立即发送】公告将在确认后立即推送给目标用户。',
            '【定时发送】设置具体时间，系统将在指定时间自动发送公告。适合预告类信息。',
            '【触发发送】基于用户行为自动触发，如登录时推送、空闲时推送、连续使用天数达标时推送关怀信息。'
        ]
    },
    queue: {
        title: '任务队列说明',
        content: [
            '【任务状态】\n• 等待中：任务在队列中等待执行\n• 发送中：正在推送给目标用户\n• 已完成：任务执行成功\n• 失败：发送过程出错，可重试\n• 已暂停：手动暂停的任务',
            '【倒计时】显示距离预定发送时间的剩余时间。到期后系统将自动开始发送流程。',
            '【进度条】发送中的任务会实时显示推送进度，根据目标用户数量和网络状态动态更新。',
            '【操作说明】\n• 立即发送：跳过等待，立即执行\n• 暂停/恢复：控制任务执行\n• 重试：失败任务重新加入队列\n• 取消：从队列中移除任务'
        ]
    }
};

const showHelp = (type: 'content' | 'settings' | 'queue') => {
    const info = helpInfo[type];
    infoDialog.value = {
        open: true,
        title: info.title,
        content: info.content,
        paged: true,
        currentIndex: 0
    };
};

const fetchAppInfo = async () => {
    const id = route.query.id;
    if (!id) {
        router.push('/dashboard/overview');
        return;
    }
    loading.value = true;
    try {
        const res = await api.get(`/apps/${id}`);
        app.value = res.data;
        // 加载公告和任务数据
        await Promise.all([loadAnnouncements(), loadScheduledTasks()]);
    } catch (error) {
        console.error(error);
        toast.error('获取应用信息失败');
    } finally {
        loading.value = false;
    }
};

const refreshAnnouncements = async () => {
    const ok = await loadAnnouncements();
    if (ok) {
        toast.success('公告历史已刷新');
    }
};

const refreshTasks = async () => {
    const ok = await loadScheduledTasks();
    if (ok) {
        toast.success('任务队列已刷新');
    }
};

const resetAnnouncementForm = () => {
    announcementForm.value = {
        title: '',
        content: '',
        category: 'user',
        target: 'all',
        target_version: '',
        send_mode: 'now',
        scheduled_at: '',
        trigger_type: 'login',
        trigger_value: 7,
        idle_minutes: 30
    };
};

const handleSendAnnouncement = async () => {
    if (!app.value) {
        toast.warning('请先选择应用');
        return;
    }
    if (!announcementForm.value.title || !announcementForm.value.content) {
        toast.warning('请填写公告标题和内容');
        return;
    }
    // 定时发送需要选择时间
    if (announcementForm.value.send_mode === 'scheduled' && !announcementForm.value.scheduled_at) {
        toast.warning('请选择定时发送时间');
        return;
    }
    announcementSending.value = true;

    try {
        if (announcementForm.value.send_mode === 'scheduled') {
            await api.post('/announcements/tasks', {
                app_id: app.value.app_id,
                title: announcementForm.value.title,
                content: announcementForm.value.content,
                category: announcementForm.value.category,
                target: announcementForm.value.target,
                target_version: announcementForm.value.target_version || '',
                scheduled_at: announcementForm.value.scheduled_at,
            });
            await loadScheduledTasks();
            toast.success('已添加到任务队列');
            announcementTab.value = 'queue';
        } else {
            await api.post('announcements', {
                app_id: app.value.app_id,
                title: announcementForm.value.title,
                content: announcementForm.value.content,
                category: announcementForm.value.category,
                target_users: announcementForm.value.target,
                target_version: announcementForm.value.target_version || '',
                priority: 1,
                status: 'published',
                pinned: false,
                expires_at: '',
                trigger_type: announcementForm.value.send_mode === 'trigger' ? announcementForm.value.trigger_type : '',
                trigger_value: announcementForm.value.trigger_value || 0,
                idle_minutes: announcementForm.value.idle_minutes || 0,
            });
            // 立即发送或触发发送 -> 刷新历史
            await loadAnnouncements();
            if (announcementForm.value.send_mode === 'now') {
                toast.success('公告已发送');
            } else {
                toast.success('触发规则已创建');
            }
            announcementTab.value = 'history';
        }
        resetAnnouncementForm();
    } catch (err: unknown) {
        console.error('创建公告失败:', err);
        toast.error(getErrorMessage(err, '发送失败'));
    } finally {
        announcementSending.value = false;
    }
};

onMounted(() => {
    fetchAppInfo();
    // 启动倒计时更新
    timerInterval = setSafeInterval(() => {
        now.value = new Date();
    }, 1000);
});

onUnmounted(() => {
    if (timerInterval) {
        clearSafeInterval(timerInterval);
        timerInterval = null;
    }
});
</script>

<template>
    <div class="flex-1 flex flex-col h-full bg-transparent relative overflow-hidden">
        <div v-if="loading" class="flex justify-center py-20 flex-1">
            <Loader2 class="h-8 w-8 animate-spin text-muted-foreground" />
        </div>

        <div v-else-if="app" :ref="announcementScrollbarAlignment.setScrollContainer" data-testid="announcement-page" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
            <div :ref="announcementScrollbarAlignment.setContentContainer" data-testid="announcement-content" class="space-y-3 md:space-y-4">
            <Tabs v-model="announcementTab" class="w-full">
                <div data-testid="announcement-heading-group" class="sm:inline-grid sm:grid-cols-1">
                    <!-- 终端标识 -->
                    <div data-testid="announcement-identity" class="flex flex-row items-center gap-2 opacity-70 mb-2 sm:w-full">
                        <div data-testid="announcement-title-row" class="flex flex-1 min-w-0 items-center gap-2">
                            <Megaphone class="w-4 h-4 shrink-0 text-primary" />
                            <h2 data-testid="announcement-title" class="min-w-0 truncate text-xs font-bold tracking-widest uppercase">公告管理: {{ app.name }}</h2>
                        </div>
                        <Badge data-testid="announcement-app-id" variant="secondary" class="max-w-[8rem] shrink-0 truncate font-mono text-[10px] h-4">{{ app.app_id }}</Badge>
                    </div>

                    <div data-testid="announcement-tabs-scroll" class="mb-4 overflow-x-auto overflow-y-hidden pb-1 sm:overflow-visible">
                    <TabsList data-testid="announcement-tabs-list" class="grid h-10 w-full grid-cols-4 border sm:inline-flex sm:w-auto sm:min-w-max">
                        <TabsTrigger value="publish" class="justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all">
                            <Send class="w-4 h-4 mr-1 sm:mr-2" /> 发布公告
                        </TabsTrigger>
                        <TabsTrigger value="queue" class="justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all">
                            <ListTodo class="w-4 h-4 mr-1 sm:mr-2" /> 任务队列
                            <Badge v-if="taskStats.pending + taskStats.sending > 0" variant="secondary" class="ml-1 sm:ml-2 h-5 px-1.5 text-[10px]">
                                {{ taskStats.pending + taskStats.sending }}
                            </Badge>
                        </TabsTrigger>
                        <TabsTrigger value="history" class="justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all">
                            <History class="w-4 h-4 mr-1 sm:mr-2" /> 公告历史
                        </TabsTrigger>
                        <TabsTrigger value="shop" data-testid="announcement-shop-tab" class="justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all">
                            <Store class="w-4 h-4 mr-1 sm:mr-2" /> 商城公告
                        </TabsTrigger>
                    </TabsList>
                    </div>
                </div>

                <!-- 发布公告 Tab -->
                <TabsContent value="publish" class="mt-0">
                    <AnnouncementPublishPanel
                        :form="announcementForm"
                        :category-options="categoryOptions"
                        :templates="announcementTemplates"
                        :target-options="targetOptions"
                        :trigger-options="triggerOptions"
                        :send-mode-animation="sendModeAnimation"
                        :sending="announcementSending"
                        @update:form="announcementForm = $event"
                        @open-template="openTemplateDialog"
                        @show-help="showHelp"
                        @switch-send-mode="switchSendMode"
                        @submit="handleSendAnnouncement"
                    />
                </TabsContent>

                <!-- 任务队列 Tab -->
                <TabsContent value="queue" class="mt-0">
                    <AnnouncementQueuePanel
                        :tasks="sortedTasks"
                        :loading="loadingTasks"
                        :error="tasksLoadError"
                        :stats="taskStats"
                        :get-countdown="getCountdown"
                        @refresh="refreshTasks"
                        @retry-load="loadScheduledTasks"
                        @show-help="showHelp('queue')"
                        @send-now="sendNow"
                        @pause-task="pauseTask"
                        @retry-task="retryTask"
                        @cancel-task="cancelTask"
                    />
                </TabsContent>

                <!-- 公告历史 Tab -->
                <TabsContent value="history" class="mt-0">
                    <AnnouncementHistoryPanel
                        :announcements="announcements"
                        :filtered-announcements="filteredAnnouncements"
                        :loading="loadingAnnouncements"
                        :error="announcementsLoadError"
                        :search="historySearch"
                        :filter="historyFilter"
                        @update:search="historySearch = $event"
                        @update:filter="historyFilter = $event"
                        @refresh="refreshAnnouncements"
                        @retry-load="loadAnnouncements"
                        @delete-request="requestDeleteAnnouncement"
                    />
                </TabsContent>

                <!-- 商城公告 Tab -->
                <TabsContent value="shop" class="mt-0">
                    <ShopAnnouncementPanel v-if="app" :app-id="app.app_id" />
                </TabsContent>
            </Tabs>
            </div>
        </div>

        <!-- 底栏 -->
        <div class="app-shell-panel h-14 border-t border-border bg-card backdrop-blur flex items-center justify-between px-6 shadow-[0_-4px_12px_rgba(0,0,0,0.02)] flex-shrink-0 relative">
            <Button variant="ghost" size="sm" @click="router.push('/dashboard/overview')" class="h-9 text-xs font-bold text-muted-foreground hover:text-primary px-3">
                <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回概况
            </Button>
            <div data-testid="announcement-footer-status" class="absolute left-1/2 -translate-x-1/2 hidden items-center text-[10px] text-muted-foreground uppercase tracking-widest font-black sm:flex">
                <ShieldCheck class="w-4 h-4 mr-2 text-green-600 animate-pulse" /> Security Sync Active
            </div>
            <Button variant="ghost" size="sm" @click="router.push('/apps/info?id=' + app?.app_id)" class="app-control-panel h-9 text-xs font-bold text-muted-foreground hover:text-primary px-3">
                <Settings2 class="w-3.5 h-3.5 mr-1.5" />进入配置
            </Button>
        </div>
    </div>

    <AnnouncementHelpDialog
        :open="infoDialog.open"
        :title="infoDialog.title"
        :content="infoDialog.content"
        :paged="infoDialog.paged"
        :current-index="infoDialog.currentIndex"
        @update:open="infoDialog.open = $event"
        @update:current-index="infoDialog.currentIndex = $event"
    />

    <AnnouncementTemplateDialog
        :open="templateDialogOpen"
        :template="currentTemplate"
        :params="templateParams"
        :preview-content="previewContent"
        :duration-options="durationOptions"
        @update:open="templateDialogOpen = $event"
        @update:params="templateParams = $event"
        @apply="applyTemplateWithParams"
    />

    <!-- 删除确认弹窗 -->
    <ConfirmDeleteDialog
        :open="deleteDialogOpen"
        :object-name="deletingAnnouncement?.title ?? ''"
        object-label="公告"
        :is-processing="deletingAnnouncementId !== ''"
        @update:open="v => deleteDialogOpen = v"
        @confirm="doDeleteAnnouncement"
    />
</template>

<style scoped>
/* 边框扫描动画 */
.border-sweep-green {
    position: relative;
    overflow: hidden;
    z-index: 1;
}

.border-sweep-green::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
    pointer-events: none;
    box-shadow: inset 0 0 0 2px #22c55e;
    animation: flash-green 0.6s ease-out;
}

@keyframes flash-green {
    0% { box-shadow: inset 0 0 0 0px transparent, 0 0 0px transparent; opacity: 0; }
    20% { box-shadow: inset 0 0 0 2px #22c55e, 0 0 15px #22c55e; opacity: 1; }
    100% { box-shadow: inset 0 0 0 2px #22c55e, 0 0 0px transparent; opacity: 0; }
}
</style>

<style>
/* 日期和时间选择器自动适配主题 */
input[type="date"],
input[type="time"] {
    color-scheme: light dark;
}

input[type="date"]::-webkit-calendar-picker-indicator,
input[type="time"]::-webkit-calendar-picker-indicator {
    cursor: pointer;
    opacity: 0.7;
}

input[type="date"]::-webkit-calendar-picker-indicator:hover,
input[type="time"]::-webkit-calendar-picker-indicator:hover {
    opacity: 1;
}
</style>

