<script setup lang="ts">
// AgentCommissions: the owner's commissions. The payout queue holds what each agent is
// owed this month and marks it paid with the transfer's reference; the commission list reads every
// commission by the clock and opens its order read-only; the payout records list every mark. It
// ignores the line switcher.
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useDebounceFn, useMediaQuery } from '@vueuse/core';
import { ChevronLeft, ChevronRight, HandCoins, Lightbulb, ReceiptText, RefreshCw, Search, SearchX, Wallet } from 'lucide-vue-next';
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
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import { compactTabsListClass, compactTabsTriggerClass } from '@/layout/pageActions';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import type { Agent, AgentListResponse } from '@/types/agent';
import {
    COMMISSION_PAGE_SIZE, COMMISSION_STATUS_FILTERS, commissionFen,
    type CommissionListResponse, type CommissionStatusFilter, type CommissionTab, type CommissionView, type PayoutDue,
    type PayoutQueueResponse, type PayoutRecord, type PayoutRecordListResponse,
} from '@/types/commission';
import type { Order } from '@/types/order';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import OrderDialog from '@/views/market/components/OrderDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import CommissionRow from './components/CommissionRow.vue';
import {
    COMMISSION_COLUMNS, COMMISSION_HEADINGS, PAYOUT_DUE_COLUMNS, PAYOUT_DUE_HEADINGS, PAYOUT_RECORD_COLUMNS, PAYOUT_RECORD_HEADINGS,
} from './components/agentListGrids';
import PayoutDueRow from './components/PayoutDueRow.vue';
import PayoutMarkDialog from './components/PayoutMarkDialog.vue';
import PayoutRecordRow from './components/PayoutRecordRow.vue';

const HELP_PAGES = [
    '【佣金怎么来】\n• 记给游商的网店单与端内单转已履约时，按级差给链上各级各记一条\n• 卖出的游商拿自己的费率，上级拿跟直属下级的差额\n• 停用或删掉的游商不记，他那一份留在你这里',
    '【锁定与可结】\n• 记下来先锁定，从履约起过了保护期才转可结\n• 保护期里原单退款，佣金直接冲销\n• 已经打了款的单再退款，记一条负数的扣回，下一笔里扣掉',
    '【打款】\n• 每月初把上月底之前转可结、还没打的按游商汇成一笔，上个月没标的并在里面\n• 线下打完款，在打款队列里填流水号标已打款，标了不能撤\n• 每标一次记一行打款记录，销售流水里也记一行负数',
];

const ALL = 'all';
const TABS: ReadonlyArray<{ value: CommissionTab; label: string }> = [
    { value: 'commissions', label: '佣金明细' },
    { value: 'queue', label: '打款队列' },
    { value: 'payouts', label: '打款记录' },
];

const toast = useToast();
const appStore = useAppStore();
const route = useRoute();
const router = useRouter();
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();
const isPhone = useMediaQuery('(max-width: 639px)');
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

function tabFrom(value: unknown): CommissionTab {
    return value === 'queue' || value === 'payouts' ? value : 'commissions';
}

const tab = ref<CommissionTab>(tabFrom(route.query.tab));
const initialQuery = typeof route.query.q === 'string' ? route.query.q : '';
const status = ref<CommissionStatusFilter>('all');
const agent = ref(ALL);
const line = ref(ALL);
const search = ref(initialQuery);
const query = ref(initialQuery);
const page = ref(1);
const dues = ref<PayoutDue[]>([]);
const cutoff = ref('');
const commissions = ref<CommissionView[]>([]);
const payouts = ref<PayoutRecord[]>([]);
const totalTabs = ref<Record<CommissionTab, number>>({ queue: 0, commissions: 0, payouts: 0 });
const loadedTabs = ref<Record<CommissionTab, boolean>>({ queue: false, commissions: false, payouts: false });
const loadingTabs = ref<Record<CommissionTab, boolean>>({ queue: false, commissions: false, payouts: false });
const loadingVisibleTabs = ref<Record<CommissionTab, boolean>>({ queue: false, commissions: false, payouts: false });
const errorTabs = ref<Record<CommissionTab, string>>({ queue: '', commissions: '', payouts: '' });
const agents = ref<Agent[]>([]);
const isRefreshing = ref(false);
const marking = ref<PayoutDue | null>(null);
const submitting = ref(false);
const selected = ref<Order | null>(null);
const helpIndex = ref<number | null>(null);

