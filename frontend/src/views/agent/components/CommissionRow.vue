<script setup lang="ts">
// CommissionRow: one commission. The owner's row names the agent and opens the
// order; an agent's row shows his share, and of a downline's sale only the line.
// A card below lg; from lg the owner's columns or the agent's, under the list's header.
import { computed } from 'vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import {
    COMMISSION_STATUS_CLASSES, COMMISSION_STATUS_LABELS, COMMISSION_TIER_LABELS, commissionFen, commissionNote, type CommissionView,
} from '@/types/commission';
import { formatFen } from '@/types/pricing';
import { formatDateTime } from '@/utils/formatters';
import { AGENT_COMMISSION_COLUMNS, COMMISSION_COLUMNS } from './agentListGrids';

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
    <div
        data-testid="commission-row"
        :data-status="item.status"
        :class="cn('flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:gap-0 lg:p-0', agentView ? AGENT_COMMISSION_COLUMNS : COMMISSION_COLUMNS)"
    >
        <div class="min-w-0 flex-1 space-y-1 lg:px-3 lg:py-2.5">
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="commission-title" class="min-w-0 truncate text-sm font-medium text-foreground">{{ title }}</span>
                <!-- Cards have no columns, so the owner's tier stays beside the name there. -->
                <Badge
                    v-if="!agentView"
                    data-testid="commission-tier-inline"
                    variant="outline"
                    class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs font-normal text-muted-foreground shadow-none lg:hidden"
                >
                    {{ COMMISSION_TIER_LABELS[item.tier] }}
                </Badge>
                <!-- A one-word flag on the commission itself, so it stays beside the name everywhere. -->
                <Badge
                    v-if="item.clawback"
                    data-testid="commission-clawback"
                    variant="outline"
                    class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs font-normal text-muted-foreground shadow-none"
                >
                    扣回
                </Badge>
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
                    <span data-testid="commission-order-amount" class="shrink-0 font-mono tabular-nums max-sm:hidden">单额 {{ formatFen(item.order_amount_minor) }}</span>
                </template>
                <span aria-hidden="true" class="max-md:hidden">·</span>
                <span data-testid="commission-accrued" class="shrink-0 font-mono tabular-nums max-md:hidden">{{ formatDateTime(item.accrued_at) }}</span>
                <template v-if="note">
                    <span aria-hidden="true">·</span>
                    <span data-testid="commission-note" class="min-w-0 truncate">{{ note }}</span>
                </template>
            </div>
        </div>
        <div v-if="!agentView" data-testid="commission-tier-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:px-3">
            <Badge data-testid="commission-tier" variant="outline" class="h-5 shrink-0 whitespace-nowrap px-1.5 text-xs font-normal text-muted-foreground shadow-none">
                {{ COMMISSION_TIER_LABELS[item.tier] }}
            </Badge>
        </div>
        <span data-testid="commission-amount" class="shrink-0 font-mono text-sm font-semibold tabular-nums text-foreground lg:px-3 lg:text-right">{{ commissionFen(item.amount_minor) }}</span>
        <!-- The state sits at the far right of a card and in its own column from lg. -->
        <!-- A flex box on every width: as a block its line box would sit the badge 2px off the card's centre. -->
        <div data-testid="commission-status-cell" class="flex shrink-0 items-center lg:justify-center lg:px-3">
            <Badge data-testid="commission-status" :class="cn('h-5 shrink-0 whitespace-nowrap px-1.5 text-xs shadow-none', COMMISSION_STATUS_CLASSES[item.status] ?? 'border-border/70 bg-transparent font-normal text-muted-foreground')">
                {{ COMMISSION_STATUS_LABELS[item.status] ?? item.status }}
            </Badge>
        </div>
        <div v-if="!agentView" class="flex shrink-0 justify-end lg:items-center lg:justify-center lg:px-3">
            <Button
                data-testid="commission-open"
                variant="outline"
                size="sm"
                class="h-8 shrink-0 px-3 text-xs"
                @click="emit('open', item)"
            >
                查看
            </Button>
        </div>
    </div>
</template>
