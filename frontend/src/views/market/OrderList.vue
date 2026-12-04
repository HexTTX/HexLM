<script setup lang="ts">
// OrderList: every order that takes money (store, in-app, console and wholesale) across the
// owner's lines. It ignores the line switcher and filters by line itself. Console orders
// are made here, booked as paid once the money arrives offline, or voided; refunds go through the
// refund page.
import { computed, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { useDebounceFn } from '@vueuse/core';
import { ChevronLeft, ChevronRight, FilePlus2, Inbox, Lightbulb, RefreshCw, Search, SearchX } from 'lucide-vue-next';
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
import { usePermission } from '@/composables/usePermission';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import {
    ORDER_PAGE_SIZE, ORDER_SOURCE_FILTERS, ORDER_STATUS_GROUPS, type Order, type OrderListResponse, type OrderSourceFilter, type OrderStatusGroup,
} from '@/types/order';
import { wholesaleCards } from '@/types/wholesale';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import OrderCreateDialog, { type OrderCreatePayload } from './components/OrderCreateDialog.vue';
import OrderDialog from './components/OrderDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import OrderRowItem from './components/OrderRowItem.vue';
import { ORDER_LIST_COLUMNS, ORDER_LIST_HEADINGS } from './components/orderListGrid';

const HELP_PAGES = [
    '【交易订单】\n• 列网店、端内、后台开单与批发四个入口的单，跨软件线列出\n• 发卡建的零金额单只在卡密管理里看\n• 金额按下单那一刻的价目，之后改价不影响\n• 已履约的单要退款，点"退款"或"登记已退"去退款审批办理',
    '【后台开单】\n• 线下收款的单：开给这条线上的个人身份，或给广告主开企业广告\n• 能开的是商品定价里勾了后台开单的行，金额照价目现算\n• 个人单开单时先试发一遍，发不进去的（比如功能已经买断）当场提示\n• 开单满一天还没登记收款，标"该催收"并告警一次',
    '【登记收款与作废】\n• 钱到了填线下流水号登记，同一个号只能登记一单\n• 登记要输入订单号确认；登记即发放，这一单转已履约\n• 不付了就作废，转已关闭；登记过收款的单不能作废\n• 后台单的钱在线下退回后，到退款审批登记已退，权益照常收回',
];

const ALL_LINES = 'all';

const toast = useToast();
const appStore = useAppStore();
const router = useRouter();
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const status = ref<OrderStatusGroup>('all');
const source = ref<OrderSourceFilter>('all');
const line = ref(ALL_LINES);
const search = ref('');
const query = ref('');
const page = ref(1);
const items = ref<Order[]>([]);
const total = ref(0);
const loaded = ref(false);
const loading = ref(true);
const loadingVisible = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const selected = ref<Order | null>(null);
const submitting = ref(false);
const createOpen = ref(false);
const creating = ref(false);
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

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / ORDER_PAGE_SIZE)));
const filtered = computed(() => status.value !== 'all' || source.value !== 'all' || line.value !== ALL_LINES || query.value !== '');
const selectTriggerClass = 'app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 lg:w-32';

// Only the newest request writes: a slow answer to an older filter must not overwrite a newer one.
let listRequest = 0;

async function loadOrders(refresh = false) {
    const request = ++listRequest;
    if (refresh && loaded.value) isRefreshing.value = true;
    else setLoadingState(true);
    try {
        const response = await api.get<OrderListResponse>('/market/orders', {
            params: {
                status: status.value === 'all' ? undefined : status.value,
                channel: source.value === 'all' ? undefined : source.value,
                line: line.value === ALL_LINES ? undefined : line.value,
                q: query.value || undefined,
                page: page.value,
                page_size: ORDER_PAGE_SIZE,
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
        loadError.value = getErrorMessage(err, '订单暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequest) {
            setLoadingState(false);
            isRefreshing.value = false;
        }
    }
}

async function refresh() {
    if (await loadOrders(true)) toast.success('订单已刷新');
}

const applySearch = useDebounceFn(() => {
    query.value = search.value.trim();
}, 400);

watch(search, () => { void applySearch(); });
watch([status, source, line, query], () => {
    page.value = 1;
    void loadOrders();
});

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void loadOrders();
}

function clearFilters() {
    status.value = 'all';
    source.value = 'all';
    line.value = ALL_LINES;
    search.value = '';
    query.value = '';
}

// Reads one order again after a step, so the dialog shows how it stands now.
async function reloadSelected(purchaseId: string) {
    try {
        const response = await api.get<Order>(`/market/orders/${encodeURIComponent(purchaseId)}`);
        if (selected.value?.purchase_id === purchaseId) selected.value = response.data;
    } catch {
        // The list refresh below still shows the order as it stands.
    }
}

// A step that did not go through keeps the dialog open with the reason: a reference already booked,
// a grant that would not go out, or an order someone else handled first, read again here.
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
        void loadOrders(true);
    }
}

