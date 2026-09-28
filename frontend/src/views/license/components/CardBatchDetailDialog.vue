<script setup lang="ts">
// CardBatchDetailDialog: one batch and each of its cards over the card list, without card numbers; the list keeps the batch, filter and page in its URL.
import { computed, nextTick, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { Ban, ChevronLeft, ChevronRight, CreditCard, Layers, X } from 'lucide-vue-next';
import FilterTabs from '@/components/FilterTabs.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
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
import CardBatchCounts from './CardBatchCounts.vue';
import CardBatchSourceBadge from './CardBatchSourceBadge.vue';
import CardRevokeActions from './CardRevokeActions.vue';
import { OWNER_CARD_BATCH_PORTAL, type CardBatchPortal } from './cardBatchPortal';
import { LICENSE_DETAIL_DIALOG_CLASS, focusDetailDialog } from './detailDialogClass';

// A batch holds up to a thousand cards; the dialog shows them fifty at a time.
const CARD_PAGE_SIZE = 50;

const stateClasses: Record<CardState, string> = {
    unused: 'bg-primary/10 text-primary',
    redeemed: 'bg-success/10 text-success',
    expired: 'bg-muted text-muted-foreground',
    revoked: 'bg-destructive/10 text-destructive',
};

const selectTriggerClass = 'app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden';

const props = withDefaults(defineProps<{
    // The batch to show; empty closes the dialog.
    batchId: string;
    // The card state filter and the card page, as the list keeps them in its URL.
    state?: string;
    page?: number;
    portal?: CardBatchPortal;
}>(), {
    state: '',
    page: 1,
    portal: () => OWNER_CARD_BATCH_PORTAL,
});

const emit = defineEmits<{
    'update:state': [state: CardStateFilter];
    'update:page': [page: number];
    close: [];
    revoked: [];
}>();

const router = useRouter();
// The content reaches under the scrollbar so its edges stay on the header's edges.
const scrollbarAlignment = useScrollbarContentAlignment();

const stateFilter = computed<CardStateFilter>(() => CARD_STATE_FILTERS.some(option => option.value === props.state) ? props.state as CardStateFilter : 'all');

// The batch whose data is on screen. It outlives a close so the content stays put while the dialog
// fades out, and it guards against a late answer for a batch no longer shown.
const shownId = ref('');
const batch = ref<CardBatch | null>(null);
const loadError = ref('');
const notFound = ref(false);
const cards = ref<CardBatchCard[] | null>(null);
const cardsError = ref('');
const revokeActions = ref<InstanceType<typeof CardRevokeActions> | null>(null);
const cardToolbar = ref<HTMLElement | null>(null);

const cardPages = computed(() => Math.max(1, Math.ceil((cards.value?.length ?? 0) / CARD_PAGE_SIZE)));
const cardPage = computed(() => Math.min(Math.max(props.page, 1), cardPages.value));
const pagedCards = computed(() => (cards.value ?? []).slice((cardPage.value - 1) * CARD_PAGE_SIZE, cardPage.value * CARD_PAGE_SIZE));
const revocable = computed(() => props.portal.revoke && batch.value !== null && batch.value.counts.revoked < batch.value.counts.total);
// Without revoking, the card rows drop their action column instead of keeping it empty.
const cardGridClass = computed(() => props.portal.revoke
    ? 'grid-cols-[48px_minmax(0,1fr)_32px] lg:grid-cols-[64px_96px_minmax(200px,1.5fr)_160px_160px_56px]'
    : 'grid-cols-[48px_minmax(0,1fr)] lg:grid-cols-[64px_96px_minmax(200px,1.5fr)_160px_160px]');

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

function batchPath(id: string) {
    return `${props.portal.apiBase}/${encodeURIComponent(id)}`;
}

// Without a batch the dialog shows loading until one of notFound or loadError is set.
async function loadBatch() {
    const id = shownId.value;
    loadError.value = '';
    notFound.value = false;
    try {
        const response = await api.get(batchPath(id));
        if (id === shownId.value) batch.value = response.data;
    } catch (err: unknown) {
        if (id !== shownId.value) return;
        const status = getErrorStatus(err);
        if (status === 404 || status === 403) {
            notFound.value = true;
            batch.value = null;
        } else {
            loadError.value = getErrorMessage(err, '加载批次失败');
        }
    }
}

// Reads the cards under the filter in the URL. The page stays where the URL puts it, so a reload
// after a revocation keeps the admin where they were; a page past the end falls back to the last one.
async function loadCards() {
    const id = shownId.value;
    const state = stateFilter.value;
    cardsError.value = '';
    cards.value = null;
    try {
        const params = state === 'all' ? {} : { state };
        const items = (await api.get(`${batchPath(id)}/cards`, { params })).data.items || [];
        if (id !== shownId.value || state !== stateFilter.value) return;
        cards.value = items;
        if (props.page !== cardPage.value) emit('update:page', cardPage.value);
    } catch (err: unknown) {
        if (id === shownId.value && state === stateFilter.value) cardsError.value = getErrorMessage(err, '加载卡片失败，请稍后重试');
    }
}

async function loadAll() {
    await loadBatch();
    if (batch.value) await loadCards();
}

// Every open reads fresh data. Reopening the same batch keeps its summary on screen while it
// reloads; another batch starts from the loading state.
function openBatch(id: string) {
    if (id !== shownId.value) batch.value = null;
    shownId.value = id;
    cards.value = null;
    cardsError.value = '';
    void loadAll();
}

watch([() => props.batchId, stateFilter], ([id, state], previous) => {
    if (!id) {
        // Closing by browser back also closes the confirms opened from the dialog.
        revokeActions.value?.dismiss();
        return;
    }
    if (id !== previous?.[0]) {
        openBatch(id);
    } else if (state !== previous?.[1] && batch.value) {
        void loadCards();
    }
}, { immediate: true });

function onOpenChange(open: boolean) {
    if (!open) emit('close');
}

// A new filter starts from the first page; the list drops the page from the URL along with it.
function switchState(value: unknown) {
    const state = String(value);
    if (state !== stateFilter.value && CARD_STATE_FILTERS.some(option => option.value === state)) emit('update:state', state as CardStateFilter);
}

// Paging from the bottom of the list brings the next page's first card into view once it shows.
let scrollOnPage = false;
function goToCardPage(target: number) {
    const next = Math.min(Math.max(target, 1), cardPages.value);
    if (next === cardPage.value) return;
    scrollOnPage = true;
    emit('update:page', next);
}

watch(cardPage, () => {
    if (!scrollOnPage) return;
    scrollOnPage = false;
    void nextTick(() => cardToolbar.value?.scrollIntoView?.({ block: 'start' }));
});

// The redeemer's profile opens over the user list; this dialog's state stays in the card list URL,
// so going back reopens it where it was.
function openUser(userId: string) {
    void router.push({ path: props.portal.usersPath, query: { user: userId } });
}

function cardTimeText(card: CardBatchCard): string {
    return card.redeemed_at ? `兑换 ${formatDateTime(card.redeemed_at)}` : `期限 ${formatDateTime(card.expires_at, 'date')}`;
}

function onRevoked() {
    void loadBatch();
    void loadCards();
    emit('revoked');
}
</script>

<template>
    <Dialog :open="Boolean(batchId)" @update:open="onOpenChange">
        <DialogContent data-testid="card-batch-detail-dialog" :show-close="false" :class="LICENSE_DETAIL_DIALOG_CLASS" @open-auto-focus="focusDetailDialog">
            <div data-testid="card-batch-detail-header" class="flex min-w-0 shrink-0 items-center gap-3 px-4 pt-4 sm:px-6 sm:pt-5">
                <template v-if="batch">
                    <div class="min-w-0 flex-1">
                        <div class="flex min-w-0 items-center gap-2">
                            <CardBatchSourceBadge :source="batch.source" />
                            <DialogTitle data-testid="card-batch-detail-order-no" class="truncate font-mono text-sm font-bold tracking-normal text-foreground">{{ batch.order_no }}</DialogTitle>
                        </div>
                        <DialogDescription as="div" class="mt-1">
                            <CardBatchCounts :counts="batch.counts" />
                        </DialogDescription>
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
                </template>
                <template v-else>
                    <DialogTitle class="sr-only">批次详情</DialogTitle>
                    <DialogDescription class="sr-only">卡密批次详情</DialogDescription>
                    <!-- As tall as the order block, so the close button does not move when the batch arrives. -->
                    <div class="h-11 flex-1" />
                </template>
                <TooltipButton data-testid="card-batch-detail-close" label="关闭" variant="ghost" size="icon" class="h-8 w-8 shrink-0 text-muted-foreground hover:text-foreground" @click="emit('close')">
                    <X class="w-4 h-4" />
                </TooltipButton>
            </div>

            <div v-if="!batch" class="px-4 pb-4 pt-3 sm:px-6 sm:pb-6">
                <ListEmptyState v-if="notFound" :icon="Layers" message="批次不存在" compact>
                    <Button data-testid="card-batch-detail-not-found-close" variant="outline" size="sm" @click="emit('close')">关闭</Button>
                </ListEmptyState>
                <ListErrorState v-else-if="loadError" title="批次暂时不可用" :message="loadError" @retry="loadAll" />
                <ListLoadingState v-else />
            </div>

            <div
                v-else
                :ref="scrollbarAlignment.setScrollContainer"
                data-testid="card-batch-detail-body"
                class="min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-4 pb-4 pt-4 sm:px-6 sm:pb-6"
            >
                <div :ref="scrollbarAlignment.setContentContainer" data-testid="card-batch-detail-content" class="space-y-3 md:space-y-4">
                    <Card class="shadow-none border-border/60">
                        <CardContent data-testid="card-batch-summary" class="grid grid-cols-2 gap-x-6 gap-y-3 p-4 xl:grid-cols-4">
                            <div v-for="row in summaryRows" :key="row.label" class="min-w-0">
                                <p class="text-[10px] font-bold text-muted-foreground">{{ row.label }}</p>
                                <p class="mt-0.5 break-all text-sm text-foreground">{{ row.value }}</p>
                            </div>
                        </CardContent>
                    </Card>

                    <div ref="cardToolbar" data-testid="card-batch-card-toolbar" class="flex items-center gap-2">
                        <Label id="card-batch-state-filter-label" class="sr-only">筛选卡片状态</Label>
                        <Select :model-value="stateFilter" @update:model-value="switchState">
                            <SelectTrigger data-testid="card-batch-state-filter-select" :class="selectTriggerClass" aria-labelledby="card-batch-state-filter-label">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent align="start">
                                <SelectItem v-for="option in CARD_STATE_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                            </SelectContent>
                        </Select>
                        <FilterTabs
                            :model-value="stateFilter"
                            :options="CARD_STATE_FILTERS"
                            ariaLabel="筛选卡片状态"
                            test-id="card-batch-state-filters"
                            option-test-id-prefix="card-batch-state-filter"
                            class="hidden sm:inline-flex"
                            @update:model-value="switchState"
                        />
                    </div>

                    <ListErrorState v-if="cardsError" title="卡片暂时不可用" :message="cardsError" @retry="loadCards()" />
                    <ListLoadingState v-else-if="!cards" />
                    <ListEmptyState v-else-if="cards.length === 0" data-testid="card-batch-cards-empty" :icon="CreditCard" message="没有这种状态的卡" compact>
                        <Button v-if="stateFilter !== 'all'" data-testid="card-batch-show-all" variant="outline" size="sm" @click="switchState('all')">看全部卡片</Button>
                    </ListEmptyState>
                    <Card v-else class="shadow-none border-border/60">
                        <CardContent class="p-0">
                            <div data-testid="card-batch-cards" class="divide-y">
                                <div
                                    v-for="card in pagedCards"
                                    :key="card.id"
                                    data-testid="card-batch-card"
                                    :class="['grid items-center gap-x-3 gap-y-1 px-3 py-2.5 text-sm lg:items-stretch lg:gap-0 lg:divide-x lg:divide-border/60 lg:px-0 lg:py-0', cardGridClass]"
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
                                    <div v-if="portal.revoke" data-testid="card-batch-card-actions" class="col-start-3 row-span-2 row-start-1 flex justify-end lg:col-auto lg:row-auto lg:items-center lg:p-3 lg:py-2">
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
            </div>
        </DialogContent>
    </Dialog>

    <!-- The confirm dialogs open after the detail dialog, so they stack on top of it. -->
    <CardRevokeActions v-if="portal.revoke" ref="revokeActions" @revoked="onRevoked" />
</template>
