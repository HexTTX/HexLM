<script setup lang="ts">
// CloudVarPanel: the 云端变量 tab of 动态配置, the line keys terminals read by name. User keys are
// the end users' own and never shown here. The page passes its tab switcher in through the tabs slot.
import { computed, ref, watch } from 'vue';
import { AlertTriangle, Lightbulb, Plus, RefreshCw, SearchX, Sliders, Trash2, Users } from 'lucide-vue-next';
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
import { DEFAULT_CLOUD_VAR_LIMITS, lineFeatureCodes, type CloudVar, type CloudVarLimits } from '@/types/cloudVar';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import CloudVarFormDialog, { type CloudVarFormPayload } from './CloudVarFormDialog.vue';
import CloudVarRowItem from './CloudVarRowItem.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import { CLOUD_VAR_COLUMNS, CLOUD_VAR_HEADINGS } from './cloudListGrids';

const HELP_PAGES = [
    '【动态配置】\n• 这里的键是整条线通用的配置，终端按键名读取，改完即生效\n• 键名建好后不能改；要换名就新建一个再删掉旧的\n• 值原样下发，平台不解析；以 { 或 [ 开头时页面帮你检查 JSON 格式\n• 别拿它当授权检查：抓包或缓存旧值就能绕过，要强制力用云端函数',
    '【功能锁与用户级键】\n• 上了功能锁的键，没有这个功能的用户读不到\n• 终端用户也能存自己的键（偏好、多端同步），这里看不到；跟这里同名时，读到的是这里的值\n• 新建时如果已有用户存了同名的键，会先告诉你有几个人\n• 云端服务关着时终端读不到这些键，这里照样能改',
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

const entries = ref<CloudVar[]>([]);
const limits = ref<CloudVarLimits>({ ...DEFAULT_CLOUD_VAR_LIMITS });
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
const editing = ref<CloudVar | null>(null);
const submitting = ref(false);
// A new key held back while the owner confirms it shadows user keys of the same name.
const pendingCreate = ref<CloudVarFormPayload | null>(null);
const shadowCount = ref(0);
const removing = ref<CloudVar | null>(null);
const deleting = ref(false);

// Read from the list, not currentApp: the list carries the switch and reading it has no side effects.
const cloudOff = computed(() => appStore.apps.find(app => app.app_id === appStore.currentAppId)?.cloud_enabled === false);
const full = computed(() => entries.value.length >= limits.value.max_keys);
const canCreate = computed(() => Boolean(appStore.currentAppId) && !loading.value && !full.value);
const filtered = computed(() => {
    const term = search.value.trim().toLowerCase();
    if (!term) return entries.value;
    return entries.value.filter(entry => [entry.key, entry.value, entry.note].some(text => text.toLowerCase().includes(term)));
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
        const response = await api.get('/cloud/vars', { params: { app_id: request.appId } });
        if (!request.isCurrent()) return false;
        entries.value = response.data.items || [];
        loaded.value = true;
        limits.value = {
            max_keys: response.data.max_keys ?? DEFAULT_CLOUD_VAR_LIMITS.max_keys,
            max_value_bytes: response.data.max_value_bytes ?? DEFAULT_CLOUD_VAR_LIMITS.max_value_bytes,
            max_key_chars: response.data.max_key_chars ?? DEFAULT_CLOUD_VAR_LIMITS.max_key_chars,
            max_note_chars: response.data.max_note_chars ?? DEFAULT_CLOUD_VAR_LIMITS.max_note_chars,
        };
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '加载动态配置失败，请稍后重试');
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
        // The editor falls back to the key's own lock; saving still checks the code on the server.
    }
}

async function refreshEntries() {
    if (await loadEntries(true)) toast.success('动态配置已刷新');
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

function openEdit(entry: CloudVar) {
    editing.value = entry;
    formOpen.value = true;
}

async function copyKey(entry: CloudVar) {
    try {
        await navigator.clipboard.writeText(entry.key);
        toast.success('已复制键名');
    } catch {
        toast.error('复制失败，请手动选择键名');
    }
}

async function create(payload: CloudVarFormPayload) {
    submitting.value = true;
    try {
        await api.post('/cloud/vars', { app_id: appStore.currentAppId, ...payload });
        toast.success('已新建');
        formOpen.value = false;
        pendingCreate.value = null;
        void loadEntries(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '新建失败，请稍后重试'));
    } finally {
        submitting.value = false;
    }
}

async function submit(payload: CloudVarFormPayload) {
    if (editing.value) {
        submitting.value = true;
        try {
            await api.put(`/cloud/vars/${encodeURIComponent(editing.value.entry_id)}`, {
                value: payload.value, required_feat: payload.required_feat, note: payload.note,
            });
            toast.success('已保存');
            formOpen.value = false;
            void loadEntries(true);
        } catch (err: unknown) {
            toast.error(getErrorMessage(err, '保存失败，请稍后重试'));
        } finally {
            submitting.value = false;
        }
        return;
    }
    // A new line key shadows user keys of the same name, so the owner hears how many first.
    submitting.value = true;
    let count = 0;
    try {
        const response = await api.get('/cloud/vars/user-keys', { params: { app_id: appStore.currentAppId, key: payload.key } });
        count = Number(response.data.count) || 0;
    } catch (err: unknown) {
        submitting.value = false;
        toast.error(getErrorMessage(err, '新建失败，请稍后重试'));
        return;
    }
    submitting.value = false;
    if (count > 0) {
        shadowCount.value = count;
        pendingCreate.value = payload;
        return;
    }
    await create(payload);
}

