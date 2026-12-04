<script setup lang="ts">
// CloudFunctions: the line's Aliyun account and the functions under it. The platform never runs
// the owner's code; it trades the account for a short credential that calls one function.
import { computed, ref, watch } from 'vue';
import { AlertTriangle, Code2, Lightbulb, Plus, RefreshCw, Trash2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { DEFAULT_MAX_FUNCTIONS, type CloudFunction, type FuncAccount, type FuncAccountTest } from '@/types/cloudFunction';
import { lineFeatureCodes } from '@/types/cloudVar';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import FuncAccountCard, { type FuncAccountPayload } from './components/FuncAccountCard.vue';
import FuncFormDialog, { type FuncFormPayload } from './components/FuncFormDialog.vue';
import FuncRotateDialog from './components/FuncRotateDialog.vue';
import FuncRowItem from './components/FuncRowItem.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import { FUNC_COLUMNS, FUNC_HEADINGS } from './components/cloudListGrids';

const HELP_PAGES = [
    '【云端函数】\n• 平台不跑你的代码：函数放在你自己的阿里云函数计算里\n• 客户端按函数标识要凭证，服务端用这里的账号扮演角色，换出只能调这一个函数、15 分钟到期的临时凭证\n• 同一个函数大家共用一份凭证，快到期才换新的\n• AccessKey 请用 RAM 子账号，角色只给调函数的权限',
    '【功能锁与失败】\n• 上了功能锁的函数，没有这个功能的用户要不到凭证\n• 阿里云拒绝换发时，那一行标出上次失败的错误码，改一下函数就清掉\n• 试发一次只看账号与角色能不能换出凭证，不调用函数\n• 云端服务关着时终端要不到凭证，这里照样能改',
];

const toast = useToast();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const account = ref<FuncAccount | null>(null);
const items = ref<CloudFunction[]>([]);
const maxFunctions = ref(DEFAULT_MAX_FUNCTIONS);
const features = ref<string[]>([]);
const loaded = ref(false);
const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const helpIndex = ref<number | null>(null);

const savingAccount = ref(false);
const testing = ref(false);
const testFailure = ref<{ code: string; message: string } | null>(null);
const rotateOpen = ref(false);
const rotating = ref(false);

const formOpen = ref(false);
const editing = ref<CloudFunction | null>(null);
const submitting = ref(false);
const removing = ref<CloudFunction | null>(null);
const deleting = ref(false);

// Read from the list, not currentApp: the list carries the switch and reading it has no side effects.
const cloudOff = computed(() => appStore.apps.find(app => app.app_id === appStore.currentAppId)?.cloud_enabled === false);
const full = computed(() => items.value.length >= maxFunctions.value);
const canCreate = computed(() => Boolean(appStore.currentAppId) && loaded.value && !loading.value && Boolean(account.value) && !full.value);
const createHint = computed(() => {
    if (!loaded.value) return '';
    if (!account.value) return '先配阿里云账号';
    return full.value ? `已到上限 ${maxFunctions.value} 个` : '';
});

async function loadOverview(refresh = false) {
    const request = latestAppRequest.start();
    if (!request.appId) {
        account.value = null;
        items.value = [];
        loaded.value = false;
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (refresh && loaded.value) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        loaded.value = false;
        account.value = null;
        items.value = [];
    }
    loadError.value = '';
    try {
        const response = await api.get('/cloud/functions', { params: { app_id: request.appId } });
        if (!request.isCurrent()) return false;
        account.value = response.data.account ?? null;
        items.value = response.data.items || [];
        maxFunctions.value = response.data.max_functions ?? DEFAULT_MAX_FUNCTIONS;
        loaded.value = true;
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '加载云端函数失败，请稍后重试');
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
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
        // The editor falls back to the function's own lock; saving still checks the code on the server.
    }
}

async function refreshOverview() {
    if (await loadOverview(true)) toast.success('云端函数已刷新');
}

watch(() => appStore.currentAppId, () => {
    testFailure.value = null;
    void loadOverview();
    void loadFeatures();
}, { immediate: true });

async function saveAccount(payload: FuncAccountPayload) {
    savingAccount.value = true;
    try {
        const response = await api.put('/cloud/functions/account', { app_id: appStore.currentAppId, ...payload });
        account.value = response.data;
        testFailure.value = null;
        toast.success('已保存');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败，请稍后重试'));
    } finally {
        savingAccount.value = false;
    }
}

async function rotateSecret(secret: string) {
    rotating.value = true;
    try {
        const response = await api.post('/cloud/functions/account/rotate', { app_id: appStore.currentAppId, key_secret: secret });
        account.value = response.data;
        testFailure.value = null;
        rotateOpen.value = false;
        toast.success('密钥已更换');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '换密钥失败，请稍后重试'));
    } finally {
        rotating.value = false;
    }
}

// Aliyun's refusal stays in the card instead of a toast, so its code can be read and looked up.
async function testAccount() {
    testing.value = true;
    try {
        const response = await api.post<FuncAccountTest>('/cloud/functions/account/test', { app_id: appStore.currentAppId });
        const result = response.data;
        if (result.ok) {
            testFailure.value = null;
            toast.success('换发成功，凭证 15 分钟后到期');
        } else {
            testFailure.value = { code: result.error_code, message: result.message };
        }
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '试发失败，请稍后重试'));
    } finally {
        testing.value = false;
    }
}

function openCreate() {
    if (!canCreate.value) return;
    editing.value = null;
    formOpen.value = true;
}

