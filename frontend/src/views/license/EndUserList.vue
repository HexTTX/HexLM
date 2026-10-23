<script setup lang="ts">
// EndUserList: the user profile list over the identity tables, for the owner's console and, scoped to
// the customers an agent brought in, for the agent portal.
import { computed, onMounted, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { AlertTriangle, ChevronLeft, ChevronRight, SearchX, UserPlus, Users } from 'lucide-vue-next';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useQueryDialog } from '@/composables/useQueryDialog';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import { takeAdminRoutePrefetch } from '@/lib/adminRoutePrefetch';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import {
    endUserDisplayName,
    type EndUserListItem,
    type EndUserMode,
    type EndUserSearchField,
    type EndUserStatusFilter,
} from '@/types/endUser';
import { getErrorMessage } from '@/utils/errors';
import EndUserActions, { type EndUserAction } from './components/EndUserActions.vue';
import EndUserCreateDialog, { type EndUserCreatePayload } from './components/EndUserCreateDialog.vue';
import EndUserDetailDialog from './components/EndUserDetailDialog.vue';
import EndUserDogEnrollDialog from './components/EndUserDogEnrollDialog.vue';
import EndUserListToolbar from './components/EndUserListToolbar.vue';
import EndUserRowItem from './components/EndUserRowItem.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import { END_USER_LIST_COLUMNS, END_USER_LIST_HEADINGS } from './components/endUserListGrid';
import UserHelpDialog from './components/UserHelpDialog.vue';
import { useEndUserPortal } from './components/endUserPortal';

const PAGE_SIZE = 20;

const HELP_PAGES = [
    '【用户档案】\n• 这里列出当前软件线上的全部终端用户：账号、卡密、硬件狗、第三方四种登录方式\n• 卡密用户第一次登录时自动建出来；硬件狗要先在这里登记，账号也在这里新建\n• 邮箱与手机在后台只显示打码值，库里存的是密文与摘要，所以只能按完整值查找',
    '【人工冻结与暂停计时】\n• 人工冻结：会长手动停用一个人，他的所有请求都会被拒绝，在线会话立即下线，直到解冻\n• 暂停计时：用户自己用了冻结卡，这段时间时长不走、到期时间顺延，计时的功能暂时不可用',
    '【送时长与送币】\n• 用户档案不再直接改余额\n• 要给用户送时长或币，到卡密管理发一张试用卡，让用户在客户端兑换；试用卡计入这条线的试用卡上限',
];

const toast = useToast();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();
const portal = useEndUserPortal();

const users = ref<EndUserListItem[]>([]);
const total = ref(0);
const page = ref(1);
const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');

const statusFilter = ref<EndUserStatusFilter>('all');
const modeFilter = ref<EndUserMode | 'all'>('all');
const searchField = ref<EndUserSearchField>('user_name');
const keyword = ref('');

const createOpen = ref(false);
const dogEnrollOpen = ref(false);
const isCreating = ref(false);
const created = ref<{ name: string; password: string } | null>(null);
const helpIndex = ref<number | null>(null);
const actions = ref<InstanceType<typeof EndUserActions> | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
// Unknown when the line list carries no login modes; the dialog then says nothing about it. The
// lines are read directly: the store's currentApp resets the selection when the list is empty.
const lineServesDogs = computed(() => {
    const modes = appStore.apps.find(app => app.app_id === appStore.currentAppId)?.login_mode;
    return modes === undefined ? undefined : modes.split(',').map(mode => mode.trim()).includes('hardkey');
});
const filtered = computed(() => statusFilter.value !== 'all' || modeFilter.value !== 'all' || keyword.value.trim() !== '');

// Only the owner's console prefetches the first page; the agent portal reads its own API.
const initialPrefetchAppId = portal.value.agent ? null : appStore.currentAppId;
const initialPrefetchedList = initialPrefetchAppId ? takeAdminRoutePrefetch('/license/users', initialPrefetchAppId)?.list : undefined;

