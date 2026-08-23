/******************************************************************************
 *  File: frontend/src/views/license/components/UserListToolbar.vue
 *  Description: Vue component UserListToolbar for UserListToolbar, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { useTeleportTargetAvailability } from '@/composables/useTeleportTargetAvailability';
import {
    Ban,
    Check,
    CheckSquare,
    Clock,
    Download,
    Eye,
    EyeOff,
    Lightbulb,
    Minus,
    Plus,
    RefreshCw,
    Search,
    Settings,
    Snowflake,
    Square,
    Trash2,
    XCircle,
} from 'lucide-vue-next';
import { Button, TooltipButton } from '@/components/ui/button';
import CompactDesktopRefreshButton from '@/components/CompactDesktopRefreshButton.vue';
import FilterTabs from '@/components/FilterTabs.vue';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';
import { userStatusConfig } from '@/types';

type UserStatusFilter = 'all' | 'active' | 'expired' | 'banned' | 'frozen' | 'hidden';

const props = defineProps<{
    searchQuery: string;
    statusFilter: UserStatusFilter;
    isManageMode: boolean;
    currentAppId: string | null;
    userCount: number;
    total: number;
    selectedCount: number;
    isAllSelected: boolean;
    isProcessing: boolean;
    isRefreshing: boolean;
}>();

const emit = defineEmits<{
    'update:searchQuery': [value: string];
    'update:statusFilter': [value: UserStatusFilter];
    'export-users': [];
    'refresh-users': [];
    'show-help': [];
    'open-create-dialog': [];
    'show-confirm': [actionType: string];
    'open-deduct-dialog': [];
    'open-add-dialog': [];
    'enter-manage-mode': [];
    'exit-manage-mode': [];
    'toggle-select-all': [];
}>();

const statusOptions: Array<{ value: UserStatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'active', label: '正常' },
    { value: 'expired', label: '过期' },
    { value: 'frozen', label: '冻结' },
    { value: 'banned', label: '封禁' },
    { value: 'hidden', label: '隐藏' },
];

const managementButtonClass = 'app-control-panel h-8 w-full sm:w-20 shrink-0 border-primary/30 text-xs text-primary shadow-sm hover:bg-primary/10 hover:text-primary';
const manageActionButtonClass = 'h-8 w-full justify-start text-xs';

const { hasAppHeaderActions, hasAppFilterActions } = useTeleportTargetAvailability();

function toggleManageMode() {
    if (props.isManageMode) {
        emit('exit-manage-mode');
        return;
    }
    emit('enter-manage-mode');
}
</script>

<template>
    <Teleport to="#page-header-actions" defer>
        <Button
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="userCount === 0 || !currentAppId"
            @click="emit('export-users')"
        >
            <Download class="w-3.5 h-3.5 mr-1.5" /> 导出
        </Button>
    </Teleport>

    <Teleport v-if="hasAppFilterActions && currentAppId" to="#app-filter-actions" defer>
        <Button
            data-testid="user-mobile-export-button"
            variant="outline"
            size="icon"
            class="app-control-panel h-8 w-8 !flex-none sm:hidden"
            aria-label="导出用户"
            :disabled="userCount === 0 || !currentAppId"
            @click="emit('export-users')"
        >
            <Download class="w-3.5 h-3.5" />
        </Button>
    </Teleport>

    <Teleport v-if="hasAppHeaderActions" to="#app-header-actions" defer>
        <TooltipButton
            label="授权体系说明"
            variant="ghost"
            size="icon"
            class="h-9 w-9 text-amber-400/70 hover:text-amber-400"
            @click="emit('show-help')"
        >
            <Lightbulb class="w-4 h-4" />
            <span class="sr-only">授权体系说明</span>
        </TooltipButton>
    </Teleport>

    <CompactDesktopRefreshButton data-testid="user-list-header-refresh" label="刷新用户档案" :loading="isRefreshing" :disabled="!currentAppId" @refresh="emit('refresh-users')">
        <Button
            variant="outline"
            size="sm"
            class="app-control-panel hidden h-8 text-xs sm:inline-flex"
            :disabled="isRefreshing || !currentAppId"
            @click="emit('refresh-users')"
        >
            <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" /> 刷新
        </Button>
    </CompactDesktopRefreshButton>

    <Teleport to="#page-footer-actions" defer>
        <Transition name="manage-footer-fade" mode="out-in">
            <div v-if="!isManageMode" key="user-normal-footer" class="flex items-center gap-3 flex-shrink-0">
                <span class="text-xs text-muted-foreground">
                    {{ statusFilter === 'all' ? '全部' : userStatusConfig[statusFilter]?.label }}
                    <span class="font-bold text-foreground">{{ total }}</span> 人
                </span>
            </div>
            <div v-else key="user-manage-footer" data-testid="user-manage-footer" class="flex w-full min-w-0 flex-shrink-0 items-center justify-between gap-3 sm:w-auto sm:justify-start">
                <span class="text-xs text-muted-foreground">
                    {{ statusFilter === 'all' ? '全部' : userStatusConfig[statusFilter]?.label }}
                    <span class="font-bold text-foreground">{{ total }}</span> 人
                </span>
                <span class="text-muted-foreground/30">|</span>
                <span class="text-xs text-muted-foreground">
                    已选 <span class="font-bold text-foreground">{{ selectedCount }}</span> 人
                </span>
            </div>
        </Transition>
    </Teleport>

    <Teleport to="body">
        <Transition name="manage-rail-slide" appear>
            <div
                v-if="isManageMode"
                class="manage-rail-transition-host manage-rail-slide fixed bottom-20 right-0 z-page-action"
                data-testid="user-manage-action-rail-transition"
            >
                <div
                    class="manage-action-rail--peek flex max-h-[calc(100dvh-7rem)] w-24 flex-col gap-1.5 overflow-x-hidden overflow-y-auto overscroll-contain"
                    data-testid="user-manage-action-rail"
                >
                    <div class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="outline"
                            :class="cn(manageActionButtonClass, 'text-primary hover:text-primary hover:bg-primary/10 border-primary/30')"
                            @click="emit('toggle-select-all')"
                        >
                            <component :is="isAllSelected ? CheckSquare : Square" class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">{{ isAllSelected ? '取消全选' : '全选' }}</span>
                        </Button>
                    </div>
                    <div class="my-1 h-px bg-border/70" data-testid="user-manage-action-separator" />

                    <div class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="outline"
                            :class="cn(manageActionButtonClass, 'text-primary hover:text-primary hover:bg-primary/10 border-primary/30')"
                            @click="emit('open-create-dialog')"
                        >
                            <Plus class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">新建</span>
                        </Button>
                    </div>
                    <div class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="outline"
                            :class="cn(manageActionButtonClass, 'text-green-600 hover:text-green-700 hover:bg-green-50 border-green-200')"
                            :disabled="selectedCount === 0 || isProcessing"
                            @click="emit('open-add-dialog')"
                        >
                            <Plus class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">增加</span>
                        </Button>
                    </div>
                    <div class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="outline"
                            :class="cn(manageActionButtonClass, 'text-orange-600 hover:text-orange-700 hover:bg-orange-50 border-orange-200')"
                            :disabled="selectedCount === 0 || isProcessing"
                            @click="emit('open-deduct-dialog')"
                        >
                            <Minus class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">扣除</span>
                        </Button>
                    </div>

                    <div class="my-1 h-px bg-border/70" data-testid="user-manage-action-separator" />

                    <div class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="outline"
                            :class="cn(manageActionButtonClass, 'text-green-600 hover:text-green-700 hover:bg-green-50 border-green-200')"
                            :disabled="selectedCount === 0 || isProcessing"
                            @click="emit('show-confirm', 'active')"
                        >
                            <Check class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">正常</span>
                        </Button>
                    </div>
                    <div class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="outline"
                            :class="cn(manageActionButtonClass, 'text-amber-600 hover:text-amber-700 hover:bg-amber-50 border-amber-200')"
                            :disabled="selectedCount === 0 || isProcessing"
                            @click="emit('show-confirm', 'expired')"
                        >
                            <Clock class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">过期</span>
                        </Button>
                    </div>
                    <div v-if="statusFilter !== 'frozen'" class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="outline"
                            :class="cn(manageActionButtonClass, 'text-blue-600 hover:text-blue-700 hover:bg-blue-50 border-blue-200')"
                            :disabled="selectedCount === 0 || isProcessing"
                            @click="emit('show-confirm', 'frozen')"
                        >
                            <Snowflake class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">冻结</span>
                        </Button>
                    </div>
                    <div v-else class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="outline"
                            :class="cn(manageActionButtonClass, 'text-blue-600 hover:text-blue-700 hover:bg-blue-50 border-blue-200')"
                            :disabled="selectedCount === 0 || isProcessing"
                            @click="emit('show-confirm', 'unfreeze')"
                        >
                            <Snowflake class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">解冻</span>
                        </Button>
                    </div>

                    <div class="my-1 h-px bg-border/70" data-testid="user-manage-action-separator" />

                    <div class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="outline"
                            :class="cn(manageActionButtonClass, 'text-red-600 hover:text-red-700 hover:bg-red-50 border-red-200')"
                            :disabled="selectedCount === 0 || isProcessing"
                            @click="emit('show-confirm', 'banned')"
                        >
                            <Ban class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">封禁</span>
                        </Button>
                    </div>
                    <div v-if="statusFilter !== 'hidden'" class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="outline"
                            :class="cn(manageActionButtonClass, 'text-zinc-600 hover:text-zinc-700 hover:bg-zinc-50 border-zinc-200')"
                            :disabled="selectedCount === 0 || isProcessing"
                            @click="emit('show-confirm', 'hide')"
                        >
                            <EyeOff class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">隐藏</span>
                        </Button>
                    </div>
                    <div v-else class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="outline"
                            :class="cn(manageActionButtonClass, 'text-zinc-600 hover:text-zinc-700 hover:bg-zinc-50 border-zinc-200')"
                            :disabled="selectedCount === 0 || isProcessing"
                            @click="emit('show-confirm', 'unhide')"
                        >
                            <Eye class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">恢复</span>
                        </Button>
                    </div>
                    <div class="manage-action-button-shell--peek">
                        <Button
                            size="sm"
                            variant="destructive"
                            :class="manageActionButtonClass"
                            :disabled="selectedCount === 0 || isProcessing"
                            @click="emit('show-confirm', 'delete')"
                        >
                            <Trash2 class="w-3.5 h-3.5 mr-1 shrink-0" />
                            <span class="manage-action-button-label">删除</span>
                        </Button>
                    </div>
                </div>
            </div>
        </Transition>
    </Teleport>

    <div data-testid="user-list-toolbar" class="flex flex-col gap-2 sm:flex-row sm:items-center" :class="{ 'opacity-50 pointer-events-none': !currentAppId }">
        <div data-testid="user-search-filter-row" class="flex w-full min-w-0 items-center gap-2 sm:min-w-[220px] sm:flex-1">
            <div class="relative min-w-0 flex-1">
                <Label for="user-search" class="sr-only">搜索用户</Label>
                <Search class="pointer-events-none absolute left-3 top-1/2 z-10 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                    id="user-search"
                    data-testid="user-search-field"
                    :model-value="searchQuery"
                    aria-label="搜索用户"
                    placeholder="搜索用户名、邮箱或设备ID..."
                    class="app-control-panel h-9 pl-9"
                    :disabled="!currentAppId"
                    @update:model-value="emit('update:searchQuery', String($event))"
                />
            </div>
            <Label id="user-status-filter-label" for="user-status-filter" class="sr-only">筛选用户状态</Label>
            <Select id="user-status-filter" :model-value="statusFilter" @update:model-value="value => emit('update:statusFilter', value as UserStatusFilter)">
                <SelectTrigger
                    id="user-status-filter-trigger"
                    data-testid="user-status-filter-select"
                    class="app-control-panel h-9 w-24 shrink-0 border-muted/70 px-3 text-xs shadow-none hover:border-primary/30 hover:bg-muted/40 sm:hidden"
                    aria-labelledby="user-status-filter-label"
                    aria-label="筛选用户状态"
                    :disabled="!currentAppId"
                >
                    <SelectValue />
                </SelectTrigger>
                <SelectContent align="end" :class="['min-w-0', 'sm:min-w-32']">
                    <SelectItem v-for="option in statusOptions" :key="option.value" :value="option.value">
                        {{ option.label }}
                    </SelectItem>
                </SelectContent>
            </Select>
            <Button
                data-testid="user-mobile-manage-button"
                variant="outline"
                size="icon"
                class="app-control-panel h-9 w-9 shrink-0 border-primary/30 text-primary shadow-sm hover:bg-primary/10 hover:text-primary sm:hidden"
                :aria-label="isManageMode ? '退出管理模式' : '进入管理模式'"
                :disabled="!currentAppId"
                @click="toggleManageMode"
            >
                <XCircle v-if="isManageMode" class="w-3.5 h-3.5" />
                <Settings v-else class="w-3.5 h-3.5" />
            </Button>
        </div>
        <FilterTabs
            :model-value="statusFilter"
            :options="statusOptions"
            ariaLabel="筛选用户状态"
            test-id="user-status-segmented-filters"
            option-test-id-prefix="user-status-filter-chip"
            class="hidden sm:inline-flex"
            :disabled="!currentAppId"
            @update:model-value="value => emit('update:statusFilter', value as UserStatusFilter)"
        />
        <Button
            data-testid="user-desktop-manage-button"
            variant="outline"
            size="sm"
            :class="cn(managementButtonClass, 'hidden sm:inline-flex')"
            :disabled="!currentAppId"
            @click="toggleManageMode"
        >
            <XCircle v-if="isManageMode" class="w-3.5 h-3.5 mr-1.5" />
            <Settings v-else class="w-3.5 h-3.5 mr-1.5" />
            {{ isManageMode ? '退出' : '管理' }}
        </Button>
    </div>
</template>

<style scoped>
.manage-rail-slide-enter-active,
.manage-rail-slide-leave-active {
    transition: opacity 200ms ease, transform 200ms ease;
}

.manage-rail-slide-enter-from,
.manage-rail-slide-leave-to {
    opacity: 0;
    transform: translateX(14px);
}

.manage-footer-fade-enter-active,
.manage-footer-fade-leave-active {
    transition: opacity 180ms ease, transform 180ms ease;
}

.manage-footer-fade-enter-from,
.manage-footer-fade-leave-to {
    opacity: 0;
    transform: translateY(4px);
}
</style>
