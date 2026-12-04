<script setup lang="ts">
// CouponRowItem: one coupon: its code with a copy button and name over what it takes off, what it
// needs and its term; how much of it has gone and its state on the right. Phones fold the actions
// into a menu and keep the shorter line.
import { computed } from 'vue';
import { Copy, MoreHorizontal, Pause, Pencil, Play, Trash2 } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, TooltipDropdownMenuTriggerButton } from '@/components/ui/dropdown-menu';
import { useToast } from '@/composables/useToast';
import { COUPON_STATE_LABELS, PROMOTION_STATE_CLASSES, couponMeta, couponUseWords, type Coupon } from '@/types/promotion';
import { COUPON_LIST_COLUMNS } from './promotionListGrid';

const props = defineProps<{
    coupon: Coupon;
}>();

const emit = defineEmits<{
    edit: [coupon: Coupon];
    toggle: [coupon: Coupon];
    remove: [coupon: Coupon];
}>();

const toast = useToast();
const paused = computed(() => props.coupon.status === 'Paused');
// A coupon an order took can only be paused.
const removable = computed(() => props.coupon.used_count === 0);

async function copyCode() {
    try {
        await navigator.clipboard.writeText(props.coupon.code);
        toast.success('已复制');
    } catch {
        toast.error('复制失败，请手动选中');
    }
}
</script>

<template>
    <!-- Wide screens lay the coupon out in the list's columns; narrower ones keep one card with the
         state at the right, before the menu. -->
    <div data-testid="coupon-row" :class="['flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:items-center lg:gap-0 lg:px-0', COUPON_LIST_COLUMNS]">
        <div data-testid="coupon-main-cell" class="min-w-0 flex-1 lg:px-3">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="coupon-code" class="shrink-0 font-mono text-sm font-semibold text-foreground">{{ coupon.code }}</span>
                <TooltipButton data-testid="coupon-copy" label="复制券码" variant="ghost" size="icon" class="h-6 w-6 shrink-0 text-muted-foreground hover:text-foreground" @click="copyCode">
                    <Copy class="h-3.5 w-3.5" />
                </TooltipButton>
                <span data-testid="coupon-name" class="min-w-0 truncate text-sm text-foreground">{{ coupon.name }}</span>
            </div>
            <p data-testid="coupon-meta" class="mt-0.5 truncate text-xs text-muted-foreground">
                <span class="sm:hidden">{{ couponMeta(coupon, true) }}</span>
                <span class="hidden sm:inline">{{ couponMeta(coupon) }}</span>
            </p>
        </div>
        <span data-testid="coupon-uses" class="shrink-0 font-mono text-xs tabular-nums text-muted-foreground lg:px-3 lg:text-center">{{ couponUseWords(coupon) }}</span>
        <div data-testid="coupon-state-cell" class="shrink-0 lg:flex lg:items-center lg:justify-center lg:px-3">
            <Badge data-testid="coupon-state" variant="outline" :class="['h-5 shrink-0 whitespace-nowrap px-1.5 text-xs shadow-none', PROMOTION_STATE_CLASSES[coupon.state]]">
                {{ COUPON_STATE_LABELS[coupon.state] }}
            </Badge>
        </div>

        <div data-testid="coupon-actions" class="hidden shrink-0 items-center justify-center gap-1 lg:flex lg:px-2">
            <TooltipButton data-testid="coupon-edit" label="编辑券" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('edit', coupon)">
                <Pencil class="h-3.5 w-3.5" />
            </TooltipButton>
            <TooltipButton data-testid="coupon-toggle" :label="paused ? '启用券' : '暂停券'" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="emit('toggle', coupon)">
                <Play v-if="paused" class="h-3.5 w-3.5" />
                <Pause v-else class="h-3.5 w-3.5" />
            </TooltipButton>
            <TooltipButton
                v-if="removable"
                data-testid="coupon-delete"
                label="删除券"
                variant="ghost"
                size="icon"
                class="h-8 w-8 text-muted-foreground hover:text-destructive"
                @click="emit('remove', coupon)"
            >
                <Trash2 class="h-3.5 w-3.5" />
            </TooltipButton>
            <span v-else class="h-8 w-8" aria-hidden="true" />
        </div>

        <DropdownMenu>
            <TooltipDropdownMenuTriggerButton data-testid="coupon-mobile-menu" label="更多操作" class="h-8 w-8 shrink-0 lg:hidden">
                <MoreHorizontal class="h-4 w-4" />
            </TooltipDropdownMenuTriggerButton>
            <DropdownMenuContent align="end">
                <DropdownMenuItem data-testid="coupon-mobile-edit" @click="emit('edit', coupon)"><Pencil class="mr-2 h-4 w-4" /> 编辑</DropdownMenuItem>
                <DropdownMenuItem data-testid="coupon-mobile-toggle" @click="emit('toggle', coupon)">
                    <Play v-if="paused" class="mr-2 h-4 w-4" /><Pause v-else class="mr-2 h-4 w-4" /> {{ paused ? '启用' : '暂停' }}
                </DropdownMenuItem>
                <DropdownMenuItem v-if="removable" data-testid="coupon-mobile-delete" class="text-destructive" @click="emit('remove', coupon)">
                    <Trash2 class="mr-2 h-4 w-4" /> 删除
                </DropdownMenuItem>
            </DropdownMenuContent>
        </DropdownMenu>
    </div>
</template>
