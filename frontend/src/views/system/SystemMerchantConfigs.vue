<script setup lang="ts">
// SystemMerchantConfigs: the 收款配置 tab. The owner's merchant configs grouped by wallet, and below
// them which config each line picks per wallet. Configs belong to the owner, not to a line, so the
// tab does not follow the line switcher.
import { computed, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import { CreditCard, Lightbulb, Plus, PowerOff, RefreshCw, Trash2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { usePermission } from '@/composables/usePermission';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import type { MerchantConfigListResponse, MerchantConfigView, PayRefItem, PayRefListResponse } from '@/types/merchantConfig';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import MerchantConfigRowItem from './MerchantConfigRowItem.vue';
import { MERCHANT_LIST_COLUMNS, MERCHANT_LIST_HEADINGS } from './merchantListGrid';
import SystemPayRefs from './SystemPayRefs.vue';
import { PAY_WALLET_ICONS, groupMerchantConfigs, merchantUpdateBody } from './merchantDisplay';
import { MERCHANT_ADD_PATH, merchantEditPath } from './settingsPaths';

const HELP_PAGES = [
    '【收款配置】\n• 一套配置是一个商户号和它的密钥：微信直连、支付宝直连或云购聚合\n• 配置归你名下，所有软件线共用；线只挑用哪一套\n• 签请求的密钥加密保存，保存后不再显示，更换时重新填写\n• 回调地址不用去渠道后台登记，每笔下单时会带给渠道',
    '【默认与停用】\n• 同一渠道、同一钱包至多一套默认，设新的即取消旧的\n• 停用的配置不能设为默认；停用后挑它的线按默认回落\n• 收过款或被线挑着的配置不能删除，只能停用',
    '【测通】\n• 保存后自动测通一次，结果写在列表那一行，悬浮看时刻与失败原因\n• 之后随时可以在行尾再测\n• 微信选平台证书验签时，保存要先下载证书，下载不成存不下',
    '【各线挑用】\n• 每条线的微信、支付宝各挑一套，改一格立即保存\n• 按默认：先落到直连的默认，没有再落到云购的默认\n• 两样都没有时这种钱包收不了，那一格会标出来',
];

const router = useRouter();
const toast = useToast();
const { can } = usePermission();
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const configs = ref<MerchantConfigView[]>([]);
const loaded = ref(false);
const loading = ref(true);
const isRefreshing = ref(false);
const loadError = ref('');
const payRefs = ref<PayRefItem[]>([]);
const payRefsLoaded = ref(false);
const payRefsError = ref('');
const helpIndex = ref<number | null>(null);

const testingIds = ref<Set<string>>(new Set());
const busyId = ref('');
const disableTarget = ref<MerchantConfigView | null>(null);
const deleteTarget = ref<MerchantConfigView | null>(null);
const processing = ref(false);

const groups = computed(() => groupMerchantConfigs(configs.value));
const canManagePayment = computed(() => can('payment:update'));
const canAdd = computed(() => canManagePayment.value && !loading.value && loaded.value);

// Disabling drops the default mark too, since a disabled config cannot be the default.
const disableNotice = computed(() => {
    const target = disableTarget.value;
    if (!target) return '';
    const base = target.picked_by.length > 0 ? '停用后这些线按默认回落' : '没有线挑它；停用后不再用它收款';
    return target.is_default ? `${base}，它也不再是默认` : base;
});

// Configs and line picks load together; either can fail on its own and keeps its last good copy.
async function load(refresh = false) {
    if (refresh && loaded.value) isRefreshing.value = true;
    else loading.value = true;
    const [configResult, refResult] = await Promise.allSettled([
        api.get<MerchantConfigListResponse>('system/merchant-configs'),
        api.get<PayRefListResponse>('system/pay-refs'),
    ]);
    if (configResult.status === 'fulfilled') {
        configs.value = configResult.value.data?.items ?? [];
        loaded.value = true;
        loadError.value = '';
    } else {
        loadError.value = getErrorMessage(configResult.reason, '加载收款配置失败，请稍后重试');
    }
    if (refResult.status === 'fulfilled') {
        payRefs.value = refResult.value.data?.items ?? [];
        payRefsLoaded.value = true;
        payRefsError.value = '';
    } else {
        payRefsError.value = getErrorMessage(refResult.reason, '加载各线挑用失败，请稍后重试');
    }
    loading.value = false;
    isRefreshing.value = false;
    return configResult.status === 'fulfilled' && refResult.status === 'fulfilled';
}

async function refresh() {
    if (await load(true)) toast.success('收款配置已刷新');
}

onMounted(() => { void load(); });

const openCreate = () => router.push(MERCHANT_ADD_PATH);
const openEdit = (config: MerchantConfigView) => router.push(merchantEditPath(config.merchant_config_id));

const replaceConfig = (next: MerchantConfigView) => {
    configs.value = configs.value.map(item => (item.merchant_config_id === next.merchant_config_id ? next : item));
};

async function runTest(config: MerchantConfigView) {
    const id = config.merchant_config_id;
    if (testingIds.value.has(id)) return;
    testingIds.value = new Set([...testingIds.value, id]);
    try {
        const res = await api.post<MerchantConfigView>(`system/merchant-configs/${encodeURIComponent(id)}/test`);
        replaceConfig(res.data);
        // A failed test is the row's result, not a page error.
        if (res.data.test_status === 'pass') toast.success(`${res.data.name}测通通过`);
        else toast.warning(`${res.data.name}测通失败${res.data.test_message ? `：${res.data.test_message}` : ''}`);
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '测通失败，请稍后重试'));
    } finally {
        const next = new Set(testingIds.value);
        next.delete(id);
        testingIds.value = next;
    }
}

