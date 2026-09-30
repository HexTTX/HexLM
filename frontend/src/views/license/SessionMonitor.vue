<script setup lang="ts">
// SessionMonitor: the terminal sessions on the owner's current line, one row per session, with a
// version filter and a way to disconnect one device.
import { computed, onMounted, ref, watch } from 'vue';
import { useDebounceFn, useMediaQuery } from '@vueuse/core';
import { useRouter } from 'vue-router';
import { AlertTriangle, ChevronLeft, ChevronRight, MonitorSmartphone, SearchX } from 'lucide-vue-next';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { endUserDisplayName } from '@/types/endUser';
import { sessionDeviceLabel, type AdminSession, type AdminSessionPage } from '@/types/session';
import type { AppVersion } from '@/types/version';
import { getErrorMessage } from '@/utils/errors';
import SessionDisconnectDialog from './components/SessionDisconnectDialog.vue';
import SessionMonitorToolbar from './components/SessionMonitorToolbar.vue';
import SessionRowItem from './components/SessionRowItem.vue';
import UserHelpDialog from './components/UserHelpDialog.vue';

const PAGE_SIZE = 20;
// The list refreshes itself this often, quietly, as the page always has.
const AUTO_REFRESH_MS = 60_000;

const HELP_PAGES = [
    '【会话监控】\n• 一行是一台设备上的一个会话；同一个人在几台设备上登录就有几行\n• 在两个心跳间隔内有心跳算"在线"；心跳停了标"失联"，到会话有效期满就从列表消失（默认心跳 2 分钟一次、有效期 6 分钟）\n• 点一行打开这个人的用户档案',
    '【断开这台设备】\n• 结束这台设备的会话，同时收回它的设备链：对方要重新输入口令才能登录，设备名额当场空出\n• 这个人的其他设备不受影响；要把人整个停掉，去用户档案冻结',
    '【按版本看】\n• 吊销旧版本之前，先按版本筛一下还有多少人在用它\n• 吊销后这个版本的在线会话当场结束，新登录被拒',
];

const router = useRouter();
const toast = useToast();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();
const wideScreen = useMediaQuery('(min-width: 1024px)');
const { setSafeInterval } = useSafeTimers();

const sessions = ref<AdminSession[]>([]);
const total = ref(0);
const onlineUsers = ref(0);
const page = ref(1);
const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const versions = ref<AppVersion[]>([]);

const keyword = ref('');
const versionId = ref('');
const helpIndex = ref<number | null>(null);
const disconnectTarget = ref<AdminSession | null>(null);

const layout = computed(() => wideScreen.value ? 'table' : 'card');
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
const filtered = computed(() => versionId.value !== '' || keyword.value.trim() !== '');

