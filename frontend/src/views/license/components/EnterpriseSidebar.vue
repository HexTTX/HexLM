<script setup lang="ts">
// EnterpriseSidebar: the organizations of the line, searchable and filterable; the chosen one opens
// on the right, or on its own page on phones.
import { Building2, Search, SearchX } from 'lucide-vue-next';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import {
    ENTERPRISE_STATE_CLASSES,
    ENTERPRISE_STATE_LABELS,
    ENTERPRISE_STATUS_FILTERS,
    enterpriseState,
    type Enterprise,
    type EnterpriseStatusFilter,
} from '@/types/enterprise';
import { formatDateTime } from '@/utils/formatters';

defineProps<{
    enterprises: Enterprise[];
    selectedId: string;
    statusFilter: EnterpriseStatusFilter;
    keyword: string;
    loading: boolean;
    loadError: string;
    // True while a search or filter narrows the list, for the empty state it shows.
    filtered: boolean;
    canCreate: boolean;
}>();

const emit = defineEmits<{
    select: [id: string];
    create: [];
    retry: [];
    'clear-filters': [];
    'update:statusFilter': [value: EnterpriseStatusFilter];
    'update:keyword': [value: string];
}>();

// The end date by month and day, with the year when it is not this year's.
function endText(enterprise: Enterprise): string {
    if (!enterprise.expires_at) return '不到期';
    const date = formatDateTime(enterprise.expires_at, 'date');
    return `到期 ${date.startsWith(`${new Date().getFullYear()}-`) ? date.slice(5) : date}`;
}
</script>

<template>
    <div data-testid="enterprise-sidebar" class="flex min-h-0 flex-1 flex-col gap-3">
        <div data-testid="enterprise-sidebar-filters" class="flex gap-2">
            <div class="relative min-w-0 flex-1">
                <Label for="enterprise-search" class="sr-only">搜索企业</Label>
                <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                    id="enterprise-search"
                    data-testid="enterprise-search-input"
                    :model-value="keyword"
                    placeholder="搜索企业名"
                    aria-label="搜索企业"
                    class="app-control-panel h-9 pl-9"
                    @update:model-value="emit('update:keyword', String($event))"
                />
            </div>
            <Label id="enterprise-status-filter-label" class="sr-only">筛选企业状态</Label>
            <Select :model-value="statusFilter" @update:model-value="value => emit('update:statusFilter', value as EnterpriseStatusFilter)">
                <SelectTrigger
                    data-testid="enterprise-status-filter-select"
                    class="app-control-panel h-9 w-[6.5rem] shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40"
                    aria-labelledby="enterprise-status-filter-label"
                >
                    <SelectValue />
                </SelectTrigger>
                <SelectContent align="end">
                    <SelectItem v-for="option in ENTERPRISE_STATUS_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                </SelectContent>
            </Select>
        </div>

        <div data-testid="enterprise-sidebar-scroll" class="-mx-1 min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-1">
            <ListLoadingState v-if="loading && enterprises.length === 0" />
            <ListErrorState v-else-if="loadError && enterprises.length === 0" title="企业暂时不可用" :message="loadError" @retry="emit('retry')" />
            <template v-else>
                <StaleDataAlert v-if="loadError" class="mb-3" title="当前显示的是上次成功加载的企业" :message="loadError" @retry="emit('retry')" />
                <ListEmptyState v-if="enterprises.length === 0 && filtered" data-testid="enterprise-empty-filtered" :icon="SearchX" message="没有匹配的企业" compact>
                    <Button data-testid="enterprise-clear-filters" variant="outline" size="sm" @click="emit('clear-filters')">清除筛选</Button>
                </ListEmptyState>
                <ListEmptyState v-else-if="enterprises.length === 0" data-testid="enterprise-empty" :icon="Building2" message="还没有企业" compact>
                    <Button v-if="canCreate" data-testid="enterprise-empty-create" variant="outline" size="sm" @click="emit('create')">
                        <Building2 class="w-3.5 h-3.5 mr-1.5" /> 新建企业
                    </Button>
                </ListEmptyState>
                <ul v-else data-testid="enterprise-sidebar-list" class="space-y-2" aria-label="企业">
                    <li v-for="enterprise in enterprises" :key="enterprise.organization_id">
                        <button
                            type="button"
                            data-testid="enterprise-sidebar-item"
                            :aria-current="enterprise.organization_id === selectedId ? 'true' : undefined"
                            :class="[
                                'flex w-full min-w-0 items-center gap-3 rounded-lg border px-3 py-2.5 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
                                // The panel surface paints its own border and background, so the chosen item goes without it.
                                enterprise.organization_id === selectedId ? 'border-primary bg-primary/10' : 'app-content-panel border-border/60 hover:bg-muted/30',
                            ]"
                            @click="emit('select', enterprise.organization_id)"
                        >
                            <div class="min-w-0 flex-1">
                                <p data-testid="enterprise-sidebar-name" class="truncate text-sm font-semibold text-foreground">{{ enterprise.name }}</p>
                                <p data-testid="enterprise-sidebar-meta" class="mt-0.5 truncate text-xs text-muted-foreground">
                                    <template v-if="enterprise.seat_cap === 0">未开通</template>
                                    <template v-else>在用 {{ enterprise.seats_in_use }}/{{ enterprise.seat_cap }} · {{ endText(enterprise) }}</template>
                                </p>
                            </div>
                            <Badge
                                data-testid="enterprise-sidebar-state"
                                :class="['h-5 shrink-0 border-transparent text-[10px] shadow-none', ENTERPRISE_STATE_CLASSES[enterpriseState(enterprise)]]"
                            >
                                {{ ENTERPRISE_STATE_LABELS[enterpriseState(enterprise)] }}
                            </Badge>
                        </button>
                    </li>
                </ul>
            </template>
        </div>
    </div>
</template>
