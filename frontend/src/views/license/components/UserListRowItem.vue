<script setup lang="ts">
import { Ban, CheckSquare, Clock, Eye, KeyRound, Mail, Monitor, MoreHorizontal, RefreshCw, Square, Zap } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import { cn } from '@/lib/utils';
import { formatDateTime, formatTime } from '@/utils/formatters';
import type { LicenseUser } from '@/types';
import { userStatusConfig, vipLabels } from '@/types';

const props = defineProps<{
    user: LicenseUser;
    isManageMode: boolean;
    isSelected: boolean;
}>();

const emit = defineEmits<{
    select: [userId: string];
    'view-detail': [user: LicenseUser];
    'reset-password': [user: LicenseUser];
    'reset-device': [user: LicenseUser];
    'toggle-ban': [user: LicenseUser];
}>();

const handleRowClick = () => {
    if (props.isManageMode) {
        emit('select', props.user.id);
    }
};
</script>

<template>
    <div
        data-testid="license-user-row"
        @click="handleRowClick"
        :class="cn(
            'px-3 py-2.5 hover:bg-muted/30 transition-colors',
            isManageMode && 'cursor-pointer',
            isManageMode && isSelected && 'bg-primary/5 border-l-4 border-l-primary'
        )"
    >
        <div class="grid grid-cols-[auto_minmax(120px,1.35fr)_minmax(120px,1.4fr)_86px_86px_104px_90px_minmax(116px,0.9fr)_44px] items-center gap-3 text-sm max-xl:grid-cols-[auto_minmax(140px,1fr)_minmax(160px,1fr)_auto] max-xl:gap-y-2">
            <div data-testid="user-avatar-cell" class="flex items-center gap-2">
                <div v-if="isManageMode" class="flex h-8 w-6 items-center justify-center">
                    <component
                        :is="isSelected ? CheckSquare : Square"
                        :class="cn('w-5 h-5 transition-colors', isSelected ? 'text-primary' : 'text-muted-foreground')"
                    />
                </div>
                <IdenticonAvatar
                    :seed="user.id"
                    size="sm"
                    :label="`${user.username || user.id}头像`"
                />
            </div>

            <div data-testid="user-name-cell" class="min-w-0">
                <div class="truncate font-semibold text-foreground">{{ user.username }}</div>
                <div class="flex items-center text-[11px] text-muted-foreground">
                    <Monitor class="mr-1 h-3 w-3 shrink-0" />
                    <span class="truncate">{{ user.device_id || '未绑定' }}</span>
                </div>
            </div>

            <div data-testid="user-email-cell" class="flex min-w-0 items-center text-muted-foreground max-xl:col-span-2">
                <Mail class="mr-1.5 h-3.5 w-3.5 shrink-0" />
                <span class="truncate">{{ user.email || '未设置' }}</span>
            </div>

            <div data-testid="user-badge-cell">
                <Badge v-if="user.vip_level > 0" variant="outline" class="h-5 text-[10px] text-amber-600 border-amber-500/30">
                    {{ vipLabels[user.vip_level] || `VIP${user.vip_level}` }}
                </Badge>
                <span v-else class="text-xs text-muted-foreground">-</span>
            </div>

            <div data-testid="user-status-cell">
                <Badge :class="cn('h-5 text-[10px]', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)">
                    {{ userStatusConfig[user.status]?.label || user.status }}
                </Badge>
            </div>

            <div data-testid="user-time-cell" class="flex items-center text-blue-600">
                <Clock class="mr-1 h-3.5 w-3.5 shrink-0" />
                <span class="truncate">{{ formatTime(user.balance_time) }}</span>
            </div>

            <div data-testid="user-points-cell" class="flex items-center text-green-600">
                <Zap class="mr-1 h-3.5 w-3.5 shrink-0" />
                <span class="truncate">{{ user.balance_points }} 点</span>
            </div>

            <div data-testid="user-last-login-cell" class="truncate text-xs text-muted-foreground">
                {{ user.last_login_at ? formatDateTime(user.last_login_at) : '从未登录' }}
            </div>

            <div data-testid="user-actions-cell" class="flex justify-end">
                <DropdownMenu v-if="!isManageMode">
                    <DropdownMenuTrigger as-child>
                        <Button variant="ghost" size="icon" tooltip="更多操作" class="h-8 w-8">
                            <MoreHorizontal class="w-4 h-4" />
                        </Button>
                    </DropdownMenuTrigger>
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
        </div>
    </div>
</template>
