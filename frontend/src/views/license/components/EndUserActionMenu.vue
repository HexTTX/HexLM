<script setup lang="ts">
// EndUserActionMenu: the dropdown of actions an identity offers, by its sign-in mode and hold.
import { Download, Eye, KeyRound, Lock, LockOpen, MoreHorizontal, Trash2, Usb } from 'lucide-vue-next';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import type { EndUserListItem } from '@/types/endUser';
import type { EndUserAction } from './EndUserActions.vue';

withDefaults(defineProps<{
    user: EndUserListItem;
    showDetail?: boolean;
    triggerClass?: string;
}>(), {
    showDetail: true,
    triggerClass: 'h-8 w-8 text-muted-foreground hover:text-foreground',
});

const emit = defineEmits<{
    detail: [user: EndUserListItem];
    action: [action: EndUserAction, user: EndUserListItem];
}>();
</script>

<template>
    <DropdownMenu>
        <TooltipDropdownMenuTriggerButton data-testid="end-user-action-trigger" label="更多操作" :class="triggerClass">
            <MoreHorizontal class="w-4 h-4" />
        </TooltipDropdownMenuTriggerButton>
        <DropdownMenuContent align="end" data-testid="end-user-action-menu">
            <DropdownMenuItem v-if="showDetail" data-testid="end-user-action-detail" @click="emit('detail', user)">
                <Eye class="w-4 h-4 mr-2" /> 查看详情
            </DropdownMenuItem>
            <DropdownMenuItem v-if="user.mode === 'account'" data-testid="end-user-action-reset-password" @click="emit('action', 'reset-password', user)">
                <KeyRound class="w-4 h-4 mr-2" /> 重置口令
            </DropdownMenuItem>
            <DropdownMenuItem v-if="user.mode === 'hardkey' && user.dog_id" data-testid="end-user-action-report-lost-dog" @click="emit('action', 'report-lost-dog', user)">
                <Usb class="w-4 h-4 mr-2" /> 挂失硬件狗
            </DropdownMenuItem>
            <DropdownMenuItem v-if="user.held" data-testid="end-user-action-release" @click="emit('action', 'release', user)">
                <LockOpen class="w-4 h-4 mr-2" /> 解冻
            </DropdownMenuItem>
            <DropdownMenuItem v-else data-testid="end-user-action-hold" @click="emit('action', 'hold', user)">
                <Lock class="w-4 h-4 mr-2" /> 冻结
            </DropdownMenuItem>
            <DropdownMenuItem data-testid="end-user-action-export" @click="emit('action', 'export', user)">
                <Download class="w-4 h-4 mr-2" /> 导出数据
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem data-testid="end-user-action-erase" class="text-destructive focus:text-destructive" @click="emit('action', 'erase', user)">
                <Trash2 class="w-4 h-4 mr-2" /> 注销
            </DropdownMenuItem>
        </DropdownMenuContent>
    </DropdownMenu>
</template>
