<script setup lang="ts">
// SystemWebhookDeliveries: the events of the owner's lines on their way to, or delivered to, their
// endpoints, newest first, a page at a time. A row opens its payload; a dead one can be
// put back to go again.
import { computed, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { useDebounceFn } from '@vueuse/core';
import { ArrowLeft, Copy, Inbox, Loader2, RotateCcw, Search, SearchX } from 'lucide-vue-next';
import api from '@/lib/axios';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import { cn } from '@/lib/utils';
import { getErrorMessage } from '@/utils/errors';
import {
    DELIVERY_STATUS_CLASSES,
    DELIVERY_STATUS_FILTERS,
    DELIVERY_STATUS_LABELS,
    WEBHOOK_EVENTS,
    WEBHOOK_EVENT_LABELS,
    deliveryResultWords,
    deliveryStatusWords,
    eventMomentWords,
    prettyPayload,
    type WebhookDeliveriesResponse,
    type WebhookDelivery,
    type WebhookLine,
    type WebhookLinesResponse,
} from '@/types/webhookEvent';
import { WEBHOOKS_TAB_PATH } from './settingsPaths';
import { WEBHOOK_DELIVERY_COLUMNS, WEBHOOK_DELIVERY_HEADINGS } from './webhookListGrid';

const ALL = 'all';
const selectTriggerClass = 'app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:w-32';

const router = useRouter();
const toast = useToast();
const scrollbarAlignment = useScrollbarContentAlignment();

const lines = ref<WebhookLine[]>([]);
const items = ref<WebhookDelivery[]>([]);
const nextCursor = ref('');
const loading = ref(true);
const loaded = ref(false);
const loadingMore = ref(false);
const loadError = ref('');
const line = ref(ALL);
const eventType = ref(ALL);
const status = ref<string>(ALL);
const search = ref('');
const query = ref('');
const detail = ref<WebhookDelivery | null>(null);
const redelivering = ref<WebhookDelivery | null>(null);
const working = ref(false);

const lineNames = computed(() => Object.fromEntries(lines.value.map(item => [item.app_id, item.name])));
const filtered = computed(() => line.value !== ALL || eventType.value !== ALL || status.value !== ALL || query.value !== '');

function params(cursor = '') {
    return {
        app_id: line.value === ALL ? undefined : line.value,
        event_type: eventType.value === ALL ? undefined : eventType.value,
        status: status.value === ALL ? undefined : status.value,
        q: query.value || undefined,
        cursor: cursor || undefined,
    };
}

async function load() {
    loading.value = true;
    loadError.value = '';
    try {
        const [linesResponse, deliveries] = await Promise.all([
            lines.value.length ? Promise.resolve(null) : api.get<WebhookLinesResponse>('system/webhooks'),
            api.get<WebhookDeliveriesResponse>('system/webhook-deliveries', { params: params() }),
        ]);
        if (linesResponse) lines.value = linesResponse.data.lines ?? [];
        items.value = deliveries.data.items ?? [];
        nextCursor.value = deliveries.data.next_cursor ?? '';
        loaded.value = true;
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '读取投递记录失败');
    } finally {
        loading.value = false;
    }
}

async function loadMore() {
    if (!nextCursor.value || loadingMore.value) return;
    loadingMore.value = true;
    try {
        const { data } = await api.get<WebhookDeliveriesResponse>('system/webhook-deliveries', { params: params(nextCursor.value) });
        items.value = [...items.value, ...(data.items ?? [])];
        nextCursor.value = data.next_cursor ?? '';
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '加载更多失败'));
    } finally {
        loadingMore.value = false;
    }
}

onMounted(load);
watch([line, eventType, status, query], () => { void load(); });
const applySearch = useDebounceFn(() => { query.value = search.value.trim(); }, 400);
watch(search, () => { void applySearch(); });

function clearFilters() {
    line.value = ALL;
    eventType.value = ALL;
    status.value = ALL;
    search.value = '';
    query.value = '';
}

async function openDetail(item: WebhookDelivery) {
    try {
        const { data } = await api.get<WebhookDelivery>(`system/webhook-deliveries/${encodeURIComponent(item.event_id)}`);
        detail.value = data;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '读取这条投递失败'));
    }
}

async function copyEventID(item: WebhookDelivery) {
    try {
        await navigator.clipboard.writeText(item.event_id);
        toast.success('已复制');
    } catch {
        toast.error('复制失败，请手动选中');
    }
}

async function redeliver() {
    const target = redelivering.value;
    if (!target || working.value) return;
    working.value = true;
    try {
        const { data } = await api.post<WebhookDelivery>(`system/webhook-deliveries/${encodeURIComponent(target.event_id)}/redeliver`);
        items.value = items.value.map(item => (item.event_id === data.event_id ? data : item));
        toast.success('已放回待投递');
        redelivering.value = null;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '重投失败'));
    } finally {
        working.value = false;
    }
}
</script>

