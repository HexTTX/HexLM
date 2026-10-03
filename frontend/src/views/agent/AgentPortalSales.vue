<script setup lang="ts">
// AgentPortalSales: an agent's own sales ledger on the selected line (FD 33.6): the receipts and
// refunds of the shop and in-app orders recorded for him, a month at a time. How the owner was paid
// stays with the owner, so rows open nothing and nothing is exported.
import { computed, onMounted, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { ChevronLeft, ChevronRight, Inbox, RefreshCw, Search, SearchX } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import {
    AGENT_LEDGER_KIND_FILTERS, LEDGER_PAGE_SIZE, shiftMonth, type LedgerEntry, type LedgerKindFilter, type LedgerPage, type LedgerSummary,
} from '@/types/salesLedger';
import { getErrorMessage } from '@/utils/errors';
import LedgerPeriodCard from '@/views/audit/components/LedgerPeriodCard.vue';
import LedgerRowItem from '@/views/audit/components/LedgerRowItem.vue';

const EMPTY_SUMMARY: LedgerSummary = {
    receipt_count: 0, receipt_minor: 0, refund_count: 0, refund_minor: 0, commission_count: 0, commission_minor: 0, net_minor: 0,
};

const toast = useToast();
const appStore = useAppStore();
const scrollbarAlignment = useScrollbarContentAlignment();

const from = ref('');
const to = ref('');
const thisMonth = ref('');
const kind = ref<LedgerKindFilter>('all');
const search = ref('');
const query = ref('');
const page = ref(1);
const items = ref<LedgerEntry[]>([]);
const total = ref(0);
const summary = ref<LedgerSummary>(EMPTY_SUMMARY);
const loaded = ref(false);
const loading = ref(true);
const isRefreshing = ref(false);
const loadError = ref('');

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / LEDGER_PAGE_SIZE)));
const filtered = computed(() => kind.value !== 'all' || query.value !== '');

// Only the newest request writes: a slow answer to an older filter or line must not overwrite a newer one.
let listRequest = 0;

async function load(refresh = false) {
    const request = ++listRequest;
    const appId = appStore.currentAppId;
    if (!appId) {
        items.value = [];
        total.value = 0;
        loading.value = false;
        return false;
    }
    if (refresh && loaded.value) isRefreshing.value = true;
    else loading.value = true;
    try {
        const response = await api.get<LedgerPage>('/agent/ledger/sales', {
            params: {
                app_id: appId,
                from: from.value || undefined,
                to: to.value || undefined,
                kind: kind.value === 'all' ? undefined : kind.value,
                q: query.value || undefined,
                page: page.value,
                page_size: LEDGER_PAGE_SIZE,
            },
        });
        if (request !== listRequest) return false;
        const data = response.data;
        items.value = data.items ?? [];
        total.value = data.total ?? 0;
        summary.value = data.summary ?? EMPTY_SUMMARY;
        // The first answer names the current month; later ones echo the month asked for.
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
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

async function refresh() {
    if (await load(true)) toast.success('销售流水已刷新');
}

const applySearch = useDebounceFn(() => {
    query.value = search.value.trim();
}, 400);

watch(search, () => { void applySearch(); });
watch([kind, query], () => {
    page.value = 1;
    void load();
});
watch(() => appStore.currentAppId, () => {
    page.value = 1;
    loaded.value = false;
    void load();
});

function shift(months: number) {
    const next = shiftMonth(from.value, months);
    from.value = next.from;
    to.value = next.to;
    page.value = 1;
    void load();
}

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void load();
}

function clearFilters() {
    kind.value = 'all';
    search.value = query.value = '';
}

onMounted(() => {
    void load();
});
</script>

<template>
    <CompactDesktopRefreshButton data-testid="agent-sales-header-refresh" label="刷新销售流水" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="agent-sales-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold text-foreground">{{ total }}</span> 条
        </span>
    </Teleport>

    <div data-testid="agent-sales-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div v-if="appStore.currentAppId" data-testid="agent-sales-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <div class="relative min-w-0 sm:min-w-[200px] sm:flex-1">
                <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input id="agent-sales-search" v-model="search" data-testid="agent-sales-search" aria-label="搜索销售流水" placeholder="搜索订单号" class="app-control-panel h-9 pl-9" />
            </div>
            <FilterTabs
                v-model="kind"
                :options="AGENT_LEDGER_KIND_FILTERS"
                ariaLabel="筛选流水类型"
                test-id="agent-sales-kind-filter"
                option-test-id-prefix="agent-sales-kind"
                class="w-full sm:w-auto"
            />
        </div>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="agent-sales-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="agent-sales-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" data-testid="agent-sales-no-lines" :icon="Inbox" message="还没有授权的软件线，请联系会长" compact />
                <ListLoadingState v-else-if="loading && !loaded" />
                <ListErrorState v-else-if="!loaded" title="销售流水暂时不可用" :message="loadError" @retry="load()" />
                <template v-else>
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的销售流水" :message="loadError" @retry="refresh" />
                    <LedgerPeriodCard :from="from" :to="to" :this-month="thisMonth" :summary="summary" agent-view @shift="shift" />
                    <ListLoadingState v-if="loading" />
                    <ListEmptyState v-else-if="items.length === 0 && !filtered" data-testid="agent-sales-empty" :icon="Inbox" message="这一期没有收款与退款" compact />
                    <ListEmptyState v-else-if="items.length === 0" data-testid="agent-sales-empty-filtered" :icon="SearchX" message="没有符合条件的流水" compact>
                        <Button data-testid="agent-sales-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <div data-testid="agent-sales-list" class="divide-y">
                                <LedgerRowItem v-for="item in items" :key="`${item.kind}-${item.ask_id || item.purchase_id}-${item.at}`" :item="item" agent-view />
                            </div>
                        </CardContent>
                    </Card>
                </template>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="text-muted-foreground">共 {{ total }} 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="agent-sales-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span>{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="agent-sales-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>
</template>
