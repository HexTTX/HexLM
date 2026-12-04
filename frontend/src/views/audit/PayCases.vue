<script setup lang="ts">
// PayCases: the payment exceptions a person has to look at, found by callbacks, active queries,
// the daily reconciliation and fulfillment, with each merchant config's reconciliation progress
// above them. Cases belong to the owner's merchant configs, so the page ignores the line switcher.
import { computed, onMounted, ref, watch } from 'vue';
import { useDebounceFn, useMediaQuery } from '@vueuse/core';
import { ChevronLeft, ChevronRight, Lightbulb, RefreshCw, Scale, Search, SearchX } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import {
    PAY_CASE_KIND_FILTERS, PAY_CASE_PAGE_SIZE, PAY_CASE_STATUS_FILTERS, type PayCase, type PayCaseListResponse, type ReconProgress,
} from '@/types/payCase';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import PayCaseDialog from './components/PayCaseDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import PayCaseRowItem from './components/PayCaseRowItem.vue';
import { PAY_CASE_LIST_COLUMNS, PAY_CASE_LIST_HEADINGS } from './components/auditListGrids';
import ReconProgressCard from './components/ReconProgressCard.vue';

const HELP_PAGES = [
    '【对账差异】\n• 收款出了要人核对的异常，都记在这里\n• 回调、主动查单、每天对账与发放权益都会记\n• 同一笔、同一种异常只记一条，复跑不会重复\n• 每记一条，都会经告警渠道通知你',
    '【六种差异】\n• 本地缺单：渠道收了钱，本地没有这一单\n• 平台缺单：本地已收款，渠道查无此单\n• 已关已付：单已关闭，渠道又收到了钱\n• 金额不符：两边金额对不上\n• 退款缺记：渠道已退款，本地没记\n• 履约受阻：钱到了，权益多次发不出去',
    '【结案】\n• 核对后写下结论再结案，结了不能重开\n• 结案只记结论，不改这一单的状态\n• 履约受阻、已关已付可直接原路退款，退成自动结案\n• 退款缺记可补记已退：订单转已退款并收回权益',
    '【对账进度】\n• 每天上午 10 点后拉前一天的账单，逐笔比对\n• 没拉到的次日再拉，最多回看 7 天\n• 云购聚合只有结算单，不对账，漏单靠回调与查单',
];

const DEFAULT_STATUS = 'Open';

const toast = useToast();
const { hasAppHeaderActions } = useTeleportTargetAvailability();
const isPhone = useMediaQuery('(max-width: 639px)');
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const status = ref<string>(DEFAULT_STATUS);
const kind = ref('all');
const search = ref('');
const query = ref('');
const page = ref(1);
const items = ref<PayCase[]>([]);
const total = ref(0);
const loaded = ref(false);
const loading = ref(true);
const loadingVisible = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const progress = ref<ReconProgress[]>([]);
const progressError = ref('');
const selected = ref<PayCase | null>(null);
const submitting = ref(false);
const helpIndex = ref<number | null>(null);

let loadingTimer: ReturnType<typeof setTimeout> | null = null;

function setLoadingState(active: boolean) {
    loading.value = active;
    if (loadingTimer) {
        clearSafeTimeout(loadingTimer);
        loadingTimer = null;
    }
    if (!active) {
        loadingVisible.value = false;
        return;
    }
    if (loaded.value) return;
    loadingTimer = setSafeTimeout(() => {
        if (loading.value && !loaded.value) loadingVisible.value = true;
    }, 150);
}

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAY_CASE_PAGE_SIZE)));
const filtered = computed(() => status.value !== DEFAULT_STATUS || kind.value !== 'all' || query.value !== '');
const selectTriggerClass = 'app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:w-32';

// Only the newest request writes: a slow answer to an older filter must not overwrite a newer one.
let listRequest = 0;

async function loadCases(refresh = false) {
    const request = ++listRequest;
    if (refresh && loaded.value) isRefreshing.value = true;
    else setLoadingState(true);
    try {
        const response = await api.get<PayCaseListResponse>('/ledger/pay-cases', {
            params: {
                status: status.value === 'all' ? undefined : status.value,
                kind: kind.value === 'all' ? undefined : kind.value,
                q: query.value || undefined,
                page: page.value,
                page_size: PAY_CASE_PAGE_SIZE,
            },
        });
        if (request !== listRequest) return false;
        items.value = response.data.items ?? [];
        total.value = response.data.total ?? 0;
        loaded.value = true;
        loadError.value = '';
        return true;
    } catch (err: unknown) {
        if (request !== listRequest) return false;
        loadError.value = getErrorMessage(err, '收款差异暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequest) {
            setLoadingState(false);
            isRefreshing.value = false;
        }
    }
}

async function loadProgress() {
    try {
        const response = await api.get<{ items: ReconProgress[] }>('/ledger/recon-runs');
        progress.value = response.data.items ?? [];
        progressError.value = '';
    } catch (err: unknown) {
        progressError.value = getErrorMessage(err, '对账进度暂时读不到');
    }
}

async function refresh() {
    const [listed] = await Promise.all([loadCases(true), loadProgress()]);
    if (listed) toast.success('对账差异已刷新');
}

const applySearch = useDebounceFn(() => {
    query.value = search.value.trim();
}, 400);

watch(search, () => { void applySearch(); });
watch([status, kind, query], () => {
    page.value = 1;
    void loadCases();
});

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void loadCases();
}