// Status and default changes reach other rows and the line picks, so both reload afterwards.
async function update(config: MerchantConfigView, patch: Parameters<typeof merchantUpdateBody>[1], done: string) {
    busyId.value = config.merchant_config_id;
    try {
        const res = await api.put<MerchantConfigView>(`system/merchant-configs/${encodeURIComponent(config.merchant_config_id)}`, merchantUpdateBody(config, patch));
        replaceConfig(res.data);
        toast.success(done);
        void load(true);
        return true;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '保存失败，请稍后重试'));
        return false;
    } finally {
        busyId.value = '';
    }
}

function toggle(config: MerchantConfigView) {
    if (config.status === 'Enabled') {
        disableTarget.value = config;
        return;
    }
    void update(config, { enabled: true }, `${config.name}已启用`);
}

async function confirmDisable() {
    const target = disableTarget.value;
    if (!target || processing.value) return;
    processing.value = true;
    if (await update(target, { enabled: false, is_default: false }, `${target.name}已停用`)) disableTarget.value = null;
    processing.value = false;
}

function setDefault(config: MerchantConfigView) {
    void update(config, { is_default: true }, `${config.name}已设为默认`);
}

async function confirmDelete() {
    const target = deleteTarget.value;
    if (!target || processing.value) return;
    processing.value = true;
    try {
        await api.delete(`system/merchant-configs/${encodeURIComponent(target.merchant_config_id)}`);
        configs.value = configs.value.filter(item => item.merchant_config_id !== target.merchant_config_id);
        toast.deleted(`${target.name}已删除`);
        deleteTarget.value = null;
        void load(true);
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '删除失败，请稍后重试'));
    } finally {
        processing.value = false;
    }
}

// A new pick changes which lines pick each config, which decides whether it can be deleted.
function payRefSaved(item: PayRefItem) {
    payRefs.value = payRefs.value.map(line => (line.app_id === item.app_id ? item : line));
    void load(true);
}
</script>

