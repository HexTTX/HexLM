<script setup lang="ts">
import { Ban, CheckSquare, Clock, Eye, KeyRound, Mail, Monitor, MoreHorizontal, RefreshCw, Square, Zap } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import UserIdentity from '@/components/UserIdentity.vue';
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
        @click="handleRowClick"
        :class="cn(
            'p-4 hover:bg-muted/30 hover:scale-[1.002] transition-all duration-200',
            isManageMode && 'cursor-pointer',
            isManageMode && isSelected && 'bg-primary/5 border-l-4 border-l-primary'
        )"
    >
        <div class="flex flex-wrap items-center justify-between gap-3">
            <div class="flex min-w-0 items-center space-x-4">
                <div v-if="isManageMode" class="flex items-center justify-center w-6">
                    <component
                        :is="isSelected ? CheckSquare : Square"
                        :class="cn('w-5 h-5 transition-colors', isSelected ? 'text-primary' : 'text-muted-foreground')"
                    />
                </div>
                <div class="min-w-0">
                    <div class="flex items-center space-x-2">
                        <UserIdentity
                            :seed="user.id"
                            :name="user.username"
                            :id-text="user.id"
                            size="md"
                            class="mr-1"
                            name-class="font-bold"
                        />
                        <Badge :class="cn('text-[10px] h-5', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)">
                            {{ userStatusConfig[user.status]?.label || user.status }}
                        </Badge>
                        <Badge v-if="user.vip_level > 0" variant="outline" class="text-[10px] h-5 text-amber-600 border-amber-500/30">
                            {{ vipLabels[user.vip_level] || `VIP${user.vip_level}` }}
                        </Badge>
                    </div>
                    <div class="flex items-center space-x-4 mt-1 text-[11px] text-muted-foreground">
                        <span class="flex min-w-0 items-center"><Mail class="w-3 h-3 mr-1 shrink-0" /> <span class="truncate">{{ user.email || '未设置' }}</span></span>
                        <span class="flex min-w-0 items-center"><Monitor class="w-3 h-3 mr-1 shrink-0" /> <span class="truncate">{{ user.device_id || '未绑定' }}</span></span>
                    </div>
                </div>
            </div>
            <div class="ml-auto flex shrink-0 items-center gap-3 sm:gap-6">
                <div class="text-right">
                    <div class="flex flex-wrap items-center justify-end gap-x-3 gap-y-1 text-sm">
                        <span class="flex items-center text-blue-600">
                            <Clock class="w-3.5 h-3.5 mr-1" /> {{ formatTime(user.balance_time) }}
                        </span>
                        <span class="flex items-center text-green-600">
                            <Zap class="w-3.5 h-3.5 mr-1" /> {{ user.balance_points }} 点
                        </span>
                    </div>
                    <p class="text-[10px] text-muted-foreground mt-0.5">
                        最后登录: {{ user.last_login_at ? formatDateTime(user.last_login_at) : '从未登录' }}
                    </p>
                </div>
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
