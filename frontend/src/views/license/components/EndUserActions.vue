<script setup lang="ts">
// EndUserActions: the confirm dialogs and requests behind every action on an identity.
import { computed, ref, type Component } from 'vue';
import { useClipboard } from '@vueuse/core';
import { Check, Copy, Download, KeyRound, Loader2, Lock, LockOpen, RefreshCw, Trash2, Usb } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { endUserDisplayName, type EndUserListItem } from '@/types/endUser';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { accountPasswordMaxLength, accountPasswordPolicyHint, accountPasswordPolicyHintShort, generateAccountPassword, validateAccountPassword } from '@/utils/passwordPolicy';
import PushSendDialog from '@/views/cloud/components/PushSendDialog.vue';
import EndUserDogSwapDialog from './EndUserDogSwapDialog.vue';

export type EndUserAction = 'reset-password' | 'hold' | 'release' | 'report-lost-dog' | 'swap-dog' | 'send-message' | 'export' | 'erase';

type ConfirmAction = Exclude<EndUserAction, 'reset-password' | 'swap-dog' | 'send-message'>;

interface ConfirmConfig {
    title: string;
    notice: string;
    // A phone wording for notices that would otherwise wrap onto a second line.
    noticeShort?: string;
    confirmText: string;
    variant: 'destructive' | 'default';
    icon: Component;
    success: string;
}

const confirmConfigs: Record<ConfirmAction, ConfirmConfig> = {
    hold: {
        title: '冻结用户',
        notice: '冻结后这个用户的所有请求都会被拒绝，在线会话立即下线，直到解冻。',
        noticeShort: '冻结后立即下线，解冻前无法使用。',
        confirmText: '冻结',
        variant: 'destructive',
        icon: Lock,
        success: '已冻结',
    },
    release: {
        title: '解冻用户',
        notice: '解冻后这个用户可以重新登录使用。',
        confirmText: '解冻',
        variant: 'default',
        icon: LockOpen,
        success: '已解冻',
    },
    'report-lost-dog': {
        title: '挂失硬件狗',
        notice: '挂失后这只硬件狗再也登录不了，在线会话立即下线；补发的狗到了用"换绑新狗"录入。',
        noticeShort: '旧狗作废，补发后换绑新狗',
        confirmText: '挂失',
        variant: 'destructive',
        icon: Usb,
        success: '已挂失',
    },
    erase: {
        title: '注销用户',
        notice: '注销会删除这个用户的凭据、权益、会话与登录日志，无法恢复；订单与兑换记录保留，但不再关联到这个人。',
        noticeShort: '删除凭据、权益与会话，无法恢复；订单与兑换记录保留。',
        confirmText: '注销',
        variant: 'destructive',
        icon: Trash2,
        success: '已注销',
    },
    export: {
        title: '导出数据',
        notice: '导出的文件含明文邮箱与手机，请妥善保管。',
        confirmText: '导出',
        variant: 'default',
        icon: Download,
        success: '已导出用户数据',
    },
};

const props = withDefaults(defineProps<{
    // Base path of the identity API: the owner's by default, the agent portal's there.
    apiBase?: string;
}>(), {
    apiBase: '/license/users',
});

const emit = defineEmits<{
    changed: [id: string];
    erased: [id: string];
}>();

const toast = useToast();
const { copy } = useClipboard();

const pending = ref<{ action: ConfirmAction; user: EndUserListItem } | null>(null);
const resetTarget = ref<EndUserListItem | null>(null);
const swapTarget = ref<EndUserListItem | null>(null);
const messageTarget = ref<EndUserListItem | null>(null);
const resetResult = ref<{ name: string; password: string } | null>(null);
const newPassword = ref('');
const eraseConfirm = ref('');
// Set when the server refuses to erase because an enforcement is still running; shown in the dialog.
const eraseRefused = ref(false);
const processing = ref(false);

const confirmConfig = computed(() => pending.value ? confirmConfigs[pending.value.action] : null);
const pendingName = computed(() => pending.value ? endUserDisplayName(pending.value.user) : '');
const eraseBlocked = computed(() => pending.value?.action === 'erase' && eraseConfirm.value.trim() !== pending.value.user.id);

