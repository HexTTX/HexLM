<script setup lang="ts">
// CloudStorage: the line's data hosting. People upload their own files from the client over signed
// addresses; the owner sets the quota per person, sees who keeps what and can delete a file, but
// never reads one.
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { AlertTriangle, HardDrive, Lightbulb, PowerOff, RefreshCw, SearchX } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { DEFAULT_DATA_HOST_LIMITS, formatHostedBytes, type DataHostOverview, type DataHostUsage } from '@/types/dataHost';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import DataHostFilesDialog from './components/DataHostFilesDialog.vue';
import DataHostQuotaCard from './components/DataHostQuotaCard.vue';
import DataHostUserRow from './components/DataHostUserRow.vue';
import { DATA_HOST_USER_COLUMNS, DATA_HOST_USER_HEADINGS } from './components/cloudListGrids';

const HELP_PAGES = [
    '【云端存档】\n• 终端用户在客户端里把自己的文件存到这台服务器上，换设备照样取得回\n• 文件不经终端协议：客户端先换一个 10 分钟有效的直传地址，再拿它上传或下载\n• 你给每人定额度，设了才算开；单文件上限、每人文件数与全线合计是平台定的\n• 文件加密存在本机，后台只看得到键名、大小与上传时间，打不开内容',
    '【关闭与删除】\n• 关闭只停新上传，已存的文件留着，用户照样能列出、下载与删除\n• 调低额度不删已有文件，超出的人在列表里标成警示色，再上传会被拒\n• 在这里删掉的文件用户那边也取不回；注销用户、删除软件线时文件一并删掉\n• 云端服务关着时终端存取不了文件，这里照样能改',
];
const SEARCH_DELAY_MS = 300;

const toast = useToast();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();

const overview = ref<DataHostOverview | null>(null);
const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const search = ref('');
const helpIndex = ref<number | null>(null);
const saving = ref(false);
const disabling = ref(false);
const confirmingDisable = ref(false);
const viewing = ref<DataHostUsage | null>(null);
let searchTimer: ReturnType<typeof setTimeout> | undefined;

// Read from the list, not currentApp: the list carries the switch and reading it has no side effects.
const cloudOff = computed(() => appStore.apps.find(app => app.app_id === appStore.currentAppId)?.cloud_enabled === false);
const limits = computed(() => overview.value?.limits ?? DEFAULT_DATA_HOST_LIMITS);
const users = computed(() => overview.value?.users ?? []);
const quotaBytes = computed(() => overview.value?.config?.per_user_bytes ?? 0);

async function loadOverview(refresh = false) {
    const request = latestAppRequest.start();
    if (!request.appId) {
        overview.value = null;
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (refresh && overview.value) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        overview.value = null;
    }
    loadError.value = '';
    try {
        const params: Record<string, string> = { app_id: request.appId };
        if (search.value.trim()) params.q = search.value.trim();
        const response = await api.get<DataHostOverview>('/cloud/storage', { params });
        if (!request.isCurrent()) return false;
        overview.value = { ...response.data, users: response.data.users || [] };
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '加载云端存档失败，请稍后重试');
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

async function refreshOverview() {
    if (await loadOverview(true)) toast.success('云端存档已刷新');
}

watch(() => appStore.currentAppId, () => {
    clearTimeout(searchTimer);
    search.value = '';
    viewing.value = null;
    void loadOverview();
}, { immediate: true });

// The search runs on the server, a moment after typing stops.
watch(search, () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => void loadOverview(true), SEARCH_DELAY_MS);
});

onBeforeUnmount(() => clearTimeout(searchTimer));

async function saveQuota(perUserBytes: number) {
    saving.value = true;
    try {
        await api.put('/cloud/storage/quota', { app_id: appStore.currentAppId, per_user_bytes: perUserBytes });
        toast.success(overview.value?.config ? '已保存' : '已开启');
        await loadOverview(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败，请稍后重试'));
    } finally {
        saving.value = false;
    }
}

async function disableQuota() {
    disabling.value = true;
    try {
        await api.delete('/cloud/storage/quota', { params: { app_id: appStore.currentAppId } });
        toast.success('已关闭');
        confirmingDisable.value = false;
        await loadOverview(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '关闭失败，请稍后重试'));
    } finally {
        disabling.value = false;
    }
}
</script>

