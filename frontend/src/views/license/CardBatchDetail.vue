<script setup lang="ts">
// CardBatchDetail: one batch and each of its cards, without their numbers.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ArrowLeft, Ban, ChevronLeft, ChevronRight, CreditCard, Layers } from 'lucide-vue-next';
import FilterTabs from '@/components/FilterTabs.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import api from '@/lib/axios';
import { cn } from '@/lib/utils';
import { endUserDisplayName } from '@/types/endUser';
import {
    CARD_STATE_FILTERS,
    CARD_STATE_LABELS,
    cardBatchGrantText,
    type CardBatch,
    type CardBatchCard,
    type CardState,
    type CardStateFilter,
} from '@/types/cardBatch';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import CardBatchCounts from './components/CardBatchCounts.vue';
import CardBatchSourceBadge from './components/CardBatchSourceBadge.vue';
import CardRevokeActions from './components/CardRevokeActions.vue';

const route = useRoute();
const router = useRouter();

const batchId = computed(() => String(route.params.id || ''));
const basePath = computed(() => `/license/cards/${encodeURIComponent(batchId.value)}`);

const batch = ref<CardBatch | null>(null);
const loading = ref(true);
const loadError = ref('');
const notFound = ref(false);
const cards = ref<CardBatchCard[] | null>(null);
const cardsError = ref('');
const stateFilter = ref<CardStateFilter>('all');
const revokeActions = ref<InstanceType<typeof CardRevokeActions> | null>(null);

const stateClasses: Record<CardState, string> = {
    unused: 'bg-primary/10 text-primary',
    redeemed: 'bg-success/10 text-success',
    expired: 'bg-muted text-muted-foreground',
    revoked: 'bg-destructive/10 text-destructive',
};

// A batch holds up to a thousand cards; the page shows them fifty at a time.
const CARD_PAGE_SIZE = 50;

const cardPage = ref(1);
const cardToolbar = ref<HTMLElement | null>(null);
const cardPages = computed(() => Math.max(1, Math.ceil((cards.value?.length ?? 0) / CARD_PAGE_SIZE)));
const pagedCards = computed(() => (cards.value ?? []).slice((cardPage.value - 1) * CARD_PAGE_SIZE, cardPage.value * CARD_PAGE_SIZE));
const revocable = computed(() => batch.value !== null && batch.value.counts.revoked < batch.value.counts.total);
const selectTriggerClass = 'app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden';

const summaryRows = computed(() => {
    const value = batch.value;
    if (!value) return [];
    const handler = value.handler_kind === 'agent'
        ? `游商 ${value.handler_name || '已删除'}`
        : value.handler_kind === 'operator' ? value.handler_name || '后台' : '—';
    return [
        { label: '每张给', value: cardBatchGrantText(value) },
        { label: '卡的种类', value: value.kind === 'trial' ? '试用卡' : '付费卡' },
        // A trial batch has no product; its order name only repeats the grant as an internal code.
        ...(value.source === 'trial_issue' ? [] : [{ label: '商品', value: value.product_name || '—' }]),
        { label: '兑换期限', value: value.expires_at ? formatDateTime(value.expires_at) : '—' },
        { label: '经手人', value: handler },
        { label: '创建时间', value: formatDateTime(value.created_at) },
        { label: '备注', value: value.remark || '—' },
    ];
});

async function loadBatch() {
    loading.value = true;
    loadError.value = '';
    notFound.value = false;
    try {
        batch.value = (await api.get(basePath.value)).data;
    } catch (err: unknown) {
        const status = getErrorStatus(err);
        if (status === 404 || status === 403) {
            notFound.value = true;
        } else {
            loadError.value = getErrorMessage(err, '加载批次失败');
        }
    } finally {
        loading.value = false;
    }
}

// keepPage leaves the admin on the page they were reading, for a reload after a revocation.
async function loadCards(keepPage = false) {
    cardsError.value = '';
    cards.value = null;
    if (!keepPage) cardPage.value = 1;
    try {
        const params = stateFilter.value === 'all' ? {} : { state: stateFilter.value };
        cards.value = (await api.get(`${basePath.value}/cards`, { params })).data.items || [];
        cardPage.value = Math.min(cardPage.value, cardPages.value);
    } catch (err: unknown) {
        cardsError.value = getErrorMessage(err, '加载卡片失败，请稍后重试');
    }
}

async function loadAll() {
    await loadBatch();
    if (batch.value && !notFound.value) await loadCards();
}

watch(stateFilter, () => void loadCards());
watch(batchId, () => {
    batch.value = null;
    stateFilter.value = 'all';
    void loadAll();
});

onMounted(() => void loadAll());

function goBack() {
    void router.push('/license/cards');
}

