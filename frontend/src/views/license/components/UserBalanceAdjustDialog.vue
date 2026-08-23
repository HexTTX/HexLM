/******************************************************************************
 *  File: frontend/src/views/license/components/UserBalanceAdjustDialog.vue
 *  Description: Vue component UserBalanceAdjustDialog for UserBalanceAdjustDialog, with script setup and template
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
import { Clock, Loader2, Minus, Plus, Zap } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { cn } from '@/lib/utils';

type BalanceAdjustMode = 'deduct' | 'add';
type BalanceAdjustType = 'time' | 'points';

const props = defineProps<{
    open: boolean;
    mode: BalanceAdjustMode;
    balanceType: BalanceAdjustType;
    amount: number;
    selectedCount: number;
    isProcessing: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    'update:balanceType': [value: BalanceAdjustType];
    'update:amount': [value: number];
    confirm: [];
}>();

const isDeduct = computed(() => props.mode === 'deduct');
const actionLabel = computed(() => (isDeduct.value ? '扣除' : '增加'));
const typeLabel = computed(() => (props.balanceType === 'time' ? '时长' : '点数'));
const titleClass = computed(() => (isDeduct.value ? 'text-orange-600' : 'text-green-600'));
const sectionBadgeClass = computed(() =>
    isDeduct.value
        ? 'bg-amber-500/10 text-amber-600 dark:text-amber-400'
        : 'bg-green-500/10 text-green-600 dark:text-green-400'
);
const settingBadgeClass = computed(() =>
    isDeduct.value
        ? 'bg-destructive/10 text-destructive'
        : 'bg-green-500/10 text-green-600 dark:text-green-400'
);
const description = computed(() => {
    if (isDeduct.value) {
        return props.balanceType === 'time'
            ? '扣除后用户剩余时长将减少，不足部分将清零'
            : '扣除后用户剩余点数将减少，不足部分将清零';
    }

    return props.balanceType === 'time'
        ? '增加后用户剩余时长将增加对应数值'
        : '增加后用户剩余点数将增加对应数值';
});

const setBalanceType = (value: BalanceAdjustType) => {
    emit('update:balanceType', value);
};

const setAmount = (value: string | number) => {
    emit('update:amount', Number(value));
};
</script>

<template>
    <Dialog :open="open" @update:open="emit('update:open', $event)">
        <DialogContent class="max-w-[520px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center" :class="titleClass">
                    <Minus v-if="isDeduct" class="w-5 h-5 mr-2" />
                    <Plus v-else class="w-5 h-5 mr-2" />
                    {{ actionLabel }}{{ typeLabel }}
                </DialogTitle>
                <DialogDescription class="hidden sm:block">批量调整所选用户的账户权益。</DialogDescription>
            </DialogHeader>
            <div class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 sm:space-y-5">
                <div data-testid="user-balance-adjust-top-row" class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_190px] sm:gap-4">
                    <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-2 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:pb-0 sm:pt-0">
                        <p class="hidden text-xs font-semibold text-muted-foreground sm:block">操作对象</p>
                        <p class="text-sm text-muted-foreground">
                            将对 <span class="font-bold text-foreground">{{ selectedCount }}</span> 个用户执行{{ actionLabel }}操作
                        </p>
                        <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden">
                            操作对象
                        </span>
                    </div>
                    <div data-testid="user-balance-adjust-section" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 space-y-2 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0">
                        <p data-testid="user-balance-adjust-desktop-heading" class="hidden text-xs font-semibold text-muted-foreground sm:block">{{ actionLabel }}类型</p>
                        <div class="flex items-center space-x-2 rounded-lg border border-border/50 bg-background/70 p-1">
                            <button
                                @click="setBalanceType('time')"
                                :class="cn(
                                    'flex-1 rounded-md px-3 py-2 text-sm font-medium transition-colors',
                                    balanceType === 'time' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted'
                                )"
                            >
                                <Clock class="mr-1.5 inline h-3.5 w-3.5" /> 时长
                            </button>
                            <button
                                @click="setBalanceType('points')"
                                :class="cn(
                                    'flex-1 rounded-md px-3 py-2 text-sm font-medium transition-colors',
                                    balanceType === 'points' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted'
                                )"
                            >
                                <Zap class="mr-1.5 inline h-3.5 w-3.5" /> 点数
                            </button>
                        </div>
                        <span
                            data-testid="user-balance-adjust-mobile-badge"
                            class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide sm:hidden"
                            :class="sectionBadgeClass"
                        >
                            {{ actionLabel }}类型
                        </span>
                    </div>
                </div>
                <div data-testid="user-balance-adjust-action-row" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 space-y-2 sm:flex sm:flex-row sm:items-end sm:gap-4 sm:space-y-0 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0">
                    <div class="max-w-[220px] space-y-1.5">
                        <Label for="license-user-balance-adjust-amount" class="block text-xs font-bold opacity-70 uppercase">
                            {{ actionLabel }}{{ balanceType === 'time' ? '时长（分钟）' : '点数' }}
                        </Label>
                        <Input
                            type="number"
                            :model-value="amount"
                            @update:model-value="setAmount"
                            :min="1"
                            id="license-user-balance-adjust-amount"
                            :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]"
                            :placeholder="`请输入${actionLabel}数量`"
                        />
                    </div>
                    <p class="text-xs text-muted-foreground/70">
                        {{ description }}
                    </p>
                    <span
                        class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide sm:hidden"
                        :class="settingBadgeClass"
                    >
                        {{ actionLabel }}设置
                    </span>
                    <div data-testid="user-balance-adjust-actions" class="flex items-center justify-end gap-2 sm:ml-auto sm:shrink-0">
                        <Button variant="outline" @click="emit('update:open', false)">取消</Button>
                        <Button
                            :variant="isDeduct ? 'destructive' : 'default'"
                            @click="emit('confirm')"
                            :disabled="isProcessing || amount <= 0"
                            :class="isDeduct ? undefined : 'bg-green-600 hover:bg-green-700 text-white'"
                        >
                            <Loader2 v-if="isProcessing" class="w-4 h-4 mr-2 animate-spin" />
                            确认{{ actionLabel }}
                        </Button>
                    </div>
                </div>
            </div>
        </DialogContent>
    </Dialog>
</template>
