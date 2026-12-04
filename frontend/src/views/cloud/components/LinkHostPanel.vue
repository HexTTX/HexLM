<script setup lang="ts">
// LinkHostPanel: the 直链托管 tab of 动态配置, the hosted links of a line. Terminals fetch a link by
// its key; the server stores the address only and never visits it. The page passes its tab switcher
// in through the tabs slot.
import { computed, ref, watch } from 'vue';
import { AlertTriangle, Lightbulb, Link2, Plus, RefreshCw, SearchX, Trash2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useSafeTimers, type SafeTimeoutHandle } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { lineFeatureCodes } from '@/types/cloudVar';
import { DEFAULT_LINK_HOST_LIMITS, type LinkHost, type LinkHostLimits } from '@/types/linkHost';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import LinkHostFormDialog, { type LinkHostFormPayload } from './LinkHostFormDialog.vue';
import LinkHostRowItem from './LinkHostRowItem.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import { LINK_HOST_COLUMNS, LINK_HOST_HEADINGS } from './cloudListGrids';

const HELP_PAGES = [
    '【直链托管】\n• 存外部资源的直链（视频教程、资源下载、素材地址），终端按键名取到链接后自己去下载\n• 换存储商或链接过期时，在这里改一条记录就行，不用发新版\n• 只收完整的 http 或 https 地址；平台只存这串地址，不去访问它，也不检查它还能不能打开\n• 键名建好后不能改；要换名就新建一个再删掉旧的',
    '【功能锁与备注】\n• 上了功能锁的链接，没有这个功能的用户取不到，客户端会知道缺的是哪个功能\n• 备注只给你自己看，终端拿不到\n• 行尾的"打开链接"在你的浏览器新标签页里打开，方便确认它还能用\n• 云端服务关着时终端取不到这些链接，这里照样能改',
];

const props = withDefaults(defineProps<{
    active?: boolean;
}>(), {
    active: true,
});

const toast = useToast();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const entries = ref<LinkHost[]>([]);
const limits = ref<LinkHostLimits>({ ...DEFAULT_LINK_HOST_LIMITS });
const features = ref<string[]>([]);
const loaded = ref(false);
const loading = ref(false);
const showInitialLoading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const search = ref('');
const helpIndex = ref<number | null>(null);
let loadingTimer: SafeTimeoutHandle | null = null;
let stale = false;

const formOpen = ref(false);
const editing = ref<LinkHost | null>(null);
const submitting = ref(false);
const removing = ref<LinkHost | null>(null);
const deleting = ref(false);

// Read from the list, not currentApp: the list carries the switch and reading it has no side effects.
const cloudOff = computed(() => appStore.apps.find(app => app.app_id === appStore.currentAppId)?.cloud_enabled === false);
const full = computed(() => entries.value.length >= limits.value.max_entries);
const canCreate = computed(() => Boolean(appStore.currentAppId) && !loading.value && !full.value);
const filtered = computed(() => {
    const term = search.value.trim().toLowerCase();
    if (!term) return entries.value;
    return entries.value.filter(entry => [entry.key, entry.target_url, entry.note].some(text => text.toLowerCase().includes(term)));
});

