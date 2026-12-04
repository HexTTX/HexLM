<script setup lang="ts">
// AgentWholesale: the owner's wholesale. The first tab lists wholesale orders across
// lines, opens new ones and hands each to the order dialog, where it is booked as paid, minting its
// cards, or voided; the second lists every time a wholesaler fetched card numbers. It ignores the
// line switcher.
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useDebounceFn } from '@vueuse/core';
import { ChevronLeft, ChevronRight, KeyRound, Lightbulb, PackagePlus, RefreshCw, Search, SearchX, Truck } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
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
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import { compactTabsListClass, compactTabsTriggerClass } from '@/layout/pageActions';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import type { Order } from '@/types/order';
import {
    WHOLESALE_PAGE_SIZE, WHOLESALE_STATUS_FILTERS, wholesaleCards, type WholesaleCreatePayload, type WholesaleFetch, type WholesaleFetchListResponse,
    type WholesaleOrder, type WholesaleOrderListResponse, type WholesaleStatusFilter, type WholesaleTab,
} from '@/types/wholesale';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import OrderDialog from '@/views/market/components/OrderDialog.vue';
import WholesaleCreateDialog from './components/WholesaleCreateDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import {
    WHOLESALE_FETCH_COLUMNS, WHOLESALE_FETCH_HEADINGS, WHOLESALE_ORDER_COLUMNS, WHOLESALE_ORDER_HEADINGS,
} from './components/agentListGrids';
import WholesaleFetchRow from './components/WholesaleFetchRow.vue';
import WholesaleOrderRow from './components/WholesaleOrderRow.vue';

const HELP_PAGES = [
    '【批发订单】\n• 给批发型游商开的整批进卡单，跨软件线列出\n• 只有正常状态、设了批发折扣的批发型能开，线要授权给他\n• 单价是行价乘他的折扣，开单那一刻落定',
    '【登记收款与作废】\n• 钱到了填线下流水号登记，输入订单号确认；登记即铸卡，这一单转已履约\n• 不付了就作废；登记过收款的批发单不能退\n• 卡出了问题，到卡密管理吊销还没卖出去的卡',
    '【取卡记录】\n• 游商在批发订单里取卡号，每取一次记一行，不记卡号\n• 只给还能兑换的卡；卡没兑掉之前可以反复取\n• 点一行打开卡密管理里那一批',
];

const ALL_LINES = 'all';

const toast = useToast();
const appStore = useAppStore();
const route = useRoute();
const router = useRouter();
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const tab = ref<WholesaleTab>(route.query.tab === 'fetches' ? 'fetches' : 'orders');
const status = ref<WholesaleStatusFilter>('all');
const line = ref(ALL_LINES);
const search = ref('');
const query = ref('');
const page = ref(1);
const orders = ref<WholesaleOrder[]>([]);
const fetches = ref<WholesaleFetch[]>([]);
const totalTabs = ref<Record<WholesaleTab, number>>({ orders: 0, fetches: 0 });
const loadedTabs = ref<Record<WholesaleTab, boolean>>({ orders: false, fetches: false });
const loadingTabs = ref<Record<WholesaleTab, boolean>>({ orders: false, fetches: false });
const loadingVisibleTabs = ref<Record<WholesaleTab, boolean>>({ orders: false, fetches: false });
const errorTabs = ref<Record<WholesaleTab, string>>({ orders: '', fetches: '' });
const isRefreshing = ref(false);
const selected = ref<Order | null>(null);
const submitting = ref(false);
const createOpen = ref(false);
const creating = ref(false);
const helpIndex = ref<number | null>(null);

const loadingTimers: Record<WholesaleTab, ReturnType<typeof setTimeout> | null> = { orders: null, fetches: null };

