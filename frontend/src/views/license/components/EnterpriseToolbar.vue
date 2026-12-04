<script setup lang="ts">
// EnterpriseToolbar: the enterprise selector, header buttons, help and footer count.
import { Building2, Lightbulb, RefreshCw } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import { ENTERPRISE_STATE_LABELS, enterpriseState, type Enterprise } from '@/types/enterprise';

const CREATE_CLOSED = '这条线还没开企业授权';

export interface EnterpriseFooterCount {
    count: number;
    unit: string;
}

defineProps<{
    currentAppId: string | null;
    enterprises: Enterprise[];
    selectedId: string;
    total: number;
    footerCount?: EnterpriseFooterCount | null;
    canCreate: boolean;
    isRefreshing: boolean;
}>();

const emit = defineEmits<{
    select: [id: string];
    create: [];
    refresh: [];
    help: [];
}>();

const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

function optionLabel(item: Enterprise): string {
    if (item.seat_cap === 0 && item.status === 'active') return `${item.name}（未开通）`;
    const state = enterpriseState(item);
    return state === 'active' ? item.name : `${item.name}（${ENTERPRISE_STATE_LABELS[state]}）`;
}
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <div v-if="enterprises.length > 0" data-testid="enterprise-org-picker" class="w-full min-w-0 sm:w-44">
            <label id="enterprise-org-selector-label" class="sr-only">选择企业</label>
            <Select :model-value="selectedId" @update:model-value="value => emit('select', String(value))">
                <SelectTrigger
                    data-testid="enterprise-org-select"
                    aria-labelledby="enterprise-org-selector-label"
                    class="app-control-panel h-8 w-full min-w-0 text-xs"
                >
                    <Building2 class="w-3.5 h-3.5 mr-2 shrink-0 text-muted-foreground" />
                    <SelectValue placeholder="选择企业" />
                </SelectTrigger>
                <SelectContent align="start">
                    <SelectItem
                        v-for="item in enterprises"
                        :key="item.organization_id"
                        :value="item.organization_id"
                        class="text-xs"
                    >
                        {{ optionLabel(item) }}
                    </SelectItem>
                </SelectContent>
            </Select>
        </div>
        <HoverTooltip :content="CREATE_CLOSED" :disabled="canCreate || !currentAppId">
            <span class="hidden sm:inline-flex">
                <Button
                    data-testid="enterprise-create-button"
                    variant="outline"
                    size="sm"
                    class="app-control-panel h-8 text-xs"
                    :disabled="!canCreate"
                    @click="emit('create')"
                >
                    <Building2 class="w-3.5 h-3.5 mr-1.5" /> 新建企业
                </Button>
            </span>
        </HoverTooltip>
    </Teleport>

    <Teleport v-if="hasAppFilterActions && currentAppId" to="#app-filter-actions" defer>
        <Button
            data-testid="enterprise-mobile-create-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="新建企业"
            :disabled="!canCreate"
            @click="emit('create')"
        >
            <Building2 class="w-3.5 h-3.5" />
        </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <TooltipButton label="企业用户说明" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" @click="emit('help')">
            <Lightbulb class="w-4 h-4" />
            <span class="sr-only">企业用户说明</span>
        </TooltipButton>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="enterprise-header-refresh" label="刷新企业" :loading="isRefreshing" :disabled="!currentAppId" @refresh="emit('refresh')">
        <Button
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="isRefreshing || !currentAppId"
            @click="emit('refresh')"
        >
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport to="#page-footer-actions" defer>
        <span data-testid="enterprise-footer-count" class="text-xs text-muted-foreground">
            <template v-if="footerCount">
                共 <span class="font-semibold tabular-nums text-foreground">{{ footerCount.count }}</span> {{ footerCount.unit }}
            </template>
            <template v-else>
                共 <span class="font-semibold tabular-nums text-foreground">{{ total }}</span> 家
            </template>
        </span>
    </Teleport>
</template>
