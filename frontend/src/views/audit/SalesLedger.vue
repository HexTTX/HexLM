<script setup lang="ts">
// SalesLedger: every sum of money across the owner's lines, a receipt on the day it
// arrived, a refund on the day it went back and a commission payout on the day it was marked, with
// the totals of the days shown. It ignores the line switcher, filters by line itself, and moves no
// money: a row opens its order read-only, a payout its record on the commission page.
import { computed, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { useDebounceFn, useMediaQuery } from '@vueuse/core';
import { ChevronLeft, ChevronRight, Download, Inbox, Lightbulb, Loader2, RefreshCw, Search, SearchX } from 'lucide-vue-next';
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
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { PAY_CHANNEL_LABELS, type PayChannel } from '@/types/merchantConfig';
import { ORDER_SOURCE_FILTERS, type Order, type OrderSourceFilter } from '@/types/order';
import {
    LEDGER_KIND_FILTERS, LEDGER_MERCHANT_OFFLINE, LEDGER_PAGE_SIZE, shiftMonth,
    type LedgerEntry, type LedgerKindFilter, type LedgerMerchant, type LedgerPage, type LedgerSummary,
} from '@/types/salesLedger';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import OrderDialog from '@/views/market/components/OrderDialog.vue';
import LedgerPeriodCard from './components/LedgerPeriodCard.vue';
import LedgerRangeDialog from './components/LedgerRangeDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import LedgerRowItem from './components/LedgerRowItem.vue';
import { LEDGER_LIST_COLUMNS, LEDGER_LIST_HEADINGS } from './components/auditListGrids';

const HELP_PAGES = [
    '【销售流水】\n• 一笔钱一行：收款记正数，退款与佣金打款记负数\n• 收款按钱到账那一刻落到哪天，退款按钱退回那一刻，佣金按标已打款那一刻\n• 跨软件线列出，零金额的发卡单不进流水\n• 已关闭却被渠道收了钱的单，在对账差异里处理',
    '【合计与筛选】\n• 默认本月，可以按月往前翻，也可以自定起止日期，最长 366 天\n• 顶上的合计跟着期间、软件线、入口与收款渠道走，不跟类型和搜索走\n• 佣金打款不分线，选了软件线、入口或收款渠道就不列\n• 选一套收款配置，合计就是这个商户号这一期该有的数，拿去跟商户后台的账单对',
    '【导出】\n• 导出当前期间与筛选下的全部行，CSV 文件，表格软件可直接打开\n• 一次最多一万行，超了先缩小范围\n• 每次导出都记进操作日志',
];

const ALL = 'all';
const EMPTY_SUMMARY: LedgerSummary = {
    receipt_count: 0, receipt_minor: 0, refund_count: 0, refund_minor: 0, commission_count: 0, commission_minor: 0, net_minor: 0,
};

const toast = useToast();
const appStore = useAppStore();
const router = useRouter();
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();
// The full search hint does not fit a phone-wide box beside the export button.
const isPhone = useMediaQuery('(max-width: 639px)');
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

// The days shown; empty until the server names the current month.
const from = ref('');
const to = ref('');
const thisMonth = ref('');
const kind = ref<LedgerKindFilter>('all');
const source = ref<OrderSourceFilter>('all');
const merchant = ref(ALL);
const line = ref(ALL);
const search = ref('');
const query = ref('');
const page = ref(1);
const items = ref<LedgerEntry[]>([]);
const total = ref(0);
const summary = ref<LedgerSummary>(EMPTY_SUMMARY);
const merchants = ref<LedgerMerchant[]>([]);
const loaded = ref(false);
const loading = ref(true);
const loadingVisible = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const rangeOpen = ref(false);
const exporting = ref(false);
const selected = ref<Order | null>(null);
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

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / LEDGER_PAGE_SIZE)));
const filtered = computed(() => kind.value !== 'all' || source.value !== 'all' || merchant.value !== ALL || line.value !== ALL || query.value !== '');
const selectTriggerClass = 'app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 lg:w-32';

function merchantWords(option: LedgerMerchant): string {
    const channel = PAY_CHANNEL_LABELS[option.pay_channel as PayChannel];
    return channel ? `${option.name}（${channel}）` : option.name;
}

function filterParams() {
    return {
        from: from.value || undefined,
        to: to.value || undefined,
        kind: kind.value === 'all' ? undefined : kind.value,
        source: source.value === 'all' ? undefined : source.value,
        merchant: merchant.value === ALL ? undefined : merchant.value,
        line: line.value === ALL ? undefined : line.value,
        q: query.value || undefined,
    };
}

// Only the newest request writes: a slow answer to an older filter must not overwrite a newer one.
let listRequest = 0;

