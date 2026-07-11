<script setup lang="ts">
import { computed } from 'vue';
import { Check, Copy, KeyRound, Loader2, RefreshCw } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import UserIdentity from '@/components/UserIdentity.vue';
import { cn } from '@/lib/utils';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { accountPasswordMaxLength, accountPasswordPolicyHint } from '@/utils/passwordPolicy';
import type { LicenseUser } from '@/types';

type ResetMode = 'direct' | 'code';

interface ResetResult {
    type: 'password' | 'code';
    value: string;
}

const props = defineProps<{
    open: boolean;
    resultOpen: boolean;
    targetUser: LicenseUser | null;
    mode: ResetMode;
    newPassword: string;
    isResetting: boolean;
    result: ResetResult | null;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    'update:resultOpen': [value: boolean];
    'update:mode': [value: ResetMode];
    'update:newPassword': [value: string];
    'generate-password': [];
    'direct-reset': [];
    'generate-code': [];
    'copy-result': [];
    'close-result': [];
}>();

const modeModel = computed({
    get: () => props.mode,
    set: (value: ResetMode) => emit('update:mode', value),
});

const passwordModel = computed({
    get: () => props.newPassword,
    set: (value: string | number) => emit('update:newPassword', String(value)),
});
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent class="max-w-[620px] sm:max-w-[640px] md:max-w-[720px] md:px-7 md:py-5 sm:p-6">
            <DialogHeader data-testid="user-reset-header" class="sm:border-b sm:pb-4 md:flex-row md:items-center md:justify-start md:gap-y-0">
                <div>
                    <DialogTitle class="flex items-center">
                        <KeyRound class="w-5 h-5 mr-2 text-primary" />
                        重置密码
                    </DialogTitle>
                    <DialogDescription class="hidden sm:block">为目标用户直接设置新密码或生成一次性重置码。</DialogDescription>
                </div>
                <div v-if="targetUser" data-testid="user-reset-desktop-target" class="hidden md:flex md:items-center md:ml-6">
                    <UserIdentity
                        :seed="targetUser.id"
                        :name="targetUser.username"
                        :id-text="targetUser.email || '未设置邮箱'"
                        size="sm"
                        name-class="text-sm font-semibold"
                        id-class="max-w-[180px] font-sans"
                    />
                </div>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 sm:space-y-5 md:space-y-0" v-if="targetUser">
                <div data-testid="user-reset-target-section" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-8 sm:space-y-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0 md:hidden">
                    <p data-testid="user-reset-desktop-heading" class="hidden text-xs font-semibold text-muted-foreground sm:block md:w-[120px] md:shrink-0">目标用户</p>
                    <div class="flex items-center space-x-3 rounded-lg border border-border/50 bg-background/70 p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0 md:flex-1">
                        <div class="flex h-10 w-10 items-center justify-center rounded-full bg-primary/10">
                            <span class="text-sm font-bold text-primary">{{ targetUser.username.charAt(0).toUpperCase() }}</span>
                        </div>
                        <div>
                            <p class="font-bold text-sm">{{ targetUser.username }}</p>
                            <p class="text-xs text-muted-foreground">{{ targetUser.email || '未设置邮箱' }}</p>
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        目标用户
                    </span>
                </div>

                <div data-testid="user-reset-workspace" class="grid gap-3 sm:gap-5 sm:border-t sm:pt-5 md:grid-cols-1 md:gap-4 md:border-t-0 md:pt-2">
                    <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-8 sm:space-y-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0">
                        <p class="hidden text-xs font-semibold text-muted-foreground sm:block">重置方式</p>
                        <div data-testid="user-reset-mode-options" class="flex flex-col gap-2 rounded-lg border border-border/50 bg-background/70 p-1 sm:border-0 sm:bg-transparent sm:p-0 md:grid md:grid-cols-2 md:gap-1 md:rounded-md md:border md:border-border/60 md:bg-muted/10 md:p-1">
                            <button @click="modeModel = 'direct'"
                                :class="cn('rounded-md px-3 py-2 text-left text-sm font-medium transition-colors',
                                    mode === 'direct' ? 'bg-primary text-primary-foreground md:bg-primary/10 md:text-primary' : 'text-muted-foreground hover:bg-muted')">
                                直接重置
                            </button>
                            <button @click="modeModel = 'code'"
                                :class="cn('rounded-md px-3 py-2 text-left text-sm font-medium transition-colors',
                                    mode === 'code' ? 'bg-primary text-primary-foreground md:bg-primary/10 md:text-primary' : 'text-muted-foreground hover:bg-muted')">
                                生成重置码
                            </button>
                        </div>
                        <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400 sm:hidden">
                            重置方式
                        </span>
                    </div>

                    <div v-if="mode === 'direct'" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-8 sm:space-y-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0 md:border-x-0 md:border-b-0 md:border-t md:border-border/60 md:bg-transparent md:pt-4">
                        <p class="hidden text-xs font-semibold text-muted-foreground sm:block">密码设置</p>
                        <div class="rounded-lg border border-border/50 bg-background/70 p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0 md:border-0 md:bg-transparent">
                            <div class="flex items-center justify-between">
                                <Label class="block text-xs font-bold opacity-70 uppercase">新密码</Label>
                                <span class="text-[10px] text-muted-foreground">{{ accountPasswordPolicyHint }}</span>
                            </div>
                            <div class="mt-1.5 flex gap-2">
                                <Input v-model="passwordModel" data-testid="license-user-reset-password" :maxlength="accountPasswordMaxLength" :class="['h-9 w-full min-w-0 rounded-md font-mono flex-1', dialogInputClass]" />
                                <Button variant="outline" size="sm" class="h-9 px-3" aria-label="生成随机密码" @click="emit('generate-password')">
                                    <RefreshCw class="w-3.5 h-3.5" />
                                </Button>
                            </div>
                            <p class="mt-1.5 text-[10px] text-muted-foreground">密码将立即生效，用户当前会话将被强制下线</p>
                        </div>
                        <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                            密码设置
                        </span>
                    </div>

                    <div v-else data-testid="user-reset-code-guide" class="relative rounded-lg border border-amber-500/30 bg-amber-50/70 px-3 pb-3 pt-8 dark:border-amber-800 dark:bg-amber-950/30 sm:space-y-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:px-0 sm:pb-0 sm:pt-0 md:border-x-0 md:border-b-0 md:border-t md:border-border/60 md:bg-transparent md:px-0 md:pb-0 md:pt-4 md:dark:border-x-0 md:dark:border-b-0 md:dark:border-t md:dark:border-border/60 md:dark:bg-transparent">
                        <p class="hidden text-xs font-semibold text-muted-foreground sm:block">重置码说明</p>
                        <div class="rounded-lg border border-amber-500/20 bg-background/70 p-3 dark:border-amber-800/60 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0 md:border-0 md:bg-transparent md:p-0 md:dark:border-0 md:dark:bg-transparent">
                            <p class="text-sm leading-6 text-amber-800 dark:text-amber-200 md:text-foreground md:dark:text-foreground">
                                生成一个一次性重置码，用户可使用该码在客户端自行重置密码。
                            </p>
                            <ul data-testid="user-reset-code-details" class="mt-2 space-y-1 text-xs text-amber-700 dark:text-amber-300 md:grid md:grid-cols-3 md:gap-x-4 md:space-y-0 md:text-muted-foreground md:dark:text-muted-foreground">
                                <li>• 重置码默认 24 小时内有效</li>
                                <li>• 使用后自动失效</li>
                                <li>• 适用于「人工客服」鉴权方式</li>
                            </ul>
                        </div>
                        <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400 sm:hidden">
                            重置码说明
                        </span>
                    </div>
                </div>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4 md:pt-3">
                <Button variant="outline" @click="emit('update:open', false)">取消</Button>
                <Button v-if="mode === 'direct'" @click="emit('direct-reset')" :disabled="isResetting">
                    <Loader2 v-if="isResetting" class="w-4 h-4 mr-2 animate-spin" />
                    确认重置
                </Button>
                <Button v-else @click="emit('generate-code')" :disabled="isResetting">
                    <Loader2 v-if="isResetting" class="w-4 h-4 mr-2 animate-spin" />
                    生成重置码
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <Dialog :open="resultOpen" @update:open="emit('update:resultOpen', $event)">
        <DialogContent class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center text-green-600">
                    <Check class="w-5 h-5 mr-2" />
                    {{ result?.type === 'password' ? '密码已重置' : '重置码已生成' }}
                </DialogTitle>
                <DialogDescription class="hidden sm:block">请在关闭前安全保存本次处理结果。</DialogDescription>
            </DialogHeader>
            <div class="space-y-4" v-if="result && targetUser">
                <div class="relative rounded-lg border border-green-500/30 bg-green-500/5 px-3 pb-3 pt-8">
                    <p class="text-sm text-muted-foreground">
                        用户 <span class="font-bold text-foreground">{{ targetUser.username }}</span> 的
                        {{ result.type === 'password' ? '密码已重置' : '重置码已生成' }}
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-green-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-green-600 dark:text-green-400">
                        处理结果
                    </span>
                </div>
                <div class="rounded-lg border border-amber-200 bg-amber-50 p-4 dark:border-amber-800 dark:bg-amber-950/30 space-y-2">
                    <div class="flex items-center text-amber-600 dark:text-amber-400 text-xs font-bold">
                        <KeyRound class="w-3.5 h-3.5 mr-1.5" />
                        {{ result.type === 'password' ? '新密码' : '重置码' }}（仅显示一次）
                    </div>
                    <div class="flex items-center gap-2">
                        <code class="flex-1 font-mono text-lg font-bold text-foreground select-all">{{ result.value }}</code>
                        <Button variant="outline" size="sm" class="h-8" @click="emit('copy-result')">
                            <Copy class="w-3.5 h-3.5 mr-1" /> 复制
                        </Button>
                    </div>
                </div>
                <p v-if="result.type === 'password'" class="text-xs text-muted-foreground/70">
                    请将新密码发送给用户，用户当前会话已被强制下线
                </p>
                <p v-else class="text-xs text-muted-foreground/70">
                    请将重置码发送给用户，用户可在客户端通过 manual 方式验证后重置密码
                </p>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
                <Button @click="emit('close-result')">我已保存，关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