function openEdit(item: CloudFunction) {
    editing.value = item;
    formOpen.value = true;
}

async function submit(payload: FuncFormPayload) {
    submitting.value = true;
    try {
        if (editing.value) {
            await api.put(`/cloud/functions/${encodeURIComponent(editing.value.id)}`, {
                region: payload.region, function_name: payload.function_name, required_feat: payload.required_feat,
            });
            toast.success('已保存');
        } else {
            await api.post('/cloud/functions', { app_id: appStore.currentAppId, ...payload });
            toast.success('已添加');
        }
        formOpen.value = false;
        void loadOverview(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, editing.value ? '保存失败，请稍后重试' : '添加失败，请稍后重试'));
    } finally {
        submitting.value = false;
    }
}

async function confirmRemove() {
    const target = removing.value;
    if (!target) return;
    deleting.value = true;
    try {
        await api.delete(`/cloud/functions/${encodeURIComponent(target.id)}`);
        toast.success('已删除');
        removing.value = null;
        void loadOverview(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败，请稍后重试'));
    } finally {
        deleting.value = false;
    }
}
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <HoverTooltip :content="createHint" :disabled="!createHint">
            <span class="hidden sm:inline-flex">
                <Button
                    data-testid="cloud-functions-desktop-create-button"
                    variant="outline"
                    size="sm"
                    class="app-control-panel h-8 text-xs"
                    :disabled="!canCreate"
                    @click="openCreate"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 添加函数
                </Button>
            </span>
        </HoverTooltip>
    </Teleport>

    <Teleport v-if="hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
        <Button
            data-testid="cloud-functions-mobile-create-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="添加函数"
            :disabled="!canCreate"
            @click="openCreate"
        >
            <Plus class="w-3.5 h-3.5" />
        </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="云端函数说明">
            <Button data-testid="cloud-functions-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="云端函数说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="cloud-functions-header-refresh" label="刷新云端函数" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshOverview">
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
        <span data-testid="cloud-functions-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-semibold tabular-nums text-foreground">{{ items.length }}</span> 个，上限 <span class="tabular-nums">{{ maxFunctions }}</span>
        </span>
    </Teleport>

    <div data-testid="cloud-functions-page" class="flex flex-1 min-h-0 flex-col overflow-hidden p-3 md:p-4 animate-in fade-in duration-300">
        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="cloud-functions-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="cloud-functions-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" data-testid="cloud-functions-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <template v-else>
                    <p v-if="cloudOff" data-testid="cloud-functions-cloud-off" class="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning">
                        <span class="hidden sm:inline">云端服务已关闭，终端要不到函数凭证；照样能改，打开后生效</span>
                        <span class="sm:hidden">云端服务已关闭，终端要不到凭证</span>
                    </p>

                    <ListLoadingState v-if="loading" />
                    <ListErrorState v-else-if="loadError && !loaded" title="云端函数暂时不可用" :message="loadError" @retry="loadOverview()" />
                    <template v-else>
                        <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的云端函数" :message="loadError" @retry="refreshOverview" />
                        <FuncAccountCard
                            :account="account"
                            :saving="savingAccount"
                            :testing="testing"
                            :failure="testFailure"
                            @save="saveAccount"
                            @test="testAccount"
                            @rotate="rotateOpen = true"
                        />
                        <ListEmptyState v-if="!account" data-testid="cloud-functions-empty-account" :icon="Code2" message="先配阿里云账号，再添加函数" compact />
                        <ListEmptyState v-else-if="items.length === 0" data-testid="cloud-functions-empty" :icon="Code2" message="还没有函数" compact>
                            <Button data-testid="cloud-functions-empty-create" variant="outline" size="sm" :disabled="!canCreate" @click="openCreate">
                                <Plus class="w-3.5 h-3.5 mr-1.5" /> 添加函数
                            </Button>
                        </ListEmptyState>
                        <Card v-else data-testid="cloud-functions-card" class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-0">
                                <ListColumnHeader data-test-id="cloud-functions-list-header" :columns="FUNC_COLUMNS" :headings="FUNC_HEADINGS" />
                                <div data-testid="cloud-functions-list" class="divide-y">
                                    <FuncRowItem
                                        v-for="item in items"
                                        :key="item.id"
                                        :item="item"
                                        @edit="openEdit"
                                        @remove="removing = $event"
                                    />
                                </div>
                            </CardContent>
                        </Card>
                    </template>
                </template>
            </div>
        </div>
    </div>

    <FuncFormDialog
        :open="formOpen"
        :item="editing"
        :features="features"
        :submitting="submitting"
        @update:open="formOpen = $event"
        @submit="submit"
    />

    <FuncRotateDialog
        :open="rotateOpen"
        :submitting="rotating"
        @update:open="rotateOpen = $event"
        @submit="rotateSecret"
    />

    <ActionConfirmDialog
        :open="removing !== null"
        data-test-id="cloud-functions-delete"
        :icon="Trash2"
        icon-class="text-destructive"
        title="删除函数"
        :description="`删除函数 ${removing?.function_id ?? ''}`"
        notice="删除后客户端要不到这个函数的凭证，已发出的在到期前照常能用"
        notice-short="已发出的凭证到期前照常能用"
        confirm-text="删除"
        confirm-variant="destructive"
        :is-processing="deleting"
        @update:open="open => { if (!open && !deleting) removing = null; }"
        @confirm="confirmRemove"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="云端函数说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
