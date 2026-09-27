/******************************************************************************
 *  File: frontend/src/views/license/components/UserListRowItem.vue
 *  Description: Vue component UserListRowItem for UserListRowItem, with script setup and template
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
import { computed } from 'vue';
import { Ban, Clock, Eye, Globe, KeyRound, Mail, Monitor, MoreHorizontal, RefreshCw, Zap } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import IPLocationText from '@/components/IPLocationText.vue';
import { cn } from '@/lib/utils';
import { formatDateTime, formatTime } from '@/utils/formatters';
import type { LicenseUser } from '@/types';
import { userStatusConfig, vipLabels } from '@/types';

const props = defineProps<{
    user: LicenseUser;
    isManageMode: boolean;
    isSelected: boolean;
    isMobileSummaryExpanded?: boolean;
    desktopGridStyle?: Record<string, string>;
}>();

const emit = defineEmits<{
    select: [userId: string];
    'view-detail': [user: LicenseUser];
    'reset-password': [user: LicenseUser];
    'reset-device': [user: LicenseUser];
    'toggle-ban': [user: LicenseUser];
    'toggle-mobile-summary': [userId: string];
}>();

const displayNetwork = computed(() => {
    const hasCurrentSession = Boolean(props.user.current_session_ip?.trim());
    return {
        ip: hasCurrentSession ? props.user.current_session_ip : props.user.last_login_ip,
        location: hasCurrentSession ? props.user.current_session_location : props.user.last_login_location,
        carrier: hasCurrentSession ? props.user.current_session_carrier : props.user.last_login_carrier,
    };
});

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
        :aria-expanded="!isManageMode && isMobileSummaryExpanded"
        :class="cn(
            'px-3 py-2.5 hover:bg-muted/30 transition-colors lg:px-0 lg:py-0',
            isManageMode && 'cursor-pointer',
            !isManageMode && 'max-lg:cursor-pointer',
            isManageMode && isSelected && 'bg-primary/5 border-l-4 border-l-primary first:rounded-tl-xl last:rounded-bl-xl'
        )"
    >
        <div data-testid="user-row-grid" :style="desktopGridStyle" class="grid grid-cols-[32px_minmax(0,1fr)_auto] items-center gap-3 text-sm lg:grid-cols-[minmax(220px,1fr)_140px_minmax(220px,1fr)_68px_minmax(190px,347px)_83px] lg:divide-x lg:divide-border/60 lg:gap-0 max-lg:items-start max-lg:gap-y-2">
            <div data-testid="user-desktop-identity" class="hidden min-w-0 items-center gap-2 p-3 lg:flex lg:py-2">
                <IdenticonAvatar :seed="user.id" size="sm" :label="`${user.username || user.id}头像`" />
                <div class="min-w-0">
                    <p class="truncate font-semibold text-foreground">{{ user.username }}</p>
                    <p data-testid="user-desktop-identity-email" class="mt-0.5 flex min-w-0 items-center gap-1 truncate text-xs text-muted-foreground lg:hidden">
                        <Mail class="h-3 w-3 shrink-0" /> {{ user.email || '未设置邮箱' }}
                    </p>
                </div>
            </div>
            <div data-testid="user-desktop-region" class="hidden min-w-0 items-center justify-center gap-1 p-3 text-xs text-muted-foreground lg:flex lg:justify-center lg:py-2">
                <Globe class="h-3.5 w-3.5 shrink-0" />
                <IPLocationText
                    :ip="displayNetwork.ip"
                    :location="displayNetwork.location"
                    :carrier="displayNetwork.carrier"
                    location-only
                    class="px-0 py-0 font-sans text-xs"
                />
            </div>
            <div data-testid="user-desktop-benefits" class="hidden min-w-0 lg:grid lg:grid-cols-2 lg:divide-x lg:divide-border/60 lg:p-0">
                <p class="flex min-w-0 items-center px-3 py-3 text-sm text-blue-600 lg:justify-center lg:py-2"><Clock class="mr-1 h-3.5 w-3.5 shrink-0" />{{ user.is_permanent ? '永久' : formatTime(user.balance_time) }}</p>
                <p class="flex min-w-0 items-center px-3 py-3 text-sm text-green-600 lg:justify-center lg:py-2"><Zap class="mr-1 h-3.5 w-3.5 shrink-0" />{{ user.is_unlimited_points ? '无上' : `${user.balance_points} 点` }}</p>
            </div>
            <div data-testid="user-desktop-access" class="hidden min-w-0 p-3 lg:flex lg:items-center lg:justify-center lg:py-2">
                <Badge :class="cn('h-5 text-[10px]', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)">
                    {{ userStatusConfig[user.status]?.label || user.status }}
                </Badge>
            </div>
            <div data-testid="user-desktop-activity" class="hidden min-w-0 p-3 lg:block lg:py-2">
                <p class="flex items-center truncate text-xs text-muted-foreground"><Monitor class="mr-1 h-3.5 w-3.5 shrink-0" />{{ user.device_id || '未绑定设备' }}</p>
                <p class="hidden truncate text-xs text-muted-foreground">{{ user.last_login_at ? `最近登录 ${formatDateTime(user.last_login_at)}` : '从未登录' }}</p>
            </div>

            <div v-if="!isManageMode" data-testid="user-desktop-actions" class="hidden p-3 lg:flex lg:items-center lg:justify-end lg:py-2" @click.stop>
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
            <div v-else class="hidden h-8 w-8 lg:block" aria-hidden="true" />

            <Transition name="list-row-mobile-summary">
                <div
                    v-if="!isManageMode && isMobileSummaryExpanded"
                    data-testid="user-desktop-summary-panel"
                    :style="desktopGridStyle"
                    class="hidden border-t border-border/60 text-xs text-muted-foreground lg:col-span-6 lg:grid lg:grid-cols-[minmax(220px,1fr)_140px_minmax(220px,1fr)_68px_minmax(190px,347px)_83px] lg:gap-0"
                >
                    <p data-testid="user-desktop-summary-email" class="min-w-0 truncate px-3 py-2.5"><span class="mr-1 text-muted-foreground/70">邮箱</span>{{ user.email || '未设置邮箱' }}</p>
                    <p data-testid="user-desktop-summary-vip" class="flex min-w-0 items-center justify-center px-3 py-2.5 text-center lg:col-start-2">
                        <span class="truncate">{{ user.vip_level > 0 ? (vipLabels[user.vip_level] || `VIP${user.vip_level}`) : '普通用户' }}</span>
                    </p>
                    <p data-testid="user-desktop-summary-last-login" class="min-w-0 truncate px-3 py-2.5 lg:col-start-3 lg:text-center"><span class="mr-1 text-muted-foreground/70">最近登录</span>{{ user.last_login_at ? formatDateTime(user.last_login_at) : '从未登录' }}</p>
                    <p data-testid="user-desktop-summary-id" class="min-w-0 truncate px-3 py-2.5 lg:col-start-5"><span class="mr-1 text-muted-foreground/70">用户 ID</span>{{ user.id }}</p>
                </div>
            </Transition>

            <div data-testid="user-avatar-cell" class="flex items-center gap-2 max-lg:col-start-1 max-lg:row-start-1 max-lg:justify-self-start max-lg:self-start lg:hidden">
                <IdenticonAvatar
                    :seed="user.id"
                    size="sm"
                    :label="`${user.username || user.id}头像`"
                />
            </div>

            <div data-testid="user-name-cell" class="min-w-0 max-lg:col-start-2 max-lg:row-start-1 lg:hidden">
                <div class="flex min-w-0 items-center gap-2">
                    <span class="truncate font-semibold text-foreground">{{ user.username }}</span>
                </div>
                <div class="flex items-center text-[11px] text-muted-foreground">
                    <Monitor class="mr-1 h-3 w-3 shrink-0" />
                    <span class="truncate">{{ user.device_id || '未绑定' }}</span>
                </div>
            </div>

            <div data-testid="user-email-cell" class="flex min-w-0 items-center text-muted-foreground max-lg:col-span-3 max-lg:col-start-1 max-lg:row-start-2 sm:hidden lg:hidden">
                <Mail class="mr-1.5 h-3.5 w-3.5 shrink-0" />
                <span class="truncate">{{ user.email || '未设置' }}</span>
            </div>

            <div data-testid="user-badge-cell" class="hidden lg:hidden">
                <Badge v-if="user.vip_level > 0" variant="outline" class="h-5 text-[10px] text-amber-600 border-amber-500/30">
                    {{ vipLabels[user.vip_level] || `VIP${user.vip_level}` }}
                </Badge>
                <span v-else class="text-xs text-muted-foreground">-</span>
            </div>

            <div data-testid="user-status-cell" class="hidden lg:hidden">
                <Badge :class="cn('h-5 text-[10px]', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)">
                    {{ userStatusConfig[user.status]?.label || user.status }}
                </Badge>
            </div>

            <div data-testid="user-time-cell" class="hidden items-center text-blue-600 lg:hidden">
                <Clock class="mr-1 h-3.5 w-3.5 shrink-0" />
                <span class="truncate">{{ user.is_permanent ? '永久' : formatTime(user.balance_time) }}</span>
            </div>

            <div data-testid="user-points-cell" class="hidden items-center text-green-600 lg:hidden">
                <Zap class="mr-1 h-3.5 w-3.5 shrink-0" />
                <span class="truncate">{{ user.is_unlimited_points ? '无上' : `${user.balance_points} 点` }}</span>
            </div>

            <div data-testid="user-last-login-cell" class="hidden truncate text-xs text-muted-foreground lg:hidden">
                {{ user.last_login_at ? formatDateTime(user.last_login_at) : '从未登录' }}
            </div>

            <div data-testid="user-actions-cell" class="flex justify-end max-lg:col-start-3 max-lg:row-start-1 max-lg:items-start max-lg:gap-1 lg:hidden" @click.stop>
                <div data-testid="user-mobile-actions" class="hidden items-center justify-end gap-1 max-lg:flex">
                    <div class="hidden min-w-0 flex-col items-end gap-0.5 sm:flex lg:hidden">
                        <Badge
                            data-testid="user-compact-status-badge"
                            :class="cn('inline-flex h-5 shrink-0 text-[10px]', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)"
                        >
                            {{ userStatusConfig[user.status]?.label || user.status }}
                        </Badge>
                        <div data-testid="user-compact-status-email" class="flex max-w-40 min-w-0 items-center gap-1 text-[11px] text-muted-foreground">
                            <Mail class="h-3 w-3 shrink-0" />
                            <span class="truncate">{{ user.email || '未设置' }}</span>
                        </div>
                    </div>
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

            <div data-testid="user-mobile-contact" class="hidden min-w-0 items-center gap-2 text-xs text-muted-foreground lg:hidden">
                <Mail class="mr-1.5 h-3.5 w-3.5 shrink-0" />
                <span class="truncate">{{ user.email || '未设置' }}</span>
            </div>

            <Transition name="list-row-mobile-summary">
                <div v-if="isMobileSummaryExpanded" data-testid="user-mobile-summary-panel" class="hidden rounded-lg bg-background/45 px-2.5 py-2 max-lg:col-span-3 max-lg:block">
                    <div data-testid="user-mobile-summary-vip" class="mb-1.5 flex min-w-0 items-center justify-between gap-2 text-xs text-muted-foreground">
                        <span class="shrink-0">会员</span>
                        <Badge v-if="user.vip_level > 0" data-testid="user-mobile-vip-badge" variant="outline" class="h-5 shrink-0 text-[10px] text-amber-600 border-amber-500/30">
                            {{ vipLabels[user.vip_level] || `VIP${user.vip_level}` }}
                        </Badge>
                        <Badge v-else data-testid="user-mobile-vip-badge" variant="outline" class="h-5 shrink-0 text-[10px] text-muted-foreground border-border/60">
                            普通用户
                        </Badge>
                    </div>
                    <div data-testid="user-mobile-balance-grid" class="hidden gap-2 max-lg:grid max-lg:grid-cols-2">
                        <div data-testid="user-mobile-balance-points" class="flex min-w-0 items-center justify-between gap-2 rounded-md bg-background/35 px-2 py-1.5">
                            <span class="shrink-0 text-[11px] text-muted-foreground">点数</span>
                            <span class="flex min-w-0 items-center text-green-600">
                                <Zap class="mr-1 h-3.5 w-3.5 shrink-0" />
                                <span class="truncate">{{ user.is_unlimited_points ? '无上' : `${user.balance_points} 点` }}</span>
                            </span>
                        </div>
                        <div data-testid="user-mobile-balance-time" class="flex min-w-0 items-center justify-between gap-2 rounded-md bg-background/35 px-2 py-1.5">
                            <span class="shrink-0 text-[11px] text-muted-foreground">时长</span>
                            <span class="flex min-w-0 items-center text-blue-600">
                                <Clock class="mr-1 h-3.5 w-3.5 shrink-0" />
                                <span class="truncate">{{ user.is_permanent ? '永久' : formatTime(user.balance_time) }}</span>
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
.list-row-actions-fade-enter-active,
.list-row-actions-fade-leave-active,
.list-row-mobile-summary-enter-active,
.list-row-mobile-summary-leave-active {
    transition: opacity 160ms ease, transform 160ms ease;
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