const loadingTimers: Record<CommissionTab, ReturnType<typeof setTimeout> | null> = { queue: null, commissions: null, payouts: null };

function setTabLoadingState(target: CommissionTab, active: boolean) {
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

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / COMMISSION_PAGE_SIZE)));
const filtered = computed(() => query.value !== '' || (tab.value === 'commissions' && (status.value !== 'all' || agent.value !== ALL || line.value !== ALL)));
const empty = computed(() => {
    if (tab.value === 'queue') return dues.value.length === 0;
    return tab.value === 'commissions' ? commissions.value.length === 0 : payouts.value.length === 0;
});
const dueTotal = computed(() => dues.value.reduce((sum, item) => sum + item.amount_minor, 0));
// The cutoff as the owner reads it; a phone gets the date alone.
const cutoffWords = computed(() => {
    if (!cutoff.value) return '';
    const day = formatDateTime(cutoff.value, 'date');
    return isPhone.value ? `截至 ${day.slice(5)} 零点转可结的，按游商各一笔` : `截至 ${day} 零点转可结的佣金，按游商各一笔；上个月没标的并在里面`;
});
const selectTriggerClass = 'app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:w-32';

// Only the newest request per tab writes: a slow answer to an older filter must not overwrite a newer one.
const listRequests: Record<CommissionTab, number> = { queue: 0, commissions: 0, payouts: 0 };

async function load(refresh = false, target: CommissionTab = tab.value) {
    const request = ++listRequests[target];
    if (refresh && loadedTabs.value[target]) isRefreshing.value = true;
    else setTabLoadingState(target, true);
    try {
        if (target === 'queue') {
            const response = await api.get<PayoutQueueResponse>('/agents/commissions/queue');
            if (request !== listRequests[target]) return false;
            dues.value = response.data.items ?? [];
            cutoff.value = response.data.cutoff ?? '';
            totalTabs.value.queue = dues.value.length;
        } else if (target === 'commissions') {
            const response = await api.get<CommissionListResponse>('/agents/commissions', {
                params: {
                    status: status.value === 'all' ? undefined : status.value,
                    agent: agent.value === ALL ? undefined : agent.value,
                    line: line.value === ALL ? undefined : line.value,
                    q: query.value || undefined,
                    page: page.value,
                    page_size: COMMISSION_PAGE_SIZE,
                },
            });
            if (request !== listRequests[target]) return false;
            commissions.value = response.data.items ?? [];
            totalTabs.value.commissions = response.data.total ?? 0;
        } else {
            const response = await api.get<PayoutRecordListResponse>('/agents/commissions/payouts', {
                params: { q: query.value || undefined, page: page.value, page_size: COMMISSION_PAGE_SIZE },
            });
            if (request !== listRequests[target]) return false;
            payouts.value = response.data.items ?? [];
            totalTabs.value.payouts = response.data.total ?? 0;
        }
        loadedTabs.value[target] = true;
        errorTabs.value[target] = '';
        return true;
    } catch (err: unknown) {
        if (request !== listRequests[target]) return false;
        errorTabs.value[target] = getErrorMessage(err, '佣金暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequests[target]) {
            setTabLoadingState(target, false);
            isRefreshing.value = false;
        }
    }
}

async function loadAgents() {
    try {
        const response = await api.get<AgentListResponse>('/agents');
        agents.value = response.data.items ?? [];
    } catch {
        // The agent filter still offers every agent.
    }
}

async function refresh() {
    if (await load(true)) toast.success('佣金已刷新');
}

const applySearch = useDebounceFn(() => {
    query.value = search.value.trim();
}, 400);

watch(search, () => { void applySearch(); });
watch([status, agent, line, query], () => {
    page.value = 1;
    void load();
});

// Each tab keeps its own list and keeps itself and its search in the address; a search handed over
// from another tab or page comes along.
function switchTab(value: CommissionTab, keyword = '') {
    if (value === tab.value && keyword === query.value) return;
    tab.value = value;
    search.value = query.value = keyword;
    status.value = 'all';
    agent.value = line.value = ALL;
    page.value = 1;
    const nextQuery: Record<string, string> = {};
    if (value !== 'commissions') nextQuery.tab = value;
    if (keyword) nextQuery.q = keyword;
    void router.replace({ query: nextQuery });
    void load(loadedTabs.value[value], value);
}

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void load();
}