async function loadSessions(refresh = false) {
    const request = latestAppRequest.start();
    if (!request.appId) {
        sessions.value = [];
        total.value = 0;
        onlineUsers.value = 0;
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (refresh && sessions.value.length > 0) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        sessions.value = [];
        total.value = 0;
    }
    loadError.value = '';
    try {
        const params: Record<string, string | number> = { app_id: request.appId, page: page.value, page_size: PAGE_SIZE };
        if (versionId.value) params.version_id = versionId.value;
        if (keyword.value.trim()) params.keyword = keyword.value.trim();
        const response = await api.get<AdminSessionPage>('sessions', { params });
        if (!request.isCurrent()) return false;
        sessions.value = response.data.items || [];
        total.value = response.data.total || 0;
        onlineUsers.value = response.data.online_users || 0;
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        // The error card or the stale-data banner already says what went wrong; no extra toast.
        loadError.value = getErrorMessage(err, '加载会话失败，请稍后重试');
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

// The version filter offers the line's versions; without them it still offers every version.
async function loadVersions() {
    const appId = appStore.currentAppId;
    if (!appId) {
        versions.value = [];
        return;
    }
    try {
        const response = await api.get<{ items: AppVersion[] }>(`/apps/${encodeURIComponent(appId)}/versions`);
        if (appStore.currentAppId === appId) versions.value = response.data.items ?? [];
    } catch {
        if (appStore.currentAppId === appId) versions.value = [];
    }
}

function clearFilters() {
    versionId.value = '';
    keyword.value = '';
}

async function refreshSessions() {
    if (await loadSessions(true)) toast.success('会话已刷新');
}

const reloadFromFirstPage = useDebounceFn(() => {
    page.value = 1;
    void loadSessions();
}, 300);

watch(() => appStore.currentAppId, () => {
    page.value = 1;
    versionId.value = '';
    void loadVersions();
    void loadSessions();
});
watch(keyword, () => {
    void reloadFromFirstPage();
});
watch(versionId, () => {
    page.value = 1;
    void loadSessions();
});

onMounted(() => {
    void loadVersions();
    void loadSessions();
    setSafeInterval(() => {
        void loadSessions(true);
    }, AUTO_REFRESH_MS);
});

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void loadSessions();
}

// A row leads to the identity's profile, on the tab that lists its bound devices.
function openUser(session: AdminSession) {
    void router.push({ path: '/license/users', query: { user: session.user.id, tab: 'devices' } });
}

const disconnectDescription = computed(() => {
    const target = disconnectTarget.value;
    return target ? `${sessionDeviceLabel(target)} · ${endUserDisplayName(target.user)}` : '';
});
</script>

<template>
    <div data-testid="session-monitor-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <SessionMonitorToolbar
            v-model:keyword="keyword"
            v-model:version-id="versionId"
            :versions="versions"
            :current-app-id="appStore.currentAppId"
            :total="total"
            :online-users="onlineUsers"
            :is-refreshing="isRefreshing"
            @refresh="refreshSessions"
            @help="helpIndex = 0"
        />

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="session-monitor-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="session-monitor-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loading" />
                <ListEmptyState v-else-if="!appStore.currentAppId" data-testid="session-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <ListErrorState v-else-if="loadError && sessions.length === 0" title="会话暂时不可用" :message="loadError" @retry="loadSessions()" />
                <div v-else class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的会话" :message="loadError" @retry="refreshSessions" />
                    <ListEmptyState v-if="sessions.length === 0 && filtered" data-testid="session-empty-filtered" :icon="SearchX" message="没有匹配的会话" compact>
                        <Button data-testid="session-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <ListEmptyState v-else-if="sessions.length === 0" data-testid="session-empty" :icon="MonitorSmartphone" message="当前没有在线会话" compact />
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <div
                                v-if="layout === 'table'"
                                data-testid="session-list-head"
                                class="grid grid-cols-[minmax(0,1.1fr)_minmax(0,1.3fr)_minmax(0,1.2fr)_92px_84px_60px_72px] items-center gap-x-3 border-b px-4 py-2 text-[10px] font-bold uppercase tracking-wider text-muted-foreground"
                            >
                                <span>用户</span>
                                <span>设备 · 版本</span>
                                <span>IP 与归属地</span>
                                <span>登录</span>
                                <span>最近心跳</span>
                                <span>状态</span>
                                <span class="text-right">操作</span>
                            </div>
                            <div data-testid="session-list" :data-layout="layout" class="divide-y">
                                <SessionRowItem
                                    v-for="session in sessions"
                                    :key="session.id"
                                    :session="session"
                                    :layout="layout"
                                    @open="openUser"
                                    @disconnect="disconnectTarget = $event"
                                />
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="text-muted-foreground">共 {{ total }} 个会话</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="session-pagination-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span>{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="session-pagination-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <SessionDisconnectDialog
        v-if="disconnectTarget"
        :session-id="disconnectTarget.id"
        :description="disconnectDescription"
        @close="disconnectTarget = null"
        @disconnected="loadSessions(true)"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="会话监控说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
