<script setup lang="ts">
import { Ban, CheckSquare, Clock, Eye, KeyRound, Mail, Monitor, MoreHorizontal, RefreshCw, Square, Zap } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import { cn } from '@/lib/utils';
import { formatDateTime, formatTime } from '@/utils/formatters';
import type { LicenseUser } from '@/types';
import { userStatusConfig, vipLabels } from '@/types';

const props = defineProps<{
    user: LicenseUser;
    isManageMode: boolean;
    isSelected: boolean;
    isMobileSummaryExpanded?: boolean;
}>();

const emit = defineEmits<{
    select: [userId: string];
    'view-detail': [user: LicenseUser];
    'reset-password': [user: LicenseUser];
    'reset-device': [user: LicenseUser];
    'toggle-ban': [user: LicenseUser];
    'toggle-mobile-summary': [userId: string];
}>();

const handleRowClick = () => {
    if (props.isManageMode) {
        emit('select', props.user.id);
        return;
    }
    emit('toggle-mobile-summary', props.user.id);
};
</script>

<template>
    <div
        data-testid="license-user-row"
        @click="handleRowClick"
        :aria-expanded="isMobileSummaryExpanded"
        :class="cn(
            'px-3 py-2.5 hover:bg-muted/30 transition-colors',
            isManageMode && 'cursor-pointer',
            !isManageMode && 'max-sm:cursor-pointer',
            isManageMode && isSelected && 'bg-primary/5 border-l-4 border-l-primary'
        )"
    >
        <div data-testid="user-row-grid" class="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-3 text-sm sm:grid-cols-[minmax(220px,1.15fr)_minmax(150px,0.75fr)_minmax(170px,0.8fr)_minmax(190px,0.95fr)_40px] sm:divide-x sm:divide-border/60 sm:gap-0 max-sm:items-start max-sm:gap-y-2">
            <div data-testid="user-desktop-identity" class="hidden min-w-0 items-center gap-2 p-3 sm:flex">
                <span v-if="isManageMode" class="flex h-6 w-5 shrink-0 items-center justify-center">
                    <component :is="isSelected ? CheckSquare : Square" :class="cn('h-5 w-5', isSelected ? 'text-primary' : 'text-muted-foreground')" />
                </span>
                <IdenticonAvatar :seed="user.id" size="sm" :label="`${user.username || user.id}头像`" />
                <div class="min-w-0">
                    <p class="truncate font-semibold text-foreground">{{ user.username }}</p>
                    <p class="mt-0.5 flex min-w-0 items-center gap-1 truncate text-xs text-muted-foreground">
                        <Mail class="h-3 w-3 shrink-0" /> {{ user.email || '未设置邮箱' }}
                    </p>
                </div>
            </div>
            <div data-testid="user-desktop-access" class="hidden min-w-0 space-y-1 p-3 sm:block">
                <Badge :class="cn('h-5 text-[10px]', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)">
                    {{ userStatusConfig[user.status]?.label || user.status }}
                </Badge>
                <p class="truncate text-xs text-muted-foreground">{{ user.vip_level > 0 ? (vipLabels[user.vip_level] || `VIP${user.vip_level}`) : '普通用户' }}</p>
            </div>
            <div data-testid="user-desktop-benefits" class="hidden min-w-0 space-y-1 p-3 sm:block">
                <p class="flex items-center text-sm text-blue-600"><Clock class="mr-1 h-3.5 w-3.5" />{{ formatTime(user.balance_time) }}</p>
                <p class="flex items-center text-xs text-green-600"><Zap class="mr-1 h-3.5 w-3.5" />{{ user.balance_points }} 点</p>
            </div>
            <div data-testid="user-desktop-activity" class="hidden min-w-0 space-y-1 p-3 sm:block">
                <p class="flex items-center truncate text-xs text-muted-foreground"><Monitor class="mr-1 h-3.5 w-3.5 shrink-0" />{{ user.device_id || '未绑定设备' }}</p>
                <p class="truncate text-xs text-muted-foreground">{{ user.last_login_at ? `最近登录 ${formatDateTime(user.last_login_at)}` : '从未登录' }}</p>
            </div>
            <div v-if="!isManageMode" data-testid="user-desktop-actions" class="hidden justify-self-end p-3 sm:block" @click.stop>
                <DropdownMenu>
                    <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8 text-muted-foreground hover:text-foreground">
                        <MoreHorizontal class="w-4 h-4" />
                    </TooltipDropdownMenuTriggerButton>
                    <DropdownMenuContent align="end">
                        <DropdownMenuItem @click="emit('view-detail', user)"><Eye class="w-4 h-4 mr-2" /> 查看详情</DropdownMenuItem>
                        <DropdownMenuItem @click="emit('reset-password', user)"><KeyRound class="w-4 h-4 mr-2" /> 重置密码</DropdownMenuItem>
                        <DropdownMenuItem @click="emit('reset-device', user)"><RefreshCw class="w-4 h-4 mr-2" /> 解绑设备</DropdownMenuItem>
                        <DropdownMenuItem @click="emit('toggle-ban', user)" :class="user.status === 'banned' ? 'text-green-600' : 'text-destructive'"><Ban class="w-4 h-4 mr-2" /> {{ user.status === 'banned' ? '解除封禁' : '封禁用户' }}</DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>
            <div v-else class="hidden h-8 w-8 sm:block" aria-hidden="true" />

            <div data-testid="user-avatar-cell" class="flex items-center gap-2 max-sm:self-start sm:hidden">
                <Transition name="list-row-select-fade">
                    <div
                        v-if="isManageMode"
                        class="list-row-select-transition list-row-select-fade flex h-8 w-6 items-center justify-center"
                        :data-testid="`user-row-select-transition-${user.id}`"
                    >
                        <span
                            :key="isSelected ? 'selected' : 'unselected'"
                            :data-testid="`user-selection-icon-${user.id}`"
                            class="user-selection-icon-transition user-selection-icon-pop flex h-5 w-5 items-center justify-center"
                        >
                            <component
                                :is="isSelected ? CheckSquare : Square"
                                :class="cn('h-5 w-5', isSelected ? 'text-primary' : 'text-muted-foreground')"
                            />
                        </span>
                    </div>
                </Transition>
                <IdenticonAvatar
                    :seed="user.id"
                    size="sm"
                    :label="`${user.username || user.id}头像`"
                />
            </div>

            <div data-testid="user-name-cell" class="min-w-0 sm:hidden">
                <div class="flex min-w-0 items-center gap-2">
                    <span class="truncate font-semibold text-foreground">{{ user.username }}</span>
                </div>
                <div class="flex items-center text-[11px] text-muted-foreground">
                    <Monitor class="mr-1 h-3 w-3 shrink-0" />
                    <span class="truncate">{{ user.device_id || '未绑定' }}</span>
                </div>
            </div>

            <div data-testid="user-email-cell" class="flex min-w-0 items-center text-muted-foreground sm:hidden">
                <Mail class="mr-1.5 h-3.5 w-3.5 shrink-0" />
                <span class="truncate">{{ user.email || '未设置' }}</span>
            </div>

            <div data-testid="user-badge-cell" class="sm:hidden">
                <Badge v-if="user.vip_level > 0" variant="outline" class="h-5 text-[10px] text-amber-600 border-amber-500/30">
                    {{ vipLabels[user.vip_level] || `VIP${user.vip_level}` }}
                </Badge>
                <span v-else class="text-xs text-muted-foreground">-</span>
            </div>

            <div data-testid="user-status-cell" class="sm:hidden">
                <Badge :class="cn('h-5 text-[10px]', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)">
                    {{ userStatusConfig[user.status]?.label || user.status }}
                </Badge>
            </div>

            <div data-testid="user-time-cell" class="flex items-center text-blue-600 sm:hidden">
                <Clock class="mr-1 h-3.5 w-3.5 shrink-0" />
                <span class="truncate">{{ formatTime(user.balance_time) }}</span>
            </div>

            <div data-testid="user-points-cell" class="flex items-center text-green-600 sm:hidden">
                <Zap class="mr-1 h-3.5 w-3.5 shrink-0" />
                <span class="truncate">{{ user.balance_points }} 点</span>
            </div>

            <div data-testid="user-last-login-cell" class="truncate text-xs text-muted-foreground sm:hidden">
                {{ user.last_login_at ? formatDateTime(user.last_login_at) : '从未登录' }}
            </div>

            <div data-testid="user-actions-cell" class="flex justify-end max-sm:col-start-3 max-sm:row-start-1 max-sm:items-start max-sm:gap-1 sm:hidden" @click.stop>
                <div data-testid="user-mobile-actions" class="hidden items-center justify-end gap-1 max-sm:flex">
                    <Badge
                        data-testid="user-mobile-status-badge"
                        :class="cn('hidden h-5 shrink-0 text-[10px]', 'max-sm:inline-flex', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)"
                    >
                        {{ userStatusConfig[user.status]?.label || user.status }}
                    </Badge>
                </div>
                <Transition name="list-row-actions-fade" mode="out-in">
                    <div
                        v-if="isManageMode"
                        key="manage-actions-placeholder"
                        class="list-row-actions-transition list-row-actions-fade h-8 w-8"
                        :data-testid="`user-row-actions-transition-${user.id}`"
                        aria-hidden="true"
                    />
                    <div
                        v-else
                        key="row-actions-menu"
                        class="list-row-actions-transition list-row-actions-fade"
                        :data-testid="`user-row-actions-transition-${user.id}`"
                    >
                        <DropdownMenu>
                            <TooltipDropdownMenuTriggerButton label="更多操作" class="h-8 w-8">
                                <MoreHorizontal class="w-4 h-4" />
                            </TooltipDropdownMenuTriggerButton>
                            <DropdownMenuContent align="end">
                                <DropdownMenuItem @click="emit('view-detail', user)">
                                    <Eye class="w-4 h-4 mr-2" /> 查看详情
                                </DropdownMenuItem>
                                <DropdownMenuItem @click="emit('reset-password', user)">
                                    <KeyRound class="w-4 h-4 mr-2" /> 重置密码
                                </DropdownMenuItem>
                                <DropdownMenuItem @click="emit('reset-device', user)">
                                    <RefreshCw class="w-4 h-4 mr-2" /> 解绑设备
                                </DropdownMenuItem>
                                <DropdownMenuItem @click="emit('toggle-ban', user)" :class="user.status === 'banned' ? 'text-green-600' : 'text-destructive'">
                                    <Ban class="w-4 h-4 mr-2" /> {{ user.status === 'banned' ? '解除封禁' : '封禁用户' }}
                                </DropdownMenuItem>
                            </DropdownMenuContent>
                        </DropdownMenu>
                    </div>
                </Transition>
            </div>

            <div data-testid="user-mobile-contact" class="hidden min-w-0 items-center gap-2 text-xs text-muted-foreground max-sm:col-span-3 max-sm:flex">
                <Mail class="mr-1.5 h-3.5 w-3.5 shrink-0" />
                <span class="truncate">{{ user.email || '未设置' }}</span>
            </div>

            <Transition name="list-row-mobile-summary">
                <div v-if="isMobileSummaryExpanded" data-testid="user-mobile-summary-panel" class="hidden rounded-lg bg-background/45 px-2.5 py-2 max-sm:col-span-3 max-sm:block">
                    <div data-testid="user-mobile-summary-vip" class="mb-1.5 flex min-w-0 items-center justify-between gap-2 text-xs text-muted-foreground">
                        <span class="shrink-0">会员</span>
                        <Badge v-if="user.vip_level > 0" data-testid="user-mobile-vip-badge" variant="outline" class="h-5 shrink-0 text-[10px] text-amber-600 border-amber-500/30">
                            {{ vipLabels[user.vip_level] || `VIP${user.vip_level}` }}
                        </Badge>
                        <Badge v-else data-testid="user-mobile-vip-badge" variant="outline" class="h-5 shrink-0 text-[10px] text-muted-foreground border-border/60">
                            普通用户
                        </Badge>
                    </div>
                    <div data-testid="user-mobile-balance-grid" class="hidden gap-2 max-sm:grid max-sm:grid-cols-2">
                        <div data-testid="user-mobile-balance-points" class="flex min-w-0 items-center justify-between gap-2 rounded-md bg-background/35 px-2 py-1.5">
                            <span class="shrink-0 text-[11px] text-muted-foreground">点数</span>
                            <span class="flex min-w-0 items-center text-green-600">
                                <Zap class="mr-1 h-3.5 w-3.5 shrink-0" />
                                <span class="truncate">{{ user.balance_points }} 点</span>
                            </span>
                        </div>
                        <div data-testid="user-mobile-balance-time" class="flex min-w-0 items-center justify-between gap-2 rounded-md bg-background/35 px-2 py-1.5">
                            <span class="shrink-0 text-[11px] text-muted-foreground">时长</span>
                            <span class="flex min-w-0 items-center text-blue-600">
                                <Clock class="mr-1 h-3.5 w-3.5 shrink-0" />
                                <span class="truncate">{{ formatTime(user.balance_time) }}</span>
                            </span>
                        </div>
                    </div>
                    <div data-testid="user-mobile-last-login" class="mt-1 truncate text-xs text-muted-foreground">
                        最后登录: {{ user.last_login_at ? formatDateTime(user.last_login_at) : '从未登录' }}
                    </div>
                </div>
            </Transition>
        </div>
    </div>
</template>

<style scoped>
.list-row-select-fade-enter-active,
.list-row-select-fade-leave-active,
.list-row-actions-fade-enter-active,
.list-row-actions-fade-leave-active,
.list-row-mobile-summary-enter-active,
.list-row-mobile-summary-leave-active {
    transition: opacity 160ms ease, transform 160ms ease;
}

.list-row-select-fade-enter-from,
.list-row-select-fade-leave-to {
    opacity: 0;
    transform: translateX(-6px);
}

.user-selection-icon-pop {
    animation: user-selection-icon-pop 220ms cubic-bezier(0.2, 0.9, 0.25, 1.15);
    transform-origin: center;
}

@keyframes user-selection-icon-pop {
    0% {
        opacity: 0;
        transform: scale(0.55);
    }

    65% {
        opacity: 1;
        transform: scale(1.16);
    }

    100% {
        opacity: 1;
        transform: scale(1);
    }
}

.list-row-actions-fade-enter-from,
.list-row-actions-fade-leave-to {
    opacity: 0;
    transform: translateX(6px);
}

.list-row-mobile-summary-enter-from,
.list-row-mobile-summary-leave-to {
    opacity: 0;
    transform: translateY(-4px);
}
</style>
