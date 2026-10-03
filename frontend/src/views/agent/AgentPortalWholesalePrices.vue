<script setup lang="ts">
// AgentPortalWholesalePrices: a wholesaler's terms and what he can buy on the selected line, at his
// price (FD 32.7). It only reads: orders are opened by the owner.
import { onMounted, ref, watch } from 'vue';
import { Package, RefreshCw } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { useUserStore } from '@/stores/user';
import { formatFen, priceGrant } from '@/types/pricing';
import { wholesaleItemKey, wholesaleTermsWords, type WholesalePriceList } from '@/types/wholesale';
import { getErrorMessage } from '@/utils/errors';

const toast = useToast();
const appStore = useAppStore();
const userStore = useUserStore();
const scrollbarAlignment = useScrollbarContentAlignment();

const list = ref<WholesalePriceList | null>(null);
const loading = ref(true);
const isRefreshing = ref(false);
const loadError = ref('');
const wholesaler = userStore.user?.agent_kind === 'Wholesaler';

let request = 0;

async function load(refresh = false) {
    const current = ++request;
    const appId = appStore.currentAppId;
    if (!appId || !wholesaler) {
        loading.value = false;
        return false;
    }
    if (refresh && list.value) isRefreshing.value = true;
    else loading.value = true;
    try {
        const response = await api.get<WholesalePriceList>('/agent/wholesale/prices', { params: { app_id: appId } });
        if (current !== request) return false;
        list.value = response.data;
        loadError.value = '';
        return true;
    } catch (err: unknown) {
        if (current !== request) return false;
        loadError.value = getErrorMessage(err, '批发价目暂时读不到，请稍后再试');
        return false;
    } finally {
        if (current === request) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

async function refresh() {
    if (await load(true)) toast.success('批发价目已刷新');
}

watch(() => appStore.currentAppId, () => {
    list.value = null;
    void load();
});

function itemName(itemType: string, itemCode: string, editionName?: string): string {
    const words = priceGrant(itemType, itemCode).words;
    return editionName ? `${editionName} · ${words}` : words;
}

onMounted(() => {
    void load();
});
</script>

<template>
    <CompactDesktopRefreshButton data-testid="agent-prices-header-refresh" label="刷新批发价目" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <div data-testid="agent-prices-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="agent-prices-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="agent-prices-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!wholesaler" data-testid="agent-prices-promoter" :icon="Package" message="推广型游商没有批发价目" compact />
                <ListEmptyState v-else-if="!appStore.currentAppId" data-testid="agent-prices-no-lines" :icon="Package" message="还没有授权的软件线，请联系会长" compact />
                <ListLoadingState v-else-if="loading" />
                <ListErrorState v-else-if="!list" title="批发价目暂时不可用" :message="loadError" @retry="load()" />
                <ListEmptyState
                    v-else-if="list.discount_bps === null"
                    data-testid="agent-prices-no-discount"
                    :icon="Package"
                    message="会长还没给你设批发折扣"
                    description="暂时开不了批发单"
                    compact
                />
                <template v-else>
                    <p data-testid="agent-prices-terms" class="text-sm text-foreground">
                        批发{{ wholesaleTermsWords(list.discount_bps, list.min_qty) }}
                        <span class="text-xs text-muted-foreground max-sm:hidden">· 进货找会长开单，付款登记后在批发订单里取卡号</span>
                    </p>
                    <ListEmptyState v-if="list.items.length === 0" data-testid="agent-prices-empty" :icon="Package" message="这条线还没有批发价目" compact />
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <div data-testid="agent-prices-list" class="divide-y">
                                <div v-for="item in list.items" :key="wholesaleItemKey(item)" data-testid="agent-price-row" class="flex items-center gap-3 px-3 py-2.5">
                                    <div class="min-w-0 flex-1 space-y-1">
                                        <p data-testid="agent-price-item" class="truncate text-sm font-medium text-foreground">{{ itemName(item.item_type, item.item_code, item.edition_name) }}</p>
                                        <p data-testid="agent-price-pack" class="text-xs text-muted-foreground">{{ item.pack_cards > 1 ? `一份 ${item.pack_cards} 张` : '一张' }}</p>
                                    </div>
                                    <div class="shrink-0 text-right">
                                        <p data-testid="agent-price-unit" class="text-sm font-semibold text-foreground">{{ formatFen(item.unit_minor) }}</p>
                                        <p data-testid="agent-price-list" class="text-xs text-muted-foreground">行价 {{ formatFen(item.list_minor) }}</p>
                                    </div>
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                </template>
            </div>
        </div>
    </div>
</template>