async function loadEntries(refresh = false) {
    const request = latestAppRequest.start();
    stale = false;
    clearSafeTimeout(loadingTimer);
    if (!request.appId) {
        entries.value = [];
        loaded.value = false;
        loadError.value = '';
        loading.value = false;
        showInitialLoading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (refresh && loaded.value) {
        isRefreshing.value = true;
    } else if (!loaded.value) {
        loading.value = true;
        loadingTimer = setSafeTimeout(() => {
            if (loading.value && !loaded.value) showInitialLoading.value = true;
        }, 150);
    }
    loadError.value = '';
    try {
        const response = await api.get('/cloud/links', { params: { app_id: request.appId } });
        if (!request.isCurrent()) return false;
        entries.value = response.data.items || [];
        loaded.value = true;
        limits.value = {
            max_entries: response.data.max_entries ?? DEFAULT_LINK_HOST_LIMITS.max_entries,
            max_url_chars: response.data.max_url_chars ?? DEFAULT_LINK_HOST_LIMITS.max_url_chars,
            max_key_chars: response.data.max_key_chars ?? DEFAULT_LINK_HOST_LIMITS.max_key_chars,
            max_note_chars: response.data.max_note_chars ?? DEFAULT_LINK_HOST_LIMITS.max_note_chars,
        };
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '加载直链失败，请稍后重试');
        return false;
    } finally {
        if (request.isCurrent()) {
            clearSafeTimeout(loadingTimer);
            loadingTimer = null;
            loading.value = false;
            showInitialLoading.value = false;
            isRefreshing.value = false;
        }
    }
}

// The lock offers the codes the line uses; without them the editor still offers "no lock".
async function loadFeatures() {
    const appId = appStore.currentAppId;
    features.value = [];
    if (!appId) return;
    try {
        const response = await api.get(`/lines/${encodeURIComponent(appId)}/feat-codes`);
        if (appId === appStore.currentAppId) features.value = lineFeatureCodes(response.data || {});
    } catch {
        // The editor falls back to the link's own lock; saving still checks the code on the server.
    }
}

async function refreshEntries() {
    if (await loadEntries(true)) toast.success('直链已刷新');
}

watch(() => appStore.currentAppId, () => {
    search.value = '';
    if (props.active) {
        void loadEntries();
        void loadFeatures();
    } else {
        stale = true;
    }
}, { immediate: true });

watch(() => props.active, active => {
    if (active && stale) {
        void loadEntries();
        void loadFeatures();
    }
});

function openCreate() {
    if (!canCreate.value) return;
    editing.value = null;
    formOpen.value = true;
}

function openEdit(entry: LinkHost) {
    editing.value = entry;
    formOpen.value = true;
}

async function copyKey(entry: LinkHost) {
    try {
        await navigator.clipboard.writeText(entry.key);
        toast.success('已复制键名');
    } catch {
        toast.error('复制失败，请手动选择键名');
    }
}

async function submit(payload: LinkHostFormPayload) {
    submitting.value = true;
    try {
        if (editing.value) {
            await api.put(`/cloud/links/${encodeURIComponent(editing.value.entry_id)}`, {
                target_url: payload.target_url, required_feat: payload.required_feat, note: payload.note,
            });
            toast.success('已保存');
        } else {
            await api.post('/cloud/links', { app_id: appStore.currentAppId, ...payload });
            toast.success('已新建');
        }
        formOpen.value = false;
        void loadEntries(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, editing.value ? '保存失败，请稍后重试' : '新建失败，请稍后重试'));
    } finally {
        submitting.value = false;
    }
}

