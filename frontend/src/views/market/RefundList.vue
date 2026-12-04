<script setup lang="ts">
// RefundList: the refund asks waiting on the owner and everything they led to. It is a work
// queue across the owner's lines, so it ignores the line switcher and filters by line itself.
// Buyers ask from the store order page; in-app buyers go through the seller, who starts the
// refund here.
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useDebounceFn } from '@vueuse/core';
import { ChevronLeft, ChevronRight, Inbox, Lightbulb, RefreshCw, Search, SearchX, Undo2 } from 'lucide-vue-next';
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
import { usePermission } from '@/composables/usePermission';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import {
    REFUND_PAGE_SIZE, REFUND_STATUS_GROUPS, type RefundAsk, type RefundCounts, type RefundListResponse, type RefundStatusGroup,
} from '@/types/refund';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import RefundDialog, { type RefundMoneyStep } from './components/RefundDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import RefundRowItem from './components/RefundRowItem.vue';
import { REFUND_LIST_COLUMNS, REFUND_LIST_HEADINGS } from './components/orderListGrid';
import RefundStartDialog from './components/RefundStartDialog.vue';

const HELP_PAGES = [
    '【退款审批】\n• 买家在网店订单页申请，在这里批准或驳回\n• 端内买的单没有买家入口，买家找你后在这里发起\n• 一条申请退整单，钱原路退回付款账户\n• 有新申请和退款失败时，会经告警渠道通知你',
    '【批准与驳回】\n• 批准即提交渠道，要输入订单号确认\n• 驳回要写答复，买家在订单页能看到\n• 买家的申请被驳回满三次，订单页不再给入口\n• 退成后收回权益：卡作废，兑过的扣回',
    '【退款失败】\n• 渠道拒了退款（比如商户余额不足）会转到这里\n• 补足余额后重新提交，沿用原来的退款单号\n• 已在商户后台或线下退了，就标记已退\n• 决定不退就写明理由，转为已驳回',
];

const DEFAULT_STATUS: RefundStatusGroup = 'pending';
const ALL_LINES = 'all';

const toast = useToast();
const appStore = useAppStore();
const route = useRoute();
const router = useRouter();
const { hasAppHeaderActions } = useTeleportTargetAvailability();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const status = ref<RefundStatusGroup>(DEFAULT_STATUS);
const line = ref(ALL_LINES);
const search = ref('');
const query = ref('');
const page = ref(1);
const items = ref<RefundAsk[]>([]);
const total = ref(0);
const counts = ref<RefundCounts>({ pending: 0, failed: 0 });
const loaded = ref(false);
const loading = ref(true);
const loadingVisible = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const selected = ref<RefundAsk | null>(null);
const submitting = ref(false);
const startOpen = ref(false);
const startOrder = ref('');
const starting = ref(false);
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

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / REFUND_PAGE_SIZE)));
const filtered = computed(() => line.value !== ALL_LINES || query.value !== '');
// The segments carry how many asks wait on the owner and how many refunds failed.
const statusOptions = computed(() => REFUND_STATUS_GROUPS.map(option => {
    const count = option.value === 'pending' ? counts.value.pending : option.value === 'failed' ? counts.value.failed : 0;
    return { value: option.value, label: count > 0 ? `${option.label} ${count}` : option.label };
}));
const statusLabel = computed(() => REFUND_STATUS_GROUPS.find(option => option.value === status.value)?.label ?? '');
const emptyMessage = computed(() => status.value === 'pending' ? '没有待审的退款申请' : '没有符合条件的退款申请');
const selectTriggerClass = 'app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:w-36';

// Only the newest request writes: a slow answer to an older filter must not overwrite a newer one.
let listRequest = 0;

async function loadAsks(refresh = false) {
    const request = ++listRequest;
    if (refresh && loaded.value) isRefreshing.value = true;
    else setLoadingState(true);
    try {
        const response = await api.get<RefundListResponse>('/market/refunds', {
            params: {
                status: status.value,
                line: line.value === ALL_LINES ? undefined : line.value,
                q: query.value || undefined,
                page: page.value,
                page_size: REFUND_PAGE_SIZE,
            },
        });
        if (request !== listRequest) return false;
        items.value = response.data.items ?? [];
        total.value = response.data.total ?? 0;
        counts.value = response.data.counts ?? { pending: 0, failed: 0 };
        loaded.value = true;
        loadError.value = '';
        return true;
    } catch (err: unknown) {
        if (request !== listRequest) return false;
        loadError.value = getErrorMessage(err, '退款申请暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequest) {
            setLoadingState(false);
            isRefreshing.value = false;
        }
    }
}

