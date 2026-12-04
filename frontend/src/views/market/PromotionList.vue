<script setup lang="ts">
// PromotionList: a line's coupons and limited-time sales, one tab each, following the
// line switcher. Coupons are codes buyers type in the store or the app; sales sell chosen rows at
// a rate between two moments. Neither applies to console or wholesale orders.
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useDebounceFn } from '@vueuse/core';
import { AlertTriangle, CircleStop, Lightbulb, Plus, RefreshCw, Search, SearchX, Ticket, Timer, Trash2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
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
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import { compactTabsListClass, compactTabsTriggerClass } from '@/layout/pageActions';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { priceListEntry, type PriceListResponse } from '@/types/pricing';
import {
    COUPON_STATE_FILTERS, PROMOTION_TABS,
    type Coupon, type CouponListResponse, type CouponStateFilter, type PriceSale, type PromotionTab, type SaleListResponse,
} from '@/types/promotion';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import CouponFormDialog, { type CouponFormPayload } from './components/CouponFormDialog.vue';
import CouponRowItem from './components/CouponRowItem.vue';
import type { PromotionRowOption } from './components/PromotionRowPicker.vue';
import SaleFormDialog, { type SaleFormPayload } from './components/SaleFormDialog.vue';
import SaleRowItem from './components/SaleRowItem.vue';
import { COUPON_LIST_COLUMNS, COUPON_LIST_HEADINGS, SALE_LIST_COLUMNS, SALE_LIST_HEADINGS } from './components/promotionListGrid';

const HELP_PAGES = [
    '【优惠券码】\n• 一张券一个码，很多人都能用；买家在网店或端内下单时填\n• 可以减固定金额，也可以打折（能设最多减多少）；可设满多少才能用、认哪几行价目\n• 总共能用几次、每人能用几次、有效期都能设；每人能用只管端内，网店买家是匿名的\n• 下单就占一次，单子没付关掉了会放回来；后台开单与批发不认券',
    '【限时折扣】\n• 挑几行价目或全部，定开始结束与几折，到点网店与端内自动按折后价卖\n• 打折中的价目不再认券，一单只吃一种优惠\n• 同一行价目同一时段只能在一个限时折扣里\n• 开始前能改能删，开始后只能提前结束',
    '【钱怎么算】\n• 减免都由服务端现算，客户端只报券码\n• 佣金、销售流水与经营看板都按买家实付的钱算，减掉的部分你自己担\n• 应用配置里关掉"允许促销"，券与限时折扣都暂停',
];

const toast = useToast();
const appStore = useAppStore();
const route = useRoute();
const router = useRouter();
const couponsRequest = useLatestAppRequest(() => appStore.currentAppId);
const salesRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const tab = ref<PromotionTab>(route.query.tab === 'sales' ? 'sales' : 'coupons');
const coupons = ref<Coupon[]>([]);
const sales = ref<PriceSale[]>([]);
const promotionEnabled = ref(true);
const rows = ref<PromotionRowOption[]>([]);
const stateFilter = ref<CouponStateFilter>('all');
const search = ref('');
const query = ref('');
const loadedTabs = ref<Record<PromotionTab, boolean>>({ coupons: false, sales: false });
const loadingTabs = ref<Record<PromotionTab, boolean>>({ coupons: false, sales: false });
const loadingVisibleTabs = ref<Record<PromotionTab, boolean>>({ coupons: false, sales: false });
const errorTabs = ref<Record<PromotionTab, string>>({ coupons: '', sales: '' });
const isRefreshing = ref(false);
const helpIndex = ref<number | null>(null);

const loadingTimers: Record<PromotionTab, ReturnType<typeof setTimeout> | null> = { coupons: null, sales: null };

function setTabLoadingState(target: PromotionTab, active: boolean) {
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

const loaded = computed(() => loadedTabs.value[tab.value]);
const loading = computed(() => loadingTabs.value[tab.value]);
const loadingVisible = computed(() => loadingVisibleTabs.value[tab.value]);
const loadError = computed(() => errorTabs.value[tab.value]);
const createLabel = computed(() => (tab.value === 'coupons' ? '新建券码' : '新建折扣'));

const couponForm = ref<{ coupon: Coupon | null } | null>(null);
const saleForm = ref<{ sale: PriceSale | null } | null>(null);
const submitting = ref(false);
const removingCoupon = ref<Coupon | null>(null);
const removingSale = ref<PriceSale | null>(null);
const endingSale = ref<PriceSale | null>(null);
const processing = ref(false);

const filtered = computed(() => tab.value === 'coupons' && (stateFilter.value !== 'all' || query.value !== ''));
const empty = computed(() => (tab.value === 'coupons' ? coupons.value.length === 0 : sales.value.length === 0));
const selectTriggerClass = 'app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:w-32';

async function load(refresh = false, target: PromotionTab = tab.value): Promise<boolean> {
    const request = (target === 'coupons' ? couponsRequest : salesRequest).start();
    if (!request.appId) {
        coupons.value = sales.value = [];
        loadedTabs.value = { coupons: true, sales: true };
        errorTabs.value = { coupons: '', sales: '' };
        setTabLoadingState('coupons', false);
        setTabLoadingState('sales', false);
        return false;
    }
    if (refresh && loadedTabs.value[target]) isRefreshing.value = true;
    else setTabLoadingState(target, true);
    try {
        if (target === 'coupons') {
            const response = await api.get<CouponListResponse>('/market/coupons', {
                params: { app_id: request.appId, status: stateFilter.value === 'all' ? undefined : stateFilter.value, q: query.value || undefined },
            });
            if (!request.isCurrent()) return false;
            coupons.value = response.data.items ?? [];
            promotionEnabled.value = response.data.promotion_enabled !== false;
        } else {
            const response = await api.get<SaleListResponse>('/market/sales', { params: { app_id: request.appId } });
            if (!request.isCurrent()) return false;
            sales.value = response.data.items ?? [];
            promotionEnabled.value = response.data.promotion_enabled !== false;
        }
        loadedTabs.value[target] = true;
        errorTabs.value[target] = '';
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        errorTabs.value[target] = getErrorMessage(err, '优惠活动暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request.isCurrent()) {
            setTabLoadingState(target, false);
            isRefreshing.value = false;
        }
    }
}

// The rows a coupon or sale can take: what the line sells in the store or the app, named the way
// the price list names them.
async function loadRows() {
    const appId = appStore.currentAppId;
    rows.value = [];
    if (!appId) return;
    try {
        const { data } = await api.get<PriceListResponse>('/market/prices', { params: { app_id: appId } });
        if (appId !== appStore.currentAppId) return;
        rows.value = (data.items ?? [])
            .filter(row => row.channels.includes('Store') || row.channels.includes('InApp'))
            .map(row => {
                const entry = priceListEntry(row, data.editions ?? []);
                return { price_id: row.price_id, words: entry.editionName ? `${entry.editionName} · ${entry.grant.words}` : entry.grant.words, amount_minor: row.amount_minor };
            });
    } catch {
        // The picker says the line sells nothing yet; picking all rows still works.
    }
}

async function refresh() {
    if (await load(true)) toast.success('优惠活动已刷新');
}

const applySearch = useDebounceFn(() => {
    query.value = search.value.trim();
}, 400);

watch(search, () => { void applySearch(); });
watch([stateFilter, query], () => { void load(false, 'coupons'); });
watch(() => appStore.currentAppId, () => {
    loadedTabs.value = { coupons: false, sales: false };
    errorTabs.value = { coupons: '', sales: '' };
    void load();
    void loadRows();
});

// Each tab keeps its own list; switching stays instant once a tab has loaded.
function switchTab(value: PromotionTab) {
    if (value === tab.value) return;
    tab.value = value;
    void router.replace({ query: value === 'sales' ? { tab: 'sales' } : {} });
    void load(loadedTabs.value[value], value);
}

function clearFilters() {
    stateFilter.value = 'all';
    search.value = query.value = '';
}

function openCreate() {
    if (tab.value === 'coupons') couponForm.value = { coupon: null };
    else saleForm.value = { sale: null };
}

async function submitCoupon(payload: CouponFormPayload) {
    const editing = couponForm.value?.coupon ?? null;
    submitting.value = true;
    try {
        if (editing) {
            await api.put(`/market/coupons/${encodeURIComponent(editing.coupon_id)}`, payload);
            toast.success('已保存');
        } else {
            await api.post('/market/coupons', { app_id: appStore.currentAppId, ...payload });
            toast.success('已新建券');
        }
        couponForm.value = null;
        void load(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, editing ? '保存失败' : '新建券失败'));
    } finally {
        submitting.value = false;
    }
}

async function submitSale(payload: SaleFormPayload) {
    const editing = saleForm.value?.sale ?? null;
    submitting.value = true;
    try {
        if (editing) {
            await api.put(`/market/sales/${encodeURIComponent(editing.sale_id)}`, payload);
            toast.success('已保存');
        } else {
            await api.post('/market/sales', { app_id: appStore.currentAppId, ...payload });
            toast.success('已新建限时折扣');
        }
        saleForm.value = null;
        void load(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, editing ? '保存失败' : '新建限时折扣失败'));
    } finally {
        submitting.value = false;
    }
}

