<script setup lang="ts">
// AgentPortalWholesale: an agent's own wholesale orders on the selected line. He reads
// them, fetches the numbers of a paid order's cards that can still be redeemed and opens its batch;
// opening, booking and voiding stay with the owner.
import { computed, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { ChevronLeft, ChevronRight, KeyRound, RefreshCw, Truck } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { WHOLESALE_PAGE_SIZE, type WholesaleOrder, type WholesaleOrderListResponse } from '@/types/wholesale';
import { getErrorMessage } from '@/utils/errors';
import WholesaleCodesDialog from './components/WholesaleCodesDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import { WHOLESALE_ORDER_COLUMNS, WHOLESALE_ORDER_HEADINGS } from './components/agentListGrids';
import WholesaleOrderRow from './components/WholesaleOrderRow.vue';

const toast = useToast();
const appStore = useAppStore();
const router = useRouter();
const scrollbarAlignment = useScrollbarContentAlignment();

const page = ref(1);
const items = ref<WholesaleOrder[]>([]);
const total = ref(0);
const loaded = ref(false);
const loading = ref(true);
const isRefreshing = ref(false);
const loadError = ref('');
const fetching = ref<WholesaleOrder | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / WHOLESALE_PAGE_SIZE)));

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
        const response = await api.get<WholesaleOrderListResponse>('/agent/wholesale/orders', {
            params: { app_id: appId, page: page.value, page_size: WHOLESALE_PAGE_SIZE },
        });
        if (request !== listRequest) return false;
        items.value = response.data.items ?? [];
        total.value = response.data.total ?? 0;
        loaded.value = true;
        loadError.value = '';
        return true;
    } catch (err: unknown) {
        if (request !== listRequest) return false;
        loadError.value = getErrorMessage(err, '批发单暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequest) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

async function refresh() {
    if (await load(true)) toast.success('批发单已刷新');
}

watch(() => appStore.currentAppId, () => {
    page.value = 1;
    loaded.value = false;
    void load();
});

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void load();
}

function openBatch(order: WholesaleOrder) {
    fetching.value = null;
    void router.push({ path: '/agent-portal/cards', query: { batch: order.purchase_id } });
}

onMounted(() => {
    void load();
});
</script>

<template>
    <CompactDesktopRefreshButton data-testid="agent-wholesale-header-refresh" label="刷新批发单" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="agent-wholesale-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold text-foreground">{{ total }}</span> 条
        </span>
    </Teleport>

    <div data-testid="agent-wholesale-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="agent-wholesale-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="agent-wholesale-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" data-testid="agent-wholesale-no-lines" :icon="Truck" message="还没有授权的软件线，请联系会长" compact />
                <ListLoadingState v-else-if="loading" />
                <ListErrorState v-else-if="!loaded" title="批发单暂时不可用" :message="loadError" @retry="load()" />
                <div v-else class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的批发单" :message="loadError" @retry="refresh" />
                    <ListEmptyState
                        v-if="items.length === 0"
                        data-testid="agent-wholesale-empty"
                        :icon="Truck"
                        message="还没有批发单"
                        description="批发单由会长开，付款登记后在这里取卡号"
                        compact
                    />
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader data-test-id="agent-wholesale-list-header" :columns="WHOLESALE_ORDER_COLUMNS" :headings="WHOLESALE_ORDER_HEADINGS" />
                            <div data-testid="agent-wholesale-list" class="divide-y">
                                <WholesaleOrderRow v-for="item in items" :key="item.purchase_id" :item="item" agent-view>
                                    <template #actions>
                                        <Button
                                            v-if="item.status === 'Fulfilled'"
                                            data-testid="agent-wholesale-fetch"
                                            variant="outline"
                                            size="sm"
                                            class="h-8 shrink-0 px-3 text-xs"
                                            @click="fetching = item"
                                        >
                                            <KeyRound class="w-3.5 h-3.5 mr-1.5" /> 取卡号
                                        </Button>
                                    </template>
                                </WholesaleOrderRow>
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="text-muted-foreground">共 {{ total }} 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="agent-wholesale-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span>{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="agent-wholesale-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <WholesaleCodesDialog :order="fetching" @update:open="open => { if (!open) { fetching = null; void load(true); } }" @open-batch="openBatch" />
</template>
