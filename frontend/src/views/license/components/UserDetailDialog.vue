<script setup lang="ts">
import { computed } from 'vue';
import { CreditCard, Loader2, User as UserIcon, Users } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { formatDateTime, formatTime } from '@/utils/formatters';
import type { LicenseUser } from '@/types';
import { userStatusConfig, vipLabels } from '@/types';

interface EditForm {
    email: string;
    balance_time: number;
    balance_points: number;
    unbind_quota: number;
    vip_level: number;
}

const props = defineProps<{
    open: boolean;
    user: LicenseUser | null;
    isEditMode: boolean;
    editForm: EditForm;
    isSaving: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    'update:isEditMode': [value: boolean];
    'update:editForm': [value: EditForm];
    save: [];
}>();

const isCardUser = (username: string) => username.startsWith('card_');

const emailModel = computed({
    get: () => props.editForm.email,
    set: (value: string | number) => emit('update:editForm', { ...props.editForm, email: String(value) }),
});

const vipLevelModel = computed({
    get: () => props.editForm.vip_level,
    set: (value: string | number) => emit('update:editForm', { ...props.editForm, vip_level: Number(value) }),
});

const balanceTimeModel = computed({
    get: () => props.editForm.balance_time,
    set: (value: string | number) => emit('update:editForm', { ...props.editForm, balance_time: Number(value) }),
});

const balancePointsModel = computed({
    get: () => props.editForm.balance_points,
    set: (value: string | number) => emit('update:editForm', { ...props.editForm, balance_points: Number(value) }),
});