async function toggleCoupon(coupon: Coupon) {
    const pausing = coupon.status === 'Active';
    try {
        await api.post(`/market/coupons/${encodeURIComponent(coupon.coupon_id)}/${pausing ? 'pause' : 'resume'}`);
        toast.success(pausing ? '已暂停' : '已启用');
        void load(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, pausing ? '暂停失败' : '启用失败'));
    }
}

// Runs one confirmed step, closes its dialog and reloads the list.
async function confirmStep(step: () => Promise<unknown>, done: string, failed: string, close: () => void) {
    if (processing.value) return;
    processing.value = true;
    try {
        await step();
        toast.success(done);
        close();
        void load(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, failed));
    } finally {
        processing.value = false;
    }
}

function confirmRemoveCoupon() {
    const coupon = removingCoupon.value;
    if (!coupon) return;
    void confirmStep(() => api.delete(`/market/coupons/${encodeURIComponent(coupon.coupon_id)}`), '已删除', '删除失败', () => { removingCoupon.value = null; });
}

function confirmRemoveSale() {
    const sale = removingSale.value;
    if (!sale) return;
    void confirmStep(() => api.delete(`/market/sales/${encodeURIComponent(sale.sale_id)}`), '已删除', '删除失败', () => { removingSale.value = null; });
}