function setTabLoadingState(target: WholesaleTab, active: boolean) {
    loadingTabs.value[target] = active;
    if (loadingTimers[target]) {
        clearSafeTimeout(loadingTimers[target]);
        loadingTimers[target] = null;
    }
    if (!active) {
        loadingVisibleTabs.value[target] = false;
        return;
    }
    if (loadedTabs.value[target]) return;
    loadingTimers[target] = setSafeTimeout(() => {
        if (loadingTabs.value[target] && !loadedTabs.value[target]) {
            loadingVisibleTabs.value[target] = true;
        }
    }, 150);
}

const total = computed(() => totalTabs.value[tab.value]);
const loaded = computed(() => loadedTabs.value[tab.value]);
const loading = computed(() => loadingTabs.value[tab.value]);
const loadingVisible = computed(() => loadingVisibleTabs.value[tab.value]);
const loadError = computed(() => errorTabs.value[tab.value]);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / WHOLESALE_PAGE_SIZE)));
const filtered = computed(() => (tab.value === 'orders' && status.value !== 'all') || line.value !== ALL_LINES || query.value !== '');
const empty = computed(() => (tab.value === 'orders' ? orders.value.length === 0 : fetches.value.length === 0));
const selectTriggerClass = 'app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:w-32';

// Only the newest request per tab writes: a slow answer to an older filter must not overwrite a newer one.
const listRequests: Record<WholesaleTab, number> = { orders: 0, fetches: 0 };

async function load(refresh = false, target: WholesaleTab = tab.value) {
    const request = ++listRequests[target];
    if (refresh && loadedTabs.value[target]) isRefreshing.value = true;
    else setTabLoadingState(target, true);
    const params = {
        line: line.value === ALL_LINES ? undefined : line.value,
        q: query.value || undefined,
        page: page.value,
        page_size: WHOLESALE_PAGE_SIZE,
    };
    try {
        if (target === 'orders') {
            const response = await api.get<WholesaleOrderListResponse>('/agents/wholesale', {
                params: { ...params, status: status.value === 'all' ? undefined : status.value },
            });
            if (request !== listRequests[target]) return false;
            orders.value = response.data.items ?? [];
            totalTabs.value.orders = response.data.total ?? 0;
        } else {
            const response = await api.get<WholesaleFetchListResponse>('/agents/wholesale/fetches', { params });
            if (request !== listRequests[target]) return false;
            fetches.value = response.data.items ?? [];
            totalTabs.value.fetches = response.data.total ?? 0;
        }
        loadedTabs.value[target] = true;
        errorTabs.value[target] = '';
        return true;
    } catch (err: unknown) {
        if (request !== listRequests[target]) return false;
        errorTabs.value[target] = getErrorMessage(err, target === 'orders' ? '批发单暂时读不到，请稍后再试' : '取卡记录暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequests[target]) {
            setTabLoadingState(target, false);
            isRefreshing.value = false;
        }
    }
}

async function refresh() {
    if (await load(true)) toast.success(tab.value === 'orders' ? '批发单已刷新' : '取卡记录已刷新');
}

const applySearch = useDebounceFn(() => {
    query.value = search.value.trim();
}, 400);

watch(search, () => { void applySearch(); });
watch([status, line, query], () => {
    page.value = 1;
    void load();
});
// Each tab keeps its own list; switching stays instant once loaded and keeps the tab in the address.
watch(tab, value => {
    search.value = query.value = '';
    status.value = 'all';
    line.value = ALL_LINES;
    page.value = 1;
    void router.replace({ query: value === 'fetches' ? { tab: 'fetches' } : {} });
    void load(loadedTabs.value[value], value);
});

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void load();
}

function clearFilters() {
    status.value = 'all';
    line.value = ALL_LINES;
    search.value = '';
    query.value = '';
}

async function reloadSelected(purchaseId: string) {
    try {
        const response = await api.get<Order>(`/market/orders/${encodeURIComponent(purchaseId)}`);
        if (selected.value?.purchase_id === purchaseId) selected.value = response.data;
    } catch {
        // The list refresh below still shows the order as it stands.
    }
}

