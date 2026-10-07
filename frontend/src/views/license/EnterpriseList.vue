<script setup lang="ts">
// EnterpriseList: the organizations of the current line on the left and the chosen one on the right;
// phones show the list first and the organization on its own page.
import { computed, onMounted, ref, watch } from 'vue';
import { useDebounceFn, useMediaQuery } from '@vueuse/core';
import { useRouter } from 'vue-router';
import { AlertTriangle, Ban, Building2, Trash2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useQueryDialog } from '@/composables/useQueryDialog';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { useAppStore } from '@/stores/app';
import { defaultEnterpriseTab, enterpriseTabs, isPerUser, type Enterprise, type EnterpriseStatusFilter, type EnterpriseTab } from '@/types/enterprise';
import type { SeatAction } from '@/types/order';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import OrderCreateDialog, { type OrderCreatePayload, type OrderCreatePrefill } from '@/views/market/components/OrderCreateDialog.vue';
import EnterpriseDetailPane from './components/EnterpriseDetailPane.vue';
import EnterpriseFormDialog, { type EnterpriseFormPayload } from './components/EnterpriseFormDialog.vue';
import EnterpriseSidebar from './components/EnterpriseSidebar.vue';
import EnterpriseToolbar from './components/EnterpriseToolbar.vue';
import { OWNER_ENTERPRISE_PORTAL } from './components/enterprisePortal';
import UserHelpDialog from './components/UserHelpDialog.vue';

const HELP_PAGES = [
    '【企业授权】\n• 一家企业的员工共用几套凭据登录：账号、卡号或硬件狗，都在这里新建\n• 同时在线的机器数不超过席位数；坐满时新来的机器要等 30 秒再试\n• 只有加入名单的机器才能坐席位，名单在"设备名单"里管',
    '【席位单】\n• 新建的企业没有席位，开第一张续期单、钱到了登记收款才开通\n• 续期：到期日往后推一个周期，席位数改成单上的数\n• 加购：在到期日之前加席位，按剩余天数折算；没有到期日或已到期的先续期\n• 单子在交易订单里登记收款；编辑这里只能调低席位',
    '【设备名单】\n• 员工用共用凭据在一台机器上登录一次，这台机器就登记进来，等你加入名单\n• 移出名单当场断开，登记还在，随时可以再加回来\n• 删除设备连登记一起收回，腾出登记上限（席位数的 5 倍）',
    '【按人企业】\n• 新建时选"按人"：每个员工一个身份，一个人几台机器同时在线只占一个席位\n• 员工用企业 IdP 登录一次就进成员名单，IdP 在"身份来源"里配，眼下只接 OIDC\n• 没有 IdP 的公司在成员名单里给每人开账号，本人能改口令；离职就停用',
    '【停用与删除】\n• 停用当场断开这家企业的全部机器，之后一律登录不了；重新启用后名单照旧\n• 停用之后才能删除：共用凭据或成员全部注销，管理账号一并删除，席位记录保留',
];

const router = useRouter();
const toast = useToast();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const isSplit = useMediaQuery('(min-width: 768px)');

const enterprises = ref<Enterprise[]>([]);
const enterpriseEnabled = ref(true);
const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const statusFilter = ref<EnterpriseStatusFilter>('all');
const keyword = ref('');
const filtered = computed(() => statusFilter.value !== 'all' || keyword.value.trim() !== '');

// The chosen organization and its tab live in the address, like the user list's detail dialog.
const detail = useQueryDialog(['org', 'tab']);
const selectedId = detail.openId;
const current = ref<Enterprise | null>(null);
// The tab follows the organization's member mode; one the mode lacks opens its first tab.
const activeTab = computed<EnterpriseTab>(() => {
    const tab = detail.param('tab');
    return (enterpriseTabs(current.value, OWNER_ENTERPRISE_PORTAL.tabs) as string[]).includes(tab) ? tab as EnterpriseTab : defaultEnterpriseTab(current.value);
});
const currentNotFound = ref(false);
const currentError = ref('');