async function refresh() {
    if (await loadAsks(true)) toast.success('退款申请已刷新');
}

const applySearch = useDebounceFn(() => {
    query.value = search.value.trim();
}, 400);

watch(search, () => { void applySearch(); });
watch([status, line, query], () => {
    page.value = 1;
    void loadAsks();
});

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void loadAsks();
}

function clearFilters() {
    line.value = ALL_LINES;
    search.value = '';
    query.value = '';
}

// After a step the dialog shows the ask as it now stands: a refund that failed at the channel
// stays open on its failure instead of closing as if it went through.
async function runStep(request: () => Promise<{ data: RefundAsk }>, done: (ask: RefundAsk) => string) {
    submitting.value = true;
    try {
        const response = await request();
        const ask = response.data;
        if (ask.status === 'Failed') {
            toast.warning('渠道没有退成，看看渠道的答复再处理');
            selected.value = ask;
        } else {
            toast.success(done(ask));
            selected.value = null;
        }
        void loadAsks(true);
    } catch (err: unknown) {
        if (getErrorStatus(err) === 409) {
            toast.warning(getErrorMessage(err, '这一条已经处理过'));
            selected.value = null;
            void loadAsks(true);
        } else {
            toast.error(getErrorMessage(err, '操作失败，请稍后重试'));
        }
    } finally {
        submitting.value = false;
    }
}

function askPath(ask: RefundAsk, step: string) {
    return `/market/refunds/${encodeURIComponent(ask.ask_id)}/${step}`;
}

function moneyStep(step: RefundMoneyStep, verdict: string, confirm: string) {
    const ask = selected.value;
    if (!ask) return;
    const body = step === 'approve' ? { verdict, confirm } : { confirm };
    void runStep(() => api.post(askPath(ask, step), body), done => {
        if (done.status === 'Refunded') return step === 'mark-refunded' ? '已标记为已退' : '已退款';
        return '已提交渠道，等渠道确认';
    });
}

function reject(verdict: string) {
    const ask = selected.value;
    if (ask) void runStep(() => api.post(askPath(ask, 'reject'), { verdict }), () => '已驳回');
}

function decline(verdict: string) {
    const ask = selected.value;
    if (ask) void runStep(() => api.post(askPath(ask, 'decline'), { verdict }), () => '已决定不退');
}

async function start(purchaseId: string, reason: string, confirm: string) {
    starting.value = true;
    try {
        const response = await api.post<RefundAsk>('/market/refunds', { purchase_id: purchaseId, reason, confirm });
        startOpen.value = false;
        const ask = response.data;
        if (ask.status === 'Failed') {
            toast.warning('渠道没有退成，看看渠道的答复再处理');
            selected.value = ask;
        } else if (ask.channel === 'Direct') {
            toast.success('已登记已退，这一单转已退款');
        } else {
            toast.success(ask.status === 'Refunded' ? '已退款' : '已提交渠道，等渠道确认');
        }
        void loadAsks(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '发起退款失败，请稍后重试'));
    } finally {
        starting.value = false;
    }
}

async function openAsk(askId: string) {
    startOpen.value = false;
    const found = items.value.find(item => item.ask_id === askId);
    if (found) {
        selected.value = found;
        return;
    }
    try {
        const response = await api.get<RefundAsk>(`/market/refunds/${encodeURIComponent(askId)}`);
        selected.value = response.data;
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '这条申请暂时打不开'));
    }
}

const { can } = usePermission();
const canWriteRefund = computed(() => can('refund:write'));

function openStart(order = '') {
    if (!canWriteRefund.value) return;
    startOrder.value = order;
    startOpen.value = true;
}

// The order page links here with ?order= to start a refund of that order, or with ?ask= to open
// the ask already under way. The link is used once and dropped from the address.
function takeRouteLink() {
    const order = typeof route.query.order === 'string' ? route.query.order.trim() : '';
    const ask = typeof route.query.ask === 'string' ? route.query.ask.trim() : '';
    if (!order && !ask) return;
    void router.replace({ query: {} });
    if (order) openStart(order);
    else void openAsk(ask);
}