// A step that did not go through keeps the dialog open with the reason; an order someone else
// handled first is read again.
async function runStep(path: string, body: Record<string, string> | undefined, done: string, close: boolean) {
    const order = selected.value;
    if (!order) return;
    submitting.value = true;
    try {
        const response = await api.post<Order>(`/market/orders/${encodeURIComponent(order.purchase_id)}/${path}`, body);
        toast.success(done);
        selected.value = close ? null : response.data;
    } catch (err: unknown) {
        if (getErrorStatus(err) === 409) {
            toast.warning(getErrorMessage(err, '这一单已经处理过，请刷新后再看'));
            void reloadSelected(order.purchase_id);
        } else {
            toast.error(getErrorMessage(err, '操作失败，请稍后重试'));
        }
    } finally {
        submitting.value = false;
        void load(true);
    }
}

function markPaid(offlineRef: string, confirm: string) {
    const order = selected.value;
    const cards = order ? wholesaleCards(order) : 0;
    void runStep('mark-paid', { offline_ref: offlineRef, confirm }, `已登记收款，铸了 ${cards} 张卡，游商在批发订单里取卡号`, false);
}

function voidOrder() {
    void runStep('void', undefined, '已作废，这张批发单转已关闭', true);
}

// The card page follows the line switcher, so it switches to the batch's line first.
function openBatch(appId: string, purchaseId: string) {
    appStore.setCurrentApp(appId);
    void router.push({ path: '/license/cards', query: { batch: purchaseId } });
}

async function create(payload: WholesaleCreatePayload) {
    creating.value = true;
    try {
        await api.post<WholesaleOrder>('/agents/wholesale', payload);
        createOpen.value = false;
        toast.success('已开批发单，钱到了再登记收款');
        if (tab.value === 'orders') void load(true);
        else tab.value = 'orders';
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '开单失败，请稍后重试'));
    } finally {
        creating.value = false;
    }
}

