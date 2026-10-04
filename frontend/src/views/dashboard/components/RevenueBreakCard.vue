<script setup lang="ts">
// RevenueBreakCard: the business board's revenue break (FD 35.3): a range's receipts and refunds by
// item type and item, with each item's part of the net. The owner reads all of his lines or one,
// with chosen ranges; an agent reads his own share on his lines, a month at a time (FD 35.6).
import { computed, onMounted, ref } from 'vue';
import { ChartPie, Inbox, Tag } from 'lucide-vue-next';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Card, CardContent } from '@/components/ui/card';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { netFen } from '@/types/grade';
import { formatFen } from '@/types/pricing';
import {
    EMPTY_REVENUE_SUMMARY, revenueItemMeta, revenueShare, revenueTypeLabel, shareWords, type RevenueBreak,
} from '@/types/revenue';
import { shiftMonth } from '@/types/salesLedger';
import { getErrorMessage } from '@/utils/errors';
import LedgerPeriodNav from '@/views/audit/components/LedgerPeriodNav.vue';
import LedgerRangeDialog from '@/views/audit/components/LedgerRangeDialog.vue';
import { PRICE_TYPE_ICONS } from '@/views/market/components/priceTypeIcons';

const ALL = '__all__';

const props = withDefaults(defineProps<{
    endpoint: string;
    // The query parameter that narrows to one line: the owner's ledger calls it line.
    lineParam?: 'line' | 'app_id';
    customRange?: boolean;
}>(), {
    lineParam: 'line',
    customRange: true,
});

const appStore = useAppStore();

// The days shown; empty until the server names the current month.
const from = ref('');
const to = ref('');
const thisMonth = ref('');
const line = ref(ALL);
const result = ref<RevenueBreak | null>(null);
const loading = ref(true);
const loadError = ref('');
const refreshError = ref('');
const rangeOpen = ref(false);

const summary = computed(() => result.value?.summary ?? EMPTY_REVENUE_SUMMARY);
// Each item with its part of the net, null when none is drawn.
const groups = computed(() => (result.value?.groups ?? []).map(group => ({
    ...group,
    items: group.items.map(item => ({ ...item, share: revenueShare(item.net_minor, summary.value.net_minor) })),
})));
// Rows name their line only when more than one line is shown.
const withLine = computed(() => line.value === ALL && appStore.apps.length > 1);

let request = 0;
async function load() {
    const current = ++request;
    loading.value = true;
    try {
        const params: Record<string, string | undefined> = { from: from.value || undefined, to: to.value || undefined };
        if (line.value !== ALL) params[props.lineParam] = line.value;
        const response = await api.get<RevenueBreak>(props.endpoint, { params });
        if (current !== request) return;
        result.value = { ...response.data, groups: response.data.groups ?? [] };
        // The first answer names the current month; later ones echo the range asked for.
        if (!from.value) {
            thisMonth.value = response.data.from;
            from.value = response.data.from;
            to.value = response.data.to;
        }
        loadError.value = refreshError.value = '';
    } catch (err: unknown) {
        if (current !== request) return;
        const message = getErrorMessage(err, '营收构成暂时读不到，请稍后再试');
        // Content already shown stays; only the first load turns into the error card.
        if (result.value) refreshError.value = message;
        else loadError.value = message;
    } finally {
        if (current === request) loading.value = false;
    }
}

function setRange(nextFrom: string, nextTo: string) {
    from.value = nextFrom;
    to.value = nextTo;
    void load();
}

function shift(months: number) {
    const next = shiftMonth(from.value, months);
    setRange(next.from, next.to);
}

function backToMonths() {
    const month = shiftMonth(thisMonth.value || `${from.value.slice(0, 7)}-01`, 0);
    setRange(month.from, month.to);
}

function applyRange(nextFrom: string, nextTo: string) {
    rangeOpen.value = false;
    setRange(nextFrom, nextTo);
}

function pickLine(value: string) {
    line.value = value;
    void load();
}

onMounted(() => {
    void appStore.fetchApps();
    void load();
});

defineExpose({ load });
</script>

