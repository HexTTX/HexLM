<script setup lang="ts">
// CardBatchList: cards one row per batch, for the owner's console and, scoped to the agent's own
// batches without revoking, for the agent portal; card numbers are never shown here.
import { computed, onMounted, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { useRouter } from 'vue-router';
import { AlertTriangle, ChevronLeft, ChevronRight, CreditCard, SearchX, TicketPlus } from 'lucide-vue-next';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useQueryDialog } from '@/composables/useQueryDialog';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import { takeAdminRoutePrefetch } from '@/lib/adminRoutePrefetch';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import type { CardBatch, CardBatchSourceFilter, CardStateFilter, TrialCardAllowance } from '@/types/cardBatch';
import { getErrorMessage } from '@/utils/errors';
import CardBatchDetailDialog from './components/CardBatchDetailDialog.vue';
import CardBatchListToolbar from './components/CardBatchListToolbar.vue';
import CardBatchRowItem from './components/CardBatchRowItem.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import { CARD_BATCH_LIST_COLUMNS, CARD_BATCH_LIST_HEADINGS } from './components/cardBatchListGrid';
import CardLookupDialog from './components/CardLookupDialog.vue';
import CardRevokeActions from './components/CardRevokeActions.vue';
import TrialCardIssueDialog from './components/TrialCardIssueDialog.vue';
import UserHelpDialog from './components/UserHelpDialog.vue';
import { useCardBatchPortal } from './components/cardBatchPortal';

const PAGE_SIZE = 20;

const HELP_PAGES = [
    '【按批次看卡】\n• 一行是一个批次，也就是一张订单底下的那一批卡：商城订单、端内买的换机码、游商批发单、发放试用卡时建的零金额单\n• 后台只存卡号的哈希，看不到卡号；卡号只在买家的订单页和发卡当次的弹窗里出现\n• 点进批次能看到每一张卡的状态、谁兑换的、什么时候兑换或吊销',
    '【发试用卡】\n• 免费发出去的卡都是试用卡：拉新、给老用户送时长、活动赠送都走这里，用途备注写明原因\n• 同时在外（没兑换、没过期、没吊销）的试用卡有上限，到顶了要等已发的卡兑换或过期\n• 计时的软件线发时长，计点的软件线发币；试用卡不发永久',
    '【吊销】\n• 盗刷发出、发错批次、渠道跑路时用：可以吊销整批，也可以按卡号或在批次里逐张吊销\n• 没兑换的卡当场作废；已兑换的扣回这张卡给的时长或币，最多扣到零\n• 冻结是停一个人，吊销是收回卡；卡还没兑换时不挂任何人，只能靠吊销',
];

const router = useRouter();
const toast = useToast();
const appStore = useAppStore();
const latestAppRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();
const portal = useCardBatchPortal();

const batches = ref<CardBatch[]>([]);
const total = ref(0);
const page = ref(1);
const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const allowance = ref<TrialCardAllowance | null>(null);
const allowanceUnavailable = ref(false);

const sourceFilter = ref<CardBatchSourceFilter>('all');
const keyword = ref('');

const issueOpen = ref(false);
const lookupOpen = ref(false);
const helpIndex = ref<number | null>(null);
const revokeActions = ref<InstanceType<typeof CardRevokeActions> | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
const filtered = computed(() => sourceFilter.value !== 'all' || keyword.value.trim() !== '');

// Only the owner's console prefetches the first page; the agent portal reads its own API.
const initialPrefetchAppId = portal.value.agent ? null : appStore.currentAppId;
const initialPrefetchedList = initialPrefetchAppId ? takeAdminRoutePrefetch('/license/cards', initialPrefetchAppId)?.list : undefined;

async function loadBatches(refresh = false) {
    const request = latestAppRequest.start();
    if (!request.appId) {
        batches.value = [];
        total.value = 0;
        allowance.value = null;
        allowanceUnavailable.value = false;
        loadError.value = '';
        loading.value = false;
        isRefreshing.value = false;
        return false;
    }
    if (refresh && batches.value.length > 0) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
        batches.value = [];
        total.value = 0;
    }
    loadError.value = '';
    void loadAllowance(request.appId);
    try {
        const params: Record<string, string | number> = { app_id: request.appId, page: page.value, page_size: PAGE_SIZE };
        if (sourceFilter.value !== 'all') params.source = sourceFilter.value;
        if (keyword.value.trim()) params.keyword = keyword.value.trim();
        const response = await api.get(portal.value.apiBase, { params });
        if (!request.isCurrent()) return false;
        batches.value = response.data.items || [];
        total.value = response.data.total || 0;
        return true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return false;
        // The error card or the stale-data banner already says what went wrong; no extra toast.
        loadError.value = getErrorMessage(err, '加载卡密批次失败，请稍后重试');
        return false;
    } finally {
        if (request.isCurrent()) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

// The footer's trial count is a hint; failing to read it says so but never blocks the list.
async function loadAllowance(appId: string) {
    try {
        const response = await api.get(`${portal.value.apiBase}/allowance`, { params: { app_id: appId } });
        if (appStore.currentAppId !== appId) return;
        allowance.value = response.data;
        allowanceUnavailable.value = false;
    } catch {
        if (appStore.currentAppId !== appId) return;
        allowance.value = null;
        allowanceUnavailable.value = true;
    }
}

function clearFilters() {
    sourceFilter.value = 'all';
    keyword.value = '';
}

async function refreshBatches() {
    if (await loadBatches(true)) toast.success('卡密批次已刷新');
}

const reloadFromFirstPage = useDebounceFn(() => {
    page.value = 1;
    void loadBatches();
}, 300);

watch(() => appStore.currentAppId, () => {
    page.value = 1;
    void loadBatches();
});
watch([sourceFilter, keyword], () => {
    void reloadFromFirstPage();
});

function applyInitialPrefetch() {
    if (!initialPrefetchedList || !initialPrefetchAppId || appStore.currentAppId !== initialPrefetchAppId) return false;
    batches.value = initialPrefetchedList.items as CardBatch[];
    total.value = initialPrefetchedList.total;
    void loadAllowance(initialPrefetchAppId);
    return true;
}

onMounted(() => {
    if (!applyInitialPrefetch()) void loadBatches();
});

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void loadBatches();
}