function markPaid(offlineRef: string, confirm: string) {
    const order = selected.value;
    const done = order?.source === 'wholesale'
        ? `已登记收款，铸了 ${wholesaleCards(order)} 张卡，游商在批发订单里取卡号`
        : '已登记收款，这一单已履约';
    void runStep('mark-paid', { offline_ref: offlineRef, confirm }, done, false);
}

function voidOrder() {
    void runStep('void', undefined, '已作废，这一单转已关闭', true);
}

function goRefund() {
    const order = selected.value;
    if (order) void router.push({ path: '/market/refunds', query: { order: order.order_code } });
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

async function create(payload: OrderCreatePayload) {
    creating.value = true;
    try {
        await api.post<Order>('/market/orders', payload);
        createOpen.value = false;
        toast.success('已开单，钱到了再登记收款');
        void loadOrders(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '开单失败，请稍后重试'));
    } finally {
        creating.value = false;
    }
}

const { can } = usePermission();
const canCreateOrder = computed(() => can('pricing:update'));

onMounted(() => {
    void appStore.fetchApps();
    void loadOrders();
});
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <Button v-if="canCreateOrder" data-testid="orders-create-button" variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="createOpen = true">
            <FilePlus2 class="w-3.5 h-3.5 mr-1.5" /> 后台开单
        </Button>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="orders-header-refresh" label="刷新订单" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="交易订单说明">
            <Button data-testid="orders-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="交易订单说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="orders-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold font-mono tabular-nums text-foreground">{{ total }}</span> 条
        </span>
    </Teleport>

    <div data-testid="orders-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div data-testid="orders-toolbar" class="flex flex-col gap-2 lg:flex-row lg:items-center">
            <div class="flex min-w-0 gap-2 lg:min-w-[200px] lg:flex-1">
                <div class="relative min-w-0 flex-1">
                    <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                    <Input
                        id="order-search"
                        v-model="search"
                        aria-label="搜索订单"
                        placeholder="搜索订单号、商户单号或流水号"
                        class="app-control-panel h-9 pl-9"
                    />
                </div>
                <Button
                    v-if="canCreateOrder"
                    data-testid="orders-mobile-create-button"
                    variant="outline"
                    size="icon"
                    class="app-control-panel h-9 w-9 shrink-0 sm:hidden"
                    aria-label="后台开单"
                    @click="createOpen = true"
                >
                    <FilePlus2 class="w-4 h-4" />
                </Button>
            </div>
            <div class="grid grid-cols-3 gap-2 lg:flex lg:shrink-0 lg:items-center">
                <Label id="order-status-label" class="sr-only">订单状态</Label>
                <Select v-model="status">
                    <SelectTrigger data-testid="order-status-select" :class="[selectTriggerClass, 'xl:hidden']" aria-labelledby="order-status-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem v-for="option in ORDER_STATUS_GROUPS" :key="option.value" :value="option.value">
                            {{ option.value === 'all' ? '全部状态' : option.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    v-model="status"
                    :options="ORDER_STATUS_GROUPS"
                    ariaLabel="筛选订单状态"
                    test-id="order-status-filter"
                    option-test-id-prefix="order-status"
                    class="hidden xl:inline-flex"
                />
                <Label id="order-source-label" class="sr-only">入口</Label>
                <Select v-model="source">
                    <SelectTrigger data-testid="order-source-filter" :class="selectTriggerClass" aria-labelledby="order-source-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end">
                        <SelectItem v-for="option in ORDER_SOURCE_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
                <Label id="order-line-label" class="sr-only">软件线</Label>
                <Select v-model="line">
                    <SelectTrigger data-testid="order-line-filter" :class="selectTriggerClass" aria-labelledby="order-line-label">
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
            data-testid="orders-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="orders-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loadingVisible && !loaded" />
                <ListErrorState v-else-if="!loaded && loadError" title="订单暂时不可用" :message="loadError" @retry="loadOrders()" />
                <div v-else-if="loaded" class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的订单" :message="loadError" @retry="refresh" />
                    <ListEmptyState v-if="items.length === 0 && !filtered" data-testid="orders-empty" :icon="Inbox" message="还没有订单" compact />
                    <ListEmptyState v-else-if="items.length === 0" data-testid="orders-empty-filtered" :icon="SearchX" message="没有符合条件的订单" compact>
                        <Button data-testid="orders-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader data-test-id="orders-list-header" :columns="ORDER_LIST_COLUMNS" :headings="ORDER_LIST_HEADINGS" />
                            <div data-testid="orders-list" class="divide-y">
                                <OrderRowItem v-for="item in items" :key="item.purchase_id" :item="item" @open="selected = $event" />
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="font-mono tabular-nums text-muted-foreground">共 {{ total }} 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="orders-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span class="font-mono tabular-nums">{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="orders-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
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
        @refund="goRefund"
        @open-ask="goAsk"
        @open-batch="goBatch"
    />

    <OrderCreateDialog
        :open="createOpen"
        :submitting="creating"
        :default-app-id="appStore.currentAppId"
        @update:open="createOpen = $event"
        @submit="create"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="交易订单说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
