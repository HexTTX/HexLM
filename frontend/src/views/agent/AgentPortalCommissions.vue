<script setup lang="ts">
// AgentPortalCommissions: an agent's own commissions: his totals, every commission read by
// the clock and every payout he received with its transfer reference. Payouts span lines, so the
// page ignores the line switcher and each row names its line. Of a downline's sale he sees only his
// share and the line.
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useDebounceFn } from '@vueuse/core';
import { ChevronLeft, ChevronRight, HandCoins, ReceiptText, RefreshCw, Search, SearchX } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import { compactTabsListClass, compactTabsTriggerClass } from '@/layout/pageActions';
import api from '@/lib/axios';
import {
    COMMISSION_PAGE_SIZE, COMMISSION_STATUS_FILTERS, commissionFen,
    type AgentCommissionListResponse, type AgentCommissionTab, type CommissionStatusFilter, type CommissionSummary, type CommissionView,
    type PayoutRecord, type PayoutRecordListResponse,
} from '@/types/commission';
import { getErrorMessage } from '@/utils/errors';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import CommissionRow from './components/CommissionRow.vue';
import {
    AGENT_COMMISSION_COLUMNS, AGENT_COMMISSION_HEADINGS, AGENT_PAYOUT_RECORD_COLUMNS, AGENT_PAYOUT_RECORD_HEADINGS,
} from './components/agentListGrids';
import PayoutRecordRow from './components/PayoutRecordRow.vue';

const EMPTY_SUMMARY: CommissionSummary = { locked_minor: 0, due_minor: 0, paid_minor: 0 };

const toast = useToast();
const route = useRoute();
const router = useRouter();
const scrollbarAlignment = useScrollbarContentAlignment();

const tab = ref<AgentCommissionTab>(route.query.tab === 'payouts' ? 'payouts' : 'commissions');
const status = ref<CommissionStatusFilter>('all');
const search = ref('');
const query = ref('');
const page = ref(1);
const commissions = ref<CommissionView[]>([]);
const payouts = ref<PayoutRecord[]>([]);
const summary = ref<CommissionSummary>(EMPTY_SUMMARY);
const total = ref(0);
const loaded = ref(false);
const loading = ref(true);
const isRefreshing = ref(false);
const loadError = ref('');

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / COMMISSION_PAGE_SIZE)));
const filtered = computed(() => tab.value === 'commissions' && (status.value !== 'all' || query.value !== ''));
const empty = computed(() => (tab.value === 'commissions' ? commissions.value.length === 0 : payouts.value.length === 0));
const totals = computed(() => [
    { key: 'locked', label: '锁定', hint: '保护期内', value: summary.value.locked_minor },
    { key: 'due', label: '待打款', hint: '可结还没打', value: summary.value.due_minor },
    { key: 'paid', label: '已打款', hint: '累计', value: summary.value.paid_minor },
]);

// Only the newest request writes: a slow answer to an older filter or tab must not overwrite a newer one.
let listRequest = 0;