const userPath = (user: EndUserListItem) => `${props.apiBase}/${encodeURIComponent(user.id)}`;

async function run(action: EndUserAction, user: EndUserListItem) {
    if (processing.value) return;
    if (action === 'reset-password') {
        newPassword.value = generateAccountPassword();
        resetTarget.value = user;
        return;
    }
    if (action === 'swap-dog') {
        swapTarget.value = user;
        return;
    }
    if (action === 'send-message') {
        messageTarget.value = user;
        return;
    }
    eraseConfirm.value = '';
    eraseRefused.value = false;
    pending.value = { action, user };
}

// Drops an open confirm or reset form when the view it came from goes away, such as the detail
// dialog closing on browser back. A request in flight finishes on its own, and a new password on
// screen stays until it is saved.
function dismiss() {
    if (processing.value) return;
    pending.value = null;
    resetTarget.value = null;
    swapTarget.value = null;
    messageTarget.value = null;
    newPassword.value = '';
}

defineExpose({ run, dismiss });

function closeConfirm(open: boolean) {
    if (!open && !processing.value) pending.value = null;
}

async function confirmPending() {
    const current = pending.value;
    if (!current || processing.value || eraseBlocked.value) return;
    processing.value = true;
    eraseRefused.value = false;
    try {
        const path = userPath(current.user);
        if (current.action === 'export') {
            await downloadExport(current.user);
        } else if (current.action === 'erase') {
            await api.delete(path, { data: { confirm: current.user.id } });
        } else {
            await api.post(`${path}/${current.action}`);
        }
        toast.success(confirmConfigs[current.action].success);
        pending.value = null;
        if (current.action === 'erase') {
            emit('erased', current.user.id);
        } else if (current.action !== 'export') {
            emit('changed', current.user.id);
        }
    } catch (err: unknown) {
        if (current.action === 'erase' && getErrorStatus(err) === 409) {
            eraseRefused.value = true;
        } else {
            toast.error(getErrorMessage(err, current.action === 'export' ? '导出失败' : '操作失败，请稍后再试'));
        }
    } finally {
        processing.value = false;
    }
}

function closeReset(open: boolean) {
    if (open || processing.value) return;
    resetTarget.value = null;
    newPassword.value = '';
}

async function submitReset() {
    const target = resetTarget.value;
    if (!target || processing.value) return;
    const password = newPassword.value.trim();
    const policyError = validateAccountPassword(password);
    if (policyError) {
        toast.warning(policyError);
        return;
    }
    processing.value = true;
    try {
        await api.post(`${userPath(target)}/reset-password`, { new_password: password });
        resetResult.value = { name: endUserDisplayName(target), password };
        resetTarget.value = null;
        newPassword.value = '';
        emit('changed', target.id);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '重置口令失败'));
    } finally {
        processing.value = false;
    }
}

function copyResetPassword() {
    copy(resetResult.value?.password || '');
    toast.success('已复制新口令');
}