async function confirmRemove() {
    const target = removing.value;
    if (!target) return;
    deleting.value = true;
    try {
        await api.delete(`/cloud/vars/${encodeURIComponent(target.entry_id)}`);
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
        <HoverTooltip :content="full ? `已到上限 ${limits.max_keys} 个` : ''" :disabled="!full">
            <span class="hidden sm:inline-flex">
                <Button
                    data-testid="cloud-var-create-button"
                    variant="outline"
                    size="sm"
                    class="app-control-panel h-8 text-xs"
                    :disabled="!canCreate"
                    @click="openCreate"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建变量
                </Button>
            </span>
        </HoverTooltip>
    </Teleport>

    <Teleport v-if="active && hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
        <Button
            data-testid="cloud-var-mobile-create-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="新建变量"
            :disabled="!canCreate"
            @click="openCreate"
        >
            <Plus class="w-3.5 h-3.5" />
        </Button>
    </Teleport>

    <Teleport v-if="active && hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="动态配置说明">
            <Button data-testid="cloud-var-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="动态配置说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <CompactDesktopRefreshButton v-if="active" data-testid="cloud-var-header-refresh" label="刷新动态配置" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshEntries">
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
        <span data-testid="cloud-var-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-semibold tabular-nums text-foreground">{{ entries.length }}</span> 个，上限 <span class="tabular-nums">{{ limits.max_keys }}</span>
        </span>
    </Teleport>

    <div data-testid="cloud-var-panel" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4">
        <div data-testid="cloud-var-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <slot name="tabs" />
            <ListSearchToolbar
                v-model="search"
                class="min-w-0 sm:flex-1"
                search-id="cloud-var-search"
                search-label="搜索配置"
                search-placeholder="搜索键名、值或备注"
                mobile-search-placeholder="搜索配置"
                :disabled="!appStore.currentAppId"
            />
        </div>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="cloud-var-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="cloud-var-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" data-testid="cloud-var-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <template v-else>
                    <p v-if="cloudOff" data-testid="cloud-var-cloud-off" class="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning">
                        <span class="hidden sm:inline">云端服务已关闭，终端暂时读不到这些配置；照样能改，打开后生效</span>
                        <span class="sm:hidden">云端服务已关闭，终端读不到配置</span>
                    </p>

                    <ListLoadingState v-if="loading && showInitialLoading" />
                    <div v-else-if="loading" />
                    <ListErrorState v-else-if="loadError && entries.length === 0" title="动态配置暂时不可用" :message="loadError" @retry="loadEntries()" />
                    <div v-else class="space-y-4">
                        <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的动态配置" :message="loadError" @retry="refreshEntries" />
                        <ListEmptyState v-if="entries.length === 0" data-testid="cloud-var-empty" :icon="Sliders" message="还没有配置" compact>
                            <Button data-testid="cloud-var-empty-create" variant="outline" size="sm" :disabled="!canCreate" @click="openCreate">
                                <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建变量
                            </Button>
                        </ListEmptyState>
                        <ListEmptyState v-else-if="filtered.length === 0" data-testid="cloud-var-empty-filtered" :icon="SearchX" message="没有符合条件的配置" compact>
                            <Button data-testid="cloud-var-clear-search" variant="outline" size="sm" @click="search = ''">清除搜索</Button>
                        </ListEmptyState>
                        <Card v-else data-testid="cloud-var-card" class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-0">
                                <ListColumnHeader data-test-id="cloud-var-list-header" :columns="CLOUD_VAR_COLUMNS" :headings="CLOUD_VAR_HEADINGS" />
                                <div data-testid="cloud-var-list" class="divide-y">
                                    <CloudVarRowItem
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

    <CloudVarFormDialog
        :open="formOpen"
        :entry="editing"
        :limits="limits"
        :features="features"
        :submitting="submitting"
        @update:open="formOpen = $event"
        @submit="submit"
    />

    <ActionConfirmDialog
        :open="pendingCreate !== null"
        data-test-id="cloud-var-shadow"
        :icon="Users"
        icon-class="text-warning"
        title="已有用户存了同名的键"
        :description="`已有 ${shadowCount} 个用户存了键 ${pendingCreate?.key ?? ''}，建好后他们读到的会变成这里的值`"
        notice="他们自己存的值还留着，删掉这里的键后又读得到"
        notice-short="删掉这里的键后又读得到"
        confirm-text="继续新建"
        :is-processing="submitting"
        @update:open="open => { if (!open && !submitting) pendingCreate = null; }"
        @confirm="pendingCreate && create(pendingCreate)"
    />

    <ActionConfirmDialog
        :open="removing !== null"
        data-test-id="cloud-var-delete"
        :icon="Trash2"
        icon-class="text-destructive"
        title="删除配置"
        :description="`删除键 ${removing?.key ?? ''}`"
        notice="删除后终端读不到这个键，重建同名键即可恢复"
        notice-short="删后终端读不到，重建可恢复"
        confirm-text="删除"
        confirm-variant="destructive"
        :is-processing="deleting"
        @update:open="open => { if (!open && !deleting) removing = null; }"
        @confirm="confirmRemove"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="动态配置说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