const formMode = ref<'create' | 'edit' | null>(null);
const formSubmitting = ref(false);
const disableOpen = ref(false);
const deleteOpen = ref(false);
const deleteConfirm = ref('');
// The reason the server refused a deletion, shown in the dialog rather than as a toast.
const deleteRefused = ref('');
const processing = ref(false);
const helpIndex = ref<number | null>(null);
// A seat order opened from the header, with this organization already chosen.
const seatOrder = ref<OrderCreatePrefill | null>(null);
const seatOrdering = ref(false);

async function loadEnterprises(refresh = false): Promise<boolean> {
    const request = latestAppRequest.start();
    if (!request.appId) {
        enterprises.value = [];
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (refresh && enterprises.value.length > 0) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
    }
    loadError.value = '';
    try {
        const params: Record<string, string> = { app_id: request.appId };
        if (statusFilter.value !== 'all') params.status = statusFilter.value;
        if (keyword.value.trim()) params.keyword = keyword.value.trim();
        const response = await api.get('/license/enterprises', { params });
        if (!request.isCurrent()) return false;
        enterprises.value = response.data.items || [];
        enterpriseEnabled.value = response.data.enterprise_enabled !== false;
        selectFirst();
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        // The error card or the stale-data banner already says what went wrong; no extra toast.
        loadError.value = getErrorMessage(err, '加载企业失败，请稍后重试');
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

// Desktops always show an organization: without one in the address, the first in the list opens,
// replacing the entry so back still leads where the user came from.
function selectFirst() {
    const first = enterprises.value[0];
    if (!isSplit.value || selectedId.value || !first) return;
    detail.update({ org: first.organization_id });
}

async function loadCurrent() {
    const id = selectedId.value;
    currentNotFound.value = false;
    currentError.value = '';
    if (!id) {
        current.value = null;
        return;
    }
    // The list's copy shows at once while the fresh one loads.
    if (current.value?.organization_id !== id) current.value = enterprises.value.find(item => item.organization_id === id) ?? null;
    try {
        const response = await api.get(`/license/enterprises/${encodeURIComponent(id)}`);
        if (id !== selectedId.value) return;
        current.value = response.data;
    } catch (err: unknown) {
        if (id !== selectedId.value) return;
        if (getErrorStatus(err) === 404 || getErrorStatus(err) === 403) {
            current.value = null;
            currentNotFound.value = true;
        } else if (!current.value) {
            currentError.value = getErrorMessage(err, '企业暂时不可用，请稍后重试');
        }
    }
}

function refreshQuietly() {
    void loadEnterprises(true);
    void loadCurrent();
}

async function refresh() {
    const [loaded] = await Promise.all([loadEnterprises(true), loadCurrent()]);
    if (loaded) toast.success('企业已刷新');
}

const reloadFiltered = useDebounceFn(() => {
    void loadEnterprises();
}, 300);

watch([statusFilter, keyword], () => {
    void reloadFiltered();
});
watch(selectedId, () => {
    void loadCurrent();
});
watch(isSplit, selectFirst);
// Another line's organizations do not belong here: switching lines starts from its list. The first
// line to arrive is no switch, so a copied link keeps its organization.
watch(() => appStore.currentAppId, (_now, before) => {
    if (before && selectedId.value) detail.update({ org: '', tab: '' });
    current.value = null;
    void loadEnterprises();
});

onMounted(() => {
    void loadEnterprises();
    void loadCurrent();
});

function select(id: string) {
    if (id === selectedId.value) return;
    if (isSplit.value) {
        detail.update({ org: id });
    } else {
        detail.open(id);
    }
}

function switchTab(tab: EnterpriseTab) {
    detail.update({ tab: tab === defaultEnterpriseTab(current.value) ? '' : tab });
}

function clearFilters() {
    statusFilter.value = 'all';
    keyword.value = '';
}

async function submitForm(payload: EnterpriseFormPayload) {
    if (formSubmitting.value) return;
    formSubmitting.value = true;
    try {
        if (formMode.value === 'create') {
            const { data } = await api.post('/license/enterprises', { app_id: appStore.currentAppId, ...payload });
            toast.success('已新建企业');
            formMode.value = null;
            await loadEnterprises(true);
            select(data.organization_id);
        } else if (current.value) {
            await api.put(`/license/enterprises/${encodeURIComponent(current.value.organization_id)}`, payload);
            toast.success('已保存');
            formMode.value = null;
            refreshQuietly();
        }
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, formMode.value === 'create' ? '新建企业失败' : '保存失败'));
    } finally {
        formSubmitting.value = false;
    }
}

