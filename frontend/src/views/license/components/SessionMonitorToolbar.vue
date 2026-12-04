<script setup lang="ts">
// SessionMonitorToolbar: search and version filter, plus the page header buttons and footer count.
import { computed } from 'vue';
import { Lightbulb, RefreshCw, Search } from 'lucide-vue-next';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import type { AppVersion } from '@/types/version';

// The select cannot hold an empty value, so "every version" has a name of its own.
const ALL_VERSIONS = 'all';

const props = defineProps<{
    keyword: string;
    versionId: string;
    versions: AppVersion[];
    currentAppId: string | null;
    total: number;
    onlineUsers: number;
    isRefreshing: boolean;
}>();

const emit = defineEmits<{
    'update:keyword': [value: string];
    'update:versionId': [value: string];
    refresh: [];
    help: [];
}>();

const { hasAppHeaderActions } = useTeleportTargetAvailability();

const disabled = computed(() => !props.currentAppId);
const selectTriggerClass = 'app-control-panel h-9 w-full shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:w-48';
</script>

<template>
    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <TooltipButton label="会话监控说明" variant="ghost" size="icon" class="h-9 w-9 text-warning/70 hover:text-warning" @click="emit('help')">
            <Lightbulb class="w-4 h-4" />
            <span class="sr-only">会话监控说明</span>
        </TooltipButton>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="session-monitor-header-refresh" label="刷新会话" :loading="isRefreshing" :disabled="disabled" @refresh="emit('refresh')">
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
        <span data-testid="session-footer-count" class="text-xs text-muted-foreground">
            在线 <span class="font-semibold tabular-nums text-foreground">{{ onlineUsers }}</span> 人<span class="mx-1 text-muted-foreground/40">·</span>会话 <span class="font-semibold tabular-nums text-foreground">{{ total }}</span> 个
        </span>
    </Teleport>

    <div data-testid="session-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center" :class="{ 'pointer-events-none opacity-50': disabled }">
        <div class="relative min-w-0 sm:flex-1">
            <Label for="session-search" class="sr-only">搜索会话</Label>
            <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
            <Input
                id="session-search"
                data-testid="session-search-input"
                :model-value="keyword"
                placeholder="搜索用户名或 IP"
                aria-label="搜索会话"
                class="app-control-panel h-9 pl-9"
                :disabled="disabled"
                @update:model-value="emit('update:keyword', String($event))"
            />
        </div>
        <Label id="session-version-filter-label" class="sr-only">按版本筛选</Label>
        <Select :model-value="versionId || ALL_VERSIONS" :disabled="disabled" @update:model-value="value => emit('update:versionId', value === ALL_VERSIONS ? '' : String(value))">
            <SelectTrigger data-testid="session-version-filter" :class="selectTriggerClass" aria-labelledby="session-version-filter-label">
                <SelectValue />
            </SelectTrigger>
            <SelectContent align="end">
                <SelectItem :value="ALL_VERSIONS">全部版本</SelectItem>
                <SelectItem v-for="version in versions" :key="version.version_id" :value="version.version_id">
                    版本 {{ version.version_number }}<template v-if="version.status === 'revoked'">（已吊销）</template>
                </SelectItem>
            </SelectContent>
        </Select>
    </div>
</template>