async function confirmRemove() {
    const target = removing.value;
    if (!target) return;
    deleting.value = true;
    try {
        await api.delete(`/cloud/links/${encodeURIComponent(target.entry_id)}`);
        toast.success('已删除');
        removing.value = null;
        void loadEntries(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败，请稍后重试'));
    } finally {
        deleting.value = false;
    }
}
</script>

<template>
    <Teleport v-if="active" to="#page-header-actions" defer>
        <HoverTooltip :content="full ? `已到上限 ${limits.max_entries} 条` : ''" :disabled="!full">
            <span class="hidden sm:inline-flex">
                <Button
                    data-testid="link-host-create-button"
                    variant="outline"
                    size="sm"
                    class="app-control-panel h-8 text-xs"
                    :disabled="!canCreate"
                    @click="openCreate"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建托管
                </Button>
            </span>
        </HoverTooltip>
    </Teleport>

    <Teleport v-if="active && hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
        <Button
            data-testid="link-host-mobile-create-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="新建托管"
            :disabled="!canCreate"
            @click="openCreate"
        >
            <Plus class="w-3.5 h-3.5" />
        </Button>
    </Teleport>

    <Teleport v-if="active && hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="直链托管说明">
            <Button data-testid="link-host-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="直链托管说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <CompactDesktopRefreshButton v-if="active" data-testid="link-host-header-refresh" label="刷新直链" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshEntries">
        <Button
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="isRefreshing || !appStore.currentAppId"
            @click="refreshEntries"
        >
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="active" to="#page-footer-actions" defer>
        <span data-testid="link-host-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-semibold tabular-nums text-foreground">{{ entries.length }}</span> 条，上限 <span class="tabular-nums">{{ limits.max_entries }}</span>
        </span>
    </Teleport>

    <div data-testid="link-host-panel" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4">
        <div data-testid="link-host-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <slot name="tabs" />
            <ListSearchToolbar
                v-model="search"
                class="min-w-0 sm:flex-1"
                search-id="link-host-search"
                search-label="搜索直链"
                search-placeholder="搜索键名、链接或备注"
                mobile-search-placeholder="搜索直链"
                :disabled="!appStore.currentAppId"
            />
        </div>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="link-host-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="link-host-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" data-testid="link-host-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <template v-else>
                    <p v-if="cloudOff" data-testid="link-host-cloud-off" class="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning">
                        <span class="hidden sm:inline">云端服务已关闭，终端暂时取不到这些链接；照样能改，打开后生效</span>
                        <span class="sm:hidden">云端服务已关闭，终端取不到链接</span>
                    </p>

                    <ListLoadingState v-if="loading && showInitialLoading" />
                    <div v-else-if="loading" />
                    <ListErrorState v-else-if="loadError && entries.length === 0" title="直链托管暂时不可用" :message="loadError" @retry="loadEntries()" />
                    <div v-else class="space-y-4">
                        <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的直链" :message="loadError" @retry="refreshEntries" />
                        <ListEmptyState v-if="entries.length === 0" data-testid="link-host-empty" :icon="Link2" message="还没有直链" compact>
                            <Button data-testid="link-host-empty-create" variant="outline" size="sm" :disabled="!canCreate" @click="openCreate">
                                <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建托管
                            </Button>
                        </ListEmptyState>
                        <ListEmptyState v-else-if="filtered.length === 0" data-testid="link-host-empty-filtered" :icon="SearchX" message="没有符合条件的直链" compact>
                            <Button data-testid="link-host-clear-search" variant="outline" size="sm" @click="search = ''">清除搜索</Button>
                        </ListEmptyState>
                        <Card v-else data-testid="link-host-card" class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-0">
                                <ListColumnHeader data-test-id="link-host-list-header" :columns="LINK_HOST_COLUMNS" :headings="LINK_HOST_HEADINGS" />
                                <div data-testid="link-host-list" class="divide-y">
                                    <LinkHostRowItem
                                        v-for="entry in filtered"
                                        :key="entry.entry_id"
                                        :entry="entry"
                                        @copy="copyKey"
                                        @edit="openEdit"
                                        @remove="removing = $event"
                                    />
                                </div>
                            </CardContent>
                        </Card>
                    </div>
                </template>
            </div>
        </div>
    </div>

    <LinkHostFormDialog
        :open="formOpen"
        :entry="editing"
        :limits="limits"
        :features="features"
        :submitting="submitting"
        @update:open="formOpen = $event"
        @submit="submit"
    />

    <ActionConfirmDialog
        :open="removing !== null"
        data-test-id="link-host-delete"
        :icon="Trash2"
        icon-class="text-destructive"
        title="删除直链"
        :description="`删除键 ${removing?.key ?? ''}`"
        notice="删除后终端取不到这条链接，重建同名键即可恢复"
        notice-short="删后终端取不到，重建可恢复"
        confirm-text="删除"
        confirm-variant="destructive"
        :is-processing="deleting"
        @update:open="open => { if (!open && !deleting) removing = null; }"
        @confirm="confirmRemove"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="直链托管说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
