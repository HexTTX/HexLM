<script setup lang="ts">
// EndUserListToolbar: status, sign-in mode and search filters, plus the page header buttons.
import { computed } from 'vue';
import { Lightbulb, RefreshCw, Search, Usb, UserPlus } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import {
    END_USER_MODES,
    END_USER_MODE_LABELS,
    END_USER_SEARCH_FIELDS,
    END_USER_STATUS_FILTERS,
    type EndUserMode,
    type EndUserSearchField,
    type EndUserStatusFilter,
} from '@/types/endUser';

const props = withDefaults(defineProps<{
    statusFilter: EndUserStatusFilter;
    modeFilter: EndUserMode | 'all';
    searchField: EndUserSearchField;
    keyword: string;
    currentAppId: string | null;
    total: number;
    isRefreshing: boolean;
    // False where accounts cannot be created here, such as the agent portal.
    canCreate?: boolean;
}>(), {
    canCreate: true,
});

const emit = defineEmits<{
    'update:statusFilter': [value: EndUserStatusFilter];
    'update:modeFilter': [value: EndUserMode | 'all'];
    'update:searchField': [value: EndUserSearchField];
    'update:keyword': [value: string];
    create: [];
    enrollDogs: [];
    refresh: [];
    help: [];
}>();

const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

const disabled = computed(() => !props.currentAppId);
const placeholder = computed(() => END_USER_SEARCH_FIELDS.find(field => field.value === props.searchField)?.placeholder ?? '');
const statusLabel = computed(() => END_USER_STATUS_FILTERS.find(option => option.value === props.statusFilter)?.label ?? '全部用户');
const selectTriggerClass = 'app-control-panel h-9 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40';
</script>

<template>
    <Teleport v-if="canCreate" to="#page-header-actions" defer>
        <Button
            data-testid="end-user-create-button"
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="disabled"
            @click="emit('create')"
        >
            <UserPlus class="w-3.5 h-3.5 mr-1.5" /> 新建账号
        </Button>
        <Button
            data-testid="end-user-dog-enroll-button"
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="disabled"
            @click="emit('enrollDogs')"
        >
            <Usb class="w-3.5 h-3.5 mr-1.5" /> 登记硬件狗
        </Button>
    </Teleport>

    <Teleport v-if="canCreate && hasAppFilterActions && currentAppId" to="#app-filter-actions" defer>
        <Button
            data-testid="end-user-mobile-create-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="新建账号"
            :disabled="disabled"
            @click="emit('create')"
        >
            <UserPlus class="w-3.5 h-3.5" />
        </Button>
        <Button
            data-testid="end-user-mobile-dog-enroll-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="登记硬件狗"
            :disabled="disabled"
            @click="emit('enrollDogs')"
        >
            <Usb class="w-3.5 h-3.5" />
        </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <TooltipButton label="用户档案说明" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" @click="emit('help')">
            <Lightbulb class="w-4 h-4" />
            <span class="sr-only">用户档案说明</span>
        </TooltipButton>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="end-user-header-refresh" label="刷新用户档案" :loading="isRefreshing" :disabled="disabled" @refresh="emit('refresh')">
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
        <span data-testid="end-user-footer-count" class="text-xs text-muted-foreground">
            {{ statusLabel }} <span class="font-bold text-foreground">{{ total }}</span> 人
        </span>
    </Teleport>

    <div data-testid="end-user-toolbar" class="flex flex-col gap-2 lg:flex-row lg:items-center" :class="{ 'pointer-events-none opacity-50': disabled }">
        <div data-testid="end-user-search-row" class="flex min-w-0 items-center gap-2 lg:flex-1">
            <Label id="end-user-search-field-label" class="sr-only">搜索字段</Label>
            <Select :model-value="searchField" :disabled="disabled" @update:model-value="value => emit('update:searchField', value as EndUserSearchField)">
                <SelectTrigger data-testid="end-user-search-field" :class="[selectTriggerClass, 'w-24']" aria-labelledby="end-user-search-field-label">
                    <SelectValue />
                </SelectTrigger>
                <SelectContent align="start">
                    <SelectItem v-for="field in END_USER_SEARCH_FIELDS" :key="field.value" :value="field.value">{{ field.label }}</SelectItem>
                </SelectContent>
            </Select>
            <div class="relative min-w-0 flex-1">
                <Label for="end-user-search" class="sr-only">搜索用户</Label>
                <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                    id="end-user-search"
                    data-testid="end-user-search-input"
                    :model-value="keyword"
                    :placeholder="placeholder"
                    aria-label="搜索用户"
                    class="app-control-panel h-9 pl-9"
                    :disabled="disabled"
                    @update:model-value="emit('update:keyword', String($event))"
                />
            </div>
        </div>
        <div data-testid="end-user-filter-row" class="flex min-w-0 items-center gap-2">
            <Label id="end-user-mode-filter-label" class="sr-only">筛选登录方式</Label>
            <Select :model-value="modeFilter" :disabled="disabled" @update:model-value="value => emit('update:modeFilter', value as EndUserMode | 'all')">
                <SelectTrigger data-testid="end-user-mode-filter" :class="[selectTriggerClass, 'w-24']" aria-labelledby="end-user-mode-filter-label">
                    <SelectValue />
                </SelectTrigger>
                <SelectContent align="end">
                    <SelectItem value="all">全部方式</SelectItem>
                    <SelectItem v-for="mode in END_USER_MODES" :key="mode" :value="mode">{{ END_USER_MODE_LABELS[mode] }}</SelectItem>
                </SelectContent>
            </Select>
            <Label id="end-user-status-filter-label" class="sr-only">筛选用户状态</Label>
            <Select :model-value="statusFilter" :disabled="disabled" @update:model-value="value => emit('update:statusFilter', value as EndUserStatusFilter)">
                <SelectTrigger data-testid="end-user-status-filter-select" :class="[selectTriggerClass, 'flex-1 sm:hidden']" aria-labelledby="end-user-status-filter-label">
                    <SelectValue />
                </SelectTrigger>
                <SelectContent align="end">
                    <SelectItem v-for="option in END_USER_STATUS_FILTERS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                </SelectContent>
            </Select>
            <FilterTabs
                :model-value="statusFilter"
                :options="END_USER_STATUS_FILTERS"
                ariaLabel="筛选用户状态"
                test-id="end-user-status-filters"
                option-test-id-prefix="end-user-status-filter"
                class="hidden sm:inline-flex"
                :disabled="disabled"
                @update:model-value="value => emit('update:statusFilter', value as EndUserStatusFilter)"
            />
        </div>
    </div>
</template>
