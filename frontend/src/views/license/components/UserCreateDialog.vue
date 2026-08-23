/******************************************************************************
 *  File: frontend/src/views/license/components/UserCreateDialog.vue
 *  Description: Vue component UserCreateDialog for UserCreateDialog, with script setup and template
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
import { Check, Copy, KeyRound, Loader2, Plus, RefreshCw } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { accountPasswordMaxLength, accountPasswordPolicyHint } from '@/utils/passwordPolicy';

const props = defineProps<{
    createOpen: boolean;
    resultOpen: boolean;
    username: string;
    password: string;
    email: string;
    vipLevel: number;
    balanceTime: number;
    balancePoints: number;
    isCreating: boolean;
    createdUsername: string;
    createdPassword: string | null;
}>();

const emit = defineEmits<{
    'update:createOpen': [value: boolean];
    'update:resultOpen': [value: boolean];
    'update:username': [value: string];
    'update:password': [value: string];
    'update:email': [value: string];
    'update:vipLevel': [value: number];
    'update:balanceTime': [value: number];
    'update:balancePoints': [value: number];
    'generate-password': [];
    'create-user': [];
    'copy-created-password': [];
    'close-created-result': [];
}>();

const usernameModel = computed({
    get: () => props.username,
    set: (value: string | number) => emit('update:username', String(value)),
});

const passwordModel = computed({
    get: () => props.password,
    set: (value: string | number) => emit('update:password', String(value)),
});

const emailModel = computed({
    get: () => props.email,
    set: (value: string | number) => emit('update:email', String(value)),
});

const vipLevelModel = computed({
    get: () => props.vipLevel,
    set: (value: string | number) => emit('update:vipLevel', Number(value)),
});

const balanceTimeModel = computed({
    get: () => props.balanceTime,
    set: (value: string | number) => emit('update:balanceTime', Number(value)),
});

const balancePointsModel = computed({
    get: () => props.balancePoints,
    set: (value: string | number) => emit('update:balancePoints', Number(value)),
});
</script>

<template>
    <Dialog v-if="createOpen" :open="true" @update:open="emit('update:createOpen', $event)">
        <DialogContent class="max-w-[620px] sm:max-w-[640px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <Plus class="w-5 h-5 mr-2 text-primary" />
                    新建用户
                </DialogTitle>
                <DialogDescription class="hidden sm:block">创建账户并初始化用户权益。</DialogDescription>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 sm:space-y-5">
                <div data-testid="user-create-account-section" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0">
                    <p data-testid="user-create-desktop-account-heading" class="hidden text-xs font-semibold text-muted-foreground sm:block">账户信息</p>
                    <div class="space-y-3">
                        <div class="grid gap-2 sm:grid-cols-2">
                            <div class="space-y-1.5">
                                <div class="flex items-center justify-between">
                                    <Label for="license-user-create-username" class="block text-xs font-bold opacity-70 uppercase">用户名 *</Label>
                                    <span class="text-[10px] text-muted-foreground">{{ username.length }}/50</span>
                                </div>
                                <Input id="license-user-create-username" v-model="usernameModel" placeholder="3-50位字符" maxlength="50" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <div class="flex items-center justify-between">
                                    <Label for="license-user-create-email" class="block text-xs font-bold opacity-70 uppercase">邮箱</Label>
                                </div>
                                <Input id="license-user-create-email" v-model="emailModel" type="email" placeholder="可选" maxlength="128" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                        </div>
                        <div class="space-y-1.5">
                            <div class="flex items-center justify-between">
                                <Label for="license-user-create-password" class="block text-xs font-bold opacity-70 uppercase">密码 *</Label>
                                <span class="text-[10px] text-muted-foreground">{{ accountPasswordPolicyHint }}</span>
                            </div>
                            <div class="flex gap-2">
                                <Input id="license-user-create-password" v-model="passwordModel" data-testid="license-user-create-password" :maxlength="accountPasswordMaxLength" :class="['h-9 w-full min-w-0 rounded-md font-mono flex-1', dialogInputClass]" />
                                <Button variant="outline" size="sm" class="h-9 px-3" @click="emit('generate-password')">
                                    <RefreshCw class="w-3.5 h-3.5" />
                                </Button>
                            </div>
                            <p class="text-[10px] text-muted-foreground">创建后密码将只显示一次，请妥善保存</p>
                        </div>
                    </div>
                    <span data-testid="user-create-mobile-account-badge" class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                        账户信息
                    </span>
                </div>

                <div data-testid="user-create-benefits-section" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:border-t sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5">
                    <p class="hidden text-xs font-semibold text-muted-foreground sm:block">初始权益</p>
                    <div class="grid gap-2 sm:grid-cols-3">
                        <div class="space-y-1.5">
                            <Label for="license-user-create-vip-level" class="block text-xs font-bold opacity-70 uppercase">VIP等级</Label>
                            <Input id="license-user-create-vip-level" v-model="vipLevelModel" type="number" min="0" max="3" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="license-user-create-balance-time" class="block text-xs font-bold opacity-70 uppercase">时长(分钟)</Label>
                            <Input id="license-user-create-balance-time" v-model="balanceTimeModel" type="number" min="0" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="license-user-create-balance-points" class="block text-xs font-bold opacity-70 uppercase">点数</Label>
                            <Input id="license-user-create-balance-points" v-model="balancePointsModel" type="number" min="0" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400 sm:hidden">
                        初始权益
                    </span>
                </div>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
                <Button variant="outline" @click="emit('update:createOpen', false)">取消</Button>
                <Button :disabled="isCreating" @click="emit('create-user')">
                    <Loader2 v-if="isCreating" class="w-4 h-4 mr-2 animate-spin" />
                    创建
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <Dialog v-else-if="resultOpen" :open="true" @update:open="emit('update:resultOpen', $event)">
        <DialogContent class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center text-green-600">
                    <Check class="w-5 h-5 mr-2" />
                    用户创建成功
                </DialogTitle>
                <DialogDescription class="hidden sm:block">请在关闭前安全保存一次性密码。</DialogDescription>
            </DialogHeader>
            <div class="space-y-4">
                <div class="rounded-lg border border-green-500/30 bg-green-500/5 p-3">
                    <div class="mb-2 text-xs font-bold uppercase text-green-600 dark:text-green-400">创建结果</div>
                    <p class="text-sm text-muted-foreground">
                        用户 <span class="font-bold text-foreground">{{ createdUsername }}</span> 已创建成功
                    </p>
                </div>
                <div class="rounded-lg border border-amber-200 bg-amber-50 p-4 dark:border-amber-800 dark:bg-amber-950/30 space-y-2">
                    <div class="flex items-center text-amber-600 dark:text-amber-400 text-xs font-bold">
                        <KeyRound class="w-3.5 h-3.5 mr-1.5" />
                        密码（仅显示一次）
                    </div>
                    <div class="flex items-center gap-2">
                        <code class="flex-1 font-mono text-lg font-bold text-foreground select-all">{{ createdPassword }}</code>
                        <Button variant="outline" size="sm" class="h-8" @click="emit('copy-created-password')">
                            <Copy class="w-3.5 h-3.5 mr-1" /> 复制
                        </Button>
                    </div>
                </div>
                <p class="text-xs text-muted-foreground/70">
                    请将密码发送给用户，关闭此弹窗后将无法再次查看密码
                </p>
            </div>
            <DialogFooter class="sm:border-t sm:pt-4">
                <Button @click="emit('close-created-result')">我已保存，关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