// The open batch, its card filter and its card page live in the URL next to the list's own query,
// under names the list does not use.
const detail = useQueryDialog(['batch', 'batch_state', 'batch_page']);
const detailBatchId = detail.openId;
const detailState = computed(() => detail.param('batch_state'));
const detailPage = computed(() => {
    const value = Number(detail.param('batch_page'));
    return Number.isInteger(value) && value > 1 ? value : 1;
});

function openBatch(batchId: string) {
    lookupOpen.value = false;
    detail.open(batchId);
}

// A new filter starts from the first page.
function switchDetailState(state: CardStateFilter) {
    detail.update({ batch_state: state === 'all' ? '' : state, batch_page: '' });
}

function switchDetailPage(page: number) {
    detail.update({ batch_page: page > 1 ? String(page) : '' });
}

function openUser(userId: string) {
    lookupOpen.value = false;
    void router.push({ path: portal.value.usersPath, query: { user: userId } });
}
</script>

<template>
    <div data-testid="card-batch-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <CardBatchListToolbar
            v-model:source-filter="sourceFilter"
            v-model:keyword="keyword"
            :current-app-id="appStore.currentAppId"
            :total="total"
            :allowance="allowance"
            :allowance-unavailable="allowanceUnavailable"
            :is-refreshing="isRefreshing"
            :sources="portal.sources"
            @issue="issueOpen = true"
            @lookup="lookupOpen = true"
            @refresh="refreshBatches"
            @help="helpIndex = 0"
        />

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="card-batch-list-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="card-batch-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loading" />
                <ListEmptyState v-else-if="!appStore.currentAppId" data-testid="card-batch-empty-lines" :icon="AlertTriangle" :message="portal.noLines" compact />
                <ListErrorState v-else-if="loadError && batches.length === 0" title="卡密批次暂时不可用" :message="loadError" @retry="loadBatches()" />
                <div v-else class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的卡密批次" :message="loadError" @retry="refreshBatches" />
                    <ListEmptyState v-if="batches.length === 0 && filtered" data-testid="card-batch-empty-filtered" :icon="SearchX" message="没有匹配的批次" compact>
                        <Button data-testid="card-batch-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <ListEmptyState v-else-if="batches.length === 0" data-testid="card-batch-empty" :icon="CreditCard" message="还没有卡密批次" compact>
                        <Button data-testid="card-batch-empty-issue" variant="outline" size="sm" @click="issueOpen = true">
                            <TicketPlus class="w-3.5 h-3.5 mr-1.5" /> 发试用卡
                        </Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader data-test-id="card-batch-list-header" :columns="CARD_BATCH_LIST_COLUMNS" :headings="CARD_BATCH_LIST_HEADINGS" />
                            <div data-testid="card-batch-list" class="divide-y">
                                <CardBatchRowItem
                                    v-for="batch in batches"
                                    :key="batch.id"
                                    :batch="batch"
                                    :can-revoke="portal.revoke"
                                    @open="openBatch($event.id)"
                                    @revoke="revokeActions?.revokeBatch($event)"
                                />
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="text-muted-foreground">共 {{ total }} 批</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="card-batch-pagination-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span>{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="card-batch-pagination-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <CardRevokeActions v-if="portal.revoke" ref="revokeActions" @revoked="loadBatches(true)" />

    <CardBatchDetailDialog
        :batch-id="detailBatchId"
        :state="detailState"
        :page="detailPage"
        :portal="portal"
        @update:state="switchDetailState"
        @update:page="switchDetailPage"
        @close="detail.close"
        @revoked="loadBatches(true)"
    />

    <TrialCardIssueDialog
        :open="issueOpen"
        :app-id="appStore.currentAppId"
        :api-base="portal.apiBase"
        @update:open="issueOpen = $event"
        @issued="loadBatches(true)"
    />

    <CardLookupDialog
        :open="lookupOpen"
        :app-id="appStore.currentAppId"
        :portal="portal"
        @update:open="lookupOpen = $event"
        @open-batch="openBatch"
        @open-user="openUser"
        @changed="loadBatches(true)"
    />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="卡密管理说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