<template>
    <div data-testid="system-merchant-configs-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div :ref="scrollbarAlignment.setScrollContainer" data-testid="system-merchant-configs-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="system-merchant-configs-content" class="space-y-3 md:space-y-4">
                <Teleport to="#page-header-actions" defer>
                    <Button
                        v-if="canAdd"
                        data-testid="system-merchant-configs-add-button"
                        variant="outline"
                        size="sm"
                        class="app-control-panel hidden h-8 text-xs sm:inline-flex"
                        @click="openCreate"
                    >
                        <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建
                    </Button>
                </Teleport>

                <CompactDesktopRefreshButton data-testid="merchant-header-refresh" label="刷新收款配置" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
                    <Button
                        data-testid="merchant-refresh-button"
                        variant="outline"
                        size="sm"
                        class="app-control-panel hidden h-8 text-xs sm:inline-flex"
                        :disabled="isRefreshing || loading"
                        @click="refresh"
                    >
                        <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
                    </Button>
                </CompactDesktopRefreshButton>

                <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
                    <HoverTooltip content="收款配置说明">
                        <Button data-testid="merchant-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="收款配置说明" @click="helpIndex = 0">
                            <Lightbulb class="w-4 h-4" />
                        </Button>
                    </HoverTooltip>
                </Teleport>

                <!-- 系统设置 hides header actions on phones, so add sits here. -->
                <div v-if="canAdd && !hasAppFilterActions" class="flex justify-end sm:hidden">
                    <Button data-testid="system-merchant-configs-inline-add-button" size="sm" class="h-8 text-xs" @click="openCreate">
                        <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建
                    </Button>
                </div>

                <ListLoadingState v-if="loading" />
                <ListErrorState v-else-if="!loaded" title="收款配置暂时不可用" :message="loadError" @retry="load()" />
                <template v-else>
                    <StaleDataAlert v-if="loadError" data-testid="merchant-stale" title="当前显示的是上次成功加载的收款配置" :message="loadError" @retry="refresh" />

                    <ListEmptyState v-if="configs.length === 0" data-testid="merchant-empty" :icon="CreditCard" message="还没有收款配置" compact>
                        <Button v-if="canManagePayment" data-testid="merchant-empty-create" variant="outline" size="sm" @click="openCreate">
                            <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建
                        </Button>
                    </ListEmptyState>

                    <template v-else>
                        <Card data-testid="merchant-card" class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-0">
                                <ListColumnHeader data-test-id="merchant-list-header" :columns="MERCHANT_LIST_COLUMNS" :headings="MERCHANT_LIST_HEADINGS" />
                                <div data-testid="merchant-list" class="divide-y">
                                    <section v-for="group in groups" :key="group.wallet" data-testid="merchant-group" :data-wallet="group.wallet" class="divide-y">
                                        <div data-testid="merchant-group-header" class="flex items-center gap-2 bg-muted/15 px-3 py-2 text-xs">
                                            <component :is="PAY_WALLET_ICONS[group.wallet]" class="h-3.5 w-3.5 shrink-0 text-primary" />
                                            <span data-testid="merchant-group-name" class="font-semibold text-foreground">{{ group.label }}</span>
                                            <span data-testid="merchant-group-count" class="font-mono tabular-nums text-muted-foreground">{{ group.items.length }} 套</span>
                                        </div>
                                        <MerchantConfigRowItem
                                            v-for="config in group.items"
                                            :key="config.merchant_config_id"
                                            :config="config"
                                            :testing="testingIds.has(config.merchant_config_id)"
                                            :busy="busyId === config.merchant_config_id"
                                            :readonly="!canManagePayment"
                                            @test="runTest"
                                            @edit="openEdit"
                                            @toggle="toggle"
                                            @set-default="setDefault"
                                            @remove="deleteTarget = $event"
                                        />
                                        <p v-if="group.items.length === 0" data-testid="merchant-group-empty" class="px-3 py-2.5 text-xs text-muted-foreground">
                                            还没有{{ group.label }}收款配置
                                        </p>
                                    </section>
                                </div>
                            </CardContent>
                        </Card>

                        <SystemPayRefs
                            :items="payRefs"
                            :configs="configs"
                            :loaded="payRefsLoaded"
                            :error="payRefsError"
                            :readonly="!canManagePayment"
                            @saved="payRefSaved"
                            @retry="refresh"
                        />
                    </template>
                </template>
            </div>
        </div>

        <ActionConfirmDialog
            :open="disableTarget !== null"
            data-test-id="merchant-disable"
            :icon="PowerOff"
            icon-class="text-warning"
            title="停用收款配置"
            :description="disableTarget ? `停用 ${disableTarget.name}` : ''"
            :notice="disableNotice"
            confirm-text="停用"
            :is-processing="processing"
            @update:open="open => { if (!open && !processing) disableTarget = null; }"
            @confirm="confirmDisable"
        >
            <template v-if="disableTarget && disableTarget.picked_by.length > 0" #body>
                <div data-testid="merchant-disable-lines" class="space-y-1.5">
                    <p class="text-xs text-muted-foreground">正在挑它的线</p>
                    <div class="flex flex-wrap gap-1.5">
                        <Badge
                            v-for="line in disableTarget.picked_by"
                            :key="line.app_id"
                            data-testid="merchant-disable-line"
                            variant="outline"
                            class="h-6 max-w-full border-border/70 px-2 text-xs font-normal text-foreground"
                        >
                            <span class="truncate">{{ line.name }}</span>
                        </Badge>
                    </div>
                </div>
            </template>
        </ActionConfirmDialog>

        <ActionConfirmDialog
            :open="deleteTarget !== null"
            data-test-id="merchant-delete"
            :icon="Trash2"
            icon-class="text-destructive"
            title="删除收款配置"
            :description="deleteTarget ? `删除 ${deleteTarget.name}` : ''"
            notice="没收过款、也没有线挑它，删除后不能恢复"
            confirm-text="删除"
            confirm-variant="destructive"
            :is-processing="processing"
            @update:open="open => { if (!open && !processing) deleteTarget = null; }"
            @confirm="confirmDelete"
        />

        <UserHelpDialog
            v-if="helpIndex !== null"
            :open="true"
            title="收款配置说明"
            :content="HELP_PAGES"
            :paged="true"
            :current-index="helpIndex"
            @update:open="open => { if (!open) helpIndex = null; }"
            @update:current-index="helpIndex = $event"
        />
    </div>
</template>