function confirmEndSale() {
    const sale = endingSale.value;
    if (!sale) return;
    void confirmStep(() => api.post(`/market/sales/${encodeURIComponent(sale.sale_id)}/end`), '已提前结束', '结束失败', () => { endingSale.value = null; });
}

onMounted(() => {
    void load();
    void loadRows();
});
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <Button
            v-if="appStore.currentAppId"
            data-testid="promotions-create"
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            @click="openCreate"
        >
            <Plus class="mr-1.5 h-3.5 w-3.5" /> {{ createLabel }}
        </Button>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="promotions-header-refresh" label="刷新" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
        <Button
            data-testid="promotions-mobile-create"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            :aria-label="createLabel"
            @click="openCreate"
        >
            <Plus class="h-3.5 w-3.5" />
        </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="优惠活动说明">
            <Button data-testid="promotions-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="优惠活动说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="promotions-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold font-mono tabular-nums text-foreground">{{ tab === 'coupons' ? coupons.length : sales.length }}</span> {{ tab === 'coupons' ? '张' : '个' }}
        </span>
    </Teleport>

    <div data-testid="promotions-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <Card v-if="!appStore.currentAppId" class="app-content-panel shadow-none border-muted">
            <CardContent class="p-0">
                <ListEmptyState data-testid="promotions-no-line" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
            </CardContent>
        </Card>
        <template v-else>
            <div data-testid="promotions-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center">
                <Tabs :model-value="tab" @update:model-value="value => switchTab(value as PromotionTab)">
                    <TabsList data-testid="promotions-tabs" :class="['app-control-panel sm:inline-flex sm:w-auto', compactTabsListClass(), 'sm:h-9']">
                        <TabsTrigger v-for="option in PROMOTION_TABS" :key="option.value" :value="option.value" :data-testid="`promotions-tab-${option.value}`" :class="compactTabsTriggerClass">
                            {{ option.label }}
                        </TabsTrigger>
                    </TabsList>
                </Tabs>
                <div v-if="tab === 'coupons'" class="flex min-w-0 flex-1 items-center gap-2">
                    <div class="relative min-w-0 flex-1">
                        <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                        <Input id="promotions-search" v-model="search" data-testid="promotions-search" aria-label="搜索券" placeholder="搜索券码或名称" class="app-control-panel h-9 pl-9" />
                    </div>
                    <Label id="promotions-state-label" class="sr-only">状态</Label>
                    <Select v-model="stateFilter">
                        <SelectTrigger data-testid="promotions-state-filter" :class="[selectTriggerClass, 'w-28 shrink-0 sm:w-32']" aria-labelledby="promotions-state-label">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent align="end">
                            <SelectItem v-for="option in COUPON_STATE_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                        </SelectContent>
                    </Select>
                </div>
            </div>

            <p v-if="!promotionEnabled" data-testid="promotions-off" class="flex items-center gap-2 rounded-md bg-warning/10 px-3 py-2 text-xs text-warning">
                <AlertTriangle class="h-3.5 w-3.5 shrink-0" />
                <span class="min-w-0 flex-1 truncate">
                    <span class="sm:hidden">这条线关着促销</span>
                    <span class="hidden sm:inline">这条线关着促销，券与限时折扣都不生效</span>
                </span>
                <Button data-testid="promotions-open-config" variant="ghost" size="sm" class="h-7 shrink-0 px-2 text-xs" @click="router.push('/apps/info')">去应用配置</Button>
            </p>

            <div :ref="scrollbarAlignment.setScrollContainer" data-testid="promotions-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
                <div :ref="scrollbarAlignment.setContentContainer" data-testid="promotions-content" class="space-y-3 md:space-y-4">
                    <ListLoadingState v-if="loadingVisible && !loaded" />
                    <ListErrorState v-else-if="!loaded && loadError" title="优惠活动暂时不可用" :message="loadError" @retry="load()" />
                    <div v-else-if="loaded" class="space-y-4">
                        <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的内容" :message="loadError" @retry="refresh" />
                        <template v-if="empty && !filtered">
                            <ListEmptyState v-if="tab === 'coupons'" data-testid="promotions-coupons-empty" :icon="Ticket" message="还没有优惠券" compact>
                                <Button variant="outline" size="sm" @click="openCreate">新建券码</Button>
                            </ListEmptyState>
                            <ListEmptyState v-else data-testid="promotions-sales-empty" :icon="Timer" message="还没有限时折扣" compact>
                                <Button variant="outline" size="sm" @click="openCreate">新建折扣</Button>
                            </ListEmptyState>
                        </template>
                        <ListEmptyState v-else-if="empty" data-testid="promotions-empty-filtered" :icon="SearchX" message="没有符合条件的券" compact>
                            <Button data-testid="promotions-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                        </ListEmptyState>
                        <Card v-else class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-0">
                                <ListColumnHeader
                                    v-if="tab === 'coupons'"
                                    data-test-id="promotions-coupon-list-header"
                                    :columns="COUPON_LIST_COLUMNS"
                                    :headings="COUPON_LIST_HEADINGS"
                                />
                                <ListColumnHeader v-else data-test-id="promotions-sale-list-header" :columns="SALE_LIST_COLUMNS" :headings="SALE_LIST_HEADINGS" />
                                <div v-if="tab === 'coupons'" data-testid="promotions-coupon-list" class="divide-y">
                                    <CouponRowItem
                                        v-for="item in coupons"
                                        :key="item.coupon_id"
                                        :coupon="item"
                                        @edit="couponForm = { coupon: $event }"
                                        @toggle="toggleCoupon"
                                        @remove="removingCoupon = $event"
                                    />
                                </div>
                                <div v-else data-testid="promotions-sale-list" class="divide-y">
                                    <SaleRowItem
                                        v-for="item in sales"
                                        :key="item.sale_id"
                                        :sale="item"
                                        @edit="saleForm = { sale: $event }"
                                        @end="endingSale = $event"
                                        @remove="removingSale = $event"
                                    />
                                </div>
                            </CardContent>
                        </Card>
                    </div>
                </div>
            </div>
        </template>
    </div>

    <CouponFormDialog
        :open="couponForm !== null"
        :coupon="couponForm?.coupon ?? null"
        :rows="rows"
        :submitting="submitting"
        @update:open="value => { if (!value) couponForm = null; }"
        @submit="submitCoupon"
    />
    <SaleFormDialog
        :open="saleForm !== null"
        :sale="saleForm?.sale ?? null"
        :rows="rows"
        :submitting="submitting"
        @update:open="value => { if (!value) saleForm = null; }"
        @submit="submitSale"
    />

    <ActionConfirmDialog
        v-if="removingCoupon"
        :open="true"
        title="删除券"
        :description="removingCoupon.code"
        notice="还没有单子用过这张券；删除后这个券码就不认了。"
        notice-short="删除后这个券码就不认了"
        confirm-text="删除"
        confirm-variant="destructive"
        :icon="Trash2"
        icon-class="text-destructive"
        :is-processing="processing"
        data-test-id="coupon-delete"
        @update:open="value => { if (!value && !processing) removingCoupon = null; }"
        @confirm="confirmRemoveCoupon"
    />
    <ActionConfirmDialog
        v-if="removingSale"
        :open="true"
        title="删除限时折扣"
        :description="removingSale.name"
        notice="这个限时折扣还没开始，删除后不会生效。"
        notice-short="还没开始，删除后不会生效"
        confirm-text="删除"
        confirm-variant="destructive"
        :icon="Trash2"
        icon-class="text-destructive"
        :is-processing="processing"
        data-test-id="sale-delete"
        @update:open="value => { if (!value && !processing) removingSale = null; }"
        @confirm="confirmRemoveSale"
    />
    <ActionConfirmDialog
        v-if="endingSale"
        :open="true"
        title="提前结束"
        :description="endingSale.name"
        notice="提前结束后这些价目马上恢复原价，已成交的单不变。"
        notice-short="马上恢复原价，已成交的单不变"
        confirm-text="提前结束"
        confirm-variant="destructive"
        :icon="CircleStop"
        icon-class="text-destructive"
        :is-processing="processing"
        data-test-id="sale-end"
        @update:open="value => { if (!value && !processing) endingSale = null; }"
        @confirm="confirmEndSale"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="优惠活动说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