function openSeatOrder(seatAction: SeatAction) {
    const target = current.value;
    if (!target || !appStore.currentAppId) return;
    seatOrder.value = { appId: appStore.currentAppId, organizationId: target.organization_id, seatAction };
}

async function createSeatOrder(payload: OrderCreatePayload) {
    if (seatOrdering.value) return;
    seatOrdering.value = true;
    try {
        await api.post('/market/orders', payload);
        seatOrder.value = null;
        toast.success('已开单，钱到了在交易订单登记收款');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '开单失败，请稍后重试'));
    } finally {
        seatOrdering.value = false;
    }
}

async function confirmDisable() {
    const target = current.value;
    if (!target || processing.value) return;
    processing.value = true;
    try {
        await api.post(`/license/enterprises/${encodeURIComponent(target.organization_id)}/disable`);
        toast.success('已停用');
        disableOpen.value = false;
        refreshQuietly();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '停用失败'));
    } finally {
        processing.value = false;
    }
}

async function enable() {
    const target = current.value;
    if (!target || processing.value) return;
    processing.value = true;
    try {
        await api.post(`/license/enterprises/${encodeURIComponent(target.organization_id)}/enable`);
        toast.success('已启用');
        refreshQuietly();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '启用失败'));
    } finally {
        processing.value = false;
    }
}

function openDelete() {
    deleteConfirm.value = '';
    deleteRefused.value = '';
    deleteOpen.value = true;
}

async function confirmDelete() {
    const target = current.value;
    if (!target || processing.value || deleteConfirm.value.trim() !== target.name) return;
    processing.value = true;
    deleteRefused.value = '';
    try {
        await api.delete(`/license/enterprises/${encodeURIComponent(target.organization_id)}`, { data: { confirm: target.name } });
        toast.success('已删除');
        deleteOpen.value = false;
        current.value = null;
        if (isSplit.value) {
            detail.update({ org: '', tab: '' });
        } else {
            detail.close();
        }
        void loadEnterprises(true);
    } catch (err: unknown) {
        if (getErrorStatus(err) === 409) {
            deleteRefused.value = getErrorMessage(err, '暂时不能删除');
        } else {
            toast.error(getErrorMessage(err, '删除失败，请稍后再试'));
        }
    } finally {
        processing.value = false;
    }
}

const canCreate = computed(() => Boolean(appStore.currentAppId) && enterpriseEnabled.value);
const showClosedLine = computed(() => !enterpriseEnabled.value && enterprises.value.length === 0 && !filtered.value && !loading.value);
</script>