async function downloadExport(user: EndUserListItem) {
    const response = await api.get(`${userPath(user)}/export`);
    const blob = new Blob([JSON.stringify(response.data, null, 2)], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `hexlm-user-${user.id}.json`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
}
</script>

<template>
    <ActionConfirmDialog
        v-if="pending && confirmConfig"
        :open="true"
        :title="confirmConfig.title"
        :description="pendingName"
        :notice="confirmConfig.notice"
        :notice-short="confirmConfig.noticeShort"
        :confirm-text="confirmConfig.confirmText"
        :confirm-variant="confirmConfig.variant"
        :icon="confirmConfig.icon"
        :icon-class="confirmConfig.variant === 'destructive' ? 'text-destructive' : 'text-primary'"
        :is-processing="processing"
        :confirm-disabled="eraseBlocked"
        data-test-id="end-user-action"
        @update:open="closeConfirm"
        @confirm="confirmPending"
    >
        <template v-if="pending.action === 'erase'" #body>
            <div class="space-y-1.5">
                <Label for="end-user-erase-confirm" class="block text-xs font-bold opacity-70">输入身份 ID 确认注销</Label>
                <p class="select-all break-all font-mono text-xs text-muted-foreground">{{ pending.user.id }}</p>
                <Input
                    id="end-user-erase-confirm"
                    v-model="eraseConfirm"
                    data-testid="end-user-erase-confirm"
                    autocomplete="off"
                    :class="['h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]"
                />
                <p v-if="eraseRefused" data-testid="end-user-erase-refused" class="rounded-md bg-destructive/10 px-3 py-2 text-xs text-destructive">
                    <span class="sm:hidden">有未到期的处置，暂不能注销。</span>
                    <span class="hidden sm:inline">这个用户还有未到期的处置，先解除或等到期后再注销。</span>
                </p>
            </div>
        </template>
    </ActionConfirmDialog>

    <Dialog v-if="resetTarget" :open="true" @update:open="closeReset">
        <DialogContent data-testid="end-user-reset-dialog" :show-close="false" class="max-w-[520px] sm:gap-2 sm:p-6">
            <DialogHeaderRow test-id="end-user-reset" :icon="KeyRound" title="重置口令" description="为该用户设置新的登录口令">
                <span data-testid="end-user-reset-name" class="ml-2 text-sm font-normal text-muted-foreground">{{ endUserDisplayName(resetTarget) }}</span>
            </DialogHeaderRow>
            <div data-testid="end-user-reset-body" class="space-y-1.5 sm:border-y sm:border-border/60 sm:py-2">
                <div class="flex items-center justify-between gap-2">
                    <Label for="end-user-reset-password" class="block shrink-0 whitespace-nowrap text-xs font-bold opacity-70">新口令</Label>
                    <span class="text-[10px] text-muted-foreground">
                        <span data-testid="password-hint-short" class="sm:hidden">{{ accountPasswordPolicyHintShort }}</span>
                        <span class="hidden sm:inline">{{ accountPasswordPolicyHint }}</span>
                    </span>
                </div>
                <div class="flex gap-2">
                    <Input
                        id="end-user-reset-password"
                        v-model="newPassword"
                        data-testid="end-user-reset-password"
                        :maxlength="accountPasswordMaxLength"
                        :class="['h-9 w-full min-w-0 flex-1 rounded-md font-mono sm:h-8', dialogInputClass]"
                    />
                    <Button variant="outline" size="sm" class="h-9 px-3 sm:h-8" aria-label="重新生成口令" @click="newPassword = generateAccountPassword()">
                        <RefreshCw class="w-3.5 h-3.5" />
                    </Button>
                </div>
                <p class="text-[10px] text-muted-foreground">新口令只挡新登录，已经登录的会话到期前照常可用。</p>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="processing" @click="closeReset(false)">取消</Button>
                <Button data-testid="end-user-reset-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="processing" @click="submitReset">
                    <Loader2 v-if="processing" class="w-4 h-4 mr-2 animate-spin" />
                    确认重置
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <EndUserDogSwapDialog
        v-if="swapTarget"
        :user="swapTarget"
        :api-base="apiBase"
        @close="swapTarget = null"
        @swapped="emit('changed', $event)"
    />

    <PushSendDialog
        :open="Boolean(messageTarget)"
        :app-id="messageTarget?.app_id ?? null"
        :user="messageTarget"
        @update:open="open => { if (!open) messageTarget = null; }"
    />

    <Dialog v-if="resetResult" :open="true" @update:open="open => { if (!open) resetResult = null; }">
        <DialogContent data-testid="end-user-reset-result" :dismissible="false" class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center text-success">
                    <Check class="w-5 h-5 mr-2" />
                    口令已重置
                </DialogTitle>
                <DialogDescription>{{ resetResult.name }}</DialogDescription>
            </DialogHeader>
            <div class="space-y-2 rounded-lg border border-warning/40 bg-warning/10 p-4">
                <div class="flex items-center text-xs font-bold text-warning">
                    <KeyRound class="w-3.5 h-3.5 mr-1.5" />
                    新口令（仅显示一次）
                </div>
                <div class="flex items-center gap-2">
                    <code class="flex-1 select-all font-mono text-lg font-bold text-foreground">{{ resetResult.password }}</code>
                    <Button variant="outline" size="sm" class="h-8" @click="copyResetPassword">
                        <Copy class="w-3.5 h-3.5 mr-1" /> 复制
                    </Button>
                </div>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
                <Button @click="resetResult = null">我已保存，关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
