<script setup lang="ts">
// AgentGrades: where each of the owner's agents stands this month: the grade the last
// month left him in and its rate, his team's net so far against the next threshold and the keep
// line, and the streaks that move grades and stop links; a row opens his periods. It reads only
// and ignores the line switcher.
import { computed, onMounted, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { Award, Lightbulb, RefreshCw, Search, SearchX } from 'lucide-vue-next';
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
import { useSafeTimers } from '@/composables/useSafeTimers';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { AGENT_KIND_FILTERS, type AgentKindFilter } from '@/types/agent';
import type { AgentGrade, AgentGradeList } from '@/types/grade';
import { getErrorMessage } from '@/utils/errors';
import UserHelpDialog from '@/views/license/components/UserHelpDialog.vue';
import GradePeriodsDialog from './components/GradePeriodsDialog.vue';
import ListColumnHeader from '@/components/ListColumnHeader.vue';
import GradeRow from './components/GradeRow.vue';
import { GRADE_LIST_COLUMNS, GRADE_LIST_HEADINGS } from './components/agentListGrids';

const HELP_PAGES = [
    '【档位怎么定】\n• 每月初给每个游商写上个月的一期：净成交、落在第几档\n• 净成交连同他的下级、下下级，含批发进卡，减去退款\n• 到了更高一档的门槛，下个月直接升到那一档',
    '【保级与停链】\n• 连续两期低于当前档的保级线，降一档；第一档没有保级线\n• 连续零成交到分销方案的期数，收回他所有线上的专属链接\n• 账号不停，已有的佣金照结；在专属链接页给他重开链接即恢复',
    '【费率】\n• 计提按他当前档在阶梯上的费率，再跟上级取小\n• 改了阶梯，本月新单就按新费率\n• 本月的净成交只当进度看，月底才定档',
];

const ALL = 'all';

const toast = useToast();
const scrollbarAlignment = useScrollbarContentAlignment();
const { hasAppHeaderActions } = useTeleportTargetAvailability();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();

const kind = ref<AgentKindFilter>('all');
const search = ref('');
const query = ref('');
const items = ref<AgentGrade[]>([]);
const periodStart = ref('');
const zeroLimit = ref(3);
const loaded = ref(false);
const loading = ref(true);
const loadingVisible = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const opened = ref<AgentGrade | null>(null);
const helpIndex = ref<number | null>(null);

let loadingTimer: ReturnType<typeof setTimeout> | null = null;

function setLoadingState(active: boolean) {
    loading.value = active;
    if (loadingTimer) {
        clearSafeTimeout(loadingTimer);
        loadingTimer = null;
    }
    if (!active) {
        loadingVisible.value = false;
        return;
    }
    if (loaded.value) return;
    loadingTimer = setSafeTimeout(() => {
        if (loading.value && !loaded.value) loadingVisible.value = true;
    }, 150);
}

const filtered = computed(() => kind.value !== ALL || query.value !== '');
// The grade came from the month before this one.
const noteWords = computed(() => {
    if (!periodStart.value) return '';
    const start = new Date(periodStart.value);
    const graded = new Date(start.getFullYear(), start.getMonth() - 1, 1);
    return `当前档按 ${graded.getMonth() + 1} 月定；本月净成交到目前为止，连同下级`;
});

// Only the newest request writes: a slow answer to an older filter must not overwrite a newer one.
let listRequest = 0;

async function load(refresh = false) {
    const request = ++listRequest;
    if (refresh && loaded.value) isRefreshing.value = true;
    else setLoadingState(true);
    try {
        const response = await api.get<AgentGradeList>('/agents/grades', {
            params: { kind: kind.value === ALL ? undefined : kind.value, q: query.value || undefined },
        });
        if (request !== listRequest) return false;
        items.value = response.data.items ?? [];
        periodStart.value = response.data.period_start ?? '';
        zeroLimit.value = response.data.zero_streak_limit ?? 3;
        loaded.value = true;
        loadError.value = '';
        return true;
    } catch (err: unknown) {
        if (request !== listRequest) return false;
        loadError.value = getErrorMessage(err, '游商档位暂时读不到，请稍后再试');
        return false;
    } finally {
        if (request === listRequest) {
            setLoadingState(false);
            isRefreshing.value = false;
        }
    }
}

async function refresh() {
    if (await load(true)) toast.success('游商档位已刷新');
}

const applySearch = useDebounceFn(() => {
    query.value = search.value.trim();
}, 400);

watch(search, () => { void applySearch(); });
watch([kind, query], () => { void load(); });

function clearFilters() {
    kind.value = ALL;
    search.value = query.value = '';
}

onMounted(() => {
    void load();
});
</script>

<template>
    <CompactDesktopRefreshButton data-testid="grades-header-refresh" label="刷新" :loading="isRefreshing" :disabled="loading" @refresh="refresh">
        <Button variant="outline" size="sm" class="app-control-panel hidden h-8 text-xs sm:inline-flex" :disabled="isRefreshing || loading" @click="refresh">
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <HoverTooltip content="游商档位说明">
            <Button data-testid="grades-help" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" aria-label="游商档位说明" @click="helpIndex = 0">
                <Lightbulb class="w-4 h-4" />
            </Button>
        </HoverTooltip>
    </Teleport>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="grades-footer-count" class="text-xs text-muted-foreground">
            共 <span class="font-bold font-mono tabular-nums text-foreground">{{ items.length }}</span> 个
        </span>
    </Teleport>

    <div data-testid="grades-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div data-testid="grades-toolbar" class="flex items-center gap-2">
            <div class="relative min-w-0 flex-1">
                <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input id="grades-search" v-model="search" data-testid="grades-search" aria-label="搜索游商" placeholder="搜索名称或账号" class="app-control-panel h-9 pl-9" />
            </div>
            <Label id="grades-kind-label" class="sr-only">型号</Label>
            <Select v-model="kind">
                <SelectTrigger
                    data-testid="grades-kind-filter"
                    class="app-control-panel h-9 w-1/3 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:w-32"
                    aria-labelledby="grades-kind-label"
                >
                    <SelectValue />
                </SelectTrigger>
                <SelectContent align="end">
                    <SelectItem v-for="option in AGENT_KIND_FILTERS" :key="option.value" :value="option.value">
                        {{ option.value === 'all' ? '全部型号' : option.label }}
                    </SelectItem>
                </SelectContent>
            </Select>
        </div>

        <p v-if="noteWords" data-testid="grades-note" class="truncate text-xs text-muted-foreground">{{ noteWords }}</p>

        <div
            :ref="scrollbarAlignment.setScrollContainer"
            data-testid="grades-scroll"
            class="-mx-3 min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 md:-mx-4 md:px-4"
        >
            <div :ref="scrollbarAlignment.setContentContainer" data-testid="grades-content" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loadingVisible && !loaded" />
                <ListErrorState v-else-if="!loaded && loadError" title="游商档位暂时不可用" :message="loadError" @retry="load()" />
                <div v-else-if="loaded" class="space-y-4">
                    <StaleDataAlert v-if="loadError" title="当前显示的是上次成功加载的内容" :message="loadError" @retry="refresh" />
                    <ListEmptyState v-if="items.length === 0 && !filtered" data-testid="grades-empty" :icon="Award" message="还没有游商" compact />
                    <ListEmptyState v-else-if="items.length === 0" data-testid="grades-empty-filtered" :icon="SearchX" message="没有符合条件的游商" compact>
                        <Button data-testid="grades-clear-filters" variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
                    </ListEmptyState>
                    <Card v-else class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-0">
                            <ListColumnHeader data-test-id="grades-list-header" :columns="GRADE_LIST_COLUMNS" :headings="GRADE_LIST_HEADINGS" />
                            <div data-testid="grades-list" class="divide-y">
                                <GradeRow v-for="item in items" :key="item.agent_id" :item="item" :zero-limit="zeroLimit" @open="opened = $event" />
                            </div>
                        </CardContent>
                    </Card>
                </div>
            </div>
        </div>
    </div>

    <GradePeriodsDialog :agent="opened" @update:open="open => { if (!open) opened = null; }" />

    <UserHelpDialog
        v-if="helpIndex !== null"
        :open="true"
        title="游商档位说明"
        :content="HELP_PAGES"
        :paged="true"
        :current-index="helpIndex"
        @update:open="open => { if (!open) helpIndex = null; }"
        @update:current-index="helpIndex = $event"
    />
</template>
