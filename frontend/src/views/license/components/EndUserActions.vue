<script setup lang="ts">
// EndUserActions: the confirm dialogs and requests behind every action on an identity.
import { computed, ref, type Component } from 'vue';
import { useClipboard } from '@vueuse/core';
import { Check, Copy, KeyRound, Loader2, Lock, LockOpen, RefreshCw, Trash2, Usb } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { endUserDisplayName, type EndUserListItem } from '@/types/endUser';
import { getErrorMessage } from '@/utils/errors';
import { accountPasswordMaxLength, accountPasswordPolicyHint, generateAccountPassword, validateAccountPassword } from '@/utils/passwordPolicy';

export type EndUserAction = 'reset-password' | 'hold' | 'release' | 'report-lost-dog' | 'export' | 'erase';

type ConfirmAction = Exclude<EndUserAction, 'reset-password' | 'export'>;

interface ConfirmConfig {
    title: string;
    notice: string;
    confirmText: string;
    variant: 'destructive' | 'default';
    icon: Component;
    success: string;
}

const confirmConfigs: Record<ConfirmAction, ConfirmConfig> = {
    hold: {
        title: '冻结用户',
        notice: '冻结后这个用户的所有请求都会被拒绝，在线会话立即下线，直到解冻。',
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
        notice: '挂失后这只硬件狗再也登录不了，在线会话立即下线；补发的狗到货后自动换绑。',
        confirmText: '挂失',
        variant: 'destructive',
        icon: Usb,
        success: '已挂失',
    },
    erase: {
        title: '注销用户',
        notice: '注销会删除这个用户的凭据、权益、会话与登录日志，无法恢复；订单与兑换记录保留，但不再关联到这个人。',
        confirmText: '注销',
        variant: 'destructive',
        icon: Trash2,
        success: '已注销',
    },
};

const emit = defineEmits<{
    changed: [id: string];
    erased: [id: string];
}>();

const toast = useToast();
const { copy } = useClipboard();

const pending = ref<{ action: ConfirmAction; user: EndUserListItem } | null>(null);
const resetTarget = ref<EndUserListItem | null>(null);
const resetResult = ref<{ name: string; password: string } | null>(null);
const newPassword = ref('');
const eraseConfirm = ref('');
const processing = ref(false);

const confirmConfig = computed(() => pending.value ? confirmConfigs[pending.value.action] : null);
const pendingName = computed(() => pending.value ? endUserDisplayName(pending.value.user) : '');
const eraseBlocked = computed(() => pending.value?.action === 'erase' && eraseConfirm.value.trim() !== pending.value.user.id);

const userPath = (user: EndUserListItem) => `/license/users/${encodeURIComponent(user.id)}`;

async function run(action: EndUserAction, user: EndUserListItem) {
    if (processing.value) return;
    if (action === 'export') {
        await exportUser(user);
        return;
    }
    if (action === 'reset-password') {
        newPassword.value = generateAccountPassword();
        resetTarget.value = user;
        return;
    }
    eraseConfirm.value = '';
    pending.value = { action, user };
}

defineExpose({ run });

function closeConfirm(open: boolean) {
    if (!open && !processing.value) pending.value = null;
}

async function confirmPending() {
    const current = pending.value;
    if (!current || processing.value || eraseBlocked.value) return;
    processing.value = true;
    try {
        const path = userPath(current.user);
        if (current.action === 'erase') {
            await api.delete(path, { data: { confirm: current.user.id } });
        } else {
            await api.post(`${path}/${current.action}`);
        }
        toast.success(confirmConfigs[current.action].success);
        pending.value = null;
        if (current.action === 'erase') {
            emit('erased', current.user.id);
        } else {
            emit('changed', current.user.id);
        }
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '操作失败，请稍后再试'));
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

async function exportUser(user: EndUserListItem) {
    processing.value = true;
    try {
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
        toast.success('已导出用户数据');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '导出失败'));
    } finally {
        processing.value = false;
    }
}
</script>

<template>
    <ActionConfirmDialog
        v-if="pending && confirmConfig"
        :open="true"
        :title="confirmConfig.title"
        :description="pendingName"
        :notice="confirmConfig.notice"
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
            </div>
        </template>
    </ActionConfirmDialog>

    <Dialog v-if="resetTarget" :open="true" @update:open="closeReset">
        <DialogContent data-testid="end-user-reset-dialog" class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <KeyRound class="w-5 h-5 mr-2 text-primary" />
                    重置口令
                </DialogTitle>
                <DialogDescription>{{ endUserDisplayName(resetTarget) }}</DialogDescription>
            </DialogHeader>
            <div class="space-y-1.5">
                <div class="flex items-center justify-between gap-2">
                    <Label for="end-user-reset-password" class="block text-xs font-bold opacity-70">新口令</Label>
                    <span class="text-[10px] text-muted-foreground">{{ accountPasswordPolicyHint }}</span>
                </div>
                <div class="flex gap-2">
                    <Input
                        id="end-user-reset-password"
                        v-model="newPassword"
                        data-testid="end-user-reset-password"
                        :maxlength="accountPasswordMaxLength"
                        :class="['h-9 w-full min-w-0 flex-1 rounded-md font-mono', dialogInputClass]"
                    />
                    <Button variant="outline" size="sm" class="h-9 px-3" aria-label="重新生成口令" @click="newPassword = generateAccountPassword()">
                        <RefreshCw class="w-3.5 h-3.5" />
                    </Button>
                </div>
                <p class="text-[10px] text-muted-foreground">新口令只挡新登录，已经登录的会话到期前照常可用。</p>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
                <Button variant="outline" :disabled="processing" @click="closeReset(false)">取消</Button>
                <Button data-testid="end-user-reset-submit" :disabled="processing" @click="submitReset">
                    <Loader2 v-if="processing" class="w-4 h-4 mr-2 animate-spin" />
                    确认重置
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <Dialog v-if="resetResult" :open="true" @update:open="open => { if (!open) resetResult = null; }">
        <DialogContent data-testid="end-user-reset-result" class="max-w-[520px] sm:p-6">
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
