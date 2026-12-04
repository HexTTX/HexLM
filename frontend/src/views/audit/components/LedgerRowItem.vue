<script setup lang="ts">
// LedgerRowItem: one sum of money in the sales ledger: a receipt in, a refund out, or a commission
// payout out. A row opens the order it belongs to, a payout its record on the commission page. An
// agent's own row only says when, which order and through which entry, and opens nothing.
import { computed } from 'vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { ORDER_SOURCE_FILTERS } from '@/types/order';
import { LEDGER_KIND_LABELS, ledgerChannelWords, ledgerReference, signedFen, type LedgerEntry } from '@/types/salesLedger';
import { formatDateTime } from '@/utils/formatters';
import { LEDGER_AGENT_LIST_COLUMNS, LEDGER_LIST_COLUMNS } from './auditListGrids';

const props = withDefaults(defineProps<{
    item: LedgerEntry;
    agentView?: boolean;
}>(), {
    agentView: false,
});

const emit = defineEmits<{
    open: [item: LedgerEntry];
}>();

const payout = computed(() => props.item.kind === 'commission');
const source = computed(() => ORDER_SOURCE_FILTERS.find(option => option.value === props.item.source)?.label ?? props.item.source);
const reference = computed(() => ledgerReference(props.item));
const title = computed(() => (payout.value ? `打给 ${props.item.agent_name}` : props.item.item_words));
</script>

<template>
    <div data-testid="ledger-row" :data-kind="item.kind" :class="['flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/30 lg:grid lg:gap-0 lg:px-0 lg:py-0', agentView ? LEDGER_AGENT_LIST_COLUMNS : LEDGER_LIST_COLUMNS]">
        <div data-testid="ledger-kind-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:px-3">
            <Badge data-testid="ledger-kind" variant="outline" class="h-5 whitespace-nowrap border-border/70 px-1.5 text-xs font-normal text-muted-foreground shadow-none">
                {{ LEDGER_KIND_LABELS[item.kind] }}
            </Badge>
        </div>
        <div data-testid="ledger-detail-cell" class="min-w-0 flex-1 space-y-1 lg:px-3 lg:py-2">
            <!-- Below lg the kind leads the title and the amount closes the line; from lg each has its column. -->
            <div class="flex min-w-0 items-center gap-2">
                <Badge data-testid="ledger-kind" variant="outline" class="h-5 shrink-0 whitespace-nowrap border-border/70 px-1.5 text-xs font-normal text-muted-foreground shadow-none lg:hidden">
                    {{ LEDGER_KIND_LABELS[item.kind] }}
                </Badge>
                <span data-testid="ledger-item" class="min-w-0 truncate text-sm font-medium text-foreground">{{ title }}</span>
                <span data-testid="ledger-amount" class="ml-auto shrink-0 font-mono text-sm font-semibold tabular-nums text-foreground lg:hidden">{{ signedFen(item.amount_minor) }}</span>
            </div>
            <div v-if="payout" class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="ledger-at" class="shrink-0 font-mono tabular-nums">{{ formatDateTime(item.at) }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="ledger-reference" class="min-w-0 truncate font-mono">{{ item.payout_ref }}</span>
                <span aria-hidden="true">·</span>
                <span data-testid="ledger-payout-count" class="shrink-0 font-mono tabular-nums">{{ item.payout_count }} 笔</span>
            </div>
            <div v-else class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <span data-testid="ledger-at" class="shrink-0 font-mono tabular-nums">{{ formatDateTime(item.at) }}</span>
                <template v-if="!agentView">
                    <span aria-hidden="true">·</span>
                    <span data-testid="ledger-app" class="max-w-[25%] shrink-0 truncate">{{ item.app_name }}</span>
                </template>
                <span aria-hidden="true">·</span>
                <span data-testid="ledger-order" class="shrink-0 font-mono">{{ item.order_code }}</span>
                <span aria-hidden="true" :class="{ 'max-sm:hidden': !agentView }">·</span>
                <span data-testid="ledger-source" :class="['shrink-0', { 'max-sm:hidden': !agentView }]">{{ source }}</span>
                <template v-if="!agentView">
                    <span aria-hidden="true" class="max-sm:hidden">·</span>
                    <span data-testid="ledger-channel" class="shrink-0 max-sm:hidden">{{ ledgerChannelWords(item) }}</span>
                    <template v-if="reference">
                        <span aria-hidden="true" class="max-md:hidden">·</span>
                        <span data-testid="ledger-reference" class="min-w-0 truncate font-mono max-md:hidden">{{ reference }}</span>
                    </template>
                    <template v-if="item.refund_reason">
                        <span aria-hidden="true" class="max-lg:hidden">·</span>
                        <HoverTooltip :content="item.refund_reason">
                            <span data-testid="ledger-reason" class="min-w-0 truncate max-lg:hidden">{{ item.refund_reason }}</span>
                        </HoverTooltip>
                    </template>
                </template>
            </div>
        </div>
        <div data-testid="ledger-amount-cell" class="hidden lg:flex lg:items-center lg:justify-end lg:px-3">
            <span data-testid="ledger-amount" class="whitespace-nowrap font-mono text-sm font-semibold tabular-nums text-foreground">{{ signedFen(item.amount_minor) }}</span>
        </div>
        <div v-if="!agentView" data-testid="ledger-actions-cell" class="shrink-0 lg:flex lg:items-center lg:justify-center lg:px-3">
            <Button data-testid="ledger-open" variant="outline" size="sm" class="h-8 px-3 text-xs" @click="emit('open', item)">查看</Button>
        </div>
    </div>
</template>
