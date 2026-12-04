<script setup lang="ts">
// OrderRowItem: one order in the list. A console order still waiting for its money opens to be
// handled; every other row opens to be read. Wide screens lay the order out in the list's columns;
// narrower ones keep one card with the amount and source beside the item.
import { computed } from 'vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { endUserDisplayName } from '@/types/endUser';
import {
    ORDER_OVERDUE_CLASS, ORDER_OVERDUE_LABEL, ORDER_STATUS_CLASSES, ORDER_STATUS_LABELS, isConsoleOrder, type Order,
} from '@/types/order';
import { formatFen } from '@/types/pricing';
import { formatDateTime } from '@/utils/formatters';
import CardBatchSourceBadge from '@/views/license/components/CardBatchSourceBadge.vue';
import { ORDER_LIST_COLUMNS } from './orderListGrid';

const props = defineProps<{
    item: Order;
}>();

const emit = defineEmits<{
    open: [item: Order];
}>();

const handle = computed(() => props.item.status === 'Created' && isConsoleOrder(props.item));
const buyer = computed(() => props.item.advertiser || props.item.buyer_org_name || (props.item.buyer ? endUserDisplayName(props.item.buyer) : '') || props.item.buyer_agent_name);
const state = computed(() => props.item.overdue
    ? { label: ORDER_OVERDUE_LABEL, class: ORDER_OVERDUE_CLASS }
    : {
        label: ORDER_STATUS_LABELS[props.item.status] ?? props.item.status,
        class: ORDER_STATUS_CLASSES[props.item.status] ?? 'border-border/70 bg-transparent font-normal text-muted-foreground',
    });
const amount = computed(() => formatFen(props.item.amount_minor));
</script>

<template>
    <div
        data-testid="order-row"
        :data-status="item.status"
        :class="['flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:items-stretch lg:gap-0 lg:px-0 lg:py-0', ORDER_LIST_COLUMNS]"
    >
        <div data-testid="order-main-cell" class="min-w-0 flex-1 space-y-1 lg:flex lg:flex-col lg:justify-center lg:px-3 lg:py-2">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="order-item" class="min-w-0 truncate text-sm font-medium text-foreground">{{ item.item_words }}</span>
                <span data-testid="order-amount-inline" class="shrink-0 font-mono text-sm font-semibold tabular-nums text-foreground lg:hidden">{{ amount }}</span>
                <CardBatchSourceBadge data-testid="order-source-inline" :source="item.source" class="h-5 whitespace-nowrap px-1.5 text-xs font-normal shadow-none max-sm:hidden lg:hidden" />
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="order-app" class="max-w-[30%] shrink-0 truncate">{{ item.app_name }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="order-code" class="shrink-0 font-mono">{{ item.order_code }}</span>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="order-purchased" class="shrink-0 font-mono tabular-nums max-sm:hidden">{{ formatDateTime(item.purchased_at) }}</span>
                <template v-if="buyer">
                    <span aria-hidden="true">·</span>
                    <span data-testid="order-buyer" class="min-w-0 truncate">{{ buyer }}</span>
                </template>
                <template v-if="item.sold_by_agent_name">
                    <span aria-hidden="true">·</span>
                    <span data-testid="order-sold-by" class="min-w-0 truncate">游商 {{ item.sold_by_agent_name }}</span>
                </template>
            </div>
        </div>
        <div data-testid="order-amount-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-end lg:px-3 lg:py-2">
            <span data-testid="order-amount" class="truncate font-mono text-sm font-semibold tabular-nums text-foreground">{{ amount }}</span>
        </div>
        <div data-testid="order-source-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:px-3 lg:py-2">
            <CardBatchSourceBadge data-testid="order-source" :source="item.source" class="h-5 whitespace-nowrap px-1.5 text-xs font-normal shadow-none" />
        </div>
        <div data-testid="order-status-cell" class="shrink-0 lg:flex lg:items-center lg:justify-center lg:px-3 lg:py-2">
            <Badge data-testid="order-status" :class="cn('h-5 shrink-0 whitespace-nowrap px-1.5 text-xs shadow-none', state.class)">
                {{ state.label }}
            </Badge>
        </div>
        <div data-testid="order-open-cell" class="shrink-0 lg:flex lg:items-center lg:justify-center lg:px-3 lg:py-2">
            <Button
                data-testid="order-open"
                :variant="handle ? 'default' : 'outline'"
                size="sm"
                class="h-8 shrink-0 px-3 text-xs"
                @click="emit('open', item)"
            >
                {{ handle ? '处理' : '查看' }}
            </Button>
        </div>
    </div>
</template>
