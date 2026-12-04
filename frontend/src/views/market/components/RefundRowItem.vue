<script setup lang="ts">
// RefundRowItem: one refund ask in the list. The row opens the ask's dialog: to review a pending
// ask, handle a failed refund, or read one that is under way or done. Wide screens lay the ask out
// in the list's columns; narrower ones keep one card with the amount and origin beside the item.
import { computed } from 'vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { formatFen } from '@/types/pricing';
import { REFUND_ORIGIN_LABELS, REFUND_STATUS_CLASSES, REFUND_STATUS_LABELS, type RefundAsk } from '@/types/refund';
import { formatDateTime } from '@/utils/formatters';
import { REFUND_LIST_COLUMNS } from './orderListGrid';

const props = defineProps<{
    item: RefundAsk;
}>();

const emit = defineEmits<{
    open: [item: RefundAsk];
}>();

const action = computed(() => {
    if (props.item.status === 'Pending') return { label: '审批', primary: true };
    if (props.item.status === 'Failed') return { label: '处理', primary: true };
    return { label: '查看', primary: false };
});
const amount = computed(() => formatFen(props.item.amount_minor));
const originClass = 'h-5 shrink-0 whitespace-nowrap border-border/70 px-1.5 text-xs font-normal text-muted-foreground shadow-none';
</script>

<template>
    <div
        data-testid="refund-row"
        :data-status="item.status"
        :class="['flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:items-stretch lg:gap-0 lg:px-0 lg:py-0', REFUND_LIST_COLUMNS]"
    >
        <div data-testid="refund-main-cell" class="min-w-0 flex-1 space-y-1 lg:flex lg:flex-col lg:justify-center lg:px-3 lg:py-2">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="refund-item" class="min-w-0 truncate text-sm font-medium text-foreground">{{ item.item_words }}</span>
                <span data-testid="refund-amount-inline" class="shrink-0 font-mono text-sm font-semibold tabular-nums text-foreground lg:hidden">{{ amount }}</span>
                <Badge data-testid="refund-origin-inline" variant="outline" :class="[originClass, 'max-sm:hidden lg:hidden']">
                    {{ REFUND_ORIGIN_LABELS[item.origin] }}
                </Badge>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="refund-app" class="max-w-[30%] shrink-0 truncate">{{ item.app_name }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="refund-order" class="shrink-0 font-mono">{{ item.order_code }}</span>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="refund-submitted" class="shrink-0 font-mono tabular-nums max-sm:hidden">{{ formatDateTime(item.submitted_at) }}</span>
                <span aria-hidden="true">·</span>
                <HoverTooltip :content="item.reason">
                    <span data-testid="refund-reason" class="min-w-0 truncate">{{ item.reason }}</span>
                </HoverTooltip>
            </div>
        </div>
        <div data-testid="refund-amount-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-end lg:px-3 lg:py-2">
            <span data-testid="refund-amount" class="truncate font-mono text-sm font-semibold tabular-nums text-foreground">{{ amount }}</span>
        </div>
        <div data-testid="refund-origin-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:px-3 lg:py-2">
            <Badge data-testid="refund-origin" variant="outline" :class="originClass">
                {{ REFUND_ORIGIN_LABELS[item.origin] }}
            </Badge>
        </div>
        <div data-testid="refund-status-cell" class="shrink-0 lg:flex lg:items-center lg:justify-center lg:px-3 lg:py-2">
            <Badge data-testid="refund-status" :class="cn('h-5 shrink-0 whitespace-nowrap px-1.5 text-xs shadow-none', REFUND_STATUS_CLASSES[item.status] ?? 'border-border/70 bg-transparent font-normal text-muted-foreground')">
                {{ REFUND_STATUS_LABELS[item.status] ?? item.status }}
            </Badge>
        </div>
        <div data-testid="refund-open-cell" class="shrink-0 lg:flex lg:items-center lg:justify-center lg:px-3 lg:py-2">
            <Button
                data-testid="refund-open"
                :variant="action.primary ? 'default' : 'outline'"
                size="sm"
                class="h-8 shrink-0 px-3 text-xs"
                @click="emit('open', item)"
            >
                {{ action.label }}
            </Button>
        </div>
    </div>
</template>
