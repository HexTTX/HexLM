<script setup lang="ts">
// EndUserActionMenu: the dropdown of actions an identity offers, by its sign-in mode, its hold and
// what the portal allows; it is left out when nothing would be in it.
import { computed } from 'vue';
import { Download, Eye, KeyRound, KeySquare, Lock, LockOpen, MessageSquarePlus, MoreHorizontal, Replace, Trash2, Unlink, Usb } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { useToast } from '@/composables/useToast';
import { ACCOUNT_LOGIN_CLOSED, type EndUserListItem } from '@/types/endUser';
import type { EndUserAction } from './EndUserActions.vue';
import { OWNER_END_USER_PORTAL, type EndUserPortal } from './endUserPortal';

const props = withDefaults(defineProps<{
    user: EndUserListItem;
    showDetail?: boolean;
    triggerClass?: string;
    portal?: EndUserPortal;
}>(), {
    showDetail: true,
    triggerClass: 'h-8 w-8 text-muted-foreground hover:text-foreground',
    portal: () => OWNER_END_USER_PORTAL,
});

const emit = defineEmits<{
    detail: [user: EndUserListItem];
    action: [action: EndUserAction, user: EndUserListItem];
}>();

const toast = useToast();


const canResetPassword = computed(() => props.portal.resetPassword && props.user.mode === 'account');
// Only a pure third-party identity lacks a credential of its own; the item stays visible but
// greyed out on a line that takes no account sign-ins, so the owner learns why it cannot be used.
const canSetAccount = computed(() => props.portal.setAccount && props.user.mode === 'oauthid');
const canUnbindOAuth = computed(() => props.portal.unbindOAuth && (props.user.oauth_bindings?.length ?? 0) > 0);
const canReportLostDog = computed(() => props.portal.reportLostDog && props.user.mode === 'hardkey' && Boolean(props.user.dog_serial));
// A lost dog is swapped as well as one still in hand, so this does not wait for a serial.
const canSwapDog = computed(() => props.portal.swapDog && props.user.mode === 'hardkey');
const hasItems = computed(() => props.showDetail || canResetPassword.value || canSetAccount.value || canUnbindOAuth.value
    || canReportLostDog.value || canSwapDog.value || props.portal.sendMessage || props.portal.hold || props.portal.exportData || props.portal.erase);

// A closed line keeps the menu open and says why, since a phone has no hover to show the tooltip.
function selectSetAccount(event: Event) {
    if (!props.user.account_login_open) {
        event.preventDefault();
        toast.info(ACCOUNT_LOGIN_CLOSED);
        return;
    }
    emit('action', 'set-account', props.user);
}
</script>

<template>
    <DropdownMenu v-if="hasItems">
        <TooltipDropdownMenuTriggerButton data-testid="end-user-action-trigger" label="更多操作" :class="triggerClass">
            <MoreHorizontal class="w-4 h-4" />
        </TooltipDropdownMenuTriggerButton>
        <DropdownMenuContent align="end" data-testid="end-user-action-menu">
            <DropdownMenuItem v-if="showDetail" data-testid="end-user-action-detail" @click="emit('detail', user)">
                <Eye class="w-4 h-4 mr-2" /> 查看详情
            </DropdownMenuItem>
            <DropdownMenuItem v-if="canResetPassword" data-testid="end-user-action-reset-password" @click="emit('action', 'reset-password', user)">
                <KeyRound class="w-4 h-4 mr-2" /> 重置口令
            </DropdownMenuItem>
            <HoverTooltip v-if="canSetAccount" :content="ACCOUNT_LOGIN_CLOSED" :disabled="user.account_login_open" side="left">
                <DropdownMenuItem
                    data-testid="end-user-action-set-account"
                    :aria-disabled="!user.account_login_open"
                    :class="!user.account_login_open && 'opacity-50'"
                    @select="selectSetAccount"
                >
                    <KeySquare class="w-4 h-4 mr-2" /> 设置账密
                </DropdownMenuItem>
            </HoverTooltip>
            <DropdownMenuItem v-if="canUnbindOAuth" data-testid="end-user-action-unbind-oauth" @click="emit('action', 'unbind-oauth', user)">
                <Unlink class="w-4 h-4 mr-2" /> 解绑第三方
            </DropdownMenuItem>
            <DropdownMenuItem v-if="canReportLostDog" data-testid="end-user-action-report-lost-dog" @click="emit('action', 'report-lost-dog', user)">
                <Usb class="w-4 h-4 mr-2" /> 挂失硬件狗
            </DropdownMenuItem>
            <DropdownMenuItem v-if="canSwapDog" data-testid="end-user-action-swap-dog" @click="emit('action', 'swap-dog', user)">
                <Replace class="w-4 h-4 mr-2" /> 换绑新狗
            </DropdownMenuItem>
            <DropdownMenuItem v-if="portal.sendMessage" data-testid="end-user-action-send-message" @click="emit('action', 'send-message', user)">
                <MessageSquarePlus class="w-4 h-4 mr-2" /> 发消息
            </DropdownMenuItem>
            <template v-if="portal.hold">
                <DropdownMenuItem v-if="user.held" data-testid="end-user-action-release" @click="emit('action', 'release', user)">
                    <LockOpen class="w-4 h-4 mr-2" /> 解冻
                </DropdownMenuItem>
                <DropdownMenuItem v-else data-testid="end-user-action-hold" @click="emit('action', 'hold', user)">
                    <Lock class="w-4 h-4 mr-2" /> 冻结
                </DropdownMenuItem>
            </template>
            <DropdownMenuItem v-if="portal.exportData" data-testid="end-user-action-export" @click="emit('action', 'export', user)">
                <Download class="w-4 h-4 mr-2" /> 导出数据
            </DropdownMenuItem>
            <template v-if="portal.erase">
                <DropdownMenuSeparator />
                <DropdownMenuItem data-testid="end-user-action-erase" class="text-destructive focus:text-destructive" @click="emit('action', 'erase', user)">
                    <Trash2 class="w-4 h-4 mr-2" /> 注销
                </DropdownMenuItem>
            </template>
        </DropdownMenuContent>
    </DropdownMenu>
</template>
