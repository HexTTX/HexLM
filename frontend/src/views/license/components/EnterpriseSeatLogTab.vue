<script setup lang="ts">
// EnterpriseSeatLogTab: every decision of the seat gate for the organization, latest first; repeated
// refusals of one machine show as one row with a count.
import { computed, onMounted, ref, watch } from 'vue';
import { ChevronLeft, ChevronRight, History, SearchX } from 'lucide-vue-next';
import FilterTabs from '@/components/FilterTabs.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import api from '@/lib/axios';
import {
    PER_USER_SEAT_OUTCOME_LABELS,
    SEAT_OUTCOME_CLASSES,
    SEAT_OUTCOME_FILTERS,
    SEAT_OUTCOME_LABELS,
    isPerUser,
    memberName,
    sharedCredentialName,
    type Enterprise,
    type SeatLogRow,
    type SeatOutcomeFilter,
} from '@/types/enterprise';
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import { OWNER_ENTERPRISE_PORTAL, type EnterprisePortal } from './enterprisePortal';

const PAGE_SIZE = 20;

const props = withDefaults(defineProps<{
    enterprise: Enterprise;
    portal?: EnterprisePortal;
}>(), {
    portal: () => OWNER_ENTERPRISE_PORTAL,
});

const rows = ref<SeatLogRow[] | null>(null);
const total = ref(0);
const page = ref(1);
const outcome = ref<SeatOutcomeFilter>('all');
const loadError = ref('');

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
// A per-user organization's list holds people: its refusals name a stopped member, and each row
// names the member before the machine.
const perUser = computed(() => isPerUser(props.enterprise));
const outcomeLabels = computed(() => (perUser.value ? PER_USER_SEAT_OUTCOME_LABELS : SEAT_OUTCOME_LABELS));
const outcomeFilters = computed(() => SEAT_OUTCOME_FILTERS.map(option => (option.value === 'all' ? option : { ...option, label: outcomeLabels.value[option.value] })));

async function load() {
    const orgId = props.enterprise.organization_id;
    loadError.value = '';
    try {
        const params: Record<string, string | number> = { page: page.value, page_size: PAGE_SIZE };
        if (outcome.value !== 'all') params.outcome = outcome.value;
        const response = await api.get(`${props.portal.base(orgId)}/seat-logs`, { params });
        if (orgId !== props.enterprise.organization_id) return;
        rows.value = response.data.items || [];
        total.value = response.data.total || 0;
    } catch (err: unknown) {
        if (orgId !== props.enterprise.organization_id) return;
        loadError.value = getErrorMessage(err, '席位记录暂时不可用，请稍后重试');
    }
}

onMounted(load);
watch(() => props.enterprise.organization_id, () => {
    rows.value = null;
    page.value = 1;
    outcome.value = 'all';
    void load();
});

function filterBy(value: SeatOutcomeFilter) {
    outcome.value = value;
    page.value = 1;
    rows.value = null;
    void load();
}

function goToPage(target: number) {
    if (target < 1 || target > totalPages.value || target === page.value) return;
    page.value = target;
    void load();
}

// Month, day, hours and minutes; the year only shows when it is not this year's.
function when(value: string): string {
    const text = formatDateTime(value, 'datetime');
    return text.startsWith(`${new Date().getFullYear()}-`) ? text.slice(5) : text;
}

function machine(row: SeatLogRow): string {
    if (!row.chain_id || (!row.device_info && !row.end_user_id)) return '已删除的设备';
    if (perUser.value) {
        const member = row.end_user_id ? memberName({ end_user_id: row.end_user_id, name: row.credential_name }) : '';
        return [member, row.device_info || '未上报设备'].filter(Boolean).join(' · ');
    }
    const credential = row.end_user_id ? sharedCredentialName({ end_user_id: row.end_user_id, mode: row.credential_mode, name: row.credential_name }) : '';
    return [row.device_info || '未上报设备', credential].filter(Boolean).join(' · ');
}

