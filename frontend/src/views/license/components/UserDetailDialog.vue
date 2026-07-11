<script setup lang="ts">
import { computed } from 'vue';
import { Loader2, Users } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { formatDateTime, formatTime } from '@/utils/formatters';
import UserIdentity from '@/components/UserIdentity.vue';
import IPLocationText from '@/components/IPLocationText.vue';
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
        <DialogContent class="max-w-[620px] sm:max-w-[680px] lg:max-w-[760px] lg:px-7 lg:py-5 max-sm:grid-rows-[auto_minmax(0,1fr)_auto] max-sm:gap-3 max-sm:overflow-hidden max-sm:p-3" v-if="user">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <Users class="w-5 h-5 mr-2 text-primary" />
                    {{ isEditMode ? '编辑用户' : '用户详情' }}
                </DialogTitle>
                <DialogDescription class="hidden sm:block">
                    {{ isEditMode ? '调整账户资料和可用权益。' : '查看账户资料、权益和设备记录。' }}
                </DialogDescription>
            </DialogHeader>
            <div data-testid="user-detail-scroll-area" class="min-h-0 space-y-4 sm:space-y-5 max-sm:overflow-y-auto max-sm:pr-1 max-sm:space-y-2">
                <Transition name="detail-mode-fade" mode="out-in">
                    <div
                        v-if="!isEditMode"
                        key="user-detail-view"
                        class="detail-mode-transition detail-mode-fade space-y-4"
                        data-testid="user-detail-mode-transition"
                    >
                        <div class="grid gap-3 sm:gap-5 lg:grid-cols-[minmax(0,1.1fr)_minmax(280px,0.9fr)] lg:gap-6">
                            <div data-testid="user-detail-overview-panel" class="relative rounded-lg border border-border/60 bg-muted/10 p-3 sm:rounded-none sm:border-0 sm:bg-transparent sm:p-0">
                                <div class="flex h-full min-w-0 flex-col justify-between gap-3 lg:grid lg:grid-cols-[minmax(0,1fr)_auto] lg:items-start lg:gap-x-4 lg:gap-y-3">
                                    <UserIdentity
                                        :seed="user.id"
                                        :name="user.username"
                                        :id-text="user.id"
                                        size="md"
                                        class="min-w-0 max-sm:pr-20"
                                        name-class="text-lg font-bold lg:text-base lg:font-semibold"
                                        id-class="max-w-[260px]"
                                    />

                                    <div data-testid="user-detail-desktop-status" class="hidden items-center gap-1.5 lg:flex lg:justify-end">
                                        <Badge :class="cn('h-5 text-[10px]', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)">
                                            {{ userStatusConfig[user.status]?.label || user.status }}
                                        </Badge>
                                        <Badge v-if="user.vip_level > 0" variant="outline" class="h-5 border-border/60 text-[10px] text-muted-foreground">
                                            {{ vipLabels[user.vip_level] || `VIP${user.vip_level}` }}
                                        </Badge>
                                    </div>

                                    <div data-testid="user-detail-mobile-email-row" class="flex min-w-0 items-center gap-2 text-xs sm:hidden">
                                        <Label class="shrink-0 text-xs text-muted-foreground">邮箱</Label>
                                        <p class="min-w-0 flex-1 truncate text-muted-foreground">{{ user.email || '未设置邮箱' }}</p>
                                        <div class="flex shrink-0 items-center gap-1">
                                            <Badge :class="cn('h-5 text-[10px]', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)">
                                                {{ userStatusConfig[user.status]?.label || user.status }}
                                            </Badge>
                                            <Badge v-if="user.vip_level > 0" variant="outline" class="h-5 border-amber-500/30 text-[10px] text-amber-600 lg:border-border/60 lg:text-muted-foreground">
                                                {{ vipLabels[user.vip_level] || `VIP${user.vip_level}` }}
                                            </Badge>
                                        </div>
                                    </div>
                                    <div data-testid="user-detail-desktop-email-row" class="hidden min-w-0 text-sm sm:flex sm:items-center sm:gap-2 lg:col-span-2">
                                        <Label class="shrink-0 text-xs text-muted-foreground">邮箱</Label>
                                        <p class="min-w-0 flex-1 truncate text-muted-foreground">{{ user.email || '未设置邮箱' }}</p>
                                        <div class="flex shrink-0 flex-wrap items-center gap-2 lg:hidden">
                                            <Badge :class="cn('h-5 text-[10px]', userStatusConfig[user.status]?.bg, userStatusConfig[user.status]?.color)">
                                                {{ userStatusConfig[user.status]?.label || user.status }}
                                            </Badge>
                                            <Badge v-if="user.vip_level > 0" variant="outline" class="h-5 border-amber-500/30 text-[10px] text-amber-600 lg:border-border/60 lg:text-muted-foreground">
                                                {{ vipLabels[user.vip_level] || `VIP${user.vip_level}` }}
                                            </Badge>
                                        </div>
                                    </div>
                                </div>
                            </div>

                            <div data-testid="user-detail-benefits-panel" class="flex min-h-[132px] flex-col rounded-lg border border-border/60 bg-muted/10 p-3 sm:min-h-0 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:border-t sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5 lg:min-h-0 lg:border-y-0 lg:border-r-0 lg:border-l lg:px-0 lg:py-0 lg:pl-6 max-sm:min-h-0">
                                <div data-testid="user-detail-benefits-grid" class="space-y-1.5 text-sm max-sm:grid max-sm:grid-cols-2 max-sm:gap-x-4 max-sm:gap-y-2 max-sm:space-y-0 lg:grid lg:grid-cols-2 lg:gap-x-8 lg:gap-y-4 lg:space-y-0">
                                    <div class="grid grid-cols-[56px_minmax(0,1fr)] items-baseline gap-1">
                                        <Label class="text-xs text-muted-foreground">免费配额</Label>
                                        <p class="truncate text-right font-bold text-purple-600 lg:text-sm lg:font-medium lg:tabular-nums lg:text-foreground">{{ user.unbind_quota ?? 0 }} 次</p>
                                    </div>
                                    <div class="grid grid-cols-[56px_minmax(0,1fr)] items-baseline gap-1 max-sm:col-start-1 max-sm:row-start-2">
                                        <Label class="text-xs text-muted-foreground">登录次数</Label>
                                        <p class="truncate text-right font-bold lg:text-sm lg:font-medium lg:tabular-nums lg:text-foreground">{{ user.login_count || 0 }} 次</p>
                                    </div>
                                    <div class="grid grid-cols-[56px_minmax(0,1fr)] items-baseline gap-1 max-sm:col-start-2 max-sm:row-start-1">
                                        <Label class="text-xs text-muted-foreground">剩余时长</Label>
                                        <p class="truncate text-right font-bold text-blue-600 lg:text-sm lg:font-medium lg:tabular-nums lg:text-foreground">{{ formatTime(user.balance_time) }}</p>
                                    </div>
                                    <div class="grid grid-cols-[56px_minmax(0,1fr)] items-baseline gap-1 max-sm:col-start-2 max-sm:row-start-2">
                                        <Label class="text-xs text-muted-foreground">剩余点数</Label>
                                        <p class="truncate text-right font-bold text-green-600 lg:text-sm lg:font-medium lg:tabular-nums lg:text-foreground">{{ user.balance_points }} 点</p>
                                    </div>
                                </div>
                            </div>
                        </div>

                        <div class="space-y-3">
                            <div data-testid="user-detail-device-panel" class="rounded-lg border border-border/60 bg-muted/10 p-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5 max-sm:px-2.5 max-sm:pb-2.5">
                                <div data-testid="user-detail-device-grid" class="grid grid-cols-2 gap-4 text-sm max-sm:gap-x-4 max-sm:gap-y-2 lg:grid lg:grid-cols-2 lg:gap-x-8 lg:gap-y-3">
                                    <div data-testid="user-detail-device-binding-device" class="flex min-w-0 items-baseline justify-between gap-2">
                                        <Label class="shrink-0 text-xs text-muted-foreground">绑定设备</Label>
                                        <p class="min-w-0 truncate text-right font-mono text-xs lg:text-sm lg:font-normal lg:text-foreground">{{ user.device_id || '未绑定' }}</p>
                                    </div>
                                    <div data-testid="user-detail-device-last-login-ip" class="min-w-0 space-y-1 lg:flex lg:items-baseline lg:justify-between lg:gap-4 lg:space-y-0">
                                        <Label class="text-xs text-muted-foreground">最后登录IP</Label>
                                        <IPLocationText
                                            :ip="user.last_login_ip"
                                            :location="user.last_login_location"
                                            :carrier="user.last_login_carrier"
                                            class="lg:ml-auto lg:px-0 lg:py-0 lg:font-sans lg:text-sm lg:font-normal lg:text-right"
                                        />
                                    </div>
                                    <div data-testid="user-detail-device-today-unbind" class="flex min-w-0 items-baseline justify-between gap-2">
                                        <Label class="shrink-0 text-xs text-muted-foreground">今日转绑</Label>
                                        <p class="min-w-0 truncate text-right font-bold lg:text-sm lg:font-medium lg:tabular-nums lg:text-foreground">{{ user.unbind_count_today ?? 0 }} 次</p>
                                    </div>
                                    <div data-testid="user-detail-device-admin-unbind" class="flex min-w-0 items-baseline justify-between gap-2">
                                        <Label class="shrink-0 text-xs text-muted-foreground">强制解绑</Label>
                                        <p class="min-w-0 truncate text-right font-bold text-orange-600 lg:text-sm lg:font-medium lg:tabular-nums lg:text-foreground">{{ user.admin_unbind_count ?? 0 }} 次</p>
                                    </div>
                                    <div data-testid="user-detail-device-created-at" class="min-w-0 space-y-1 lg:flex lg:items-baseline lg:justify-between lg:gap-4 lg:space-y-0">
                                        <Label class="text-xs text-muted-foreground lg:shrink-0">注册时间</Label>
                                        <p class="truncate lg:min-w-0 lg:text-right lg:text-sm lg:font-medium lg:tabular-nums lg:text-foreground">{{ formatDateTime(user.created_at) }}</p>
                                    </div>
                                    <div data-testid="user-detail-device-last-login" class="min-w-0 space-y-1 lg:flex lg:items-baseline lg:justify-between lg:gap-4 lg:space-y-0">
                                        <Label class="text-xs text-muted-foreground lg:shrink-0">最后登录</Label>
                                        <p class="truncate lg:min-w-0 lg:text-right lg:text-sm lg:font-medium lg:tabular-nums lg:text-foreground">{{ user.last_login_at ? formatDateTime(user.last_login_at) : '从未登录' }}</p>
                                    </div>
                                </div>
                            </div>
                        </div>
                    </div>

                    <div
                        v-else
                        key="user-detail-edit"
                        class="detail-mode-transition detail-mode-fade relative rounded-lg border border-border/60 bg-muted/10 p-3 sm:rounded-none sm:border-x-0 sm:border-b-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-5 lg:border-0 lg:pt-0"
                        data-testid="user-detail-mode-transition"
                    >
                        <p class="hidden text-xs font-semibold text-muted-foreground sm:block lg:mb-3">编辑信息</p>
                        <div data-testid="user-detail-edit-grid" class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 lg:gap-x-5 lg:gap-y-3">
                            <div class="space-y-1.5 lg:col-span-2">
                                <Label class="text-xs font-bold uppercase opacity-70 lg:font-medium lg:opacity-100">邮箱</Label>
                                <Input v-model="emailModel" placeholder="输入邮箱" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label class="text-xs font-bold uppercase opacity-70 lg:font-medium lg:opacity-100">VIP等级</Label>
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
                                <Label class="text-xs font-bold uppercase opacity-70 lg:font-medium lg:opacity-100">剩余时长 (分钟)</Label>
                                <Input type="number" v-model.number="balanceTimeModel" placeholder="0" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label class="text-xs font-bold uppercase opacity-70 lg:font-medium lg:opacity-100">剩余点数</Label>
                                <Input type="number" v-model.number="balancePointsModel" placeholder="0" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                            <div class="space-y-1.5">
                                <Label class="text-xs font-bold uppercase opacity-70 lg:font-medium lg:opacity-100">免费配额</Label>
                                <Input type="number" v-model.number="unbindQuotaModel" placeholder="0" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                            </div>
                        </div>
                        <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400 sm:hidden">
                            编辑信息
                        </span>
                    </div>
                </Transition>
            </div>
            <DialogFooter data-testid="user-detail-footer" class="shrink-0 sm:border-t sm:pt-4 lg:pt-3">
                <Transition name="detail-mode-fade" mode="out-in">
                    <div
                        v-if="isEditMode"
                        key="user-detail-edit-footer"
                        class="detail-footer-transition detail-mode-fade flex flex-row-reverse justify-start gap-2 sm:flex-row sm:justify-end"
                        data-testid="user-detail-footer-transition"
                    >
                        <Button variant="outline" @click="emit('update:isEditMode', false)" :disabled="isSaving">取消</Button>
                        <Button @click="emit('save')" :disabled="isSaving">
                            <Loader2 v-if="isSaving" class="w-4 h-4 mr-2 animate-spin" />
                            保存
                        </Button>
                    </div>
                    <div
                        v-else
                        key="user-detail-view-footer"
                        class="detail-footer-transition detail-mode-fade flex flex-row justify-start gap-2 sm:justify-end"
                        data-testid="user-detail-footer-transition"
                    >
                        <Button variant="outline" @click="emit('update:isEditMode', true)">编辑</Button>
                        <Button @click="emit('update:open', false)">关闭</Button>
                    </div>
                </Transition>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>

<style scoped>
.detail-mode-fade-enter-active,
.detail-mode-fade-leave-active {
    transition: opacity 180ms ease, transform 180ms ease;
}

.detail-mode-fade-enter-from,
.detail-mode-fade-leave-to {
    opacity: 0;
    transform: translateY(4px);
}
</style>
