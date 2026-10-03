<script setup lang="ts">
// CommissionRow: one commission (FD 33.4, 33.7). The owner's row names the agent and opens the
// order; an agent's row shows his share, and of a downline's sale only the line.
import { computed } from 'vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import {
    COMMISSION_STATUS_CLASSES, COMMISSION_STATUS_LABELS, COMMISSION_TIER_LABELS, commissionFen, commissionNote, type CommissionView,
} from '@/types/commission';
import { formatFen } from '@/types/pricing';
import { formatDateTime } from '@/utils/formatters';

const props = withDefaults(defineProps<{
    item: CommissionView;
    agentView?: boolean;
}>(), {
    agentView: false,
});

const emit = defineEmits<{
    open: [item: CommissionView];
}>();

const note = computed(() => commissionNote(props.item, at => formatDateTime(at, 'date').slice(5)));
// The agent's own page leads with the tier; the owner's names whose commission it is.
const title = computed(() => (props.agentView ? COMMISSION_TIER_LABELS[props.item.tier] : props.item.agent_name));
</script>

<template>
    <div data-testid="commission-row" :data-status="item.status" class="flex items-center gap-3 px-3 py-2.5">
        <div class="min-w-0 flex-1 space-y-1">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="commission-title" class="min-w-0 truncate text-sm font-medium text-foreground">{{ title }}</span>
                <Badge
                    v-if="!agentView"
                    data-testid="commission-tier"
                    variant="outline"
                    class="h-5 shrink-0 px-1.5 text-[10px] font-normal text-muted-foreground shadow-none"
                >
                    {{ COMMISSION_TIER_LABELS[item.tier] }}
                </Badge>
                <Badge
                    v-if="item.clawback"
                    data-testid="commission-clawback"
                    variant="outline"
                    class="h-5 shrink-0 px-1.5 text-[10px] font-normal text-muted-foreground shadow-none"
                >
                    扣回
                </Badge>
                <span data-testid="commission-amount" class="ml-auto shrink-0 font-mono text-sm text-foreground">{{ commissionFen(item.amount_minor) }}</span>
            </div>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="commission-app" class="max-w-[30%] shrink-0 truncate">{{ item.app_name }}</span>
                <template v-if="item.order_code">
                    <span aria-hidden="true">·</span>
                    <span data-testid="commission-order" class="shrink-0 font-mono">{{ item.order_code }}</span>
                </template>
                <template v-if="item.item_words">
                    <span aria-hidden="true" class="max-sm:hidden">·</span>
                    <span data-testid="commission-item" class="min-w-0 truncate max-sm:hidden">{{ item.item_words }}</span>
                </template>
                <template v-if="item.order_amount_minor > 0">
                    <span aria-hidden="true" class="max-sm:hidden">·</span>
                    <span data-testid="commission-order-amount" class="shrink-0 max-sm:hidden">单额 {{ formatFen(item.order_amount_minor) }}</span>
                </template>
                <span aria-hidden="true" class="max-md:hidden">·</span>
                <span data-testid="commission-accrued" class="shrink-0 max-md:hidden">{{ formatDateTime(item.accrued_at) }}</span>
                <template v-if="note">
                    <span aria-hidden="true">·</span>
                    <span data-testid="commission-note" class="min-w-0 truncate">{{ note }}</span>
                </template>
            </div>
        </div>
        <Badge data-testid="commission-status" :class="cn('h-5 shrink-0 px-1.5 text-[10px] shadow-none', COMMISSION_STATUS_CLASSES[item.status])">
            {{ COMMISSION_STATUS_LABELS[item.status] }}
        </Badge>
        <Button
            v-if="!agentView"
            data-testid="commission-open"
            variant="outline"
            size="sm"
            class="h-8 shrink-0 px-3 text-xs"
            @click="emit('open', item)"
        >
            查看
        </Button>
    </div>
</template>