async function loadLedger(refresh = false) {
    const request = ++listRequest;
    if (refresh && loaded.value) isRefreshing.value = true;
    else setLoadingState(true);
    try {
        const response = await api.get<LedgerPage>('/ledger/sales', { params: { ...filterParams(), page: page.value, page_size: LEDGER_PAGE_SIZE } });
        if (request !== listRequest) return false;
        const data = response.data;
        items.value = data.items ?? [];
        total.value = data.total ?? 0;
        summary.value = data.summary ?? EMPTY_SUMMARY;
        // The first answer names the current month; later ones echo the range asked for.
        if (!from.value) {
            thisMonth.value = data.from;
            from.value = data.from;
            to.value = data.to;
        }
        loaded.value = true;
        loadError.value = '';
        return true;
    } catch (err: unknown) {
        if (request !== listRequest) return false;
        loadError.value = getErrorMessage(err, '销售流水暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequest) {
            setLoadingState(false);
            isRefreshing.value = false;
        }
    }
}

async function loadMerchants() {
    try {
        const response = await api.get<{ items: LedgerMerchant[] }>('/ledger/sales/merchants');
        merchants.value = response.data.items ?? [];
    } catch {
        // The filter still offers every channel and offline.
    }
}

async function refresh() {
    if (await loadLedger(true)) toast.success('销售流水已刷新');
}

const applySearch = useDebounceFn(() => {
    query.value = search.value.trim();
}, 400);

watch(search, () => { void applySearch(); });
watch([kind, source, merchant, line, query], () => {
    page.value = 1;
    void loadLedger();
});

function setRange(nextFrom: string, nextTo: string) {
    from.value = nextFrom;
    to.value = nextTo;
    page.value = 1;
    void loadLedger();
}

function shift(months: number) {
    const next = shiftMonth(from.value, months);
    setRange(next.from, next.to);
}

function backToMonths() {
    const month = shiftMonth(thisMonth.value || `${from.value.slice(0, 7)}-01`, 0);
    setRange(month.from, month.to);
}

function applyRange(nextFrom: string, nextTo: string) {
    rangeOpen.value = false;
    setRange(nextFrom, nextTo);
}

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void loadLedger();
}

function clearFilters() {
    kind.value = 'all';
    source.value = 'all';
    merchant.value = ALL;
    line.value = ALL;
    search.value = '';
    query.value = '';
}

async function openEntry(entry: LedgerEntry) {
    if (entry.kind === 'commission') {
        void router.push({ path: '/agent/ledger', query: { tab: 'payouts', q: entry.payout_ref } });
        return;
    }
    try {
        const response = await api.get<Order>(`/market/orders/${encodeURIComponent(entry.purchase_id)}`);
        selected.value = response.data;
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '这一单暂时打不开'));
    }
}

function goAsk(askId: string) {
    void router.push({ path: '/market/refunds', query: { ask: askId } });
}

// The card page follows the line switcher, so it switches to the order's line first.
function goBatch() {
    const order = selected.value;
    if (!order) return;
    appStore.setCurrentApp(order.app_id);
    void router.push({ path: '/license/cards', query: { batch: order.purchase_id } });
}

// A refused export comes back as bytes too; their JSON carries the reason.
function exportError(err: unknown): string {
    const record = err as { data?: unknown; response?: { data?: unknown } };
    const data = record?.response?.data ?? record?.data;
    // Checked by tag rather than instanceof: the bytes may come from another realm.
    if (Object.prototype.toString.call(data) === '[object ArrayBuffer]') {
        try {
            const parsed = JSON.parse(new TextDecoder().decode(data as ArrayBuffer)) as { error?: string };
            if (parsed.error) return parsed.error;
        } catch {
            // Not JSON: fall back to the general words.
        }
    }
    return getErrorMessage(err, '导出失败，请稍后重试');
}

async function exportLedger() {
    if (exporting.value) return;
    exporting.value = true;
    try {
        const response = await api.get<ArrayBuffer>('/ledger/sales/export', { params: filterParams(), responseType: 'arraybuffer' });
        const url = URL.createObjectURL(new Blob([response.data], { type: 'text/csv;charset=utf-8' }));
        const link = document.createElement('a');
        link.href = url;
        link.download = `销售流水-${from.value}-${to.value}.csv`;
        document.body.appendChild(link);
        link.click();
        link.remove();
        URL.revokeObjectURL(url);
        toast.success('已导出销售流水');
    } catch (err: unknown) {
        toast.error(exportError(err));
    } finally {
        exporting.value = false;
    }
}

