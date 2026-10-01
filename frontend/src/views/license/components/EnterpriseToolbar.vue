<script setup lang="ts">
// EnterpriseToolbar: the enterprise page's header buttons, help and footer count.
import { Building2, Lightbulb, RefreshCw } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';

const CREATE_CLOSED = '这条线还没开企业授权';

defineProps<{
    currentAppId: string | null;
    total: number;
    canCreate: boolean;
    isRefreshing: boolean;
}>();

const emit = defineEmits<{
    create: [];
    refresh: [];
    help: [];
}>();

const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();
</script>

<template>
    <Teleport to="#page-header-actions" defer>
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
            共 <span class="font-bold text-foreground">{{ total }}</span> 家
        </span>
    </Teleport>
</template>