async function loadUsers(refresh = false) {
    const request = latestAppRequest.start();
    if (!request.appId) {
        users.value = [];
        total.value = 0;
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (refresh && users.value.length > 0) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        users.value = [];
        total.value = 0;
    }
    loadError.value = '';
    try {
        const params: Record<string, string | number> = { app_id: request.appId, page: page.value, page_size: PAGE_SIZE };
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (modeFilter.value !== 'all') params.mode = modeFilter.value;
        if (keyword.value.trim()) {
            params.field = searchField.value;
            params.keyword = keyword.value.trim();
        }
        const response = await api.get(portal.value.apiBase, { params });
        if (!request.isCurrent()) return false;
        users.value = response.data.items || [];
        total.value = response.data.total || 0;
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        // The error card or the stale-data banner already says what went wrong; no extra toast.
        loadError.value = getErrorMessage(err, '加载用户档案失败，请稍后重试');
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

async function refreshUsers() {
    if (await loadUsers(true)) toast.success('用户档案已刷新');
}

const reloadFromFirstPage = useDebounceFn(() => {
    page.value = 1;
    void loadUsers();
}, 300);

watch(() => appStore.currentAppId, () => {
    page.value = 1;
    void loadUsers();
});
watch([statusFilter, modeFilter, searchField, keyword], () => {
    void reloadFromFirstPage();
});

function applyInitialPrefetch() {
    if (!initialPrefetchedList || appStore.currentAppId !== initialPrefetchAppId) return false;
    users.value = initialPrefetchedList.items as EndUserListItem[];
    total.value = initialPrefetchedList.total;
    return true;
}

onMounted(() => {
    if (!applyInitialPrefetch()) void loadUsers();
});

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void loadUsers();
}

function clearFilters() {
    statusFilter.value = 'all';
    modeFilter.value = 'all';
    keyword.value = '';
}

// The open identity and its tab live in the URL next to the list's own query.
const detail = useQueryDialog(['user', 'tab']);
const detailUserId = detail.openId;
const detailTab = computed(() => detail.param('tab'));

function openDetail(user: EndUserListItem) {
    detail.open(user.id, { tab: 'profile' });
}

function switchDetailTab(tab: string) {
    detail.update({ tab });
}

function onDetailErased() {
    detail.close();
    void loadUsers(true);
}

function runAction(action: EndUserAction, user: EndUserListItem) {
    void actions.value?.run(action, user);
}

async function createAccount(payload: EndUserCreatePayload) {
    if (!appStore.currentAppId || isCreating.value) return;
    isCreating.value = true;
    try {
        const response = await api.post('/license/users', { app_id: appStore.currentAppId, ...payload });
        created.value = { name: endUserDisplayName(response.data), password: payload.password };
        createOpen.value = false;
        void loadUsers(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '创建账号失败'));
    } finally {
        isCreating.value = false;
    }
}
</script>

<template>
    <div data-testid="end-user-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <EndUserListToolbar
            v-model:status-filter="statusFilter"
            v-model:mode-filter="modeFilter"
            v-model:search-field="searchField"
            v-model:keyword="keyword"
            :current-app-id="appStore.currentAppId"
            :total="total"
            :is-refreshing="isRefreshing"
            :can-create="portal.create"
            @create="createOpen = true"
            @enroll-dogs="dogEnrollOpen = true"
            @refresh="refreshUsers"
            @help="helpIndex = 0"
        />

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="end-user-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="end-user-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loading" />
                <ListEmptyState v-else-if="!appStore.currentAppId && portal.agent" data-testid="end-user-empty-lines" :icon="AlertTriangle" message="还没有授权的软件线，请联系会长" compact />
                <ListEmptyState v-else-if="!appStore.currentAppId" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <ListErrorState v-else-if="loadError && users.length === 0" title="用户档案暂时不可用" :message="loadError" @retry="loadUsers()" />
                <div v-else class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的用户档案" :message="loadError" @retry="refreshUsers" />
                    <ListEmptyState v-if="users.length === 0 && filtered" data-testid="end-user-empty-filtered" :icon="SearchX" message="没有匹配的用户" compact>
                        <Button data-testid="end-user-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <ListEmptyState
                        v-else-if="users.length === 0 && portal.agent"
                        data-testid="end-user-empty"
                        :icon="Users"
                        message="还没有你带来的用户"
                        description="你发出的卡被兑换后，兑换的人会出现在这里"
                        compact
                    />
                    <ListEmptyState v-else-if="users.length === 0" data-testid="end-user-empty" :icon="Users" message="还没有用户" compact>
                        <Button data-testid="end-user-empty-create" variant="outline" size="sm" @click="createOpen = true">
                            <UserPlus class="w-3.5 h-3.5 mr-1.5" /> 新建账号
                        </Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <!-- Column titles on wide screens, on the rows' own grid; phones show one card per user. -->
                            <ListColumnHeader data-test-id="end-user-list-header" :columns="END_USER_LIST_COLUMNS" :headings="END_USER_LIST_HEADINGS" />
                            <div data-testid="end-user-list" class="divide-y">
                                <EndUserRowItem v-for="user in users" :key="user.id" :user="user" :portal="portal" @open="openDetail" @action="runAction" />
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="text-muted-foreground">共 {{ total }} 人</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="end-user-pagination-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span>{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="end-user-pagination-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <EndUserActions ref="actions" :api-base="portal.apiBase" :portal="portal" @changed="loadUsers(true)" @erased="loadUsers(true)" />

    <EndUserDetailDialog
        :user-id="detailUserId"
        :tab="detailTab"
        :portal="portal"
        @update:tab="switchDetailTab"
        @close="detail.close"
        @changed="loadUsers(true)"
        @erased="onDetailErased"
    />

    <EndUserCreateDialog
        v-if="portal.create"
        :open="createOpen"
        :is-creating="isCreating"
        :created="created"
        @update:open="createOpen = $event"
        @submit="createAccount"
        @close-result="created = null"
    />

    <EndUserDogEnrollDialog
        v-if="portal.create"
        v-model:open="dogEnrollOpen"
        :app-id="appStore.currentAppId"
        :line-serves-dogs="lineServesDogs"
        @enrolled="loadUsers(true)"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="用户档案说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