<template>
    <div data-testid="enterprise-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <EnterpriseToolbar
            :current-app-id="appStore.currentAppId"
            :total="enterprises.length"
            :can-create="canCreate"
            :is-refreshing="isRefreshing"
            @create="formMode = 'create'"
            @refresh="refresh"
            @help="helpIndex = 0"
        />

        <Card v-if="!appStore.currentAppId" class="app-content-panel shadow-none border-muted">
            <CardContent class="p-0">
                <ListEmptyState data-testid="enterprise-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
            </CardContent>
        </Card>
        <Card v-else-if="showClosedLine" class="app-content-panel shadow-none border-muted">
            <CardContent class="p-0">
                <ListEmptyState data-testid="enterprise-line-closed" :icon="Building2" message="这条线还没开企业授权" compact>
                    <Button data-testid="enterprise-open-line-config" variant="outline" size="sm" @click="router.push('/apps/info')">去应用配置开启</Button>
                </ListEmptyState>
            </CardContent>
        </Card>
        <div v-else data-testid="enterprise-layout" class="flex min-h-0 flex-1 gap-4">
            <aside v-if="isSplit || !selectedId" data-testid="enterprise-sidebar-pane" class="flex min-h-0 w-full flex-col md:w-[280px] md:shrink-0">
                <EnterpriseSidebar
                    v-model:status-filter="statusFilter"
                    v-model:keyword="keyword"
                    :enterprises="enterprises"
                    :selected-id="selectedId"
                    :loading="loading"
                    :load-error="loadError"
                    :filtered="filtered"
                    :can-create="canCreate"
                    @select="select"
                    @create="formMode = 'create'"
                    @retry="loadEnterprises()"
                    @clear-filters="clearFilters"
                />
            </aside>
            <EnterpriseDetailPane
                v-if="selectedId"
                :enterprise="current"
                :tab="activeTab"
                :app-id="appStore.currentAppId ?? ''"
                :not-found="currentNotFound"
                :load-error="currentError"
                :show-back="!isSplit"
                @switch-tab="switchTab"
                @back="detail.close"
                @retry="loadCurrent"
                @edit="formMode = 'edit'"
                @renew="openSeatOrder('renew')"
                @add-seats="openSeatOrder('add')"
                @disable="disableOpen = true"
                @enable="enable"
                @delete="openDelete"
                @changed="refreshQuietly"
            />
        </div>
    </div>

    <EnterpriseFormDialog
        :open="formMode !== null"
        :enterprise="formMode === 'edit' ? current : null"
        :submitting="formSubmitting"
        @update:open="value => { if (!value) formMode = null; }"
        @submit="submitForm"
    />

    <OrderCreateDialog
        :open="seatOrder !== null"
        :submitting="seatOrdering"
        :default-app-id="appStore.currentAppId"
        :prefill="seatOrder"
        @update:open="value => { if (!value) seatOrder = null; }"
        @submit="createSeatOrder"
    />

    <ActionConfirmDialog
        v-if="disableOpen && current"
        :open="true"
        title="停用企业"
        :description="current.name"
        :notice="`停用后这家企业在线的 ${current.seats_in_use} ${isPerUser(current) ? '人' : '台机器'}当场断开，之后一律登录不了；重新启用后名单照旧。`"
        notice-short="在线的机器当场断开，启用后名单照旧"
        confirm-text="停用"
        confirm-variant="destructive"
        :icon="Ban"
        icon-class="text-destructive"
        :is-processing="processing"
        data-test-id="enterprise-disable"
        @update:open="value => { if (!value && !processing) disableOpen = false; }"
        @confirm="confirmDisable"
    />

    <ActionConfirmDialog
        v-if="deleteOpen && current"
        :open="true"
        title="删除企业"
        :description="current.name"
        :notice="isPerUser(current)
            ? '成员全部注销，身份来源与企业管理账号一并删除，席位记录保留；删除后不能恢复。'
            : '共用凭据全部注销、企业管理账号一并删除，席位记录保留；删除后不能恢复。'"
        :notice-short="isPerUser(current) ? '成员注销、管理账号删除，不能恢复' : '凭据注销、管理账号删除，不能恢复'"
        confirm-text="删除"
        confirm-variant="destructive"
        :icon="Trash2"
        icon-class="text-destructive"
        :is-processing="processing"
        :confirm-disabled="deleteConfirm.trim() !== current.name"
        data-test-id="enterprise-delete"
        @update:open="value => { if (!value && !processing) deleteOpen = false; }"
        @confirm="confirmDelete"
    >
        <template #body>
            <div class="space-y-1.5">
                <Label for="enterprise-delete-confirm" class="block text-xs font-bold opacity-70">输入企业名确认删除</Label>
                <Input
                    id="enterprise-delete-confirm"
                    v-model="deleteConfirm"
                    data-testid="enterprise-delete-confirm"
                    autocomplete="off"
                    :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]"
                />
                <p v-if="deleteRefused" data-testid="enterprise-delete-refused" class="rounded-md bg-destructive/10 px-3 py-2 text-xs text-destructive">{{ deleteRefused }}</p>
            </div>
        </template>
    </ActionConfirmDialog>

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="企业用户说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
