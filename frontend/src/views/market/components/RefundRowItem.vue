<script setup lang="ts">
// RefundRowItem: one refund ask in the list. The row opens the ask's dialog: to review a pending
// ask, handle a failed refund, or read one that is under way or done.
import { computed } from 'vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { formatFen } from '@/types/pricing';
import { REFUND_ORIGIN_LABELS, REFUND_STATUS_CLASSES, REFUND_STATUS_LABELS, type RefundAsk } from '@/types/refund';
import { formatDateTime } from '@/utils/formatters';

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
</script>

<template>
    <div data-testid="refund-row" :data-status="item.status" class="flex items-center gap-3 px-3 py-2.5">
        <div class="min-w-0 flex-1 space-y-1">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="refund-item" class="min-w-0 truncate text-sm font-medium text-foreground">{{ item.item_words }}</span>
                <span data-testid="refund-amount" class="shrink-0 text-sm text-foreground">{{ formatFen(item.amount_minor) }}</span>
                <Badge data-testid="refund-origin" variant="outline" class="h-5 shrink-0 border-border/70 px-1.5 text-[10px] font-normal text-muted-foreground shadow-none max-sm:hidden">
                    {{ REFUND_ORIGIN_LABELS[item.origin] }}
                </Badge>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="refund-app" class="max-w-[30%] shrink-0 truncate">{{ item.app_name }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="refund-order" class="shrink-0 font-mono">{{ item.order_code }}</span>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="refund-submitted" class="shrink-0 max-sm:hidden">{{ formatDateTime(item.submitted_at) }}</span>
                <span aria-hidden="true">·</span>
                <HoverTooltip :content="item.reason">
                    <span data-testid="refund-reason" class="min-w-0 truncate">{{ item.reason }}</span>
                </HoverTooltip>
            </div>
        </div>
        <Badge data-testid="refund-status" :class="cn('h-5 shrink-0 px-1.5 text-[10px] shadow-none', REFUND_STATUS_CLASSES[item.status])">
            {{ REFUND_STATUS_LABELS[item.status] }}
        </Badge>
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
</template>