onMounted(() => {
    void appStore.fetchApps();
    void load();
});
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <Button data-testid="wholesale-create-button" variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="createOpen = true">
            <PackagePlus class="w-3.5 h-3.5 mr-1.5" /> 开批发单
        </Button>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="wholesale-header-refresh" label="刷新" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="批发进卡说明">
            <Button data-testid="wholesale-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="批发进卡说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="wholesale-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold font-mono tabular-nums text-foreground">{{ total }}</span> 条
        </span>
    </Teleport>

    <div data-testid="wholesale-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <!-- The tabs open the toolbar row, as on the other two-tab pages; phones put them on a row above. -->
        <div data-testid="wholesale-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <Tabs v-model="tab">
                <TabsList data-testid="wholesale-tabs" :class="['app-control-panel sm:inline-flex sm:w-auto', compactTabsListClass(), 'sm:h-9']">
                    <TabsTrigger value="orders" data-testid="wholesale-tab-orders" :class="compactTabsTriggerClass">批发订单</TabsTrigger>
                    <TabsTrigger value="fetches" data-testid="wholesale-tab-fetches" :class="compactTabsTriggerClass">取卡记录</TabsTrigger>
                </TabsList>
            </Tabs>
            <div class="flex min-w-0 gap-2 sm:min-w-[200px] sm:flex-1">
                <div class="relative min-w-0 flex-1">
                    <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                    <Input
                        id="wholesale-search"
                        v-model="search"
                        data-testid="wholesale-search"
                        :aria-label="tab === 'orders' ? '搜索批发单' : '搜索取卡记录'"
                        :placeholder="tab === 'orders' ? '搜索订单号、流水号或游商' : '搜索游商或订单号'"
                        class="app-control-panel h-9 pl-9"
                    />
                </div>
                <Button
                    data-testid="wholesale-mobile-create-button"
                    size="icon"
                    class="h-9 w-9 shrink-0 sm:hidden"
                    aria-label="开批发单"
                    @click="createOpen = true"
                >
                    <PackagePlus class="w-4 h-4" />
                </Button>
            </div>
            <div class="grid gap-2 sm:flex sm:shrink-0 sm:items-center" :class="tab === 'orders' ? 'grid-cols-2' : 'grid-cols-1'">
                <template v-if="tab === 'orders'">
                    <Label id="wholesale-status-label" class="sr-only">状态</Label>
                    <Select v-model="status">
                        <SelectTrigger data-testid="wholesale-status-filter" :class="selectTriggerClass" aria-labelledby="wholesale-status-label">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem v-for="option in WHOLESALE_STATUS_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                        </SelectContent>
                    </Select>
                </template>
                <Label id="wholesale-line-label" class="sr-only">软件线</Label>
                <Select v-model="line">
                    <SelectTrigger data-testid="wholesale-line-filter" :class="selectTriggerClass" aria-labelledby="wholesale-line-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end">
                        <SelectItem :value="ALL_LINES">全部软件线</SelectItem>
                        <SelectItem v-for="app in appStore.apps" :key="app.app_id" :value="app.app_id">{{ app.name }}</SelectItem>
                    </SelectContent>
                </Select>
            </div>
        </div>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="wholesale-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="wholesale-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loadingVisible && !loaded" />
                <ListErrorState
                    v-else-if="!loaded && loadError"
                    :title="tab === 'orders' ? '批发单暂时不可用' : '取卡记录暂时不可用'"
                    :message="loadError"
                    @retry="load()"
                />
                <div v-else-if="loaded" class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的内容" :message="loadError" @retry="refresh" />
                    <template v-if="empty && !filtered">
                        <ListEmptyState v-if="tab === 'orders'" data-testid="wholesale-empty" :icon="Truck" message="还没有批发单" compact>
                            <Button data-testid="wholesale-empty-create" size="sm" @click="createOpen = true"><PackagePlus class="w-3.5 h-3.5 mr-1.5" /> 开批发单</Button>
                        </ListEmptyState>
                        <ListEmptyState v-else data-testid="wholesale-fetches-empty" :icon="KeyRound" message="还没有取卡记录" description="游商在批发订单里取卡号后，会记在这里" compact />
                    </template>
                    <ListEmptyState v-else-if="empty" data-testid="wholesale-empty-filtered" :icon="SearchX" :message="tab === 'orders' ? '没有符合条件的批发单' : '没有符合条件的取卡记录'" compact>
                        <Button data-testid="wholesale-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader v-if="tab === 'orders'" data-test-id="wholesale-list-header" :columns="WHOLESALE_ORDER_COLUMNS" :headings="WHOLESALE_ORDER_HEADINGS" />
                            <ListColumnHeader v-else data-test-id="wholesale-fetch-header" :columns="WHOLESALE_FETCH_COLUMNS" :headings="WHOLESALE_FETCH_HEADINGS" />
                            <div v-if="tab === 'orders'" data-testid="wholesale-list" class="divide-y">
                                <WholesaleOrderRow v-for="item in orders" :key="item.purchase_id" :item="item" @open="selected = $event" />
                            </div>
                            <div v-else data-testid="wholesale-fetch-list" class="divide-y">
                                <WholesaleFetchRow v-for="item in fetches" :key="item.id" :item="item" @open="openBatch(item.app_id, item.purchase_id)" />
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="font-mono tabular-nums text-muted-foreground">共 {{ total }} 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="wholesale-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span class="font-mono tabular-nums">{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="wholesale-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <OrderDialog
        :item="selected"
        :submitting="submitting"
        @update:open="open => { if (!open) selected = null; }"
        @void="voidOrder"
        @mark-paid="markPaid"
        @open-batch="selected && openBatch(selected.app_id, selected.purchase_id)"
    />

    <WholesaleCreateDialog :open="createOpen" :submitting="creating" @update:open="createOpen = $event" @submit="create" />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="批发进卡说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