function openUser(userId: string) {
    void router.push(`/license/users/${encodeURIComponent(userId)}`);
}

function cardTimeText(card: CardBatchCard): string {
    return card.redeemed_at ? `兑换 ${formatDateTime(card.redeemed_at)}` : `期限 ${formatDateTime(card.expires_at, 'date')}`;
}

// Paging from the bottom of the list brings the next page's first card into view.
function goToCardPage(target: number) {
    cardPage.value = Math.min(Math.max(target, 1), cardPages.value);
    void nextTick(() => cardToolbar.value?.scrollIntoView?.({ block: 'start' }));
}

function onRevoked() {
    void loadBatch();
    void loadCards(true);
}
</script>

<template>
    <div data-testid="card-batch-detail-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <ListLoadingState v-if="loading && !batch" />
        <ListEmptyState v-else-if="notFound" :icon="Layers" message="批次不存在" compact>
            <Button variant="outline" size="sm" @click="goBack">返回卡密管理</Button>
        </ListEmptyState>
        <ListErrorState v-else-if="loadError && !batch" title="批次暂时不可用" :message="loadError" @retry="loadAll" />

        <template v-else-if="batch">
            <div data-testid="card-batch-detail-header" class="flex min-w-0 items-center gap-3">
                <TooltipButton data-testid="card-batch-detail-back" label="返回卡密管理" variant="ghost" size="icon" class="h-8 w-8 shrink-0" @click="goBack">
                    <ArrowLeft class="w-4 h-4" />
                </TooltipButton>
                <div class="min-w-0 flex-1">
                    <div class="flex min-w-0 items-center gap-2">
                        <CardBatchSourceBadge :source="batch.source" />
                        <h2 data-testid="card-batch-detail-order-no" class="truncate font-mono text-sm font-bold text-foreground">{{ batch.order_no }}</h2>
                    </div>
                    <CardBatchCounts :counts="batch.counts" class="mt-1" />
                </div>
                <template v-if="revocable">
                    <Button
                        data-testid="card-batch-detail-revoke"
                        variant="outline"
                        size="sm"
                        class="hidden h-8 shrink-0 text-xs text-destructive hover:text-destructive sm:inline-flex"
                        @click="revokeActions?.revokeBatch(batch)"
                    >
                        <Ban class="w-3.5 h-3.5 mr-1.5" /> 吊销整批
                    </Button>
                    <TooltipButton
                        data-testid="card-batch-detail-revoke-mobile"
                        label="吊销整批"
                        variant="outline"
                        size="icon"
                        class="h-8 w-8 shrink-0 text-destructive hover:text-destructive sm:hidden"
                        @click="revokeActions?.revokeBatch(batch)"
                    >
                        <Ban class="w-4 h-4" />
                    </TooltipButton>
                </template>
            </div>

            <div class="-mx-3 min-h-0 flex-1 space-y-3 overflow-y-auto px-3 md:-mx-4 md:space-y-4 md:px-4">
                <Card class="app-content-panel shadow-none border-muted">
                    <CardContent data-testid="card-batch-summary" class="grid grid-cols-2 gap-x-6 gap-y-3 p-4 xl:grid-cols-4">
                        <div v-for="row in summaryRows" :key="row.label" class="min-w-0">
                            <p class="text-[10px] font-bold text-muted-foreground">{{ row.label }}</p>
                            <p class="mt-0.5 break-all text-sm text-foreground">{{ row.value }}</p>
                        </div>
                    </CardContent>
                </Card>

                <div ref="cardToolbar" data-testid="card-batch-card-toolbar" class="flex items-center gap-2">
                    <Label id="card-batch-state-filter-label" class="sr-only">筛选卡片状态</Label>
                    <Select v-model="stateFilter">
                        <SelectTrigger data-testid="card-batch-state-filter-select" :class="selectTriggerClass" aria-labelledby="card-batch-state-filter-label">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent align="start">
                            <SelectItem v-for="option in CARD_STATE_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                        </SelectContent>
                    </Select>
                    <FilterTabs
                        v-model="stateFilter"
                        :options="CARD_STATE_FILTERS"
                        ariaLabel="筛选卡片状态"
                        test-id="card-batch-state-filters"
                        option-test-id-prefix="card-batch-state-filter"
                        class="hidden sm:inline-flex"
                    />
                </div>

                <ListErrorState v-if="cardsError" title="卡片暂时不可用" :message="cardsError" @retry="loadCards()" />
                <ListLoadingState v-else-if="!cards" />
                <ListEmptyState v-else-if="cards.length === 0" data-testid="card-batch-cards-empty" :icon="CreditCard" message="没有这种状态的卡" compact>
                    <Button v-if="stateFilter !== 'all'" data-testid="card-batch-show-all" variant="outline" size="sm" @click="stateFilter = 'all'">看全部卡片</Button>
                </ListEmptyState>
                <Card v-else class="app-content-panel shadow-none border-muted">
                    <CardContent class="p-0">
                        <div data-testid="card-batch-cards" class="divide-y">
                            <div
                                v-for="card in pagedCards"
                                :key="card.id"
                                data-testid="card-batch-card"
                                class="grid grid-cols-[48px_minmax(0,1fr)_32px] items-center gap-x-3 gap-y-1 px-3 py-2.5 text-sm lg:grid-cols-[64px_96px_minmax(200px,1.5fr)_160px_160px_56px] lg:items-stretch lg:gap-0 lg:divide-x lg:divide-border/60 lg:px-0 lg:py-0"
                            >
                                <div data-testid="card-batch-card-index" class="row-span-2 text-xs font-semibold text-muted-foreground lg:row-span-1 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">#{{ card.index }}</div>
                                <div data-testid="card-batch-card-state" class="flex min-w-0 items-center gap-2 lg:justify-center lg:p-3 lg:py-2">
                                    <Badge :class="cn('h-5 border-transparent text-[10px] shadow-none', stateClasses[card.state])">{{ CARD_STATE_LABELS[card.state] }}</Badge>
                                    <span class="truncate text-xs text-muted-foreground lg:hidden">{{ card.redeemed_by ? endUserDisplayName(card.redeemed_by) : '' }}</span>
                                </div>
                                <div data-testid="card-batch-card-redeemer" class="hidden min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                                    <button
                                        v-if="card.redeemed_by"
                                        type="button"
                                        data-testid="card-batch-card-redeemer-link"
                                        class="truncate text-sm text-primary hover:underline"
                                        @click="openUser(card.redeemed_by.id)"
                                    >
                                        {{ endUserDisplayName(card.redeemed_by) }}
                                    </button>
                                    <span v-else class="text-xs text-muted-foreground">{{ card.redeemed_at ? '已注销' : '—' }}</span>
                                </div>
                                <div data-testid="card-batch-card-redeemed-at" class="col-start-2 min-w-0 text-xs text-muted-foreground lg:col-auto lg:flex lg:items-center lg:p-3 lg:py-2">
                                    <span class="truncate lg:hidden">{{ card.revoked_at ? `吊销 ${formatDateTime(card.revoked_at)}` : cardTimeText(card) }}</span>
                                    <span class="hidden truncate lg:inline">{{ cardTimeText(card) }}</span>
                                </div>
                                <div data-testid="card-batch-card-revoked-at" class="hidden min-w-0 text-xs text-muted-foreground lg:flex lg:items-center lg:p-3 lg:py-2">
                                    <span class="truncate">{{ card.revoked_at ? `吊销 ${formatDateTime(card.revoked_at)}` : '—' }}</span>
                                </div>
                                <div data-testid="card-batch-card-actions" class="col-start-3 row-span-2 row-start-1 flex justify-end lg:col-auto lg:row-auto lg:items-center lg:p-3 lg:py-2">
                                    <TooltipButton
                                        v-if="card.state === 'unused' || card.state === 'redeemed'"
                                        data-testid="card-batch-card-revoke"
                                        label="吊销这张卡"
                                        variant="ghost"
                                        size="icon"
                                        class="h-8 w-8 text-muted-foreground hover:text-destructive"
                                        @click="revokeActions?.revokeCard(batch, card)"
                                    >
                                        <Ban class="w-4 h-4" />
                                    </TooltipButton>
                                    <span v-else class="h-8 w-8" aria-hidden="true" />
                                </div>
                            </div>
                        </div>
                    </CardContent>
                </Card>

                <div v-if="cards && cardPages > 1" data-testid="card-batch-card-pagination" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="text-muted-foreground">第 {{ (cardPage - 1) * CARD_PAGE_SIZE + 1 }}–{{ Math.min(cardPage * CARD_PAGE_SIZE, cards.length) }} 张，共 {{ cards.length }} 张</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="card-batch-card-previous" variant="outline" size="sm" aria-label="上一页" :disabled="cardPage <= 1" @click="goToCardPage(cardPage - 1)">
                            <ChevronLeft class="w-4 h-4" />
                        </Button>
                        <span>{{ cardPage }} / {{ cardPages }}</span>
                        <Button data-testid="card-batch-card-next" variant="outline" size="sm" aria-label="下一页" :disabled="cardPage >= cardPages" @click="goToCardPage(cardPage + 1)">
                            <ChevronRight class="w-4 h-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </template>
    </div>

    <CardRevokeActions ref="revokeActions" @revoked="onRevoked" />
</template>