onMounted(() => {
    void appStore.fetchApps();
    void loadAsks();
    takeRouteLink();
});
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <Button v-if="canWriteRefund" data-testid="refunds-start-button" variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" @click="openStart()">
            <Undo2 class="w-3.5 h-3.5 mr-1.5" /> 发起退款
        </Button>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="refunds-header-refresh" label="刷新退款申请" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="退款审批说明">
            <Button data-testid="refunds-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="退款审批说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="refunds-footer-count" class="text-xs text-muted-foreground">
            {{ statusLabel }} <span class="font-bold font-mono tabular-nums text-foreground">{{ total }}</span> 条
        </span>
    </Teleport>

    <div data-testid="refunds-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div data-testid="refunds-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <div class="flex min-w-0 gap-2 sm:min-w-[240px] sm:flex-1">
                <div class="relative min-w-0 flex-1">
                    <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                    <Input
                        id="refund-search"
                        v-model="search"
                        aria-label="搜索退款申请"
                        placeholder="搜索订单号或申请号"
                        class="app-control-panel h-9 pl-9"
                    />
                </div>
                <Button
                    v-if="canWriteRefund"
                    data-testid="refunds-mobile-start-button"
                    variant="outline"
                    size="icon"
                    class="app-control-panel h-9 w-9 shrink-0 sm:hidden"
                    aria-label="发起退款"
                    @click="openStart()"
                >
                    <Undo2 class="w-4 h-4" />
                </Button>
            </div>
            <div class="grid grid-cols-2 gap-2 sm:flex sm:shrink-0 sm:items-center">
                <Label id="refund-status-label" class="sr-only">申请状态</Label>
                <Select v-model="status">
                    <SelectTrigger data-testid="refund-status-select" :class="[selectTriggerClass, 'sm:hidden']" aria-labelledby="refund-status-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem v-for="option in statusOptions" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    v-model="status"
                    :options="statusOptions"
                    ariaLabel="筛选申请状态"
                    test-id="refund-status-filter"
                    option-test-id-prefix="refund-status"
                    class="hidden sm:inline-flex"
                />
                <Label id="refund-line-label" class="sr-only">软件线</Label>
                <Select v-model="line">
                    <SelectTrigger data-testid="refund-line-filter" :class="selectTriggerClass" aria-labelledby="refund-line-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end">
                        <SelectItem :value="ALL_LINES">全部软件线</SelectItem>
                        <SelectItem v-for="app in appStore.apps" :key="app.app_id" :value="app.app_id">{{ app.name }}</SelectItem>
                    </SelectContent>
                </Select>
            </div>
        </div>

        <div data-testid="refunds-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
            <div class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loadingVisible && !loaded" />
                <ListErrorState v-else-if="!loaded && loadError" title="退款申请暂时不可用" :message="loadError" @retry="loadAsks()" />
                <div v-else-if="loaded" class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的退款申请" :message="loadError" @retry="refresh" />
                    <ListEmptyState v-if="items.length === 0 && !filtered" data-testid="refunds-empty" :icon="Inbox" :message="emptyMessage" compact />
                    <ListEmptyState v-else-if="items.length === 0" data-testid="refunds-empty-filtered" :icon="SearchX" message="没有符合条件的退款申请" compact>
                        <Button data-testid="refunds-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader data-test-id="refunds-list-header" :columns="REFUND_LIST_COLUMNS" :headings="REFUND_LIST_HEADINGS" />
                            <div data-testid="refunds-list" class="divide-y">
                                <RefundRowItem v-for="item in items" :key="item.ask_id" :item="item" @open="selected = $event" />
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="font-mono tabular-nums text-muted-foreground">共 {{ total }} 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="refunds-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span class="font-mono tabular-nums">{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="refunds-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <RefundDialog
        :item="selected"
        :submitting="submitting"
        @update:open="open => { if (!open) selected = null; }"
        @money="moneyStep"
        @reject="reject"
        @decline="decline"
    />

    <RefundStartDialog :open="startOpen" :submitting="starting" :initial-order="startOrder" @update:open="startOpen = $event" @start="start" @open-ask="openAsk" />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="退款审批说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