<template>
    <Card data-testid="revenue-panel" class="app-content-panel min-w-0 shrink-0 shadow-none border-muted">
        <CardContent class="space-y-3 p-4">
            <div class="flex items-center justify-between gap-2">
                <h3 class="flex min-w-0 items-center gap-2 text-sm font-semibold text-foreground">
                    <ChartPie class="h-4 w-4 shrink-0 text-primary" />
                    <span class="shrink-0">营收构成</span>
                </h3>
                <Select :model-value="line" @update:model-value="value => pickLine(String(value))">
                    <SelectTrigger
                        data-testid="revenue-line-select"
                        aria-label="软件线"
                        class="app-control-panel h-8 w-36 min-w-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 sm:w-44"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem :value="ALL">全部软件线</SelectItem>
                        <SelectItem v-for="app in appStore.apps" :key="app.app_id" :value="app.app_id">{{ app.name }}</SelectItem>
                    </SelectContent>
                </Select>
            </div>

            <ListErrorState v-if="loadError && !result" title="营收构成暂时不可用" :message="loadError" @retry="load" />
            <ListLoadingState v-else-if="!result" />
            <template v-else>
                <StaleDataAlert v-if="refreshError" embedded title="当前显示的是上次成功加载的营收" :message="refreshError" @retry="load" />
                <div data-testid="revenue-period-row" class="flex flex-col gap-3 rounded-lg border border-border/60 bg-muted/20 p-2 sm:flex-row sm:items-center sm:justify-between">
                    <LedgerPeriodNav
                        :from="from"
                        :to="to"
                        :this-month="thisMonth"
                        :custom-range="customRange"
                        test-prefix="revenue"
                        @shift="shift"
                        @custom="rangeOpen = true"
                        @monthly="backToMonths"
                    />
                    <dl data-testid="revenue-summary" class="grid grid-cols-3 gap-2 sm:flex sm:gap-6 sm:pr-2">
                        <div class="min-w-0 space-y-0.5 sm:text-right">
                            <dt class="truncate text-[11px] text-muted-foreground">收款 · {{ summary.receipt_count }} 笔</dt>
                            <dd data-testid="revenue-summary-receipts" class="truncate font-mono text-sm font-semibold text-foreground">{{ formatFen(summary.receipt_minor) }}</dd>
                        </div>
                        <div class="min-w-0 space-y-0.5 sm:text-right">
                            <dt class="truncate text-[11px] text-muted-foreground">退款 · {{ summary.refund_count }} 笔</dt>
                            <dd data-testid="revenue-summary-refunds" class="truncate font-mono text-sm font-semibold text-foreground">{{ formatFen(summary.refund_minor) }}</dd>
                        </div>
                        <div class="min-w-0 space-y-0.5 sm:text-right">
                            <dt class="truncate text-[11px] text-muted-foreground">净额</dt>
                            <dd data-testid="revenue-summary-net" class="truncate font-mono text-sm font-semibold text-primary">{{ netFen(summary.net_minor) }}</dd>
                        </div>
                    </dl>
                </div>

                <ListEmptyState v-if="groups.length === 0" data-testid="revenue-empty" :icon="Inbox" message="这一期没有收款与退款" compact />
                <div v-else :class="['space-y-3 transition-opacity', loading && 'opacity-60']">
                    <section v-for="group in groups" :key="group.item_type" data-testid="revenue-group" class="space-y-1">
                        <div class="flex items-center justify-between gap-2 border-b border-border/60 pb-1">
                            <h4 class="flex min-w-0 items-center gap-1.5 text-xs font-semibold text-foreground">
                                <component :is="PRICE_TYPE_ICONS[group.item_type] ?? Tag" class="h-3.5 w-3.5 shrink-0 text-primary" />
                                <span data-testid="revenue-group-name" class="truncate">{{ revenueTypeLabel(group.item_type) }}</span>
                            </h4>
                            <span data-testid="revenue-group-net" class="shrink-0 font-mono text-xs font-semibold text-foreground">{{ netFen(group.net_minor) }}</span>
                        </div>
                        <div class="divide-y divide-border/40">
                            <div
                                v-for="item in group.items"
                                :key="`${item.app_id}|${item.item_code}|${item.edition_name}`"
                                data-testid="revenue-item"
                                class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 py-2 sm:grid-cols-[minmax(0,1fr)_10rem_6.5rem]"
                            >
                                <!-- Phones give the small line the whole width under the item and its net. -->
                                <p data-testid="revenue-item-words" class="col-start-1 row-start-1 min-w-0 truncate text-sm text-foreground">{{ item.words }}</p>
                                <p data-testid="revenue-item-meta" class="col-span-2 row-start-2 min-w-0 truncate text-xs text-muted-foreground sm:col-span-1 sm:col-start-1">
                                    {{ revenueItemMeta(item, withLine) }}
                                </p>
                                <div
                                    v-if="item.share !== null"
                                    data-testid="revenue-item-share"
                                    class="col-span-2 row-start-3 mt-1 flex items-center gap-2 sm:col-span-1 sm:col-start-2 sm:row-span-2 sm:row-start-1 sm:mt-0"
                                >
                                    <span class="h-1.5 min-w-0 flex-1 overflow-hidden rounded-full bg-muted">
                                        <span class="block h-full rounded-full bg-primary" :style="{ width: `${item.share * 100}%` }" />
                                    </span>
                                    <span class="w-9 shrink-0 text-right font-mono text-[11px] text-muted-foreground">{{ shareWords(item.share) }}</span>
                                </div>
                                <span data-testid="revenue-item-net" class="col-start-2 row-start-1 text-right font-mono text-sm font-semibold text-foreground sm:col-start-3 sm:row-span-2">{{ netFen(item.net_minor) }}</span>
                            </div>
                        </div>
                    </section>
                </div>
            </template>
        </CardContent>
    </Card>

    <LedgerRangeDialog
        :open="rangeOpen"
        :from="from"
        :to="to"
        @update:open="rangeOpen = $event"
        @apply="applyRange"
    />
</template>