function meta(row: SeatLogRow): string {
    const first = when(row.occurred_at);
    if (row.repeat > 1 && row.last_at) return `${first} · ×${row.repeat} · 最后 ${when(row.last_at)}`;
    return first;
}
</script>

<template>
    <div data-testid="enterprise-seat-logs" class="space-y-3">
        <div class="flex items-center justify-between gap-2">
            <Label id="enterprise-seat-outcome-label" class="sr-only">筛选席位记录</Label>
            <Select :model-value="outcome" @update:model-value="value => filterBy(value as SeatOutcomeFilter)">
                <SelectTrigger
                    data-testid="enterprise-seat-outcome-select"
                    class="app-control-panel h-9 w-full border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                    aria-labelledby="enterprise-seat-outcome-label"
                >
                    <SelectValue />
                </SelectTrigger>
                <SelectContent>
                    <SelectItem v-for="option in outcomeFilters" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                </SelectContent>
            </Select>
            <FilterTabs
                :model-value="outcome"
                :options="outcomeFilters"
                ariaLabel="筛选席位记录"
                test-id="enterprise-seat-outcome-filters"
                option-test-id-prefix="enterprise-seat-outcome"
                class="hidden sm:inline-flex"
                @update:model-value="value => filterBy(value as SeatOutcomeFilter)"
            />
            <span class="hidden shrink-0 text-xs text-muted-foreground sm:inline">保留 180 天</span>
        </div>

        <ListErrorState v-if="loadError" title="席位记录暂时不可用" :message="loadError" @retry="load" />
        <ListLoadingState v-else-if="!rows" />
        <ListEmptyState v-else-if="rows.length === 0 && outcome !== 'all'" data-testid="enterprise-seat-logs-empty-filtered" :icon="SearchX" message="没有符合条件的记录" compact />
        <ListEmptyState v-else-if="rows.length === 0" data-testid="enterprise-seat-logs-empty" :icon="History" message="还没有席位记录" compact />
        <template v-else>
            <Card class="shadow-none border-border/60">
                <CardContent class="divide-y p-0">
                    <div v-for="row in rows" :key="row.seat_log_id" data-testid="enterprise-seat-log" class="flex items-center justify-between gap-2 px-4 py-2.5 text-sm">
                        <div class="min-w-0 flex-1">
                            <p data-testid="enterprise-seat-log-machine" class="truncate text-foreground">{{ machine(row) }}</p>
                            <p data-testid="enterprise-seat-log-meta" class="truncate text-xs text-muted-foreground">{{ meta(row) }}</p>
                        </div>
                        <Badge data-testid="enterprise-seat-log-outcome" :class="['h-5 shrink-0 border-transparent text-[10px] shadow-none', SEAT_OUTCOME_CLASSES[row.outcome]]">
                            {{ outcomeLabels[row.outcome] }}
                        </Badge>
                    </div>
                </CardContent>
            </Card>
            <div class="flex items-center justify-between gap-2 text-sm">
                <span class="text-xs text-muted-foreground">共 {{ total }} 条<span class="sm:hidden"> · 保留 180 天</span></span>
                <div v-if="totalPages > 1" class="flex items-center space-x-2">
                    <Button data-testid="enterprise-seat-logs-previous" variant="outline" size="sm" aria-label="上一页" :disabled="page <= 1" @click="goToPage(page - 1)">
                        <ChevronLeft class="w-4 h-4" />
                    </Button>
                    <span>{{ page }} / {{ totalPages }}</span>
                    <Button data-testid="enterprise-seat-logs-next" variant="outline" size="sm" aria-label="下一页" :disabled="page >= totalPages" @click="goToPage(page + 1)">
                        <ChevronRight class="w-4 h-4" />
                    </Button>
                </div>
            </div>
        </template>
    </div>
</template>