<template>
    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="云端存档说明">
            <Button data-testid="cloud-storage-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="云端存档说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="cloud-storage-header-refresh" label="刷新云端存档" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshOverview">
        <Button
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="isRefreshing || !appStore.currentAppId"
            @click="refreshOverview"
        >
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="cloud-storage-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-semibold tabular-nums text-foreground">{{ overview?.user_count ?? 0 }}</span> 人，已用 <span class="font-mono tabular-nums">{{ formatHostedBytes(overview?.used_bytes ?? 0) }}</span>
        </span>
    </Teleport>

    <div data-testid="cloud-storage-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <ListSearchToolbar
            v-model="search"
            search-id="cloud-storage-search"
            search-label="搜索用户"
            search-placeholder="按用户名搜索存了文件的人"
            mobile-search-placeholder="搜索用户"
            :disabled="!appStore.currentAppId"
        />

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="cloud-storage-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="cloud-storage-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" data-testid="cloud-storage-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <template v-else>
                    <p v-if="cloudOff" data-testid="cloud-storage-cloud-off" class="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning">
                        <span class="hidden sm:inline">云端服务已关闭，终端存取不了文件；照样能改，打开后生效</span>
                        <span class="sm:hidden">云端服务已关闭，终端存取不了文件</span>
                    </p>

                    <ListLoadingState v-if="loading" />
                    <ListErrorState v-else-if="loadError && !overview" title="云端存档暂时不可用" :message="loadError" @retry="loadOverview()" />
                    <template v-else-if="overview">
                        <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的云端存档" :message="loadError" @retry="refreshOverview" />
                        <DataHostQuotaCard
                            :quota="overview.config"
                            :limits="limits"
                            :used-bytes="overview.used_bytes"
                            :saving="saving"
                            @save="saveQuota"
                            @disable="confirmingDisable = true"
                        />
                        <ListEmptyState v-if="users.length === 0 && search.trim()" data-testid="cloud-storage-empty-filtered" :icon="SearchX" message="没有符合条件的用户" compact>
                            <Button data-testid="cloud-storage-clear-search" variant="outline" size="sm" @click="search = ''">清除搜索</Button>
                        </ListEmptyState>
                        <ListEmptyState v-else-if="users.length === 0 && !overview.config" data-testid="cloud-storage-empty-off" :icon="HardDrive" message="还没开数据托管" compact />
                        <ListEmptyState v-else-if="users.length === 0" data-testid="cloud-storage-empty" :icon="HardDrive" message="还没有用户存文件" compact />
                        <Card v-else data-testid="cloud-storage-card" class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-0">
                                <ListColumnHeader data-test-id="cloud-storage-list-header" :columns="DATA_HOST_USER_COLUMNS" :headings="DATA_HOST_USER_HEADINGS" />
                                <div data-testid="cloud-storage-list" class="divide-y">
                                    <DataHostUserRow
                                        v-for="usage in users"
                                        :key="usage.end_user_id"
                                        :usage="usage"
                                        :quota-bytes="quotaBytes"
                                        @open="viewing = $event"
                                    />
                                </div>
                            </CardContent>
                        </Card>
                    </template>
                </template>
            </div>
        </div>
    </div>

    <DataHostFilesDialog
        :app-id="appStore.currentAppId || ''"
        :usage="viewing"
        @close="viewing = null"
        @changed="loadOverview(true)"
    />

    <ActionConfirmDialog
        :open="confirmingDisable"
        data-test-id="cloud-storage-disable"
        :icon="PowerOff"
        icon-class="text-destructive"
        title="关闭数据托管"
        description="终端不能再上传文件"
        notice="关闭后终端不能再上传，已存的文件留着，用户照样能列出、下载与删除"
        notice-short="已存的文件留着，还能取回"
        confirm-text="关闭"
        confirm-variant="destructive"
        :is-processing="disabling"
        @update:open="open => { if (!open && !disabling) confirmingDisable = false; }"
        @confirm="disableQuota"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="云端存档说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
