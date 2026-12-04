<script setup lang="ts">
// PricingList: the price list of a line, one row per sellable item grouped by item type, and the
// features each TIME tier bundles. Changes apply at once; purchases already made keep the amount
// and the grant they were sold with.
import { computed, ref, watch } from 'vue';
import { AlertTriangle, Layers, Lightbulb, Plus, RefreshCw, SearchX, Tag, Trash2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import {
    DEFAULT_PRICE_ITEM_TYPES,
    PRICE_LIST_MAX_ROWS,
    groupPriceEntries,
    priceEntryMatches,
    priceListEntry,
    type PriceEdition,
    type PriceListResponse,
    type PriceRow,
} from '@/types/pricing';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import PriceFormDialog, { type PriceFormPayload } from './components/PriceFormDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import PriceRowItem from './components/PriceRowItem.vue';
import { PRICE_LIST_COLUMNS, PRICE_LIST_HEADINGS } from './components/priceListGrid';
import PriceTierDialog from './components/PriceTierDialog.vue';
import { PRICE_TYPE_ICONS } from './components/priceTypeIcons';

const HELP_PAGES = [
    '【商品定价】\n• 一行一个可售项：发放什么、卖多少钱、在哪些入口卖\n• 网店与端内下单时都按这里现算价格，改完即生效\n• 已成交的单与已发的卡不受影响，购买记录存着成交那一刻的金额与发放内容\n• 一个入口都不勾就是暂不销售，行还留着',
    '【类别与版本】\n• 计时的线卖时长、换机码、冻结与功能买断；计点的线卖点数、换机码与功能买断\n• 两种线都能卖企业广告，按投放天数定价，只能后台开单\n• 开了企业的线还能卖席位包：一行一个周期，价格是一席这么多天的价，只能后台开单\n• 时长与点数可以按版本分别定价，不分版本的一行对所有版本有效\n• 类别、发放内容与版本建好后不能改；要换就新建一行再删掉旧的\n• 每条线最多 100 行',
    '【档位功能】\n• 只有计时的线有：给天卡、月卡等档位捆绑功能码\n• 功能随订阅生效，时长到期或冻结期间收回\n• 功能码与版本的功能码同一套规则，这里点选就能用这条线已有的码',
];

const toast = useToast();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const rows = ref<PriceRow[]>([]);
const maxRows = ref(PRICE_LIST_MAX_ROWS);
// Unknown until the first list arrives; the tier button waits for it.
const billingMode = ref<'time' | 'points' | ''>('');
const itemTypes = ref<string[]>([]);
const editions = ref<PriceEdition[]>([]);
const featCodes = ref<string[]>([]);
const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const search = ref('');
const helpIndex = ref<number | null>(null);

const formOpen = ref(false);
const editing = ref<PriceRow | null>(null);
const submitting = ref(false);
const removing = ref<PriceRow | null>(null);
const deleting = ref(false);
const tierOpen = ref(false);

const full = computed(() => rows.value.length >= maxRows.value);
const canCreate = computed(() => Boolean(appStore.currentAppId) && !loading.value && !full.value && itemTypes.value.length > 0);
const timeLine = computed(() => billingMode.value === 'time');
const entries = computed(() => rows.value.map(row => priceListEntry(row, editions.value)));
const filtered = computed(() => entries.value.filter(entry => priceEntryMatches(entry, search.value)));
const groups = computed(() => groupPriceEntries(filtered.value, itemTypes.value, editions.value));
// The grant names the row in the delete confirmation; kept short so phones keep it on one line.
const removingText = computed(() => {
    if (!removing.value) return '';
    const entry = priceListEntry(removing.value, editions.value);
    return `${entry.grant.words}${entry.editionName ? `（${entry.editionName}）` : ''}`;
});

async function loadPrices(refresh = false) {
    const request = latestAppRequest.start();
    if (!request.appId) {
        rows.value = [];
        billingMode.value = '';
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (refresh && rows.value.length > 0) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        rows.value = [];
    }
    loadError.value = '';
    try {
        const response = await api.get('/market/prices', { params: { app_id: request.appId } });
        if (!request.isCurrent()) return false;
        const data = (response.data || {}) as Partial<PriceListResponse>;
        const mode = data.billing_mode === 'points' ? 'points' : 'time';
        rows.value = data.items || [];
        maxRows.value = data.max_rows ?? PRICE_LIST_MAX_ROWS;
        billingMode.value = mode;
        itemTypes.value = data.item_types?.length ? data.item_types : [...DEFAULT_PRICE_ITEM_TYPES[mode]];
        editions.value = data.editions || [];
        featCodes.value = data.feat_codes || [];
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        loadError.value = getErrorMessage(err, '加载商品定价失败，请稍后重试');
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

async function refreshPrices() {
    if (await loadPrices(true)) toast.success('商品定价已刷新');
}

watch(() => appStore.currentAppId, () => {
    search.value = '';
    billingMode.value = '';
    itemTypes.value = [];
    tierOpen.value = false;
    void loadPrices();
}, { immediate: true });

function openCreate() {
    if (!canCreate.value) return;
    editing.value = null;
    formOpen.value = true;
}

function openEdit(row: PriceRow) {
    editing.value = row;
    formOpen.value = true;
}

// Server refusals, such as an item already priced, keep the dialog open with what was typed.
async function submit(payload: PriceFormPayload) {
    const target = editing.value;
    submitting.value = true;
    try {
        if (target) {
            await api.put(`/market/prices/${encodeURIComponent(target.price_id)}`, { amount_minor: payload.amount_minor, channels: payload.channels });
            toast.success('已保存');
        } else {
            await api.post('/market/prices', { app_id: appStore.currentAppId, ...payload });
            toast.success('已新建');
        }
        formOpen.value = false;
        void loadPrices(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, target ? '保存失败，请稍后重试' : '新建失败，请稍后重试'));
    } finally {
        submitting.value = false;
    }
}

async function confirmRemove() {
    const target = removing.value;
    if (!target) return;
    deleting.value = true;
    try {
        await api.delete(`/market/prices/${encodeURIComponent(target.price_id)}`);
        toast.success('已删除');
        removing.value = null;
        void loadPrices(true);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败，请稍后重试'));
    } finally {
        deleting.value = false;
    }
}
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <Button
            v-if="timeLine"
            data-testid="price-tier-button"
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="!appStore.currentAppId"
            @click="tierOpen = true"
        >
            <Layers class="w-3.5 h-3.5 mr-1.5" /> 档位功能
        </Button>
        <HoverTooltip :content="full ? `已到上限 ${maxRows} 行` : ''" :disabled="!full">
            <span class="hidden sm:inline-flex">
                <Button
                    data-testid="price-create-button"
                    variant="outline"
                    size="sm"
                    class="app-control-panel h-8 text-xs"
                    :disabled="!canCreate"
                    @click="openCreate"
                >
                    <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建价目
                </Button>
            </span>
        </HoverTooltip>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="price-header-refresh" label="刷新商品定价" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refreshPrices">
        <Button
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="isRefreshing || !appStore.currentAppId"
            @click="refreshPrices"
        >
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="hasAppFilterActions && appStore.currentAppId" to="#app-filter-actions" defer>
        <Button
            v-if="timeLine"
            data-testid="price-mobile-tier-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="档位功能"
            @click="tierOpen = true"
        >
            <Layers class="w-3.5 h-3.5" />
        </Button>
        <Button
            data-testid="price-mobile-create-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="新建价目"
            :disabled="!canCreate"
            @click="openCreate"
        >
            <Plus class="w-3.5 h-3.5" />
        </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="商品定价说明">
            <Button data-testid="price-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="商品定价说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="price-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold font-mono tabular-nums text-foreground">{{ rows.length }}</span> 行，上限 <span class="font-mono tabular-nums">{{ maxRows }}</span>
        </span>
    </Teleport>

    <div data-testid="pricing-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <ListSearchToolbar
            v-model="search"
            search-id="price-search"
            search-label="搜索价目"
            search-placeholder="搜索发放内容、原始写法或版本"
            mobile-search-placeholder="搜索价目"
            :disabled="!appStore.currentAppId"
        />

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="price-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="price-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" data-testid="price-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <template v-else>
                    <ListLoadingState v-if="loading" />
                    <ListErrorState v-else-if="loadError && rows.length === 0" title="商品定价暂时不可用" :message="loadError" @retry="loadPrices()" />
                    <div v-else class="space-y-4">
                        <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的价目" :message="loadError" @retry="refreshPrices" />
                        <ListEmptyState v-if="rows.length === 0" data-testid="price-empty" :icon="Tag" message="还没有价目" compact>
                            <Button data-testid="price-empty-create" variant="outline" size="sm" :disabled="!canCreate" @click="openCreate">
                                <Plus class="w-3.5 h-3.5 mr-1.5" /> 新建价目
                            </Button>
                        </ListEmptyState>
                        <ListEmptyState v-else-if="filtered.length === 0" data-testid="price-empty-filtered" :icon="SearchX" message="没有符合条件的价目" compact>
                            <Button data-testid="price-clear-search" variant="outline" size="sm" @click="search = ''">清除搜索</Button>
                        </ListEmptyState>
                        <Card v-else data-testid="price-card" class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-0">
                                <ListColumnHeader data-test-id="price-list-header" :columns="PRICE_LIST_COLUMNS" :headings="PRICE_LIST_HEADINGS" />
                                <div data-testid="price-list" class="divide-y">
                                    <section v-for="group in groups" :key="group.type" data-testid="price-group" :data-type="group.type" class="divide-y">
                                        <div data-testid="price-group-header" class="flex items-center gap-2 bg-muted/20 px-3 py-2 text-xs">
                                            <component :is="PRICE_TYPE_ICONS[group.type] ?? Tag" class="h-3.5 w-3.5 shrink-0 text-primary" />
                                            <span data-testid="price-group-name" class="font-semibold text-foreground">{{ group.label }}</span>
                                            <span data-testid="price-group-count" class="font-mono tabular-nums text-muted-foreground">{{ group.entries.length }} 行</span>
                                        </div>
                                        <PriceRowItem
                                            v-for="entry in group.entries"
                                            :key="entry.row.price_id"
                                            :entry="entry"
                                            @edit="openEdit"
                                            @remove="removing = $event"
                                        />
                                    </section>
                                </div>
                            </CardContent>
                        </Card>
                    </div>
                </template>
            </div>
        </div>
    </div>

    <PriceFormDialog
        :open="formOpen"
        :row="editing"
        :item-types="itemTypes"
        :editions="editions"
        :feat-codes="featCodes"
        :submitting="submitting"
        @update:open="formOpen = $event"
        @submit="submit"
    />

    <PriceTierDialog
        :open="tierOpen"
        :app-id="appStore.currentAppId"
        @update:open="tierOpen = $event"
        @saved="loadPrices(true)"
    />

    <ActionConfirmDialog
        :open="removing !== null"
        data-test-id="price-delete"
        :icon="Trash2"
        icon-class="text-destructive"
        title="删除价目"
        :description="`删除价目 ${removingText}`"
        notice="删除后这一项立即停售；已成交的单与已发的卡不受影响"
        notice-short="已成交的单与已发的卡不受影响"
        confirm-text="删除"
        confirm-variant="destructive"
        :is-processing="deleting"
        @update:open="open => { if (!open && !deleting) removing = null; }"
        @confirm="confirmRemove"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="商品定价说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