function clearFilters() {
    status.value = DEFAULT_STATUS;
    kind.value = 'all';
    search.value = '';
    query.value = '';
}

async function resolve(resolution: string) {
    const target = selected.value;
    if (!target) return;
    submitting.value = true;
    try {
        await api.post(`/ledger/pay-cases/${encodeURIComponent(target.pay_case_id)}/resolve`, { resolution });
        toast.success('已结案');
        selected.value = null;
        void loadCases(true);
    } catch (err: unknown) {
        if (getErrorStatus(err) === 409) {
            toast.warning('这一条已经结案');
            selected.value = null;
            void loadCases(true);
        } else {
            toast.error(getErrorMessage(err, '结案失败，请稍后重试'));
        }
    } finally {
        submitting.value = false;
    }
}

// Refunding from a case goes through the refund page's steps; the case resolves itself once the
// money is back, so a refund still in flight leaves it open.
async function refundStep(request: () => Promise<{ data: { status: string } }>, done: (status: string) => string) {
    submitting.value = true;
    try {
        const response = await request();
        const status = response.data.status;
        if (status === 'Failed') toast.warning('渠道没有退成，到退款审批里看渠道的答复');
        else toast.success(done(status));
        selected.value = null;
        void loadCases(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败，请稍后重试'));
    } finally {
        submitting.value = false;
    }
}

function refund(reason: string, confirm: string) {
    const target = selected.value;
    if (!target) return;
    void refundStep(
        () => api.post('/market/refunds', { pay_case_id: target.pay_case_id, reason, confirm }),
        status => (status === 'Refunded' ? '已原路退款，这条差异已结案' : '已提交渠道，退成后自动结案'),
    );
}

function record(confirm: string) {
    const target = selected.value;
    if (!target) return;
    void refundStep(() => api.post('/market/refunds/recorded', { pay_case_id: target.pay_case_id, confirm }), () => '已补记退款，这条差异已结案');
}

onMounted(() => {
    void loadCases();
    void loadProgress();
});
</script>

<template>
    <CompactDesktopRefreshButton data-testid="pay-cases-header-refresh" label="刷新对账差异" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="对账差异说明">
            <Button data-testid="pay-cases-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="对账差异说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="pay-cases-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold font-mono tabular-nums text-foreground">{{ total }}</span> 条
        </span>
    </Teleport>

    <div data-testid="pay-cases-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div data-testid="pay-cases-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <div class="relative min-w-0 sm:min-w-[240px] sm:flex-1">
                <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                    id="pay-case-search"
                    v-model="search"
                    aria-label="搜索收款差异"
                    :placeholder="isPhone ? '搜索单号或流水号' : '搜索商户单号、平台流水号或本地单号'"
                    class="app-control-panel h-9 pl-9"
                />
            </div>
            <div class="grid grid-cols-2 gap-2 sm:flex sm:shrink-0 sm:items-center">
                <Label id="pay-case-status-label" class="sr-only">结案状态</Label>
                <Select v-model="status">
                    <SelectTrigger data-testid="pay-case-status-select" :class="[selectTriggerClass, 'sm:hidden']" aria-labelledby="pay-case-status-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem v-for="option in PAY_CASE_STATUS_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    v-model="status"
                    :options="PAY_CASE_STATUS_FILTERS"
                    ariaLabel="筛选结案状态"
                    test-id="pay-case-status-filter"
                    option-test-id-prefix="pay-case-status"
                    class="hidden sm:inline-flex"
                />
                <Label id="pay-case-kind-label" class="sr-only">差异种类</Label>
                <Select v-model="kind">
                    <SelectTrigger data-testid="pay-case-kind-filter" :class="selectTriggerClass" aria-labelledby="pay-case-kind-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end">
                        <SelectItem v-for="option in PAY_CASE_KIND_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
            </div>
        </div>

        <div data-testid="pay-cases-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
            <div class="space-y-3 md:space-y-4">
                <ReconProgressCard v-if="progress.length > 0 || progressError" :items="progress" :error="progressError" />

                <ListLoadingState v-if="loadingVisible && !loaded" />
                <ListErrorState v-else-if="!loaded && loadError" title="收款差异暂时不可用" :message="loadError" @retry="loadCases()" />
                <div v-else-if="loaded" class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的收款差异" :message="loadError" @retry="refresh" />
                    <ListEmptyState v-if="items.length === 0 && !filtered" data-testid="pay-cases-empty" :icon="Scale" message="没有要处理的收款差异" compact />
                    <ListEmptyState v-else-if="items.length === 0" data-testid="pay-cases-empty-filtered" :icon="SearchX" message="没有符合条件的差异" compact>
                        <Button data-testid="pay-cases-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader data-test-id="pay-cases-list-header" :columns="PAY_CASE_LIST_COLUMNS" :headings="PAY_CASE_LIST_HEADINGS" />
                            <div data-testid="pay-cases-list" class="divide-y">
                                <PayCaseRowItem v-for="item in items" :key="item.pay_case_id" :item="item" @open="selected = $event" />
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="font-mono tabular-nums text-muted-foreground">共 {{ total }} 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="pay-cases-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span class="font-mono tabular-nums">{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="pay-cases-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <PayCaseDialog :item="selected" :submitting="submitting" @update:open="open => { if (!open) selected = null; }" @resolve="resolve" @refund="refund" @record="record" />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="对账差异说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
