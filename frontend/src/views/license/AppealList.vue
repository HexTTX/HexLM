<script setup lang="ts">
// AppealList: the appeals of the selected line by stage, for the owner to accept, decide and answer,
// or for an agent with the AppealIntake grant to accept and answer for their own customers. The stage
// and the open appeal live in the URL.
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useDebounceFn } from '@vueuse/core';
import { AlertTriangle, ChevronLeft, ChevronRight, Inbox, Lightbulb, RefreshCw, Search, SearchX, UserX } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { useAppStore } from '@/stores/app';
import { useUserStore } from '@/stores/user';
import {
    AGENT_APPEAL_PORTAL, APPEAL_PAGE_SIZE, APPEAL_STAGES, APPEAL_VERDICT_LABELS, OWNER_APPEAL_PORTAL,
    type AppealListResponse, type AppealStage, type AppealVerdict, type AppealView,
} from '@/types/appeal';
import { ENFORCEMENT_ACTION_LABELS, endUserDisplayName } from '@/types/endUser';
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import AppealDialog from './components/AppealDialog.vue';
import { APPEAL_LIST_COLUMNS, APPEAL_LIST_HEADINGS } from './components/appealListGrid';
import UserHelpDialog from './components/UserHelpDialog.vue';

const HELP_PAGES = [
    '【申诉处理】\n• 被判为配额滥用的用户可以在客户端申诉，一条处置只能申诉一次\n• 受理、裁决、发送结果三步，每步都记下是谁、什么时候\n• 协议异常与机器流量不开申诉',
    '【怎么裁决】\n• 打开申诉看用户说的、当时扣分的信号与处置时的信誉分\n• 通过：解除这条处置，那几条信号不再扣分\n• 驳回：处置照旧，驳回即终局\n• 发送结果：用户在客户端收到通过或驳回的通知，文案在场景文案里改',
];

const route = useRoute();
const router = useRouter();
const toast = useToast();
const appStore = useAppStore();
const userStore = useUserStore();
const { hasAppHeaderActions } = useTeleportTargetAvailability();

const portal = computed(() => (userStore.user?.role === 'agent' ? AGENT_APPEAL_PORTAL : OWNER_APPEAL_PORTAL));
const stage = computed<AppealStage>(() => {
    const value = route.query.stage;
    return APPEAL_STAGES.some(option => option.value === value) ? value as AppealStage : 'accept';
});
const openCode = computed(() => (typeof route.query.appeal === 'string' ? route.query.appeal : ''));

const search = ref('');
const keyword = ref('');
const page = ref(1);
const items = ref<AppealView[]>([]);
const total = ref(0);
const loaded = ref(false);
const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const helpIndex = ref<number | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / APPEAL_PAGE_SIZE)));
const stageLabel = computed(() => APPEAL_STAGES.find(option => option.value === stage.value)?.label ?? '');

let listRequest = 0;

async function loadAppeals(refresh = false) {
    const appId = appStore.currentAppId;
    if (!appId) return false;
    const request = ++listRequest;
    if (refresh && loaded.value) isRefreshing.value = true;
    else loading.value = true;
    try {
        const response = await api.get<AppealListResponse>(portal.value.apiBase, {
            params: { app_id: appId, stage: stage.value, keyword: keyword.value || undefined, page: page.value, page_size: APPEAL_PAGE_SIZE },
        });
        if (request !== listRequest) return false;
        items.value = response.data.items ?? [];
        total.value = response.data.total ?? 0;
        loaded.value = true;
        loadError.value = '';
        return true;
    } catch (err: unknown) {
        if (request !== listRequest) return false;
        loadError.value = getErrorMessage(err, '申诉暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequest) {
            loading.value = false;
            isRefreshing.value = false;
        }
    }
}

async function refresh() {
    if (await loadAppeals(true)) toast.success('申诉已刷新');
}

