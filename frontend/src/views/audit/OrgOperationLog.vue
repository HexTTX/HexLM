<script setup lang="ts">
// OrgOperationLog: the enterprise admin's operation log, everything done to the own organization by
// its admins and by the owner, without anyone's address.
import { computed, onMounted, ref, watch } from 'vue';
import { useDebounceFn } from '@vueuse/core';
import { ChevronLeft, ChevronRight, ScrollText, Search, SearchX } from 'lucide-vue-next';
import FilterTabs from '@/components/FilterTabs.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import api from '@/lib/axios';
import { ORG_ADMIN_ROLE } from '@/config/org-menu';
import type { AdminTrailRow } from '@/types/enterprise';
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';

type DateFilter = 'all' | 'today' | 'week' | 'month';

const PAGE_SIZE = 20;
const DATE_FILTERS: ReadonlyArray<{ value: DateFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'today', label: '今天' },
    { value: 'week', label: '近 7 天' },
    { value: 'month', label: '近 30 天' },
];

const rows = ref<AdminTrailRow[] | null>(null);
const total = ref(0);
const page = ref(1);
const keyword = ref('');
const dateFilter = ref<DateFilter>('all');
const loadError = ref('');

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
const filtered = computed(() => keyword.value.trim() !== '' || dateFilter.value !== 'all');

function day(offset: number): string {
    const date = new Date();
    date.setDate(date.getDate() - offset);
    return formatDateTime(date, 'date');
}

function dateParams(): Record<string, string> {
    switch (dateFilter.value) {
        case 'today': return { start_date: day(0), end_date: day(0) };
        case 'week': return { start_date: day(6), end_date: day(0) };
        case 'month': return { start_date: day(29), end_date: day(0) };
        default: return {};
    }
}

async function load() {
    loadError.value = '';
    try {
        const params: Record<string, string | number> = { page: page.value, page_size: PAGE_SIZE, ...dateParams() };
        if (keyword.value.trim()) params.keyword = keyword.value.trim();
        const { data } = await api.get('/org/enterprise/logs', { params });
        rows.value = data.items || [];
        total.value = data.total || 0;
    } catch (err: unknown) {
        loadError.value = getErrorMessage(err, '操作日志暂时不可用，请稍后重试');
    }
}

const reloadFromFirstPage = useDebounceFn(() => {
    page.value = 1;
    void load();
}, 300);

watch([keyword, dateFilter], () => {
    void reloadFromFirstPage();
});

onMounted(load);

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void load();
}

function clearFilters() {
    keyword.value = '';
    dateFilter.value = 'all';
}

// The owner shows by role; enterprise admins by their user name.
function operator(row: AdminTrailRow): string {
    if (row.operator_role === ORG_ADMIN_ROLE) return row.operator_name || '已删除的账号';
    return '会长';
}

function when(value: string): string {
    const text = formatDateTime(value, 'datetime');
    return text.startsWith(`${new Date().getFullYear()}-`) ? text.slice(5) : text;
}
</script>

<template>
    <div data-testid="org-operation-log" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <div class="relative min-w-0 sm:flex-1">
                <Label for="org-operation-search" class="sr-only">搜索操作日志</Label>
                <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input id="org-operation-search" v-model="keyword" data-testid="org-operation-search" placeholder="搜索说明" aria-label="搜索操作日志" class="app-control-panel h-9 pl-9" />
            </div>
            <Label id="org-operation-date-label" class="sr-only">筛选日期</Label>
            <Select :model-value="dateFilter" @update:model-value="value => dateFilter = value as DateFilter">
                <SelectTrigger data-testid="org-operation-date-select" class="app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none sm:hidden" aria-labelledby="org-operation-date-label">
                    <SelectValue />
                </SelectTrigger>
                <SelectContent>
                    <SelectItem v-for="option in DATE_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                </SelectContent>
            </Select>
            <FilterTabs
                :model-value="dateFilter"
                :options="DATE_FILTERS"
                ariaLabel="筛选日期"
                test-id="org-operation-date-filters"
                option-test-id-prefix="org-operation-date"
                class="hidden sm:inline-flex"
                trigger-class="h-7"
                @update:model-value="value => dateFilter = value as DateFilter"
            />
        </div>

        <div class="-mx-3 min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-3 md:-mx-4 md:px-4">
            <ListErrorState v-if="loadError" title="操作日志暂时不可用" :message="loadError" @retry="load" />
            <ListLoadingState v-else-if="!rows" />
            <ListEmptyState v-else-if="rows.length === 0 && filtered" data-testid="org-operation-empty-filtered" :icon="SearchX" message="没有符合条件的记录" compact>
                <Button variant="outline" size="sm" @click="clearFilters">清除筛选</Button>
            </ListEmptyState>
            <ListEmptyState v-else-if="rows.length === 0" data-testid="org-operation-empty" :icon="ScrollText" message="还没有操作记录" compact />
            <Card v-else data-testid="org-operation-list" class="app-content-panel shadow-none border-muted">
                <CardContent class="divide-y p-0">
                    <div v-for="row in rows" :key="row.log_id" data-testid="org-operation-row" class="px-4 py-2.5 text-sm transition-colors hover:bg-muted/30">
                        <p class="truncate text-foreground">{{ row.detail || row.action }}</p>
                        <p class="truncate text-xs text-muted-foreground"><span class="font-mono tabular-nums">{{ when(row.created_at) }}</span> · {{ operator(row) }}</p>
                    </div>
                </CardContent>
            </Card>
        </div>

        <div v-if="rows && rows.length > 0" class="flex shrink-0 items-center justify-between gap-2 text-sm">
            <span class="text-xs tabular-nums text-muted-foreground">共 <span class="font-mono font-semibold text-foreground">{{ total }}</span> 条</span>
            <div v-if="totalPages > 1" class="flex items-center space-x-2">
                <Button data-testid="org-operation-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                    <ChevronLeft class="w-4 h-4" />
                </Button>
                <span class="font-mono text-xs tabular-nums">{{ page }} / {{ totalPages }}</span>
                <Button data-testid="org-operation-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                    <ChevronRight class="w-4 h-4" />
                </Button>
            </div>
        </div>
    </div>
</template>
