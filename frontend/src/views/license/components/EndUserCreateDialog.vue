<script setup lang="ts">
// EndUserCreateDialog: creates an account identity and shows its first password once.
import { reactive, watch } from 'vue';
import { useClipboard } from '@vueuse/core';
import { Check, Copy, KeyRound, Loader2, RefreshCw, UserPlus } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { accountPasswordMaxLength, accountPasswordPolicyHint, accountPasswordPolicyHintShort, generateAccountPassword, validateAccountPassword } from '@/utils/passwordPolicy';
import { validateEmail } from '@/utils/validators';

export interface EndUserCreatePayload {
    user_name: string;
    email: string;
    phone: string;
    password: string;
}

const props = defineProps<{
    open: boolean;
    isCreating: boolean;
    created: { name: string; password: string } | null;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: EndUserCreatePayload];
    'close-result': [];
}>();

const toast = useToast();
const { copy } = useClipboard();
const form = reactive<EndUserCreatePayload>({ user_name: '', email: '', phone: '', password: '' });
const inputClass = ['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];

watch(() => props.open, open => {
    if (!open) return;
    Object.assign(form, { user_name: '', email: '', phone: '', password: generateAccountPassword() });
}, { immediate: true });

function submit() {
    const payload: EndUserCreatePayload = {
        user_name: form.user_name.trim(),
        email: form.email.trim(),
        phone: form.phone.trim(),
        password: form.password.trim(),
    };
    if (!payload.user_name && !payload.email && !payload.phone) {
        toast.warning('请至少填写用户名、邮箱、手机中的一项');
        return;
    }
    if (payload.email) {
        const emailError = validateEmail(payload.email);
        if (emailError) {
            toast.warning(emailError);
            return;
        }
    }
    const passwordError = validateAccountPassword(payload.password);
    if (passwordError) {
        toast.warning(passwordError);
        return;
    }
    emit('submit', payload);
}

function copyPassword() {
    copy(props.created?.password || '');
    toast.success('已复制初始口令');
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!isCreating) emit('update:open', value); }">
        <DialogContent data-testid="end-user-create-dialog" :show-close="false" class="max-w-[620px] sm:gap-2 sm:p-6">
            <DialogHeaderRow
                test-id="end-user-create"
                :icon="UserPlus"
                title="新建账号"
                description="用户名、邮箱、手机至少填一项；不带时长"
            />
            <div data-testid="end-user-create-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <div class="grid gap-3 sm:grid-cols-3">
                    <div class="space-y-1.5">
                        <Label for="end-user-create-name" class="block text-xs font-bold opacity-70">用户名</Label>
                        <Input id="end-user-create-name" v-model="form.user_name" data-testid="end-user-create-name" maxlength="64" placeholder="可选" :class="inputClass" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="end-user-create-email" class="block text-xs font-bold opacity-70">邮箱</Label>
                        <Input id="end-user-create-email" v-model="form.email" data-testid="end-user-create-email" type="email" maxlength="128" placeholder="可选" :class="inputClass" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="end-user-create-phone" class="block text-xs font-bold opacity-70">手机</Label>
                        <Input id="end-user-create-phone" v-model="form.phone" data-testid="end-user-create-phone" type="tel" maxlength="24" placeholder="可选" :class="inputClass" />
                    </div>
                </div>
                <div class="space-y-1.5">
                    <div class="flex items-center justify-between gap-2">
                        <Label for="end-user-create-password" class="block shrink-0 whitespace-nowrap text-xs font-bold opacity-70">初始口令</Label>
                        <span class="text-[10px] text-muted-foreground">
                            <span data-testid="password-hint-short" class="sm:hidden">{{ accountPasswordPolicyHintShort }}</span>
                            <span class="hidden sm:inline">{{ accountPasswordPolicyHint }}</span>
                        </span>
                    </div>
                    <div class="flex gap-2">
                        <Input id="end-user-create-password" v-model="form.password" data-testid="end-user-create-password" :maxlength="accountPasswordMaxLength" :class="[...inputClass, 'flex-1 font-mono']" />
                        <Button variant="outline" size="sm" class="h-9 px-3 sm:h-8" aria-label="重新生成口令" @click="form.password = generateAccountPassword()">
                            <RefreshCw class="w-3.5 h-3.5" />
                        </Button>
                    </div>
                    <p class="text-[10px] text-muted-foreground">创建后口令只显示一次，请交给用户保存。</p>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="isCreating" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="end-user-create-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="isCreating" @click="submit">
                    <Loader2 v-if="isCreating" class="w-4 h-4 mr-2 animate-spin" />
                    创建
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <Dialog v-else-if="created" :open="true" @update:open="value => { if (!value) emit('close-result'); }">
        <DialogContent data-testid="end-user-create-result" :dismissible="false" class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center text-success">
                    <Check class="w-5 h-5 mr-2" />
                    账号已创建
                </DialogTitle>
                <DialogDescription>{{ created.name }}</DialogDescription>
            </DialogHeader>
            <div class="space-y-2 rounded-lg border border-warning/40 bg-warning/10 p-4">
                <div class="flex items-center text-xs font-bold text-warning">
                    <KeyRound class="w-3.5 h-3.5 mr-1.5" />
                    初始口令（仅显示一次）
                </div>
                <div class="flex items-center gap-2">
                    <code class="flex-1 select-all font-mono text-lg font-bold text-foreground">{{ created.password }}</code>
                    <Button variant="outline" size="sm" class="h-8" @click="copyPassword">
                        <Copy class="w-3.5 h-3.5 mr-1" /> 复制
                    </Button>
                </div>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
                <Button @click="emit('close-result')">我已保存，关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
