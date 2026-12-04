<script setup lang="ts">
// CloudTelemetry: what terminals reported. A summary counts each event type and the people behind
// it; picking a type narrows the event list below, which pages from the newest event down.
import { computed, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Activity, AlertTriangle, Lightbulb, Loader2, RefreshCw, SearchX } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListSearchToolbar from '@/components/ListSearchToolbar.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useLatestAppRequest } from '@/composables/useLatestAppRequest';
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import { cn } from '@/lib/utils';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { TELEMETRY_RANGES, type TelemetryEvent, type TelemetryTypeCount } from '@/types/telemetry';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import TelemetryEventRowItem from './components/TelemetryEventRowItem.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import { TELEMETRY_EVENT_COLUMNS, TELEMETRY_EVENT_HEADINGS } from './components/cloudListGrids';

const PAGE_SIZE = 50;
// The type select needs a value for "every type"; the empty string is what the server takes.
const ALL_TYPES = '__all__';

const HELP_PAGES = [
    '【遥测查询】\n• 这里是终端用 SDK 上报的埋点：事件类型、用到的功能码和你自己定的字段，都由你的客户端决定，平台不解析\n• 上方按事件类型汇总条数与人数，点一行就把下方明细筛到这种类型\n• 明细按收到的时间倒序，时间筛选也按收到的时间算；数据留 90 天',
    '【查找与说明】\n• 搜索框按用户名、用户 ID 或功能码精确查\n• 点用户名打开他的用户档案；企业共用凭据没有档案，只显示凭据名\n• 一批埋点里超长、字段太多或种类超出上限的会被丢掉，客户端拿到的"收下条数"会少于送出的\n• 云端服务关着时终端报不上来，已收到的照样能查',
];

const toast = useToast();
const appStore = useAppStore();
const summaryRequest = useLatestAppRequest(() => appStore.currentAppId);
const eventsRequest = useLatestAppRequest(() => appStore.currentAppId);
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const range = ref('7');
const eventType = ref(ALL_TYPES);
const search = ref('');
const helpIndex = ref<number | null>(null);

const types = ref<TelemetryTypeCount[]>([]);
const total = ref(0);
const summaryLoading = ref(false);
const summaryLoadingVisible = ref(false);
const hasLoadedSummary = ref(false);
const summaryError = ref('');
const events = ref<TelemetryEvent[]>([]);
const nextCursor = ref('');
const eventsLoading = ref(false);
const eventsLoadingVisible = ref(false);
const hasLoadedEvents = ref(false);
const loadingMore = ref(false);
const eventsError = ref('');
const isRefreshing = ref(false);

let summaryLoadingTimer: ReturnType<typeof setTimeout> | null = null;
let eventsLoadingTimer: ReturnType<typeof setTimeout> | null = null;

function setSummaryLoadingState(active: boolean) {
    summaryLoading.value = active;
    if (summaryLoadingTimer) {
        clearSafeTimeout(summaryLoadingTimer);
        summaryLoadingTimer = null;
    }
    if (!active) {
        summaryLoadingVisible.value = false;
        return;
    }
    if (types.value.length > 0) return;
    summaryLoadingTimer = setSafeTimeout(() => {
        if (summaryLoading.value && types.value.length === 0) summaryLoadingVisible.value = true;
    }, 150);
}

function setEventsLoadingState(active: boolean) {
    eventsLoading.value = active;
    if (eventsLoadingTimer) {
        clearSafeTimeout(eventsLoadingTimer);
        eventsLoadingTimer = null;
    }
    if (!active) {
        eventsLoadingVisible.value = false;
        return;
    }
    if (events.value.length > 0) return;
    eventsLoadingTimer = setSafeTimeout(() => {
        if (eventsLoading.value && events.value.length === 0) eventsLoadingVisible.value = true;
    }, 150);
}

// Read from the list, not currentApp: the list carries the switch and reading it has no side effects.
const cloudOff = computed(() => appStore.apps.find(app => app.app_id === appStore.currentAppId)?.cloud_enabled === false);
const filtered = computed(() => eventType.value !== ALL_TYPES || search.value.trim() !== '');
const typeOptions = computed(() => {
    const names = types.value.map(item => item.event_type);
    if (eventType.value !== ALL_TYPES && !names.includes(eventType.value)) names.push(eventType.value);
    return names;
});

