<script setup lang="ts">
// WholesaleOrderRow: one wholesale order. The first line says what and how much, the
// second who bought it where and, once paid, how its cards stand; phones keep the buyer and the
// order number there. An order waiting for its money opens to be handled; the rest open to be read.
import { computed } from 'vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { ORDER_OVERDUE_CLASS, ORDER_OVERDUE_LABEL, ORDER_STATUS_CLASSES, ORDER_STATUS_LABELS } from '@/types/order';
import { formatFen } from '@/types/pricing';
import { wholesaleAmountWords, wholesaleCountsWords, type WholesaleOrder } from '@/types/wholesale';
import { formatDateTime } from '@/utils/formatters';
import { WHOLESALE_ORDER_COLUMNS } from './agentListGrids';

const props = defineProps<{
    item: WholesaleOrder;
    // Rows on the agent's own page name no buyer and open nothing to handle.
    agentView?: boolean;
}>();

const emit = defineEmits<{
    open: [item: WholesaleOrder];
}>();

const handle = computed(() => !props.agentView && props.item.status === 'Created');
const state = computed(() => props.item.overdue
    ? { label: ORDER_OVERDUE_LABEL, class: ORDER_OVERDUE_CLASS }
    : { label: ORDER_STATUS_LABELS[props.item.status], class: ORDER_STATUS_CLASSES[props.item.status] });
const deadline = computed(() => (props.item.expires_at ? formatDateTime(props.item.expires_at, 'date') : ''));
</script>

<template>
    <!-- A card row below lg; from lg the columns of WHOLESALE_ORDER_COLUMNS under the list's header. -->
    <div data-testid="wholesale-row" :data-status="item.status" :class="cn('flex items-center gap-3 px-3 py-2.5 lg:grid lg:gap-0 lg:p-0', WHOLESALE_ORDER_COLUMNS)">
        <div class="min-w-0 flex-1 space-y-1 lg:px-3 lg:py-2.5">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="wholesale-item" class="min-w-0 truncate text-sm font-medium text-foreground">{{ item.item_words }}</span>
                <span data-testid="wholesale-amount-words" class="shrink-0 text-sm text-muted-foreground">{{ wholesaleAmountWords(item) }}</span>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <template v-if="!agentView">
                    <span data-testid="wholesale-agent" class="max-w-[30%] shrink-0 truncate">{{ item.buyer_agent_name }}</span>
                    <span aria-hidden="true">·</span>
                </template>
                <span data-testid="wholesale-app" class="max-w-[25%] shrink-0 truncate" :class="!agentView && 'max-sm:hidden'">{{ item.app_name }}</span>
                <span aria-hidden="true" :class="!agentView && 'max-sm:hidden'">·</span>
                <span data-testid="wholesale-code" class="shrink-0 font-mono">{{ item.order_code }}</span>
                <span aria-hidden="true" class="max-sm:hidden">·</span>
                <span data-testid="wholesale-purchased" class="shrink-0 max-sm:hidden">{{ formatDateTime(item.purchased_at) }}</span>
                <template v-if="item.counts.total > 0">
                    <span aria-hidden="true" class="max-sm:hidden">·</span>
                    <span data-testid="wholesale-counts" class="min-w-0 truncate max-sm:hidden">{{ wholesaleCountsWords(item.counts) }}{{ deadline ? ` · 截止 ${deadline}` : '' }}</span>
                </template>
            </div>
        </div>
        <span data-testid="wholesale-amount" class="shrink-0 text-sm text-foreground lg:px-3 lg:text-right">{{ formatFen(item.amount_minor) }}</span>
        <!-- The state sits at the far right of a card and in its own column from lg. -->
        <div data-testid="wholesale-status-cell" class="shrink-0 lg:flex lg:px-3">
            <Badge data-testid="wholesale-status" :class="cn('h-5 shrink-0 px-1.5 text-xs shadow-none', state.class)">
                {{ state.label }}
            </Badge>
        </div>
        <div data-testid="wholesale-actions" class="flex shrink-0 justify-end empty:hidden lg:flex lg:px-3">
            <!-- The agent's own rows bring their own action; an empty slot would show the owner's button. -->
            <slot v-if="agentView" name="actions" />
            <Button
                v-else
                data-testid="wholesale-open"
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
