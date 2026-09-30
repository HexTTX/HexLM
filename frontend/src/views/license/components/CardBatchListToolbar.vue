<script setup lang="ts">
// CardBatchListToolbar: source filter and search, plus the page header buttons and footer count.
import { computed } from 'vue';
import { Lightbulb, RefreshCw, ScanSearch, Search, TicketPlus } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { CARD_BATCH_SOURCE_FILTERS, type CardBatchSourceFilter, type TrialCardAllowance } from '@/types/cardBatch';

const props = withDefaults(defineProps<{
    sourceFilter: CardBatchSourceFilter;
    keyword: string;
    currentAppId: string | null;
    total: number;
    allowance: TrialCardAllowance | null;
    allowanceUnavailable: boolean;
    isRefreshing: boolean;
    // The source filters to offer; the agent portal has no shop batches.
    sources?: ReadonlyArray<{ value: CardBatchSourceFilter; label: string }>;
}>(), {
    sources: () => CARD_BATCH_SOURCE_FILTERS,
});

const emit = defineEmits<{
    'update:sourceFilter': [value: CardBatchSourceFilter];
    'update:keyword': [value: string];
    issue: [];
    lookup: [];
    refresh: [];
    help: [];
}>();

const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const disabled = computed(() => !props.currentAppId);
const sourceLabel = computed(() => props.sources.find(option => option.value === props.sourceFilter)?.label ?? '全部批次');
const selectTriggerClass = 'app-control-panel h-9 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40';
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <Button
            data-testid="card-batch-lookup-button"
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="disabled"
            @click="emit('lookup')"
        >
            <ScanSearch class="w-3.5 h-3.5 mr-1.5" /> 按卡号查
        </Button>
        <Button
            data-testid="card-batch-issue-button"
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="disabled"
            @click="emit('issue')"
        >
            <TicketPlus class="w-3.5 h-3.5 mr-1.5" /> 发试用卡
        </Button>
    </Teleport>

    <Teleport v-if="hasAppFilterActions && currentAppId" to="#app-filter-actions" defer>
        <Button
            data-testid="card-batch-mobile-lookup-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="按卡号查"
            :disabled="disabled"
            @click="emit('lookup')"
        >
            <ScanSearch class="w-3.5 h-3.5" />
        </Button>
        <Button
            data-testid="card-batch-mobile-issue-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="发试用卡"
            :disabled="disabled"
            @click="emit('issue')"
        >
            <TicketPlus class="w-3.5 h-3.5" />
        </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <TooltipButton label="卡密管理说明" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" @click="emit('help')">
            <Lightbulb class="w-4 h-4" />
            <span class="sr-only">卡密管理说明</span>
        </TooltipButton>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="card-batch-header-refresh" label="刷新卡密批次" :loading="isRefreshing" :disabled="disabled" @refresh="emit('refresh')">
        <Button
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="isRefreshing || disabled"
            @click="emit('refresh')"
        >
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="card-batch-footer-count" class="text-xs text-muted-foreground">
            {{ sourceLabel }} <span class="font-bold text-foreground">{{ total }}</span> 批
            <span v-if="allowance" data-testid="card-batch-footer-allowance" class="hidden sm:inline">
                <span class="mx-1 text-muted-foreground/40">·</span>
                <HoverTooltip :content="`试用卡 ${allowance.cards} · 注册福利 ${allowance.gifts}`">
                    <span data-testid="card-batch-footer-allowance-value">免费在外 <span class="font-bold text-foreground">{{ allowance.live }} / {{ allowance.cap }}</span></span>
                </HoverTooltip>
            </span>
            <span v-else-if="allowanceUnavailable" data-testid="card-batch-footer-allowance" class="hidden sm:inline">
                <span class="mx-1 text-muted-foreground/40">·</span>免费额度暂不可用
            </span>
        </span>
    </Teleport>

    <div data-testid="card-batch-toolbar" class="flex flex-col gap-2 lg:flex-row lg:items-center" :class="{ 'pointer-events-none opacity-50': disabled }">
        <div class="relative min-w-0 lg:flex-1">
            <Label for="card-batch-search" class="sr-only">搜索批次</Label>
            <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
            <Input
                id="card-batch-search"
                data-testid="card-batch-search-input"
                :model-value="keyword"
                placeholder="搜索订单号或备注"
                aria-label="搜索批次"
                class="app-control-panel h-9 pl-9"
                :disabled="disabled"
                @update:model-value="emit('update:keyword', String($event))"
            />
        </div>
        <Label id="card-batch-source-filter-label" class="sr-only">筛选批次来源</Label>
        <Select :model-value="sourceFilter" :disabled="disabled" @update:model-value="value => emit('update:sourceFilter', value as CardBatchSourceFilter)">
            <SelectTrigger data-testid="card-batch-source-filter-select" :class="[selectTriggerClass, 'w-full sm:hidden']" aria-labelledby="card-batch-source-filter-label">
                <SelectValue />
            </SelectTrigger>
            <SelectContent align="end">
                <SelectItem v-for="option in sources" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
            </SelectContent>
        </Select>
        <FilterTabs
            :model-value="sourceFilter"
            :options="sources"
            ariaLabel="筛选批次来源"
            test-id="card-batch-source-filters"
            option-test-id-prefix="card-batch-source-filter"
            class="hidden sm:inline-flex"
            :disabled="disabled"
            @update:model-value="value => emit('update:sourceFilter', value as CardBatchSourceFilter)"
        />
    </div>
</template>