async function loadSummary() {
    const request = summaryRequest.start();
    if (!request.appId) {
        types.value = [];
        total.value = 0;
        summaryError.value = '';
        hasLoadedSummary.value = false;
        setSummaryLoadingState(false);
        return;
    }
    setSummaryLoadingState(true);
    summaryError.value = '';
    try {
        const response = await api.get('/cloud/telemetry/summary', { params: { app_id: request.appId, days: Number(range.value) } });
        if (!request.isCurrent()) return;
        types.value = response.data.items || [];
        total.value = response.data.total || 0;
        hasLoadedSummary.value = true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return;
        summaryError.value = getErrorMessage(err, '加载汇总失败，请稍后重试');
    } finally {
        if (request.isCurrent()) setSummaryLoadingState(false);
    }
}

async function loadEvents(more = false) {
    const request = eventsRequest.start();
    if (!request.appId) {
        events.value = [];
        nextCursor.value = '';
        eventsError.value = '';
        hasLoadedEvents.value = false;
        setEventsLoadingState(false);
        return;
    }
    if (more) {
        loadingMore.value = true;
    } else {
        setEventsLoadingState(true);
    }
    eventsError.value = '';
    try {
        const params: Record<string, string | number> = { app_id: request.appId, days: Number(range.value), limit: PAGE_SIZE };
        if (eventType.value !== ALL_TYPES) params.event_type = eventType.value;
        if (search.value.trim()) params.q = search.value.trim();
        if (more && nextCursor.value) params.cursor = nextCursor.value;
        const response = await api.get('/cloud/telemetry/events', { params });
        if (!request.isCurrent()) return;
        const items: TelemetryEvent[] = response.data.items || [];
        events.value = more ? [...events.value, ...items] : items;
        nextCursor.value = response.data.next_cursor || '';
        hasLoadedEvents.value = true;
    } catch (err: unknown) {
        if (!request.isCurrent()) return;
        if (more) {
            toast.error(getErrorMessage(err, '加载更多失败，请稍后重试'));
        } else {
            eventsError.value = getErrorMessage(err, '加载明细失败，请稍后重试');
        }
    } finally {
        if (request.isCurrent()) {
            setEventsLoadingState(false);
            loadingMore.value = false;
        }
    }
}

async function refresh() {
    isRefreshing.value = true;
    await Promise.all([loadSummary(), loadEvents()]);
    isRefreshing.value = false;
    if (!summaryError.value && !eventsError.value) toast.success('遥测数据已刷新');
}

const reloadEventsSoon = useDebounceFn(() => { void loadEvents(); }, 300);

watch(() => appStore.currentAppId, () => {
    eventType.value = ALL_TYPES;
    search.value = '';
    void loadSummary();
    void loadEvents();
}, { immediate: true });

watch(range, () => {
    void loadSummary();
    void loadEvents();
});

watch(eventType, () => { void loadEvents(); });
watch(search, () => { void reloadEventsSoon(); });

function pickType(name: string) {
    eventType.value = eventType.value === name ? ALL_TYPES : name;
}

function clearFilters() {
    eventType.value = ALL_TYPES;
    search.value = '';
}
</script>