onMounted(() => {
    void appStore.fetchApps();
    void loadMerchants();
    void loadLedger();
});
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <Button data-testid="ledger-export-button" variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="exporting || !loaded" @click="exportLedger">
            <Loader2 v-if="exporting" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
            <Download v-else class="w-3.5 h-3.5 mr-1.5" /> 导出
        </Button>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="ledger-header-refresh" label="刷新销售流水" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="销售流水说明">
            <Button data-testid="ledger-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="销售流水说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="ledger-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold font-mono tabular-nums text-foreground">{{ total }}</span> 条
        </span>
    </Teleport>

    <div data-testid="ledger-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div data-testid="ledger-toolbar" class="flex flex-col gap-2 lg:flex-row lg:items-center">
            <div class="flex min-w-0 gap-2 lg:min-w-[200px] lg:flex-1">
                <div class="relative min-w-0 flex-1">
                    <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                    <Input
                        id="ledger-search"
                        v-model="search"
                        aria-label="搜索销售流水"
                        :placeholder="isPhone ? '搜索订单号、流水号或退款单号' : '搜索订单号、商户单号、流水号或退款单号'"
                        class="app-control-panel h-9 pl-9"
                    />
                </div>
                <Button
                    data-testid="ledger-mobile-export-button"
                    variant="outline"
                    size="icon"
                    class="app-control-panel h-9 w-9 shrink-0 sm:hidden"
                    aria-label="导出"
                    :disabled="exporting || !loaded"
                    @click="exportLedger"
                >
                    <Loader2 v-if="exporting" class="w-4 h-4 animate-spin" />
                    <Download v-else class="w-4 h-4" />
                </Button>
            </div>
            <div class="grid grid-cols-2 gap-2 sm:grid-cols-4 lg:flex lg:shrink-0 lg:items-center">
                <Label id="ledger-kind-label" class="sr-only">类型</Label>
                <Select v-model="kind">
                    <SelectTrigger data-testid="ledger-kind-select" :class="[selectTriggerClass, 'xl:hidden']" aria-labelledby="ledger-kind-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem v-for="option in LEDGER_KIND_FILTERS" :key="option.value" :value="option.value">
                            {{ option.value === 'all' ? '全部类型' : option.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    v-model="kind"
                    :options="LEDGER_KIND_FILTERS"
                    ariaLabel="筛选流水类型"
                    test-id="ledger-kind-filter"
                    option-test-id-prefix="ledger-kind"
                    class="hidden xl:inline-flex"
                />
                <Label id="ledger-source-label" class="sr-only">入口</Label>
                <Select v-model="source">
                    <SelectTrigger data-testid="ledger-source-filter" :class="selectTriggerClass" aria-labelledby="ledger-source-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end">
                        <SelectItem v-for="option in ORDER_SOURCE_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
                <Label id="ledger-merchant-label" class="sr-only">收款渠道</Label>
                <Select v-model="merchant">
                    <SelectTrigger data-testid="ledger-merchant-filter" :class="selectTriggerClass" aria-labelledby="ledger-merchant-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end">
                        <SelectItem :value="ALL">全部渠道</SelectItem>
                        <SelectItem v-for="option in merchants" :key="option.merchant_config_id" :value="option.merchant_config_id">{{ merchantWords(option) }}</SelectItem>
                        <SelectItem :value="LEDGER_MERCHANT_OFFLINE">线下</SelectItem>
                    </SelectContent>
                </Select>
                <Label id="ledger-line-label" class="sr-only">软件线</Label>
                <Select v-model="line">
                    <SelectTrigger data-testid="ledger-line-filter" :class="selectTriggerClass" aria-labelledby="ledger-line-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end">
                        <SelectItem :value="ALL">全部软件线</SelectItem>
                        <SelectItem v-for="app in appStore.apps" :key="app.app_id" :value="app.app_id">{{ app.name }}</SelectItem>
                    </SelectContent>
                </Select>
            </div>
        </div>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="ledger-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="ledger-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loadingVisible && !loaded" />
                <ListErrorState v-else-if="!loaded && loadError" title="销售流水暂时不可用" :message="loadError" @retry="loadLedger()" />
                <template v-else-if="loaded">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的销售流水" :message="loadError" @retry="refresh" />
                    <LedgerPeriodCard
                        :from="from"
                        :to="to"
                        :this-month="thisMonth"
                        :summary="summary"
                        @shift="shift"
                        @custom="rangeOpen = true"
                        @monthly="backToMonths"
                    />
                    <ListEmptyState v-if="items.length === 0 && !filtered" data-testid="ledger-empty" :icon="Inbox" message="这一期没有收款与退款" compact />
                    <ListEmptyState v-else-if="items.length === 0" data-testid="ledger-empty-filtered" :icon="SearchX" message="没有符合条件的流水" compact>
                        <Button data-testid="ledger-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader data-test-id="ledger-list-header" :columns="LEDGER_LIST_COLUMNS" :headings="LEDGER_LIST_HEADINGS" />
                            <div data-testid="ledger-list" class="divide-y">
                                <LedgerRowItem
                                    v-for="item in items"
                                    :key="`${item.kind}-${item.ask_id || item.purchase_id || `${item.payout_ref}-${item.at}`}`"
                                    :item="item"
                                    @open="openEntry"
                                />
                            </div>
                        </CardContent>
                    </Card>
                </template>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="font-mono tabular-nums text-muted-foreground">共 {{ total }} 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="ledger-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span class="font-mono tabular-nums">{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="ledger-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <OrderDialog
        :item="selected"
        :submitting="false"
        readonly
        @update:open="open => { if (!open) selected = null; }"
        @open-ask="goAsk"
        @open-batch="goBatch"
    />

    <LedgerRangeDialog :open="rangeOpen" :from="from" :to="to" @update:open="rangeOpen = $event" @apply="applyRange" />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="销售流水说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