async function load(refresh = false) {
    const request = ++listRequest;
    if (refresh && loaded.value) isRefreshing.value = true;
    else loading.value = true;
    try {
        if (tab.value === 'commissions') {
            const response = await api.get<AgentCommissionListResponse>('/agent/commissions', {
                params: {
                    status: status.value === 'all' ? undefined : status.value,
                    q: query.value || undefined,
                    page: page.value,
                    page_size: COMMISSION_PAGE_SIZE,
                },
            });
            if (request !== listRequest) return false;
            commissions.value = response.data.items ?? [];
            total.value = response.data.total ?? 0;
            summary.value = response.data.summary ?? EMPTY_SUMMARY;
        } else {
            const response = await api.get<PayoutRecordListResponse>('/agent/commissions/payouts', {
                params: { page: page.value, page_size: COMMISSION_PAGE_SIZE },
            });
            if (request !== listRequest) return false;
            payouts.value = response.data.items ?? [];
            total.value = response.data.total ?? 0;
        }
        loaded.value = true;
        loadError.value = '';
        return true;
    } catch (err: unknown) {
        if (request !== listRequest) return false;
        loadError.value = getErrorMessage(err, '佣金暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequest) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

async function refresh() {
    if (await load(true)) toast.success('佣金已刷新');
}

const applySearch = useDebounceFn(() => {
    query.value = search.value.trim();
}, 400);

watch(search, () => { void applySearch(); });
watch([status, query], () => {
    page.value = 1;
    void load();
});
// Each tab keeps its own list; switching starts it fresh and keeps the tab in the address. The
// totals stay as last read.
watch(tab, value => {
    search.value = query.value = '';
    status.value = 'all';
    page.value = 1;
    loaded.value = false;
    loadError.value = '';
    void router.replace({ query: value === 'payouts' ? { tab: 'payouts' } : {} });
    void load();
});

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void load();
}

function clearFilters() {
    status.value = 'all';
    search.value = query.value = '';
}

onMounted(() => {
    void load();
    // The totals come with the commission list; the payout tab reads them once on its own.
    if (tab.value === 'payouts') {
        void api.get<AgentCommissionListResponse>('/agent/commissions', { params: { page: 1, page_size: 1 } })
            .then(response => { summary.value = response.data.summary ?? EMPTY_SUMMARY; })
            .catch(() => undefined);
    }
});
</script>

<template>
    <CompactDesktopRefreshButton data-testid="agent-commissions-header-refresh" label="刷新佣金" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="agent-commissions-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold text-foreground">{{ total }}</span> 条
        </span>
    </Teleport>

    <div data-testid="agent-commissions-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <Card data-testid="agent-commissions-summary" class="app-content-panel shadow-none border-muted">
            <CardContent class="grid grid-cols-3 gap-2 p-3 sm:flex sm:justify-end sm:gap-6">
                <div v-for="item in totals" :key="item.key" class="min-w-0 space-y-0.5 sm:text-right">
                    <p class="truncate text-[11px] text-muted-foreground">
                        {{ item.label }}<span class="max-sm:hidden"> · {{ item.hint }}</span>
                    </p>
                    <p :data-testid="`agent-commissions-${item.key}`" class="truncate font-mono text-sm font-semibold text-foreground">{{ commissionFen(item.value) }}</p>
                </div>
            </CardContent>
        </Card>

        <!-- The tabs open the toolbar row from lg, where the search and the state filter fit beside them;
             the payouts have no toolbar, so there they keep the row to themselves. -->
        <div data-testid="agent-commissions-header" class="flex flex-col gap-2 lg:flex-row lg:items-center">
            <Tabs v-model="tab">
                <TabsList data-testid="agent-commissions-tabs" :class="['app-control-panel sm:inline-flex sm:w-auto', compactTabsListClass(), 'sm:h-9']">
                    <TabsTrigger value="commissions" data-testid="agent-commissions-tab-commissions" :class="compactTabsTriggerClass">佣金明细</TabsTrigger>
                    <TabsTrigger value="payouts" data-testid="agent-commissions-tab-payouts" :class="compactTabsTriggerClass">打款记录</TabsTrigger>
                </TabsList>
            </Tabs>

            <div v-if="tab === 'commissions'" data-testid="agent-commissions-toolbar" class="flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center lg:flex-1">
                <div class="relative min-w-0 sm:min-w-[200px] sm:flex-1">
                    <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                    <Input
                        id="agent-commissions-search"
                        v-model="search"
                        data-testid="agent-commissions-search"
                        aria-label="搜索佣金"
                        placeholder="搜索订单号或打款流水号"
                        class="app-control-panel h-9 pl-9"
                    />
                </div>
                <FilterTabs
                    v-model="status"
                    :options="COMMISSION_STATUS_FILTERS"
                    ariaLabel="筛选佣金状态"
                    test-id="agent-commissions-status-filter"
                    option-test-id-prefix="agent-commissions-status"
                    class="w-full sm:w-auto"
                />
            </div>
        </div>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="agent-commissions-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="agent-commissions-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loading" />
                <ListErrorState v-else-if="!loaded" title="佣金暂时不可用" :message="loadError" @retry="load()" />
                <div v-else class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的内容" :message="loadError" @retry="refresh" />
                    <template v-if="empty && !filtered">
                        <ListEmptyState v-if="tab === 'commissions'" data-testid="agent-commissions-empty" :icon="HandCoins" message="还没有佣金" compact />
                        <ListEmptyState v-else data-testid="agent-commissions-payouts-empty" :icon="ReceiptText" message="还没有打过款" compact />
                    </template>
                    <ListEmptyState v-else-if="empty" data-testid="agent-commissions-empty-filtered" :icon="SearchX" message="没有符合条件的佣金" compact>
                        <Button data-testid="agent-commissions-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader
                                v-if="tab === 'commissions'"
                                data-test-id="agent-commissions-list-header"
                                :columns="AGENT_COMMISSION_COLUMNS"
                                :headings="AGENT_COMMISSION_HEADINGS"
                            />
                            <ListColumnHeader
                                v-else
                                data-test-id="agent-commissions-payout-header"
                                :columns="AGENT_PAYOUT_RECORD_COLUMNS"
                                :headings="AGENT_PAYOUT_RECORD_HEADINGS"
                            />
                            <div v-if="tab === 'commissions'" data-testid="agent-commissions-list" class="divide-y">
                                <CommissionRow v-for="item in commissions" :key="item.commission_id" :item="item" agent-view />
                            </div>
                            <div v-else data-testid="agent-commissions-payout-list" class="divide-y">
                                <PayoutRecordRow v-for="item in payouts" :key="`${item.payout_ref}-${item.settled_at}`" :item="item" agent-view />
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="text-muted-foreground">共 {{ total }} 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="agent-commissions-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span>{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="agent-commissions-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>
</template>