<template>
    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="遥测查询说明">
            <Button data-testid="telemetry-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="遥测查询说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="telemetry-header-refresh" label="刷新遥测数据" :loading="isRefreshing" :disabled="!appStore.currentAppId" @refresh="refresh">
        <Button
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="isRefreshing || !appStore.currentAppId"
            @click="refresh"
        >
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="telemetry-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold font-mono tabular-nums text-foreground">{{ total.toLocaleString() }}</span> 条事件
        </span>
    </Teleport>

    <div data-testid="cloud-telemetry-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <ListSearchToolbar
            v-model="search"
            search-id="telemetry-search"
            search-label="按用户名、用户 ID 或功能码查找"
            search-placeholder="用户名、用户 ID 或功能码"
            mobile-search-placeholder="用户名、ID 或功能码"
            filter-variant="tabs"
            :disabled="!appStore.currentAppId"
        >
            <template #filters>
                <Label id="telemetry-type-label" class="sr-only">筛选事件类型</Label>
                <Select v-model="eventType">
                    <SelectTrigger data-testid="telemetry-type-select" aria-labelledby="telemetry-type-label" class="app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none sm:w-40">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem :value="ALL_TYPES">全部类型</SelectItem>
                        <SelectItem v-for="name in typeOptions" :key="name" :value="name">{{ name }}</SelectItem>
                    </SelectContent>
                </Select>
                <Label id="telemetry-range-label" class="sr-only">筛选时间</Label>
                <Select v-model="range">
                    <SelectTrigger data-testid="telemetry-range-select" aria-labelledby="telemetry-range-label" class="app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none sm:hidden">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem v-for="option in TELEMETRY_RANGES" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                    </SelectContent>
                </Select>
                <FilterTabs
                    :model-value="range"
                    :options="TELEMETRY_RANGES"
                    ariaLabel="筛选时间"
                    test-id="telemetry-range-tabs"
                    option-test-id-prefix="telemetry-range"
                    class="hidden sm:inline-flex"
                    trigger-class="h-7"
                    @update:model-value="value => range = value as string"
                />
            </template>
        </ListSearchToolbar>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="telemetry-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="telemetry-content" class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" data-testid="telemetry-empty-lines" :icon="AlertTriangle" message="还没有软件线，请先创建应用" compact />
                <template v-else>
                    <p v-if="cloudOff" data-testid="telemetry-cloud-off" class="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning">
                        <span class="hidden sm:inline">云端服务已关闭，终端暂时报不上来埋点；已收到的照样能查</span>
                        <span class="sm:hidden">云端服务已关闭，收不到新埋点</span>
                    </p>

                    <ListLoadingState v-if="summaryLoadingVisible && types.length === 0" />
                    <ListErrorState v-else-if="summaryError" title="遥测汇总暂时不可用" :message="summaryError" @retry="loadSummary()" />
                    <ListEmptyState v-else-if="hasLoadedSummary && types.length === 0" data-testid="telemetry-empty" :icon="Activity" message="这段时间还没有埋点" compact />
                    <Card v-else-if="types.length > 0" data-testid="telemetry-summary" class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <!-- The same header look as ListColumnHeader, on every width since this table never folds. -->
                            <div data-testid="telemetry-summary-header" class="grid grid-cols-[minmax(0,1fr)_5.5rem_5rem] border-b bg-muted/40 px-3 py-2 text-xs font-medium text-muted-foreground md:px-4">
                                <span>事件类型</span><span class="text-center">条数</span><span class="text-center">人数</span>
                            </div>
                            <div class="max-h-64 divide-y overflow-y-auto">
                                <button
                                    v-for="item in types"
                                    :key="item.event_type"
                                    type="button"
                                    data-testid="telemetry-type-row"
                                    :aria-pressed="eventType === item.event_type"
                                    :class="cn('grid w-full grid-cols-[minmax(0,1fr)_5.5rem_5rem] items-center px-3 py-2 text-left text-sm transition-colors md:px-4', eventType === item.event_type ? 'bg-primary/10 text-primary' : 'hover:bg-muted/30')"
                                    @click="pickType(item.event_type)"
                                >
                                    <span class="truncate font-mono">{{ item.event_type }}</span>
                                    <span class="text-center font-mono tabular-nums">{{ item.events.toLocaleString() }}</span>
                                    <span class="text-center font-mono tabular-nums text-muted-foreground">{{ item.users.toLocaleString() }}</span>
                                </button>
                            </div>
                        </CardContent>
                    </Card>

                    <template v-if="types.length > 0 || filtered">
                        <ListLoadingState v-if="eventsLoadingVisible && events.length === 0" />
                        <ListErrorState v-else-if="eventsError" title="遥测明细暂时不可用" :message="eventsError" @retry="loadEvents()" />
                        <ListEmptyState v-else-if="hasLoadedEvents && events.length === 0" data-testid="telemetry-empty-filtered" :icon="SearchX" message="没有符合条件的事件" compact>
                            <Button v-if="filtered" data-testid="telemetry-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                        </ListEmptyState>
                        <Card v-else-if="events.length > 0" data-testid="telemetry-events" class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-0">
                                <ListColumnHeader data-test-id="telemetry-events-header" :columns="TELEMETRY_EVENT_COLUMNS" :headings="TELEMETRY_EVENT_HEADINGS" />
                                <div class="divide-y">
                                    <TelemetryEventRowItem v-for="event in events" :key="event.event_id" :event="event" />
                                </div>
                                <div v-if="nextCursor" class="border-t p-2 text-center">
                                    <Button data-testid="telemetry-load-more" variant="ghost" size="sm" class="text-xs" :disabled="loadingMore || eventsLoading" @click="loadEvents(true)">
                                        <Loader2 v-if="loadingMore" class="mr-1.5 h-3.5 w-3.5 animate-spin" /> 加载更多
                                    </Button>
                                </div>
                            </CardContent>
                        </Card>
                    </template>
                </template>
            </div>
        </div>
    </div>

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="遥测查询说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