const applySearch = useDebounceFn(() => {
    keyword.value = search.value.trim();
}, 400);
watch(search, () => { void applySearch(); });
watch([() => appStore.currentAppId, stage, keyword], () => {
    page.value = 1;
    loaded.value = false;
    void loadAppeals();
}, { immediate: true });

function setStage(value: string) {
    if (value !== stage.value) void router.replace({ query: { ...route.query, stage: value, appeal: undefined } });
}

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void loadAppeals();
}

function clearFilters() {
    search.value = '';
    keyword.value = '';
}

// Opening from the list adds a history entry, so going back closes the dialog.
function openAppeal(code: string) {
    void router.push({ query: { ...route.query, appeal: code } });
}

function closeAppeal() {
    const { appeal: _appeal, ...rest } = route.query;
    void router.replace({ query: rest });
}

function rowMeta(item: AppealView): string {
    const action = ENFORCEMENT_ACTION_LABELS[item.action] || item.action || '处置';
    return item.record_at ? `${action} · ${formatDateTime(item.record_at)}` : action;
}
</script>

<template>
    <CompactDesktopRefreshButton data-testid="appeals-header-refresh" label="刷新申诉" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="mr-1.5 h-3.5 w-3.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="申诉处理说明">
            <Button data-testid="appeals-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="申诉处理说明" @click="helpIndex = 0">
                <Lightbulb class="h-4 w-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="appeals-footer-count" class="text-xs text-muted-foreground">
            {{ stageLabel }} <span class="font-semibold tabular-nums text-foreground">{{ total }}</span> 条
        </span>
    </Teleport>

    <div data-testid="appeals-page" class="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden p-3 animate-in fade-in duration-300 md:gap-4 md:p-4">
        <div data-testid="appeals-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <div class="relative min-w-0 sm:min-w-[240px] sm:flex-1">
                <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input id="appeal-search" v-model="search" data-testid="appeals-search" aria-label="搜索申诉" placeholder="搜索申诉号或用户名" class="app-control-panel h-9 pl-9" />
            </div>
            <Select :model-value="stage" @update:model-value="value => setStage(String(value))">
                <SelectTrigger data-testid="appeal-stage-select" class="app-control-panel h-9 w-full border-muted/70 text-xs shadow-none sm:hidden" aria-label="申诉阶段">
                    <SelectValue />
                </SelectTrigger>
                <SelectContent>
                    <SelectItem v-for="option in APPEAL_STAGES" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                </SelectContent>
            </Select>
            <FilterTabs
                :model-value="stage"
                :options="APPEAL_STAGES"
                ariaLabel="筛选申诉阶段"
                test-id="appeal-stage-filter"
                option-test-id-prefix="appeal-stage"
                class="hidden sm:inline-flex"
                @update:model-value="value => setStage(String(value))"
            />
        </div>

        <div data-testid="appeals-scroll" class="-mx-3 min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-3 md:-mx-4 md:px-4">
            <div class="space-y-3 md:space-y-4">
                <ListEmptyState v-if="!appStore.currentAppId" :icon="AlertTriangle" :message="portal.resolve ? '还没有软件线，请先创建应用' : '还没有授权的软件线，请联系会长'" compact />
                <ListLoadingState v-else-if="loading && !loaded" />
                <ListErrorState v-else-if="!loaded" title="申诉暂时不可用" :message="loadError" @retry="loadAppeals()" />
                <div v-else class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的申诉" :message="loadError" @retry="refresh" />
                    <ListEmptyState v-if="items.length === 0 && !keyword" data-testid="appeals-empty" :icon="Inbox" message="还没有申诉" compact />
                    <ListEmptyState v-else-if="items.length === 0" data-testid="appeals-empty-filtered" :icon="SearchX" message="没有匹配的申诉" compact>
                        <Button data-testid="appeals-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel border-muted shadow-none">
                        <CardContent class="p-0">
                            <ListColumnHeader data-test-id="appeals-list-header" :columns="APPEAL_LIST_COLUMNS" :headings="APPEAL_LIST_HEADINGS" />
                            <div data-testid="appeals-list" class="divide-y">
                                <button
                                    v-for="item in items"
                                    :key="item.code"
                                    type="button"
                                    data-testid="appeal-row"
                                    :class="['flex w-full items-center justify-between gap-3 px-4 py-2.5 text-left transition-colors hover:bg-muted/30 focus-visible:bg-muted/40 focus-visible:outline-none lg:grid lg:gap-0 lg:px-0 lg:py-0', APPEAL_LIST_COLUMNS]"
                                    @click="openAppeal(item.code)"
                                >
                                    <div data-testid="appeal-row-identity-cell" class="flex min-w-0 flex-1 items-center gap-2.5 lg:px-3 lg:py-2">
                                        <IdenticonAvatar
                                            v-if="item.user"
                                            :seed="item.user.id"
                                            size="sm"
                                            :label="`${endUserDisplayName(item.user)}头像`"
                                            class="shrink-0"
                                        />
                                        <div
                                            v-else
                                            aria-hidden="true"
                                            class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-border/60 bg-muted/30 text-muted-foreground/55"
                                        >
                                            <UserX class="h-4 w-4" />
                                        </div>
                                        <div class="min-w-0 flex-1">
                                            <p class="flex min-w-0 items-center gap-2 text-sm">
                                                <span data-testid="appeal-row-code" class="shrink-0 font-mono text-xs font-medium tabular-nums text-foreground">{{ item.code }}</span>
                                                <span :class="['truncate', item.user ? 'text-foreground' : 'text-muted-foreground/70']">{{ item.user ? endUserDisplayName(item.user) : '已注销的用户' }}</span>
                                            </p>
                                            <p class="truncate text-xs text-muted-foreground">
                                                <span data-testid="appeal-row-meta" class="tabular-nums">{{ rowMeta(item) }}</span>
                                                <span class="hidden sm:inline"> · {{ item.reason }}</span>
                                            </p>
                                        </div>
                                    </div>
                                    <!-- Below lg the verdict and time share the right end; from lg each has its column. -->
                                    <div class="flex shrink-0 items-center gap-2 lg:contents">
                                        <span data-testid="appeal-row-verdict-cell" class="lg:flex lg:items-center lg:justify-center lg:px-3 lg:py-2">
                                            <Badge
                                                v-if="item.verdict"
                                                data-testid="appeal-row-verdict"
                                                variant="outline"
                                                :class="['h-5 text-xs', item.verdict === 'approved' ? 'border-transparent bg-success/15 text-success' : 'border-border/70 text-muted-foreground']"
                                            >{{ APPEAL_VERDICT_LABELS[item.verdict as AppealVerdict] }}</Badge>
                                            <span v-else class="hidden text-xs text-muted-foreground/55 lg:inline">—</span>
                                        </span>
                                        <span data-testid="appeal-row-submitted-cell" class="hidden font-mono text-xs tabular-nums text-muted-foreground sm:inline lg:flex lg:items-center lg:justify-center lg:px-3 lg:py-2">{{ formatDateTime(item.submitted_at) }}</span>
                                    </div>
                                </button>
                            </div>
                        </CardContent>
                    </Card>
                </div>

                <div v-if="totalPages > 1" class="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <span class="text-muted-foreground">共 {{ total }} 条</span>
                    <div class="flex items-center space-x-2">
                        <Button data-testid="appeals-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                            <ChevronLeft class="h-4 w-4" />
                        </Button>
                        <span>{{ page }} / {{ totalPages }}</span>
                        <Button data-testid="appeals-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                            <ChevronRight class="h-4 w-4" />
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <AppealDialog :code="openCode" :portal="portal" @close="closeAppeal" @changed="loadAppeals(true)" />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="申诉处理说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