<template>
    <div data-testid="system-webhook-deliveries-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div data-testid="system-webhook-deliveries-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <div class="relative min-w-0 sm:flex-1">
                <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input id="system-webhook-deliveries-search" v-model="search" data-testid="system-webhook-deliveries-search" aria-label="按事件编号搜" placeholder="按事件编号搜" class="app-control-panel h-9 pl-9" />
            </div>
            <div class="grid grid-cols-3 gap-2 sm:flex sm:shrink-0 sm:items-center">
                <Label id="system-webhook-deliveries-line-label" class="sr-only">软件线</Label>
                <Select v-model="line">
                    <SelectTrigger data-testid="system-webhook-deliveries-line" :class="selectTriggerClass" aria-labelledby="system-webhook-deliveries-line-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem :value="ALL">全部软件线</SelectItem>
                        <SelectItem v-for="item in lines" :key="item.app_id" :value="item.app_id">{{ item.name }}</SelectItem>
                    </SelectContent>
                </Select>
                <Label id="system-webhook-deliveries-event-label" class="sr-only">事件</Label>
                <Select v-model="eventType">
                    <SelectTrigger data-testid="system-webhook-deliveries-event" :class="selectTriggerClass" aria-labelledby="system-webhook-deliveries-event-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem :value="ALL">全部事件</SelectItem>
                        <SelectItem v-for="option in WEBHOOK_EVENTS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
                <Label id="system-webhook-deliveries-status-label" class="sr-only">状态</Label>
                <Select v-model="status">
                    <SelectTrigger data-testid="system-webhook-deliveries-status-select" :class="[selectTriggerClass, 'xl:hidden']" aria-labelledby="system-webhook-deliveries-status-label">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="end">
                        <SelectItem v-for="option in DELIVERY_STATUS_FILTERS" :key="option.value" :value="option.value">
                            {{ option.value === ALL ? '全部状态' : option.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    v-model="status"
                    :options="DELIVERY_STATUS_FILTERS"
                    ariaLabel="筛选投递状态"
                    test-id="system-webhook-deliveries-status"
                    option-test-id-prefix="system-webhook-deliveries-status"
                    list-class="h-9"
                    class="hidden xl:inline-flex"
                />
            </div>
        </div>

        <div :ref="scrollbarAlignment.setScrollContainer" data-testid="system-webhook-deliveries-scroll" class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4">
            <div :ref="scrollbarAlignment.setContentContainer" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loading && !loaded" />
                <ListErrorState v-else-if="!loaded" title="投递记录暂时不可用" :message="loadError" @retry="load" />
                <ListEmptyState v-else-if="items.length === 0 && !filtered" data-testid="system-webhook-deliveries-empty" :icon="Inbox" message="还没有投递记录" compact />
                <ListEmptyState v-else-if="items.length === 0" data-testid="system-webhook-deliveries-empty-filtered" :icon="SearchX" message="没有符合条件的记录" compact>
                    <Button data-testid="system-webhook-deliveries-clear" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                </ListEmptyState>
                <Card v-else class="app-content-panel border-muted shadow-none">
                    <CardContent class="p-0">
                        <ListColumnHeader data-test-id="system-webhook-delivery-list-header" :columns="WEBHOOK_DELIVERY_COLUMNS" :headings="WEBHOOK_DELIVERY_HEADINGS" />
                        <div class="divide-y">
                            <!-- Wide screens give the event type its own column; phones keep it beside the event ID. -->
                            <div
                                v-for="item in items"
                                :key="item.event_id"
                                data-testid="system-webhook-delivery-row"
                                role="button"
                                tabindex="0"
                                :class="['flex cursor-pointer items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:gap-0 lg:px-0', WEBHOOK_DELIVERY_COLUMNS]"
                                @click="openDetail(item)"
                                @keydown.enter="openDetail(item)"
                            >
                                <div class="min-w-0 flex-1 lg:px-3">
                                    <div class="flex min-w-0 items-center gap-2">
                                        <span data-testid="system-webhook-delivery-id" class="min-w-0 truncate font-mono text-xs text-foreground">{{ item.event_id }}</span>
                                        <TooltipButton label="复制事件编号" variant="ghost" size="icon" class="hidden h-6 w-6 shrink-0 text-muted-foreground sm:inline-flex" @click.stop="copyEventID(item)">
                                            <Copy class="h-3 w-3" />
                                        </TooltipButton>
                                        <Badge data-testid="system-webhook-delivery-event-inline" variant="outline" class="h-5 shrink-0 px-1.5 text-xs font-normal shadow-none lg:hidden">
                                            {{ WEBHOOK_EVENT_LABELS[item.event_type] ?? item.event_type }}
                                        </Badge>
                                    </div>
                                    <p data-testid="system-webhook-delivery-meta" class="mt-0.5 truncate text-xs text-muted-foreground">
                                        {{ lineNames[item.app_id] ?? item.app_id }} · {{ eventMomentWords(item.created_at) }} 入队<span v-if="item.last_result" class="max-sm:hidden"> · {{ deliveryResultWords(item.last_result) }}</span>
                                    </p>
                                </div>
                                <div data-testid="system-webhook-delivery-event-cell" class="hidden min-w-0 lg:flex lg:items-center lg:px-3">
                                    <Badge data-testid="system-webhook-delivery-event" variant="outline" class="h-5 max-w-full shrink-0 truncate px-1.5 text-xs font-normal shadow-none">
                                        {{ WEBHOOK_EVENT_LABELS[item.event_type] ?? item.event_type }}
                                    </Badge>
                                </div>
                                <div class="flex shrink-0 flex-col items-end gap-0.5 lg:px-3">
                                    <Badge data-testid="system-webhook-delivery-status" variant="outline" :class="cn('h-5 whitespace-nowrap px-1.5 text-xs shadow-none', DELIVERY_STATUS_CLASSES[item.status])">
                                        {{ DELIVERY_STATUS_LABELS[item.status] }}
                                    </Badge>
                                    <span data-testid="system-webhook-delivery-when" class="font-mono text-[11px] tabular-nums text-muted-foreground">{{ deliveryStatusWords(item) }}</span>
                                </div>
                                <TooltipButton
                                    v-if="item.status === 'Dead'"
                                    data-testid="system-webhook-delivery-redeliver"
                                    label="重投"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 shrink-0 text-muted-foreground hover:text-foreground lg:justify-self-center"
                                    @click.stop="redelivering = item"
                                >
                                    <RotateCcw class="h-3.5 w-3.5" />
                                </TooltipButton>
                                <span v-else class="h-8 w-8 shrink-0 lg:justify-self-center" aria-hidden="true" />
                            </div>
                        </div>
                    </CardContent>
                </Card>
                <div v-if="loaded && nextCursor" class="flex justify-center">
                    <Button data-testid="system-webhook-deliveries-more" variant="outline" size="sm" class="h-8 text-xs" :disabled="loadingMore" @click="loadMore">
                        <Loader2 v-if="loadingMore" class="h-3.5 w-3.5 mr-1.5 animate-spin" />
                        加载更多
                    </Button>
                </div>
            </div>
        </div>

        <Teleport to="#page-footer-actions" defer>
            <div data-testid="system-webhook-deliveries-footer" class="flex w-full items-center justify-between gap-2">
                <Button variant="ghost" size="sm" class="h-9 px-3 text-xs font-bold text-muted-foreground transition-colors hover:bg-primary/5 hover:text-primary" @click="router.push(WEBHOOKS_TAB_PATH)">
                    <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回列表
                </Button>
                <span v-if="loaded" data-testid="system-webhook-deliveries-count" class="text-xs tabular-nums text-muted-foreground">
                    已列出 <span class="font-mono font-bold text-foreground">{{ items.length }}</span> 条<span v-if="nextCursor">，还有更多</span>
                </span>
            </div>
        </Teleport>

        <Dialog v-if="detail" :open="true" @update:open="open => { if (!open) detail = null; }">
            <DialogContent data-testid="system-webhook-delivery-detail" class="max-w-[600px] sm:p-6">
                <DialogHeader>
                    <DialogTitle>{{ WEBHOOK_EVENT_LABELS[detail.event_type] ?? detail.event_type }}</DialogTitle>
                    <DialogDescription class="truncate font-mono text-xs">{{ detail.event_id }}</DialogDescription>
                </DialogHeader>
                <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 text-xs">
                    <dt class="text-muted-foreground">软件线</dt>
                    <dd class="truncate text-foreground">{{ lineNames[detail.app_id] ?? detail.app_id }}</dd>
                    <dt class="text-muted-foreground">状态</dt>
                    <dd class="truncate text-foreground">{{ DELIVERY_STATUS_LABELS[detail.status] }} · {{ deliveryStatusWords(detail) }}</dd>
                    <dt class="text-muted-foreground">最近结果</dt>
                    <dd data-testid="system-webhook-delivery-detail-result" class="truncate text-foreground">{{ detail.last_result ? deliveryResultWords(detail.last_result) : '还没投过' }}</dd>
                </dl>
                <pre data-testid="system-webhook-delivery-payload" class="max-h-72 overflow-auto rounded-md border border-border/70 bg-muted/40 p-3 font-mono text-xs text-foreground">{{ prettyPayload(detail.payload) }}</pre>
            </DialogContent>
        </Dialog>

        <ActionConfirmDialog
            v-if="redelivering"
            :open="true"
            title="重投死信"
            :description="redelivering.event_id"
            notice="放回待投递，次数清零，马上排队；事件编号不变，接收方会按它去重。"
            notice-short="放回待投递，马上排队"
            confirm-text="重投"
            :is-processing="working"
            data-test-id="system-webhook-redeliver-confirm"
            @update:open="open => { if (!open && !working) redelivering = null; }"
            @confirm="redeliver"
        />
    </div>
</template>