function clearFilters() {
    status.value = 'all';
    agent.value = line.value = ALL;
    search.value = query.value = '';
}

async function markPaid(payoutRef: string) {
    const due = marking.value;
    if (!due) return;
    submitting.value = true;
    try {
        await api.post('/agents/commissions/payouts', {
            agent_id: due.agent_id, payout_ref: payoutRef, count: due.count, amount_minor: due.amount_minor,
        });
        toast.success('已标打款');
        marking.value = null;
    } catch (err: unknown) {
        if (getErrorStatus(err) === 409 || getErrorStatus(err) === 404) {
            toast.warning(getErrorMessage(err, '这一笔变了，已刷新'));
            marking.value = null;
        } else {
            toast.error(getErrorMessage(err, '标已打款失败，请稍后重试'));
        }
    } finally {
        submitting.value = false;
        void load(true);
    }
}

async function openOrder(item: CommissionView) {
    try {
        const response = await api.get<Order>(`/market/orders/${encodeURIComponent(item.purchase_id)}`);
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

onMounted(() => {
    void appStore.fetchApps();
    void loadAgents();
    void load();
});
</script>

<template>
    <CompactDesktopRefreshButton data-testid="commissions-header-refresh" label="刷新" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="佣金结算说明">
            <Button data-testid="commissions-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="佣金结算说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="commissions-footer-count" class="text-xs text-muted-foreground">
            <template v-if="tab === 'queue'">
                共 <span class="font-bold font-mono tabular-nums text-foreground">{{ total }}</span> 个游商，合计 <span class="font-bold font-mono tabular-nums text-foreground">{{ commissionFen(dueTotal) }}</span>
            </template>
            <template v-else>共 <span class="font-bold font-mono tabular-nums text-foreground">{{ total }}</span> 条</template>
        </span>
    </Teleport>

    <div data-testid="commissions-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <!-- The tabs open the toolbar row from lg, where the search and three filters fit beside them;
             the queue has no toolbar, so there they keep the row to themselves. -->
        <div data-testid="commissions-header" class="flex flex-col gap-2 lg:flex-row lg:items-center">
            <Tabs :model-value="tab" @update:model-value="value => switchTab(value as CommissionTab)">
                <TabsList data-testid="commissions-tabs" :class="['app-control-panel sm:inline-flex sm:w-auto', compactTabsListClass(TABS.length), 'sm:h-9']">
                    <TabsTrigger v-for="option in TABS" :key="option.value" :value="option.value" :data-testid="`commissions-tab-${option.value}`" :class="compactTabsTriggerClass">
                        {{ option.label }}
                    </TabsTrigger>
                </TabsList>
            </Tabs>

            <div v-if="tab !== 'queue'" data-testid="commissions-toolbar" class="flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center lg:flex-1">
                <div class="relative min-w-0 sm:min-w-[200px] sm:flex-1">
                    <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                    <Input
                        id="commissions-search"
                        v-model="search"
                        data-testid="commissions-search"
                        :aria-label="tab === 'commissions' ? '搜索佣金' : '搜索打款记录'"
                        :placeholder="tab === 'commissions' ? '搜索订单号或打款流水号' : '搜索打款流水号或游商'"
                        class="app-control-panel h-9 pl-9"
                    />
                </div>
                <div v-if="tab === 'commissions'" class="grid grid-cols-3 gap-2 sm:flex sm:shrink-0 sm:items-center">
                    <Label id="commissions-status-label" class="sr-only">状态</Label>
                    <Select v-model="status">
                        <SelectTrigger data-testid="commissions-status-select" :class="[selectTriggerClass, 'xl:hidden']" aria-labelledby="commissions-status-label">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem v-for="option in COMMISSION_STATUS_FILTERS" :key="option.value" :value="option.value">
                                {{ option.value === 'all' ? '全部状态' : option.label }}
                            </SelectItem>
                        </SelectContent>
                    </Select>
                    <FilterTabs
                        v-model="status"
                        :options="COMMISSION_STATUS_FILTERS"
                        ariaLabel="筛选佣金状态"
                        test-id="commissions-status-filter"
                        option-test-id-prefix="commissions-status"
                        class="hidden xl:inline-flex"
                    />
                    <Label id="commissions-agent-label" class="sr-only">游商</Label>
                    <Select v-model="agent">
                        <SelectTrigger data-testid="commissions-agent-filter" :class="selectTriggerClass" aria-labelledby="commissions-agent-label">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent align="end">
                            <SelectItem :value="ALL">全部游商</SelectItem>
                            <SelectItem v-for="option in agents" :key="option.id" :value="option.id">{{ option.name }}</SelectItem>
                        </SelectContent>
                    </Select>
                    <Label id="commissions-line-label" class="sr-only">软件线</Label>
                    <Select v-model="line">
                        <SelectTrigger data-testid="commissions-line-filter" :class="selectTriggerClass" aria-labelledby="commissions-line-label">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent align="end">
                            <SelectItem :value="ALL">全部软件线</SelectItem>
                            <SelectItem v-for="app in appStore.apps" :key="app.app_id" :value="app.app_id">{{ app.name }}</SelectItem>
                        </SelectContent>
                    </Select>
                </div>
            </div>
        </div>

        <p v-if="tab === 'queue'" data-testid="commissions-cutoff" class="truncate text-xs text-muted-foreground">{{ cutoffWords }}</p>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="commissions-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="commissions-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loadingVisible && !loaded" />
                <ListErrorState v-else-if="!loaded && loadError" title="佣金暂时不可用" :message="loadError" @retry="load()" />
                <div v-else-if="loaded" class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的内容" :message="loadError" @retry="refresh" />
                    <template v-if="empty && !filtered">
                        <ListEmptyState v-if="tab === 'queue'" data-testid="commissions-queue-empty" :icon="Wallet" message="眼下没有待打款的佣金" compact />
                        <ListEmptyState v-else-if="tab === 'commissions'" data-testid="commissions-empty" :icon="HandCoins" message="还没有佣金" compact />
                        <ListEmptyState v-else data-testid="commissions-payouts-empty" :icon="ReceiptText" message="还没有打过款" compact />
                    </template>
                    <ListEmptyState
                        v-else-if="empty"
                        data-testid="commissions-empty-filtered"
                        :icon="SearchX"
                        :message="tab === 'commissions' ? '没有符合条件的佣金' : '没有符合条件的打款记录'"
                        compact
                    >
                        <Button data-testid="commissions-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader v-if="tab === 'queue'" data-test-id="commissions-queue-header" :columns="PAYOUT_DUE_COLUMNS" :headings="PAYOUT_DUE_HEADINGS" />
                            <ListColumnHeader v-else-if="tab === 'commissions'" data-test-id="commissions-list-header" :columns="COMMISSION_COLUMNS" :headings="COMMISSION_HEADINGS" />
                            <ListColumnHeader v-else data-test-id="commissions-payout-header" :columns="PAYOUT_RECORD_COLUMNS" :headings="PAYOUT_RECORD_HEADINGS" />
                            <div v-if="tab === 'queue'" data-testid="commissions-queue-list" class="divide-y">
                                <PayoutDueRow v-for="item in dues" :key="item.agent_id" :item="item" @mark="marking = $event" />
                            </div>
                            <div v-else-if="tab === 'commissions'" data-testid="commissions-list" class="divide-y">
                                <CommissionRow v-for="item in commissions" :key="item.commission_id" :item="item" @open="openOrder" />
                            </div>
                            <div v-else data-testid="commissions-payout-list" class="divide-y">
                                <PayoutRecordRow
                                    v-for="item in payouts"
                                    :key="`${item.agent_id}-${item.payout_ref}-${item.settled_at}`"
                                    :item="item"
                                    @open="switchTab('commissions', $event.payout_ref)"
                                />
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="tab !== 'queue' && totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="font-mono tabular-nums text-muted-foreground">共 {{ total }} 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="commissions-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span class="font-mono tabular-nums">{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="commissions-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <PayoutMarkDialog :item="marking" :submitting="submitting" @update:open="open => { if (!open) marking = null; }" @submit="markPaid" />

    <OrderDialog
        :item="selected"
        :submitting="false"
        readonly
        @update:open="open => { if (!open) selected = null; }"
        @open-ask="goAsk"
        @open-batch="goBatch"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="佣金结算说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
