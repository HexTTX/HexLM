<script setup lang="ts">
// FuncAccountCard: the line's Aliyun account. Unset it is a form; set it shows the masked key and
// the role, with test, rotate and edit. Editing reuses the form, where a blank secret keeps the saved one.
import { computed, reactive, ref, watch } from 'vue';
import { useClipboard } from '@vueuse/core';
import { AlertTriangle, Cloud, Copy, KeyRound, Loader2, Pencil, Send } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { funcKeyIdValid, funcRoleArnValid, funcSecretValid, type FuncAccount } from '@/types/cloudFunction';
import { formatDateTime } from '@/utils/formatters';

export interface FuncAccountPayload {
    key_id: string;
    key_secret: string;
    role_arn: string;
}

const props = defineProps<{
    account: FuncAccount | null;
    saving: boolean;
    testing: boolean;
    // What Aliyun answered the last failed test with; it stays in the card until the next test.
    failure: { code: string; message: string } | null;
}>();

const emit = defineEmits<{
    save: [payload: FuncAccountPayload];
    test: [];
    rotate: [];
}>();

const toast = useToast();
const { copy } = useClipboard();
const editing = ref(false);
const form = reactive({ keyId: '', secret: '', roleArn: '' });
const showForm = computed(() => !props.account || editing.value);
const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md font-mono sm:h-8', dialogInputClass];

async function copyRoleArn() {
    if (!props.account?.role_arn) return;
    await copy(props.account.role_arn);
    toast.success('已复制角色 ARN');
}

const updated = computed(() => {
    if (!props.account) return '';
    const text = formatDateTime(props.account.updated_at, 'datetime');
    return text.startsWith(`${new Date().getFullYear()}-`) ? text.slice(5) : text;
});

// A save that went through closes the form; the account it returns is the new one.
watch(() => props.account, () => {
    editing.value = false;
    form.secret = '';
});

function startEdit() {
    // The key ID comes back masked, so editing types it again; the role is prefilled.
    Object.assign(form, { keyId: '', secret: '', roleArn: props.account?.role_arn ?? '' });
    editing.value = true;
}

function submit() {
    const keyId = form.keyId.trim();
    const secret = form.secret.trim();
    const roleArn = form.roleArn.trim();
    if (!funcKeyIdValid(keyId)) {
        toast.warning('AccessKey ID 只收字母与数字，8 到 128 位');
        return;
    }
    // Editing with a blank secret keeps the saved one.
    if ((secret || !props.account) && !funcSecretValid(secret)) {
        toast.warning(props.account ? 'AccessKey Secret 不能有空格' : '请填写 AccessKey Secret');
        return;
    }
    if (!funcRoleArnValid(roleArn)) {
        toast.warning('角色 ARN 形如 acs:ram::账号 ID:role/名字');
        return;
    }
    emit('save', { key_id: keyId, key_secret: secret, role_arn: roleArn });
}
</script>