const unbindQuotaModel = computed({
    get: () => props.editForm.unbind_quota,
    set: (value: string | number) => emit('update:editForm', { ...props.editForm, unbind_quota: Number(value) }),
});
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent class="max-w-[620px]" v-if="user">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <Users class="w-5 h-5 mr-2 text-primary" />
                    {{ isEditMode ? '编辑用户' : '用户详情' }}
                </DialogTitle>
            </DialogHeader>
            <div class="space-y-4">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 flex items-center justify-between">
                    <div class="flex items-center space-x-4">
                        <div :class="cn(
                            'w-16 h-16 rounded-full flex items-center justify-center',
                            isCardUser(user.username) ? 'bg-amber-100' : 'bg-blue-100'
                        )">
                            <CreditCard v-if="isCardUser(user.username)" class="w-8 h-8 text-amber-600" />
                            <UserIcon v-else class="w-8 h-8 text-blue-600" />
                        </div>
                        <div>
                            <h3 class="text-lg font-bold">{{ user.username }}</h3>
                            <p class="text-sm text-muted-foreground">{{ user.email || '未设置邮箱' }}</p>
                            <div class="flex items-center space-x-2 mt-1">
                                <Badge :class="cn('text-[10px]', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)">
                                    {{ userStatusConfig[user.status]?.label || user.status }}
                                </Badge>
                                <Badge v-if="user.vip_level > 0" variant="outline" class="text-[10px] text-amber-600">
                                    {{ vipLabels[user.vip_level] || `VIP${user.vip_level}` }}
                                </Badge>
                            </div>
                        </div>
                    </div>
                    <Button v-if="!isEditMode" variant="outline" size="sm" @click="emit('update:isEditMode', true)">
                        编辑
                    </Button>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        用户概览
                    </span>
                </div>

                <div v-if="!isEditMode" class="space-y-3">
                    <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                        <div class="grid grid-cols-2 gap-4 text-sm">
                            <div class="space-y-1">
                                <Label class="text-xs text-muted-foreground">剩余时长</Label>
                                <p class="font-bold text-blue-600">{{ formatTime(user.balance_time) }}</p>
                            </div>
                            <div class="space-y-1">
                                <Label class="text-xs text-muted-foreground">剩余点数</Label>
                                <p class="font-bold text-green-600">{{ user.balance_points }} 点</p>
                            </div>
                            <div class="space-y-1">
                                <Label class="text-xs text-muted-foreground">免费配额</Label>
                                <p class="font-bold text-purple-600">{{ user.unbind_quota ?? 0 }} 次</p>
                            </div>
                            <div class="space-y-1">
                                <Label class="text-xs text-muted-foreground">登录次数</Label>
                                <p class="font-bold">{{ user.login_count || 0 }} 次</p>
                            </div>
                        </div>
                        <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                            账户权益
                        </span>
                    </div>
                    <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                        <div class="grid grid-cols-2 gap-4 text-sm">
                            <div class="space-y-1">
                                <Label class="text-xs text-muted-foreground">绑定设备</Label>
                                <p class="font-mono text-xs">{{ user.device_id || '未绑定' }}</p>
                            </div>
                            <div class="space-y-1">
                                <Label class="text-xs text-muted-foreground">最后登录IP</Label>
                                <p class="font-mono text-xs">{{ user.last_login_ip || '-' }}</p>
                            </div>
                            <div class="space-y-1">
                                <Label class="text-xs text-muted-foreground">今日已转绑</Label>
                                <p class="font-bold">{{ user.unbind_count_today ?? 0 }} 次</p>
                            </div>
                            <div class="space-y-1">
                                <Label class="text-xs text-muted-foreground">强制解绑</Label>
                                <p class="font-bold text-orange-600">{{ user.admin_unbind_count ?? 0 }} 次</p>
                            </div>
                            <div class="space-y-1">
                                <Label class="text-xs text-muted-foreground">注册时间</Label>
                                <p>{{ formatDateTime(user.created_at) }}</p>
                            </div>
                            <div class="space-y-1">
                                <Label class="text-xs text-muted-foreground">最后登录</Label>
                                <p>{{ user.last_login_at ? formatDateTime(user.last_login_at) : '从未登录' }}</p>
                            </div>
                        </div>
                        <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                            设备与记录
                        </span>
                    </div>
                </div>

                <div v-else class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <div class="grid grid-cols-2 gap-4">
                        <div class="space-y-1.5">
                            <Label class="text-xs font-bold opacity-70 uppercase">邮箱</Label>
                            <Input v-model="emailModel" placeholder="输入邮箱" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label class="text-xs font-bold opacity-70 uppercase">VIP等级</Label>
                            <Select v-model="vipLevelModel">
                                <SelectTrigger :class="['h-9 w-full min-w-0', dialogSelectTriggerClass]">
                                    <SelectValue :placeholder="vipLabels[editForm.vip_level] || '普通用户'" />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem :value="0">普通用户</SelectItem>
                                    <SelectItem :value="1">基础会员</SelectItem>
                                    <SelectItem :value="2">高级会员</SelectItem>
                                    <SelectItem :value="3">VIP会员</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div class="space-y-1.5">
                            <Label class="text-xs font-bold opacity-70 uppercase">剩余时长 (分钟)</Label>
                            <Input type="number" v-model.number="balanceTimeModel" placeholder="0" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label class="text-xs font-bold opacity-70 uppercase">剩余点数</Label>
                            <Input type="number" v-model.number="balancePointsModel" placeholder="0" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label class="text-xs font-bold opacity-70 uppercase">免费配额</Label>
                            <Input type="number" v-model.number="unbindQuotaModel" placeholder="0" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                        </div>
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400">
                        编辑信息
                    </span>
                </div>
            </div>
            <DialogFooter>
                <template v-if="isEditMode">
                    <Button variant="outline" @click="emit('update:isEditMode', false)" :disabled="isSaving">取消</Button>
                    <Button @click="emit('save')" :disabled="isSaving">
                        <Loader2 v-if="isSaving" class="w-4 h-4 mr-2 animate-spin" />
                        保存
                    </Button>
                </template>
                <Button v-else variant="outline" @click="emit('update:open', false)">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