<template>
    <Card data-testid="func-account-card" class="app-content-panel overflow-hidden shadow-none border-muted">
        <div class="flex min-h-11 items-center justify-between gap-2 border-b border-border/60 px-4 py-2">
            <div class="flex min-w-0 items-center gap-2">
                <Cloud class="h-4 w-4 shrink-0 text-primary" />
                <h2 data-testid="func-account-title" class="truncate text-sm font-semibold">阿里云账号</h2>
                <Badge
                    variant="outline"
                    :class="[
                        'h-5 shrink-0 whitespace-nowrap text-[10px] shadow-none',
                        account ? 'border-transparent bg-success/15 text-success' : 'border-border/70 text-muted-foreground',
                    ]"
                >
                    {{ account ? '已配置' : '未配置' }}
                </Badge>
            </div>
            <div v-if="!showForm" data-testid="func-account-actions" class="flex shrink-0 items-center gap-1">
                <TooltipButton data-testid="func-account-test" label="试发一次" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" :disabled="testing" @click="emit('test')">
                    <Loader2 v-if="testing" class="h-3.5 w-3.5 animate-spin" />
                    <Send v-else class="h-3.5 w-3.5" />
                </TooltipButton>
                <TooltipButton data-testid="func-account-rotate" label="换密钥" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('rotate')">
                    <KeyRound class="h-3.5 w-3.5" />
                </TooltipButton>
                <TooltipButton data-testid="func-account-edit" label="修改账号" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="startEdit">
                    <Pencil class="h-3.5 w-3.5" />
                </TooltipButton>
            </div>
        </div>
        <CardContent class="space-y-3 p-4">

            <form v-if="showForm" data-testid="func-account-form" class="space-y-3" @submit.prevent="submit">
                <div class="grid gap-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1.4fr)]">
                    <div class="space-y-1.5">
                        <Label for="func-account-key-id" class="block text-xs font-medium text-muted-foreground">AccessKey ID</Label>
                        <Input id="func-account-key-id" v-model="form.keyId" data-testid="func-account-key-id" maxlength="128" autocomplete="off" spellcheck="false" :placeholder="account?.key_id_masked ?? ''" :class="inputClass" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="func-account-secret" class="block text-xs font-medium text-muted-foreground">AccessKey Secret</Label>
                        <Input
                            id="func-account-secret"
                            v-model="form.secret"
                            data-testid="func-account-secret"
                            type="password"
                            maxlength="128"
                            autocomplete="new-password"
                            :placeholder="account ? '留空不改' : ''"
                            :class="inputClass"
                        />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="func-account-role" class="block text-xs font-medium text-muted-foreground">角色 ARN</Label>
                        <Input id="func-account-role" v-model="form.roleArn" data-testid="func-account-role" maxlength="128" autocomplete="off" spellcheck="false" placeholder="acs:ram::账号 ID:role/名字" :class="inputClass" />
                    </div>
                </div>
                <div class="flex items-center justify-between gap-3">
                    <p data-testid="func-account-hint" class="min-w-0 text-[11px] text-muted-foreground">
                        <span class="hidden sm:inline">服务端用它扮演这个角色，换出只能调单个函数、15 分钟到期的临时凭证；角色只给调函数的权限</span>
                        <span class="sm:hidden">换出只能调单个函数的临时凭证</span>
                    </p>
                    <div class="flex shrink-0 items-center gap-2">
                        <Button v-if="account" data-testid="func-account-cancel" type="button" variant="outline" class="h-9 sm:h-8 sm:px-3" :disabled="saving" @click="editing = false">取消</Button>
                        <Button data-testid="func-account-save" type="submit" class="h-9 sm:h-8 sm:px-3" :disabled="saving">
                            <Loader2 v-if="saving" class="w-4 h-4 mr-2 animate-spin" />
                            保存
                        </Button>
                    </div>
                </div>
            </form>

            <template v-else-if="account">
                <dl data-testid="func-account-facts" class="grid grid-cols-2 gap-x-4 gap-y-2.5 text-sm lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,2fr)_minmax(0,0.8fr)]">
                    <div class="min-w-0">
                        <dt class="text-[11px] text-muted-foreground">AccessKey ID</dt>
                        <dd data-testid="func-account-key-masked" class="mt-0.5 truncate font-mono text-xs tabular-nums text-foreground">{{ account.key_id_masked }}</dd>
                    </div>
                    <div class="min-w-0">
                        <dt class="text-[11px] text-muted-foreground">AccessKey Secret</dt>
                        <dd data-testid="func-account-secret-tail" class="mt-0.5 truncate text-xs text-foreground">已设置 · <span class="font-mono tabular-nums">{{ account.secret_tail }}</span></dd>
                    </div>
                    <div class="col-span-2 min-w-0 lg:col-span-1">
                        <dt class="text-[11px] text-muted-foreground">角色 ARN</dt>
                        <dd class="mt-0.5 flex min-w-0 items-center gap-1">
                            <HoverTooltip :content="account.role_arn" content-class="break-all font-mono text-[11px]">
                                <span data-testid="func-account-role-arn" class="min-w-0 truncate font-mono text-xs text-foreground">{{ account.role_arn }}</span>
                            </HoverTooltip>
                            <TooltipButton
                                label="复制角色 ARN"
                                variant="ghost"
                                size="icon"
                                class="h-5 w-5 shrink-0 text-muted-foreground hover:text-foreground"
                                @click="copyRoleArn"
                            >
                                <Copy class="h-3 w-3" />
                            </TooltipButton>
                        </dd>
                    </div>
                    <div class="min-w-0">
                        <dt class="text-[11px] text-muted-foreground">更新时间</dt>
                        <dd data-testid="func-account-updated" class="mt-0.5 truncate font-mono text-xs tabular-nums text-muted-foreground">{{ updated }}</dd>
                    </div>
                </dl>
                <div
                    v-if="failure"
                    data-testid="func-account-failure"
                    role="alert"
                    class="flex items-start gap-2 rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning"
                >
                    <AlertTriangle class="mt-0.5 h-3.5 w-3.5 shrink-0" />
                    <p class="min-w-0 break-words">
                        试发失败 <span data-testid="func-account-failure-code" class="font-mono font-semibold">{{ failure.code }}</span><template v-if="failure.message"> · {{ failure.message }}</template>
                    </p>
                </div>
            </template>
        </CardContent>
    </Card>
</template>
